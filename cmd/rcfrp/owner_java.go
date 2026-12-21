// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"fmt"
	"slices"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

// An opt-in Hub reservation is an account resource. An invitation cannot
// supply a local target or turn a listener on. Only an explicit local Start
// creates an enabled record in the ordinary versioned library.
func (r *router) ownerJavaLocked() (profile, bool) {
	a := r.org
	scope := r.scopeLocked()
	if scope == "" || a.status.User.Role != cluster.Owner || len(a.Network.Nodes) < 2 {
		return profile{}, false
	}
	grant := a.status.OwnerJava
	if grant == nil || grant.Port < 1024 || grant.Port > 65535 || grant.Port == 17890 || *grant != a.Network.OwnerJava(a.ID, grant.Port) {
		return profile{}, false
	}
	p := profile{ID: grant.ID, Scope: scope, Name: "Minecraft Java · 专属", Mode: "auto", Port: 25565}
	for i, n := range a.Network.Nodes {
		if mask := a.status.OwnerJavaNodes; mask != 0 && mask&(uint64(1)<<i) == 0 {
			continue
		}
		if grant.Port == n.Port {
			return profile{}, false
		}
		p.Edges = append(p.Edges, fmt.Sprintf("%s:%d", n.Host, grant.Port))
	}
	return p, len(p.Edges) >= 2
}
func (p profile) reserved() bool { return p.Scope != "" && cluster.IsOwnerJava(p.ID) }

func (r *router) currentLocked() revision {
	v := visibleRevision(r.book.Current, r.scopeLocked())
	special, present := r.ownerJavaLocked()
	if !present && !slices.ContainsFunc(v.Items, profile.reserved) {
		return v
	}
	items := make([]profile, 0, len(v.Items)+1)
	if present {
		items = append(items, special)
	}
	for _, p := range v.Items {
		if p.reserved() {
			if present && p.ID == special.ID && p.Scope == special.Scope && p.Enabled && !p.Archived {
				items[0].Enabled = true
			}
			continue
		}
		items = append(items, p)
	}
	v.Items = items
	return v
}
