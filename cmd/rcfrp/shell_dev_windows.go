// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build windows && !desktop

package main

// Headless Go tests and command-line builds do not need the WPF compiler.
var desktopBinary []byte
