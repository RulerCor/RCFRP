// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGitHubWebRoutes(t *testing.T) {
	ips := githubWebAddresses(" 192.0.2.1, 192.0.2.1,not-a-host,127.0.0.1,0.0.0.0,169.254.169.254,10.0.0.8,::1,192.0.2.2,192.0.2.3,192.0.2.4")
	yes(t, strings.Join(ips, ",") == "192.0.2.1:443,192.0.2.2:443,192.0.2.3:443", "unexpected addresses")
	for _, tc := range []struct {
		host     string
		retry    bool
		expected string
	}{
		{"github.com:443", false, "github.com:443,192.0.2.1:443"},
		{"github.com:443", true, "192.0.2.1:443"},
		{"api.github.com:443", true, "api.github.com:443"},
		{"explicit.proxy:3128", true, "explicit.proxy:3128"},
	} {
		ctx := context.WithValue(t.Context(), retryGitHubRoute{}, tc.retry)
		var addrs []string
		dial := githubDial(func(ctx context.Context, network, addr string) (net.Conn, error) {
			addrs = append(addrs, addr)
			if addr == "github.com:443" {
				return nil, context.DeadlineExceeded
			}
			a, b := net.Pipe()
			b.Close()
			return a, nil
		}, time.Second, ips...)
		conn, e := dial(ctx, "tcp", tc.host)
		must(t, e)
		conn.Close()
		yes(t, strings.Join(addrs, ",") == tc.expected, "incorrect alternate selection")
	}
}

func TestGitHubAlternateRequiresGitHubCertificate(t *testing.T) {
	// This fixture is trusted for its own IP, but never for github.com.
	// The fallback address must not become the TLS verification name.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("a credential reached an unrelated host")
	}))
	defer srv.Close()
	p := newDevices("PublicTestClientIdentifier").github
	tr := p.client.Transport.(*http.Transport)
	tr.Proxy = nil
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	tr.DialContext = githubDial(func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "github.com:443" {
			return nil, context.DeadlineExceeded
		}
		if addr != "192.0.2.8:443" {
			return nil, errors.New("unexpected target")
		}
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}, time.Second, "192.0.2.8:443")
	e := p.request(t.Context(), "/login/device/code", url.Values{"client_id": {p.id}}, "", &struct{}{})
	yes(t, e != nil && strings.Contains(e.Error(), "证书"), "wrong certificate accepted or retried")
}

func TestGitHubDialResolvesAgain(t *testing.T) {
	left, right := net.Pipe()
	defer right.Close()
	defer left.Close()
	calls := 0
	dial := githubDial(func(ctx context.Context, nw, addr string) (net.Conn, error) {
		calls++
		if nw != "tcp" || addr != "github.com:443" {
			t.Fatal("changed original destination")
		}
		if calls == 1 {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return left, nil
	}, 15*time.Millisecond)
	conn, e := dial(t.Context(), "tcp", "github.com:443")
	must(t, e)
	yes(t, conn == left && calls == 2, "did not recover after a stalled connection")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, e = dial(ctx, "tcp", "github.com:443")
	yes(t, errors.Is(e, context.Canceled) && calls == 2, "cancellation made a new request")
	for _, v := range []struct {
		address string
		max     int
		err     error
	}{
		{"api.github.com:443", 5, context.DeadlineExceeded},
		{"github.com:443", 1, &net.DNSError{IsNotFound: true}},
		{"local.proxy:8443", 1, context.DeadlineExceeded},
	} {
		calls = 0
		_, e = githubDial(func(_ context.Context, _, a string) (net.Conn, error) {
			calls++
			yes(t, a == v.address, "rewrote a destination")
			return nil, v.err
		}, time.Second)(t.Context(), "tcp", v.address)
		yes(t, errors.Is(e, v.err) && calls == v.max, "unexpected retry count")
	}
}

type oauthTransport func(*http.Request) (*http.Response, error)

func (r oauthTransport) RoundTrip(q *http.Request) (*http.Response, error) { return r(q) }

func TestGitHubRetryBoundaries(t *testing.T) {
	for _, v := range []struct {
		path      string
		code      int
		delay     string
		err       error
		wantCalls int
	}{
		{"/login/device/code", 503, "", nil, 2},
		{"/user", 502, "", nil, 2},
		{"/user", 0, "", context.DeadlineExceeded, 2},
		{"/login/device/code", 0, "", &tls.CertificateVerificationError{Err: errors.New("untrusted")}, 1},
		{"/login/device/code", 302, "", nil, 1},
		{"/login/device/code", 403, "", nil, 1},
		{"/login/device/code", 429, "", nil, 1},
		{"/login/device/code", 503, "20", nil, 1},
		{"/login/oauth/access_token", 0, "", context.DeadlineExceeded, 1},
		{"/login/oauth/access_token", 503, "", nil, 1},
	} {
		d := newDevices("TestPublicClientIdentifier")
		count := 0
		d.github.client.Transport = oauthTransport(func(q *http.Request) (*http.Response, error) {
			count++
			yes(t, q.URL.Scheme == "https" && q.URL.Path == v.path, "bad request target")
			if v.path == "/user" {
				yes(t, q.URL.Host == "api.github.com" && q.Method == "GET" && q.Header.Get("Authorization") == "Bearer test-access", "credential recipient")
			} else {
				yes(t, q.URL.Host == "github.com" && q.Method == "POST" && q.Header.Get("Authorization") == "" && q.FormValue("client_id") == d.github.id && q.FormValue("scope") == "", "invalid scope or body")
			}
			res := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"ok":true}`))}
			if count == 1 {
				if v.err != nil {
					return nil, v.err
				}
				res.StatusCode = v.code
				if v.delay != "" {
					res.Header.Set("Retry-After", v.delay)
				}
				if v.code == 302 {
					res.Header.Set("Location", "https://example.invalid/")
				}
			}
			return res, nil
		})
		form := url.Values{"client_id": {d.github.id}}
		bearer := ""
		if v.path == "/user" {
			form = nil
			bearer = "test-access"
		}
		var out struct{ OK bool }
		e := d.github.request(t.Context(), v.path, form, bearer, &out)
		if count != v.wantCalls || (e == nil) != (v.wantCalls == 2) || out.OK != (v.wantCalls == 2) {
			t.Fatalf("%s %d calls=%d error=%v", v.path, v.code, count, e)
		}
	}
}

func TestGitHubPollRespectsRateAndAuthorization(t *testing.T) {
	for _, v := range []struct {
		code     int
		body     string
		pending  bool
		interval time.Duration
	}{
		{429, "{}", false, 0}, {403, "{}", false, 0}, {503, "{}", true, 5 * time.Second},
		{200, `{"error":"slow_down"}`, true, 10 * time.Second},
		{200, `{"error":"access_denied"}`, false, 0},
		{200, `{"access_token":"example","scope":"repo"}`, false, 0},
	} {
		d := newDevices("TestPublicClientIdentifier")
		count := 0
		d.github.client.Transport = oauthTransport(func(q *http.Request) (*http.Response, error) {
			count++
			return &http.Response{StatusCode: v.code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(v.body))}, nil
		})
		handle := token()
		g := &deviceGrant{code: "fixture", expires: time.Now().Add(time.Minute), interval: 5 * time.Second}
		d.pending[hash(handle)] = g
		before := time.Now()
		p, e := d.poll(t.Context(), handle, nil)
		yes(t, p.Pending == v.pending && (e == nil) == v.pending && p.Session == "", "wrong authorization state")
		yes(t, (d.pending[hash(handle)] != nil) == v.pending, "stale challenge")
		_, _ = d.poll(t.Context(), handle, nil)
		yes(t, count == 1, "retried an exchange early")
		if v.pending {
			yes(t, !g.next.Before(before.Add(v.interval)), "ignored provider delay")
		}
	}
}
