// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"path/filepath"
	"testing"
)

func TestNodeSelectionAndDeviceBinding(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "organization.json"), 11, []int{24000}, 2)
	must(t, e)
	owner, e := s.login(11, "Host")
	must(t, e)
	key := hash(owner.Session)
	must(t, s.change(key, Change{Action: "onboarding", Enabled: true, Revision: s.db.Revision}))
	device := token()
	member, e := s.login(81, "Member")
	must(t, e)
	account := hash(member.Session)
	_, e = s.accountDevice(account, device)
	must(t, e)
	b := Bind{ID: token(), Protocol: "tcp", Port: 24000, NodeMask: 3}
	request := func(device string) error {
		_, e := s.reconcile(account, Sync{Device: device, Revision: s.db.Revision, Tunnels: []Bind{b}})
		return e
	}
	yes(t, request(device) != nil, "standard plan cannot save multiple nodes")
	b.NodeMask = 0
	must(t, request(device))
	secondary, e := s.ticket(account, Ticket{b.ID, 1})
	must(t, e)
	first, e := s.claim(1, secondary.Key)
	must(t, e)
	primary, e := s.ticket(account, Ticket{b.ID, 0})
	must(t, e)
	_, e = s.claim(0, primary.Key)
	yes(t, e != nil, "legacy single-node grant cannot register a second listener")
	_, e = s.quota(1, credit{Lease: first.Lease, Close: true})
	must(t, e)
	b.NodeMask = 2
	yes(t, request(token()) != nil, "session belongs to a different client")
	must(t, request(device))
	_, e = s.ticket(account, Ticket{b.ID, 0})
	yes(t, e != nil, "unselected primary rejected")
	_, e = s.ticket(account, Ticket{b.ID, 1})
	must(t, e)
	other, e := s.loginDevice(81, "Member", token())
	must(t, e)
	_, e = s.ticket(hash(other.Session), Ticket{b.ID, 1})
	yes(t, e != nil, "different client of the same account cannot publish this tunnel")
	must(t, s.change(key, Change{Action: "plan", Plan: VIP, Target: 81, Revision: s.db.Revision}))
	b.NodeMask = 3
	must(t, request(device))
	_, e = s.ticket(account, Ticket{b.ID, 0})
	must(t, e)
	_, e = s.ticket(account, Ticket{b.ID, 1})
	must(t, e)
	must(t, s.change(key, Change{Action: "plan", Plan: Standard, Target: 81, Revision: s.db.Revision}))
	_, e = s.ticket(account, Ticket{b.ID, 1})
	yes(t, e != nil, "second node blocked immediately after downgrade")
	_, e = s.ticket(account, Ticket{b.ID, 0})
	must(t, e)
}
