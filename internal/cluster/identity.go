// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

// GitHub authorizes the login service once. The desktop keeps an opaque
// login-service credential, distinct from all organization sessions. The
// GitHub access token never leaves the OAuth exchange in oauth.go.
type GitHubUser struct {
	ID      int64
	Login   string
	Expires int64
}
type identityTicket struct {
	audience, session string
	until             time.Time
}
type identities struct {
	mu      sync.Mutex
	path    string
	clock   func() time.Time
	users   map[string]GitHubUser
	tickets map[string]identityTicket
}
type party struct{ Fingerprint string }
type joinRequest struct {
	Fingerprint string
	Device      string `json:",omitempty"`
}

var fingerprint = regexp.MustCompile("^[0-9a-f]{64}$")

// Use the complete pinned Hub certificate. Neither a mutable display name
// nor the abbreviated organization identifier is an authentication factor.
func (n Network) issuer() string { return hash(n.Nodes[0].Certificate) }
func loadIdentities(dir string) (*identities, error) {
	r := &identities{path: filepath.Join(dir, "github-logins.json"), clock: time.Now, users: map[string]GitHubUser{}, tickets: map[string]identityTicket{}}
	b, e := update.Read(r.path, 32<<20)
	if errors.Is(e, os.ErrNotExist) {
		return r, nil
	}
	if e != nil || Decode(b, &r.users) != nil || r.users == nil {
		return nil, errors.New("invalid GitHub login store")
	}
	for k, u := range r.users {
		if !fingerprint.MatchString(k) || u.ID <= 0 || !validLogin.MatchString(u.Login) || u.Expires <= 0 {
			return nil, errors.New("invalid GitHub login record")
		}
	}
	return r, nil
}
func (r *identities) save(users map[string]GitHubUser) error {
	raw, e := json.Marshal(users)
	if e != nil || len(raw) > 32<<20 || update.Put(r.path, raw, 0600) != nil {
		return errors.New("无法保存 GitHub 登录，请重试")
	}
	r.users = users
	return nil
}
func (r *identities) issue(id int64, name string) (SignIn, error) {
	if id < 1 || !validLogin.MatchString(name) {
		return SignIn{}, denied
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	users := maps.Clone(r.users)
	now := r.clock()
	count := 0
	for k, u := range users {
		if u.Expires <= now.Unix() {
			delete(users, k)
		} else if u.ID == id {
			count++
		}
	}
	for count >= 12 {
		old := ""
		for k, u := range users {
			if u.ID == id && (old == "" || users[old].Expires > u.Expires) {
				old = k
			}
		}
		delete(users, old)
		count--
	}
	session := token()
	expires := now.Add(30 * 24 * time.Hour).Unix()
	users[hash(session)] = GitHubUser{id, name, expires}
	if err := r.save(users); err != nil {
		return SignIn{}, err
	}
	return SignIn{User: User{ID: id, Login: name}, Session: session, Expires: expires}, nil
}
func (r *identities) logout(key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[key]; !ok {
		return denied
	}
	users := maps.Clone(r.users)
	delete(users, key)
	return r.save(users)
}
func (r *identities) me(key string) (GitHubUser, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[key]
	if !ok || u.Expires <= r.clock().Unix() {
		return GitHubUser{}, denied
	}
	return u, nil
}
func (r *identities) grant(key, audience string) (Permit, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock()
	u, ok := r.users[key]
	if !ok || u.Expires <= now.Unix() || !fingerprint.MatchString(audience) {
		return Permit{}, denied
	}
	count := 0
	for k, t := range r.tickets {
		if !t.until.After(now) {
			delete(r.tickets, k)
		} else if t.session == key {
			count++
		}
	}
	if count >= 12 || len(r.tickets) >= 4096 {
		return Permit{}, errors.New("接入请求过多，请稍后重试")
	}
	code := token()
	r.tickets[hash(code)] = identityTicket{audience, key, now.Add(45 * time.Second)}
	return Permit{Key: code}, nil
}
func (r *identities) redeem(key, audience string) (GitHubUser, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.tickets[key]
	if !ok || v.audience != audience {
		return GitHubUser{}, denied
	}
	delete(r.tickets, key)
	u, ok := r.users[v.session]
	now := r.clock()
	if !ok || u.Expires <= now.Unix() || !v.until.After(now) {
		return GitHubUser{}, denied
	}
	return u, nil
}

// An operator can opt in to a separate identity provider by pinning its
// public invitation. A client request can never select a server-side URL.
func (s *Server) configureIdentity(dir string) error {
	id, e := loadIdentities(dir)
	if e != nil {
		return e
	}
	s.identity = id
	return s.configureProvider()
}

func (s *Server) configureProvider() error {
	if s.cfg.Issuer != nil {
		var e error
		s.issuer, e = NewClient(*s.cfg.Issuer)
		return e
	}
	path := os.Getenv("RCFRP_GITHUB_ISSUER_FILE")
	if path == "" {
		return nil
	}
	b, e := update.Read(path, 256<<10)
	var n Network
	if e != nil || Decode(b, &n) != nil || n.Validate() != nil {
		return errors.New("invalid pinned GitHub login provider")
	}
	if n.issuer() != s.cfg.Network.issuer() {
		s.issuer, e = NewClient(n)
	}
	return e
}
func (s *Server) join(ctx context.Context, secret, source, device string) (SignIn, error) {
	audience := s.cfg.Network.issuer()
	var u GitHubUser
	var err error
	switch {
	case source == audience && s.issuer == nil:
		u, err = s.identity.redeem(hash(secret), audience)
	case s.issuer != nil && source == s.issuer.network.issuer():
		err = s.issuer.call(ctx, secret, "github/redeem", party{audience}, &u)
	default:
		return SignIn{}, errors.New("这个组织未信任当前登录服务，请使用该组织自己的 GitHub 登录")
	}
	if err != nil || u.ID <= 0 || !validLogin.MatchString(u.Login) || u.Expires <= time.Now().Unix() {
		return SignIn{}, errors.New("一次性接入凭证无效或已过期，请重新接入")
	}
	return s.hub.loginDevice(u.ID, u.Login, device)
}

func (c *Client) BeginGitHub(ctx context.Context) (Code, error) { return c.begin(ctx, "github/login") }
func (c *Client) PollGitHub(ctx context.Context, k string) (v SignIn, e error) {
	e = c.call(ctx, k, "github/poll", struct{}{}, &v)
	return
}

// CancelGitHub removes only this pending personal challenge. It cannot
// revoke a different login or an existing organization session.
func (c *Client) CancelGitHub(ctx context.Context, handle string) error {
	return c.call(ctx, handle, "github/cancel", struct{}{}, nil)
}
func (c *Client) GitHubUser(ctx context.Context, k string) (v GitHubUser, e error) {
	e = c.call(ctx, k, "github/me", struct{}{}, &v)
	return
}
func (c *Client) LogoutGitHub(ctx context.Context, k string) error {
	return c.call(ctx, k, "github/logout", struct{}{}, nil)
}

// Join sends only a short-lived, one-use exchange code to the destination.
// The reusable credential is sent only to its original pinned login service.
func (c *Client) Join(ctx context.Context, source *Client, session string) (SignIn, error) {
	return c.JoinDevice(ctx, source, session, "")
}

func (c *Client) JoinDevice(ctx context.Context, source *Client, session, device string) (SignIn, error) {
	var grant Permit
	if e := source.call(ctx, session, "github/grant", party{c.network.issuer()}, &grant); e != nil {
		return SignIn{}, e
	}
	if !validID.MatchString(grant.Key) {
		return SignIn{}, errors.New("登录服务未提供有效的接入凭证")
	}
	var v SignIn
	in := joinRequest{Fingerprint: source.network.issuer(), Device: device}
	e := c.call(ctx, grant.Key, "github/join", in, &v)
	// v0.6.0–v0.6.1 reject unknown fields before redeeming the grant.
	if device != "" && e != nil && e.Error() == "数据格式不正确" {
		in.Device = ""
		e = c.call(ctx, grant.Key, "github/join", in, &v)
	}
	if errors.Is(e, ErrSession) {
		e = errors.New("目标组织不支持已保存的 GitHub 身份，请使用该组织的登录服务")
	}
	return v, e
}
