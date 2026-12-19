// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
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
}
