// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package cluster

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGitHubThenJoin(t *testing.T) {
	s, origin, _ := start(t)
	fake := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/login/device/code":
			fmt.Fprint(w, `{"device_code":"provider-only","user_code":"DEMO-CODE","expires_in":300,"interval":1,"verification_uri":"https://github.com/login/device"}`)
		case "/login/oauth/access_token":
			fmt.Fprint(w, `{"access_token":"never-store-this","scope":""}`)
		case "/user":
			if q.Header.Get("Authorization") != "Bearer never-store-this" {
				http.Error(w, "denied", 401)
				return
			}
			fmt.Fprint(w, `{"id":11,"login":"Host"}`)
		}
	}))
	defer fake.Close()
	s.devices.github = provider{"OAuthFixtureApplication", fake.URL, fake.URL, fake.Client()}
	ctx := t.Context()
	canceled, e := origin.BeginGitHub(ctx)
	must(t, e)
	must(t, origin.CancelGitHub(ctx, canceled.Handle))
	_, e = origin.PollGitHub(ctx, canceled.Handle)
	yes(t, e != nil, "canceled device challenge survived")
	active, _, _ := s.Activity()
	yes(t, active == 0, "canceled sign-in must not block maintenance")
	code, e := origin.BeginGitHub(ctx)
	must(t, e)
	_, e = origin.Poll(ctx, code.Handle)
	yes(t, e != nil, "legacy endpoint cannot claim a personal challenge")
	time.Sleep(1100 * time.Millisecond)
	login, e := origin.PollGitHub(ctx, code.Handle)
	must(t, e)
	yes(t, login.User.ID == 11 && login.User.Login == "Host" && login.User.Role == "" && login.Expires > time.Now().Unix() && login.Session != "never-store-this", "identity only")
	yes(t, len(s.hub.db.Users) == 0 && len(s.hub.db.Sessions) == 0, "no implicit enrollment")
	_, e = origin.Account(ctx, login.Session)
	yes(t, e != nil, "no organization rights")
	_, e = origin.Members(ctx, login.Session)
	yes(t, e != nil, "no identity-token admin access")
	yes(t, origin.CancelGitHub(ctx, login.Session) != nil, "challenge cancellation accepted login credential")
	me, e := origin.GitHubUser(ctx, login.Session)
	must(t, e)
	yes(t, me.ID == 11 && me.Login == "Host", "public identity")
	raw, e := os.ReadFile(s.identity.path)
	must(t, e)
	yes(t, !bytes.Contains(raw, []byte(login.Session)) && !bytes.Contains(raw, []byte("never-store-this")), "no plain server session or GitHub token")
	reopened, e := loadIdentities(filepath.Dir(s.identity.path))
	must(t, e)
	_, e = reopened.me(hash(login.Session))
	must(t, e)
	org, e := origin.Join(ctx, origin, login.Session)
	must(t, e)
	yes(t, org.User.Role == Owner && org.Session != login.Session, "local owner only after join")
	_, e = origin.GitHubUser(ctx, org.Session)
	yes(t, e != nil, "organization credential cannot become an identity")
	must(t, origin.Logout(ctx, org.Session))
	_, e = origin.GitHubUser(ctx, login.Session)
	must(t, e)
	_, other, _ := start(t)
	_, e = other.Join(ctx, origin, login.Session)
	yes(t, e != nil, "untrusted issuer")
	hub, dest, _ := startWithIssuer(t, "", &origin.network)
	_, e = dest.BeginGitHub(ctx)
	yes(t, e != nil, "a Hub configured with a separate issuer must use it for new logins")
	member, e := s.identity.issue(23, "Host")
	must(t, e)
	device := token()
	joined, e := dest.JoinDevice(ctx, origin, member.Session, device)
	must(t, e)
	yes(t, joined.User.ID == 23 && joined.User.Role == Member && !joined.User.Approved, "recipient performs its own enrollment even for matching names")
	yes(t, hub.hub.db.Sessions[hash(joined.Session)].Device == device, "Hub records the client device")
	_, e = dest.AccountDevice(ctx, joined.Session, token())
	yes(t, e != nil, "another device cannot rebind a credential")
	_, e = dest.AccountDevice(ctx, joined.Session, device)
	must(t, e)
	_, e = dest.Members(ctx, joined.Session)
	yes(t, e != nil, "no privilege propagation")
	must(t, dest.Logout(ctx, joined.Session))
	must(t, origin.LogoutGitHub(ctx, member.Session))
	_, e = dest.Join(ctx, origin, member.Session)
	yes(t, e != nil, "revoked sign-in")
	must(t, origin.LogoutGitHub(ctx, login.Session))
	_, e = origin.GitHubUser(ctx, login.Session)
	yes(t, e != nil, "logout")
}

func TestOneUseIdentityGrants(t *testing.T) {
	d, e := loadIdentities(t.TempDir())
	must(t, e)
	now := time.Now()
	d.clock = func() time.Time { return now }
	user, e := d.issue(91, "Member")
	must(t, e)
	k := hash(user.Session)
	a, b := hash("a"), hash("b")
	v, e := d.grant(k, a)
	must(t, e)
	_, e = d.redeem(hash(v.Key), b)
	yes(t, e != nil, "audience mismatch")
	p, e := d.redeem(hash(v.Key), a)
	must(t, e)
	yes(t, p.ID == 91, "wrong resolved identity")
	_, e = d.redeem(hash(v.Key), a)
	yes(t, e != nil, "replay")
	v, e = d.grant(k, b)
	must(t, e)
	now = now.Add(46 * time.Second)
	_, e = d.redeem(hash(v.Key), b)
	yes(t, e != nil, "expired ticket")
	v, e = d.grant(k, b)
	must(t, e)
	must(t, d.logout(k))
	_, e = d.redeem(hash(v.Key), b)
	yes(t, e != nil, "sign-out invalidates unspent tickets")
	login, e := d.issue(91, "Member")
	must(t, e)
	now = now.Add(31 * 24 * time.Hour)
	_, e = d.grant(hash(login.Session), a)
	yes(t, e != nil, "expired login")
}
