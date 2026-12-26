// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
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

func TestPairingWorkflow(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &router{ctx: ctx, slots: make(chan struct{}, 64)}
	check(t, r.openLibrary("rcfrp-library.json", nil))
	post := func(path string, body []byte) *httptest.ResponseRecorder {
		q := httptest.NewRequest("POST", "http://127.0.0.1:17890/"+path, bytes.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Origin", "http://127.0.0.1:17890")
		q.Header.Set("X-Rcfrp", r.nonce)
		w := httptest.NewRecorder()
		r.status(w, q)
		return w
	}
	out := post("generate", []byte(`{"Name":"Example","Hosts":"127.0.0.1","Control":19641,"Public":29641}`))
	if out.Code != 200 {
		t.Fatal(out.Code)
	}
	z, e := zip.NewReader(bytes.NewReader(out.Body.Bytes()), int64(out.Body.Len()))
	check(t, e)
	var raw []byte
	check(t, os.Mkdir("server-1", 0700))
	for _, f := range z.File {
		file, e := f.Open()
		check(t, e)
		b, e := io.ReadAll(file)
		file.Close()
		check(t, e)
		if f.Name == "client.rcfrp" {
			raw = b
			continue
		}
		if !strings.HasPrefix(f.Name, "server-1/") || !filepath.IsLocal(f.Name) {
			t.Fatal("unexpected entry")
		}
		if f.Name == "server-1/frps.toml" {
			b = append([]byte("bindAddr = \"127.0.0.1\"\n"), b...)
		}
		check(t, os.WriteFile(f.Name, b, 0600))
	}
	var pair network
	check(t, json.Unmarshal(raw, &pair))
	if !pair.valid() || bytes.Contains(raw, []byte("PRIVATE KEY")) {
		t.Fatal("pairing file")
	}
	changed := pair.Nodes[0]
	changed.Host = "192.0.2.8"
	bad := network{1, "X", []nodeSpec{changed}}
	if bad.valid() {
		t.Fatal("accepted wrong certificate")
	}
	if post("join", raw).Code != 204 || post("join", raw).Code != 400 {
		t.Fatal("join or duplicate rejection")
	}
	isolated := httptest.NewRecorder()
	r.status(isolated, httptest.NewRequest("GET", "http://127.0.0.1:17890/status?full=1", nil))
	if strings.Contains(isolated.Body.String(), pair.Nodes[0].Token) || len(r.book.Current.Items) > 0 {
		t.Fatal("credentials or automatic exposure")
	}
	exe := os.Getenv("SMART_TEST_FRPS")
	if exe == "" {
		return
	}
	cmd := exec.CommandContext(ctx, exe, "-c", "frps.toml")
	allowTestRCULaunch(t, cmd)
	cmd.Dir = "server-1"
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stdout
	check(t, cmd.Start())
	defer func() { cancel(); cmd.Wait() }()
	if r.nodes[0].up() {
		t.Fatal("registered a listener before activation")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	defer l.Close()
	go func() {
		c, e := l.Accept()
		if e == nil {
			defer c.Close()
			io.Copy(c, c)
		}
	}()
	p := profile{Name: "Preview", Mode: "tcp", Port: l.Addr().(*net.TCPAddr).Port, Edges: []string{r.nodes[0].key()}}
	check(t, r.apply(change{Version: 1, Action: "save", Item: p}))
	check(t, r.apply(change{Version: 2, Action: "start", Item: r.book.Current.Items[0]}))
	wait(t, r.nodes[0].up)
	c, e := net.DialTimeout("tcp", p.Edges[0], time.Second)
	check(t, e)
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	msg := []byte("RCFRP TCP test")
	_, e = c.Write(msg)
	check(t, e)
	reply := make([]byte, len(msg))
	_, e = io.ReadFull(c, reply)
	check(t, e)
	if !bytes.Equal(reply, msg) {
		t.Fatal("echo failed")
	}
}
