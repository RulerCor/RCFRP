// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Bound memory, concurrency, total time and time without progress separately.
// A healthy but slow transfer must not hit the shorter manifest timeout.
const (
	partSize      = 512 << 10
	maxWorkers    = 3
	transferLimit = 6 * time.Minute
	stallLimit    = 35 * time.Second
)

type packageTransfer struct {
	url      string
	official bool
	resolve  func(context.Context) string
	buf      []byte
	progress func(int64)
	mu       sync.Mutex
	received int64
	best     []int
}

func (p *packageTransfer) observe(part, count int) {
	if p.progress == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	// A retried chunk replaces the same bytes. Keep progress monotonic.
	if count > p.best[part] {
		p.received += int64(count - p.best[part])
		p.best[part] = count
		p.progress(p.received)
	}
}

var noRange = errors.New("更新源不支持分段下载")

type temporaryError struct{ error }

func responseError(status int) error {
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, http.StatusRequestTimeout:
		return temporaryError{fmt.Errorf("更新源暂时不可用，HTTP %d", status)}
	default:
		return fmt.Errorf("更新源返回 HTTP %d", status)
	}
}

func retryDelay(ctx context.Context, attempt int) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(1<<attempt) * 350 * time.Millisecond):
		return nil
	}
}

func (p *packageTransfer) request(parent context.Context, client *http.Client, part int, ranged bool) (bool, error) {
	start, end := part*partSize, min((part+1)*partSize, len(p.buf))
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", p.url, nil)
	if e != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return false, errors.New("无效的 HTTPS 下载地址")
	}
	setUpdateHeaders(req)
	req.Header.Set("Accept-Encoding", "identity")
	if ranged {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end-1))
	}
	timer := time.AfterFunc(stallLimit, cancel)
	defer timer.Stop()
	res, e := client.Do(req)
	if e != nil {
		if parent.Err() != nil {
			return false, parent.Err()
		}
		return false, temporaryError{errors.New("无法连接更新源，请检查网络或设置组织镜像")}
	}
	defer res.Body.Close()
	timer.Reset(stallLimit)
	full := false
	switch res.StatusCode {
	case http.StatusOK:
		// Servers may ignore the first Range request. Consume their complete
		// response exactly once. Never write a full response into a partial slot.
		if part != 0 {
			return false, noRange
		}
		full = true
		end = len(p.buf)
	case http.StatusPartialContent:
		expected := fmt.Sprintf("bytes %d-%d/%d", start, end-1, len(p.buf))
		if !ranged || res.Header.Get("Content-Range") != expected {
			return false, errors.New("安装包分段范围与签名清单不一致")
		}
		// Only part zero runs before the workers. Reuse the HTTPS location
		// returned by GitHub, without persisting or printing the signed URL.
		if part == 0 && p.official && res.Request != nil {
			u := res.Request.URL
			if u.Scheme == "https" && u.User == nil && u.Host == "release-assets.githubusercontent.com" {
				p.url = u.String()
			}
		}
	case http.StatusRequestedRangeNotSatisfiable, http.StatusNotImplemented:
		return false, noRange
	default:
		return false, responseError(res.StatusCode)
	}
	if ce := res.Header.Get("Content-Encoding"); ce != "" && ce != "identity" {
		return false, errors.New("更新源更改了安装包的内容编码")
	}
	if res.ContentLength >= 0 && res.ContentLength != int64(end-start) {
		return false, errors.New("安装包分段长度与清单不一致")
	}
	pos := start
	for pos < end {
		n, err := res.Body.Read(p.buf[pos:min(pos+64*1024, end)])
		if n > 0 {
			timer.Reset(stallLimit)
			pos += n
			p.observe(part, pos-start)
		}
		if errors.Is(err, io.EOF) && pos == end {
			return full, nil
		}
		if err != nil {
			if parent.Err() != nil {
				return false, parent.Err()
			}
			return full, temporaryError{errors.New("安装包传输中断，部分数据未收到")}
		}
	}
	var extra [1]byte
	if n, err := io.ReadFull(res.Body, extra[:]); n != 0 || !errors.Is(err, io.EOF) {
		return false, errors.New("安装包响应长度不正确")
	}
	return full, nil
}

func (p *packageTransfer) fetch(ctx context.Context, client *http.Client, part int) (bool, error) {
	ranged := len(p.buf) > partSize
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		var full bool
		full, err = p.request(ctx, client, part, ranged)
		if err == nil {
			return full, nil
		}
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if part == 0 && ranged && errors.Is(err, noRange) {
			ranged = false
			continue
		}
		if _, ok := err.(temporaryError); !ok || attempt == 2 {
			return false, err
		}
		if full {
			ranged = false
		}
		if part == 0 && attempt == 0 && p.resolve != nil {
			if alternate := p.resolve(ctx); alternate != "" && alternate != p.url {
				p.url = alternate
				continue
			}
		}
		if err := retryDelay(ctx, attempt); err != nil {
			return false, err
		}
	}
	return false, err
}

func (f Feed) DownloadProgress(ctx context.Context, r Release, report func(int64)) ([]byte, error) {
	return f.DownloadCached(ctx, r, "", report)
}

// DownloadCached resumes completed ranges after an interrupted attempt.
// Passing an empty path keeps transfers memory-only.
func (f Feed) DownloadCached(ctx context.Context, r Release, path string, report func(int64)) ([]byte, error) {
	if r.Asset.Bytes <= 0 || r.Asset.Bytes > limit {
		return nil, errors.New("安装包大小无效")
	}
	ctx, cancel := context.WithTimeout(ctx, transferLimit)
	defer cancel()
	client := *f.Client
	client.Timeout = 0 // bounded by the parent deadline and per-request stall timer
	size := int(r.Asset.Bytes)
	parts := (size + partSize - 1) / partSize
	dl := packageTransfer{url: r.Base + "/" + r.Asset.Name, buf: make([]byte, size), progress: report, best: make([]int, parts)}
	if r.Base == upstream+"/download/"+r.Tag {
		dl.official = true
		if api := r.github.url(r.Asset.Name); api != "" {
			dl.url = api
		} else {
			dl.resolve = func(ctx context.Context) string {
				short, cancel := context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				g, _ := f.githubInfo(short, "", r.Tag)
				return g.url(r.Asset.Name)
			}
		}
	}
	full, err := dl.fetch(ctx, &client, 0)
	if err != nil {
		return nil, err
	}
	cache := newCheckpoint(path, r.Asset, parts)
	if !full {
		cache.restore(&dl)
		// Reserve disjoint slices up front. A request never touches another
		// worker's bytes. The first error cancels all remaining requests.
		workers := min(maxWorkers, parts-1)
		queue := make(chan int, parts-1)
		for part := 1; part < parts; part++ {
			if !cache.done[part] {
				queue <- part
			}
		}
		close(queue)
		var wg sync.WaitGroup
		var once sync.Once
		for worker := range workers {
			wg.Go(func() {
				// Keep a slow CDN connection from delaying every HTTP/2
				// stream. Preserve caller-supplied transports and mirror settings.
				c := client
				if t, ok := http.DefaultTransport.(*http.Transport); ok && dl.official && worker != 0 && c.Transport == nil {
					c.Transport = t.Clone()
					defer c.CloseIdleConnections()
				}
				for part := range queue {
					if _, e := dl.fetch(ctx, &c, part); e != nil {
						once.Do(func() { err = e; cancel() })
						return
					}
					cache.done[part] = true
				}
			})
		}
		wg.Wait()
		if err != nil {
			cache.store(dl.buf)
			return nil, err
		}
	}
	if ctx.Err() != nil {
		cache.store(dl.buf)
		return nil, ctx.Err()
	}
	cache.store(nil)
	// Trust only the complete signed digest, regardless of transport or order.
	if err = r.Verify(dl.buf); err != nil {
		return nil, err
	}
	return dl.buf, nil
}
