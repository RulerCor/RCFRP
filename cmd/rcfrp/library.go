// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Bind to the actual endpoint, never to a mutable position in a file list.
type profile struct {
	Scope       string `json:",omitempty"`
	ID          string
	Name        string
	Mode        string
	Port        int
	Host        string   `json:",omitempty"`
	Certificate string   `json:",omitempty"`
	Domain      string   `json:",omitempty"`
	AutoTLS     bool     `json:",omitempty"`
	Proxy       string   `json:",omitempty"`
	Allow       []string `json:",omitempty"`
	Edges       []string
	Enabled     bool
	Archived    bool
}
type revision struct {
	Version int
	At      time.Time
	Reason  string
	Items   []profile
}
type library struct {
	Schema  int
	Current revision
	History []revision
}
type change struct {
	Version  int
	Action   string
	Item     profile
	Restore  int
	Detected *localService
}

func (n *edge) key() string { return fmt.Sprintf("%s:%d", n.host, n.port) }
func (r *router) route(n *edge) (profile, bool) {
	return r.lookup(n, false)
}
func saveFile(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".save-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (r *router) persist(b *library) error {
	data, e := json.Marshal(b)
	if e != nil {
		return e
	}
	if r.book != nil {
		prev, e := json.Marshal(r.book)
		if e != nil {
			return e
		}
		if e = saveFile(r.path+".bak", prev); e != nil {
			return e
		}
	}
	return saveFile(r.path, data)
}
func (r *router) openLibrary(path string, initial []profile) error {
	r.path = path
	r.nonce = rand.Text()
	raw, e := os.ReadFile(path)
	var b library
	if errors.Is(e, os.ErrNotExist) {
		if _, err := os.Stat(path + ".bak"); !errors.Is(err, os.ErrNotExist) {
			return errors.New("存档缺失，请从备份恢复")
		}
		if initial == nil {
			initial = []profile{}
		}
		b = library{Schema: 1, Current: revision{1, time.Now(), "创建工作区", initial}}
		if e = validate(b.Current.Items); e != nil {
			return e
		}
		if e = r.persist(&b); e != nil {
			return e
		}
	} else {
		if e != nil {
			return e
		}
		if json.Unmarshal(raw, &b) != nil || b.Schema != 1 || b.Current.Version < 1 || b.Current.Items == nil || len(b.History) > 50 {
			return errors.New("存档损坏或版本不支持，已保留原文件")
		}
		if e = validate(b.Current.Items); e != nil {
			return e
		}
		for _, v := range b.History {
			if e = validate(v.Items); e != nil {
				return e
			}
		}
	}
	r.routeKeys, _ = r.identities(b.Current.Items, false)
	r.book = &b
	return nil
}
func (r *router) apply(c change) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.changing {
		return errors.New("正在向组织确认端口，请稍后重试")
	}
	if r.draining {
		return errors.New("客户端正在更新，请稍后重试")
	}
	switch c.Action {
	case "create", "start", "restore":
		if !r.canPublishLocked() {
			return errors.New("请先在「账号与用量」登录 GitHub")
		}
	}
	b := r.book
	if c.Version != b.Current.Version {
		return errors.New("配置已在其他窗口更新，请刷新后重试")
	}
	items := slices.Clone(b.Current.Items)
	p := c.Item
	i := slices.IndexFunc(items, func(x profile) bool { return x.ID == p.ID })
	scope := r.scopeLocked()
	if special, ok := r.ownerJavaLocked(); ok && p.ID == special.ID {
		if c.Action != "start" && c.Action != "stop" {
			return errors.New("专属入口由组织保留，可在本机启用或暂停")
		}
		if i < 0 && c.Action == "start" {
			items = append(items, special)
			i = len(items) - 1
		} else if i >= 0 && items[i].Scope == scope {
			special.Enabled = items[i].Enabled
			items[i] = special
		}
	} else if i >= 0 && items[i].reserved() {
		return errors.New("此账号当前没有该专属入口")
	}
	if i >= 0 && !visibleIn(items[i], scope) {
		return errors.New("请登录此隧道所属的组织账号")
	}
	reason := ""
	switch c.Action {
	case "restore":
		j := slices.IndexFunc(b.History, func(x revision) bool { return x.Version == c.Restore })
		if j < 0 {
			return errors.New("版本不存在")
		}
		items = scopedRestore(b.Current.Items, b.History[j].Items, scope)
		reason = fmt.Sprintf("恢复版本 %d", c.Restore)
	case "save", "create":
		if c.Action == "create" && p.ID != "" {
			return errors.New("请以新建方式启用")
		}
		if err := r.deriveScope(&p); err != nil {
			return err
		}
		if i >= 0 && items[i].Scope != p.Scope {
			return errors.New("修改组织归属请另建隧道")
		}
		p.Name = strings.TrimSpace(p.Name)
		p.Host = strings.TrimSpace(p.Host)
		if p.Host == "127.0.0.1" || p.Host == "localhost" {
			p.Host = ""
		}
		p.Domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(p.Domain)), ".")
		for i, v := range p.Allow {
			p.Allow[i] = strings.TrimSpace(v)
		}
		if p.ID == "" {
			p.ID = rand.Text()
			p.Enabled = c.Action == "create"
			p.Archived = false
			items = append(items, p)
			reason = "新建 " + p.Name
			if p.Enabled {
				reason = "新建并启用 " + p.Name
			}
		} else if i >= 0 && !items[i].Archived {
			p.Enabled = items[i].Enabled
			p.Archived = false
			items[i] = p
			reason = "修改 " + p.Name
		} else {
			return errors.New("无法编辑此隧道")
		}
	case "start", "stop", "archive", "unarchive":
		if i < 0 {
			return errors.New("隧道不存在")
		}
		x := &items[i]
		switch c.Action {
		case "start":
			if x.Archived || x.Enabled {
				return errors.New("请刷新隧道状态")
			}
			x.Enabled = true
			reason = "启用 "
		case "stop":
			if !x.Enabled {
				return errors.New("已暂停")
			}
			x.Enabled = false
			reason = "暂停 "
		case "archive":
			if x.Archived {
				return errors.New("已归档")
			}
			x.Enabled = false
			x.Archived = true
			reason = "归档 "
		case "unarchive":
			if !x.Archived {
				return errors.New("未归档")
			}
			x.Archived = false
			reason = "取回 "
		}
		reason += x.Name
	default:
		return errors.New("操作不支持")
	}
	if e := validate(items); e != nil {
		return e
	}
	if c.Detected != nil {
		if c.Action == "start" && i >= 0 {
			p = items[i]
		}
		if c.Action != "start" && c.Action != "create" || !c.Detected.matches(p) {
			return errors.New("应用已停止或端口归属有变化，请刷新本机列表后重新选择")
		}
	}
	for _, x := range items {
		if x.visitor() || !visibleIn(x, scope) {
			continue
		}
		// An unchanged offline grant cannot block unrelated workspace edits.
		if x.Scope != "" && c.Action != "restore" && x.ID != p.ID {
			continue
		}
		if !x.Enabled && !(c.Action == "save" && x.ID == p.ID) {
			continue
		}
		for _, key := range x.Edges {
			if c.Action == "start" && x.Scope != "" && !slices.ContainsFunc(r.nodes, func(n *edge) bool { return n.key() == key && x.on(n) }) {
				return errors.New("组织已收回此端口，请归档后重新分配")
			}
			if !slices.ContainsFunc(r.nodes, func(n *edge) bool {
				return n.key() == key && (x.Scope == "" && n.managed == nil || x.Scope == n.group && n.managed != nil && (n.assignedTo() == "" || n.assignedTo() == x.ID))
			}) {
				return errors.New("入口不存在，请重新选择")
			}
		}
	}
	next := library{Schema: 1, Current: revision{b.Current.Version + 1, time.Now(), reason, items}, History: append([]revision{b.Current}, b.History...)}
	if len(next.History) > 50 {
		next.History = next.History[:50]
	}
	keys, e := r.identities(items, true)
	if e != nil {
		return e
	}
	rollback, e := r.syncManaged(items)
	if e != nil {
		return e
	}
	if e := r.persist(&next); e != nil {
		if rollback != nil {
			rollback()
		}
		return fmt.Errorf("保存失败，原配置仍有效：%w", e)
	}
	r.routeKeys = keys
	clear(r.reservations)
	r.book = &next
	if rollback != nil {
		r.installManagedEdges()
	}
	r.reconcile()
	r.reconcileAccess()
	for _, n := range r.nodes {
		n.pending = nil
	}
	return nil
}
func (r *router) mutate(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "请从本机客户端操作", 403)
		return
	}
	buf, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 65536))
	var cmd change
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.DisallowUnknownFields()
	if e != nil || dec.Decode(&cmd) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "配置格式无效", 400)
		return
	}
	if e = r.apply(cmd); e != nil {
		http.Error(w, e.Error(), 409)
		return
	}
	w.WriteHeader(204)
}
