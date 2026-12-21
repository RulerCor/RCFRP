// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Put uses a temporary file beside its destination. Never leave a half-written
// executable under the live name, including when a drive runs out of space.
func Put(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".save-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	until := time.Now().Add(12 * time.Second)
	for {
		err = os.Rename(f.Name(), path)
		if runtime.GOOS != "windows" || !errors.Is(err, os.ErrPermission) || time.Now().After(until) {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}
}
func Read(path string, maxBytes int64) ([]byte, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > maxBytes {
		return nil, errors.New("unexpected file type or size")
	}
	file, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer file.Close()
	b, e := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) != st.Size() {
		return nil, errors.New("file changed during read")
	}
	return b, nil
}

func (f Feed) Staged(dir, current, channel, program string) (Release, []byte, error) {
	var empty Release
	raw, e := Read(filepath.Join(dir, "manifest.json"), 512<<10)
	if e != nil {
		return empty, nil, e
	}
	sig, e := Read(filepath.Join(dir, "manifest.json.sig"), 256)
	if e != nil {
		return empty, nil, e
	}
	r, e := f.Parse(raw, sig, channel, runtime.GOOS, runtime.GOARCH)
	if e != nil {
		return empty, nil, e
	}
	if !r.Newer(current) {
		return empty, nil, errors.New("refusing to reinstall or downgrade")
	}
	b, e := Read(filepath.Join(dir, "archive.bin"), r.Asset.Bytes)
	if e != nil {
		return empty, nil, e
	}
	exe, e := r.Extract(b, program)
	return r, exe, e
}

func Replace(target string, expected, newBinary []byte) error {
	existing, e := Read(target, limit)
	if e != nil {
		return e
	}
	if !bytes.Equal(existing, expected) || len(expected) == 0 || len(newBinary) == 0 {
		return errors.New("running version changed or binary empty")
	}
	if e = Put(target+".previous", existing, 0700); e != nil {
		return fmt.Errorf("backup: %w", e)
	}
	return Put(target, newBinary, 0700)
}
