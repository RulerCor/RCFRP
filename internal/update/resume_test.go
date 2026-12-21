// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestResumeInterruptedDownload(t *testing.T) {
	const parts = 8
	data := make([]byte, (parts-1)*partSize+127)
	for i := range data {
		data[i] = byte(i/partSize + 1)
	}
	var hits [parts]atomic.Int32
	var interrupted atomic.Bool
	interrupted.Store(true)
	mirror := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		var start, end int
		if _, err := fmt.Sscanf(q.Header.Get("Range"), "bytes=%d-%d", &start, &end); err != nil {
			http.Error(w, "expected Range", 400)
			return
		}
		k := start / partSize
		hits[k].Add(1)
		if k == parts-1 && interrupted.Load() {
			http.Error(w, "interrupted", 403)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.WriteHeader(206)
		w.Write(data[start : end+1])
	}))
	defer mirror.Close()
	feed := Feed{Client: mirror.Client()}
	r := testArchive(mirror.URL, data)
	cache := filepath.Join(t.TempDir(), PartialFile)
	b, e := feed.DownloadCached(t.Context(), r, cache, nil)
	if e == nil || b != nil {
		t.Fatal("interrupted package accepted")
	}
	raw, e := os.ReadFile(cache)
	must(t, e)
	if !bytes.HasPrefix(raw, []byte(prefixPartial)) || bytes.Contains(raw, []byte(mirror.URL)) || len(raw) < partSize*3 {
		t.Fatal("checkpoint did not contain completed ranges only")
	}
	interrupted.Store(false)
	var progress int64
	b, e = feed.DownloadCached(t.Context(), r, cache, func(received int64) {
		if received <= progress || received > int64(len(data)) {
			t.Errorf("bad resumed progress %d", received)
		}
		progress = received
	})
	must(t, e)
	if !bytes.Equal(b, data) || progress != int64(len(data)) {
		t.Fatal("incomplete package")
	}
	if _, e = os.Stat(cache); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("cache left on successful verification")
	}
	reused := 0
	for i := 1; i < parts-1; i++ {
		if hits[i].Load() == 1 {
			reused++
		}
	}
	if hits[0].Load() != 2 || hits[parts-1].Load() != 2 || reused < 3 {
		t.Fatalf("reused only %d ranges", reused)
	}
	t.Logf("Resumed %d complete chunks after an interrupted transfer and verified the assembled digest", reused)
}

func TestUntrustedCheckpoint(t *testing.T) {
	data := bytes.Repeat([]byte("A"), 2*partSize+100)
	for _, mode := range []string{"different-release", "damaged", "substitution", "whole", "unrelated", "symlink"} {
		t.Run(mode, func(t *testing.T) {
			var hits atomic.Int32
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				if mode == "whole" {
					w.Write(data)
					return
				}
				var start, end int
				fmt.Sscanf(q.Header.Get("Range"), "bytes=%d-%d", &start, &end)
				if start == partSize {
					hits.Add(1)
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
				w.WriteHeader(206)
				w.Write(data[start : end+1])
			}))
			defer s.Close()
			f := Feed{Client: s.Client()}
			r := testArchive(s.URL, data)
			path := filepath.Join(t.TempDir(), PartialFile)
			cp := newCheckpoint(path, r.Asset, 3)
			cp.done[1] = true
			corrupt := bytes.Clone(data)
			corrupt[partSize] ^= 1
			switch mode {
			case "different-release":
				cp = newCheckpoint(path, testArchive(s.URL, corrupt).Asset, 3)
				cp.done[1] = true
				cp.store(corrupt)
			case "damaged":
				cp.store(data)
				raw, e := os.ReadFile(path)
				must(t, e)
				raw[len(raw)-1] ^= 1
				must(t, os.WriteFile(path, raw, 0600))
			case "unrelated":
				must(t, os.WriteFile(path, []byte("different file"), 0600))
				cp.store(corrupt)
			case "symlink":
				must(t, os.WriteFile(path+".original", []byte("different file"), 0600))
				if os.Symlink(path+".original", path) != nil {
					t.Skip("symlinks unavailable")
				}
				cp.store(corrupt)
			default:
				cp.store(corrupt)
			}
			result, e := f.DownloadCached(t.Context(), r, path, nil)
			if mode == "substitution" {
				if e == nil || result != nil {
					t.Fatal("untrusted range passed full digest")
				}
				if _, e := os.Stat(path); !errors.Is(e, os.ErrNotExist) {
					t.Fatal("poisoned cache retained")
				}
				result, e = f.DownloadCached(t.Context(), r, path, nil)
			}
			must(t, e)
			if !bytes.Equal(result, data) || mode != "whole" && hits.Load() != 1 {
				t.Fatal("bad recovery")
			}
			if mode == "unrelated" || mode == "symlink" {
				b, e := os.ReadFile(path)
				must(t, e)
				if string(b) != "different file" {
					t.Fatal("unexpected file modified")
				}
			}
		})
	}
}
