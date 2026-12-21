// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"sync"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

const policyPath = "rcfrp-update.json"
const resultPath = "rcfrp-update-result.json"

var errBusy = errors.New("客户端有活动会话")

type updateStatus struct {
	Policy                                  update.Policy
	Phase, Latest, Notes, Error, LastResult string
	Progress                                int
	Received, Size                          int64
	Checked                                 int64
}
type updateCommand struct {
	Action string
	Policy update.Policy
}
type updater struct {
	mu        sync.Mutex
	ctx       context.Context
	feed      update.Feed
	view      updateStatus
	release   update.Release
	archive   []byte
	cancel    context.CancelFunc
	epoch     uint64
	next      time.Time
	immediate bool
	blocked   string
	quiet     func(time.Time, bool) bool
	install   func(update.Release, []byte, string, bool) error
}

func newUpdater(ctx context.Context, doInstall func(update.Release, []byte, string, bool) error) *updater {
	p, err := update.LoadPolicy(policyPath)
	u := &updater{ctx: ctx, feed: update.Official(), view: updateStatus{Policy: p, Phase: "idle"}, install: doInstall, next: time.Now().Add(10 * time.Second)}
	if err != nil {
		u.view.Policy = update.Policy{Mode: "fixed", Channel: "stable"}
		u.view.Phase = "failed"
		u.view.Error = "无法读取更新设置，已暂停自动更新。请检查后重新保存。"
	}
	var result updateResult
	if raw, err := os.ReadFile(resultPath); err == nil && json.Unmarshal(raw, &result) == nil {
		u.view.LastResult = result.Message
		if !result.Success {
			u.blocked = result.Version
		}
	}
	return u
}
func (u *updater) status() updateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	v := u.view
	var result updateResult
	if raw, err := update.Read(resultPath, 8192); err == nil && json.Unmarshal(raw, &result) == nil {
		v.LastResult = result.Message
	}
	return v
}

func (u *updater) resetLocked() {
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.epoch++
	u.release = update.Release{}
	u.archive = nil
	u.immediate = false
	u.view = updateStatus{Phase: "idle", Policy: u.view.Policy, LastResult: u.view.LastResult, Checked: u.view.Checked}
}

func (u *updater) saveLocked(p update.Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err = saveFile(policyPath, raw); err != nil {
		return err
	}
	u.view.Policy = p
	return nil
}
func (u *updater) command(cmd updateCommand) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.view.Phase == "installing" {
		return errors.New("安装已开始，请等待客户端重新连接")
	}
	p := u.view.Policy
	switch cmd.Action {
	case "settings":
		p = cmd.Policy
		p.Skip = ""
		p.DeferUntil = 0
		if err := u.saveLocked(p); err != nil {
			return err
		}
		u.resetLocked()
		u.next = time.Now()
		return nil
	case "check":
		u.checkLocked()
		return nil
	case "cancel":
		if u.view.Phase != "checking" && u.view.Phase != "downloading" {
			return errors.New("当前没有可取消的任务")
		}
		u.resetLocked()
		u.next = time.Now().Add(6 * time.Hour)
		return nil
	}
	switch u.view.Phase {
	case "available", "ready", "waiting", "skipped":
	default:
		return errors.New("请先检查更新")
	}
	switch cmd.Action {
	case "skip":
		p.Skip = u.release.Version
		p.DeferUntil = 0
		if err := u.saveLocked(p); err != nil {
			return err
		}
		u.archive = nil
		u.view.Progress = 0
		u.view.Phase = "skipped"
	case "later":
		if u.view.Phase != "waiting" {
			return errors.New("尚未安排安装")
		}
		p.DeferUntil = time.Now().Add(24 * time.Hour).UnixMilli()
		if err := u.saveLocked(p); err != nil {
			return err
		}
		u.immediate = false
		u.view.Phase = "ready"
		u.next = time.UnixMilli(p.DeferUntil)
	case "install":
		p.Skip = ""
		p.DeferUntil = 0
		if err := u.saveLocked(p); err != nil {
			return err
		}
		u.immediate = u.view.Phase == "waiting"
		if len(u.archive) == 0 {
			u.downloadLocked()
		} else {
			u.view.Phase = "waiting"
		}
	default:
		return errors.New("不支持的更新操作")
	}
	return nil
}

func (u *updater) failLocked(e error) {
	u.view.Error = e.Error()
	if errors.Is(e, context.DeadlineExceeded) {
		u.view.Error = "更新传输超时，请重试或在更新设置中指定组织镜像。"
	}
	u.view.Phase = "failed"
	u.archive = nil
	u.next = time.Now().Add(6 * time.Hour)
}
func (u *updater) checkLocked() {
	u.resetLocked()
	ctx, cancel := context.WithCancel(u.ctx)
	u.cancel = cancel
	p, epoch := u.view.Policy, u.epoch
	u.view.Phase = "checking"
	u.next = time.Now().Add(6 * time.Hour)
	go func() {
		defer cancel()
		release, err := u.feed.Check(ctx, p)
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.epoch != epoch {
			return
		}
		u.view.Checked = time.Now().UnixMilli()
		if err != nil {
			u.failLocked(err)
			return
		}
		u.view.Latest = release.Version
		u.view.Notes = release.Notes
		if !release.Newer(rcfrp.Version) {
			u.view.Phase = "current"
			return
		}
		u.release = release
		switch {
		case release.Version == p.Skip || release.Version == u.blocked:
			u.view.Phase = "skipped"
		case p.Mode != "auto" || p.DeferUntil > time.Now().UnixMilli():
			u.view.Phase = "available"
		default:
			u.downloadLocked()
		}
	}()
}
func (u *updater) downloadLocked() {
	u.view.Phase = "downloading"
	u.view.Progress = 0
	u.view.Received, u.view.Size = 0, u.release.Asset.Bytes
	ctx, cancel := context.WithCancel(u.ctx)
	u.cancel = cancel
	epoch, release := u.epoch, u.release
	go func() {
		defer cancel()
		b, err := u.feed.DownloadCached(ctx, release, update.PartialFile, func(total int64) {
			u.mu.Lock()
			defer u.mu.Unlock()
			if epoch == u.epoch {
				u.view.Received = total
				u.view.Progress = min(100, int(total*100/release.Asset.Bytes))
			}
		})
		u.mu.Lock()
		defer u.mu.Unlock()
		if epoch != u.epoch {
			return
		}
		if err != nil {
			u.failLocked(err)
			return
		}
		u.archive = b
		u.view.Phase = "waiting"
	}()
}
func (u *updater) tick(now time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch u.view.Phase {
	case "installing", "checking", "downloading":
		return
	case "ready":
		if u.view.Policy.DeferUntil <= now.UnixMilli() {
			u.view.Phase = "waiting"
		}
		return
	case "waiting":
		if u.quiet != nil && !u.quiet(now, u.immediate) {
			return
		}
		u.view.Phase = "installing"
		b, release, channel, immediate := u.archive, u.release, u.view.Policy.Channel, u.immediate
		go func() {
			err := u.install(release, b, channel, immediate)
			u.mu.Lock()
			defer u.mu.Unlock()
			if errors.Is(err, errBusy) {
				u.view.Phase = "waiting"
				return
			}
			if err != nil {
				u.failLocked(err)
			}
		}()
		return
	default:
		if u.view.Policy.Mode != "fixed" && !now.Before(u.next) {
			u.checkLocked()
		}
	}
}
func (r *router) updateAPI(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) || r.updates == nil {
		http.Error(w, "请从本机客户端操作", 403)
		return
	}
	var cmd updateCommand
	dec := json.NewDecoder(http.MaxBytesReader(w, q.Body, 8192))
	dec.DisallowUnknownFields()
	if dec.Decode(&cmd) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "无效的请求", 400)
		return
	}
	if err := r.updates.command(cmd); err != nil {
		http.Error(w, err.Error(), 409)
		return
	}
	w.WriteHeader(204)
}
