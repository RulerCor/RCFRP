// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RulerCor/RCFRP/internal/update"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testDistribution(t *testing.T) (update.Feed, update.Release, map[string][]byte) {
	t.Helper()
	var win, linux bytes.Buffer
	z := zip.NewWriter(&win)
	w, e := z.Create("RCFRP.exe")
	requireOK(t, e)
	_, e = w.Write([]byte("Windows agent"))
	requireOK(t, e)
	requireOK(t, z.Close())
	gz := gzip.NewWriter(&linux)
	tarball := tar.NewWriter(gz)
	for _, program := range []string{"rcfrp", "rcfrps"} {
		requireOK(t, tarball.WriteHeader(&tar.Header{Name: program, Size: 4, Mode: 0755}))
		_, e = tarball.Write([]byte("test"))
		requireOK(t, e)
	}
	requireOK(t, tarball.Close())
	requireOK(t, gz.Close())
	files := map[string][]byte{}
	m := update.Manifest{Schema: 1, NetworkSchema: 1, ProfileSchema: 1, Protocol: 1, Product: "RCFRP", Version: "2.0.0", Tag: "v2.0.0"}
	for _, suffix := range []string{"Windows-x64.zip", "Linux-amd64.tar.gz", "Linux-arm64.tar.gz", "source.zip", "Windows-x64-Setup.exe"} {
		name := "RCFRP-" + m.Tag + "-" + suffix
		b := []byte("signed contents")
		if strings.HasPrefix(suffix, "Linux") {
			b = linux.Bytes()
		} else if suffix == "Windows-x64.zip" {
			b = win.Bytes()
		}
		files[name] = b
		m.Assets = append(m.Assets, update.Asset{Name: name, Bytes: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))})
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	requireOK(t, e)
	raw, e := json.Marshal(m)
	requireOK(t, e)
	sig := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, raw)))
	files["manifest.json"] = raw
	files["manifest.json.sig"] = sig
	return update.Feed{Key: pub}, update.Release{Manifest: m, Raw: raw, Sig: sig}, files
}

func TestPrepareOfflineAndHTTPSMirrors(t *testing.T) {
	f, r, files := testDistribution(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if b, ok := files[strings.TrimPrefix(q.URL.Path, "/stable/")]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, q)
	}))
	defer server.Close()
	f.Client = server.Client()
	p := update.Default()
	p.Source = server.URL
	fromServer, e := f.Check(t.Context(), p)
	requireOK(t, e)
	root := t.TempDir()
	direct := filepath.Join(root, "rcfrp", "stable")
	requireOK(t, mirror(t.Context(), f, fromServer, direct, ""))
	sibling := filepath.Join(root, "from-disk")
	requireOK(t, mirror(t.Context(), f, r, sibling, direct))
	if mirror(t.Context(), f, r, sibling, direct) == nil {
		t.Fatal("replaced existing directory")
	}
	for _, dir := range []string{direct, sibling} {
		items, e := os.ReadDir(dir)
		requireOK(t, e)
		if len(items) != len(files) {
			t.Fatal("unexpected files")
		}
		for name, want := range files {
			b, e := os.ReadFile(filepath.Join(dir, name))
			requireOK(t, e)
			if !bytes.Equal(b, want) {
				t.Fatal("copy mismatch", name)
			}
		}
	}
}

func TestMirrorRejectsUnverifiedOutput(t *testing.T) {
	f, r, files := testDistribution(t)
	root := t.TempDir()
	input := t.TempDir()
	target := filepath.Join(root, "stable")
	for name, b := range files {
		requireOK(t, os.WriteFile(filepath.Join(input, name), b, 0600))
	}
	broken := r
	broken.Raw = append(bytes.Clone(r.Raw), ' ')
	if mirror(t.Context(), f, broken, target, input) == nil {
		t.Fatal("accepted modified manifest")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if mirror(ctx, f, r, target, input) == nil {
		t.Fatal("ignored cancellation")
	}
	requireOK(t, os.WriteFile(filepath.Join(input, r.Assets[len(r.Assets)-1].Name), []byte("damaged"), 0600))
	if mirror(t.Context(), f, r, target, input) == nil {
		t.Fatal("accepted modified file")
	}
	entries, e := os.ReadDir(root)
	requireOK(t, e)
	if len(entries) != 0 {
		t.Fatal("left partial staging directory or published invalid files")
	}
	for _, bad := range []string{"../file", "missing", r.Assets[1].Name} {
		r.Assets[0].Name = bad
		if checkNames(r) == nil {
			t.Fatal("accepted unsafe or duplicate name", bad)
		}
	}
	r.Assets = r.Assets[1:]
	if checkNames(r) == nil {
		t.Fatal("incomplete package list")
	}
	a := r.Assets[0]
	b := []byte("no programs")
	a.Bytes = int64(len(b))
	a.SHA256 = fmt.Sprintf("%x", sha256.Sum256(b))
	if checkPackage(a, b) == nil {
		t.Fatal("accepted missing agent and relay")
	}
}
