// SPDX-License-Identifier: Apache-2.0
//go:build !windows

package main

import "log"

func openRequest(ticket string) { log.Print("http://127.0.0.1:17890/#open=" + ticket) }
func showError(message string)  { log.Fatal(message) }
