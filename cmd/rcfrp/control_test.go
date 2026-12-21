// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNoWebPanelAndPrivateCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	r := setupLibrary(t)
	check(t, r.beginSession())
	defer r.endSession()
	probe := func(path, token, site string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest("GET", localBase+path, nil)
		q.Header.Set("X-Rcfrp", token)
		q.Header.Set("Sec-Fetch-Site", site)
		r.localServer(w, q)
		return w
	}
	for _, v := range []string{"/", "/index.html", "/style.css", "/actions.js"} {
		if probe(v, "", "").Code != 404 || probe(v, r.nonce, "").Code != 404 {
			t.Fatal("page available", v)
		}
	}
	if probe("/status", r.nonce, "cross-site").Code != 403 {
		t.Fatal("browser access")
	}
	if sessionToken(".") != r.nonce {
		t.Fatal("session file")
	}
	sensitive := func(s string) bool {
		return strings.Contains(s, "nonce") || strings.Contains(s, "demo") || strings.Contains(s, "History")
	}
	if sensitive(probe("/status?full=1", "", "").Body.String()) {
		t.Fatal("private status")
	}
	if !sensitive(probe("/status", r.nonce, "").Body.String()) {
		t.Fatal("owner status")
	}
	r.boot = "new"
	r.started = time.Now()
	s := probe("/status", "", "").Body.String()
	if sensitive(s) || !strings.Contains(s, "28001") || !strings.Contains(s, "new") {
		t.Fatal("upgrade compatibility")
	}
	r.started = r.started.Add(-2 * time.Minute)
	if strings.Contains(probe("/status", "", "").Body.String(), "new") {
		t.Fatal("upgrade probe expiry")
	}
	r.endSession()
	if sessionToken(".") != "" {
		t.Fatal("stale session")
	}
}

func TestCommandsAuthenticateBeforeSendingData(t *testing.T) {
	r := setupLibrary(t)
	trial := func(server *httptest.Server) (*http.Response, error) {
		q, e := http.NewRequest("POST", localBase+"/services", strings.NewReader("{}"))
		check(t, e)
		return ownerCommand(q, r.nonce, func(ctx context.Context, network, address string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "tcp", server.Listener.Addr().String())
		})
	}
	trusted := httptest.NewServer(http.HandlerFunc(r.localServer))
	defer trusted.Close()
	resp, e := trial(trusted)
	check(t, e)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal("local session failed")
	}
	for _, closeAfterProof := range []bool{true, false} {
		var requests atomic.Int32
		other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			requests.Add(1)
			if q.Header.Get("X-Rcfrp") != "" || q.Method != "HEAD" || q.ContentLength != 0 {
				t.Error("command delivered before session check")
			}
			if closeAfterProof {
				w.Header().Set("Connection", "close")
				r.localServer(w, q)
			} else {
				w.WriteHeader(204)
			}
		}))
		resp, e = trial(other)
		other.Close()
		if e == nil || resp != nil || requests.Load() != 1 {
			t.Fatal("failed to reject stale session")
		}
	}
}
