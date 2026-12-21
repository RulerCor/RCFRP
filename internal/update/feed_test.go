// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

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
	"runtime"
	"strings"
	"testing"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func packet(t *testing.T, platform, arch, tag string) (Asset, []byte, string) {
	t.Helper()
	var dst bytes.Buffer
	exe := "rcfrp"
	data := []byte("new program")
	name := "RCFRP-" + tag
	if platform == "windows" {
		exe = "RCFRP.exe"
		name += "-Windows-x64.zip"
		w := zip.NewWriter(&dst)
		file, e := w.Create(exe)
		must(t, e)
		_, e = file.Write(data)
		must(t, e)
		must(t, w.Close())
	} else {
		name += "-Linux-" + arch + ".tar.gz"
		z := gzip.NewWriter(&dst)
		w := tar.NewWriter(z)
		must(t, w.WriteHeader(&tar.Header{Name: exe, Mode: 0700, Size: int64(len(data))}))
		_, e := w.Write(data)
		must(t, e)
		must(t, w.Close())
		must(t, z.Close())
	}
	return Asset{Name: name, Bytes: int64(dst.Len()), SHA256: fmt.Sprintf("%x", sha256.Sum256(dst.Bytes()))}, dst.Bytes(), exe
}

func signed(t *testing.T, priv ed25519.PrivateKey, v Manifest) ([]byte, []byte) {
	raw, e := json.Marshal(v)
	must(t, e)
	return raw, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw)))
}
func fixture(a Asset) Manifest {
	return Manifest{Schema: 1, ProfileSchema: 1, NetworkSchema: 1, Protocol: 1, Product: "RCFRP", Tag: "v2.1.0", Version: "2.1.0", Notes: "Example", Assets: []Asset{a}}
}

func TestPolicyMustSelectMode(t *testing.T) {
	name := filepath.Join(t.TempDir(), "settings.json")
	p, e := LoadPolicy(name)
	must(t, e)
	if p != Default() {
		t.Fatal("wrong first-run policy")
	}
	for _, raw := range []string{"null", "{}", `{"Channel":"preview"}`, `{"Mode":"other"}`} {
		must(t, os.WriteFile(name, []byte(raw), 0600))
		if _, e := LoadPolicy(name); e == nil {
			t.Fatal("incomplete or invalid policy accepted")
		}
	}
	must(t, os.WriteFile(name, []byte(`{"Mode":"notify"}`), 0600))
	p, e = LoadPolicy(name)
	must(t, e)
	if p.Mode != "notify" || p.Channel != "stable" {
		t.Fatal("unexpected policy")
	}
}

func TestVerification(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	must(t, e)
	feed := Feed{Key: pub}
	for _, platform := range []string{"windows", "linux"} {
		a, b, exe := packet(t, platform, "amd64", "v2.1.0")
		m := fixture(a)
		raw, sig := signed(t, priv, m)
		r, e := feed.Parse(raw, sig, "stable", platform, "amd64")
		must(t, e)
		if !r.Newer("2.0.9") || r.Newer("2.1.0") || r.Newer("2.2.0") || r.Newer("invalid") {
			t.Fatal("downgrade")
		}
		if _, e = feed.Parse(append(raw, ' '), sig, "stable", platform, "amd64"); e == nil {
			t.Fatal("tamper")
		}
		if _, e = Official().Parse(raw, sig, "stable", platform, "amd64"); e == nil {
			t.Fatal("untrusted signature")
		}
		program, e := r.Extract(b, exe)
		must(t, e)
		if string(program) != "new program" {
			t.Fatal("incorrect extraction")
		}
		if _, e = r.Extract(b, "../"+exe); e == nil {
			t.Fatal("invalid archive path")
		}
		if _, e = r.Extract(b[:len(b)-1], exe); e == nil {
			t.Fatal("truncated archive")
		}
		b[1] ^= 1
		if _, e = r.Extract(b, exe); e == nil {
			t.Fatal("modified archive")
		}
		for _, mut := range []func(*Manifest){
			func(m *Manifest) { m.Schema = 5 }, func(m *Manifest) { m.Protocol = 2 }, func(m *Manifest) { m.NetworkSchema = 0 },
			func(m *Manifest) { m.Product = "Other" }, func(m *Manifest) { m.Version = "2.0.1" },
			func(m *Manifest) { m.Assets = nil }, func(m *Manifest) { m.Assets = append(m.Assets, a) },
			func(m *Manifest) { m.Assets[0].Bytes = limit + 1 }, func(m *Manifest) { m.Assets[0].SHA256 = "bad" },
		} {
			test := fixture(a)
			mut(&test)
			x, y := signed(t, priv, test)
			if _, err := feed.Parse(x, y, "stable", platform, "amd64"); err == nil {
				t.Fatalf("accepted bad manifest %s", x)
			}
		}
		m.Version = "2.1.0-rc.1"
		m.Tag = "v" + m.Version
		m.Assets[0].Name = strings.Replace(a.Name, "v2.1.0", m.Tag, 1)
		raw, sig = signed(t, priv, m)
		if _, e = feed.Parse(raw, sig, "stable", platform, "amd64"); e == nil {
			t.Fatal("preview accepted on stable")
		}
		_, e = feed.Parse(raw, sig, "preview", platform, "amd64")
		must(t, e)
	}
}

func TestHTTPSMirrorAndStaging(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	must(t, e)
	a, b, exe := packet(t, runtime.GOOS, runtime.GOARCH, "v2.1.0")
	raw, sig := signed(t, priv, fixture(a))
	files := map[string][]byte{"manifest.json": raw, "manifest.json.sig": sig, a.Name: b}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if d, ok := files[strings.TrimPrefix(q.URL.Path, "/mirror/stable/")]; ok {
			w.Write(d)
			return
		}
		http.NotFound(w, q)
	}))
	defer s.Close()
	feed := Feed{Client: s.Client(), Key: pub}
	p := Default()
	p.Source = s.URL + "/mirror/"
	rel, e := feed.Check(t.Context(), p)
	must(t, e)
	var received int64
	out, e := feed.DownloadProgress(t.Context(), rel, func(n int64) { received = n })
	must(t, e)
	if !bytes.Equal(b, out) || received != a.Bytes {
		t.Fatal("download")
	}
	dir := t.TempDir()
	for path, d := range map[string][]byte{"archive.bin": out, "manifest.json": rel.Raw, "manifest.json.sig": rel.Sig} {
		must(t, Put(filepath.Join(dir, path), d, 0600))
	}
	_, newExe, e := feed.Staged(dir, "2.0.0", "stable", exe)
	must(t, e)
	if _, _, e = feed.Staged(dir, "2.1.1", "stable", exe); e == nil {
		t.Fatal("replayed release")
	}
	must(t, os.WriteFile(filepath.Join(dir, "archive.bin"), []byte("damaged"), 0600))
	if _, _, e = feed.Staged(dir, "2.0.0", "stable", exe); e == nil {
		t.Fatal("tampering after staging")
	}
	target := filepath.Join(dir, "app")
	old := []byte("original")
	must(t, Put(target, old, 0700))
	if Replace(target, []byte("other"), newExe) == nil {
		t.Fatal("replaced unexpected target")
	}
	must(t, Replace(target, old, newExe))
	for path, want := range map[string][]byte{target: newExe, target + ".previous": old} {
		got, e := os.ReadFile(path)
		must(t, e)
		if !bytes.Equal(got, want) {
			t.Fatal("swap")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, e = feed.Check(ctx, p); e == nil {
		t.Fatal("ignored cancellation")
	}
	for _, src := range []string{"http://example.org", "file:///tmp/feed", "https://user:secret@example.org", "https://example.org?query=value", "https://example.org/#tag"} {
		p.Source = src
		if p.Validate() == nil {
			t.Fatal("source accepted", src)
		}
	}
}
