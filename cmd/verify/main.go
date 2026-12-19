// SPDX-License-Identifier: Apache-2.0
// Verify the signed release and every distributed package before publication.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: verify <release-directory> | --online")
	}
	feed := update.Official()
	if os.Args[1] == "--online" {
		release, err := feed.Check(context.Background(), update.Default())
		must(err)
		if release.Version != rcfrp.Version {
			log.Fatal("latest release differs from this source")
		}
		_, err = feed.Download(context.Background(), release)
		must(err)
		fmt.Printf("Verified official update %s %s\n", release.Tag, release.Asset.Name)
		return
	}
	dir := os.Args[1]
	read := func(name string, limit int64) []byte {
		b, e := update.Read(filepath.Join(dir, name), limit)
		must(e)
		return b
	}
	raw, sig := read("manifest.json", 512<<10), read("manifest.json.sig", 256)
	release, e := feed.Parse(raw, sig, "stable", "windows", "amd64")
	must(e)
	if release.Version != rcfrp.Version {
		log.Fatal("unexpected version")
	}
	prefix := "RCFRP-" + release.Tag
	expected := map[string]bool{}
	for _, suffix := range []string{"-Windows-x64-Setup.exe", "-Windows-x64.zip", "-Linux-amd64.tar.gz", "-Linux-arm64.tar.gz", "-source.zip"} {
		expected[prefix+suffix] = true
	}
	for _, a := range release.Assets {
		if !expected[a.Name] {
			log.Fatal("unexpected or duplicate asset")
		}
		delete(expected, a.Name)
		data := read(a.Name, 96<<20)
		r := update.Release{Asset: a}
		must(r.Verify(data))
		if strings.HasSuffix(a.Name, "-Windows-x64.zip") {
			_, e = r.Extract(data, "RCFRP.exe")
			must(e)
		}
		if strings.HasSuffix(a.Name, ".tar.gz") {
			for _, program := range []string{"rcfrp", "rcfrps"} {
				_, e = r.Extract(data, program)
				must(e)
			}
		}
		fmt.Printf("Verified %s\n", a.Name)
	}
	if len(expected) > 0 {
		log.Fatal("missing package")
	}
	fmt.Printf("RCFRP %s manifest signature and packages verified\n", release.Tag)
}
