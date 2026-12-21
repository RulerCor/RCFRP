// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"fmt"
	"slices"
	"strings"
)

type shortcut struct {
	ID, Label, Address string
	Enabled            bool
}

func playerAddress(n *edge) string {
	name := "rcfrp." + strings.ReplaceAll(n.host, ".", "-") + ".sslip.io"
	if n.port != 25565 {
		name += fmt.Sprintf(":%d", n.port)
	}
	return name
}
func publicAddress(p profile, n *edge) string {
	if p.Mode == "auto" {
		return playerAddress(n)
	}
	if p.web() {
		if p.Mode == "http" && n.port == 80 || p.Mode == "https" && n.port == 443 {
			return p.Mode + "://" + p.Domain
		}
		return fmt.Sprintf("%s://%s:%d", p.Mode, p.Domain, n.port)
	}
	if p.Mode == "direct" && n.port == 25565 {
		return n.host
	}
	return n.key()
}
func (r *router) shortcuts() (int, []shortcut) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rows := []shortcut{}
	for _, p := range r.currentLocked().Items {
		if p.Archived || !visibleIn(p, r.scopeLocked()) {
			continue
		}
		proto := "tcp"
		if p.Mode == "udp" {
			proto = "udp"
		}
		row := shortcut{ID: p.ID, Enabled: p.Enabled, Label: strings.ReplaceAll(p.Name, "&", "&&")}
		if p.visitor() {
			if a := r.access[p.ID]; p.Enabled && a != nil && a.status().Bound {
				row.Address = p.target()
			}
		} else if p.Enabled && p.Mode != "balanced" {
			for _, n := range r.nodes {
				if !p.on(n) || !slices.Contains(p.Edges, n.key()) {
					continue
				}
				if ready, _ := n.status(proto); ready {
					row.Address = publicAddress(p, n)
					break
				}
			}
		}
		rows = append(rows, row)
	}
	return r.book.Current.Version, rows
}
func (r *router) toggleShortcut(revision int, item shortcut) error {
	action := "start"
	if item.Enabled {
		action = "stop"
	}
	return r.apply(change{Action: action, Version: revision, Item: profile{ID: item.ID}})
}
