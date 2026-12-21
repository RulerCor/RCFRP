// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func publisher(t *testing.T) (*router, profile, accessFile) {
	t.Helper()
	r := setupLibrary(t)
	p := r.book.Current.Items[0]
	p.Mode = "balanced"
	p.Allow = []string{"127.0.0.1"}
	check(t, r.apply(change{Version: 1, Action: "save", Item: p}))
	f, e := r.share(p.ID, 2)
	check(t, e)
	return r, p, f
}
func TestRoutePublicFileAndBackup(t *testing.T) {
	r, p, f := publisher(t)
	if f.Schema != 2 || f.Protocol != "balanced" || f.Certificate == "" {
		t.Fatal("missing identity")
	}
	b, e := json.Marshal(f)
	check(t, e)
	for _, word := range []string{"Token", "PRIVATE", "Host", "25565", "Allow", "Proxy", "ID"} {
		if bytes.Contains(b, []byte(`"`+word+`"`)) {
			t.Fatal("unexpected field", word)
		}
	}
	path := filepath.Join(filepath.Dir(r.path), "test.rcroute")
	check(t, os.WriteFile(path, b, 0600))
	raw, e := readImport(path)
	check(t, e)
	if !bytes.Equal(raw, b) {
		t.Fatal("access file changed")
	}
	if _, e = parseAccessFile(append([]byte(`{"Token":"bad",`), b[1:]...)); e == nil {
		t.Fatal("accepted extra credentials")
	}
	if _, shortcuts := r.shortcuts(); len(shortcuts) != 1 || shortcuts[0].Address != "" {
		t.Fatal("offered an unusable direct address")
	}
	for _, op := range []string{"archive", "unarchive", "start"} {
		check(t, r.apply(change{Version: r.book.Current.Version, Action: op, Item: p}))
	}
	copy := &router{nodes: r.nodes}
	check(t, copy.openLibrary(r.path, nil))
	second, e := copy.share(p.ID, 5)
	check(t, e)
	if second.Certificate != f.Certificate {
		t.Fatal("changed after restore")
	}
	f.Protocol = "tcp"
	if f.validate() == nil {
		t.Fatal("downgraded v2")
	}
	f.Protocol = "balanced"
	f.Schema = 1
	if f.validate() == nil {
		t.Fatal("v1 accepted handshake")
	}
	f.Schema = 2
	f.Endpoints = f.Endpoints[:1]
	if f.validate() == nil {
		t.Fatal("single endpoint")
	}
	check(t, os.WriteFile(r.identityPath(p.ID), []byte("damaged"), 0600))
	broken := &router{nodes: r.nodes}
	check(t, broken.openLibrary(r.path, nil))
	if _, ok := broken.route(r.nodes[0]); ok {
		t.Fatal("live despite damaged identity")
	}
	check(t, broken.apply(change{Version: 5, Action: "save", Item: profile{Name: "extra", Mode: "udp", Port: 5555, Edges: p.Edges}}))
	check(t, broken.apply(change{Version: 6, Action: "stop", Item: p}))
	if broken.apply(change{Version: 7, Action: "start", Item: p}) == nil {
		t.Fatal("started without key")
	}
}

func TestRouteTicketScope(t *testing.T) {
	r, p, _ := publisher(t)
	a, b := r.nodes[0], r.nodes[1]
	a.active.Store(3)
	next, k, ok := r.assign(a, p, r.book, routeSelect, routeTicket{})
	if next != b || !ok || len(r.reservations) != 1 {
		t.Fatal("selection")
	}
	if _, _, ok = r.assign(a, p, r.book, routeClaim, k); ok {
		t.Fatal("wrong edge")
	}
	if _, _, ok = r.assign(b, p, r.book, routeClaim, k); !ok {
		t.Fatal("correct edge")
	}
	if _, _, ok = r.assign(b, p, r.book, routeClaim, k); ok {
		t.Fatal("replay")
	}
	_, k, ok = r.assign(a, p, r.book, routeSelect, routeTicket{})
	if !ok {
		t.Fatal("second offer")
	}
	a.active.Store(0)
	b.active.Store(0)
	if r.quiet(time.Now(), true) {
		t.Fatal("restart while offer outstanding")
	}
	if !r.quiet(time.Now().Add(9*time.Second), true) {
		t.Fatal("stale offer")
	}
	if _, _, ok = r.assign(b, p, r.book, routeClaim, k); ok {
		t.Fatal("expired")
	}
}

func TestRoutePinnedIdentityAndFallback(t *testing.T) {
	r, p, f := publisher(t)
	accept := func() net.Listener {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		check(t, e)
		t.Cleanup(func() { l.Close() })
		return l
	}
	app, relay, dropped := accept(), accept(), accept()
	count := make(chan struct{}, 5)
	go func() {
		for {
			c, e := app.Accept()
			if e != nil {
				return
			}
			count <- struct{}{}
			c.Write([]byte("HELLO"))
			c.Close()
		}
	}()
	a, b := r.nodes[0], r.nodes[1]
	a.port = relay.Addr().(*net.TCPAddr).Port
	b.port = dropped.Addr().(*net.TCPAddr).Port
	dropped.Close()
	p.Port = app.Addr().(*net.TCPAddr).Port
	p.Edges = []string{a.key(), b.key()}
	check(t, r.apply(change{Version: 2, Action: "save", Item: p}))
	a.active.Store(10)
	go func() {
		for {
			c, e := relay.Accept()
			if e != nil {
				return
			}
			go r.stream(a, c, "127.0.0.1", 31234)
		}
	}()
	other, e := r.loadIdentity("different")
	check(t, e)
	bad, e := visitorConfig(other.public)
	check(t, e)
	if conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", a.key(), bad); err == nil {
		conn.Close()
		t.Fatal("trusted unrelated route")
	}
	good, e := visitorConfig(f.Certificate)
	check(t, e)
	probe, e := tls.Dial("tcp", a.key(), good)
	check(t, e)
	probe.SetDeadline(time.Now().Add(2 * time.Second))
	_, e = probe.Write(append([]byte{routeStay}, make([]byte, 16)...))
	check(t, e)
	var ack [1]byte
	_, e = io.ReadFull(probe, ack[:])
	check(t, e)
	if ack[0] != routeReady {
		t.Fatal("not ready")
	}
	probe.Close()
	// All other endpoints except the first are unavailable. The fallback path
	// must still deliver an application greeting before any request bytes.
	v := &access{r: r, ctx: t.Context(), cfg: profile{Mode: "access-balanced"}, tlsConfig: good}
	for _, k := range p.Edges {
		v.paths = append(v.paths, &accessPath{pathStats: pathStats{Address: k}})
	}
	if v.reserveExact("192.0.2.1:9999") != nil {
		t.Fatal("unlisted target")
	}
	path, c := v.dialBalanced()
	if c == nil || path.Address != a.key() {
		t.Fatal("fallback unavailable")
	}
	defer c.Close()
	defer v.done(path)
	c.SetDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 5)
	_, e = io.ReadFull(c, buf)
	check(t, e)
	if string(buf) != "HELLO" || len(count) != 1 || v.status().Paths[1].Failures != 1 {
		t.Fatal("backend opened early or failed over incorrectly")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.reservations) != 0 {
		t.Fatal("stale reservation")
	}
	if _, e := routeLeaf(strings.Repeat("!", 12)); e == nil {
		t.Fatal("bad certificate")
	}
}
