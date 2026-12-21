// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"context"
	"encoding/json"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestSharedHubHeartbeatAndAdmission(t *testing.T) {
	s, c, port := start(t)
	ctx := t.Context()
	a, e := s.hub.login(11, "Host")
	must(t, e)
	v, e := c.Account(ctx, a.Session)
	must(t, e)
	b := Bind{ID: token(), Protocol: "tcp", Port: port}
	_, e = c.Sync(ctx, a.Session, Sync{Device: token(), Revision: v.Revision, Tunnels: []Bind{b}})
	must(t, e)
	deadline := time.Now().Add(13 * time.Second)
	for s.Summary().Online != 2 {
		if time.Now().After(deadline) {
			t.Fatal("secondary heartbeat missing")
		}
		time.Sleep(20 * time.Millisecond)
	}
	view, e := c.Members(ctx, a.Session)
	must(t, e)
	yes(t, len(view.Relays) == 2 && view.Relays[0].Number == 1 && view.Relays[1].Number == 2 && view.Relays[1].Online && view.Relays[1].Version != "" && view.Relays[1].Accepting, "one live Hub inventory")
	raw, e := json.Marshal(view)
	must(t, e)
	var safe map[string]any
	must(t, json.Unmarshal(raw, &safe))
	for _, row := range safe["Relays"].([]any) {
		for k := range row.(map[string]any) {
			switch k {
			case "Number", "Address", "Online", "Accepting", "Seen", "Version", "Active", "Listeners", "Traffic":
			default:
				t.Fatal("unexpected relay detail", k)
			}
		}
	}
	yes(t, c.call(ctx, a.Session, "heartbeat/1", s.report(), nil) != nil, "account is not a relay")
	yes(t, c.call(ctx, s.cfg.Peers[1], "heartbeat/2", s.report(), nil) != nil, "other node")
	yes(t, c.call(ctx, s.cfg.Peers[1], "heartbeat/1", map[string]any{"Version": "bad"}, nil) != nil, "report validation")
	yes(t, c.call(ctx, s.cfg.Peers[1], "account", struct{}{}, nil) != nil, "node is not a user")
	staff, e := s.hub.login(22, "Staff")
	must(t, e)
	set := func(session string, cmd Change) error {
		status, e := c.Account(ctx, session)
		if e != nil {
			return e
		}
		cmd.Revision = status.Revision
		return c.Change(ctx, session, cmd)
	}
	must(t, set(a.Session, Change{Action: "approve", Target: 22}))
	must(t, set(a.Session, Change{Action: "role", Target: 22, Role: Admin}))
	yes(t, set(staff.Session, Change{Action: "relay", Node: 2}) != nil, "only owner reconfigures nodes")
	yes(t, set(a.Session, Change{Action: "relay", Node: 0}) != nil, "explicit node number required")
	key := hash(a.Session)
	permit, e := s.hub.ticket(key, Ticket{b.ID, 1})
	must(t, e)
	must(t, set(a.Session, Change{Action: "relay", Node: 2}))
	_, e = s.hub.claim(1, permit.Key)
	yes(t, e != nil, "ticket issued before pause")
	_, e = s.hub.ticket(key, Ticket{b.ID, 1})
	yes(t, e != nil, "paused node accepted new tunnel")
	_, e = s.hub.ticket(key, Ticket{b.ID, 0})
	must(t, e)
	view, e = c.Members(ctx, staff.Session)
	must(t, e)
	yes(t, view.Relays[0].Accepting && !view.Relays[1].Accepting, "relay admission state")
	st, e := Open(s.hub.path, 11, []int{port}, 2)
	must(t, e)
	yes(t, st.db.Paused[1], "pause survives restart")
	must(t, set(a.Session, Change{Action: "relay", Node: 2, Enabled: true}))
	life, cancel := context.WithCancel(ctx)
	defer cancel()
	online := make(chan bool, 2)
	down := make(chan error, 1)
	go func() {
		down <- c.Publish(life, a.Session, b, 1, func(up bool) { online <- up }, func(net.Conn, netip.AddrPort) {})
	}()
	select {
	case <-time.After(6 * time.Second):
		t.Fatal("resume failed")
	case e := <-down:
		t.Fatal(e)
	case up := <-online:
		yes(t, up, "online")
	}
	must(t, set(a.Session, Change{Action: "relay", Node: 2}))
	select {
	case <-time.After(3500 * time.Millisecond):
	case <-down:
		t.Fatal("pause disconnected existing tunnel")
	case <-online:
		t.Fatal("disconnected before shutdown")
	}
	cancel()
	select {
	case <-time.After(6 * time.Second):
		t.Fatal("client did not stop")
	case <-down:
	}
	s.reportMu.Lock()
	s.reports[1].at = time.Now().Add(-freshFor - time.Second)
	s.reportMu.Unlock()
	yes(t, !s.relayViews()[1].Online, "stale link")
	t.Log("two nodes, one Hub, per-node heartbeat, role checks, admission persistence, active tunnel preserved")
}
