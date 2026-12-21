// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"net"
	"os"
	"strconv"
	"testing"
)

func TestOwnerJavaFromHub(t *testing.T) {
	hold, e := net.Listen("tcp4", "127.0.0.1:0")
	check(t, e)
	port := hold.Addr().(*net.TCPAddr).Port
	t.Setenv("RCFRP_OWNER_JAVA_PORT", strconv.Itoa(port))
	r, ordinary, _ := managedRouter(t)
	hold.Close()
	v, short := r.shortcuts()
	if len(short) != 1 || short[0].Enabled || len(r.book.Current.Items) != 0 {
		t.Fatal("automatic publication or missing reservation")
	}
	p := r.currentLocked().Items[0]
	if p.ID != short[0].ID || p.Port != 25565 || p.Host != "" || p.Mode != "auto" || len(p.Edges) != 2 || r.nodes[0].port != port || r.nodes[2].port != ordinary {
		t.Fatal("dedicated defaults")
	}
	if r.nodes[0].managed.link.Load() != nil || r.apply(change{Version: v, Action: "save", Item: p}) == nil {
		t.Fatal("preset not immutable")
	}
	check(t, r.apply(change{Version: v, Action: "start", Item: profile{ID: p.ID, Host: "127.0.0.9", Port: 9009}}))
	wait(t, func() bool { return r.nodes[0].up() && r.nodes[1].up() })
	left, right := r.nodes[0], r.nodes[1]
	v, short = r.shortcuts()
	if !short[0].Enabled || short[0].Address != "rcfrp.127-0-0-1.sslip.io:"+strconv.Itoa(port) || r.book.Current.Items[0].target() != "127.0.0.1:25565" {
		t.Fatal("one-click setup")
	}
	if r.apply(change{Action: "archive", Version: v, Item: p}) == nil {
		t.Fatal("reserved port should not be returned to the pool")
	}
	check(t, r.apply(change{Version: v, Action: "save", Item: profile{Name: "ordinary", Mode: "tcp", Port: 9292, Edges: []string{r.nodes[2].key()}}}))
	if len(r.org.mine()) != 1 || r.org.mine()[0].Port != ordinary {
		t.Fatal("regular sync included reserved profile")
	}
	check(t, r.refreshOrg(t.Context()))
	if r.nodes[0] != left || r.nodes[1] != right || !left.up() || !right.up() {
		t.Fatal("regular sync broke dedicated tunnel")
	}
	check(t, r.apply(change{Version: r.book.Current.Version, Action: "stop", Item: p}))
	if r.nodes[0].up() || r.nodes[1].up() || r.currentLocked().Items[0].Enabled {
		t.Fatal("pause")
	}
	raw, e := os.ReadFile("rcfrp-library.json")
	check(t, e)
	if len(raw) == 0 || len(r.book.History) != 3 {
		t.Fatal("no versioned settings")
	}
	_, e = r.orgAction(t.Context(), orgRequest{Action: "logout"})
	check(t, e)
	if len(r.currentLocked().Items) != 0 || len(r.nodes) != 0 {
		t.Fatal("sign-out leaked a reservation")
	}
}
