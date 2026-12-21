// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

func TestCachedHTTPSAndHostIsolation(t *testing.T) {
	domain := "demo.example.org"
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(t, e)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(7), DNSNames: []string{domain}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, leaf, leaf, key.Public(), key)
	check(t, e)
	cert, e := x509.ParseCertificate(der)
	check(t, e)
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	priv, e := x509.MarshalECPrivateKey(key)
	check(t, e)
	data := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: priv})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	cache := autocert.DirCache(t.TempDir())
	check(t, cache.Put(t.Context(), domain, data))
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		fmt.Fprint(w, q.Header.Get("X-Forwarded-Proto"), "/", q.Header.Get("X-Real-IP"))
	}))
	defer backend.Close()
	r := setupLibrary(t)
	// A cache miss may only contact a closed local port in this test.
	r.certs.manager = &autocert.Manager{Cache: cache, Prompt: autocert.AcceptTOS, HostPolicy: r.allowCertificate, Client: &acme.Client{DirectoryURL: "https://127.0.0.1:1/directory"}}
	n := r.nodes[0]
	n.port = 443
	p := profile{ID: "default", Name: "site", Domain: domain, AutoTLS: true, Mode: "https", Port: backend.Listener.Addr().(*net.TCPAddr).Port, Edges: []string{n.key()}}
	check(t, r.apply(change{Version: 1, Action: "save", Item: p}))
	if publicAddress(p, n) != "https://"+domain || r.allowCertificate(t.Context(), "unknown.example.org") == nil {
		t.Fatal("certificate policy")
	}
	server, raw := net.Pipe()
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(6 * time.Second))
	go r.stream(n, server, "192.0.2.51", 51423)
	client := tls.Client(raw, &tls.Config{RootCAs: roots, ServerName: domain})
	check(t, client.Handshake())
	reader := bufio.NewReader(client)
	request := func(host string, code int) {
		_, e := fmt.Fprintf(client, "GET / HTTP/1.1\r\nHost: %s\r\nX-Real-IP: forged\r\n\r\n", host)
		check(t, e)
		resp, e := http.ReadResponse(reader, nil)
		check(t, e)
		body, e := io.ReadAll(resp.Body)
		resp.Body.Close()
		check(t, e)
		if resp.StatusCode != code || code == 200 && string(body) != "https/192.0.2.51" {
			t.Fatal(resp.StatusCode, string(body))
		}
	}
	request(domain, 200)
	request("another.example.org", 404)
	if !strings.Contains(r.certs.status(r.book.Current.Items)[domain], "证书有效至") {
		t.Fatal("certificate status")
	}
	check(t, r.apply(change{Version: 2, Action: "stop", Item: p}))
	if r.allowCertificate(t.Context(), domain) == nil {
		t.Fatal("disabled certificate policy")
	}
}

func TestProxyProtocol(t *testing.T) {
	n := &edge{host: "203.0.113.1", port: 443}
	p := profile{Mode: "tcp", Proxy: "v1"}
	prefix, e := proxyPrefix(n, p, "192.0.2.35", 1234)
	check(t, e)
	if string(prefix) != "PROXY TCP4 192.0.2.35 203.0.113.1 1234 443\r\n" {
		t.Fatal(string(prefix))
	}
	p.Mode = "udp"
	p.Proxy = "v2"
	prefix, e = proxyPrefix(n, p, "192.0.2.35", 1234)
	check(t, e)
	if len(prefix) != 28 || !bytes.Equal(prefix[:12], []byte("\r\n\r\n\x00\r\nQUIT\n")) || prefix[13] != 0x12 {
		t.Fatalf("%x", prefix)
	}
	if _, e = proxyPrefix(n, p, "", 0); e == nil {
		t.Fatal("missing address")
	}
}
