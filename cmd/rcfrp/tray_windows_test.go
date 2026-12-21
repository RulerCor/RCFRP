// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsTray(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && (unsafe.Sizeof(winClass{}) != 80 || unsafe.Sizeof(winNotice{}) != 976 || unsafe.Sizeof(winMessage{}) != 48) {
		t.Fatal("unexpected Win64 structure alignment")
	}
	icon := loadBrand()
	if icon == 0 {
		t.Fatal("could not load tray icon")
	}
	userCall("DestroyIcon", icon)
	r := setupLibrary(t)
	version, items := r.shortcuts()
	if len(items) != 1 || items[0].Address != "rcfrp.127-0-0-1.sslip.io:28001" {
		t.Fatal("copy address")
	}
	check(t, r.toggleShortcut(version, items[0]))
	if r.toggleShortcut(version, items[0]) == nil {
		t.Fatal("stale tray click")
	}
	if os.Getenv("RCFRP_TEST_TRAY") != "1" {
		return
	}
	_, cancel := context.WithCancel(t.Context())
	defer cancel()
	win := trayWindow{router: r, cancel: cancel}
	started, done := make(chan uintptr, 1), make(chan struct{})
	go func() { defer close(done); win.loop(started) }()
	select {
	case hwnd := <-started:
		if hwnd == 0 {
			t.Fatal("Shell_NotifyIconW registration failed")
		}
		userCall("PostMessageW", hwnd, 0x10, 0, 0)
	case <-time.After(8 * time.Second):
		t.Fatal("registration timeout")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("tray cleanup timeout")
	}
}
