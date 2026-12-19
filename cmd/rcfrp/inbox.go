// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

// A desktop shortcut can open a file while the console is already running.
// Only the random, short-lived ticket enters browser history. A ticket stores
// the path and digest locally, never a second copy of the network credential.
const inbox = ".rcfrp-inbox"

var ticketID = regexp.MustCompile("^[A-Za-z0-9]{26,64}$")

type ticket struct {
	Path   string
	Digest [32]byte
}

func readImport(path string) ([]byte, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".rcfrp" && ext != ".rcroute" {
		return nil, errors.New("请选择 .rcfrp 或 .rcroute 文件")
	}
	raw, err := update.Read(path, 256<<10)
	if err != nil {
		return nil, err
	}
	var head struct {
		Schema        int
		Name, Product string
	}
	if json.Unmarshal(raw, &head) != nil || head.Schema != 1 || !validName(head.Name) {
		return nil, errors.New("无法识别此文件")
	}
	if ext == ".rcfrp" {
		var b network
		if json.Unmarshal(raw, &b) != nil || !b.valid() {
			return nil, errors.New("接入文件或证书无效")
		}
	} else if head.Product != "RCFRP" {
		return nil, errors.New("无效的访问文件")
	}
	return raw, nil
}
func stageImport(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("需要绝对路径")
	}
	raw, e := readImport(path)
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(inbox, 0700); e != nil {
		return "", e
	}
	cleanInbox()
	id := rand.Text()
	data, e := json.Marshal(ticket{path, sha256.Sum256(raw)})
	if e != nil {
		return "", e
	}
	return id, update.Put(filepath.Join(inbox, id), data, 0600)
}

func cleanInbox() {
	entries, _ := os.ReadDir(inbox)
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !ticketID.MatchString(entry.Name()) {
			continue
		}
		if st, e := entry.Info(); e == nil && time.Since(st.ModTime()) > 3*time.Minute {
			_ = os.Remove(filepath.Join(inbox, entry.Name()))
		}
	}
}
func (r *router) openImport(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "请从本机面板操作", 403)
		return
	}
	var ask struct{ Ticket string }
	if json.NewDecoder(http.MaxBytesReader(w, q.Body, 512)).Decode(&ask) != nil || !ticketID.MatchString(ask.Ticket) {
		http.Error(w, "无效请求", 400)
		return
	}
	path := filepath.Join(inbox, ask.Ticket)
	st, e := os.Lstat(path)
	if e != nil || time.Since(st.ModTime()) > 3*time.Minute {
		http.Error(w, "文件打开请求已过期，请重新双击", 410)
		return
	}
	data, e := update.Read(path, 32768)
	var item ticket
	if e != nil || os.Remove(path) != nil || json.Unmarshal(data, &item) != nil {
		http.Error(w, "文件打开请求已使用或不可读", 410)
		return
	}
	raw, e := readImport(item.Path)
	if e != nil || sha256.Sum256(raw) != item.Digest {
		http.Error(w, "文件已经变更，请重新打开", 409)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}

func existingConsole() bool {
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get(healthEndpoint)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var view struct{ Product, Nonce string }
	return res.StatusCode == 200 && json.NewDecoder(http.MaxBytesReader(nil, res.Body, 4<<20)).Decode(&view) == nil && view.Product == "RCFRP" && view.Nonce != ""
}
