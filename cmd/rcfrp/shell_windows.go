// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build windows && desktop

package main

import _ "embed"

// Compiled by scripts/desktop.ps1 before the single-file Windows build.
//
//go:embed RCFRP.Desktop.exe
var desktopBinary []byte
