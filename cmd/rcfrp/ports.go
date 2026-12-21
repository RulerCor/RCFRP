// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
)

type localService struct {
	Protocol string
	Port     int
	Process  string
	Host     string
}

func listening() map[int]bool {
	sockets := localPorts("tcp", false, false)
	if sockets == nil {
		return nil
	}
	ports := map[int]bool{}
	for p := range sockets {
		ports[p] = true
	}
	return ports
}
func localStates(items []profile, protocol, host string) map[int]bool {
	var ports map[int]bool
	var sockets map[int]string
	for _, p := range items {
		if p.visitor() || p.Archived || p.Host != host && !(p.Host == "127.0.0.1" && host == "") || p.transport() != protocol {
			continue
		}
		if ports == nil {
			sockets = localPorts(protocol, false, host == "::1")
			if sockets == nil {
				return nil
			}
			ports = map[int]bool{}
		}
		_, ports[p.Port] = sockets[p.Port]
	}
	return ports
}

// Recheck a quick-start selection just before saving. A service may have
// disappeared or changed owners while the list was open.
func (s localService) matches(p profile) bool {
	if p.visitor() || p.transport() != s.Protocol || s.Host != p.Host || s.Port != p.Port || s.Host != "" && s.Host != "::1" {
		return false
	}
	name, ok := localPorts(s.Protocol, true, s.Host == "::1")[s.Port]
	return ok && name == s.Process
}

func (r *router) services(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "请从本机客户端操作", 403)
		return
	}
	entries := []localService{}
	available := false
	for _, protocol := range []string{"tcp", "udp"} {
		for _, host := range []string{"", "::1"} {
			sockets := localPorts(protocol, true, host == "::1")
			if sockets != nil {
				available = true
			}
			for port, name := range sockets {
				if port > 0 && port != 17890 {
					entries = append(entries, localService{protocol, port, name, host})
				}
			}
		}
	}
	if !available {
		http.Error(w, "无法读取系统监听表，请手动填写端口", 503)
		return
	}
	slices.SortFunc(entries, func(a, b localService) int {
		return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.Protocol, b.Protocol), cmp.Compare(a.Host, b.Host))
	})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(entries)
}
