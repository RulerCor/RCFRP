// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/fatedier/frp/client"
)

// An archived network keeps the complete local grant. Do not expose certificate
// data, paths or relay secrets in the API. A retired grant is not a revocation.
type archivedNetwork struct {
	Group, Name string
	Nodes       int
}

type networkAction struct {
	Action, Group string
	Version       int
}

func managedGroup(group string) bool {
	return strings.HasPrefix(group, "org-") && ticketID.MatchString(strings.TrimPrefix(group, "org-"))
}

// A relay may still be reading its certificate on Windows just after join.
// Only retry short-lived sharing, lock and access violations. Never delete the
// source or replace an existing network to get around a failed rename.
func moveNetworkDir(from, to string) error {
	until := time.Now().Add(1500 * time.Millisecond)
	for delay := 10 * time.Millisecond; ; delay = min(150*time.Millisecond, delay*2) {
		if _, err := os.Lstat(to); err == nil {
			return os.ErrExist
		} else if !os.IsNotExist(err) {
			return err
		}
		err := os.Rename(from, to)
		if err == nil || runtime.GOOS != "windows" || time.Now().After(until) {
			return err
		}
		if !errors.Is(err, os.ErrPermission) && !errors.Is(err, syscall.Errno(32)) && !errors.Is(err, syscall.Errno(33)) {
			return err
		}
		time.Sleep(delay)
	}
}

func (r *router) loadArchives() {
	r.archives = nil
	root := filepath.Join("networks", "archived")
	dirs, _ := os.ReadDir(root)
	for _, d := range dirs {
		if !d.IsDir() || !managedGroup(d.Name()) {
			continue
		}
		dir := filepath.Join(root, d.Name())
		name, err := os.ReadFile(filepath.Join(dir, "name.txt"))
		if err != nil || !validName(string(name)) {
			continue
		}
		nodes, _ := filepath.Glob(filepath.Join(dir, "edge-*.toml"))
		r.archives = append(r.archives, archivedNetwork{d.Name(), string(name), len(nodes)})
	}
}

func (r *router) networkChange(c networkAction) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.changing || r.draining || r.book == nil || c.Version != r.book.Current.Version {
		return errors.New("配置已变化或正在更新，请重新打开组织网络")
	}
	if !managedGroup(c.Group) {
		return errors.New("请选择已导入的组织网络")
	}
	live := filepath.Join("networks", c.Group)
	retired := filepath.Join("networks", "archived", c.Group)
	switch c.Action {
	case "archive":
		var services []*client.Service
		var name string
		for _, n := range r.nodes {
			if n.group != c.Group {
				continue
			}
			_, tcp := r.lookup(n, false)
			_, udp := r.lookup(n, true)
			if tcp || udp {
				return errors.New("请先暂停使用该网络的发布隧道")
			}
			if n.active.Load() > 0 || n.udpActive.Load() > 0 {
				return errors.New("该网络仍有活动会话，请等会话结束")
			}
			if n.relay != nil && n.relay.ports[0] == n {
				services = append(services, n.relay.service)
			}
			name = n.org
		}
		if len(services) == 0 {
			return errors.New("网络已归档或不存在")
		}
		if st, e := os.Lstat(live); e != nil || !st.IsDir() || !validName(name) {
			return errors.New("接入文件缺失或已更改")
		}
		if e := os.MkdirAll(filepath.Dir(retired), 0700); e != nil {
			return errors.New("无法建立网络归档目录")
		}
		if _, e := os.Lstat(retired); !os.IsNotExist(e) {
			return errors.New("已存在同名归档，请先检查本机数据")
		}
		if e := moveNetworkDir(live, retired); e != nil {
			return errors.New("无法保存网络归档，原有配置保持不变")
		}
		for _, s := range services {
			s.Close()
		}
		r.nodes = slices.DeleteFunc(r.nodes, func(n *edge) bool { return n.group == c.Group })
		r.record("", name, "已归档网络并停止中继连接")
	case "restore":
		i := slices.IndexFunc(r.archives, func(n archivedNetwork) bool { return n.Group == c.Group })
		if i < 0 {
			return errors.New("网络归档不存在，请刷新")
		}
		if _, e := os.Lstat(live); !os.IsNotExist(e) {
			return errors.New("本机已存在此网络")
		}
		if st, e := os.Lstat(retired); e != nil || !st.IsDir() {
			return errors.New("未找到网络归档目录")
		}
		if e := moveNetworkDir(retired, live); e != nil {
			return errors.New("网络归档不可用")
		}
		base := len(r.nodes)
		var services []*client.Service
		rollback := func() error {
			for _, s := range services {
				s.Close()
			}
			r.nodes = r.nodes[:base]
			if e := moveNetworkDir(live, retired); e != nil {
				return errors.New("恢复未完成，请保留数据并检查网络目录权限")
			}
			return errors.New("无法取回，请检查入口是否已被其他网络占用、配置是否完整或是否超过 128 个入口")
		}
		paths, e := filepath.Glob(filepath.Join(live, "edge-*.toml"))
		if e != nil || len(paths) < 1 || len(paths) > 64 {
			return rollback()
		}
		for _, path := range paths {
			svc, e := r.connect(path)
			if e != nil {
				return rollback()
			}
			services = append(services, svc)
		}
		// An orphaned active profile must not silently become public on restore.
		for _, n := range r.nodes[base:] {
			_, tcp := r.lookup(n, false)
			_, udp := r.lookup(n, true)
			if tcp || udp {
				return rollback()
			}
		}
		for _, svc := range services {
			go svc.Run(r.ctx)
		}
		r.record("ok", r.archives[i].Name, "已取回网络，原隧道保持暂停")
	default:
		return errors.New("无效的网络操作")
	}
	r.loadArchives()
	return nil
}
