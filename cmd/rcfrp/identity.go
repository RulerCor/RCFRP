// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

const officialName = "RCFRP OFFICIAL"

// Official distributions pin the public invitation at build time. A
// self-hosted build may leave it unset and pick its own issuer as before.
var officialInvitation string

func officialNetwork() *cluster.Network {
	if officialInvitation == "" {
		return nil
	}
	raw, e := base64.StdEncoding.DecodeString(officialInvitation)
	var n cluster.Network
	if e != nil || cluster.Decode(raw, &n) != nil || n.Validate() != nil {
		return nil
	}
	n.Name = officialName
	return &n
}

// Kept inside the same OS-protected record as the device identifier. The
// provider stays pinned even if a different invitation is opened later.
type savedGitHub struct {
	Provider cluster.Network
	Session  string
	User     cluster.GitHubUser
}

func (g *savedGitHub) valid() bool {
	return g != nil && g.User.ID > 0 && g.User.Login != "" && ticketID.MatchString(g.Session) && g.User.Expires > time.Now().Unix()
}
func (a *orgSession) githubView() any {
	if a == nil || !a.GitHub.valid() {
		return nil
	}
	g := a.GitHub
	return map[string]any{"Login": g.User.Login, "ID": g.User.ID, "Expires": g.User.Expires, "Provider": g.Provider.Name, "Site": g.Provider.ID()}
}

func defaultNetwork() *cluster.Network {
	if officialInvitation != "" {
		return officialNetwork()
	}
	// An optional public invitation next to a portable client is a suggestion.
	// Nothing is sent or published until the person chooses to sign in.
	raw, e := readImport("organization.rcorg")
	var n cluster.Network
	if e != nil || cluster.Decode(raw, &n) != nil || n.Validate() != nil {
		return nil
	}
	return &n
}
func revokeLogin(c *cluster.Client, token string, personal bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if personal {
		return c.LogoutGitHub(ctx, token)
	}
	return c.Logout(ctx, token)
}
func (r *router) connectIdentity(ctx context.Context, current *orgSession, c *cluster.Client, n cluster.Network, g *savedGitHub) error {
	issuer, e := cluster.NewClient(g.Provider)
	if e != nil {
		return e
	}
	defer issuer.Close()
	result, e := c.JoinDevice(ctx, issuer, g.Session, current.Device)
	if e != nil {
		if errors.Is(e, cluster.ErrSession) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.org == current && current.GitHub == g {
				current.GitHub = nil
				if persistLogin(current.savedLogin) != nil {
					return errors.New("请清除本机已失效的 GitHub 凭证")
				}
			}
			return errors.New("保存的 GitHub 登录已过期，请重新授权")
		}
		return e
	}
	if !ticketID.MatchString(result.Session) || result.User.ID != g.User.ID {
		if ticketID.MatchString(result.Session) {
			_ = revokeLogin(c, result.Session, false)
		}
		return errors.New("组织返回的身份与当前 GitHub 账号不符")
	}
	r.mu.Lock()
	if r.org != current || current.Session != "" || current.GitHub != g || r.draining {
		r.mu.Unlock()
		_ = revokeLogin(c, result.Session, false)
		return errors.New("登录状态已变化，请重试")
	}
	v := savedLogin{Access: cluster.Access{Network: n, Session: result.Session, ID: g.User.ID}, Device: current.Device, GitHub: g}
	if e = persistLogin(v); e != nil {
		r.mu.Unlock()
		_ = revokeLogin(c, result.Session, false)
		return errors.New("无法保存组织登录，请检查工作目录权限")
	}
	current.client.Close()
	r.org = &orgSession{savedLogin: v, client: c}
	r.accountError = ""
	r.mu.Unlock()
	// The account call, never the local profile, establishes permission.
	_ = r.refreshOrg(ctx)
	return nil
}

// "github" stops after obtaining a reusable login. "login" explicitly joins
// a reviewed organization, using that login when one is available.
func (r *router) login(ctx context.Context, network *cluster.Network, personalOnly bool) error {
	r.mu.Lock()
	current := r.org
	if current != nil && (current.Session != "" || current.cancel != nil) {
		r.mu.Unlock()
		return errors.New("请先取消当前登录或断开已接入的组织")
	}
	var cached *savedGitHub
	device := rand.Text()
	if current != nil {
		if network == nil {
			network = &current.Network
		}
		cached = current.GitHub
		device = current.Device
	}
	r.mu.Unlock()
	official := officialNetwork()
	if officialInvitation != "" && official == nil {
		return errors.New("统一 GitHub 登录服务的证书不可用，请更新 RCFRP")
	}
	if official != nil && (network == nil || network.SameIssuer(*official)) {
		network = official
	}
	if network == nil {
		return errors.New("请先选择登录服务的 .rcorg 文件")
	}
	c, e := cluster.NewClient(*network)
	if e != nil {
		return e
	}
	if cached.valid() && (official == nil || cached.Provider.SameIssuer(*official)) {
		if personalOnly {
			c.Close()
			return nil
		}
		e = r.connectIdentity(ctx, current, c, *network, cached)
		if e != nil {
			c.Close()
		}
		return e
	}
	provider := *network
	if official != nil {
		provider = *official
	}
	loginClient, e := cluster.NewClient(provider)
	if e != nil {
		c.Close()
		return e
	}
	code, e := loginClient.BeginGitHub(ctx)
	legacy := official == nil && errors.Is(e, cluster.ErrSession)
	if legacy {
		if personalOnly {
			c.Close()
			loginClient.Close()
			return errors.New("此登录服务需要升级到 0.6.0 才能保存独立身份")
		}
		code, e = loginClient.Begin(ctx)
	}
	if e != nil {
		c.Close()
		loginClient.Close()
		return e
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.org != current || r.draining {
		c.Close()
		loginClient.Close()
		return errors.New("请重新开始登录")
	}
	v := savedLogin{Access: cluster.Access{Network: *network}, Device: device}
	if e = persistLogin(v); e != nil {
		c.Close()
		loginClient.Close()
		return errors.New("无法保存登录服务，请检查目录权限")
	}
	if current != nil {
		current.client.Close()
	}
	life, cancel := context.WithTimeout(r.ctx, time.Duration(code.Seconds)*time.Second)
	a := &orgSession{savedLogin: v, client: c, code: code, cancel: cancel, expires: time.Now().Add(time.Duration(code.Seconds) * time.Second)}
	r.org = a
	r.accountError = ""
	go r.awaitLogin(life, a, loginClient, provider, code, personalOnly, legacy)
	return nil
}

func (r *router) awaitLogin(ctx context.Context, a *orgSession, loginClient *cluster.Client, provider cluster.Network, code cluster.Code, personalOnly, legacy bool) {
	defer loginClient.Close()
	var result cluster.SignIn
	var e error
	retries := 0
	for {
		select {
		case <-ctx.Done():
			e = errors.New("登录已取消或过期，请重新授权")
		case <-time.After(time.Duration(code.Interval) * time.Second):
			if legacy {
				result, e = loginClient.Poll(ctx, code.Handle)
			} else {
				result, e = loginClient.PollGitHub(ctx, code.Handle)
			}
		}
		// A brief client network interruption should not discard a valid
		// device challenge. The provider also enforces the polling interval.
		if errors.Is(e, cluster.ErrOffline) && retries < 3 && ctx.Err() == nil {
			retries++
			continue
		}
		retries = 0
		if e != nil || !result.Pending {
			break
		}
	}
	if !legacy && e != nil {
		// Never block the UI on cancellation when the Hub is offline.
		defer func() {
			clear, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			_ = loginClient.CancelGitHub(clear, code.Handle)
		}()
	}
	if e == nil && (!ticketID.MatchString(result.Session) || result.User.ID <= 0 || result.User.Login == "") {
		e = errors.New("登录服务返回了无效的身份")
	}
	var g *savedGitHub
	org := result
	if !legacy && e == nil {
		g = &savedGitHub{Provider: provider, Session: result.Session, User: cluster.GitHubUser{ID: result.User.ID, Login: result.User.Login, Expires: result.Expires}}
		org = cluster.SignIn{}
		if !g.valid() {
			g = nil
			e = errors.New("登录服务返回的凭证无效")
		} else if !personalOnly {
			org, e = a.client.JoinDevice(ctx, loginClient, g.Session, a.Device)
			if e == nil && (!ticketID.MatchString(org.Session) || org.User.ID != g.User.ID) {
				e = errors.New("组织返回的身份与当前账号不符")
			}
		}
	}
	keepIdentity, keepOrg := false, false
	r.mu.Lock()
	if r.org == a && a.code.Handle == code.Handle && a.cancel != nil && !r.draining {
		a.cancel()
		a.cancel = nil
		a.code = cluster.Code{}
		v := a.savedLogin
		v.GitHub = g
		if e == nil && !personalOnly {
			v.Session = org.Session
			v.ID = org.User.ID
		}
		if persistLogin(v) != nil {
			e = errors.New("保存登录信息失败，请检查目录权限")
		} else {
			a.savedLogin = v
			keepIdentity = g != nil
			keepOrg = v.Session != ""
		}
		if e != nil {
			a.lastError = e.Error()
		}
	}
	r.mu.Unlock()
	if !keepOrg && ticketID.MatchString(org.Session) {
		_ = revokeLogin(a.client, org.Session, false)
	}
	if !legacy && !keepIdentity && ticketID.MatchString(result.Session) {
		_ = revokeLogin(loginClient, result.Session, true)
	}
	if keepOrg {
		_ = r.refreshOrg(r.ctx)
	}
}

// Disconnecting an organization leaves the personal login in place. A full
// sign-out revokes both records. A local-only erase is always explicit.
func (r *router) signOut(ctx context.Context, local, leave bool) error {
	r.mu.Lock()
	a := r.org
	if a == nil {
		r.mu.Unlock()
		return nil
	}
	session, g, client := a.Session, a.GitHub, a.client
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
		a.code = cluster.Code{}
	}
	r.mu.Unlock()
	if session != "" && !local {
		if err := client.Logout(ctx, session); err != nil && !errors.Is(err, cluster.ErrSession) {
			return errors.New("服务端未确认断开。请稍后重试，或仅清除本机登录。")
		}
	}
	var issue error
	if !leave && !local && g != nil {
		c, e := cluster.NewClient(g.Provider)
		if e == nil {
			e = c.LogoutGitHub(ctx, g.Session)
			c.Close()
		}
		if e != nil && !errors.Is(e, cluster.ErrSession) {
			issue = errors.New("已断开组织，登录服务未确认退出。请重试或清除本机登录。")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.org != a {
		return nil
	}
	a.Session = ""
	a.ID = 0
	a.status = cluster.Status{}
	if !leave && issue == nil {
		a.GitHub = nil
	}
	r.events = nil
	a.lastError = ""
	if issue != nil {
		a.lastError = issue.Error()
	}
	r.installManagedEdges()
	if err := persistLogin(a.savedLogin); err != nil {
		return errors.New("本机账号文件无法更新，请检查目录权限")
	}
	return issue
}
