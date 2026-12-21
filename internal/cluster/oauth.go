// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// GitHub's device grant is redeemed only by the selected login service.
// The desktop never receives a GitHub token and cannot assert a username.
// No OAuth scope is requested. Discard both GitHub tokens after GET /user.
type provider struct {
	id, web, api string
	client       *http.Client
}
type deviceGrant struct {
	personal      bool
	code          string
	expires, next time.Time
	interval      time.Duration
}
type devices struct {
	mu      sync.Mutex
	github  provider
	pending map[string]*deviceGrant
}

type dialFunc func(context.Context, string, string) (net.Conn, error)
type retryGitHubRoute struct{}

// Optional operator-provided GitHub web addresses. Only the TCP destination
// can change. The TLS name, certificate checks and HTTP host stay github.com.
func githubWebAddresses(value string) []string {
	var endpoints []string
	seen := make(map[netip.Addr]bool)
	for _, word := range strings.Split(value, ",") {
		ip, err := netip.ParseAddr(strings.TrimSpace(word))
		if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || seen[ip] {
			continue
		}
		endpoints = append(endpoints, net.JoinHostPort(ip.String(), "443"))
		seen[ip] = true
		if len(endpoints) == 3 {
			break
		}
	}
	return endpoints
}

// Retry only connection setup, before sending an HTTP request or credential.
// Resolve the hostname first. If the local resolver returns the same stalled
// endpoint repeatedly, a deployment can supply alternate routes for the web
// host only. Never change the destination of an HTTPS proxy or a profile GET.
func githubDial(dial dialFunc, window time.Duration, alternate ...string) dialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "github.com:443" && address != "api.github.com:443" {
			// Leave explicit proxy routing to the standard transport.
			return dial(ctx, network, address)
		}
		var err error
		firstAlternate := 1
		if ctx.Value(retryGitHubRoute{}) == true {
			firstAlternate = 0
		}
		for i := 0; i < 5; i++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			attempt, done := context.WithTimeout(ctx, window)
			var conn net.Conn
			target := address
			if j := i - firstAlternate; address == "github.com:443" && j >= 0 && j < len(alternate) {
				target = alternate[j]
			}
			conn, err = dial(attempt, network, target)
			done()
			if err == nil {
				return conn, nil
			}
			var dns *net.DNSError
			if errors.As(err, &dns) && dns.IsNotFound && (address != "github.com:443" || len(alternate) == 0) {
				return nil, err
			}
			if i < 4 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(75 * time.Millisecond):
				}
			}
		}
		return nil, err
	}
}

func newDevices(id string) *devices {
	dialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	alternate := githubWebAddresses(os.Getenv("RCFRP_GITHUB_WEB_IPS"))
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: githubDial(dialer.DialContext, 1500*time.Millisecond, alternate...),
		ForceAttemptHTTP2: true, MaxConnsPerHost: 24, MaxIdleConnsPerHost: 8, IdleConnTimeout: 90 * time.Second,
		TLSHandshakeTimeout: 3 * time.Second, MaxResponseHeaderBytes: 64 << 10,
	}
	return &devices{github: provider{id, "https://github.com", "https://api.github.com", &http.Client{
		Transport: transport, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, pending: map[string]*deviceGrant{}}
}
func (p provider) request(ctx context.Context, path string, data url.Values, bearer string, result any) error {
	ctx, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	// The initial challenge carries only the public client ID. The identity
	// lookup is a GET. Never replay a device token exchange here, even if its
	// response was lost. The device poller respects GitHub's own interval.
	if path == "/login/device/code" || path == "/user" {
		first, stop := context.WithTimeout(ctx, 4800*time.Millisecond)
		retry, err := p.attempt(first, path, data, bearer, result)
		stop()
		if !retry || ctx.Err() != nil {
			return err
		}
		ctx = context.WithValue(ctx, retryGitHubRoute{}, true)
	}
	_, err := p.attempt(ctx, path, data, bearer, result)
	return err
}

func (p provider) attempt(ctx context.Context, path string, data url.Values, bearer string, result any) (bool, error) {
	var q *http.Request
	var e error
	if data == nil {
		q, e = http.NewRequestWithContext(ctx, "GET", p.api+path, nil)
	} else {
		q, e = http.NewRequestWithContext(ctx, "POST", p.web+path, strings.NewReader(data.Encode()))
	}
	if e != nil {
		return false, e
	}
	if bearer != "" {
		q.Header.Set("Authorization", "Bearer "+bearer)
	}
	if data != nil {
		q.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	q.Header.Set("Accept", "application/json")
	q.Header.Set("User-Agent", "RCFRP-Desktop")
	res, e := p.client.Do(q)
	if e != nil {
		var cert *tls.CertificateVerificationError
		if errors.As(e, &cert) {
			return false, errors.New("组织无法验证 GitHub 的证书，请检查主节点系统时间和信任链")
		}
		return true, errGitHubOffline
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 502, 503, 504:
		if res.Header.Get("Retry-After") == "" {
			return true, errGitHubOffline
		}
		return false, errors.New("GitHub 暂时不可用，请稍后再试")
	case 403, 429:
		return false, errors.New("GitHub 限制了本次授权请求，请稍后再试")
	case 200:
		body, readErr := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
		if readErr != nil {
			return true, errGitHubOffline
		}
		if len(body) <= 64<<10 && json.Unmarshal(body, result) == nil {
			return false, nil
		}
	}
	return false, errors.New("GitHub 授权请求失败，请检查设备授权配置")
}

var errGitHubOffline = errors.New("组织暂时无法连接 GitHub，请稍后再试")
var codeFormat = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4}$`)

func (d *devices) begin(ctx context.Context, personal bool) (Code, error) {
	d.mu.Lock()
	for k, a := range d.pending {
		if !a.expires.After(time.Now()) {
			delete(d.pending, k)
		}
	}
	busy := len(d.pending) >= 2048
	d.mu.Unlock()
	if busy {
		return Code{}, errors.New("待处理登录过多，请稍后再试")
	}
	var raw struct {
		Device   string `json:"device_code"`
		Code     string `json:"user_code"`
		Interval int    `json:"interval"`
		Seconds  int    `json:"expires_in"`
		URL      string `json:"verification_uri"`
	}
	if err := d.github.request(ctx, "/login/device/code", url.Values{"client_id": {d.github.id}}, "", &raw); err != nil {
		return Code{}, err
	}
	if raw.Device == "" || !codeFormat.MatchString(raw.Code) || raw.URL != "https://github.com/login/device" || raw.Seconds < 1 || raw.Seconds > 3600 || raw.Interval < 1 || raw.Interval > 60 {
		return Code{}, errors.New("请检查该组织的 GitHub OAuth 应用是否允许设备授权")
	}
	ticket := token()
	delta := time.Duration(raw.Interval) * time.Second
	d.mu.Lock()
	d.pending[hash(ticket)] = &deviceGrant{personal: personal, code: raw.Device, expires: time.Now().Add(time.Duration(raw.Seconds) * time.Second), next: time.Now().Add(delta), interval: delta}
	d.mu.Unlock()
	return Code{raw.Code, ticket, raw.Interval, raw.Seconds}, nil
}
func (d *devices) cancelPersonal(handle string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	id := hash(handle)
	if g := d.pending[id]; g == nil || !g.personal {
		return denied
	}
	delete(d.pending, id)
	return nil
}
func (d *devices) poll(ctx context.Context, handle string, s *Store) (SignIn, error) {
	return d.exchange(ctx, handle, false, s.login)
}
func (d *devices) exchange(ctx context.Context, handle string, personal bool, finish func(int64, string) (SignIn, error)) (SignIn, error) {
	// Leave time for the Hub to return the reply before the 13s client limit.
	ctx, done := context.WithTimeout(ctx, 11500*time.Millisecond)
	defer done()
	id := hash(handle)
	d.mu.Lock()
	g := d.pending[id]
	if g == nil || !g.expires.After(time.Now()) {
		delete(d.pending, id)
		d.mu.Unlock()
		return SignIn{}, errors.New("此次授权已过期，请重新登录")
	}
	if g.personal != personal {
		d.mu.Unlock()
		return SignIn{}, denied
	}
	if g.next.After(time.Now()) {
		d.mu.Unlock()
		return SignIn{Pending: true}, nil
	}
	// Reserve the full request duration so concurrent polls cannot exchange twice.
	g.next = g.expires
	d.mu.Unlock()
	var out struct {
		Token string `json:"access_token"`
		Err   string `json:"error"`
		Scope string `json:"scope"`
	}
	e := d.github.request(ctx, "/login/oauth/access_token", url.Values{"client_id": {d.github.id}, "device_code": {g.code}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, "", &out)
	d.mu.Lock()
	if d.pending[id] != g || !g.expires.After(time.Now()) {
		delete(d.pending, id)
		d.mu.Unlock()
		return SignIn{}, errors.New("此次授权已取消或过期")
	}
	if e != nil && !errors.Is(e, errGitHubOffline) {
		delete(d.pending, id)
		d.mu.Unlock()
		return SignIn{}, e
	}
	if e != nil || out.Err == "authorization_pending" || out.Err == "slow_down" {
		if out.Err == "slow_down" {
			g.interval += 5 * time.Second
		}
		g.next = time.Now().Add(g.interval)
		d.mu.Unlock()
		return SignIn{Pending: true}, nil
	}
	delete(d.pending, id)
	d.mu.Unlock()
	if out.Err != "" || out.Token == "" || strings.TrimSpace(out.Scope) != "" {
		return SignIn{}, errors.New("GitHub 未授权公开身份登录，请重试")
	}
	var user struct {
		ID    int64
		Login string
	}
	if e = d.github.request(ctx, "/user", nil, out.Token, &user); e != nil {
		return SignIn{}, e
	}
	return finish(user.ID, user.Login)
}
