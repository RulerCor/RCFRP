// SPDX-License-Identifier: LicenseRef-MITNC-1.0
//go:build !windows

package main

// The workspace directory is private (0700). Credentials are stored with 0600.
func protectLogin(src []byte, _ bool) ([]byte, error) { return src, nil }
