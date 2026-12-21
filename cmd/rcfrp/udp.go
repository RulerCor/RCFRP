// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"time"

	"github.com/fatedier/frp/pkg/msg"
	frpwire "github.com/fatedier/frp/pkg/proto/wire"
)

type udpBinding struct {
	profile
	ctx    context.Context
	cancel context.CancelFunc
}

func (n *edge) updateDatagrams(p profile, enabled bool) {
	old := n.udp.Load()
	if old != nil && enabled && reflect.DeepEqual(old.profile, p) {
		return
	}
	var next *udpBinding
	if enabled {
		ctx, cancel := context.WithCancel(context.Background())
		next = &udpBinding{p, ctx, cancel}
	}
	n.udp.Store(next)
	if old != nil {
		old.cancel()
	}
}

const associationTimeout = 60 * time.Second

type association struct {
	binding *udpBinding
	conn    *net.UDPConn
}

func (r *router) datagrams(n *edge, c net.Conn) {
	defer c.Close()
	wire, err := msg.NewUDPPacketReadWriter(c, frpwire.ProtocolV2, frpwire.UDPPacketCodecBinary)
	if err != nil {
		return
	}
	var writer sync.Mutex
	send := func(m msg.Message) bool {
		writer.Lock()
		defer writer.Unlock()
		c.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if wire.WriteMsg(m) != nil {
			c.Close()
			return false
		}
		return true
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				if !send(&msg.Ping{}) {
					return
				}
			}
		}
	}()
	var mu sync.Mutex
	peers := map[netip.AddrPort]*association{}
	defer func() {
		mu.Lock()
		defer mu.Unlock()
		for _, a := range peers {
			a.conn.Close()
		}
	}()
	start := func(b *udpBinding, peer netip.AddrPort) *association {
		if !r.acquire() {
			n.info.limited.Add(1)
			return nil
		}
		addr, err := net.ResolveUDPAddr("udp", b.target())
		if err != nil {
			r.release()
			return nil
		}
		conn, err := net.DialUDP("udp", nil, addr)
		if err != nil {
			n.info.unreachable.Add(1)
			r.release()
			return nil
		}
		a := &association{b, conn}
		peers[peer] = a
		n.udpActive.Add(1)
		conn.SetReadDeadline(time.Now().Add(associationTimeout))
		go func() {
			defer r.release()
			defer n.udpActive.Add(-1)
			defer conn.Close()
			stop := context.AfterFunc(b.ctx, func() { conn.Close() })
			defer stop()
			defer func() {
				mu.Lock()
				if peers[peer] == a {
					delete(peers, peer)
				}
				mu.Unlock()
			}()
			buf := make([]byte, 65535)
			remote := net.UDPAddrFromAddrPort(peer)
			for {
				size, e := conn.Read(buf)
				if e != nil || b.ctx.Err() != nil {
					return
				}
				conn.SetReadDeadline(time.Now().Add(associationTimeout))
				if !send(&msg.UDPPacket{RemoteAddr: remote, Content: buf[:size]}) {
					return
				}
				n.udpBytes.Add(int64(size))
			}
		}()
		return a
	}
	for {
		var pkt msg.UDPPacket
		if err := wire.ReadMsgInto(&pkt); err != nil {
			return
		}
		b := n.udp.Load()
		if b == nil || pkt.RemoteAddr == nil || len(pkt.Content) > 65507 {
			continue
		}
		peer := pkt.RemoteAddr.AddrPort()
		if !peer.IsValid() || peer.Port() == 0 || !b.permits(peer.Addr().String()) {
			n.info.rejected.Add(1)
			continue
		}
		mu.Lock()
		a := peers[peer]
		if a == nil || a.binding != b {
			a = start(b, peer)
		}
		mu.Unlock()
		if a != nil && b.ctx.Err() == nil {
			a.conn.SetReadDeadline(time.Now().Add(associationTimeout))
			payload := pkt.Content
			if b.Proxy != "" {
				prefix, err := proxyPrefix(n, b.profile, peer.Addr().String(), int(peer.Port()))
				if err != nil || len(prefix)+len(payload) > 65507 {
					continue
				}
				payload = append(prefix, payload...)
			}
			if _, err := a.conn.Write(payload); err != nil {
				a.conn.Close()
			} else {
				n.udpReceived.Add(int64(len(pkt.Content)))
			}
		}
	}
}
