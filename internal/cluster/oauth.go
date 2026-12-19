// SPDX-License-Identifier: Apache-2.0
package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// GitHub's device grant is redeemed only by the selected organization.
// The desktop never receives a GitHub token and cannot assert a username.
// No OAuth scope is requested. Discard both GitHub tokens after GET /user.
type provider struct {
	id, web, api string
	client       *http.Client
}
type deviceGrant struct {
	code          string
	expires, next time.Time
	interval      time.Duration
}
type devices struct {
	mu      sync.Mutex
	github  provider
	pending map[string]*deviceGrant
}

func newDevices(id string) *devices {
	return &devices{github: provider{id, "https://github.com", "https://api.github.com", &http.Client{
		Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, pending: map[string]*deviceGrant{}}
}
func (p provider) request(ctx context.Context, path string, data url.Values, bearer string, result any) error {
	var q *http.Request
	var e error
	if data == nil {
		q, e = http.NewRequestWithContext(ctx, "GET", p.api+path, nil)
	} else {
		q, e = http.NewRequestWithContext(ctx, "POST", p.web+path, strings.NewReader(data.Encode()))
	}
	if e != nil {
		return e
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
		return errors.New("组织暂时无法连接 GitHub，请稍后再试")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(result) != nil {
		return errors.New("GitHub 授权请求失败，请检查设备授权配置")
	}
	return nil
}

var codeFormat = regexp.MustCompile(`^[A-Z0-9]{4}-[A-Z0-9]{4}$`)

func (d *devices) begin(ctx context.Context) (Code, error) {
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
	d.pending[hash(ticket)] = &deviceGrant{raw.Device, time.Now().Add(time.Duration(raw.Seconds) * time.Second), time.Now().Add(delta), delta}
	d.mu.Unlock()
	return Code{raw.Code, ticket, raw.Interval, raw.Seconds}, nil
}
func (d *devices) poll(ctx context.Context, handle string, s *Store) (SignIn, error) {
	id := hash(handle)
	d.mu.Lock()
	g := d.pending[id]
	if g == nil || !g.expires.After(time.Now()) {
		delete(d.pending, id)
		d.mu.Unlock()
		return SignIn{}, errors.New("此次授权已过期，请重新登录")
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
	return s.login(user.ID, user.Login)
}
