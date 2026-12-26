// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalStatus(t *testing.T) {
	r := router{nodes: []*edge{{host: "127.0.0.1", up: func() bool { return true }}}}
	for _, auto := range []bool{false, true} {
		r.transfer = auto
		for _, path := range []string{"/", "/status"} {
			w := httptest.NewRecorder()
			r.status(w, httptest.NewRequest("GET", "http://127.0.0.1:17890"+path, nil))
			if path == "/" && w.Code != 404 || path == "/status" && (w.Code != 200 || !strings.Contains(w.Body.String(), fmt.Sprintf("\"transfer\":%t", auto))) {
				t.Fatal(w.Code)
			}
		}
	}
	bad := httptest.NewRecorder()
	r.status(bad, httptest.NewRequest("GET", "http://example.org/status", nil))
	if bad.Code != 403 {
		t.Fatal(bad.Code)
	}
}
func TestServiceRates(t *testing.T) {
	n := &edge{host: "127.0.0.1", up: func() bool { return true }}
	r := router{nodes: []*edge{n}}
	n.bytes.Store(250000)
	n.received.Store(500000)
	n.udpBytes.Store(750000)
	n.udpReceived.Store(1000000)
	for _, weight := range []float64{.35, .35 * .65} {
		r.sample(2)
		w := httptest.NewRecorder()
		r.status(w, httptest.NewRequest("GET", "http://127.0.0.1:17890/status", nil))
		var data struct {
			Nodes []struct{ Mbps, ReceiveMbps, UDPMbps, UDPReceiveMbps float64 }
		}
		check(t, json.Unmarshal(w.Body.Bytes(), &data))
		node := data.Nodes[0]
		for i, got := range []float64{node.Mbps, node.ReceiveMbps, node.UDPMbps, node.UDPReceiveMbps} {
			want := float64(i+1) * weight
			if got < want-1e-9 || got > want+1e-9 {
				t.Fatalf("metric %d: got %v want %v", i, got, want)
			}
		}
	}
}

func TestRouting(t *testing.T) {
	a := &edge{up: func() bool { return true }}
	b := &edge{up: func() bool { return true }}
	r := router{nodes: []*edge{a, b}}
	for range 30 {
		r.choose(a)
	}
	if a.active.Load() != 15 || len(b.pending) != 15 {
		t.Fatal("unbalanced")
	}
	b.bytes.Store(20000000)
	r.sample(1)
	if r.choose(a) != a {
		t.Fatal("busy edge")
	}
	a.up = func() bool { return false }
	if r.choose(a) != b {
		t.Fatal("offline edge")
	}
}
func TestMalformed(t *testing.T) {
	for _, p := range [][]byte{nil, {0}, {128, 128, 128, 128, 128}, {3, 0, 1, 0}, {1, 0}, {255, 255, 127}} {
		if _, _, _, e := handshake(bytes.NewReader(p)); e == nil {
			t.Fatal(p)
		}
	}
}
func hello(state byte) []byte { return []byte{0, 255, 5, 1, 'x', 99, 221, state} }
func TestTransfer(t *testing.T) {
	for _, v := range []int{766, 767, 768, 769, 770, 771, 772, 773, 774, 775} {
		var rw bytes.Buffer
		send(&rw, append([]byte{0, 1, 'x'}, make([]byte, 16)...))
		send(&rw, []byte{3})
		if e := redirect(&rw, v, &edge{host: "a", port: 25565}); e != nil {
			t.Fatal(e)
		}
		p, e := frame(&rw, 80)
		size := 20
		if v <= 767 {
			size++
		}
		if e != nil || len(p) != size || p[0] != 2 {
			t.Fatal(v, p)
		}
		p, e = frame(&rw, 80)
		if e != nil || !bytes.Equal(p, []byte{11, 1, 'a', 221, 199, 1}) {
			t.Fatal(v, p)
		}
	}
}
func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func wait(t *testing.T, f func() bool) {
	t.Helper()
	end := time.Now().Add(40 * time.Second)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timeout")
}

// Set SMART_TEST_FRPS to an absolute frps binary path. All listeners are loopback only.
func TestTwoRelays(t *testing.T) {
	exe := os.Getenv("SMART_TEST_FRPS")
	if exe == "" {
		t.Skip("set SMART_TEST_FRPS")
	}
	t.Chdir(t.TempDir())
	check(t, provision("127.0.0.1,127.0.0.1"))
	backend, e := net.Listen("tcp", "127.0.0.1:0")
	check(t, e)
	defer backend.Close()
	go func() {
		for {
			c, e := backend.Accept()
			if e != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _, _, e := handshake(c)
				if e == nil {
					send(c, []byte{42})
					io.Copy(io.Discard, c)
				}
			}()
		}
	}()
	r := router{target: backend.Addr().String(), transfer: true, slots: make(chan struct{}, 256)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := func(i int) *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, "-c", "frps.toml")
		allowTestRCULaunch(t, cmd)
		cmd.Dir = filepath.Join("..", fmt.Sprintf("server-%d", i))
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		check(t, cmd.Start())
		go cmd.Wait()
		return cmd
	}
	t.Chdir("client")
	var last *exec.Cmd
	for i := 1; i <= 2; i++ {
		path := fmt.Sprintf("edge-%d.toml", i)
		for _, f := range []string{path, fmt.Sprintf("../server-%d/frps.toml", i)} {
			data, e := os.ReadFile(f)
			check(t, e)
			s := strings.NewReplacer("17443", fmt.Sprint(18100+i), "25565", fmt.Sprint(28100+i)).Replace(string(data))
			if f != path {
				s = "bindAddr = \"127.0.0.1\"\n" + s
			}
			check(t, os.WriteFile(f, []byte(s), 0600))
		}
		last = start(i)
	}
	// Start clients after the node list is complete.
	var run []func()
	for i := range 2 {
		s, e := r.connect(fmt.Sprintf("edge-%d.toml", i+1))
		check(t, e)
		run = append(run, func() { s.Run(ctx) })
	}
	for _, f := range run {
		go f()
	}
	wait(t, func() bool { return r.nodes[0].up() && r.nodes[1].up() })
	dial := func(port int, state byte) (net.Conn, []byte) {
		c, e := net.DialTimeout("tcp", fmt.Sprint("127.0.0.1:", port), 3*time.Second)
		check(t, e)
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(8 * time.Second))
		check(t, send(c, hello(state)))
		if state == 2 {
			check(t, send(c, append([]byte{0, 1, 'x'}, make([]byte, 16)...)))
		}
		p, e := frame(c, 256)
		check(t, e)
		return c, p
	}
	for range 30 {
		c, p := dial(28101, 2)
		if p[0] == 2 {
			check(t, send(c, []byte{3}))
			to, e := frame(c, 256)
			check(t, e)
			if !bytes.Equal(to, append(append([]byte{11, 9}, []byte("127.0.0.1")...), put(28102)...)) {
				t.Fatal(to)
			}
			c.Close()
			_, p = dial(28102, 3)
		}
		if p[0] != 42 {
			t.Fatal(p)
		}
	}
	for _, n := range r.nodes {
		if n.active.Load() != 15 {
			t.Fatal(n.active.Load())
		}
	}
	_, p := dial(28101, 1)
	if p[0] != 42 {
		t.Fatal("status")
	}
	check(t, last.Process.Kill())
	wait(t, func() bool { return !r.nodes[1].up() })
	_, p = dial(28101, 2)
	if p[0] != 42 {
		t.Fatal("failover")
	}
	start(2)
	wait(t, r.nodes[1].up)
	_, p = dial(28102, 3)
	if p[0] != 42 {
		t.Fatal("reconnect")
	}
}
