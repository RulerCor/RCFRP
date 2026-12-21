// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	netpkg "github.com/fatedier/frp/pkg/util/net"
	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"
)

type certificateStore struct {
	once    sync.Once
	mu      sync.Mutex
	manager *autocert.Manager
	states  map[string]string
}

func (s *certificateStore) status(items []profile) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for _, p := range items {
		if p.AutoTLS && p.Enabled {
			state := s.states[p.Domain]
			if state == "" {
				state = "等待首次 HTTPS 请求"
			}
			out[p.Domain] = state
		}
	}
	return out
}
func (s *certificateStore) mark(domain, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.states == nil || len(s.states) > 256 {
		s.states = map[string]string{}
	}
	s.states[domain] = state
}
func (r *router) allowCertificate(_ context.Context, domain string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.book != nil {
		for _, p := range r.book.Current.Items {
			if p.Enabled && p.AutoTLS && p.Domain == domain {
				return nil
			}
		}
	}
	return errors.New("automatic HTTPS is disabled for this domain")
}
func (r *router) autoConfig(domain string) *tls.Config {
	store := &r.certs
	store.once.Do(func() {
		if store.manager == nil {
			store.manager = &autocert.Manager{Cache: autocert.DirCache(".rcfrp-certificates"), HostPolicy: r.allowCertificate, Prompt: autocert.AcceptTOS}
		}
	})
	return &tls.Config{MinVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1", acme.ALPNProto},
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			if strings.ToLower(hello.ServerName) != domain || r.allowCertificate(hello.Context(), domain) != nil {
				return nil, errors.New("unregistered host")
			}
			challenge := len(hello.SupportedProtos) == 1 && hello.SupportedProtos[0] == acme.ALPNProto
			if !challenge {
				store.mark(domain, "正在加载或申请证书")
			}
			cert, e := store.manager.GetCertificate(hello)
			if challenge {
				return cert, e
			}
			if e != nil {
				store.mark(domain, "证书未就绪，请检查域名解析和公网 TCP 443")
				return nil, e
			}
			if len(cert.Certificate) > 0 {
				leaf, err := x509.ParseCertificate(cert.Certificate[0])
				if err == nil {
					store.mark(domain, "证书有效至 "+leaf.NotAfter.Local().Format(time.DateOnly))
				}
			}
			return cert, nil
		},
	}
}

func proxyPrefix(n *edge, p profile, peer string, port int) ([]byte, error) {
	if p.Proxy == "" {
		return nil, nil
	}
	ip := net.ParseIP(peer)
	if ip == nil || port < 1 || port > 65535 {
		return nil, errors.New("missing peer information")
	}
	host := net.ParseIP(n.host)
	if p.Mode == "udp" {
		return netpkg.BuildProxyProtocolHeader(&net.UDPAddr{IP: ip, Port: port}, &net.UDPAddr{IP: host, Port: n.port}, p.Proxy)
	}
	return netpkg.BuildProxyProtocolHeader(&net.TCPAddr{IP: ip, Port: port}, &net.TCPAddr{IP: host, Port: n.port}, p.Proxy)
}
