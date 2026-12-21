// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

func (p profile) visitor() bool {
	return p.Mode == "access-tcp" || p.Mode == "access-udp" || p.Mode == "access-balanced"
}
func (p profile) transport() string {
	if p.Mode == "udp" || p.Mode == "access-udp" {
		return "udp"
	}
	return "tcp"
}

type pathStats struct {
	Address            string
	Sessions, Failures int
	RTT                int64
	Mbps               float64
	Phase              string
}
type accessPath struct {
	pathStats
	avoidUntil time.Time
	bytes      atomic.Int64
}
type accessView struct {
	Bound bool
	Paths []pathStats
}
type access struct {
	r         *router
	cfg       profile
	tlsConfig *tls.Config
	ctx       context.Context
	cancel    context.CancelFunc
	listener  io.Closer
	mu        sync.Mutex
	paths     []*accessPath
	cursor    int
}

func (a *access) status() accessView {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := accessView{Bound: a.listener != nil && a.ctx.Err() == nil}
	for _, path := range a.paths {
		out.Paths = append(out.Paths, path.pathStats)
	}
	return out
}
func (a *access) sample(elapsed float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.paths {
		p.Mbps = .65*p.Mbps + .35*float64(p.bytes.Swap(0))*8/1e6/elapsed
		if p.Phase == "error" && time.Now().After(p.avoidUntil) {
			p.Phase = "idle"
		}
	}
}

// Reserve the path before dialing, so simultaneous opens see one another.
// All signals are local. There are no background probes or replayed requests.
func (a *access) reserve(tried map[string]bool) *accessPath {
	a.mu.Lock()
	defer a.mu.Unlock()
	var best *accessPath
	score := 1e12
	now := time.Now()
	next := a.cursor
	for i := range len(a.paths) {
		j := (a.cursor + i) % len(a.paths)
		p := a.paths[j]
		if tried[p.Address] {
			continue
		}
		cost := float64(8*p.Sessions) + min(p.Mbps, 1000)/10 + float64(min(p.RTT/20, 30))
		if p.avoidUntil.After(now) {
			cost += 1e6
		}
		if cost < score {
			best = p
			score = cost
			next = (j + 1) % len(a.paths)
		}
	}
	if best != nil {
		best.Sessions++
		a.cursor = next
	}
	return best
}
func (a *access) failed(p *accessPath) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p.Failures++
	p.Phase = "error"
	p.avoidUntil = time.Now().Add(15 * time.Second)
}
func (a *access) done(p *accessPath) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p.Sessions--
}
func (a *access) success(p *accessPath, rtt time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p.Phase = "ready"
	p.avoidUntil = time.Time{}
	if rtt > 0 {
		ms := max(int64(1), rtt.Milliseconds())
		if p.RTT == 0 {
			p.RTT = ms
		} else {
			p.RTT = (p.RTT*3 + ms) / 4
		}
	}
}
func (a *access) dial() (*accessPath, net.Conn) {
	if a.cfg.Mode == "access-balanced" {
		return a.dialBalanced()
	}
	tried := map[string]bool{}
	proto := a.cfg.transport()
	ctx, cancel := context.WithTimeout(a.ctx, 7*time.Second)
	defer cancel()
	for range min(len(a.paths), 4) {
		if ctx.Err() != nil {
			break
		}
		p := a.reserve(tried)
		if p == nil {
			break
		}
		tried[p.Address] = true
		dialer := net.Dialer{Timeout: 2 * time.Second}
		start := time.Now()
		c, e := dialer.DialContext(ctx, proto+"4", p.Address)
		if e != nil {
			a.failed(p)
			a.done(p)
			continue
		}
		if proto == "tcp" {
			a.success(p, time.Since(start))
		}
		return p, c
	}
	return nil, nil
}

type accessWriter struct {
	io.Writer
	path *accessPath
}

func (w accessWriter) Write(b []byte) (int, error) {
	n, e := w.Writer.Write(b)
	w.path.bytes.Add(int64(n))
	return n, e
}
func (a *access) acceptTCP(ln net.Listener) {
	defer a.cancel()
	for {
		c, e := ln.Accept()
		if e != nil {
			return
		}
		if !a.r.acquire() {
			c.Close()
			continue
		}
		go func() {
			defer a.r.release()
			defer c.Close()
			path, remote := a.dial()
			if remote == nil {
				return
			}
			defer remote.Close()
			defer a.done(path)
			done := make(chan struct{})
			go func() {
				io.Copy(remote, c)
				if half, ok := remote.(interface{ CloseWrite() error }); ok {
					half.CloseWrite()
				}
				close(done)
			}()
			io.Copy(accessWriter{c, path}, remote)
			c.Close()
			<-done
		}()
	}
}

func (a *access) acceptUDP(l *net.UDPConn) {
	defer a.cancel()
	type peer struct {
		conn net.Conn
		path *accessPath
	}
	var mu sync.Mutex
	peers := map[netip.AddrPort]*peer{}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, p := range peers {
			p.conn.Close()
		}
	}()
	start := func(addr netip.AddrPort) *peer {
		if !a.r.acquire() {
			return nil
		}
		path, remote := a.dial()
		if remote == nil {
			a.r.release()
			return nil
		}
		p := &peer{remote, path}
		peers[addr] = p
		go func() {
			defer a.r.release()
			defer a.done(path)
			defer remote.Close()
			defer func() {
				mu.Lock()
				if peers[addr] == p {
					delete(peers, addr)
				}
				mu.Unlock()
			}()
			buf := make([]byte, 65535)
			for {
				remote.SetReadDeadline(time.Now().Add(associationTimeout))
				n, err := remote.Read(buf)
				if err != nil {
					if !errors.Is(err, net.ErrClosed) && a.ctx.Err() == nil {
						if e, ok := err.(net.Error); !ok || !e.Timeout() {
							a.failed(path)
						}
					}
					return
				}
				a.success(path, 0)
				if _, err = l.WriteToUDPAddrPort(buf[:n], addr); err != nil {
					return
				}
				path.bytes.Add(int64(n))
			}
		}()
		return p
	}
	buf := make([]byte, 65535)
	for {
		size, addr, err := l.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		mu.Lock()
		p := peers[addr]
		if p == nil {
			p = start(addr)
		}
		mu.Unlock()
		if p == nil {
			continue
		}
		p.conn.SetReadDeadline(time.Now().Add(associationTimeout))
		if _, e := p.conn.Write(buf[:size]); e != nil {
			a.failed(p.path)
			p.conn.Close()
		}
	}
}

func (a *access) close() {
	a.cancel()
	if a.listener != nil {
		a.listener.Close()
	}
}
func (r *router) reconcileAccess() {
	if r.access == nil {
		r.access = map[string]*access{}
	}
	desired := map[string]profile{}
	for _, p := range r.book.Current.Items {
		if p.visitor() && p.Enabled {
			desired[p.ID] = p
		}
	}
	for id, a := range r.access {
		p, ok := desired[id]
		if !ok || a.ctx.Err() != nil || a.cfg.Port != p.Port || a.cfg.Mode != p.Mode || a.cfg.Certificate != p.Certificate || !slices.Equal(a.cfg.Edges, p.Edges) {
			a.close()
			delete(r.access, id)
		}
	}
	for id, p := range desired {
		if r.access[id] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		a := &access{r: r, cfg: p, ctx: ctx, cancel: cancel, cursor: rand.IntN(len(p.Edges))}
		if p.Mode == "access-balanced" {
			a.tlsConfig, _ = visitorConfig(p.Certificate)
		}
		for _, k := range p.Edges {
			a.paths = append(a.paths, &accessPath{pathStats: pathStats{Address: k, Phase: "idle"}})
		}
		r.access[id] = a
		if p.transport() == "tcp" {
			ln, e := net.Listen("tcp4", p.target())
			if e != nil {
				cancel()
				continue
			}
			a.listener = ln
			go a.acceptTCP(ln)
		} else {
			ln, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p.Port})
			if e != nil {
				cancel()
				continue
			}
			a.listener = ln
			go a.acceptUDP(ln)
		}
	}
}
func (r *router) closeAccess() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.access {
		a.close()
	}
}
