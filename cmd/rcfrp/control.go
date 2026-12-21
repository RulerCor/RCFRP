// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

const localBase = "http://127.0.0.1:17890"
const sessionFile = "owner"

func (r *router) beginSession() error {
	if e := os.MkdirAll(inbox, 0700); e != nil {
		return e
	}
	st, e := os.Lstat(inbox)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("本机工作目录不可用")
	}
	return update.Put(filepath.Join(inbox, sessionFile), []byte(r.nonce), 0600)
}

func sessionToken(dir string) string {
	b, e := update.Read(filepath.Join(dir, inbox, sessionFile), 128)
	if e != nil || !ticketID.Match(b) {
		return ""
	}
	return string(b)
}

func (r *router) endSession() {
	if sessionToken(".") == r.nonce {
		os.Remove(filepath.Join(inbox, sessionFile))
	}
}

// A pre-0.4 update helper needs these fields briefly during a binary upgrade.
// At all other times the unauthenticated probe returns only product/version.
func (r *router) health(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	result := map[string]any{"product": "RCFRP", "version": rcfrp.Version}
	if r.boot != "" && time.Since(r.started) < 80*time.Second {
		r.mu.Lock()
		nodes := []map[string]any{}
		for _, n := range r.nodes {
			tcp, _ := n.status("tcp")
			udp, _ := n.status("udp")
			nodes = append(nodes, map[string]any{"edge": n.host, "port": n.port, "ready": tcp, "udpReady": udp})
		}
		access := map[string]any{}
		for id, a := range r.access {
			access[id] = map[string]any{"Bound": a.status().Bound}
		}
		result["boot"] = r.boot
		result["current"] = map[string]int{"Version": r.book.Current.Version}
		result["nodes"] = nodes
		result["access"] = access
		r.mu.Unlock()
	}
	json.NewEncoder(w).Encode(result)
}

// The native shell uses private, inherited pipes. The loopback listener only
// serves the update probe, same-workspace commands and second-instance opens.
func (r *router) localServer(w http.ResponseWriter, q *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if q.Host != "127.0.0.1:17890" || q.Header.Get("Sec-Fetch-Site") != "" {
		http.Error(w, "local only", 403)
		return
	}
	if q.Method == "HEAD" && q.URL.Path == "/session" && r.nonce != "" && ticketID.MatchString(q.Header.Get("X-Rcfrp-Challenge")) {
		w.Header().Set("X-Rcfrp-Proof", sessionProof(r.nonce, q.Header.Get("X-Rcfrp-Challenge")))
		w.WriteHeader(204)
		return
	}
	if r.nonce == "" || subtle.ConstantTimeCompare([]byte(q.Header.Get("X-Rcfrp")), []byte(r.nonce)) != 1 {
		if q.Method == "GET" && q.URL.Path == "/status" {
			r.health(w)
			return
		}
		http.NotFound(w, q)
		return
	}
	if q.Method == "POST" && q.URL.Path == "/quit" {
		if !r.authorized(q) || r.stop == nil {
			http.Error(w, "unavailable", 403)
			return
		}
		w.WriteHeader(204)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go func() {
			if r.confirmExit(0) {
				r.stop()
			}
		}()
		return
	}
	if q.Method == "POST" && q.URL.Path == "/activate" {
		var body struct{ Ticket string }
		if !r.authorized(q) || json.NewDecoder(http.MaxBytesReader(w, q.Body, 512)).Decode(&body) != nil ||
			(body.Ticket != "" && !ticketID.MatchString(body.Ticket)) {
			http.Error(w, "invalid request", 400)
			return
		}
		go r.present(body.Ticket)
		w.WriteHeader(204)
		return
	}
	r.status(w, q)
}

func commandPath(action string) (string, string, error) {
	switch action {
	case "status":
		return "GET", "/status", nil
	case "history":
		return "GET", "/status?full=1", nil
	case "change", "join", "services", "share", "update", "generate", "network", "organization", "open-file", "activate", "quit":
		return "POST", "/" + action, nil
	default:
		return "", "", errors.New("unknown local command")
	}
}

func sessionProof(nonce, challenge string) string {
	mac := hmac.New(sha256.New, []byte(nonce))
	mac.Write([]byte("RCFRP local session v1\x00" + challenge))
	return hex.EncodeToString(mac.Sum(nil))
}

// An interrupted process can leave an obsolete owner file. Authenticate the
// local peer before sending a grant, and pin both requests to one connection.
func ownerCommand(q *http.Request, nonce string, dial func(context.Context, string, string) (net.Conn, error)) (*http.Response, error) {
	var used atomic.Bool
	transport := &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		if used.Swap(true) {
			return nil, errors.New("local session changed")
		}
		return dial(ctx, network, address)
	}}
	client := http.Client{Timeout: 15 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	challenge := rand.Text()
	probe, _ := http.NewRequest("HEAD", localBase+"/session", nil)
	probe.Header.Set("X-Rcfrp-Challenge", challenge)
	resp, e := client.Do(probe)
	if e != nil {
		return nil, e
	}
	resp.Body.Close()
	if resp.StatusCode != 204 || !hmac.Equal([]byte(resp.Header.Get("X-Rcfrp-Proof")), []byte(sessionProof(nonce, challenge))) {
		client.CloseIdleConnections()
		return nil, errors.New("local RCFRP session not recognized")
	}
	q.Close = true
	q.Header.Set("X-Rcfrp", nonce)
	q.Header.Set("Origin", localBase)
	q.Header.Set("Content-Type", "application/json")
	return client.Do(q)
}

func localCommand(action string, body []byte) ([]byte, error) {
	method, path, e := commandPath(action)
	if e != nil {
		return nil, e
	}
	nonce := sessionToken(".")
	if nonce == "" {
		return nil, errors.New("start RCFRP in this workspace first")
	}
	q, e := http.NewRequest(method, localBase+path, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	res, e := ownerCommand(q, nonce, dialer.DialContext)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(res.Body, 128<<20))
	if e != nil {
		return nil, e
	}
	if res.StatusCode != 200 && res.StatusCode != 204 {
		return nil, fmt.Errorf("RCFRP %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	if action == "activate" && res.StatusCode != 204 {
		return nil, errors.New("old client is running")
	}
	return raw, nil
}

func runCommand(action string) error {
	method, _, e := commandPath(action)
	if e != nil || action == "activate" || action == "open-file" || action == "quit" {
		return errors.New("unknown local command")
	}
	b := []byte("{}")
	if method == "POST" && action != "services" {
		b, e = io.ReadAll(io.LimitReader(os.Stdin, 256<<10+1))
		if e != nil || len(b) > 256<<10 || !json.Valid(b) {
			return errors.New("expected a JSON object on stdin (up to 256 KiB)")
		}
	}
	raw, e := localCommand(action, b)
	if e != nil {
		return e
	}
	if action == "status" || action == "history" {
		var status map[string]json.RawMessage
		if json.Unmarshal(raw, &status) != nil || status["current"] == nil {
			return errors.New("local session expired")
		}
		delete(status, "nonce")
		delete(status, "boot")
		raw, _ = json.Marshal(status)
		raw = append(raw, '\n')
	}
	_, e = os.Stdout.Write(raw)
	return e
}
