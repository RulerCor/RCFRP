// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openPanel() { openRequest("") }
func openRequest(ticket string) {
	url := "http://127.0.0.1:17890/"
	if ticketID.MatchString(ticket) {
		url += "#open=" + ticket
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		showError("请在浏览器中打开 " + url)
		return
	}
	if exec.Command(filepath.Join(sys, "rundll32.exe"), "url.dll,FileProtocolHandler", url).Run() != nil {
		showError("请在浏览器中打开 " + url)
	}
}
func showError(message string) {
	body, title := wide(message), wide("RCFRP")
	userCall("MessageBoxW", 0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
	runtime.KeepAlive(body)
	runtime.KeepAlive(title)
}
