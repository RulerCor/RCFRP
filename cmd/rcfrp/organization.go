// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/RulerCor/RCFRP/internal/cluster"
	"github.com/RulerCor/RCFRP/internal/update"
)

const accountDir = ".rcfrp-account"

type savedLogin struct {
	cluster.Access
	Device string
	GitHub *savedGitHub `json:",omitempty"`
}
type orgSession struct {
	savedLogin
	client    *cluster.Client
	status    cluster.Status
	lastError string
	code      cluster.Code
	expires   time.Time
	cancel    context.CancelFunc
}
type orgRequest struct {
	Action  string
	Code    string
	Network *cluster.Network
	Change  cluster.Change
	Release cluster.Release
	Setup   cluster.Setup
}

func persistLogin(v savedLogin) error {
	if err := os.MkdirAll(accountDir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(accountDir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return errors.New("工作目录不可用")
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return e
	}
	b, e := protectLogin(raw, true)
	if e != nil {
		return e
	}
	return update.Put(filepath.Join(accountDir, "login"), b, 0600)
}
func readLogin() (savedLogin, error) {
	var v savedLogin
	b, e := update.Read(filepath.Join(accountDir, "login"), 512<<10)
	if e != nil {
		return v, e
	}
	raw, e := protectLogin(b, false)
	if e != nil || json.Unmarshal(raw, &v) != nil || v.Network.Validate() != nil || !ticketID.MatchString(v.Device) || v.Session != "" && (!ticketID.MatchString(v.Session) || v.ID <= 0) {
		return savedLogin{}, errors.New("账号存档不可用，请重新打开组织文件")
	}
	if g := v.GitHub; g != nil {
		if !g.valid() || g.Provider.Validate() != nil || v.Session != "" && v.ID != g.User.ID {
			v.GitHub = nil
		}
	}
	if official := officialNetwork(); official != nil {
		if v.Network.SameIssuer(*official) {
			v.Network.Name = official.Name
		}
		if !v.GitHub.valid() || !v.GitHub.Provider.SameIssuer(*official) {
			v.GitHub = nil
			v.Session = ""
			v.ID = 0
		}
	}
	return v, nil
}
func (r *router) loadAccount() {
	v, e := readLogin()
	if errors.Is(e, os.ErrNotExist) {
		if n := defaultNetwork(); n != nil {
			v = savedLogin{Access: cluster.Access{Network: *n}, Device: rand.Text()}
			e = nil
		}
	}
	if e != nil {
		if !errors.Is(e, os.ErrNotExist) {
			r.accountError = "无法读取本机账号存档，请重新导入组织文件"
		}
		return
	}
	client, e := cluster.NewClient(v.Network)
	if e != nil {
		return
	}
	r.org = &orgSession{savedLogin: v, client: client}
}
func (r *router) watchAccount(ctx context.Context) {
	timer := time.NewTicker(9 * time.Second)
	defer timer.Stop()
	for {
		_ = r.refreshOrg(ctx)
		select {
		case <-timer.C:
		case <-ctx.Done():
			return
		}
	}
}
func (r *router) accountView() any {
	a := r.org
	if a == nil {
		return map[string]any{"Error": r.accountError, "UnifiedLogin": officialInvitation != ""}
	}
	var elsewhere []cluster.Assignment
	if r.book != nil {
		for _, g := range a.status.Assigned {
			if g.Device != a.Device || !slices.ContainsFunc(r.book.Current.Items, func(p profile) bool { return !p.Archived && p.ID == g.ID && p.Scope == a.Network.Scope(a.ID) }) {
				elsewhere = append(elsewhere, g)
			}
		}
	}
	return map[string]any{"GitHub": a.githubView(), "Other": elsewhere, "Name": a.Network.Name, "UnifiedLogin": officialInvitation != "", "Site": a.Network.ID(), "Code": a.code.Code, "Expires": a.expires.Unix(), "Status": a.status,
		"Error": a.lastError, "SignedIn": a.Session != "" && a.status.User.ID == a.ID && a.lastError == "",
		"Stored": a.Session != "", "Admin": a.Session != "" && a.status.User.Entitled() && a.status.User.Manager()}
}

// The published client uses its pinned account authority for new activity.
// Pausing and archiving remain available without a valid local credential.
func (r *router) canPublishLocked() bool {
	if officialInvitation == "" {
		return true
	}
	official := officialNetwork()
	return official != nil && r.org != nil && r.org.GitHub.valid() && r.org.GitHub.Provider.SameIssuer(*official)
}
func (r *router) refreshOrg(ctx context.Context) error {
	r.mu.Lock()
	a := r.org
	if a == nil || a.Session == "" || r.draining || r.changing {
		r.mu.Unlock()
		return nil
	}
	session, device, client := a.Session, a.Device, a.client
	r.mu.Unlock()
	v, e := client.AccountDevice(ctx, session, device)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.org != a || a.Session != session || r.draining || r.changing {
		return nil
	}
	if e != nil || v.User.ID != a.ID {
		if e == nil {
			e = errors.New("登录身份与本机账号不符")
		}
		a.lastError = e.Error()
		if errors.Is(e, cluster.ErrSession) || v.User.ID != 0 && v.User.ID != a.ID {
			a.Session = ""
			a.ID = 0
			a.status = cluster.Status{}
			r.events = nil
			r.installManagedEdges()
			if persistLogin(a.savedLogin) != nil {
				a.lastError += "。请检查本机存档权限"
			}
			return e
		}
		// Never retain administrative UI access if authorization is stale.
		a.status.User.Role = ""
		return e
	}
	if a.status.Revision > v.Revision {
		return nil
	}
	if n := v.Network; n != nil && len(n.Nodes) > len(a.Network.Nodes) {
		// Node numbers are durable. Accept only additions from the pinned Hub.
		if !n.Extends(a.Network) {
			return errors.New("组织节点编号已变化，请核对接入文件")
		}
		next, err := cluster.NewClient(*n)
		if err != nil {
			return err
		}
		a.client.Close()
		a.Network, a.client = *n, next
	}
	v.Network = nil
	a.lastError = ""
	a.status = v
	r.installManagedEdges()
	return nil
}
func (r *router) orgAction(ctx context.Context, in orgRequest) (any, error) {
	r.mu.Lock()
	busy := r.changing || r.draining || !r.accountBusy.CompareAndSwap(false, true)
	r.mu.Unlock()
	if busy {
		return nil, errors.New("正在处理账号请求")
	}
	defer r.accountBusy.Store(false)
	switch in.Action {
	case "resolve-code":
		network, err := resolveOrganizationCode(ctx, in.Code)
		if err != nil {
			return nil, err
		}
		return map[string]any{"Organization": network, "Site": network.ID()}, nil
	case "login", "github":
		if in.Code != "" {
			if in.Network != nil || in.Action != "login" {
				return nil, errors.New("请单独提供组织码或组织邀请")
			}
			network, err := resolveOrganizationCode(ctx, in.Code)
			if err != nil {
				return nil, err
			}
			in.Network = &network
		}
		return nil, r.login(ctx, in.Network, in.Action == "github")
	case "refresh":
		return nil, r.refreshOrg(ctx)
	case "logout", "leave", "forget":
		return nil, r.signOut(ctx, in.Action == "forget", in.Action == "leave")
	case "cancel":
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.org != nil && r.org.cancel != nil {
			r.org.cancel()
			r.org.cancel = nil
			r.org.code = cluster.Code{}
		}
		return nil, nil
	case "bundle":
		if officialInvitation != "" {
			n := officialNetwork()
			if n == nil {
				return nil, errors.New("统一 GitHub 登录服务不可用，请更新 RCFRP")
			}
			in.Setup.Issuer = n
			in.Setup.ClientID = ""
		}
		return cluster.Bundle(in.Setup)
	}
	r.mu.Lock()
	a := r.org
	if a == nil || a.Session == "" {
		r.mu.Unlock()
		return nil, errors.New("请先使用 GitHub 登录")
	}
	key, client, network := a.Session, a.client, a.Network
	manager := a.status.User.Entitled() && a.status.User.Manager() && a.lastError == ""
	r.mu.Unlock()
	if in.Action == "release" {
		if e := client.Release(ctx, key, in.Release); e != nil {
			return nil, e
		}
		return nil, r.refreshOrg(ctx)
	}
	if !manager {
		return nil, errors.New("需要当前组织的管理权限")
	}
	switch in.Action {
	case "members":
		return client.Members(ctx, key)
	case "manage":
		if e := client.Change(ctx, key, in.Change); e != nil {
			return nil, e
		}
		_ = r.refreshOrg(ctx)
		return nil, nil
	case "invite":
		return network, nil
	}
	return nil, errors.New("无效的账号操作")
}
func (r *router) orgAPI(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "请从本机客户端操作", 403)
		return
	}
	b, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 256<<10))
	var in orgRequest
	if e != nil || cluster.Decode(b, &in) != nil {
		http.Error(w, "账号请求无效", 400)
		return
	}
	out, e := r.orgAction(q.Context(), in)
	if e != nil {
		http.Error(w, e.Error(), 409)
		return
	}
	if out == nil {
		w.WriteHeader(204)
		return
	}
	if blob, ok := out.([]byte); ok {
		w.Header().Set("Content-Type", "application/zip")
		w.Write(blob)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
func (a *orgSession) mine() []cluster.Assignment {
	if a == nil || a.Session == "" || !a.status.User.Entitled() {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(a.status.Assigned), func(x cluster.Assignment) bool { return x.Device != a.Device })
}
