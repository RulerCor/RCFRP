// SPDX-License-Identifier: LicenseRef-MITNC-1.0
// Offline release tool. The private key never enters the build output.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func dpapi(src []byte, protect bool) ([]byte, error) {
	if len(src) == 0 {
		return nil, errors.New("missing input")
	}
	in := windows.DataBlob{Size: uint32(len(src)), Data: &src[0]}
	var out windows.DataBlob
	var err error
	if protect {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	runtime.KeepAlive(src)
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return bytes.Clone(unsafe.Slice(out.Data, out.Size)), nil
}
func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	if len(os.Args) != 4 {
		log.Fatal("sign init <protected-key> <public-file> | sign <protected-key> <public-file> <manifest>")
	}
	args := os.Args[1:]
	if args[0] == "init" {
		if _, e := os.Lstat(args[2]); !os.IsNotExist(e) {
			log.Fatal("choose an unused public key path")
		}
		pub, priv, e := ed25519.GenerateKey(rand.Reader)
		must(e)
		data, e := dpapi(priv.Seed(), true)
		must(e)
		f, e := os.OpenFile(args[1], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		must(e)
		_, e = f.Write(data)
		must(e)
		must(f.Close())
		out, e := os.OpenFile(args[2], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		must(e)
		_, e = out.WriteString(base64.StdEncoding.EncodeToString(pub) + "\n")
		must(e)
		must(out.Close())
		return
	}
	key, e := os.ReadFile(args[0])
	must(e)
	seed, e := dpapi(key, false)
	must(e)
	if len(seed) != ed25519.SeedSize {
		log.Fatal("invalid signing key")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	file, e := os.ReadFile(args[1])
	must(e)
	pub, e := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(file)))
	must(e)
	if !bytes.Equal(pub, priv.Public().(ed25519.PublicKey)) {
		log.Fatal("signing key does not match trusted key")
	}
	data, e := os.ReadFile(args[2])
	must(e)
	sig := ed25519.Sign(priv, data)
	if !ed25519.Verify(pub, data, sig) {
		log.Fatal("signature verification failed")
	}
	must(os.WriteFile(args[2]+".sig", []byte(base64.StdEncoding.EncodeToString(sig)+"\n"), 0644))
	fmt.Println("Ed25519 manifest verified")
}
