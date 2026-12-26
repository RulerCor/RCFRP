// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"
)

func TestBalancedIndependentVisitors(t *testing.T) {
	exe := os.Getenv("SMART_TEST_FRPS")
	if exe == "" {
		t.Skip("set SMART_TEST_FRPS to the absolute path of an frps test binary")
	}
	t.Chdir(t.TempDir())
	listen := func() net.Listener { l, e := net.Listen("tcp4", "127.0.0.1:0"); check(t, e); return l }
	port := func(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }
	app, control, public := listen(), listen(), listen()
	defer app.Close()
	go func() {
		for {
			c, e := app.Accept()
			if e != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	check(t, createNetwork(".", "test", "127.0.0.1,127.0.0.2", port(control), port(public)))
	raw, e := os.ReadFile("client.rcfrp")
	check(t, e)
	var pair network
	check(t, json.Unmarshal(raw, &pair))
	control.Close()
	public.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	nodes := []*exec.Cmd{}
	for i := 1; i <= 2; i++ {
		dir := fmt.Sprint("server-", i)
		path := dir + "/frps.toml"
		cfg, e := os.ReadFile(path)
		check(t, e)
		check(t, os.WriteFile(path, append([]byte(fmt.Sprintf("bindAddr = %q\nproxyBindAddr = %q\n", fmt.Sprint("127.0.0.", i), fmt.Sprint("127.0.0.", i))), cfg...), 0600))
		cmd := exec.CommandContext(ctx, exe, "-c", "frps.toml")
		allowTestRCULaunch(t, cmd)
		cmd.Dir = dir
		check(t, cmd.Start())
		nodes = append(nodes, cmd)
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	r := &router{ctx: ctx, slots: make(chan struct{}, 256)}
	check(t, r.openLibrary("rcfrp-library.json", nil))
	check(t, r.join(pair))
	edges := []string{r.nodes[0].key(), r.nodes[1].key()}
	pub := profile{Name: "app", Mode: "balanced", Port: port(app), Edges: edges}
	check(t, r.apply(change{Version: 1, Action: "create", Item: pub}))
	wait(t, func() bool { return r.nodes[0].up() && r.nodes[1].up() })
	f, e := r.share(r.book.Current.Items[0].ID, 2)
	check(t, e)
	const n = 30
	clients := make([]*router, n)
	for i := range n {
		x := visitorRouter(t)
		vl := listen()
		v := profile{Name: "test", Mode: "access-" + f.Protocol, Port: port(vl), Edges: f.Endpoints, Certificate: f.Certificate}
		vl.Close()
		check(t, x.apply(change{Version: 1, Action: "create", Item: v}))
		clients[i] = x
	}
	var streams []net.Conn
	defer func() {
		for _, c := range streams {
			if c != nil {
				c.Close()
			}
		}
	}()
	batch := func(reps int) {
		var wg sync.WaitGroup
		list := make([]net.Conn, n*reps)
		for index := range list {
			wg.Go(func() {
				p := clients[index%n].book.Current.Items[0]
				c, err := net.DialTimeout("tcp4", p.target(), 5*time.Second)
				if err != nil {
					t.Error(err)
					return
				}
				list[index] = c
				c.SetDeadline(time.Now().Add(20 * time.Second))
				buf := bytes.Repeat([]byte{byte(index), byte(index >> 8), byte(len(streams)), byte(197)}, 16384)
				_, err = c.Write(buf)
				if err != nil {
					t.Error(err)
					return
				}
				echo := make([]byte, len(buf))
				_, err = io.ReadFull(c, echo)
				if err != nil || !bytes.Equal(buf, echo) {
					t.Errorf("echo for %d: %v", index, err)
				}
			})
		}
		wg.Wait()
		streams = append(streams, list...)
		if t.Failed() {
			t.FailNow()
		}
	}
	load := func() (int64, int64) { return r.nodes[0].active.Load(), r.nodes[1].active.Load() }
	batch(1)
	a, b := load()
	if a != n/2 || b != n/2 {
		t.Fatal("one visitor per connection", a, b)
	}
	t.Logf("30 independent visitor routers with one session each = %d / %d", a, b)
	if os.Getenv("RCFRP_TEST_VOLUME") == "1" {
		// Fixed-size blocks with a different pattern per connection and round. Count
		// only application payload checked by the caller, excluding TLS overhead.
		start := time.Now()
		var transfers sync.WaitGroup
		const blocks, blockSize = 128, 64 << 10
		for index, c := range streams {
			transfers.Go(func() {
				c.SetDeadline(time.Now().Add(60 * time.Second))
				buf, echo := make([]byte, blockSize), make([]byte, blockSize)
				for round := range blocks {
					for j := range buf {
						buf[j] = byte(j*23 + index + round*7)
					}
					if _, err := c.Write(buf); err != nil {
						t.Errorf("write: %v", err)
						return
					}
					if _, err := io.ReadFull(c, echo); err != nil || !bytes.Equal(buf, echo) {
						t.Errorf("payload %d round %d: %v", index, round, err)
						return
					}
				}
			})
		}
		transfers.Wait()
		if t.Failed() {
			t.FailNow()
		}
		elapsed := time.Since(start).Seconds()
		t.Logf("Local TLS only: %d independent visitors x %d MiB each direction in %.3fs = %.1f Mbps per direction", n, blocks*blockSize>>20, elapsed, float64(n*blocks*blockSize)*8/elapsed/1e6)
	}
	batch(3)
	a, b = load()
	if a != 2*n || b != 2*n {
		t.Fatal("uneven", a, b)
	}
	t.Logf("120 concurrent streams across 30 visitor routers = %d / %d. All echoed 65536 bytes exactly", a, b)
	check(t, nodes[1].Process.Kill())
	wait(t, func() bool { return !r.nodes[1].up() })
	before := r.nodes[0].active.Load()
	batch(1)
	if r.nodes[0].active.Load() != before+n {
		t.Fatal("failover")
	}
	t.Log("30 new independent dials all returned correct bytes after stopping one test relay")
}
