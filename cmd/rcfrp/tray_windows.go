// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	_ "embed"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	kernel32      = windows.NewLazySystemDLL("kernel32.dll")
	notifyIcon    = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	defWindowProc = user32.NewProc("DefWindowProcW")
)

type winClass struct {
	size, style                        uint32
	callback                           uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menu, class                        *uint16
	smallIcon                          uintptr
}
type winPoint struct{ x, y int32 }
type winMessage struct {
	hwnd           uintptr
	msg            uint32
	wParam, lParam uintptr
	timestamp      uint32
	point          winPoint
	private        uint32
}
type winNotice struct {
	size               uint32
	hwnd               uintptr
	id, flags, message uint32
	icon               uintptr
	tip                [128]uint16
	state, stateMask   uint32
	info               [256]uint16
	timeout            uint32
	title              [64]uint16
	infoFlags          uint32
	guid               windows.GUID
	balloon            uintptr
}

func wide(s string) *uint16 {
	v, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return v
}
func wideCopy(dst []uint16, s string) {
	clear(dst)
	text, _ := windows.UTF16FromString(strings.ReplaceAll(s, "\x00", ""))
	copy(dst[:len(dst)-1], text)
}

//go:uintptrescapes
func userCall(name string, args ...uintptr) uintptr {
	res, _, _ := user32.NewProc(name).Call(args...)
	return res
}

//go:uintptrescapes
func kernelCall(name string, args ...uintptr) uintptr {
	res, _, _ := kernel32.NewProc(name).Call(args...)
	return res
}

//go:embed icon.ico
var brand []byte

func loadBrand() uintptr {
	raw := brand
	if len(raw) < 22 {
		return 0
	}
	get := binary.LittleEndian
	for i := 0; i < int(get.Uint16(raw[4:])); i++ {
		start := 6 + i*16
		if start+16 > len(raw) {
			break
		}
		item := raw[start:]
		if item[0] != 32 {
			continue
		}
		off, size := int(get.Uint32(item[12:])), int(get.Uint32(item[8:]))
		if size < 1 || off+size > len(raw) {
			return 0
		}
		icon := userCall("CreateIconFromResourceEx", uintptr(unsafe.Pointer(&raw[off])), uintptr(size), 1, 0x30000, 32, 32, 0)
		runtime.KeepAlive(raw)
		return icon
	}
	return 0
}
func copyAddress(hwnd uintptr, s string) bool {
	text, e := windows.UTF16FromString(s)
	if e != nil || userCall("OpenClipboard", hwnd) == 0 {
		return false
	}
	defer userCall("CloseClipboard")
	mem := kernelCall("GlobalAlloc", 2, uintptr(len(text)*2))
	if mem == 0 {
		return false
	}
	dst, _, _ := kernel32.NewProc("GlobalLock").Call(mem)
	if dst == 0 {
		kernelCall("GlobalFree", mem)
		return false
	}
	// RtlMoveMemory keeps the OS-owned destination out of Go's pointer graph.
	kernelCall("RtlMoveMemory", dst, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2))
	runtime.KeepAlive(text)
	kernelCall("GlobalUnlock", mem)
	if userCall("EmptyClipboard") == 0 || userCall("SetClipboardData", 13, mem) == 0 {
		kernelCall("GlobalFree", mem)
		return false
	}
	return true
}

const trayEvent = 0x8001

type trayWindow struct {
	hwnd, icon, taskbarCreated uintptr
	router                     *router
	cancel                     context.CancelFunc
	last                       map[string]bool
}

func (t *trayWindow) notify(op uintptr, title, detail string) bool {
	d := winNotice{hwnd: t.hwnd, id: 1, flags: 1 | 2 | 4, message: trayEvent, icon: t.icon}
	d.size = uint32(unsafe.Sizeof(d))
	wideCopy(d.tip[:], "RCFRP · 单击打开主窗口，右击管理隧道")
	if title != "" {
		d.flags |= 16
		d.infoFlags = 1
		wideCopy(d.title[:], title)
		wideCopy(d.info[:], detail)
	}
	ok, _, _ := notifyIcon.Call(op, uintptr(unsafe.Pointer(&d)))
	runtime.KeepAlive(&d)
	return ok != 0
}
func (t *trayWindow) refresh() {
	_, items := t.router.shortcuts()
	ready := map[string]bool{}
	var changed []shortcut
	for _, item := range items {
		ready[item.ID] = item.Address != ""
		if ready[item.ID] && t.last != nil && !t.last[item.ID] {
			changed = append(changed, item)
		}
	}
	t.last = ready
	if len(changed) == 1 {
		t.notify(1, "入口已注册 · "+strings.ReplaceAll(changed[0].Label, "&&", "&"), changed[0].Address)
	} else if len(changed) > 1 {
		t.notify(1, "RCFRP", fmt.Sprintf("%d 条隧道已注册。右击托盘图标可复制地址。", len(changed)))
	}
}
func (r *router) confirmExit(hwnd uintptr) bool {
	if r.quiet(time.Now(), true) {
		return true
	}
	message, title := wide("有活动会话、未完成的编辑或正在进行的任务。退出将中断当前连接并丢弃未保存的内容，是否退出？"), wide("RCFRP")
	result := userCall("MessageBoxW", hwnd, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x124)
	runtime.KeepAlive(message)
	runtime.KeepAlive(title)
	return result == 6
}

func (t *trayWindow) popup() {
	version, items := t.router.shortcuts()
	menu := userCall("CreatePopupMenu")
	if menu == 0 {
		return
	}
	defer userCall("DestroyMenu", menu)
	appendItem := func(id, flags uintptr, title string) {
		s := wide(title)
		userCall("AppendMenuW", menu, flags, id, uintptr(unsafe.Pointer(s)))
		runtime.KeepAlive(s)
	}
	appendItem(1, 0, "打开 RCFRP")
	appendItem(0, 0x800, "")
	if len(items) == 0 {
		appendItem(0, 1, "在主窗口中加入网络或新建隧道")
	}
	for i, row := range items {
		if i >= 12 {
			appendItem(1, 0, "在主窗口中查看全部隧道…")
			break
		}
		text := "启用　" + row.Label
		flags := uintptr(0)
		if row.Enabled {
			text = "暂停　" + row.Label
			flags = 8
		}
		appendItem(uintptr(100+i), flags, text)
		if row.Address != "" {
			appendItem(uintptr(200+i), 0, "　复制　"+row.Address)
		}
	}
	appendItem(0, 0x800, "")
	appendItem(2, 0, "退出客户端")
	var p winPoint
	userCall("GetCursorPos", uintptr(unsafe.Pointer(&p)))
	userCall("SetForegroundWindow", t.hwnd)
	id := int(userCall("TrackPopupMenuEx", menu, 0x102, uintptr(p.x), uintptr(p.y), t.hwnd, 0))
	userCall("PostMessageW", t.hwnd, 0, 0, 0)
	switch {
	case id == 1:
		go t.router.present("")
	case id == 2:
		if t.router.confirmExit(t.hwnd) {
			t.cancel()
		}
	case id >= 100 && id < 100+len(items):
		item := items[id-100]
		if err := t.router.toggleShortcut(version, item); err != nil {
			t.notify(1, "无法切换隧道", err.Error())
		} else if item.Enabled {
			t.last[item.ID] = false
			t.notify(1, "已暂停隧道", item.Label)
		} else {
			t.notify(1, "正在注册入口", item.Label)
		}
	case id >= 200 && id < 200+len(items):
		address := items[id-200].Address
		if copyAddress(t.hwnd, address) {
			t.notify(1, "已复制地址", address)
		} else {
			t.notify(1, "剪贴板暂不可用", address)
		}
	}
}

func (t *trayWindow) windowProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case trayEvent:
		switch l {
		case 0x202, 0x405:
			go t.router.present("")
		case 0x205, 0x7b:
			t.popup()
		}
		return 0
	case 0x113:
		t.refresh()
		return 0
	case 0x10:
		userCall("DestroyWindow", hwnd)
		return 0
	case 2:
		t.notify(2, "", "")
		userCall("PostQuitMessage", 0)
		return 0
	}
	if t.taskbarCreated != 0 && uintptr(msg) == t.taskbarCreated {
		t.notify(0, "", "")
		return 0
	}
	res, _, _ := defWindowProc.Call(hwnd, uintptr(msg), w, l)
	return res
}

func (t *trayWindow) loop(started chan<- uintptr) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name := wide("RCFRP.NotificationArea")
	defer runtime.KeepAlive(name)
	instance := kernelCall("GetModuleHandleW", 0)
	class := winClass{instance: instance, callback: windows.NewCallback(t.windowProc), class: name}
	class.size = uint32(unsafe.Sizeof(class))
	if userCall("RegisterClassExW", uintptr(unsafe.Pointer(&class))) == 0 {
		started <- 0
		return
	}
	defer userCall("UnregisterClassW", uintptr(unsafe.Pointer(name)), instance)
	t.hwnd = userCall("CreateWindowExW", 0x80, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if t.hwnd == 0 {
		started <- 0
		return
	}
	taskbar := wide("TaskbarCreated")
	t.taskbarCreated = userCall("RegisterWindowMessageW", uintptr(unsafe.Pointer(taskbar)))
	runtime.KeepAlive(taskbar)
	t.icon = loadBrand()
	if t.icon != 0 {
		defer userCall("DestroyIcon", t.icon)
	}
	if !t.notify(0, "", "") {
		userCall("DestroyWindow", t.hwnd)
		started <- 0
		return
	}
	t.refresh()
	userCall("SetTimer", t.hwnd, 1, 1800, 0)
	started <- t.hwnd
	var message winMessage
	for int32(userCall("GetMessageW", uintptr(unsafe.Pointer(&message)), 0, 0, 0)) > 0 {
		userCall("TranslateMessage", uintptr(unsafe.Pointer(&message)))
		userCall("DispatchMessageW", uintptr(unsafe.Pointer(&message)))
	}
}

func (r *router) desktop(cancel context.CancelFunc) func() {
	// Setup and uninstall leave active sessions alone. Do not acquire this
	// mutex for offline provisioning, secondary file opens or the updater.
	h, _ := windows.CreateMutex(nil, false, wide("RCFRP.Client.LocalConsole"))
	release := func() {
		if h != 0 {
			windows.CloseHandle(h)
		}
	}
	if os.Getenv("RCFRP_NO_TRAY") == "1" {
		return release
	}
	started, done := make(chan uintptr, 1), make(chan struct{})
	tray := trayWindow{router: r, cancel: cancel}
	go func() { defer close(done); tray.loop(started) }()
	return func() {
		defer release()
		select {
		case hwnd := <-started:
			if hwnd == 0 {
				log.Print("notification area unavailable")
				return
			}
			userCall("PostMessageW", hwnd, 0x10, 0, 0)
		case <-time.After(time.Second):
			return
		}
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}
