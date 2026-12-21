// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

// Opt-in process test. Builds an isolated client trusting a disposable mirror
// and test key. Neither the official signer nor installed clients are involved.
func TestClientBinaryUpgrade(t *testing.T) {
	if os.Getenv("RCFRP_TEST_UPDATE") != "1" {
		t.Skip("set RCFRP_TEST_UPDATE=1 and leave the local console port free")
	}
	t.Setenv("RCFRP_NO_TRAY", "1")
	listener, e := net.Listen("tcp4", "127.0.0.1:17890")
	check(t, e)
	listener.Close()
	root := t.TempDir()
	src, home := filepath.Join(root, "testsrc"), filepath.Join(root, "install")
	check(t, os.Mkdir(src, 0700))
	check(t, os.Mkdir(home, 0700))
	for _, f := range []string{"go.mod", "go.sum", "version.go", "cmd/rcfrp", "internal/update", "internal/cluster"} {
		from := filepath.Join("../..", f)
		to := filepath.Join(src, f)
		st, err := os.Stat(from)
		check(t, err)
		if st.IsDir() {
			check(t, os.MkdirAll(filepath.Dir(to), 0700))
			check(t, os.CopyFS(to, os.DirFS(from)))
		} else {
			raw, err := os.ReadFile(from)
			check(t, err)
			check(t, os.WriteFile(to, raw, 0600))
		}
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	check(t, e)
	check(t, os.WriteFile(filepath.Join(src, "internal/update/release.pub"), []byte(base64.StdEncoding.EncodeToString(pub)), 0600))
	var mu sync.Mutex
	var mirror map[string][]byte
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		data := mirror[strings.TrimPrefix(r.URL.Path, "/stable/")]
		mu.Unlock()
		if data == nil {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	hook := `package main
import("net/http";"crypto/tls";"crypto/x509";"encoding/base64";"os";"strconv")
func init(){
 root:=x509.NewCertPool()
 raw,_:=base64.StdEncoding.DecodeString("` + base64.StdEncoding.EncodeToString(server.Certificate().Raw) + `")
 cert,err:=x509.ParseCertificate(raw)
 if err!=nil{panic(err)}
 root.AddCert(cert)
 http.DefaultTransport=&http.Transport{TLSClientConfig:&tls.Config{RootCAs:root}}
 if len(os.Args)==1{os.WriteFile("fixture.pid",[]byte(strconv.Itoa(os.Getpid())),0600)}
}
`
	check(t, os.WriteFile(filepath.Join(src, "cmd/rcfrp/fixture.go"), []byte(hook), 0600))
	binary := filepath.Join(home, exeName())
	build := func(version, to string) []byte {
		check(t, os.WriteFile(filepath.Join(src, "VERSION"), []byte(version+"\n"), 0600))
		flags := "-s -w"
		if runtime.GOOS == "windows" {
			flags += " -H=windowsgui"
		}
		cmd := exec.Command("go", "build", "-tags", "noweb", "-ldflags", flags, "-o", to, "./cmd/rcfrp")
		cmd.Dir = src
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build: %v %s", err, out)
		}
		b, err := os.ReadFile(to)
		check(t, err)
		return b
	}
	original := build(rcfrp.Version, binary)
	upgrade := build("99.0.0", filepath.Join(root, "candidate"))
	publish := func(version string, exe []byte) {
		var archive bytes.Buffer
		name := "RCFRP-v" + version
		if runtime.GOOS == "windows" {
			name += "-Windows-x64.zip"
			z := zip.NewWriter(&archive)
			f, err := z.Create(exeName())
			check(t, err)
			_, err = f.Write(exe)
			check(t, err)
			check(t, z.Close())
		} else {
			name += "-Linux-" + runtime.GOARCH + ".tar.gz"
			z := gzip.NewWriter(&archive)
			w := tar.NewWriter(z)
			check(t, w.WriteHeader(&tar.Header{Name: exeName(), Size: int64(len(exe)), Mode: 0700}))
			_, err := w.Write(exe)
			check(t, err)
			check(t, w.Close())
			check(t, z.Close())
		}
		manifest := update.Manifest{Schema: 1, ProfileSchema: 1, NetworkSchema: 1, Protocol: 1, Tag: "v" + version, Version: version, Product: "RCFRP", Assets: []update.Asset{{Name: name, Bytes: int64(archive.Len()), SHA256: fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))}}}
		data, err := json.Marshal(manifest)
		check(t, err)
		sig := ed25519.Sign(priv, data)
		mu.Lock()
		mirror = map[string][]byte{"manifest.json": data, "manifest.json.sig": []byte(base64.StdEncoding.EncodeToString(sig)), name: archive.Bytes()}
		mu.Unlock()
	}
	publish("99.0.0", upgrade)
	policy, e := json.Marshal(update.Policy{Mode: "auto", Channel: "stable", Source: server.URL})
	check(t, e)
	check(t, os.WriteFile(filepath.Join(home, policyPath), policy, 0600))
	lib := &router{}
	check(t, lib.openLibrary(filepath.Join(home, "rcfrp-library.json"), []profile{{ID: "demo", Name: "keep me", Mode: "tcp", Port: 8080, Edges: []string{"127.0.0.1:28000"}}}))
	snapshot, e := os.ReadFile(lib.path)
	check(t, e)
	agent := exec.Command(binary)
	agent.Dir = home
	check(t, agent.Start())
	exited := make(chan error, 1)
	go func() { exited <- agent.Wait() }()
	defer func() {
		if raw, e := os.ReadFile(filepath.Join(home, "fixture.pid")); e == nil {
			if pid, err := strconv.Atoi(string(raw)); err == nil && pid > 1 {
				if proc, err := os.FindProcess(pid); err == nil {
					proc.Kill()
					proc.Release()
				}
			}
		}
		time.Sleep(400 * time.Millisecond)
	}()
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	var status struct {
		Nonce, Version string
		Update         updateStatus
	}
	poll := func() bool {
		req, err := http.NewRequest("GET", healthEndpoint, nil)
		if err != nil {
			return false
		}
		req.Header.Set("X-Rcfrp", sessionToken(home))
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		defer res.Body.Close()
		status.Nonce = ""
		return json.NewDecoder(res.Body).Decode(&status) == nil && status.Nonce != ""
	}
	command := func(action string) {
		body, _ := json.Marshal(updateCommand{Action: action})
		req, err := http.NewRequest("POST", "http://127.0.0.1:17890/update", bytes.NewReader(body))
		check(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://127.0.0.1:17890")
		req.Header.Set("X-Rcfrp", status.Nonce)
		res, err := client.Do(req)
		check(t, err)
		defer res.Body.Close()
		if res.StatusCode != 204 {
			b, _ := io.ReadAll(res.Body)
			t.Fatalf("%d %s", res.StatusCode, b)
		}
	}
	wait(t, poll)
	if status.Version != rcfrp.Version {
		t.Fatal("wrong fixture version")
	}
	for i, version := range []string{"99.0.0", "99.0.1"} {
		if i == 1 {
			publish(version, []byte("invalid test executable"))
		}
		command("check")
		wait(t, func() bool {
			if !poll() {
				return false
			}
			if status.Update.Phase == "failed" {
				t.Fatal(status.Update.Error)
			}
			return status.Update.Phase == "waiting" && status.Update.Latest == version
		})
		oldNonce := status.Nonce
		command("install")
		wait(t, func() bool {
			if !poll() || oldNonce == status.Nonce || status.Version != "99.0.0" {
				return false
			}
			var result updateResult
			raw, err := os.ReadFile(filepath.Join(home, resultPath))
			return err == nil && json.Unmarshal(raw, &result) == nil && result.Version == version && result.Success == (i == 0)
		})
		actual, err := os.ReadFile(binary)
		check(t, err)
		if !bytes.Equal(actual, upgrade) {
			t.Fatal("wrong running binary after update")
		}
		actual, err = os.ReadFile(lib.path)
		check(t, err)
		if !bytes.Equal(actual, snapshot) {
			t.Fatal("settings changed")
		}
		previous, err := os.ReadFile(binary + ".previous")
		check(t, err)
		if i == 0 && !bytes.Equal(previous, original) {
			t.Fatal("original backup missing")
		}
		if i == 0 {
			t.Log("verified signed installation and restart")
		} else {
			t.Log("verified automatic rollback after invalid executable")
		}
	}
	select {
	case err := <-exited:
		check(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("previous client still running")
	}
	command("check")
	wait(t, func() bool { return poll() && status.Update.Phase == "skipped" })
}
