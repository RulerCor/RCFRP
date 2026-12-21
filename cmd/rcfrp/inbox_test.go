// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

func TestImportTickets(t *testing.T) {
	t.Chdir(t.TempDir())
	r := setupLibrary(t)
	get := func(ticket, nonce string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"Ticket": ticket})
		q := httptest.NewRequest("POST", "http://127.0.0.1:17890/open-file", bytes.NewReader(body))
		q.Header.Set("Origin", "http://127.0.0.1:17890")
		q.Header.Set("X-Rcfrp", nonce)
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.status(w, q)
		return w
	}
	check(t, createNetwork(".", "Example", "127.0.0.1", 17443, 20000))
	path, e := filepath.Abs("client.rcfrp")
	check(t, e)
	raw, e := os.ReadFile(path)
	check(t, e)
	var pair network
	check(t, json.Unmarshal(raw, &pair))
	ticket, e := stageImport(path)
	check(t, e)
	saved, e := os.ReadFile(filepath.Join(inbox, ticket))
	check(t, e)
	if bytes.Contains(saved, []byte(pair.Nodes[0].Token)) {
		t.Fatal("credential duplicated")
	}
	if get(ticket, "").Code != 403 || get("../client.rcfrp", r.nonce).Code != 400 {
		t.Fatal("authorization")
	}
	w := get(ticket, r.nonce)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), raw) || get(ticket, r.nonce).Code != 410 {
		t.Fatal("single use")
	}
	ticket, e = stageImport(path)
	check(t, e)
	old := time.Now().Add(-time.Hour)
	check(t, os.Chtimes(filepath.Join(inbox, ticket), old, old))
	if get(ticket, r.nonce).Code != 410 {
		t.Fatal("expired ticket")
	}
	ticket, e = stageImport(path)
	check(t, e)
	check(t, os.WriteFile(path, append(raw, ' '), 0600))
	if get(ticket, r.nonce).Code != 409 {
		t.Fatal("changed import")
	}

	prev, rev := len(r.nodes), r.book.Current.Version
	nodes, e := cluster.Provision(cluster.Setup{Name: "Example", Hosts: "127.0.0.1,127.0.0.2", Pool: "20501-20508", Control: 18443, OwnerID: 11, ClientID: "OAuthFixtureApplication"})
	check(t, e)
	invite, e := filepath.Abs("organization.rcorg")
	check(t, e)
	public, e := json.Marshal(nodes[0].Network)
	check(t, e)
	check(t, os.WriteFile(invite, public, 0600))
	id, e := stageImport(invite)
	check(t, e)
	if get(id, "").Code != 403 {
		t.Fatal("anonymous read")
	}
	w = get(id, r.nonce)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), public) || get(id, r.nonce).Code != 410 || bytes.Contains(w.Body.Bytes(), []byte("PrivateKey")) {
		t.Fatal("invitation handoff")
	}
	if len(r.nodes) != prev || r.book.Current.Version != rev || r.org != nil {
		t.Fatal("opening a file must not sign in or publish")
	}
	private, e := json.Marshal(nodes[0])
	check(t, e)
	for _, malformed := range [][]byte{private, raw, append(bytes.Clone(public), []byte("{}")...), bytes.Replace(public, []byte("127.0.0.2"), []byte("127.0.0.3"), 1)} {
		check(t, os.WriteFile(invite, malformed, 0600))
		if _, e := stageImport(invite); e == nil {
			t.Fatal("unexpected invitation format accepted")
		}
	}
}
