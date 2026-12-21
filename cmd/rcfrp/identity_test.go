// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

func TestRememberGitHubBeforeJoining(t *testing.T) {
	t.Chdir(t.TempDir())
	var starts, joins, disconnects, logouts, cancellations, polls atomic.Int32
	var mismatch, revoked atomic.Bool
	identity, session, ticket := rand.Text()+rand.Text(), rand.Text()+rand.Text(), rand.Text()+rand.Text()
	me := cluster.User{ID: 34, Login: "Demo", Role: cluster.Owner, Approved: true, Plan: cluster.Standard}
	h := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		action := strings.TrimPrefix(q.URL.Path, "/rcfrp/1/")
		bearer := strings.TrimPrefix(q.Header.Get("Authorization"), "Bearer ")
		var reply any
		switch action {
		case "github/login":
			starts.Add(1)
			reply = cluster.Code{Code: "DEMO-CODE", Handle: rand.Text(), Interval: 1, Seconds: 120}
		case "github/cancel":
			cancellations.Add(1)
		case "github/poll":
			if polls.Add(1) == 1 {
				h, ok := w.(http.Hijacker)
				if !ok {
					t.Error("cannot simulate interrupted poll")
					return
				}
				conn, _, err := h.Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				conn.Close()
				return
			}
			reply = cluster.SignIn{User: cluster.User{ID: 34, Login: "Demo"}, Session: identity, Expires: time.Now().Add(24 * time.Hour).Unix()}
		case "github/grant":
			if bearer != identity || revoked.Load() {
				http.Error(w, "denied", 401)
				return
			}
			reply = cluster.Permit{Key: ticket}
		case "github/join":
			if bearer != ticket {
				t.Error("long-lived or wrong credential sent to organization")
				http.Error(w, "denied", 403)
				return
			}
			joins.Add(1)
			u := me
			if mismatch.Load() {
				u.ID++
			}
			reply = cluster.SignIn{User: u, Session: session}
		case "account":
			if bearer != session {
				http.Error(w, "denied", 401)
				return
			}
			reply = cluster.Status{User: me, Next: 25008, Revision: 3, Nodes: 1}
		case "logout":
			if bearer != session {
				t.Error("bad session")
			}
			disconnects.Add(1)
		case "github/logout":
			if bearer != identity {
				t.Error("bad credential")
			}
			logouts.Add(1)
		default:
			t.Errorf("unexpected call %s", action)
			http.NotFound(w, q)
			return
		}
		json.NewEncoder(w).Encode(reply)
	}))
	cfg, e := cluster.Provision(cluster.Setup{Name: "Demo", Hosts: "127.0.0.1", Control: h.Listener.Addr().(*net.TCPAddr).Port, Pool: "25000-25010", OwnerID: 34, ClientID: "FixtureApplicationID"})
	check(t, e)
	n := cfg[0].Network
	leaf, e := base64.StdEncoding.DecodeString(n.Nodes[0].Certificate)
	check(t, e)
	cert, e := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leaf}), []byte(cfg[0].PrivateKey))
	check(t, e)
	h.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	h.StartTLS()
	defer h.Close()
	raw, e := json.Marshal(n)
	check(t, e)
	check(t, os.WriteFile("organization.rcorg", raw, 0600))
	boot := func() *router {
		r := &router{ctx: t.Context()}
		check(t, r.openLibrary("rcfrp-library.json", nil))
		r.loadAccount()
		if r.org == nil {
			t.Fatal("public sidecar was not detected")
		}
		return r
	}
	r := boot()
	do := func(action string) error { _, err := r.orgAction(t.Context(), orgRequest{Action: action}); return err }
	check(t, do("github"))
	wait(t, func() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.org.cancel == nil })
	if !r.org.GitHub.valid() || r.org.Session != "" || r.org.status.User.Manager() || len(r.nodes) != 0 || joins.Load() != 0 {
		t.Fatal("identity should not enroll or publish")
	}
	body, e := os.ReadFile(filepath.Join(accountDir, "login"))
	check(t, e)
	if runtime.GOOS == "windows" && bytes.Contains(body, []byte(identity)) {
		t.Fatal("personal session stored in plaintext")
	}
	r.org.client.Close()
	r = boot()
	mismatch.Store(true)
	if do("login") == nil || r.org.Session != "" || disconnects.Load() != 1 {
		t.Fatal("mismatched identity did not fail closed")
	}
	mismatch.Store(false)
	check(t, do("login"))
	if !r.org.status.User.Manager() || starts.Load() != 1 || len(r.nodes) != 1 || r.org.ID != 34 {
		t.Fatal("saved login was not reused")
	}
	w := httptest.NewRecorder()
	r.status(w, httptest.NewRequest("GET", "http://127.0.0.1:17890/status?full=1", nil))
	for _, k := range []string{session, identity, ticket} {
		if strings.Contains(w.Body.String(), k) {
			t.Fatal("credential leaked to UI")
		}
	}
	check(t, do("leave"))
	if r.org.Session != "" || !r.org.GitHub.valid() || len(r.nodes) != 0 || logouts.Load() != 0 {
		t.Fatal("disconnect must retain identity only")
	}
	r.org.client.Close()
	r = boot()
	check(t, do("login"))
	if starts.Load() != 1 || joins.Load() != 3 {
		t.Fatal("repeated authorization after restart")
	}
	check(t, do("logout"))
	if r.org.GitHub != nil || r.org.Session != "" || logouts.Load() != 1 || disconnects.Load() != 3 {
		t.Fatal("full logout")
	}
	r.org.client.Close()
	r = boot()
	if r.org.GitHub != nil || r.org.Session != "" {
		t.Fatal("session restored after logout")
	}
	// A combined login uses a single authorization, but stores two credentials.
	check(t, do("login"))
	wait(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.org.status.User.Manager() || r.org.lastError != ""
	})
	if r.org.Session == "" || !r.org.GitHub.valid() {
		t.Fatal("combined sign-in")
	}
	check(t, do("leave"))
	revoked.Store(true)
	if do("login") == nil || r.org.GitHub != nil || r.org.Session != "" {
		t.Fatal("revoked credential retained")
	}
	check(t, do("github"))
	check(t, do("cancel"))
	wait(t, func() bool { return cancellations.Load() == 1 })
	if r.org.code.Code != "" || r.org.cancel != nil || r.org.GitHub != nil {
		t.Fatal("canceled device sign-in updated the profile")
	}
	r.org.client.Close()
	t.Log("GitHub login, restart, identity mismatch, join, leave, rejoin, sign-out, revocation passed")
}
