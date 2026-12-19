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
	"unicode/utf8"
)

// Bind to the actual endpoint, never to a mutable position in a file list.
type profile struct {
	ID       string
	Name     string
	Mode     string
	Port     int
	Edges    []string
	Enabled  bool
	Archived bool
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
	Version int
	Action  string
	Item    profile
	Restore int
}

func (n *edge) key() string      { return fmt.Sprintf("%s:%d", n.host, n.port) }
func (p profile) target() string { return fmt.Sprintf("127.0.0.1:%d", p.Port) }
func (r *router) route(n *edge) (profile, bool) {
	if r.book == nil {
		return profile{}, true
	}
	for _, p := range r.book.Current.Items {
		if p.Enabled && slices.Contains(p.Edges, n.key()) {
			return p, true
		}
	}
	return profile{}, false
}
func validate(items []profile) error {
	if len(items) > 256 {
		return errors.New("最多保存 256 条隧道")
	}
	ids, owners := map[string]bool{}, map[string]string{}
	for _, p := range items {
		if ids[p.ID] || p.ID == "" || len(p.ID) > 64 || strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 48 {
			return errors.New("名称须为 1 至 48 字，标识不能重复")
		}
		ids[p.ID] = true
		if p.Mode != "tcp" && p.Mode != "auto" && p.Mode != "direct" {
			return errors.New("不支持的协议")
		}
		if p.Port < 1 || p.Port > 65535 || p.Port == 17890 {
			return errors.New("端口须在 1 至 65535，不能转发本机管理面板")
		}
		if p.Enabled && p.Archived || len(p.Edges) == 0 || len(p.Edges) > 128 {
			return errors.New("请至少选择一个入口，已归档隧道不能启用")
		}
		seen := map[string]bool{}
		for _, k := range p.Edges {
			if k == "" || len(k) > 128 || seen[k] {
				return errors.New("入口无效或重复")
			}
			seen[k] = true
			if p.Enabled {
				if owner, ok := owners[k]; ok {
					return fmt.Errorf("入口 %s 正由「%s」使用，请先暂停或更换入口", k, owner)
				}
				owners[k] = p.Name
			}
		}
	}
	return nil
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
	r.book = &b
	return nil
}
func (r *router) apply(c change) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := r.book
	if c.Version != b.Current.Version {
		return errors.New("配置已在其他窗口更新，请刷新后重试")
	}
	items := slices.Clone(b.Current.Items)
	p := c.Item
	i := slices.IndexFunc(items, func(x profile) bool { return x.ID == p.ID })
	reason := ""
	switch c.Action {
	case "restore":
		j := slices.IndexFunc(b.History, func(x revision) bool { return x.Version == c.Restore })
		if j < 0 {
			return errors.New("版本不存在")
		}
		items = slices.Clone(b.History[j].Items)
		reason = fmt.Sprintf("恢复版本 %d", c.Restore)
	case "save":
		p.Name = strings.TrimSpace(p.Name)
		if p.ID == "" {
			p.ID = rand.Text()
			p.Enabled = false
			p.Archived = false
			items = append(items, p)
			reason = "新建 " + p.Name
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
	for _, x := range items {
		if !x.Enabled && !(c.Action == "save" && x.ID == p.ID) {
			continue
		}
		for _, key := range x.Edges {
			if !slices.ContainsFunc(r.nodes, func(n *edge) bool { return n.key() == key }) {
				return errors.New("入口不存在，请重新选择")
			}
		}
	}
	next := library{Schema: 1, Current: revision{b.Current.Version + 1, time.Now(), reason, items}, History: append([]revision{b.Current}, b.History...)}
	if len(next.History) > 50 {
		next.History = next.History[:50]
	}
	if e := r.persist(&next); e != nil {
		return fmt.Errorf("保存失败，原配置仍有效：%w", e)
	}
	r.book = &next
	for _, n := range r.nodes {
		n.pending = nil
	}
	return nil
}
func (r *router) mutate(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "请从本机面板操作", 403)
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
