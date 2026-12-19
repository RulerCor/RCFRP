// SPDX-License-Identifier: Apache-2.0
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
	return v, nil
}
func (r *router) loadAccount() {
	v, e := readLogin()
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
		return map[string]any{"Error": r.accountError}
	}
	var elsewhere []cluster.Assignment
	if r.book != nil {
		for _, g := range a.status.Assigned {
			if g.Device != a.Device || !slices.ContainsFunc(r.book.Current.Items, func(p profile) bool { return !p.Archived && p.ID == g.ID && p.Scope == a.Network.Scope(a.ID) }) {
				elsewhere = append(elsewhere, g)
			}
		}
	}
	return map[string]any{"Other": elsewhere, "Name": a.Network.Name, "Site": a.Network.ID(), "Code": a.code.Code, "Expires": a.expires.Unix(), "Status": a.status,
		"Error": a.lastError, "SignedIn": a.Session != "" && a.status.User.ID == a.ID && a.lastError == "",
		"Stored": a.Session != "", "Admin": a.Session != "" && a.status.User.Entitled() && a.status.User.Manager()}
}
func (r *router) refreshOrg(ctx context.Context) error {
	r.mu.Lock()
	a := r.org
	if a == nil || a.Session == "" || r.draining || r.changing {
		r.mu.Unlock()
		return nil
	}
	session := a.Session
	r.mu.Unlock()
	v, e := a.client.Account(ctx, session)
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
	a.lastError = ""
	a.status = v
	r.installManagedEdges()
	return nil
}
func (r *router) login(ctx context.Context, network *cluster.Network) error {
	r.mu.Lock()
	current := r.org
	if current != nil && (current.Session != "" || current.cancel != nil) {
		r.mu.Unlock()
		return errors.New("请先取消当前登录或退出已有账号")
	}
	if network == nil && current != nil {
		network = &current.Network
	}
	r.mu.Unlock()
	if network == nil {
		return errors.New("请先选择管理员提供的 organization.rcorg 文件")
	}
	c, e := cluster.NewClient(*network)
	if e != nil {
		return e
	}
	code, e := c.Begin(ctx)
	if e != nil {
		c.Close()
		return e
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if current != r.org || r.draining {
		c.Close()
		return errors.New("请重新开始登录")
	}
	device := rand.Text()
	if current != nil {
		device = current.Device
		current.client.Close()
	}
	v := savedLogin{Access: cluster.Access{Network: *network}, Device: device}
	if e = persistLogin(v); e != nil {
		c.Close()
		return errors.New("无法保存账号信息，请检查目录权限")
	}
	life, cancel := context.WithTimeout(r.ctx, time.Duration(code.Seconds)*time.Second)
	a := &orgSession{savedLogin: v, client: c, code: code, cancel: cancel, expires: time.Now().Add(time.Duration(code.Seconds) * time.Second)}
	r.org = a
	r.accountError = ""
	go r.awaitLogin(life, a, code)
	return nil
}
func (r *router) awaitLogin(ctx context.Context, a *orgSession, code cluster.Code) {
	var result cluster.SignIn
	var e error
	for {
		select {
		case <-ctx.Done():
			e = errors.New("登录已取消或过期，请重新授权")
		case <-time.After(time.Duration(code.Interval) * time.Second):
			result, e = a.client.Poll(ctx, code.Handle)
		}
		if e != nil || !result.Pending {
			break
		}
	}
	r.mu.Lock()
	if r.org != a || a.code.Handle != code.Handle || a.cancel == nil {
		r.mu.Unlock()
		return
	}
	a.cancel()
	a.cancel = nil
	a.code = cluster.Code{}
	if e == nil {
		if !ticketID.MatchString(result.Session) || result.User.ID <= 0 {
			e = errors.New("组织返回的登录信息无效")
		} else {
			v := a.savedLogin
			v.ID = result.User.ID
			v.Session = result.Session
			if persistLogin(v) != nil {
				e = errors.New("保存登录信息失败")
			} else {
				a.savedLogin = v
			}
		}
	}
	if e != nil {
		a.lastError = e.Error()
	}
	r.mu.Unlock()
	if e == nil {
		_ = r.refreshOrg(r.ctx)
	}
}
func (r *router) signOut(ctx context.Context, local bool) error {
	r.mu.Lock()
	a := r.org
	if a == nil {
		r.mu.Unlock()
		return nil
	}
	session := a.Session
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
		a.code = cluster.Code{}
	}
	r.mu.Unlock()
	if session != "" && !local {
		if err := a.client.Logout(ctx, session); err != nil && !errors.Is(err, cluster.ErrSession) {
			return errors.New("服务端未确认退出。可稍后重试，或仅清除本机登录。")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.org != a || a.Session != session {
		return nil
	}
	a.Session = ""
	a.ID = 0
	a.status = cluster.Status{}
	r.events = nil
	a.lastError = ""
	r.installManagedEdges()
	if err := persistLogin(a.savedLogin); err != nil {
		return errors.New("本机账号文件无法更新，请检查目录权限")
	}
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
	case "login":
		return nil, r.login(ctx, in.Network)
	case "refresh":
		return nil, r.refreshOrg(ctx)
	case "logout":
		return nil, r.signOut(ctx, false)
	case "forget":
		return nil, r.signOut(ctx, true)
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
		return cluster.Bundle(in.Setup)
	}
	r.mu.Lock()
	a := r.org
	if a == nil || a.Session == "" {
		r.mu.Unlock()
		return nil, errors.New("请先使用 GitHub 登录")
	}
	key := a.Session
	manager := a.status.User.Entitled() && a.status.User.Manager() && a.lastError == ""
	r.mu.Unlock()
	if in.Action == "release" {
		if e := a.client.Release(ctx, key, in.Release); e != nil {
			return nil, e
		}
		return nil, r.refreshOrg(ctx)
	}
	if !manager {
		return nil, errors.New("需要当前组织的管理权限")
	}
	switch in.Action {
	case "members":
		return a.client.Members(ctx, key)
	case "manage":
		if e := a.client.Change(ctx, key, in.Change); e != nil {
			return nil, e
		}
		_ = r.refreshOrg(ctx)
		return nil, nil
	case "invite":
		return a.Network, nil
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
