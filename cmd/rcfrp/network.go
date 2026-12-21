// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/fatedier/frp/client"
)

//go:embed install.sh
var installScript string

type nodeSpec struct {
	Host               string
	Control, Public    int
	Token, Certificate string
	Ports              []int `json:",omitempty"`
}
type network struct {
	Schema int
	Name   string
	Nodes  []nodeSpec
}
type request struct {
	Name, Hosts     string
	Control, Public int
	Ports           []int
}

func (n nodeSpec) allPorts() []int { return append([]int{n.Public}, n.Ports...) }
func validPorts(control, public int, extra []int) bool {
	if !portsOK(control, public) || len(extra) > 127 {
		return false
	}
	seen := map[int]bool{public: true}
	for _, p := range extra {
		if !portsOK(control, p) || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}

func validName(s string) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 48 && !strings.ContainsAny(s, "\x00\r\n")
}
func portsOK(a, b int) bool {
	return a >= 1024 && a <= 65535 && (b == 80 || b == 443 || b >= 1024 && b <= 65535) && a != b
}

var credentials = regexp.MustCompile("^[a-zA-Z0-9_-]{32,128}$")

func (b network) valid() bool {
	if b.Schema != 1 || !validName(b.Name) || len(b.Nodes) < 1 || len(b.Nodes) > 64 {
		return false
	}
	count := 0
	seen := map[string]bool{}
	for _, n := range b.Nodes {
		ip := net.ParseIP(n.Host)
		if ip.To4() == nil || ip.String() != n.Host || ip.IsUnspecified() || ip.IsMulticast() || !validPorts(n.Control, n.Public, n.Ports) || !credentials.MatchString(n.Token) {
			return false
		}
		block, tail := pem.Decode([]byte(n.Certificate))
		if block == nil || block.Type != "CERTIFICATE" || len(bytes.TrimSpace(tail)) != 0 {
			return false
		}
		c, e := x509.ParseCertificate(block.Bytes)
		if e != nil || c.VerifyHostname(n.Host) != nil || time.Now().After(c.NotAfter) || time.Now().Before(c.NotBefore) {
			return false
		}
		count += len(n.allPorts())
		if count > 128 {
			return false
		}
		for _, p := range append([]int{n.Control}, n.allPorts()...) {
			k := fmt.Sprint(n.Host, ":", p)
			if seen[k] {
				return false
			}
			seen[k] = true
		}
	}
	return true
}
func generate(q request) ([]byte, error) {
	temp, e := os.MkdirTemp("", "rcfrp-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(temp)
	if e = createNetwork(temp, q.Name, q.Hosts, q.Control, q.Public, q.Ports...); e != nil {
		return nil, e
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	e = filepath.WalkDir(temp, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "client" {
				return filepath.SkipDir
			}
			return nil
		}
		name, e := filepath.Rel(temp, path)
		if e != nil {
			return e
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if name == "client.rcfrp" {
			var b network
			if json.Unmarshal(raw, &b) != nil || !b.valid() {
				return errors.New("invalid network")
			}
		}
		f, e := z.Create(filepath.ToSlash(name))
		if e != nil {
			return e
		}
		_, e = f.Write(raw)
		return e
	})
	if e != nil {
		return nil, e
	}
	if e = z.Close(); e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}
func (r *router) join(b network) error {
	if !b.valid() {
		return errors.New("接入文件、证书或端口不正确")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.canPublishLocked() {
		return errors.New("请先在「账号与用量」登录 GitHub")
	}
	base := len(r.nodes)
	if r.changing || r.draining {
		return errors.New("客户端正在更新")
	}
	total := base
	for _, n := range b.Nodes {
		total += len(n.allPorts())
	}
	if total > 128 {
		return errors.New("此客户端最多 128 个入口")
	}
	for _, n := range b.Nodes {
		for _, old := range r.nodes {
			if old.host == n.Host && slices.Contains(n.allPorts(), old.port) {
				return errors.New("此入口已在本机配置中")
			}
		}
	}
	if e := os.MkdirAll("networks", 0700); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp("networks", ".import-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join("networks", "org-"+rand.Text())
	for i, n := range b.Nodes {
		prefix := fmt.Sprintf("edge-%d", i+1)
		cert := filepath.ToSlash(filepath.Join(dest, prefix+".crt"))
		cfg := agentConfig(n, cert)
		if e = os.WriteFile(filepath.Join(tmp, prefix+".crt"), []byte(n.Certificate), 0600); e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(tmp, prefix+".toml"), []byte(cfg), 0600); e != nil {
			return e
		}
	}
	if e = os.WriteFile(filepath.Join(tmp, "name.txt"), []byte(b.Name), 0600); e != nil {
		return e
	}
	if e = moveNetworkDir(tmp, dest); e != nil {
		return e
	}
	var services []*client.Service
	for i := range b.Nodes {
		svc, e := r.connect(filepath.Join(dest, fmt.Sprintf("edge-%d.toml", i+1)))
		if e != nil {
			r.nodes = r.nodes[:base]
			os.RemoveAll(dest)
			return e
		}
		services = append(services, svc)
	}
	for _, s := range services {
		go s.Run(r.ctx)
	}
	return nil
}
func (r *router) networkAPI(w http.ResponseWriter, q *http.Request) {
	if !r.authorized(q) {
		http.Error(w, "仅允许从本机客户端操作", 403)
		return
	}
	r.mu.Lock()
	allowed := !r.draining && r.generating.CompareAndSwap(false, true)
	r.mu.Unlock()
	if !allowed {
		http.Error(w, "正在处理另一项操作", 409)
		return
	}
	defer r.generating.Store(false)
	body, e := io.ReadAll(http.MaxBytesReader(w, q.Body, 256<<10))
	if e != nil {
		http.Error(w, "文件过大", 400)
		return
	}
	if q.URL.Path == "/network" {
		var action networkAction
		if json.Unmarshal(body, &action) != nil {
			http.Error(w, "无效的网络操作", 400)
			return
		}
		if e = r.networkChange(action); e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		w.WriteHeader(204)
		return
	}
	if q.URL.Path == "/join" {
		var b network
		if json.Unmarshal(body, &b) != nil {
			http.Error(w, "无效的接入文件", 400)
			return
		}
		if e = r.join(b); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		w.WriteHeader(204)
		return
	}
	var input request
	if json.Unmarshal(body, &input) != nil {
		http.Error(w, "无效的参数", 400)
		return
	}
	data, e := generate(input)
	if e != nil {
		http.Error(w, "请检查组织名称、IPv4 地址和端口，地址和端口不能重复", 400)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=RCFRP-Network.zip")
	w.Write(data)
}
func (r *router) authorized(q *http.Request) bool {
	return r.nonce != "" && q.Header.Get("Origin") == "http://"+q.Host && q.Header.Get("X-Rcfrp") == r.nonce && q.Header.Get("Content-Type") == "application/json"
}
