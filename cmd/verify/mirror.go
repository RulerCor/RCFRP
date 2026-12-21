// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/RulerCor/RCFRP/internal/update"
)

func checkNames(r update.Release) error {
	expected := map[string]bool{}
	for _, suffix := range []string{"-Windows-x64-Setup.exe", "-Windows-x64.zip", "-Linux-amd64.tar.gz", "-Linux-arm64.tar.gz", "-source.zip"} {
		expected["RCFRP-"+r.Tag+suffix] = true
	}
	for _, a := range r.Assets {
		digest, err := hex.DecodeString(a.SHA256)
		if !expected[a.Name] || !filepath.IsLocal(a.Name) || filepath.Base(a.Name) != a.Name ||
			err != nil || len(digest) != sha256.Size || a.Bytes < 1 || a.Bytes > 96<<20 {
			return errors.New("unexpected, duplicate or invalid release asset")
		}
		delete(expected, a.Name)
	}
	if len(expected) != 0 {
		return errors.New("incomplete release")
	}
	return nil
}

func checkPackage(a update.Asset, data []byte) error {
	r := update.Release{Asset: a}
	if err := r.Verify(data); err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(a.Name, "-Windows-x64.zip"):
		_, err := r.Extract(data, "RCFRP.exe")
		return err
	case strings.HasSuffix(a.Name, ".tar.gz"):
		for _, program := range []string{"rcfrp", "rcfrps"} {
			if _, err := r.Extract(data, program); err != nil {
				return err
			}
		}
	}
	return nil
}

func download(ctx context.Context, feed update.Feed, r update.Release) ([]byte, error) {
	start := time.Now()
	next := int64(0)
	fmt.Println("Downloading", r.Asset.Name, r.Asset.Bytes, "bytes")
	b, err := feed.DownloadProgress(ctx, r, func(n int64) {
		percent := n * 100 / r.Asset.Bytes
		if percent >= next {
			fmt.Printf("%3d%%  %v\n", percent, time.Since(start).Round(time.Second))
			next = (percent/10 + 1) * 10
		}
	})
	if err != nil {
		return nil, fmt.Errorf("%s after %v: %w", r.Asset.Name, time.Since(start).Round(time.Second), err)
	}
	return b, nil
}

// Never change the active channel. Publish the candidate under a new name
// only when the original signatures, hashes and required programs all match.
func mirror(ctx context.Context, feed update.Feed, release update.Release, target, localDir string) error {
	r, err := feed.Parse(release.Raw, release.Sig, "stable", "windows", "amd64")
	if err != nil {
		return err
	}
	if err = checkNames(r); err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	if _, err = os.Lstat(target); !os.IsNotExist(err) {
		return errors.New("choose a new mirror directory")
	}
	parent := filepath.Dir(target)
	if err = os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".rcfrp-mirror-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	write := func(name string, data []byte) error { return os.WriteFile(filepath.Join(tmp, name), data, 0644) }
	for _, a := range r.Assets {
		if err = ctx.Err(); err != nil {
			return err
		}
		var data []byte
		if localDir != "" {
			data, err = update.Read(filepath.Join(localDir, a.Name), a.Bytes)
		} else {
			release.Manifest = r.Manifest
			release.Asset = a
			data, err = download(ctx, feed, release)
		}
		if err != nil {
			return err
		}
		if err = checkPackage(a, data); err != nil {
			return fmt.Errorf("%s: %w", a.Name, err)
		}
		if err = write(a.Name, data); err != nil {
			return err
		}
		fmt.Println("Verified", a.Name)
	}
	if err = write("manifest.json.sig", r.Sig); err != nil {
		return err
	}
	if err = write("manifest.json", r.Raw); err != nil {
		return err
	}
	if err = os.Chmod(tmp, 0755); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
