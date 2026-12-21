// SPDX-License-Identifier: LicenseRef-MITNC-1.0
// Verify the signed release and every distributed package before publication.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	rcfrp "github.com/RulerCor/RCFRP"
	"github.com/RulerCor/RCFRP/internal/update"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	feed := update.Official()
	if len(os.Args) == 3 && os.Args[1] == "--mirror" {
		release, err := feed.Check(context.Background(), update.Default())
		must(err)
		must(mirror(context.Background(), feed, release, os.Args[2], ""))
		fmt.Printf("Verified %s and prepared a complete stable mirror in %s\n", release.Tag, os.Args[2])
		return
	}
	if len(os.Args) == 4 && os.Args[1] == "--mirror-from" {
		dir := os.Args[2]
		raw, err := update.Read(filepath.Join(dir, "manifest.json"), 512<<10)
		must(err)
		sig, err := update.Read(filepath.Join(dir, "manifest.json.sig"), 256)
		must(err)
		must(mirror(context.Background(), feed, update.Release{Raw: raw, Sig: sig}, os.Args[3], dir))
		fmt.Printf("Verified stable mirror in %s\n", os.Args[3])
		return
	}
	if len(os.Args) != 2 {
		log.Fatal("usage: verify <release-directory> | --online | --mirror <new-directory> | --mirror-from <local-directory> <new-directory>")
	}
	if os.Args[1] == "--online" {
		release, err := feed.Check(context.Background(), update.Default())
		must(err)
		if release.Version != rcfrp.Version {
			log.Fatal("latest release differs from this source")
		}
		must(checkNames(release))
		data, err := download(context.Background(), feed, release)
		must(err)
		must(checkPackage(release.Asset, data))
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
	must(checkNames(release))
	for _, a := range release.Assets {
		data := read(a.Name, 96<<20)
		must(checkPackage(a, data))
		fmt.Printf("Verified %s\n", a.Name)
	}
	fmt.Printf("RCFRP %s manifest signature and packages verified\n", release.Tag)
}
