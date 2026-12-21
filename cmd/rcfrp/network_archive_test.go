// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNetworkArchive(t *testing.T) {
	r := loopbackNetwork(t)
	first := r.nodes[0]
	group := first.group
	move := func(which string) error {
		return r.networkChange(networkAction{Action: which, Group: group, Version: r.book.Current.Version})
	}
	if e := r.networkChange(networkAction{Action: "archive", Group: "org-../", Version: 1}); e == nil {
		t.Fatal("invalid group")
	}
	p := profile{Name: "keep", Mode: "tcp", Port: 19999, Edges: []string{first.key()}}
	check(t, r.apply(change{Action: "create", Version: 1, Item: p}))
	wait(t, first.up)
	if move("archive") == nil {
		t.Fatal("accepted active tunnel")
	}
	p = r.book.Current.Items[0]
	check(t, r.apply(change{Action: "stop", Version: 2, Item: p}))
	first.active.Add(1)
	if move("archive") == nil {
		t.Fatal("accepted active session")
	}
	first.active.Add(-1)
	check(t, move("archive"))
	if len(r.archives) != 1 || len(r.nodes) != 0 || move("archive") == nil {
		t.Fatal("archive not detached")
	}
	oldDir := filepath.Join("networks", "archived", group)
	saved, e := os.ReadFile(filepath.Join(oldDir, "edge-1.toml"))
	check(t, e)
	// Simulate the next client process without reusing the in-memory inventory.
	restarted := &router{ctx: r.ctx, slots: make(chan struct{}, 128)}
	check(t, restarted.openLibrary(r.path, nil))
	r = restarted
	r.loadArchives()
	if len(r.archives) != 1 || r.archives[0].Nodes != 1 {
		t.Fatal("missing archive after restart")
	}
	raw, e := os.ReadFile("client.rcfrp")
	check(t, e)
	var grant network
	check(t, json.Unmarshal(raw, &grant))
	w := httptest.NewRecorder()
	r.status(w, httptest.NewRequest("GET", "http://127.0.0.1:17890/status", nil))
	if bytes.Contains(w.Body.Bytes(), []byte(grant.Nodes[0].Token)) {
		t.Fatal("credential exposed in status")
	}
	check(t, r.join(grant))
	if move("restore") == nil || len(r.nodes) != 3 {
		t.Fatal("restored conflicting endpoints")
	}
	stillSaved, e := os.ReadFile(filepath.Join(oldDir, "edge-1.toml"))
	check(t, e)
	if !bytes.Equal(saved, stillSaved) {
		t.Fatal("archive changed during conflict")
	}
	check(t, r.networkChange(networkAction{Action: "archive", Group: r.nodes[0].group, Version: 3}))
	check(t, move("restore"))
	if len(r.nodes) != 3 || r.nodes[0].group != group || r.book.Current.Items[0].Enabled || len(r.nodes[0].relay.requested) > 0 {
		t.Fatal("restore published a paused service")
	}
	check(t, r.apply(change{Action: "start", Version: 3, Item: p}))
	wait(t, r.nodes[0].up)
}
