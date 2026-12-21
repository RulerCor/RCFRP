// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"slices"
	"time"
)

// Dedicated TLS listeners only. Ordinary TCP never loses its first bytes and
// does not need a client handshake, including when the backend speaks first.
const (
	routeSelect byte = 1
	routeClaim  byte = 2
	routeStay   byte = 3
	routeReady  byte = 4
	routeMove   byte = 5
	routeCommit byte = 6
)

type routeTicket [16]byte
type routeReservation struct {
	edge    *edge
	id      string
	expires time.Time
}

func (r *router) pruneReservations(now time.Time) {
	for k, v := range r.reservations {
		if !v.expires.After(now) {
			delete(r.reservations, k)
		}
	}
}

// Selection, reservation and admission share the same lock across all
// visitors. A redirected connection holds exactly one place for up to 7s.
func (r *router) assign(n *edge, p profile, snapshot *library, op byte, token routeTicket) (*edge, routeTicket, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	r.pruneReservations(now)
	if r.book != snapshot || r.draining || r.routeKeys[p.ID] == nil {
		return nil, routeTicket{}, false
	}
	switch op {
	case routeSelect:
		counts := map[*edge]int64{}
		for _, ticket := range r.reservations {
			counts[ticket.edge]++
		}
		cost := func(x *edge) float64 { return float64(8*(x.active.Load()+counts[x])) + min(1000, x.rate)/10 }
		best, score := n, cost(n)
		if len(r.reservations) < 256 {
			for _, other := range r.nodes {
				if other == n || !slices.Contains(p.Edges, other.key()) || other.up == nil || !other.up() {
					continue
				}
				// Avoid a second dial for tiny rate differences.
				if c := cost(other); c+1 < score {
					best, score = other, c
				}
			}
		}
		if best != n {
			if r.reservations == nil {
				r.reservations = map[routeTicket]routeReservation{}
			}
			rand.Read(token[:])
			r.reservations[token] = routeReservation{best, p.ID, now.Add(7 * time.Second)}
			return best, token, true
		}
	case routeClaim:
		v, ok := r.reservations[token]
		if !ok || v.edge != n || v.id != p.ID {
			return nil, routeTicket{}, false
		}
		delete(r.reservations, token)
	case routeStay:
		if v, ok := r.reservations[token]; ok && v.id == p.ID {
			delete(r.reservations, token)
		}
		// The suggested path could not be reached by this visitor. Do not loop.
	default:
		return nil, routeTicket{}, false
	}
	n.active.Add(1)
	return n, routeTicket{}, true
}

func (r *router) serveBalanced(n *edge, c net.Conn, p profile, snapshot *library, key *routeIdentity, peer string, port int) {
	if key == nil {
		return
	}
	c.SetDeadline(time.Now().Add(8 * time.Second))
	conn := tls.Server(c, key.conf)
	defer conn.Close()
	if conn.Handshake() != nil || conn.ConnectionState().NegotiatedProtocol != routeProtocol {
		return
	}
	var op [1]byte
	var token routeTicket
	if _, e := io.ReadFull(conn, op[:]); e != nil {
		return
	}
	if op[0] == routeClaim || op[0] == routeStay {
		if _, e := io.ReadFull(conn, token[:]); e != nil {
			return
		}
	}
	target, ticket, ok := r.assign(n, p, snapshot, op[0], token)
	if !ok {
		return
	}
	if target != n {
		// This address is only a hint. The visitor must intersect it with its
		// own endpoint list before it can make a second connection.
		var reply [23]byte
		reply[0] = routeMove
		addr, e := netip.ParseAddr(target.host)
		if e != nil || !addr.Is4() {
			return
		}
		copy(reply[1:5], addr.AsSlice())
		binary.BigEndian.PutUint16(reply[5:7], uint16(target.port))
		copy(reply[7:], ticket[:])
		conn.Write(reply[:])
		return
	}
	defer n.active.Add(-1)
	if _, e := conn.Write([]byte{routeReady}); e != nil {
		return
	}
	if _, e := io.ReadFull(conn, op[:]); e != nil || op[0] != routeCommit {
		return
	}
	// Never contact the application on a probe, redirect or abandoned dial.
	r.mu.Lock()
	current := r.book == snapshot && !r.draining
	r.mu.Unlock()
	if !current {
		return
	}
	prefix, e := proxyPrefix(n, p, peer, port)
	if e != nil {
		return
	}
	conn.SetDeadline(time.Time{})
	forward(n, conn, p.target(), prefix)
}
