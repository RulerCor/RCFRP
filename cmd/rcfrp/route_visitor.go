// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"time"
)

type offer struct {
	address string
	ticket  routeTicket
}

// The visitor accepts at most one redirect, and only to a destination from
// its own access file. No untrusted hostname is resolved or dialed.
func (a *access) reserveExact(address string) *accessPath {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.paths {
		if p.Address == address {
			p.Sessions++
			return p
		}
	}
	return nil
}

// Never send application bytes or open a backend on an exploratory connection.
// Once committed we must not try a second backend, even on a short write.
func (a *access) negotiate(ctx context.Context, p *accessPath, op byte, token routeTicket) (net.Conn, *offer, bool) {
	attempt, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
	defer cancel()
	start := time.Now()
	var d net.Dialer
	raw, err := d.DialContext(attempt, "tcp4", p.Address)
	if err != nil {
		return nil, nil, false
	}
	keep := false
	defer func() {
		if !keep {
			raw.Close()
		}
	}()
	end, _ := attempt.Deadline()
	raw.SetDeadline(end)
	secure := tls.Client(raw, a.tlsConfig)
	if secure.HandshakeContext(attempt) != nil {
		return nil, nil, false
	}
	request := []byte{op}
	if op == routeClaim || op == routeStay {
		request = append(request, token[:]...)
	}
	if _, err = secure.Write(request); err != nil {
		return nil, nil, false
	}
	var action [1]byte
	if _, err = io.ReadFull(secure, action[:]); err != nil {
		return nil, nil, false
	}
	switch action[0] {
	case routeReady:
		if attempt.Err() != nil {
			return nil, nil, false
		}
		if _, err = secure.Write([]byte{routeCommit}); err != nil {
			return nil, nil, true
		}
		secure.SetDeadline(time.Time{})
		a.success(p, time.Since(start))
		keep = true
		return secure, nil, true
	case routeMove:
		if op != routeSelect {
			return nil, nil, false
		}
		var b [22]byte
		if _, err = io.ReadFull(secure, b[:]); err != nil {
			return nil, nil, false
		}
		addr := netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[:4])), binary.BigEndian.Uint16(b[4:6]))
		a.success(p, time.Since(start))
		return nil, &offer{addr.String(), routeTicket(b[6:])}, false
	}
	return nil, nil, false
}

func (a *access) dialBalanced() (*accessPath, net.Conn) {
	if a.tlsConfig == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 7*time.Second)
	defer cancel()
	tried := map[string]bool{}
	op := routeSelect
	var token routeTicket
	p := a.reserve(tried)
	for attempts := 0; p != nil; attempts++ {
		if ctx.Err() != nil || attempts >= 5 {
			a.done(p)
			break
		}
		tried[p.Address] = true
		c, hint, committed := a.negotiate(ctx, p, op, token)
		if c != nil {
			return p, c
		}
		a.done(p)
		if hint == nil {
			a.failed(p)
			if committed {
				break
			}
			p = a.reserve(tried)
			continue
		}
		// The suggested edge could be unreachable for this particular visitor.
		// On failure retry the proven path and release its reservation immediately.
		token = hint.ticket
		if !tried[hint.address] {
			if candidate := a.reserveExact(hint.address); candidate != nil {
				tried[hint.address] = true
				c, _, committed = a.negotiate(ctx, candidate, routeClaim, token)
				if c != nil {
					return candidate, c
				}
				a.failed(candidate)
				a.done(candidate)
				if committed {
					break
				}
			}
		}
		op = routeStay
		p = a.reserveExact(p.Address)
	}
	return nil, nil
}
