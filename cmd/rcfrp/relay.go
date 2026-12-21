// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"

	"github.com/fatedier/frp/client"
	"github.com/fatedier/frp/client/proxy"
	"github.com/fatedier/frp/pkg/config"
	"github.com/fatedier/frp/pkg/config/source"
	v1 "github.com/fatedier/frp/pkg/config/v1"
	"github.com/fatedier/frp/pkg/msg"
	"github.com/fatedier/frp/pkg/policy/security"
)

// All generated nodes use TLS, frp wire v2, and no extra per-proxy codecs.
// Route UDP through the same work-connection callback as TCP to keep the
// original peer address, apply the ACL before dialing, and track idle sessions.
func init() {
	proxy.RegisterProxyFactory(reflect.TypeFor[*v1.UDPProxyConfig](), proxy.NewGeneralTCPProxy)
}

type relay struct {
	service   *client.Service
	ports     []*edge
	proxies   map[string]*edge
	requested []string
}

func (n *edge) proxyName(protocol string) string {
	return "rcfrp-" + protocol + "-" + strconv.Itoa(n.port)
}
func (n *edge) status(protocol string) (bool, string) {
	if n.managed != nil {
		return n.managed.status(protocol)
	}
	if n.relay == nil {
		return n.up != nil && n.up(), ""
	}
	v, ok := n.relay.service.StatusExporter().GetProxyStatus(n.proxyName(protocol))
	if !ok || v == nil {
		return false, "idle"
	}
	if v.Err != "" {
		return false, "error"
	}
	return v.Phase == "running", v.Phase
}

func (r *router) configFor(group *relay) ([]v1.ProxyConfigurer, []string) {
	var cfg []v1.ProxyConfigurer
	var names []string
	for _, n := range group.ports {
		for _, protocol := range []string{"tcp", "udp"} {
			_, ok := r.lookup(n, protocol == "udp")
			if !ok {
				continue
			}
			name := n.proxyName(protocol)
			names = append(names, name)
			base := v1.ProxyBaseConfig{Name: name, Type: protocol}
			// The callback handles all connections and never falls through to this backend.
			base.LocalIP = "127.0.0.1"
			base.LocalPort = 1
			if protocol == "udp" {
				cfg = append(cfg, &v1.UDPProxyConfig{ProxyBaseConfig: base, RemotePort: n.port})
			} else {
				cfg = append(cfg, &v1.TCPProxyConfig{ProxyBaseConfig: base, RemotePort: n.port})
			}
		}
	}
	return config.CompleteProxyConfigurers(cfg), names
}

// Called with the library lock held. Only register active listeners. Updates
// affecting the target or Host rules do not disturb other active streams.
func (r *router) reconcile() {
	r.reconcileManaged()
	for _, n := range r.nodes {
		n.updateDatagrams(r.lookup(n, true))
	}
	for _, n := range r.nodes {
		g := n.relay
		if g == nil || g.ports[0] != n {
			continue
		}
		cfg, names := r.configFor(g)
		if slices.Equal(names, g.requested) {
			continue
		}
		if e := g.service.UpdateAllConfigurer(cfg, nil); e != nil {
			log.Printf("proxy update: %v", e)
			continue
		}
		g.requested = names
	}
}

func (r *router) connect(path string) (*client.Service, error) {
	cfg, err := config.LoadClientConfigResult(path, true)
	if err != nil {
		return nil, err
	}
	cfg.Common.Transport.ProxyURL = ""
	cfg.Common.Transport.WireProtocol = "v2"
	host := cfg.Common.ServerAddr
	ip, e := netip.ParseAddr(host)
	if e != nil || !ip.Is4() || len(cfg.Proxies) < 1 || len(cfg.Proxies)+len(r.nodes) > 128 || len(cfg.Visitors) > 0 || cfg.Common.User != "" {
		return nil, fmt.Errorf("invalid node %s", path)
	}
	group := "standalone"
	if folder := filepath.Dir(path); folder != "." {
		group = filepath.Base(folder)
	}
	org, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "name.txt"))
	g := &relay{proxies: map[string]*edge{}}
	for _, spec := range cfg.Proxies {
		p, ok := spec.(*v1.TCPProxyConfig)
		if !ok || !portsOK(cfg.Common.ServerPort, p.RemotePort) {
			return nil, errors.New("invalid endpoint")
		}
		n := &edge{group: group, org: string(org), host: host, port: p.RemotePort, relay: g}
		if g.proxies[n.proxyName("tcp")] != nil || slices.ContainsFunc(r.nodes, func(old *edge) bool { return old.key() == n.key() }) {
			return nil, errors.New("duplicate endpoint")
		}
		g.ports = append(g.ports, n)
		g.proxies[n.proxyName("tcp")] = n
		g.proxies[n.proxyName("udp")] = n
		n.up = func() bool { running, _ := n.status("tcp"); return running }
		n.updateDatagrams(r.lookup(n, true))
	}
	src := source.NewConfigSource()
	initial, names := r.configFor(g)
	g.requested = names
	if err = src.ReplaceAll(initial, nil); err != nil {
		return nil, err
	}
	svc, err := client.NewService(client.ServiceOptions{
		Common: cfg.Common, ConfigSourceAggregator: source.NewAggregator(src), UnsafeFeatures: security.NewUnsafeFeatures(nil),
		HandleWorkConnCb: func(base *v1.ProxyBaseConfig, c net.Conn, start *msg.StartWorkConn) bool {
			n := g.proxies[base.Name]
			if n == nil || start == nil {
				c.Close()
				return false
			}
			if base.Type == "udp" {
				r.datagrams(n, c)
			} else {
				r.stream(n, c, start.SrcAddr, int(start.SrcPort))
			}
			return false
		},
	})
	if err != nil {
		return nil, err
	}
	g.service = svc
	r.nodes = append(r.nodes, g.ports...)
	return svc, nil
}
