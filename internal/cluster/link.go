// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fatedier/yamux"
)

const transport = "rcfrp-stream-v1"

func muxConfig() *yamux.Config {
	c := yamux.DefaultConfig()
	c.EnableKeepAlive = true
	c.KeepAliveInterval = 12 * time.Second
	c.StreamOpenTimeout = 9 * time.Second
	c.StreamCloseTimeout = 30 * time.Second
	c.MaxStreamWindowSize = 1024 * 1024
	c.LogOutput = io.Discard
	return c
}

type prefetched struct {
	net.Conn
	reader *bufio.Reader
}

func (c prefetched) Read(b []byte) (int, error) { return c.reader.Read(b) }

type Stream func(net.Conn, netip.AddrPort)

// Publish uses a one-use ticket for this node only. Sibling relays never
// receive an account session or any credentials permitting administrative calls.
func (c *Client) Publish(ctx context.Context, secret string, b Bind, node int, ready func(bool), handle Stream) error {
	if node < 0 || node >= len(c.network.Nodes) {
		return unavailable
	}
	var permit Permit
	if e := c.call(ctx, secret, "ticket", Ticket{ID: b.ID, Node: node}, &permit); e != nil {
		return e
	}
	n := c.network.Nodes[node]
	conf, e := n.TLS()
	if e != nil {
		return e
	}
	d := tls.Dialer{Config: conf, NetDialer: &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}}
	raw, e := d.DialContext(ctx, "tcp4", n.Address())
	if e != nil {
		return errors.New("组织中继连接失败")
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	raw.SetDeadline(time.Now().Add(10 * time.Second))
	q, _ := http.NewRequestWithContext(ctx, "POST", "https://"+n.Address()+prefix+"tunnel", nil)
	q.Header.Set("Authorization", "Bearer "+permit.Key)
	q.Header.Set("Upgrade", transport)
	q.Header.Set("Connection", "Upgrade")
	if e = q.Write(raw); e != nil {
		return unavailable
	}
	br := bufio.NewReader(raw)
	res, e := http.ReadResponse(br, q)
	if e != nil {
		return unavailable
	}
	if res.StatusCode != 101 || res.Header.Get("Upgrade") != transport || res.Header.Get("X-Rcfrp-Bind") != strconv.Itoa(b.Port)+"/"+b.Protocol {
		return errors.New("入口注册失败，请检查授权和端口占用")
	}
	raw.SetDeadline(time.Time{})
	session, e := yamux.Client(prefetched{raw, br}, muxConfig())
	if e != nil {
		return e
	}
	var workers sync.WaitGroup
	defer workers.Wait()
	defer session.Close()
	ready(true)
	defer ready(false)
	for {
		stream, e := session.Accept()
		if e != nil {
			return e
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer stream.Close()
			stream.SetReadDeadline(time.Now().Add(8 * time.Second))
			var head [6]byte
			if _, err := io.ReadFull(stream, head[:]); err != nil {
				return
			}
			stream.SetReadDeadline(time.Time{})
			peer := netip.AddrPortFrom(netip.AddrFrom4([4]byte(head[:4])), binary.BigEndian.Uint16(head[4:]))
			if !peer.IsValid() || peer.Addr().IsUnspecified() || peer.Addr().IsMulticast() || peer.Port() == 0 {
				return
			}
			handle(stream, peer)
		}()
	}
}

type line struct {
	active          atomic.Int32
	server          *Server
	ctx             context.Context
	end             context.CancelFunc
	session         *yamux.Session
	tc              net.Listener
	uc              *net.UDPConn
	wg              sync.WaitGroup
	slots           chan struct{}
	mu              sync.Mutex
	key             string
	remaining, used int64
}

func (s *Server) openLink(w http.ResponseWriter, q *http.Request, secret string) {
	if q.Header.Get("Upgrade") != transport || !strings.EqualFold(q.Header.Get("Connection"), "upgrade") || q.ContentLength != 0 {
		http.NotFound(w, q)
		return
	}
	// Join the drain group before an HTTP connection can be hijacked.
	// No new requests may join once the shutdown waiter takes the gate.
	s.gate.Lock()
	if s.closing || s.ctx.Err() != nil {
		s.gate.Unlock()
		http.Error(w, "shutting down", http.StatusServiceUnavailable)
		return
	}
	s.wg.Add(1)
	s.gate.Unlock()
	defer s.wg.Done()
	permit, e := s.spend(q.Context(), credit{Ticket: secret})
	if e != nil || permit.Lease == "" {
		http.Error(w, "not authorized", 403)
		return
	}
	bind := permit.Binding
	host := net.JoinHostPort(s.bind, strconv.Itoa(bind.Port))
	p := &line{server: s, key: permit.Lease, slots: make(chan struct{}, 256)}
	p.ctx, p.end = context.WithCancel(s.ctx)
	defer p.end()
	defer p.refund()
	if bind.Protocol == "udp" {
		var addr *net.UDPAddr
		addr, e = net.ResolveUDPAddr("udp4", host)
		if e == nil {
			p.uc, e = net.ListenUDP("udp4", addr)
		}
		if p.uc != nil {
			defer p.uc.Close()
		}
	} else {
		p.tc, e = net.Listen("tcp4", host)
		if p.tc != nil {
			defer p.tc.Close()
		}
	}
	if e != nil {
		http.Error(w, "port unavailable", 409)
		return
	}
	raw, buf, e := http.NewResponseController(w).Hijack()
	if e != nil {
		return
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(5 * time.Second))
	if _, e = buf.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + transport + "\r\nX-Rcfrp-Bind: " + strconv.Itoa(bind.Port) + "/" + bind.Protocol + "\r\n\r\n"); e != nil || buf.Flush() != nil {
		return
	}
	raw.SetDeadline(time.Time{})
	p.session, e = yamux.Server(prefetched{raw, buf.Reader}, muxConfig())
	if e != nil {
		return
	}
	s.load.links.Add(1)
	s.load.touch()
	defer func() { s.load.links.Add(-1); s.load.touch() }()
	stop := context.AfterFunc(p.ctx, func() {
		raw.Close()
		if p.tc != nil {
			p.tc.Close()
		}
		if p.uc != nil {
			p.uc.Close()
		}
	})
	defer stop()
	// Only the relay can initiate a work stream. Shutdown the entire binding if
	// an agent initiates one. There is no opposite-direction dial facility.
	go func() {
		if stream, e := p.session.Accept(); e == nil {
			stream.Close()
		}
		p.end()
	}()
	p.wg.Add(1)
	go func() { defer p.wg.Done(); p.heartbeat() }()
	if p.uc != nil {
		p.datagrams()
	} else {
		p.streams()
	}
	p.end()
	p.session.Close()
	p.wg.Wait()
}
func (p *line) refund() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.server.spend(ctx, credit{Lease: p.key, Used: p.used, Close: true})
}
func (p *line) renew(ask int64) bool {
	ctx, cancel := context.WithTimeout(p.ctx, 5*time.Second)
	defer cancel()
	a, e := p.server.spend(ctx, credit{Lease: p.key, Used: p.used, Need: ask, Active: int(p.active.Load())})
	if e != nil || ask > 0 && a.Bytes <= 0 {
		p.end()
		return false
	}
	if a.DelayMS > 0 {
		select {
		case <-time.After(time.Duration(a.DelayMS) * time.Millisecond):
		case <-p.ctx.Done():
			return false
		}
	}
	p.remaining += a.Bytes
	return true
}
func (p *line) charge(n int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.remaining < int64(n) {
		if p.ctx.Err() != nil || !p.renew(largeBlock) {
			return false
		}
	}
	if p.ctx.Err() != nil {
		return false
	}
	p.remaining -= int64(n)
	p.used += int64(n)
	p.server.load.bytes.Add(int64(n))
	return true
}
func (p *line) heartbeat() {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-t.C:
			p.mu.Lock()
			ok := p.renew(0)
			p.mu.Unlock()
			if !ok {
				return
			}
		}
	}
}
func (p *line) open(peer netip.AddrPort) (net.Conn, error) {
	stream, e := p.session.Open()
	if e != nil {
		return nil, e
	}
	var head [6]byte
	a := peer.Addr().As4()
	copy(head[:], a[:])
	binary.BigEndian.PutUint16(head[4:], peer.Port())
	stream.SetWriteDeadline(time.Now().Add(6 * time.Second))
	if _, e = stream.Write(head[:]); e != nil {
		stream.Close()
		return nil, e
	}
	stream.SetWriteDeadline(time.Time{})
	return stream, nil
}

var pool = sync.Pool{New: func() any { var b [32 << 10]byte; return &b }}

func (p *line) pump(dst, src net.Conn) {
	buf := pool.Get().(*[32 << 10]byte)
	defer pool.Put(buf)
	for {
		n, e := src.Read(buf[:])
		if n > 0 {
			if !p.charge(n) {
				return
			}
			dst.SetWriteDeadline(time.Now().Add(45 * time.Second))
			if k, err := dst.Write(buf[:n]); err != nil || k != n {
				return
			}
		}
		if e != nil {
			return
		}
	}
}
func (p *line) streams() {
	for {
		conn, e := p.tc.Accept()
		if e != nil {
			return
		}
		select {
		case p.slots <- struct{}{}:
		default:
			conn.Close()
			continue
		}
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer func() { <-p.slots }()
			defer conn.Close()
			defer p.working()()
			stop := context.AfterFunc(p.ctx, func() { conn.Close() })
			defer stop()
			stream, e := p.open(conn.RemoteAddr().(*net.TCPAddr).AddrPort())
			if e != nil {
				return
			}
			defer stream.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				p.pump(stream, conn)
				stream.Close()
			}()
			p.pump(conn, stream)
			conn.(*net.TCPConn).CloseWrite()
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			<-done
		}()
	}
}
