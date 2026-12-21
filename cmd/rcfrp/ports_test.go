// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"testing"
	"time"
)

func discoverLocal(t *testing.T, r *router, host, proto string, port int) localService {
	t.Helper()
	q := httptest.NewRequest("POST", "http://127.0.0.1:17890/services", bytes.NewBufferString("{}"))
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("Origin", "http://127.0.0.1:17890")
	q.Header.Set("X-Rcfrp", r.nonce)
	w := httptest.NewRecorder()
	r.status(w, q)
	var services []localService
	check(t, json.Unmarshal(w.Body.Bytes(), &services))
	for _, s := range services {
		if s.Host == host && s.Protocol == proto && s.Port == port {
			return s
		}
	}
	t.Fatalf("missing %s service %s %d", proto, host, port)
	return localService{}
}

func TestQuickStartRechecksListener(t *testing.T) {
	r := setupLibrary(t)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	s := discoverLocal(t, r, "", "tcp", port)
	p := profile{Name: "test", Port: port, Mode: "tcp", Edges: []string{r.nodes[0].key()}}
	p.ID = r.book.Current.Items[0].ID
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "save", Item: p}))
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "stop", Item: p}))
	cmd := change{Version: r.book.Current.Version, Action: "start", Item: p, Detected: &s}
	check(t, r.apply(cmd))
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "stop", Item: p}))
	cmd.Version = r.book.Current.Version
	old := s.Process
	s.Process += ".other"
	if r.apply(cmd) == nil {
		t.Fatal("accepted changed service owner")
	}
	s.Process = old
	check(t, l.Close())
	if r.apply(cmd) == nil || r.book.Current.Version != cmd.Version {
		t.Fatal("accepted closed service")
	}
}

func TestIPv6LoopbackRelay(t *testing.T) {
	tcp, e := net.Listen("tcp6", "[::1]:0")
	if e != nil {
		t.Skip("IPv6 loopback unavailable")
	}
	defer tcp.Close()
	udp, e := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	check(t, e)
	defer udp.Close()
	r := loopbackNetwork(t)
	n := r.nodes[0]
	for _, proto := range []string{"tcp", "udp"} {
		port := tcp.Addr().(*net.TCPAddr).Port
		if proto == "udp" {
			port = udp.LocalAddr().(*net.UDPAddr).Port
		}
		detected := discoverLocal(t, r, "::1", proto, port)
		p := profile{Name: "IPv6 " + proto, Mode: proto, Host: "::1", Port: port, Edges: []string{n.key()}}
		check(t, r.apply(change{Version: r.book.Current.Version, Action: "create", Item: p, Detected: &detected}))
		if !localStates(r.book.Current.Items, proto, "::1")[port] {
			t.Fatal("missing local status")
		}
		wait(t, func() bool { ok, _ := n.status(proto); return ok })
	}
	go func() {
		c, e := tcp.Accept()
		if e == nil {
			defer c.Close()
			c.Write([]byte("tcp"))
		}
	}()
	go func() {
		var b [3]byte
		_, a, e := udp.ReadFromUDP(b[:])
		if e == nil {
			udp.WriteToUDP(b[:], a)
		}
	}()
	for _, proto := range []string{"tcp", "udp"} {
		c, e := net.DialTimeout(proto+"4", n.key(), 3*time.Second)
		check(t, e)
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		if proto == "udp" {
			_, e = c.Write([]byte("udp"))
			check(t, e)
		}
		var b [3]byte
		_, e = io.ReadFull(c, b[:])
		check(t, e)
		if string(b[:]) != proto {
			t.Fatal("wrong backend")
		}
	}
}
