// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"sync/atomic"
	"time"
)

// Activity is read only by the local update process. It intentionally has
// no account names, public addresses, session material or per-user metadata.
type load struct {
	active, links, bytes atomic.Int64
	touched              atomic.Int64
}

func (a *load) touch() { a.touched.Store(time.Now().UnixNano()) }
func (p *line) working() func() {
	p.active.Add(1)
	p.server.load.active.Add(1)
	p.server.load.touch()
	return func() {
		p.active.Add(-1)
		p.server.load.active.Add(-1)
		p.server.load.touch()
	}
}
func (s *Server) Activity() (active, links int, idle int64) {
	now := time.Now()
	last := time.Unix(0, s.load.touched.Load())
	active = int(s.load.active.Load())
	links = int(s.load.links.Load())
	if s.hub != nil {
		// The authorization node also gates sessions on the other relays.
		s.hub.mu.Lock()
		if s.hub.lastTraffic.After(last) {
			last = s.hub.lastTraffic
		}
		for _, l := range s.hub.leases {
			if l.Node > 0 && l.Deadline.After(now) {
				links++
				active += l.Active
			}
		}
		s.hub.mu.Unlock()
		s.devices.mu.Lock()
		for _, d := range s.devices.pending {
			if d.expires.After(now) {
				active++
			}
		}
		s.devices.mu.Unlock()
	}
	return active, links, int64(now.Sub(last) / time.Second)
}
