// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (rt roundTrip) RoundTrip(q *http.Request) (*http.Response, error) { return rt(q) }

func TestOfficialFallbackAndSignedRanges(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	must(t, e)
	a, _, _ := packet(t, runtime.GOOS, runtime.GOARCH, "v2.1.0")
	data := bytes.Repeat([]byte("test"), partSize)
	a.Bytes = int64(len(data))
	a.SHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	raw, sig := signed(t, priv, fixture(a))
	const location = "https://release-assets.githubusercontent.com/test?temporary=private"
	for _, variant := range []string{"stable", "preview", "download", "wrongTag", "draft", "badSignature", "mirror"} {
		t.Run(variant, func(t *testing.T) {
			var apiCalls, metadataCalls, packageCalls, cdnCalls atomic.Int32
			f := Official()
			f.Key = pub
			f.Client.Transport = roundTrip(func(q *http.Request) (*http.Response, error) {
				w := httptest.NewRecorder()
				name := q.URL.String()
				if q.Header.Get("User-Agent") != "RCFRP-Update" {
					t.Error("wrong user agent")
				}
				switch {
				case strings.HasPrefix(name, "https://mirror.example.org/stable/"):
					w.WriteHeader(404)
				case strings.HasPrefix(name, upstream+"/latest/download/"):
					metadataCalls.Add(1)
					if variant == "download" || variant == "badSignature" {
						if strings.HasSuffix(name, ".sig") {
							w.Write(sig)
						} else {
							w.Write(raw)
							if variant == "badSignature" {
								w.Write([]byte(" "))
							}
						}
					} else {
						w.WriteHeader(503)
					}
				case name == upstream+"/download/v2.1.0/"+a.Name:
					packageCalls.Add(1)
					w.WriteHeader(502)
				case name == githubAPI+"/latest" || name == githubAPI+"/tags/v2.1.0" || name == githubAPI+"?per_page=30":
					apiCalls.Add(1)
					tag := "v2.1.0"
					if variant == "wrongTag" {
						tag = "v2.1.1"
					}
					item := fmt.Sprintf(`{"tag_name":%q,"draft":%v,"assets":[{"id":123,"name":"manifest.json"},{"id":124,"name":"manifest.json.sig"},{"id":125,"name":%q,"url":"http://invalid.example.org/"}]}`, tag, variant == "draft", a.Name)
					if variant == "preview" {
						item = `[{"tag_name":"v9.0.0","draft":true},{"tag_name":"v2.0.0"},` + item + "]"
					}
					io.WriteString(w, item)
				case strings.HasPrefix(name, githubAPI+"/assets/"):
					if q.Header.Get("Accept") != "application/octet-stream" {
						t.Error("missing API asset accept")
					}
					switch {
					case strings.HasSuffix(name, "/123"):
						w.Write(raw)
					case strings.HasSuffix(name, "/124"):
						w.Write(sig)
					case strings.HasSuffix(name, "/125"):
						packageCalls.Add(1)
						w.Header().Set("Location", location)
						w.WriteHeader(302)
					default:
						t.Error("unexpected release asset")
					}
				case name == location:
					cdnCalls.Add(1)
					var start, end int
					if _, e := fmt.Sscanf(q.Header.Get("Range"), "bytes=%d-%d", &start, &end); e != nil {
						return nil, errors.New("no range on redirect")
					}
					w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
					w.WriteHeader(206)
					w.Write(data[start : end+1])
				default:
					t.Error("unexpected update host or path")
					w.WriteHeader(404)
				}
				res := w.Result()
				res.Request = q
				return res, nil
			})
			policy := Default()
			if variant == "preview" {
				policy.Channel = variant
			}
			if variant == "mirror" {
				policy.Source = "https://mirror.example.org"
			}
			r, e := f.Check(t.Context(), policy)
			switch variant {
			case "mirror", "badSignature":
				if e == nil || apiCalls.Load() != 0 || variant == "mirror" && metadataCalls.Load() != 0 {
					t.Fatal("switched origin on a custom mirror or signature error")
				}
				return
			case "wrongTag", "draft":
				if e == nil {
					t.Fatal("accepted untrustworthy tag")
				}
				return
			}
			must(t, e)
			got, e := f.Download(t.Context(), r)
			must(t, e)
			wantCalls := int32(1)
			if variant == "download" {
				wantCalls++
			}
			if !bytes.Equal(got, data) || packageCalls.Load() != wantCalls || apiCalls.Load() != 1 || cdnCalls.Load() != 4 {
				t.Fatal("incorrect fallback or redirect counts", apiCalls.Load(), packageCalls.Load(), cdnCalls.Load())
			}
		})
	}
}

func TestMetadataRetryAndCancellation(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch attempts.Add(1) {
		case 1:
			w.WriteHeader(503)
		case 2:
			w.Header().Set("Content-Length", "12")
			w.Write([]byte("short"))
		default:
			w.Write([]byte("complete"))
		}
	}))
	defer srv.Close()
	f := Feed{Client: srv.Client()}
	got, e := f.get(t.Context(), srv.URL, 12)
	must(t, e)
	if string(got) != "complete" || attempts.Load() != 3 {
		t.Fatal("did not retry interrupted metadata")
	}
	attempts.Store(0)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, e := f.get(ctx, srv.URL, 12); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("ignored timeout", e)
	}
	f.Client.Transport = roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("hidden-query") })
	if _, e := f.getOnce(t.Context(), "https://example.org/test?hidden-query", 20); e == nil || strings.Contains(e.Error(), "hidden-query") {
		t.Fatal("network error leaked a URL")
	}
}
