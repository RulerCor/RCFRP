// SPDX-License-Identifier: Apache-2.0
//go:build windows && desktop

package main

import _ "embed"

// Compiled by scripts/desktop.ps1 before the single-file Windows build.
//
//go:embed RCFRP.Desktop.exe
var desktopBinary []byte
