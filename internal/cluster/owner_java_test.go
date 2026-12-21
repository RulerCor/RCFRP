// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"testing"
	"time"
)

func TestIsolatedListenerAddresses(t *testing.T) {
	for addr, want := range map[string]string{"127.0.0.2": "127.0.0.2", "127.0.0.3": "127.0.0.3", "192.0.2.77": "0.0.0.0"} {
		if got := (Node{Host: addr}).ListenHost(); got != want {
			t.Fatalf("node %s listens on %s, expected %s", addr, got, want)
		}
	}
}

func TestReservedOwnerJava(t *testing.T) {
	cfg, e := Provision(example("24000-24004"))
	must(t, e)
	for _, bad := range []string{"18443", "17890", "22", "70000", "24002", "24001-24002"} {
		t.Setenv("RCFRP_OWNER_JAVA_PORT", bad)
		_, e = cfg[0].VerifyOptions()
		yes(t, e != nil, "offline check accepted "+bad)
		_, e = NewServer(cfg[0], t.TempDir())
		yes(t, e != nil, "unsafe reservation "+bad)
	}
	t.Setenv("RCFRP_OWNER_JAVA_PORT", "25565")
	port, e := cfg[0].VerifyOptions()
	must(t, e)
	yes(t, port == 25565, "offline reservation check")
	port, e = cfg[1].VerifyOptions()
	must(t, e)
	yes(t, port == 0, "relay must ignore Hub-only settings")
	dir := t.TempDir()
	server, e := NewServer(cfg[0], dir)
	must(t, e)
	s := server.hub
	yes(t, server.Summary().OwnerJavaPort == 25565, "Hub-only reservation")
	a, e := s.login(11, "Owner")
	must(t, e)
	b, e := s.login(11, "Owner")
	must(t, e)
	stranger, e := s.login(22, "Owner")
	must(t, e)
	k, k2, k3 := hash(a.Session), hash(b.Session), hash(stranger.Session)
	v, e := s.account(k)
	must(t, e)
	special := v.OwnerJava
	yes(t, special != nil && special.Port == 25565 && special.UserID == 11 && v.Next == 24000, "fixed TCP outside regular pool")
	must(t, s.change(k, Change{Action: "approve", Target: 22, Revision: v.Revision}))
	v, e = s.account(k3)
	must(t, e)
	yes(t, v.OwnerJava == nil && v.Next == 24000, "no member grant")
	_, e = s.ticket(k3, Ticket{ID: special.ID})
	yes(t, e != nil, "member denied")
	_, e = s.reconcile(k3, Sync{Device: token(), Revision: v.Revision, Tunnels: []Bind{{ID: token(), Protocol: "tcp", Port: 25565}}})
	yes(t, e != nil, "no reservation via sync")
	_, e = s.reconcile(k, Sync{Device: token(), Revision: v.Revision, Tunnels: []Bind{{ID: special.ID, Protocol: "tcp", Port: 24000}}})
	yes(t, e != nil, "cannot replace identity with ordinary ID")
	must(t, s.change(k, Change{Action: "limits", Plan: Owner, Limits: Limits{Tunnels: 1}, Revision: v.Revision}))
	v, e = s.account(k)
	must(t, e)
	yes(t, v.Next == 0, "custom Owner slot limit")
	_, e = s.reconcile(k, Sync{Device: token(), Revision: v.Revision, Tunnels: []Bind{{ID: token(), Protocol: "tcp", Port: 24000}}})
	yes(t, e != nil, "slot counted on sync")
	now := time.Now()
	s.clock = func() time.Time { return now }
	grant, e := s.ticket(k, Ticket{ID: special.ID, Node: 0})
	must(t, e)
	_, e = s.claim(0, grant.Key)
	must(t, e)
	other, e := s.ticket(k2, Ticket{ID: special.ID, Node: 1})
	must(t, e)
	_, e = s.claim(1, other.Key)
	yes(t, e != nil, "cannot split across owner devices")
	grant, e = s.ticket(k, Ticket{ID: special.ID, Node: 1})
	must(t, e)
	_, e = s.claim(1, grant.Key)
	must(t, e)
	now = now.Add(16 * time.Second)
	other, e = s.ticket(k2, Ticket{ID: special.ID, Node: 1})
	must(t, e)
	_, e = s.claim(1, other.Key)
	must(t, e)
	t.Setenv("RCFRP_OWNER_JAVA_PORT", "")
	normal, e := NewServer(cfg[0], dir)
	must(t, e)
	v, e = normal.hub.account(k)
	must(t, e)
	yes(t, v.OwnerJava == nil && v.Next == 24000 && len(v.Assigned) == 0, "disable without database changes")
}
