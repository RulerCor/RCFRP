// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setupLibrary(t *testing.T) *router {
	r := &router{slots: make(chan struct{}, 64)}
	for i := range 2 {
		r.nodes = append(r.nodes, &edge{host: "127.0.0.1", port: 28001 + i, up: func() bool { return true }})
	}
	check(t, r.openLibrary(filepath.Join(t.TempDir(), "rcfrp-library.json"), []profile{{ID: "default", Name: "demo", Port: 25565, Mode: "auto", Enabled: true, Edges: []string{r.nodes[0].key(), r.nodes[1].key()}}}))
	return r
}
func TestLibraryLifecycle(t *testing.T) {
	r := setupLibrary(t)
	do := func(action string, p profile) {
		check(t, r.apply(change{Version: r.book.Current.Version, Action: action, Item: p}))
	}
	p := profile{Name: "test", Mode: "tcp", Port: 12345, Edges: []string{r.nodes[0].key()}, Enabled: true}
	do("save", p)
	p = r.book.Current.Items[1]
	if p.Enabled || p.ID == "" {
		t.Fatal("import must be paused")
	}
	if r.apply(change{Version: 2, Action: "start", Item: p}) == nil {
		t.Fatal("stole an active port")
	}
	first := r.book.Current.Items[0]
	first.Edges = []string{r.nodes[1].key()}
	do("save", first)
	do("start", p)
	if target, _ := r.route(r.nodes[0]); target.ID != p.ID {
		t.Fatal("routing")
	}
	if target, _ := r.route(r.nodes[1]); target.ID != first.ID {
		t.Fatal("wrong target")
	}
	if r.apply(change{Version: 3, Action: "archive", Item: p}) == nil {
		t.Fatal("stale update")
	}
	do("archive", p)
	if _, ok := r.route(r.nodes[0]); ok {
		t.Fatal("archived route still open")
	}
	do("unarchive", p)
	if r.book.Current.Items[1].Enabled {
		t.Fatal("unarchive should not expose port")
	}
	check(t, r.apply(change{Version: 6, Action: "restore", Restore: 1}))
	if len(r.book.Current.Items) != 1 || len(r.book.Current.Items[0].Edges) != 2 || r.book.Current.Version != 7 {
		t.Fatal("restore")
	}
	other := router{nodes: r.nodes}
	check(t, other.openLibrary(r.path, nil))
	if other.book.Current.Version != 7 || other.book.Current.Items[0].Port != 25565 {
		t.Fatal("reload")
	}
	prev := router{nodes: r.nodes}
	check(t, prev.openLibrary(r.path+".bak", nil))
	if prev.book.Current.Version != 6 {
		t.Fatal("backup")
	}
	for range 26 {
		do("stop", first)
		do("start", first)
	}
	if len(r.book.History) != 50 {
		t.Fatal("retention")
	}
}
func TestStorageFailure(t *testing.T) {
	r := setupLibrary(t)
	path := r.path
	r.path = filepath.Join(path, "missing")
	if r.apply(change{Version: 1, Action: "stop", Item: profile{ID: "default"}}) == nil || !r.book.Current.Items[0].Enabled {
		t.Fatal("must not mutate before commit")
	}
	check(t, os.WriteFile(path, []byte("corrupt"), 0600))
	if r.openLibrary(path, nil) == nil {
		t.Fatal("silently replaced broken file")
	}
	raw, e := os.ReadFile(path)
	check(t, e)
	if string(raw) != "corrupt" {
		t.Fatal("overwrote corrupt file")
	}
}
func TestManagementBoundary(t *testing.T) {
	r := setupLibrary(t)
	for _, v := range []struct {
		origin, token string
		code          int
	}{
		{"http://other.invalid", r.nonce, 403}, {"http://127.0.0.1:17890", "wrong", 403}, {"http://127.0.0.1:17890", r.nonce, 204}} {
		b, _ := json.Marshal(change{Version: 1, Action: "stop", Item: profile{ID: "default"}})
		req := httptest.NewRequest("POST", "http://127.0.0.1:17890/change", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", v.origin)
		req.Header.Set("X-Rcfrp", v.token)
		w := httptest.NewRecorder()
		r.status(w, req)
		if w.Code != v.code {
			t.Fatal(w.Code)
		}
	}
	p := r.book.Current.Items[0]
	p.Port = 17890
	if r.apply(change{Version: 2, Action: "save", Item: p}) == nil {
		t.Fatal("recursive exposure")
	}
}
func TestGenericStreamAndDrain(t *testing.T) {
	r := setupLibrary(t)
	ls, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	defer ls.Close()
	port := ls.Addr().(*net.TCPAddr).Port
	if l := listening(); l != nil && !l[port] {
		t.Fatal("live port not visible")
	}
	p := r.book.Current.Items[0]
	p.Mode = "tcp"
	p.Port = port
	check(t, r.apply(change{Version: 1, Action: "save", Item: p}))
	go func() {
		c, e := ls.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.Write([]byte("hello"))
		io.Copy(c, c)
	}()
	a, b := net.Pipe()
	defer b.Close()
	b.SetDeadline(time.Now().Add(5 * time.Second))
	go r.serve(r.nodes[0], a)
	got := make([]byte, 5)
	_, e = io.ReadFull(b, got)
	check(t, e)
	if string(got) != "hello" {
		t.Fatal("server first protocol")
	}
	check(t, r.apply(change{Version: 2, Action: "stop", Item: p}))
	payload := bytes.Repeat([]byte{0, 255, 128, 1}, 65536)
	go b.Write(payload)
	out := make([]byte, len(payload))
	_, e = io.ReadFull(b, out)
	check(t, e)
	if !bytes.Equal(payload, out) {
		t.Fatal("corruption")
	}
	c, d := net.Pipe()
	defer d.Close()
	go r.serve(r.nodes[0], c)
	d.SetDeadline(time.Now().Add(time.Second))
	if _, e = d.Read(got); e != io.EOF {
		t.Fatal("paused tunnel accepted")
	}
}

func TestActivityRetention(t *testing.T) {
	r := setupLibrary(t)
	r.sample(1)
	if len(r.events) != 2 {
		t.Fatal("missing registrations")
	}
	r.sample(1)
	if len(r.events) != 2 {
		t.Fatal("duplicate records")
	}
	for range 80 {
		r.nodes[0].info.unreachable.Add(1)
		r.sample(1)
	}
	if len(r.events) != 64 || r.events[63].Level != "warn" {
		t.Fatal("retention or severity")
	}
}
