// SPDX-License-Identifier: Apache-2.0
package main

import "os/exec"

func openPanel() {
	_ = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "http://127.0.0.1:17890/").Run()
}
