// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestNetworkArchiveWindowsSharing(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "live"), filepath.Join(dir, "retired")
	check(t, os.Mkdir(from, 0700))
	check(t, os.WriteFile(filepath.Join(from, "example"), []byte("keep"), 0600))
	name, e := windows.UTF16PtrFromString(from)
	check(t, e)
	h, e := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	check(t, e)
	if err := os.Rename(from, to); err == nil {
		windows.CloseHandle(h)
		t.Fatal("expected a simulated sharing violation")
	}
	released := make(chan error, 1)
	time.AfterFunc(120*time.Millisecond, func() { released <- windows.CloseHandle(h) })
	err := moveNetworkDir(from, to)
	check(t, <-released)
	check(t, err)
	check(t, os.Mkdir(from, 0700))
	if !errors.Is(moveNetworkDir(to, from), os.ErrExist) {
		t.Fatal("would overwrite an existing network")
	}
	content, e := os.ReadFile(filepath.Join(to, "example"))
	check(t, e)
	if string(content) != "keep" {
		t.Fatal("changed the original data")
	}
}
