// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

const stageName = ".rcfrp-update"
const healthEndpoint = "http://127.0.0.1:17890/status"

type updateResult struct {
	Version, Message string
	Success          bool
}
type updateJob struct {
	ShowWindow bool
	Channel    string
	Revision   int
	Listeners  []string
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "RCFRP.exe"
	}
	return "rcfrp"
}
func (r *router) quietLocked(now time.Time, immediate bool) bool {
	r.pruneReservations(now)
	if r.changing || r.accountBusy.Load() || r.org != nil && r.org.cancel != nil || r.uiBusy.Load() || len(r.reservations) > 0 || r.draining || r.generating.Load() || len(r.slots) > 0 || !immediate && now.Sub(r.lastBusy) < time.Minute {
		return false
	}
	for _, n := range r.nodes {
		if n.active.Load() > 0 || n.udpActive.Load() > 0 || len(n.pending) > 0 && now.Before(n.pending[len(n.pending)-1]) {
			return false
		}
	}
	return true
}
func (r *router) quiet(now time.Time, immediate bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.quietLocked(now, immediate)
}
func (r *router) jobLocked(channel string) updateJob {
	job := updateJob{ShowWindow: r.uiVisible.Load(), Channel: channel, Revision: r.book.Current.Version}
	for _, n := range r.nodes {
		for _, proto := range []string{"tcp", "udp"} {
			if ready, _ := n.status(proto); ready {
				job.Listeners = append(job.Listeners, proto+"/"+n.key())
			}
		}
	}
	for _, p := range r.book.Current.Items {
		if a := r.access[p.ID]; a != nil && a.status().Bound {
			job.Listeners = append(job.Listeners, "access/"+p.ID)
		}
	}
	return job
}

func stageClient(exe string, job updateJob, release update.Release, archive []byte) (string, error) {
	if filepath.Base(exe) != exeName() {
		return "", fmt.Errorf("请使用发行版文件名 %s 启动以进行更新", exeName())
	}
	current, e := update.Read(exe, 96<<20)
	if e != nil {
		return "", e
	}
	dir := filepath.Join(filepath.Dir(exe), stageName)
	if e = os.Mkdir(dir, 0700); e != nil && !errors.Is(e, os.ErrExist) {
		return "", e
	}
	st, e := os.Lstat(dir)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("更新工作目录不安全")
	}
	jobData, e := json.Marshal(job)
	if e != nil {
		return "", e
	}
	for name, raw := range map[string][]byte{"job.json": jobData, "manifest.json": release.Raw, "manifest.json.sig": release.Sig, "archive.bin": archive} {
		if e = update.Put(filepath.Join(dir, name), raw, 0600); e != nil {
			return "", e
		}
	}
	helper := filepath.Join(dir, exeName())
	if e = update.Put(helper, current, 0700); e != nil {
		return "", e
	}
	return helper, nil
}

func (r *router) handover(cancel context.CancelFunc, rel update.Release, b []byte, channel string, immediate bool) error {
	r.mu.Lock()
	if !r.quietLocked(time.Now(), immediate) {
		r.mu.Unlock()
		return errBusy
	}
	job := r.jobLocked(channel)
	r.mu.Unlock()
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	helper, e := stageClient(exe, job, rel, b)
	if e != nil {
		return e
	}
	cmd := exec.Command(helper, "-apply-update")
	input, e := cmd.StdinPipe()
	if e != nil {
		return e
	}
	defer input.Close()
	output, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	defer output.Close()
	if e = cmd.Start(); e != nil {
		return e
	}
	ok := false
	defer func() {
		if !ok {
			input.Close()
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	verified := make(chan bool, 1)
	go func() {
		ack := make([]byte, 5)
		_, err := io.ReadFull(output, ack)
		verified <- err == nil && string(ack) == "READY"
	}()
	select {
	case good := <-verified:
		if !good {
			return errors.New("安装助手未通过二次验证，仍使用当前版本")
		}
	case <-time.After(45 * time.Second):
		return errors.New("安装助手超时，仍使用当前版本")
	case <-r.ctx.Done():
		return r.ctx.Err()
	}
	// One last atomic idle check closes the race with downloads and new traffic.
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.quietLocked(time.Now(), immediate) || r.book.Current.Version != job.Revision || !slices.Equal(r.jobLocked(channel).Listeners, job.Listeners) {
		return errBusy
	}
	r.draining = true
	if _, e = input.Write([]byte("GO")); e != nil {
		r.draining = false
		return e
	}
	ok = true
	cmd.Process.Release()
	cancel()
	return nil
}

func healthy(client *http.Client, boot, version string, job updateJob) bool {
	res, e := client.Get(healthEndpoint)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	var response struct {
		Version, Boot string
		Access        map[string]accessView
		Current       struct{ Version int }
		Nodes         []struct {
			Edge            string
			Port            int
			Ready, UDPReady bool
		}
	}
	if json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&response) != nil || response.Version != version || response.Boot != boot || response.Current.Version != job.Revision {
		return false
	}
	online := map[string]bool{}
	for _, n := range response.Nodes {
		addr := fmt.Sprintf("%s:%d", n.Edge, n.Port)
		online["tcp/"+addr] = n.Ready
		online["udp/"+addr] = n.UDPReady
	}
	for id, a := range response.Access {
		online["access/"+id] = a.Bound
	}
	for _, k := range job.Listeners {
		if !online[k] {
			return false
		}
	}
	return true
}
func recordResult(version, message string, success bool) {
	raw, _ := json.Marshal(updateResult{version, message, success})
	_ = update.Put(resultPath, raw, 0600)
}
func startNew(target, version string, job updateJob) error {
	boot := rand.Text()
	cmd := exec.Command(target)
	if job.ShowWindow && runtime.GOOS == "windows" {
		cmd.Args = append(cmd.Args, "-open")
	}
	cmd.Env = append(os.Environ(), "RCFRP_BOOT="+boot)
	if err := cmd.Start(); err != nil {
		return err
	}
	exit := make(chan error, 1)
	go func() { exit <- cmd.Wait() }()
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	end := time.NewTimer(55 * time.Second)
	defer end.Stop()
	tick := time.NewTicker(450 * time.Millisecond)
	defer tick.Stop()
	healthyCount := 0
	for {
		select {
		case <-exit:
			return errors.New("新版本提前退出")
		case <-end.C:
			cmd.Process.Kill()
			<-exit
			return errors.New("本机进程或原有入口未恢复")
		case <-tick.C:
			if healthy(client, boot, version, job) {
				healthyCount++
			} else {
				healthyCount = 0
			}
			if healthyCount >= 3 {
				return nil
			}
		}
	}
}
func restartPrevious(target, version, why string) error {
	recordResult(version, "v"+version+" 更新失败，已恢复旧版。"+why, false)
	cmd := exec.Command(target)
	if err := cmd.Start(); err != nil {
		recordResult(version, "旧版文件已恢复，请手动启动客户端。", false)
		return err
	}
	return cmd.Process.Release()
}

// Executed only from a verified copy next to the installed program. No path,
// command or installer arguments are taken from the network or manifest.
func applyUpdate() error {
	helper, e := os.Executable()
	if e != nil {
		return e
	}
	dir := filepath.Dir(helper)
	if filepath.Base(dir) != stageName || filepath.Base(helper) != exeName() {
		return errors.New("invalid helper location")
	}
	target := filepath.Join(filepath.Dir(dir), exeName())
	raw, e := update.Read(filepath.Join(dir, "job.json"), 65536)
	if e != nil {
		return e
	}
	var job updateJob
	if json.Unmarshal(raw, &job) != nil || job.Revision < 1 || job.Channel != "stable" && job.Channel != "preview" {
		return errors.New("invalid update job")
	}
	old, e := update.Read(helper, 96<<20)
	if e != nil {
		return e
	}
	running, e := update.Read(target, 96<<20)
	if e != nil || !bytes.Equal(old, running) {
		return errors.New("executable mismatch")
	}
	rel, exe, e := update.Official().Staged(dir, rcfrp.Version, job.Channel, exeName())
	if e != nil {
		return e
	}
	if _, e = os.Stdout.WriteString("READY"); e != nil {
		return e
	}
	var instruction [2]byte
	if _, e = io.ReadFull(os.Stdin, instruction[:]); e != nil || string(instruction[:]) != "GO" {
		return errors.New("installation cancelled")
	}
	for _, name := range []string{"manifest.json", "manifest.json.sig", "archive.bin", "job.json"} {
		os.Remove(filepath.Join(dir, name))
	}
	time.Sleep(650 * time.Millisecond)
	if e = update.Replace(target, old, exe); e != nil {
		if actual, readErr := update.Read(target, 96<<20); readErr == nil && bytes.Equal(actual, old) {
			return restartPrevious(target, rel.Version, "无法替换程序文件。")
		}
		return e
	}
	if e = startNew(target, rel.Version, job); e != nil {
		if restore := update.Put(target, old, 0700); restore != nil {
			recordResult(rel.Version, "恢复失败，请从 "+exeName()+".previous 手动恢复。", false)
			return restore
		}
		return restartPrevious(target, rel.Version, strings.TrimSpace(e.Error()))
	}
	recordResult(rel.Version, "已更新至 v"+rel.Version+"，启动检查已通过。", true)
	return nil
}
