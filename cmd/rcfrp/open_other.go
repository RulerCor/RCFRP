// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build !windows

package main

import (
	"log"
	"time"
)

type nativeShell struct{}

func minecraftSettings() { showError("The server.properties helper requires Windows.") }

func (r *router) confirmExit(_ uintptr) bool { return r.quiet(time.Now(), true) }

func (r *router) present(ticket string) {
	log.Print("Run rcfrp -ctl status in this workspace. For a desktop window, use the Windows client.")
}
func showError(message string) { log.Fatal(message) }
