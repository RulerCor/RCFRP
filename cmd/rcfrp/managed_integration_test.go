// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

// The servers, TLS links, persisted login, coordinator and local router are
// real. Only the upstream identity is seeded with a one-off test session.
func managedRouter(t *testing.T) (*router, int, []context.CancelFunc) {
	t.Helper()
	return managedRouterWithPool(t, false)
}
func managedRouterWithPool(t *testing.T, extra bool) (*router, int, []context.CancelFunc) {
	t.Helper()
	t.Chdir(t.TempDir())
	ctrl, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	public := ln.Addr().(*net.TCPAddr).Port
	q := cluster.Setup{Name: "Studio", Hosts: "127.0.0.1,127.0.0.2", Control: ctrl.Addr().(*net.TCPAddr).Port, Pool: strconv.Itoa(public), OwnerID: 41, ClientID: "FixtureApplicationID"}
	if extra {
		other, err := net.Listen("tcp4", "127.0.0.1:0")
		check(t, err)
		alternate := other.Addr().(*net.TCPAddr).Port
		q.Pool += "," + strconv.Itoa(alternate)
		public = min(public, alternate)
		defer other.Close()
	}
	list, e := cluster.Provision(q)
	check(t, e)
	ln.Close()
	token := rand.Text() + rand.Text()
	// An invitation issued before the second relay was added still trusts the Hub.
	old := list[0].Network
	old.Nodes = old.Nodes[:1:1]
	v := savedLogin{Access: cluster.Access{Network: old, Session: token, ID: 41}, Device: rand.Text()}
	check(t, persistLogin(v))
	raw, e := os.ReadFile(filepath.Join(accountDir, "login"))
	check(t, e)
	if runtime.GOOS == "windows" && bytes.Contains(raw, []byte(token)) {
		t.Fatal("plaintext device login")
	}
	got, e := readLogin()
	check(t, e)
	if got.Session != token || got.Device != v.Device {
		t.Fatal("lost device session")
	}
	var stops []context.CancelFunc
	for i, spec := range list {
		listener := ctrl
		if i > 0 {
			listener, e = net.Listen("tcp4", spec.Network.Nodes[i].Address())
			check(t, e)
		}
		dir := t.TempDir()
		if i == 0 {
			raw, e := json.Marshal(map[string]any{
				"Schema": 1, "OwnerID": 41, "Revision": 1, "Plans": cluster.DefaultPlans(),
				"Users":    map[string]cluster.User{"41": {ID: 41, Role: cluster.Owner, Plan: cluster.Standard, Login: "example", Approved: true}},
				"Sessions": map[string]any{fmt.Sprintf("%x", sha256.Sum256([]byte(token))): map[string]any{"ID": 41, "Expires": time.Now().Add(time.Hour).Unix()}},
				"Tunnels":  map[string]any{},
			})
			check(t, e)
			check(t, os.WriteFile(filepath.Join(dir, "organization.json"), raw, 0600))
		}
		s, e := cluster.NewServer(spec, dir)
		check(t, e)
		ctx, stop := context.WithCancel(context.Background())
		stops = append(stops, stop)
		done := make(chan error, 1)
		go func() { done <- s.Run(ctx, listener) }()
		t.Cleanup(func() {
			stop()
			select {
			case e := <-done:
				check(t, e)
			case <-time.After(12 * time.Second):
				t.Error("server shutdown timeout")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &router{ctx: ctx, slots: make(chan struct{}, 256)}
	check(t, r.openLibrary("rcfrp-library.json", nil))
	r.loadAccount()
	if r.org == nil {
		t.Fatal("read device account")
	}
	t.Cleanup(func() { cancel(); wait(t, func() bool { return len(r.slots) == 0 }); r.org.client.Close() })
	check(t, r.refreshOrg(ctx))
	expected := 2
	if r.org.status.OwnerJava != nil {
		expected += 2
	}
	if len(r.nodes) != expected || r.org.status.Next != public || !r.org.status.User.Manager() {
		t.Fatal("organization not ready")
	}
	w := httptest.NewRecorder()
	r.status(w, httptest.NewRequest("GET", "http://127.0.0.1:17890/status", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), token) || !strings.Contains(w.Body.String(), "\"Admin\":true") {
		t.Fatal("session projection")
	}
	return r, public, stops
}

func TestManagedManualPublicPort(t *testing.T) {
	r, first, _ := managedRouterWithPool(t, true)
	pool := r.org.status.PortPool
	last := pool.Free[len(pool.Free)-1].Last
	if last == first || len(r.org.Network.Nodes) != 2 {
		t.Fatal("missing discovered node or alternate port")
	}
	edge := fmt.Sprintf("127.0.0.2:%d", last)
	p := profile{Name: "manual", Mode: "tcp", Port: 9123, Edges: []string{edge}}
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "save", Item: p}))
	saved := r.book.Current.Items[0]
	if saved.Edges[0] != edge || r.org.status.PortPool.Available(last) || r.org.mine()[0].NodeMask != 2 {
		t.Fatal("custom public port wasn't reserved on the selected relay")
	}
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "archive", Item: profile{ID: saved.ID}}))
	if !r.org.status.PortPool.Available(last) {
		t.Fatal("archived custom port stayed allocated")
	}
}

func publishFixture(t *testing.T, r *router, mode string, port int) profile {
	t.Helper()
	p := profile{Name: "test " + mode, Mode: mode, Port: port, Edges: []string{r.nodes[0].key(), r.nodes[1].key()}}
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "create", Item: p}))
	p = r.book.Current.Items[len(r.book.Current.Items)-1]
	if p.Scope != r.org.Network.Scope(r.org.ID) || len(r.org.mine()) != 1 || !p.Enabled {
		t.Fatal("missing active binding")
	}
	wait(t, func() bool {
		for _, n := range r.nodes {
			if ok, _ := n.status(p.transport()); !ok {
				return false
			}
		}
		return true
	})
	return p
}

func gameHello(dest string, port, version, state int) []byte {
	b := append([]byte{0}, put(version)...)
	b = append(b, put(len(dest))...)
	b = append(b, dest...)
	b = binary.BigEndian.AppendUint16(b, uint16(port))
	return append(b, byte(state))
}

// Like Java, everyone starts at the same endpoint. The second connection
// may only follow the game's configuration transfer, exactly once.
func simulatedPlayer(first string, port, id, version int) (net.Conn, bool, error) {
	return simulatedPlayerWithEcho(first, port, id, version, false)
}

// The WPF fixture shares a byte-for-byte echo server with its other protocols.
func simulatedPlayerWithEcho(first string, port, id, version int, echo bool) (net.Conn, bool, error) {
	name := fmt.Sprintf("player%02d", id)
	var uuid [16]byte
	binary.BigEndian.PutUint64(uuid[8:], uint64(id))
	login := append(append([]byte{0, byte(len(name))}, name...), uuid[:]...)
	next := "127.0.0.1"
	for turn := 0; turn < 2; turn++ {
		c, e := net.DialTimeout("tcp4", net.JoinHostPort(next, strconv.Itoa(port)), 3*time.Second)
		if e != nil {
			return nil, false, e
		}
		c.SetDeadline(time.Now().Add(9 * time.Second))
		bad := func(s string) (net.Conn, bool, error) { c.Close(); return nil, false, errors.New(s) }
		host := first
		if turn == 1 {
			host = next
		}
		if send(c, gameHello(host, port, version, 2+turn)) != nil || send(c, login) != nil {
			return bad("login")
		}
		response, e := frame(c, 256)
		if e != nil {
			return bad("missing reply: " + e.Error())
		}
		if echo && bytes.Equal(response, gameHello(host, port, version, 2+turn)) {
			reply, err := frame(c, 256)
			if err != nil || !bytes.Equal(reply, login) {
				return bad("changed login")
			}
			return c, turn == 1, nil
		}
		if !echo && bytes.Equal(response, append([]byte{42}, login...)) {
			return c, turn == 1, nil
		}
		success := append([]byte{2}, uuid[:]...)
		success = append(success, byte(len(name)))
		success = append(success, name...)
		success = append(success, 0)
		if version <= 767 {
			success = append(success, 0)
		}
		if turn == 1 || !bytes.Equal(response, success) || send(c, []byte{3}) != nil {
			return bad("incorrect temporary login")
		}
		to, e := frame(c, 256)
		if e != nil || !bytes.Equal(to, append(append([]byte{11, 9}, "127.0.0.2"...), put(port)...)) {
			return bad("incorrect transfer")
		}
		next = string(to[2:11])
		c.Close()
	}
	return nil, false, errors.New("redirect loop")
}

func TestOrganizationJavaOneAddress(t *testing.T) {
	r, port, stops := managedRouter(t)
	game, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	defer game.Close()
	var peers sync.WaitGroup
	peers.Go(func() {
		for {
			c, e := game.Accept()
			if e != nil {
				return
			}
			peers.Go(func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(12 * time.Second))
				_, _, s, e := handshake(c)
				if e != nil {
					return
				}
				if s == 1 {
					send(c, []byte{44})
					return
				}
				login, e := frame(c, 256)
				if e != nil {
					return
				}
				if send(c, append([]byte{42}, login...)) != nil {
					return
				}
				io.Copy(c, c)
			})
		}
	})
	p := publishFixture(t, r, "auto", game.Addr().(*net.TCPAddr).Port)
	_, shots := r.shortcuts()
	name := "rcfrp.127-0-0-1.sslip.io"
	if len(shots) != 1 || shots[0].Address != fmt.Sprintf("%s:%d", name, port) {
		t.Fatal("unexpected initial address")
	}
	type result struct {
		net.Conn
		moved bool
		err   error
	}
	results := make(chan result, 30)
	start := make(chan struct{})
	for i := range 30 {
		go func() { <-start; c, m, e := simulatedPlayer(name, port, i, 766+i%10); results <- result{c, m, e} }()
	}
	close(start)
	var online []net.Conn
	moved := 0
	for range 30 {
		z := <-results
		if z.err != nil {
			t.Error(z.err)
			continue
		}
		if z.moved {
			moved++
		}
		online = append(online, z.Conn)
		t.Cleanup(func() { z.Conn.Close() })
	}
	if moved != 15 || len(online) != 30 || r.nodes[0].active.Load() != 15 || r.nodes[1].active.Load() != 15 {
		t.Fatalf("players %d, moved %d, sessions %d/%d", len(online), moved, r.nodes[0].active.Load(), r.nodes[1].active.Load())
	}
	probe, e := net.DialTimeout("tcp4", r.nodes[0].key(), 3*time.Second)
	check(t, e)
	probe.SetDeadline(time.Now().Add(4 * time.Second))
	check(t, send(probe, gameHello(name, port, 775, 1)))
	pong, e := frame(probe, 64)
	check(t, e)
	probe.Close()
	if !bytes.Equal(pong, []byte{44}) {
		t.Fatal("server list probe redirected")
	}
	for i, c := range online {
		msg := bytes.Repeat([]byte{byte(i + 1)}, 4096)
		_, e = c.Write(msg)
		check(t, e)
		out := make([]byte, len(msg))
		_, e = io.ReadFull(c, out)
		check(t, e)
		if !bytes.Equal(msg, out) {
			t.Fatal("session data corrupted")
		}
	}
	t.Log("30 concurrent Java protocol logins to ONE address, 15 direct + 15 native transfers, 30 distinct bidirectional payloads, status probe passed")
	for _, c := range online {
		c.Close()
	}
	wait(t, func() bool { return len(r.slots) == 0 })
	// Unsupported versions must stay on the initial connection even when busy.
	r.mu.Lock()
	r.nodes[0].rate = 90
	r.mu.Unlock()
	for _, v := range []int{765, 776} {
		c, redirected, e := simulatedPlayer(name, port, v, v)
		check(t, e)
		c.Close()
		if redirected {
			t.Fatal("unsupported protocol transferred")
		}
	}
	stops[1]()
	wait(t, func() bool { return !r.nodes[1].up() })
	c, redirected, e := simulatedPlayer(name, port, 31, 775)
	check(t, e)
	c.Close()
	if redirected {
		t.Fatal("routed to offline node")
	}
	check(t, r.apply(change{Action: "archive", Version: r.book.Current.Version, Item: p}))
	if len(r.org.mine()) != 0 || r.org.status.Next != port {
		t.Fatal("quota did not return")
	}
	game.Close()
	peers.Wait()
	t.Log("unknown protocols and offline secondary stayed on first relay, archive released the shared port")
}

func TestOrganizationRouterTCPUDP(t *testing.T) {
	for _, proto := range []string{"tcp", "udp"} {
		t.Run(proto, func(t *testing.T) {
			r, _, _ := managedRouter(t)
			var port int
			if proto == "tcp" {
				l, e := net.Listen("tcp4", "127.0.0.1:0")
				check(t, e)
				defer l.Close()
				port = l.Addr().(*net.TCPAddr).Port
				go func() {
					for {
						c, e := l.Accept()
						if e != nil {
							return
						}
						go func() { defer c.Close(); io.Copy(c, c) }()
					}
				}()
			} else {
				l, e := net.ListenPacket("udp4", "127.0.0.1:0")
				check(t, e)
				defer l.Close()
				port = l.LocalAddr().(*net.UDPAddr).Port
				go func() {
					b := make([]byte, 65507)
					for {
						n, a, e := l.ReadFrom(b)
						if e != nil {
							return
						}
						l.WriteTo(b[:n], a)
					}
				}()
			}
			p := publishFixture(t, r, proto, port)
			for i, n := range r.nodes {
				c, e := net.DialTimeout(proto+"4", n.key(), 2*time.Second)
				check(t, e)
				c.SetDeadline(time.Now().Add(3 * time.Second))
				for _, size := range []int{1, 4096, 31000} {
					payload := bytes.Repeat([]byte{byte(i + 1)}, size)
					_, e = c.Write(payload)
					check(t, e)
					recv := make([]byte, len(payload))
					_, e = io.ReadFull(c, recv)
					check(t, e)
					if !bytes.Equal(payload, recv) {
						t.Fatal("payload differs")
					}
				}
				c.Close()
				wait(t, func() bool {
					const total = 1 + 4096 + 31000
					if proto == "udp" {
						return n.udpReceived.Load() == total && n.udpBytes.Load() == total
					}
					return n.received.Load() == total && n.bytes.Load() == total
				})
			}
			check(t, r.apply(change{Action: "stop", Item: p, Version: r.book.Current.Version}))
			wait(t, func() bool { return len(r.slots) == 0 })
			if len(r.org.mine()) != 1 {
				t.Fatal("pause must retain a port")
			}
			check(t, r.apply(change{Action: "start", Item: p, Version: r.book.Current.Version}))
			wait(t, func() bool { ok, _ := r.nodes[0].status(proto); return ok })
			check(t, r.refreshOrg(t.Context()))
			if !r.nodes[0].managed.link.Load().ready.Load() {
				t.Fatal("status read interrupted link")
			}
			check(t, r.org.client.Logout(t.Context(), r.org.Session))
			if !errors.Is(r.refreshOrg(t.Context()), cluster.ErrSession) || len(r.nodes) > 0 || r.org.Session != "" {
				t.Fatal("revocation did not invalidate login")
			}
			w := httptest.NewRecorder()
			r.status(w, httptest.NewRequest("GET", "http://127.0.0.1:17890/status?full=1", nil))
			if strings.Contains(w.Body.String(), p.Name) || strings.Contains(w.Body.String(), p.Scope) {
				t.Fatal("stale profile visible after logout")
			}
			if r.apply(change{Action: "archive", Version: r.book.Current.Version, Item: p}) == nil {
				t.Fatal("archive other account")
			}
			r.nodes = []*edge{{host: "127.0.0.1", port: 28001, up: func() bool { return true }}}
			check(t, r.apply(change{Action: "create", Version: r.book.Current.Version, Item: profile{Name: "local", Port: 23456, Mode: "tcp", Edges: []string{r.nodes[0].key()}}}))
			if len(r.book.Current.Items) != 2 {
				t.Fatal("hidden items lost")
			}
			check(t, r.apply(change{Action: "restore", Version: r.book.Current.Version, Restore: 1}))
			if len(r.book.Current.Items) != 1 || r.book.Current.Items[0].ID != p.ID || !r.book.Current.Items[0].Enabled {
				t.Fatal("cross-account restore")
			}
		})
	}
}
func TestPlayerAddress(t *testing.T) {
	n := &edge{host: "192.0.2.12", port: 25565}
	if playerAddress(n) != "rcfrp.192-0-2-12.sslip.io" {
		t.Fatal("default port")
	}
	n.port = 28800
	if playerAddress(n) != "rcfrp.192-0-2-12.sslip.io:28800" {
		t.Fatal("custom port")
	}
}

func TestOrganizationJavaInterop(t *testing.T) {
	if os.Getenv("RCFRP_TEST_JAVA") != "1" {
		t.Skip("install the optional PrismarineJS dependencies and set RCFRP_TEST_JAVA=1")
	}
	file, e := filepath.Abs("../../scripts/java-protocol.cjs")
	check(t, e)
	r, port, _ := managedRouter(t)
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", file)
	cmd.Stderr = os.Stderr
	input, e := cmd.StdinPipe()
	check(t, e)
	output, e := cmd.StdoutPipe()
	check(t, e)
	check(t, cmd.Start())
	scan := bufio.NewScanner(output)
	if !scan.Scan() {
		t.Fatal("PrismarineJS did not start", cmd.Wait())
	}
	target, e := strconv.Atoi(scan.Text())
	check(t, e)
	p := publishFixture(t, r, "auto", target)
	_, e = fmt.Fprintln(input, port)
	check(t, e)
	input.Close()
	good := false
	for scan.Scan() {
		t.Log(scan.Text())
		good = good || strings.Contains(scan.Text(), "30 players")
	}
	check(t, scan.Err())
	check(t, cmd.Wait())
	if !good {
		t.Fatal("missing compatibility report")
	}
	check(t, r.apply(change{Action: "archive", Item: p, Version: r.book.Current.Version}))
}
