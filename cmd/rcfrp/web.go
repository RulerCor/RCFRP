// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
)

func forward(n *edge, c net.Conn, target string, prefix []byte) {
	backend, err := net.DialTimeout("tcp", target, 4*time.Second)
	if err != nil {
		n.info.unreachable.Add(1)
		return
	}
	defer backend.Close()
	if len(prefix) != 0 {
		backend.SetWriteDeadline(time.Now().Add(8 * time.Second))
		if _, err = backend.Write(prefix); err != nil {
			return
		}
		backend.SetWriteDeadline(time.Time{})
	}
	done := make(chan struct{})
	go func() {
		io.Copy(counter{backend, &n.received}, c)
		backend.(*net.TCPConn).CloseWrite()
		close(done)
	}()
	io.Copy(counter{c, &n.bytes}, backend)
	c.Close()
	<-done
}

// Parse the ClientHello with Go's TLS implementation, never responding or
// terminating TLS here. Replay the captured records unchanged to the backend.
type helloReader struct {
	net.Conn
	src io.Reader
}

func (c helloReader) Read(b []byte) (int, error)  { return c.src.Read(b) }
func (c helloReader) Write(b []byte) (int, error) { return len(b), nil }

type replay struct {
	net.Conn
	src io.Reader
}

func (c replay) Read(b []byte) (int, error) { return c.src.Read(b) }
func (r *router) serveTLS(n *edge, c net.Conn, peer string, port int) {
	challenge := false
	var buf bytes.Buffer
	var domain string
	stop := errors.New("client hello parsed")
	c.SetReadDeadline(time.Now().Add(8 * time.Second))
	parser := tls.Server(helloReader{c, io.TeeReader(io.LimitReader(c, 128<<10), &buf)}, &tls.Config{
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			domain = hello.ServerName
			challenge = len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == acme.ALPNProto
			return nil, stop
		},
	})
	if !errors.Is(parser.Handshake(), stop) || domain == "" {
		return
	}
	p, ok := r.website(n, "https", domain, peer, challenge)
	if !ok {
		return
	}
	if p.AutoTLS {
		c.SetDeadline(time.Now().Add(2 * time.Minute))
		secured := tls.Server(replay{c, io.MultiReader(&buf, c)}, r.autoConfig(p.Domain))
		defer secured.Close()
		if e := secured.Handshake(); e != nil || challenge || secured.ConnectionState().NegotiatedProtocol == acme.ALPNProto {
			return
		}
		secured.SetDeadline(time.Time{})
		r.serveWeb(n, secured, peer, p.Domain)
		return
	}
	c.SetDeadline(time.Time{})
	prefix, e := proxyPrefix(n, p, peer, port)
	if e != nil {
		return
	}
	forward(n, replay{c, io.MultiReader(&buf, c)}, p.target(), prefix)
}

type httpStream struct {
	net.Conn
	n      *edge
	closed chan struct{}
	once   sync.Once
}

func (s *httpStream) Read(b []byte) (int, error) {
	k, err := s.Conn.Read(b)
	s.n.received.Add(int64(k))
	return k, err
}
func (s *httpStream) Write(b []byte) (int, error) { return counter{s.Conn, &s.n.bytes}.Write(b) }
func (s *httpStream) Close() error {
	s.once.Do(func() { close(s.closed) })
	return s.Conn.Close()
}

type singleListener struct {
	stream *httpStream
	used   bool
}

func (l *singleListener) Addr() net.Addr { return l.stream.LocalAddr() }
func (l *singleListener) Close() error   { return l.stream.Close() }
func (l *singleListener) Accept() (net.Conn, error) {
	if l.used {
		<-l.stream.closed
		return nil, net.ErrClosed
	}
	l.used = true
	return l.stream, nil
}

var webTransport = &http.Transport{
	DialContext:  (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	MaxIdleConns: 128, MaxIdleConnsPerHost: 16, IdleConnTimeout: 60 * time.Second,
	ResponseHeaderTimeout: 60 * time.Second, ExpectContinueTimeout: time.Second,
	DisableCompression: true,
}

func (r *router) serveWeb(n *edge, c net.Conn, peer, sni string) {
	scheme := "http"
	if sni != "" {
		scheme = "https"
	}
	srv := http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			if q.Method == http.MethodConnect || q.URL.IsAbs() || q.URL.Host != "" {
				http.Error(w, "Origin requests only", http.StatusBadRequest)
				return
			}
			domain := q.Host
			if h, _, err := net.SplitHostPort(domain); err == nil {
				domain = h
			}
			p, ok := r.website(n, scheme, domain, peer, false)
			if !ok || sni != "" && (!p.AutoTLS || strings.ToLower(domain) != sni) {
				w.Header().Set("Connection", "close")
				http.NotFound(w, q)
				return
			}
			// Resolve every request, including requests on an existing keep-alive
			// connection. Never select a backend from an untrusted request URL.
			rp := httputil.ReverseProxy{
				Transport: webTransport,
				Rewrite: func(req *httputil.ProxyRequest) {
					req.SetURL(&url.URL{Scheme: "http", Host: p.target()})
					req.Out.Host = req.In.Host
					req.Out.Header.Del("X-Real-Ip")
					req.Out.Header.Del("X-Forwarded-Port")
					if net.ParseIP(peer) != nil {
						req.Out.Header.Set("X-Real-IP", peer)
						req.Out.Header.Set("X-Forwarded-For", peer)
					}
					req.Out.Header.Set("X-Forwarded-Host", req.In.Host)
					req.Out.Header.Set("X-Forwarded-Proto", scheme)
				},
				ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
					n.info.unreachable.Add(1)
					http.Error(w, "Backend unavailable", http.StatusBadGateway)
				},
			}
			rp.ServeHTTP(w, q)
		}),
		ReadHeaderTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10,
	}
	stream := &httpStream{Conn: c, n: n, closed: make(chan struct{})}
	_ = srv.Serve(&singleListener{stream: stream})
}
