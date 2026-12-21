// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"sync"
)

// Cache only finished Range responses. A new attempt obtains fresh metadata
// and the first response before loading any saved bytes. No URL, headers or
// credentials belong here. The entire assembled download still needs Verify.
const PartialFile = ".rcfrp-download.partial"
const prefixPartial = "RCFRP-RANGE-1\n"

var cacheMu sync.Mutex

type checkpoint struct {
	path   string
	header []byte
	done   []bool
}

func newCheckpoint(path string, asset Asset, parts int) checkpoint {
	return checkpoint{
		path:   path,
		header: []byte(fmt.Sprintf("%s%s\n%d/%d\n", prefixPartial, asset.SHA256, asset.Bytes, partSize)),
		done:   make([]bool, parts),
	}
}

func (c checkpoint) restore(p *packageTransfer) {
	if c.path == "" || len(c.done) < 3 {
		return
	}
	cacheMu.Lock()
	raw, err := Read(c.path, limit+16384)
	cacheMu.Unlock()
	if err != nil || !bytes.HasPrefix(raw, c.header) {
		return
	}
	body := raw[len(c.header):]
	// Each record is one part number, a checksum and exactly one chunk.
	// The 96 MiB limit implies at most 192 parts. Never trust file offsets.
	for len(body) > sha256.Size {
		k := int(body[0])
		if k == 0 || k >= len(c.done) || c.done[k] {
			break
		}
		start := k * partSize
		dst := p.buf[start:min(start+partSize, len(p.buf))]
		if len(body) < 1+sha256.Size+len(dst) {
			break
		}
		payload := body[1+sha256.Size : 1+sha256.Size+len(dst)]
		digest := sha256.Sum256(payload)
		if bytes.Equal(digest[:], body[1:1+sha256.Size]) {
			copy(dst, payload)
			c.done[k] = true
			p.observe(k, len(dst))
		}
		body = body[1+sha256.Size+len(dst):]
	}
}

// A missing cache, symlink, unrelated file, disk error or damaged checkpoint
// must never prevent an ordinary update or overwrite an unrelated file.
func (c checkpoint) store(data []byte) {
	if c.path == "" {
		return
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	info, err := os.Lstat(c.path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Size() > limit+16384 {
			return
		}
		f, e := os.Open(c.path)
		if e != nil {
			return
		}
		var head [len(prefixPartial)]byte
		_, e = f.ReadAt(head[:], 0)
		f.Close()
		if e != nil || string(head[:]) != prefixPartial {
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return
	}
	if data == nil {
		if info != nil {
			_ = os.Remove(c.path)
		}
		return
	}
	size := len(c.header)
	for k, ok := range c.done {
		if ok {
			size += 1 + sha256.Size + min(partSize, len(data)-k*partSize)
		}
	}
	if size == len(c.header) {
		return
	}
	b := make([]byte, 0, size)
	b = append(b, c.header...)
	for k, ok := range c.done {
		if !ok {
			continue
		}
		start := k * partSize
		chunk := data[start:min(start+partSize, len(data))]
		sum := sha256.Sum256(chunk)
		b = append(b, byte(k))
		b = append(b, sum[:]...)
		b = append(b, chunk...)
	}
	_ = Put(c.path, b, 0600)
}
