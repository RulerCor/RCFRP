// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"sync/atomic"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

type managedSlot struct {
	index   int
	binding cluster.Bind
	link    atomic.Pointer[publication]
}
type publication struct {
	cancel        context.CancelFunc
	ready, failed atomic.Bool
}

func (s *managedSlot) status(proto string) (bool, string) {
	p := s.link.Load()
	if p == nil || s.binding.Protocol != proto {
		return false, "idle"
	}
	if p.ready.Load() {
		return true, "running"
	}
	if p.failed.Load() {
		return false, "error"
	}
	return false, "connecting"
}
func (n *edge) assignedTo() string {
	if n.managed == nil {
		return ""
	}
	return n.managed.binding.ID
}
func (n *edge) unpublish() {
	if n.managed != nil {
		if p := n.managed.link.Swap(nil); p != nil {
			p.cancel()
		}
		n.updateDatagrams(profile{}, false)
	}
}
func (p profile) on(n *edge) bool {
	if n.managed == nil {
		return p.Scope == ""
	}
	return p.Scope == n.group && p.ID == n.managed.binding.ID && p.transport() == n.managed.binding.Protocol
}

// Keep live edge objects across status refreshes. A free port is only a
// suggestion. The controller commits the assignment atomically on save.
func (r *router) installManagedEdges() {
	a := r.org
	var next []*edge
	used := map[string]*edge{}
	old := map[string]*edge{}
	for _, n := range r.nodes {
		if n.managed != nil {
			old[n.key()] = n
			continue
		}
		used[n.key()] = n
		next = append(next, n)
	}
	if a != nil && a.Session != "" && a.status.User.Entitled() {
		scope := a.Network.Scope(a.ID)
		grants := a.mine()
		if _, ok := r.ownerJavaLocked(); ok {
			grants = append([]cluster.Assignment{*a.status.OwnerJava}, grants...)
		}
		if a.status.Next > 0 {
			grants = append(grants, cluster.Assignment{Port: a.status.Next})
		}
		for _, v := range grants {
			b := cluster.Bind{ID: v.ID, Protocol: v.Protocol, Port: v.Port}
			for i, node := range a.Network.Nodes {
				if mask := a.status.OwnerJavaNodes; cluster.IsOwnerJava(v.ID) && mask != 0 && mask&(uint64(1)<<i) == 0 {
					continue
				}
				key := fmt.Sprintf("%s:%d", node.Host, v.Port)
				if used[key] != nil {
					continue
				}
				n := old[key]
				if n != nil && n.group == scope && n.managed.binding == b && n.managed.index == i {
					delete(old, key)
				} else {
					n = &edge{group: scope, org: a.Network.Name, host: node.Host, port: v.Port, managed: &managedSlot{index: i, binding: b}}
					n.up = func() bool { ok, _ := n.managed.status("tcp"); return ok }
				}
				used[key] = n
				next = append(next, n)
			}
		}
	}
	for _, n := range old {
		n.unpublish()
	}
	r.nodes = next
	r.reconcileManaged()
}
func (r *router) reconcileManaged() {
	for _, n := range r.nodes {
		if n.managed == nil {
			continue
		}
		m := n.managed
		n.updateDatagrams(r.lookup(n, true))
		_, on := r.lookup(n, m.binding.Protocol == "udp")
		a := r.org
		if !on || m.binding.ID == "" || a == nil || a.Session == "" || !a.status.User.Entitled() {
			n.unpublish()
			continue
		}
		if m.link.Load() != nil {
			continue
		}
		ctx, cancel := context.WithCancel(r.ctx)
		p := &publication{cancel: cancel}
		m.link.Store(p)
		go r.publish(ctx, n, p, a.client, a.Session)
	}
}
func (r *router) publish(ctx context.Context, n *edge, p *publication, c *cluster.Client, key string) {
	m := n.managed
	wait := time.Second
	for ctx.Err() == nil {
		_ = c.Publish(ctx, key, m.binding, m.index, func(ready bool) {
			p.ready.Store(ready)
			if ready {
				p.failed.Store(false)
				wait = time.Second
			}
		}, func(conn net.Conn, addr netip.AddrPort) {
			if m.link.Load() != p || ctx.Err() != nil {
				return
			}
			if m.binding.Protocol == "udp" {
				r.managedUDP(ctx, n, conn, addr)
			} else {
				r.stream(n, conn, addr.Addr().String(), int(addr.Port()))
			}
		})
		if ctx.Err() != nil {
			return
		}
		p.ready.Store(false)
		p.failed.Store(true)
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 15*time.Second)
	}
}
func (r *router) managedUDP(ctx context.Context, n *edge, c net.Conn, peer netip.AddrPort) {
	if !r.acquire() {
		n.info.limited.Add(1)
		return
	}
	defer r.release()
	b := n.udp.Load()
	if b == nil || !b.permits(peer.Addr().String()) {
		n.info.rejected.Add(1)
		return
	}
	addr, e := net.ResolveUDPAddr("udp", b.target())
	if e != nil {
		return
	}
	app, e := net.DialUDP("udp", nil, addr)
	if e != nil {
		n.info.unreachable.Add(1)
		return
	}
	defer app.Close()
	stop := func() { app.Close(); c.SetDeadline(time.Now()) }
	cancel := context.AfterFunc(ctx, stop)
	defer cancel()
	release := context.AfterFunc(b.ctx, stop)
	defer release()
	n.udpActive.Add(1)
	defer n.udpActive.Add(-1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = c.SetReadDeadline(time.Now()) }()
		buf := make([]byte, 65507)
		for {
			app.SetReadDeadline(time.Now().Add(associationTimeout))
			size, e := app.Read(buf)
			if e != nil || cluster.WritePacket(c, buf[:size]) != nil {
				return
			}
			n.udpBytes.Add(int64(size))
		}
	}()
	defer func() { stop(); <-done }()
	prefix, e := proxyPrefix(n, b.profile, peer.Addr().String(), int(peer.Port()))
	if e != nil {
		return
	}
	buf := make([]byte, 65507)
	copy(buf, prefix)
	for ctx.Err() == nil && b.ctx.Err() == nil {
		size, e := cluster.ReadPacket(c, buf[len(prefix):])
		if e != nil {
			return
		}
		app.SetReadDeadline(time.Now().Add(associationTimeout))
		if _, e = app.Write(buf[:size+len(prefix)]); e != nil {
			return
		}
		n.udpReceived.Add(int64(size))
	}
}

// A free managed port doesn't need to be represented by a live edge until the
// Hub commits it. Existing static edges and assigned ports still take priority.
func (r *router) profileEdge(key string) *edge {
	if i := slices.IndexFunc(r.nodes, func(n *edge) bool { return n.key() == key }); i >= 0 {
		return r.nodes[i]
	}
	scope := r.scopeLocked()
	a := r.org
	address, err := netip.ParseAddrPort(key)
	if scope == "" || err != nil || !a.status.PortPool.Available(int(address.Port())) {
		return nil
	}
	for i, node := range a.Network.Nodes {
		if address.Addr().String() == node.Host {
			return &edge{group: scope, host: node.Host, port: int(address.Port()), managed: &managedSlot{index: i}}
		}
	}
	return nil
}

func (r *router) deriveScope(p *profile) error {
	if p.visitor() {
		p.Scope = ""
		return nil
	}
	scope := ""
	var port int
	for i, k := range p.Edges {
		n := r.profileEdge(k)
		if n == nil {
			return errors.New("入口不可用，请刷新或重新登录组织")
		}
		if n.managed == nil {
			if scope != "" {
				return errors.New("请使用同一组织的入口")
			}
			continue
		}
		if i == 0 {
			scope = n.group
			port = n.port
		}
		if scope != n.group || port != n.port {
			return errors.New("一条组织隧道在各节点上共用一个端口，请选择同组入口")
		}
		if id := n.managed.binding.ID; id != "" && id != p.ID {
			return errors.New("组织端口已分配，请另选空闲端口")
		}
	}
	p.Scope = scope
	if scope != "" && r.org != nil && r.org.status.Limits.Tunnels == 1 && len(p.Edges) > 1 {
		return errors.New("当前套餐仅支持单节点，请选择一个节点")
	}
	return nil
}
func managedBinds(items []profile, scope string, network cluster.Network) ([]cluster.Bind, error) {
	var binds []cluster.Bind
	seen := map[int]bool{}
	for _, p := range items {
		if p.Archived || p.Scope != scope || p.reserved() {
			continue
		}
		if p.visitor() || len(p.Edges) == 0 {
			return nil, errors.New("组织隧道信息无效")
		}
		var port int
		var mask uint64
		for _, k := range p.Edges {
			a, e := netip.ParseAddrPort(k)
			if e != nil || port != 0 && port != int(a.Port()) {
				return nil, errors.New("组织入口端口必须一致")
			}
			port = int(a.Port())
			index := slices.IndexFunc(network.Nodes, func(n cluster.Node) bool { return n.Host == a.Addr().String() })
			if index < 0 {
				return nil, errors.New("所选节点已从组织移除")
			}
			mask |= uint64(1) << index
		}
		if seen[port] {
			return nil, errors.New("同一组织端口只能分配给一条隧道，暂停的隧道可先归档")
		}
		seen[port] = true
		binds = append(binds, cluster.Bind{ID: p.ID, Protocol: p.transport(), Port: port, NodeMask: mask})
	}
	slices.SortFunc(binds, func(a, b cluster.Bind) int { return a.Port - b.Port })
	return binds, nil
}
func (r *router) syncManaged(items []profile) (func(), error) {
	a := r.org
	if a == nil || a.Session == "" {
		return nil, nil
	}
	scope := a.Network.Scope(a.ID)
	before, e := managedBinds(r.book.Current.Items, scope, a.Network)
	if e != nil {
		return nil, e
	}
	after, e := managedBinds(items, scope, a.Network)
	if e != nil {
		return nil, e
	}
	if slices.Equal(before, after) {
		return nil, nil
	}
	if r.accountBusy.Load() {
		return nil, errors.New("正在更新组织信息，请稍后重试")
	}
	if !a.status.User.Entitled() {
		return nil, errors.New("请先等待组织管理员批准")
	}
	// Never silently recreate a grant that an administrator has released,
	// or drop a newer assignment after an interrupted local commit.
	var live []cluster.Bind
	for _, g := range a.mine() {
		live = append(live, cluster.Bind{ID: g.ID, Protocol: g.Protocol, Port: g.Port, NodeMask: g.NodeMask})
	}
	var requested []cluster.Bind
	for _, b := range after {
		if slices.Contains(before, b) {
			if i := slices.IndexFunc(live, func(g cluster.Bind) bool { return g.ID == b.ID }); i >= 0 {
				requested = append(requested, live[i])
			}
			continue
		}
		requested = append(requested, b)
	}
	for _, b := range live {
		if !slices.ContainsFunc(before, func(old cluster.Bind) bool { return old.ID == b.ID }) && !slices.ContainsFunc(after, func(x cluster.Bind) bool { return x.ID == b.ID }) {
			requested = append(requested, b)
		}
	}
	request := func(b []cluster.Bind) error {
		ctx, cancel := context.WithTimeout(r.ctx, 6*time.Second)
		defer cancel()
		if a.status.Relays == nil {
			// Older Hubs enforce tunnel count but do not understand node masks.
			b = slices.Clone(b)
			for i := range b {
				b[i].NodeMask = 0
			}
		}
		payload := cluster.Sync{Device: a.Device, Revision: a.status.Revision, Tunnels: b}
		// Keep new connections and the existing data plane responsive during
		// the round trip. Configuration and account changes remain serialized.
		r.changing = true
		r.mu.Unlock()
		status, e := a.client.Sync(ctx, a.Session, payload)
		r.mu.Lock()
		r.changing = false
		if e != nil {
			return e
		}
		a.status = status
		return nil
	}
	if err := request(requested); err != nil {
		return nil, err
	}
	return func() { _ = request(live); r.installManagedEdges() }, nil
}
