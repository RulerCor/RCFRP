// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"fmt"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"
)

func visitorRouter(t *testing.T) *router {
	t.Helper()
	r := &router{slots: make(chan struct{}, 128)}
	check(t, r.openLibrary(filepath.Join(t.TempDir(), "library.json"), nil))
	t.Cleanup(r.closeAccess)
	return r
}
func TestVisitorLoadAndFailover(t *testing.T) {
	r := visitorRouter(t)
	var hosts []net.Listener
	var targets []string
	for i := range 2 {
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		check(t, e)
		hosts = append(hosts, ln)
		targets = append(targets, ln.Addr().String())
		defer ln.Close()
		go func() {
			for {
				c, e := ln.Accept()
				if e != nil {
					return
				}
				go func() { defer c.Close(); c.Write([]byte{byte(i)}); io.Copy(c, c) }()
			}
		}()
	}
	temp, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	p := profile{Name: "Visitor", Mode: "access-tcp", Port: temp.Addr().(*net.TCPAddr).Port, Edges: targets}
	temp.Close()
	check(t, r.apply(change{Version: 1, Action: "create", Item: p}))
	p = r.book.Current.Items[0]
	a := r.access[p.ID]
	if a == nil || !a.status().Bound || len(r.nodes) != 0 {
		t.Fatal("visitor requires relay account")
	}
	connect := func() (net.Conn, byte) {
		c, e := net.DialTimeout("tcp4", p.target(), time.Second)
		check(t, e)
		t.Cleanup(func() { c.Close() })
		c.SetDeadline(time.Now().Add(8 * time.Second))
		var tag [1]byte
		_, e = io.ReadFull(c, tag[:])
		check(t, e)
		return c, tag[0]
	}
	var count [2]int
	var streams []net.Conn
	for range 30 {
		c, i := connect()
		count[i]++
		streams = append(streams, c)
	}
	if count != [2]int{15, 15} {
		t.Fatalf("distribution %v", count)
	}
	hosts[0].Close()
	for range 4 {
		_, i := connect()
		if i != 1 {
			t.Fatal("failover")
		}
	}
	if a.status().Paths[0].Failures == 0 {
		t.Fatal("missing observed failure")
	}
	check(t, r.apply(change{Version: 2, Action: "stop", Item: p}))
	if c, e := net.DialTimeout("tcp4", p.target(), time.Second); e == nil {
		c.Close()
		t.Fatal("paused listener")
	}
	test := streams[0]
	_, e = test.Write([]byte("active"))
	check(t, e)
	got := make([]byte, 6)
	_, e = io.ReadFull(test, got)
	check(t, e)
	if string(got) != "active" {
		t.Fatal("in-flight stream changed")
	}
}
func TestVisitorDatagramAffinity(t *testing.T) {
	r := visitorRouter(t)
	var endpoints []string
	for i := range 2 {
		ln, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		check(t, e)
		defer ln.Close()
		endpoints = append(endpoints, ln.LocalAddr().String())
		go func() {
			var b [128]byte
			for {
				_, addr, e := ln.ReadFromUDP(b[:])
				if e != nil {
					return
				}
				ln.WriteToUDP([]byte{byte(i)}, addr)
			}
		}()
	}
	temp, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	check(t, e)
	p := profile{Name: "voice", Port: temp.LocalAddr().(*net.UDPAddr).Port, Mode: "access-udp", Edges: endpoints}
	temp.Close()
	check(t, r.apply(change{Version: 1, Action: "create", Item: p}))
	var count [2]int
	for range 6 {
		c, e := net.Dial("udp4", p.target())
		check(t, e)
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		var original byte
		for j := range 3 {
			_, e = c.Write([]byte("packet"))
			check(t, e)
			var tag [1]byte
			_, e = c.Read(tag[:])
			check(t, e)
			if j == 0 {
				original = tag[0]
				count[original]++
			} else if tag[0] != original {
				t.Fatal("peer switched")
			}
		}
	}
	if count != [2]int{3, 3} {
		t.Fatal(count)
	}
	check(t, r.apply(change{Version: 2, Action: "stop", Item: r.book.Current.Items[0]}))
	wait(t, func() bool { return len(r.slots) == 0 })
}
func TestVisitorGuards(t *testing.T) {
	p := profile{ID: "v", Enabled: true, Name: "visitor", Mode: "access-tcp", Port: 3333}
	for _, ep := range []string{"127.0.0.1:17890", "127.0.0.1:3333", "url.example:3333", "0.0.0.0:8000", "224.0.0.1:2222", "169.254.169.254:80"} {
		p.Edges = []string{ep}
		if validate([]profile{p}) == nil {
			t.Fatal(ep)
		}
	}
	p.Edges = []string{"192.0.2.33:8443"}
	q := p
	q.ID = "x"
	q.Mode = "tcp"
	q.Edges = []string{fmt.Sprint("127.0.0.1:", 9991)}
	if validate([]profile{p, q}) == nil {
		t.Fatal("circular service mapping")
	}
}
