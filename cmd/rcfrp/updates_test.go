// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

func TestAgentUpdateControl(t *testing.T) {
	t.Chdir(t.TempDir())
	r := setupLibrary(t)
	now := time.Now()
	r.lastBusy = now
	if r.quiet(now, false) || !r.quiet(now, true) || !r.quiet(now.Add(time.Minute), false) {
		t.Fatal("idle window")
	}
	if !r.acquire() || r.quiet(now, true) {
		t.Fatal("new stream not counted")
	}
	r.release()
	r.nodes[0].udpActive.Add(1)
	if r.quiet(now, true) {
		t.Fatal("live datagram ignored")
	}
	r.nodes[0].udpActive.Add(-1)
	r.nodes[1].pending = []time.Time{now.Add(time.Second)}
	if r.quiet(now, true) {
		t.Fatal("transfer ignored")
	}
	r.nodes[1].pending = nil
	r.generating.Store(true)
	if r.quiet(now, true) {
		t.Fatal("network request not counted")
	}
	r.generating.Store(false)
	r.draining = true
	if r.acquire() || r.apply(change{Version: 1, Action: "stop", Item: profile{ID: "default"}}) == nil {
		t.Fatal("admitted work during update")
	}
	r.draining = false
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := make(chan bool, 1)
	u := newUpdater(ctx, func(_ update.Release, _ []byte, _ string, now bool) error { calls <- now; return errBusy })
	u.quiet = r.quiet
	r.updates = u
	try := func(token string, cmd updateCommand) int {
		data, _ := json.Marshal(cmd)
		req := httptest.NewRequest("POST", "http://127.0.0.1:17890/update", bytes.NewReader(data))
		req.Header.Set("Origin", "http://127.0.0.1:17890")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Rcfrp", token)
		out := httptest.NewRecorder()
		r.status(out, req)
		return out.Code
	}
	p := update.Policy{Mode: "fixed", Channel: "stable"}
	if try("", updateCommand{Action: "settings", Policy: p}) != 403 || try(r.nonce, updateCommand{Action: "settings", Policy: p}) != 204 {
		t.Fatal("update authorization")
	}
	u.tick(now.Add(7 * time.Hour))
	if u.status().Phase != "idle" {
		t.Fatal("fixed version contacted feed")
	}
	u.release = update.Release{Manifest: update.Manifest{Version: "2.0.0"}}
	u.archive = []byte("verified")
	u.view.Phase = "waiting"
	u.tick(now)
	if u.status().Phase != "waiting" {
		t.Fatal("ignored quiet period")
	}
	check(t, u.command(updateCommand{Action: "later"}))
	saved, e := update.LoadPolicy(policyPath)
	check(t, e)
	if saved.DeferUntil < now.Add(23*time.Hour).UnixMilli() || u.status().Phase != "ready" {
		t.Fatal("delay not saved")
	}
	u.tick(now.Add(25 * time.Hour))
	if u.status().Phase != "waiting" {
		t.Fatal("did not resume")
	}
	check(t, u.command(updateCommand{Action: "install"}))
	r.acquire()
	u.tick(now)
	if u.status().Phase != "waiting" {
		t.Fatal("active session interrupted")
	}
	r.release()
	u.tick(now)
	select {
	case immediate := <-calls:
		if !immediate {
			t.Fatal("manual install")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no handover")
	}
	wait(t, func() bool { return u.status().Phase == "waiting" })
	check(t, u.command(updateCommand{Action: "skip"}))
	saved, e = update.LoadPolicy(policyPath)
	check(t, e)
	if saved.Skip != "2.0.0" || u.status().Phase != "skipped" {
		t.Fatal("skip not persisted")
	}
	check(t, os.WriteFile(policyPath, []byte("{"), 0600))
	if newUpdater(ctx, nil).status().Policy.Mode != "fixed" {
		t.Fatal("invalid policy enabled automatic installs")
	}
}
