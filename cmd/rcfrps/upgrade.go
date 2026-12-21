// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/RulerCor/RCFRP/internal/update"
)

var errInUse = errors.New("relay is active or has not been idle for 90 seconds")

type installation struct {
	dir     string
	status  func() (relayStatus, error)
	verify  func(string, string) error
	restart func(relayStatus, string) error
}

// The service may read these binaries but only the administrator may write to
// the installation directory. Configuration, TLS keys and policy stay in place.
func (i installation) apply(current, next string, program []byte) error {
	path := filepath.Join(i.dir, "rcfrps")
	candidate := path + ".candidate"
	old, e := update.Read(path, 96<<20)
	if e != nil {
		return e
	}
	if e = update.Put(candidate, program, 0755); e != nil {
		return e
	}
	defer os.Remove(candidate)
	if e = i.verify(candidate, next); e != nil {
		return fmt.Errorf("candidate verification: %w", e)
	}
	if e = update.Put(path+".previous", old, 0700); e != nil {
		return e
	}
	before, e := i.status()
	if e != nil {
		return e
	}
	if before.Version != current || before.PID < 2 {
		return errors.New("running relay and installed version differ")
	}
	if !before.idle() {
		return errInUse
	}
	if e = os.Rename(candidate, path); e != nil {
		return e
	}
	if e = i.restart(before, next); e != nil {
		if restoreErr := update.Put(path, old, 0755); restoreErr != nil {
			return fmt.Errorf("could not restore previous executable: %w", restoreErr)
		}
		if restoreErr := i.restart(before, current); restoreErr != nil {
			return fmt.Errorf("restored previous binary but health check failed: %w", restoreErr)
		}
		return fmt.Errorf("rolled back to %s after failed health check: %w", current, e)
	}
	return nil
}
