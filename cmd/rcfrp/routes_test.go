// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDomainAndSourcePolicy(t *testing.T) {
	p := profile{ID: "a", Name: "demo", Mode: "http", Domain: "demo.example.com", Port: 80, Host: "10.0.0.3", Allow: []string{"10.0.0.0/8", "::1", "192.0.2.1"}, Enabled: true, Edges: []string{"a:8080"}}
	check(t, validate([]profile{p}))
	if p.target() != "10.0.0.3:80" || !p.permits("10.3.0.9") || !p.permits("::1") || !p.permits("::ffff:192.0.2.1") || p.permits("198.51.100.3") || p.permits("") {
		t.Fatal("address check")
	}
	for _, f := range []func(*profile){
		func(x *profile) { x.Host = "169.254.169.254" },
		func(x *profile) { x.Host = "svc.invalid" },
		func(x *profile) { x.Port = 17890 },
		func(x *profile) { x.Allow = []string{"192.0.2.5/24"} },
		func(x *profile) { x.Domain = "*.example.org" },
		func(x *profile) { x.Domain = "127.0.0.1" },
		func(x *profile) { x.Domain = "http://example.org" },
		func(x *profile) { x.Mode = "udp" },
	} {
		bad := p
		f(&bad)
		if validate([]profile{bad}) == nil {
			t.Fatalf("invalid profile %+v", bad)
		}
	}
	q := p
	q.ID = "b"
	if validate([]profile{p, q}) == nil {
		t.Fatal("duplicate domain")
	}
	q.Domain = "api.example.com"
	check(t, validate([]profile{p, q}))
	q.Mode = "https"
	if validate([]profile{p, q}) == nil {
		t.Fatal("overlap TLS and plaintext")
	}
	q.Domain = ""
	q.Mode = "udp"
	check(t, validate([]profile{p, q}))
	if validPorts(13000, 13001, []int{13002, 13000}) || validPorts(13000, 13001, []int{13001}) {
		t.Fatal("reserved port")
	}
}

func loopbackNetwork(t *testing.T) *router {
	t.Helper()
	exe := os.Getenv("SMART_TEST_FRPS")
	if exe == "" {
		t.Skip("set SMART_TEST_FRPS")
	}
	t.Chdir(t.TempDir())
	// The same test endpoint serves TCP and UDP. Reserving TCP alone can
	// select an existing datagram socket, even on the loopback interface.
	var listeners []io.Closer
	release := func() {
		for _, l := range listeners {
			l.Close()
		}
		listeners = nil
	}
	t.Cleanup(release)
	port := func() int {
		for range 32 {
			l, e := net.Listen("tcp4", "127.0.0.1:0")
			check(t, e)
			u, e := net.ListenPacket("udp4", l.Addr().String())
			if e != nil {
				l.Close()
				continue
			}
			listeners = append(listeners, l, u)
			return l.Addr().(*net.TCPAddr).Port
		}
		t.Fatal("no loopback port available for both TCP and UDP")
		return 0
	}
	check(t, createNetwork(".", "Integration", "127.0.0.1", port(), port(), port(), port()))
	raw, e := os.ReadFile("client.rcfrp")
	check(t, e)
	var pair network
	check(t, json.Unmarshal(raw, &pair))
	if !pair.valid() || len(pair.Nodes[0].Ports) != 2 {
		t.Fatal("invalid grant")
	}
	cfg, e := os.ReadFile("server-1/frps.toml")
	check(t, e)
	check(t, os.WriteFile("server-1/frps.toml", append([]byte("bindAddr = \"127.0.0.1\"\n"), cfg...), 0600))
	ctx, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(ctx, exe, "-c", "frps.toml")
	allowTestRCULaunch(t, cmd)
	cmd.Dir = "server-1"
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stdout
	release()
	check(t, cmd.Start())
	t.Cleanup(func() { cancel(); cmd.Wait() })
	r := &router{ctx: ctx, slots: make(chan struct{}, 256)}
	check(t, r.openLibrary("rcfrp-library.json", nil))
	check(t, r.join(pair))
	if len(r.nodes) != 3 || len(r.nodes[0].relay.requested) != 0 {
		t.Fatal("unrequested listener")
	}
	return r
}

func TestUniversalRelay(t *testing.T) {
	r := loopbackNetwork(t)
	a, b, c := r.nodes[0], r.nodes[1], r.nodes[2]
	create := func(mode, domain string, port int, n *edge) profile {
		p := profile{Name: "Test " + mode, Mode: mode, Host: "127.0.0.1", Domain: domain, Port: port, Allow: []string{"127.0.0.1"}, Edges: []string{n.key()}}
		check(t, r.apply(change{Version: r.book.Current.Version, Action: "create", Item: p}))
		return r.book.Current.Items[len(r.book.Current.Items)-1]
	}
	datagrams, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	check(t, e)
	defer datagrams.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			size, peer, e := datagrams.ReadFromUDP(buf)
			if e != nil {
				return
			}
			datagrams.WriteToUDP(buf[:size], peer)
		}
	}()
	udp := create("udp", "", datagrams.LocalAddr().(*net.UDPAddr).Port, a)
	handle := func(value string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			fmt.Fprintf(w, "%s/%s/%s", value, q.Host, q.Header.Get("X-Forwarded-For"))
		})
	}
	one := httptest.NewServer(handle("one"))
	defer one.Close()
	two := httptest.NewServer(handle("two"))
	defer two.Close()
	secure := httptest.NewTLSServer(handle("tls"))
	defer secure.Close()
	create("http", "one.example.com", one.Listener.Addr().(*net.TCPAddr).Port, a)
	second := create("http", "two.example.com", two.Listener.Addr().(*net.TCPAddr).Port, a)
	create("https", "example.com", secure.Listener.Addr().(*net.TCPAddr).Port, b)
	tcp := create("tcp", "", one.Listener.Addr().(*net.TCPAddr).Port, c)
	wait(t, func() bool { ok, _ := a.status("udp"); return ok && a.up() && b.up() && c.up() })
	cli := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}}
	defer cli.CloseIdleConnections()
	request := func(n *edge, host string, status int, want string) {
		t.Helper()
		req, e := http.NewRequest("GET", "http://"+n.key()+"/", nil)
		check(t, e)
		req.Host = host
		req.Header.Set("X-Forwarded-For", "untrusted")
		resp, e := cli.Do(req)
		check(t, e)
		defer resp.Body.Close()
		buf, e := io.ReadAll(resp.Body)
		check(t, e)
		if resp.StatusCode != status || want != "" && string(buf) != want {
			t.Fatalf("status %d: %s", resp.StatusCode, buf)
		}
	}
	request(a, "one.example.com", 200, "one/one.example.com/127.0.0.1")
	request(a, "two.example.com:8080", 200, "two/two.example.com:8080/127.0.0.1")
	request(a, "other.example.com", 404, "")
	request(c, "example.com", 200, "one/example.com/untrusted")
	roots := x509.NewCertPool()
	roots.AddCert(secure.Certificate())
	tlsClient := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{ServerName: "example.com", RootCAs: roots}}}
	defer tlsClient.CloseIdleConnections()
	resp, e := tlsClient.Get("https://" + b.key() + "/")
	check(t, e)
	payload, e := io.ReadAll(resp.Body)
	resp.Body.Close()
	check(t, e)
	if !bytes.HasPrefix(payload, []byte("tls/")) {
		t.Fatal(string(payload))
	}
	unauthorized, e := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", b.key(), &tls.Config{ServerName: "missing.example.com", RootCAs: roots})
	if e == nil {
		unauthorized.Close()
		t.Fatal("unknown SNI accepted")
	}
	sock, e := net.DialTimeout("udp4", a.key(), 2*time.Second)
	check(t, e)
	defer sock.Close()
	echo := func(size int, allowed bool) {
		t.Helper()
		payload := bytes.Repeat([]byte{7}, size)
		timeout := 3 * time.Second
		if !allowed {
			timeout = 400 * time.Millisecond
		}
		sock.SetDeadline(time.Now().Add(timeout))
		_, e := sock.Write(payload)
		check(t, e)
		buf := make([]byte, len(payload)+1)
		size, e = sock.Read(buf)
		if !allowed {
			if e == nil {
				t.Fatal("UDP ACL bypass")
			}
			return
		}
		check(t, e)
		if !bytes.Equal(buf[:size], payload) {
			t.Fatal("bad UDP payload")
		}
	}
	echo(72, true)
	echo(8192, true)
	echo(65507, true)
	if a.udpActive.Load() != 1 {
		t.Fatal("UDP association")
	}
	update := func(act string, p profile) {
		check(t, r.apply(change{Version: r.book.Current.Version, Action: act, Item: p}))
	}
	udp.Allow = []string{"192.0.2.1"}
	update("save", udp)
	wait(t, func() bool { return a.udpActive.Load() == 0 })
	echo(100, false)
	update("stop", udp)
	wait(t, func() bool { ok, _ := a.status("udp"); return !ok })
	second.Allow = udp.Allow
	update("save", second)
	request(a, "two.example.com", 404, "")
	request(a, "one.example.com", 200, "one/one.example.com/127.0.0.1")
	update("stop", tcp)
	wait(t, func() bool { return !c.up() })
	update("start", tcp)
	wait(t, c.up)
	cli.CloseIdleConnections()
	request(c, "example.com", 200, "one/example.com/untrusted")
}
