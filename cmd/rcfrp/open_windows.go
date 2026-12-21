// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/RulerCor/RCFRP/internal/cluster"
	"github.com/RulerCor/RCFRP/internal/update"
)

// Only the application signed as part of this client can be launched.
// A versioned cache avoids replacing the shell that is still winding down.
func desktopPath() (string, error) {
	if len(desktopBinary) == 0 {
		return "", errors.New("此开发版本未编译桌面界面。请运行 scripts/build-windows.ps1。")
	}
	dir, err := filepath.Abs(".rcfrp-desktop")
	if err != nil {
		return "", err
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("桌面程序目录不可用")
	}
	path := filepath.Join(dir, fmt.Sprintf("RCFRP.Desktop-%x.exe", sha256.Sum256(desktopBinary)))
	same := func() bool {
		raw, e := update.Read(path, int64(len(desktopBinary)))
		return e == nil && bytes.Equal(raw, desktopBinary)
	}
	if !same() {
		if err := update.Put(path, desktopBinary, 0700); err != nil || !same() {
			return "", errors.New("无法校验桌面程序，请检查安装目录写入权限")
		}
	}
	return path, nil
}

func minecraftSettings() {
	exe, err := os.Executable()
	if err != nil || os.Chdir(filepath.Dir(exe)) != nil {
		showError("无法定位 RCFRP 安装目录")
		return
	}
	path, err := desktopPath()
	if err != nil {
		showError(err.Error())
		return
	}
	if exec.Command(path, "-minecraft").Run() != nil {
		showError("无法打开服主工具，请检查 .NET Framework 4.8")
	}
}

type nativeShell struct {
	mu      sync.Mutex
	current *nativeProcess
	preview *grantPreview
}
type nativeProcess struct {
	cmd  *exec.Cmd
	out  io.WriteCloser
	send chan shellReply
	done chan struct{}
}
type shellRequest struct {
	ID     int
	Action string
	Body   json.RawMessage
}
type shellReply struct {
	ID     int
	Action string `json:",omitempty"`
	Ticket string `json:",omitempty"`
	Error  string `json:",omitempty"`
	Data   any    `json:",omitempty"`
}
type shellResponse struct {
	bytes.Buffer
	header http.Header
	code   int
}

func (s *shellResponse) Header() http.Header  { return s.header }
func (s *shellResponse) WriteHeader(code int) { s.code = code }

type grantPreview struct {
	id      string
	expires time.Time
	raw     []byte
}

// The window only needs relay names and port numbers. Keep credentials inside
// the core and commit the exact bytes reviewed, even if the file is replaced.
func (r *router) previewFile(reply shellReply, b []byte) shellReply {
	var invitation cluster.Network
	if cluster.Decode(b, &invitation) == nil && invitation.Validate() == nil {
		reply.Data = map[string]any{"Organization": invitation, "Site": invitation.ID()}
		return reply
	}
	var grant network
	if json.Unmarshal(b, &grant) == nil && grant.valid() {
		token := rand.Text()
		nodes := []map[string]any{}
		for _, n := range grant.Nodes {
			nodes = append(nodes, map[string]any{"Host": n.Host, "Control": n.Control, "Public": n.Public, "Ports": n.Ports})
		}
		r.shell.mu.Lock()
		r.shell.preview = &grantPreview{token, time.Now().Add(15 * time.Minute), b}
		r.shell.mu.Unlock()
		reply.Data = map[string]any{"Confirmation": token, "Name": grant.Name, "Schema": grant.Schema, "Nodes": nodes}
	} else if access, err := parseAccessFile(b); err == nil {
		reply.Data = access
	} else {
		reply.Error = "接入文件无效"
	}
	return reply
}

func (r *router) answer(in shellRequest) shellReply {
	reply := shellReply{ID: in.ID}
	if in.Action == "state" {
		var state struct{ Visible, Editing bool }
		if json.Unmarshal(in.Body, &state) == nil {
			r.uiVisible.Store(state.Visible)
			r.uiBusy.Store(state.Editing)
			if !state.Editing {
				r.shell.mu.Lock()
				r.shell.preview = nil
				r.shell.mu.Unlock()
			}
		}
		return reply
	}
	if in.Action == "application" {
		exe, err := os.Executable()
		if err != nil {
			reply.Error = "无法定位客户端"
			return reply
		}
		reply.Data = exe
		return reply
	}
	if in.Action == "review" {
		var body struct{ Path string }
		if json.Unmarshal(in.Body, &body) != nil || !filepath.IsAbs(body.Path) {
			reply.Error = "请选择本机文件"
			return reply
		}
		raw, e := readImport(body.Path)
		if e != nil {
			reply.Error = "无法识别文件，请使用有效的 .rcorg、.rcfrp 或 .rcroute 文件"
			return reply
		}
		return r.previewFile(reply, raw)
	}
	method, path, e := commandPath(in.Action)
	if e != nil || in.Action == "activate" || in.Action == "quit" {
		reply.Error = "无效操作"
		return reply
	}
	if in.Action == "join" {
		var body struct{ Confirmation string }
		r.shell.mu.Lock()
		grant := r.shell.preview
		r.shell.mu.Unlock()
		if json.Unmarshal(in.Body, &body) != nil || grant == nil || grant.id != body.Confirmation || !time.Now().Before(grant.expires) {
			reply.Error = "预览已过期，请重新打开接入文件"
			return reply
		}
		in.Body = grant.raw
	}
	q, e := http.NewRequest(method, localBase+path, bytes.NewReader(in.Body))
	if e != nil {
		reply.Error = "无法建立本机请求"
		return reply
	}
	q.Header.Set("Origin", localBase)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-Rcfrp", r.nonce)
	response := &shellResponse{header: http.Header{}, code: 200}
	r.status(response, q)
	switch {
	case response.code >= 400:
		reply.Error = strings.TrimSpace(response.String())
	case response.code == 204:
		if in.Action == "join" {
			r.shell.mu.Lock()
			r.shell.preview = nil
			r.shell.mu.Unlock()
		}
		return reply
	case in.Action == "open-file":
		return r.previewFile(reply, response.Bytes())
	case in.Action == "generate" || response.header.Get("Content-Type") == "application/zip":
		reply.Data = response.Bytes()
	case json.Valid(response.Bytes()):
		reply.Data = json.RawMessage(response.Bytes())
	default:
		reply.Error = "本机核心返回了无效数据"
	}
	return reply
}

func (p *nativeProcess) push(reply shellReply) bool {
	select {
	case p.send <- reply:
		return true
	case <-p.done:
		return false
	}
}
func (r *router) startShell() (*nativeProcess, error) {
	path, e := desktopPath()
	if e != nil {
		return nil, e
	}
	cmd := exec.Command(path, "-pipe")
	input, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	output, e := cmd.StdoutPipe()
	if e != nil {
		input.Close()
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		input.Close()
		output.Close()
		return nil, errors.New("无法启动桌面窗口，请检查 .NET Framework 4.8")
	}
	p := &nativeProcess{cmd: cmd, out: input, send: make(chan shellReply, 32), done: make(chan struct{})}
	go func() {
		defer input.Close()
		enc := json.NewEncoder(input)
		for {
			select {
			case <-p.done:
				return
			case msg := <-p.send:
				if enc.Encode(msg) != nil {
					return
				}
			}
		}
	}()
	go func() {
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 8192), 2<<20)
		for scanner.Scan() {
			var request shellRequest
			if json.Unmarshal(scanner.Bytes(), &request) != nil {
				break
			}
			if !p.push(r.answer(request)) {
				break
			}
		}
		output.Close()
		close(p.done)
		_ = cmd.Wait()
		r.shell.mu.Lock()
		if r.shell.current == p {
			r.shell.current = nil
			r.shell.preview = nil
			r.uiVisible.Store(false)
			r.uiBusy.Store(false)
		}
		r.shell.mu.Unlock()
	}()
	return p, nil
}

// The tray and all subsequent file associations use the same child. Paths,
// network credentials and request bodies never become shell arguments or URLs.
func (r *router) present(ticket string) {
	if r.ctx.Err() != nil {
		return
	}
	r.shell.mu.Lock()
	var err error
	if p := r.shell.current; p != nil {
		select {
		case <-p.done:
			r.shell.current = nil
		default:
		}
	}
	if r.shell.current == nil {
		r.shell.current, err = r.startShell()
	}
	p := r.shell.current
	r.shell.mu.Unlock()
	if err != nil {
		showError(err.Error())
		return
	}
	userCall("AllowSetForegroundWindow", uintptr(p.cmd.Process.Pid))
	if !p.push(shellReply{Action: "show", Ticket: ticket}) {
		showError("桌面窗口已关闭，请从托盘重新打开。")
	}
}

func showError(message string) {
	body, title := wide(message), wide("RCFRP")
	userCall("MessageBoxW", 0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
}
