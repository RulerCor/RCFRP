// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testArchive(url string, data []byte) Release {
	return Release{Base: url, Asset: Asset{Name: "test.zip", Bytes: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256(data))}}
}

func TestRangeRetriesAndProgress(t *testing.T) {
	data := make([]byte, 6*partSize+197)
	for i := range data {
		data[i] = byte(i % 197)
	}
	var mu sync.Mutex
	hits := map[int]int{}
	var peak, open int
	signal := make(chan struct{})
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		var start, end int
		if _, e := fmt.Sscanf(q.Header.Get("Range"), "bytes=%d-%d", &start, &end); e != nil || start%partSize != 0 || end != min(start+partSize, len(data))-1 {
			t.Error("invalid byte range")
			w.WriteHeader(400)
			return
		}
		part := start / partSize
		mu.Lock()
		open++
		peak = max(open, peak)
		if peak == maxWorkers {
			select {
			case <-signal:
			default:
				close(signal)
			}
		}
		hits[part]++
		count := hits[part]
		mu.Unlock()
		defer func() { mu.Lock(); open--; mu.Unlock() }()
		if part > 0 {
			select {
			case <-signal:
			case <-time.After(5 * time.Second):
				t.Error("requests did not run concurrently")
			}
		}
		if part == 1 && count == 1 {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.Header().Set("Content-Length", strconv.Itoa(end-start+1))
		w.WriteHeader(http.StatusPartialContent)
		if part == 2 && count == 1 {
			end = start + 12000
		}
		w.Write(data[start : end+1])
	}))
	defer s.Close()
	feed := Feed{Client: s.Client()}
	var prev int64
	result, e := feed.DownloadProgress(t.Context(), testArchive(s.URL, data), func(n int64) {
		if n <= prev || n > int64(len(data)) {
			t.Errorf("progress %d -> %d", prev, n)
		}
		prev = n
	})
	must(t, e)
	if prev != int64(len(data)) || !bytes.Equal(data, result) {
		t.Fatal("missing data or progress")
	}
	mu.Lock()
	defer mu.Unlock()
	if peak != maxWorkers || len(hits) != 7 || hits[1] != 2 || hits[2] != 2 || hits[0] != 1 || hits[6] != 1 {
		t.Fatal("unexpected request distribution", peak, hits)
	}
}

func TestMirrorWithoutRanges(t *testing.T) {
	data := bytes.Repeat([]byte("test"), partSize)
	for _, reject := range []bool{true, false} {
		var requests atomic.Int32
		mirror := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			requests.Add(1)
			if reject && q.Header.Get("Range") != "" {
				w.WriteHeader(416)
				return
			}
			w.Write(data)
		}))
		result, e := (Feed{Client: mirror.Client()}).Download(t.Context(), testArchive(mirror.URL, data))
		mirror.Close()
		must(t, e)
		if !bytes.Equal(result, data) || reject && requests.Load() != 2 || !reject && requests.Load() != 1 {
			t.Fatal("full download fallback")
		}
	}
}

func TestRangeValidationAndCancellation(t *testing.T) {
	data := make([]byte, partSize+20)
	for _, mode := range []string{"offset", "total", "long", "mixed", "cancel", "ignored", "tamper", "gzip"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
				var start, end int
				fmt.Sscanf(q.Header.Get("Range"), "bytes=%d-%d", &start, &end)
				total := len(data)
				payload := bytes.Clone(data[start : end+1])
				if start != 0 {
					switch mode {
					case "offset":
						start--
					case "total":
						total--
					case "long":
						payload = append(payload, 1)
					case "mixed":
						w.Write(bytes.Repeat([]byte{1}, len(data)))
						return
					case "ignored":
						w.Write(data)
						return
					case "tamper":
						payload[0] ^= 1
					case "cancel":
						cancel()
						return
					case "gzip":
						w.Header().Set("Content-Encoding", "gzip")
					}
				}
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
				w.WriteHeader(http.StatusPartialContent)
				w.Write(payload)
			}))
			defer srv.Close()
			result, e := (Feed{Client: srv.Client()}).Download(ctx, testArchive(srv.URL, data))
			if e == nil || result != nil {
				t.Fatal("accepted an invalid or cancelled transfer")
			}
			if mode == "cancel" && !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		})
	}
}

func TestTransferHasItsOwnDeadline(t *testing.T) {
	// Client metadata timeout is independent of a progressing package download.
	data := []byte("still transferring")
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Write(data[:4])
		w.(http.Flusher).Flush()
		time.Sleep(100 * time.Millisecond)
		w.Write(data[4:])
	}))
	defer s.Close()
	client := s.Client()
	client.Timeout = 30 * time.Millisecond
	f := Feed{Client: client}
	result, e := f.Download(t.Context(), testArchive(s.URL, data))
	must(t, e)
	if !bytes.Equal(data, result) || client.Timeout != 30*time.Millisecond {
		t.Fatal("transfer changed metadata timeout")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Millisecond)
	defer cancel()
	_, e = f.Download(ctx, testArchive(s.URL, data))
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("parent timeout ignored", e)
	}
}
