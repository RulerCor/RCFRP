// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

// Local profiles keep their original organization and GitHub numeric owner.
// Signing out hides these items without converting them into static grants.
func (r *router) scopeLocked() string {
	a := r.org
	if a == nil || a.Session == "" || a.ID <= 0 || a.status.User.ID != a.ID || !a.status.User.Entitled() {
		return ""
	}
	return a.Network.Scope(a.ID)
}
func visibleIn(p profile, scope string) bool { return p.Scope == "" || p.Scope == scope }
func visibleRevision(v revision, scope string) revision {
	var filtered []profile
	for i, p := range v.Items {
		if !visibleIn(p, scope) {
			if filtered == nil {
				filtered = make([]profile, i, len(v.Items))
				copy(filtered, v.Items[:i])
				v.Reason = "本机工作区变更"
			}
		} else if filtered != nil {
			filtered = append(filtered, p)
		}
	}
	if filtered != nil {
		v.Items = filtered
	}
	return v
}
func scopedRestore(now, prior []profile, scope string) []profile {
	out := make([]profile, 0, len(now)+len(prior))
	for _, p := range now {
		if !visibleIn(p, scope) {
			out = append(out, p)
		}
	}
	for _, p := range prior {
		if visibleIn(p, scope) {
			out = append(out, p)
		}
	}
	return out
}
