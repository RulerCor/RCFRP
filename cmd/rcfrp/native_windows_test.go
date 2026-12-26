// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

// This opt-in integration exercise uses two loopback relays, disposable grants,
// an off-screen WPF window and the same anonymous pipes as the installed client.
func TestNativeDesktopFlow(t *testing.T) {
	test, server, art := os.Getenv("RCFRP_DESKTOP_TEST"), os.Getenv("SMART_TEST_FRPS"), os.Getenv("RCFRP_TEST_ART")
	if test == "" || server == "" {
		t.Skip("run scripts/test-desktop.ps1")
	}
	if art == "" {
		art = t.TempDir()
	}
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 140*time.Second)
	defer cancel()
	listen := func() net.Listener { l, e := net.Listen("tcp4", "127.0.0.1:0"); check(t, e); return l }
	port := func(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }
	app, control, public, unused := listen(), listen(), listen(), listen()
	defer app.Close()
	free := port(unused)
	unused.Close()
	go func() {
		for {
			c, e := app.Accept()
			if e != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	check(t, createNetwork(".", "示例工作室", "127.0.0.1,127.0.0.2", port(control), port(public)))
	control.Close()
	public.Close()
	for i := 1; i <= 2; i++ {
		dir := fmt.Sprint("server-", i)
		path := dir + "/frps.toml"
		cfg, e := os.ReadFile(path)
		check(t, e)
		host := fmt.Sprint("127.0.0.", i)
		check(t, os.WriteFile(path, append([]byte(fmt.Sprintf("bindAddr = %q\nproxyBindAddr = %q\n", host, host)), cfg...), 0600))
		cmd := exec.CommandContext(ctx, server, "-c", "frps.toml")
		allowTestRCULaunch(t, cmd)
		cmd.Dir = dir
		check(t, cmd.Start())
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	}
	r := &router{ctx: ctx, slots: make(chan struct{}, 256)}
	check(t, r.openLibrary("rcfrp-library.json", nil))
	defer r.closeAccess()
	src, e := filepath.Abs("client.rcfrp")
	check(t, e)
	ticket, e := stageImport(src)
	check(t, e)
	raw, _ := json.Marshal(update.Policy{Mode: "fixed", Channel: "stable"})
	check(t, os.WriteFile(policyPath, raw, 0600))
	r.updates = newUpdater(ctx, nil)
	cmd := exec.CommandContext(ctx, test, art, ticket, strconv.Itoa(port(app)), strconv.Itoa(free), src)
	stdin, e := cmd.StdinPipe()
	check(t, e)
	stdout, e := cmd.StdoutPipe()
	check(t, e)
	cmd.Stderr = os.Stderr
	check(t, cmd.Start())
	defer cmd.Process.Kill()
	enc := json.NewEncoder(stdin)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 8192), 2<<20)
	changed, reviewed, services, joins, shares := 0, 0, 0, 0, 0
	var players []net.Conn
	closePlayers := func() {
		for _, c := range players {
			c.Close()
		}
		players = nil
	}
	defer closePlayers()
	last := time.Now()
	for scanner.Scan() {
		var q shellRequest
		if err := json.Unmarshal(scanner.Bytes(), &q); err != nil {
			t.Fatalf("unexpected WPF request: %v", err)
		}
		switch q.Action {
		case "fixture-java-open":
			wait(t, func() bool { return len(r.slots) == 0 })
			// Leave all game connections open until WPF has rendered the live counters.
			transferred := 0
			for i := range 30 {
				c, moved, err := simulatedPlayerWithEcho("rcfrp.127-0-0-1.sslip.io", port(public), i, 766+i%10, true)
				check(t, err)
				players = append(players, c)
				if moved {
					transferred++
				}
			}
			if transferred != 15 {
				t.Fatalf("unexpected MC distribution: %d transfers", transferred)
			}
			check(t, enc.Encode(shellReply{ID: q.ID}))
			continue
		case "fixture-java-close":
			closePlayers()
			wait(t, func() bool { return len(r.slots) == 0 })
			check(t, enc.Encode(shellReply{ID: q.ID}))
			continue
		case "status":
			if elapsed := time.Since(last); elapsed > time.Second {
				r.sample(elapsed.Seconds())
				last = time.Now()
			}
		case "change":
			changed++
		case "open-file", "review":
			reviewed++
		case "services":
			services++
		case "share":
			shares++
		case "join":
			joins++
		}
		answer := r.answer(q)
		if q.Action == "review" || q.Action == "open-file" {
			raw, _ := json.Marshal(answer.Data)
			if bytes.Contains(raw, []byte("Token")) || bytes.Contains(raw, []byte("Certificate")) || !bytes.Contains(raw, []byte("Confirmation")) {
				t.Fatal("network preview included credentials or lacked its confirmation")
			}
		}
		if err := enc.Encode(answer); err != nil && q.Action != "state" {
			t.Fatal(err)
		}
	}
	stdin.Close()
	check(t, scanner.Err())
	check(t, cmd.Wait())
	if changed < 10 || reviewed < 2 || services < 2 || shares < 1 || joins != 1 {
		t.Fatalf("insufficient interaction: %d %d %d %d %d", changed, reviewed, services, shares, joins)
	}
	t.Logf("WPF with two local TLS relays: %d changes, %d reviewed files, %d service scans, %d grants, %d visitor exports", changed, reviewed, services, joins, shares)
}
