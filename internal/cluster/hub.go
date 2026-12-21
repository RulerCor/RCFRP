// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"context"
	"regexp"
	"strconv"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
)

// Reports identify the node by its pre-provisioned key. Ignore remote clocks
// and never accept node addresses or control settings from a follower.
type relayReport struct {
	Version           string
	Active, Listeners int
	Traffic           int64
}
type measurement struct {
	relayReport
	at time.Time
}
type Location struct {
	Category string `json:",omitempty"`
	Region   string `json:",omitempty"`
}
type RelayView struct {
	Number            int
	Address           string
	Online, Accepting bool
	Seen              int64
	Location
	relayReport
}
type Summary struct {
	OwnerJavaPort int `json:",omitempty"`
	Role          string
	Connected     bool
	Online, Total int
}

const reportPeriod = 8 * time.Second
const freshFor = 3 * reportPeriod

var releaseNumber = regexp.MustCompile("^[0-9]{1,6}[.][0-9]{1,6}[.][0-9]{1,6}$")

func (s *Server) report() relayReport {
	return relayReport{Version: rcfrp.Version, Active: int(s.load.active.Load()), Listeners: int(s.load.links.Load()), Traffic: s.load.bytes.Load()}
}

func (s *Server) heartbeat(ctx context.Context) {
	t := time.NewTicker(reportPeriod)
	defer t.Stop()
	path := "heartbeat/" + strconv.Itoa(s.cfg.Index)
	for {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
		e := s.upstream.call(attempt, s.cfg.PeerKey, path, s.report(), nil)
		cancel()
		if e == nil {
			s.ack.Store(time.Now().UnixNano())
		}
		select {
		case <-t.C:
		case <-ctx.Done():
			return
		}
	}
}

func (s *Server) receive(node int, raw []byte) error {
	var r relayReport
	if node <= 0 || node >= len(s.cfg.Network.Nodes) || Decode(raw, &r) != nil || !releaseNumber.MatchString(r.Version) || r.Traffic < 0 || r.Listeners < 0 || r.Listeners > 65535 || r.Active < 0 || r.Active > 65535*256 {
		return unavailable
	}
	s.reportMu.Lock()
	s.reports[node] = measurement{r, time.Now()}
	s.reportMu.Unlock()
	return nil
}

// One authority serves all nodes. Live activity never changes the durable
// settings revision and therefore cannot invalidate a concurrent admin form.
func (s *Server) relayViews() []RelayView {
	if s.hub == nil {
		return nil
	}
	v := make([]RelayView, len(s.cfg.Network.Nodes))
	s.hub.mu.Lock()
	for i, n := range s.cfg.Network.Nodes {
		v[i] = RelayView{Number: i + 1, Address: n.Address(), Accepting: !s.hub.db.Paused[i], Location: s.cfg.Locations[i]}
	}
	s.hub.mu.Unlock()
	s.reportMu.Lock()
	defer s.reportMu.Unlock()
	now := time.Now()
	for i := range v {
		m := s.reports[i]
		if i == 0 {
			m = measurement{s.report(), now}
		}
		if m.at.IsZero() {
			continue
		}
		v[i].Seen = m.at.Unix()
		v[i].Online = now.Sub(m.at) < freshFor
		v[i].relayReport = m.relayReport
	}
	return v
}

// Summary is also available on the local, service-private update socket.
// It includes no credentials, addresses or account details.
func (s *Server) Summary() Summary {
	v := Summary{Role: "Hub", Total: len(s.cfg.Network.Nodes), Connected: true}
	if s.hub == nil {
		v.Role = "Relay"
		v.Connected = time.Since(time.Unix(0, s.ack.Load())) < freshFor
		if v.Connected {
			v.Online = 1
		}
		return v
	}
	if s.hub.ownerJava != nil {
		v.OwnerJavaPort = s.hub.ownerJava.Port
	}
	for _, n := range s.relayViews() {
		if n.Online {
			v.Online++
		}
	}
	return v
}
