// SPDX-License-Identifier: Apache-2.0
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

//go:embed release.pub
var key string

const upstream = "https://github.com/RulerCor/RCFRP/releases"
const limit = 96 << 20

type Policy struct {
	Mode, Channel, Source, Skip string
	DeferUntil                  int64
}

func Default() Policy { return Policy{Mode: "auto", Channel: "stable"} }
func (p Policy) Validate() error {
	switch p.Mode {
	case "auto", "notify", "fixed":
	default:
		return errors.New("更新策略无效")
	}
	if p.Channel != "stable" && p.Channel != "preview" {
		return errors.New("更新通道无效")
	}
	if p.Source != "" {
		u, e := url.Parse(p.Source)
		if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || len(p.Source) > 1024 {
			return errors.New("更新源须为不含凭据或查询参数的 HTTPS 目录")
		}
	}
	return nil
}

type Asset struct {
	Name, SHA256 string
	Bytes        int64
}
type Manifest struct {
	Schema, ProfileSchema, NetworkSchema, Protocol int
	Product, Version, Tag, Notes                   string
	Assets                                         []Asset
}
type Release struct {
	Manifest
	Asset    Asset
	Base     string
	Raw, Sig []byte
}
type Feed struct {
	Client *http.Client
	Key    ed25519.PublicKey
}

func Official() Feed {
	k, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	return Feed{&http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 || r.URL.Scheme != "https" || r.URL.User != nil {
			return errors.New("拒绝不安全重定向")
		}
		return nil
	}}, k}
}
func (f Feed) get(ctx context.Context, path string, max int64) ([]byte, error) {
	return f.progress(ctx, path, max, nil)
}

type progressReader struct {
	io.Reader
	done   int64
	report func(int64)
}

func (r *progressReader) Read(b []byte) (int, error) {
	n, e := r.Reader.Read(b)
	r.done += int64(n)
	r.report(r.done)
	return n, e
}
func (f Feed) progress(ctx context.Context, path string, max int64, report func(int64)) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", path, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "RCFRP-Update")
	res, e := f.Client.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("更新源返回 HTTP %d", res.StatusCode)
	}
	if res.ContentLength > max {
		return nil, errors.New("文件过大")
	}
	var src io.Reader = io.LimitReader(res.Body, max+1)
	if report != nil {
		src = &progressReader{Reader: src, report: report}
	}
	b, e := io.ReadAll(src)
	if int64(len(b)) > max {
		return nil, errors.New("文件过大")
	}
	return b, e
}
func (f Feed) Parse(raw, sig []byte, channel, platform, arch string) (Release, error) {
	var r Release
	signed, e := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if e != nil || len(f.Key) != ed25519.PublicKeySize || !ed25519.Verify(f.Key, raw, signed) {
		return r, errors.New("清单签名验证失败")
	}
	if json.Unmarshal(raw, &r.Manifest) != nil || r.Product != "RCFRP" || r.Schema != 1 || r.ProfileSchema != 1 || r.NetworkSchema != 1 || r.Protocol != 1 {
		return r, errors.New("更新清单或协议版本不兼容")
	}
	if r.Tag != "v"+r.Version || !semver.IsValid(r.Tag) || semver.Canonical(r.Tag) != r.Tag || channel != "preview" && semver.Prerelease(r.Tag) != "" {
		return r, errors.New("版本号或通道不匹配")
	}
	name := "RCFRP-" + r.Tag
	switch {
	case platform == "windows" && arch == "amd64":
		name += "-Windows-x64.zip"
	case platform == "linux" && (arch == "amd64" || arch == "arm64"):
		name += "-Linux-" + arch + ".tar.gz"
	default:
		return r, errors.New("平台不支持")
	}
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		hash, e := hex.DecodeString(a.SHA256)
		if r.Asset.Name != "" || a.Bytes <= 0 || a.Bytes > limit || e != nil || len(hash) != sha256.Size {
			return r, errors.New("安装包描述无效")
		}
		r.Asset = a
	}
	if r.Asset.Name == "" {
		return r, errors.New("缺少对应平台的安装包")
	}
	r.Raw, r.Sig = raw, sig
	return r, nil
}
func (f Feed) Check(ctx context.Context, p Policy) (Release, error) {
	var r Release
	if e := p.Validate(); e != nil {
		return r, e
	}
	base := strings.TrimRight(p.Source, "/") + "/" + p.Channel
	expected := ""
	if p.Source == "" {
		base = upstream + "/latest/download"
		if p.Channel == "preview" {
			b, e := f.get(ctx, "https://api.github.com/repos/RulerCor/RCFRP/releases?per_page=30", 4<<20)
			if e != nil {
				return r, e
			}
			var entries []struct {
				Tag   string `json:"tag_name"`
				Draft bool
			}
			if e = json.Unmarshal(b, &entries); e != nil {
				return r, e
			}
			for _, x := range entries {
				if !x.Draft && semver.IsValid(x.Tag) && semver.Compare(x.Tag, expected) > 0 {
					expected = x.Tag
				}
			}
			if expected == "" {
				return r, errors.New("未找到可用版本")
			}
			base = upstream + "/download/" + expected
		}
	}
	raw, e := f.get(ctx, base+"/manifest.json", 512<<10)
	if e != nil {
		return r, e
	}
	sig, e := f.get(ctx, base+"/manifest.json.sig", 256)
	if e != nil {
		return r, e
	}
	r, e = f.Parse(raw, sig, p.Channel, runtime.GOOS, runtime.GOARCH)
	if e != nil {
		return r, e
	}
	if expected != "" && r.Tag != expected {
		return r, errors.New("版本与发布标签不符")
	}
	if p.Source == "" {
		base = upstream + "/download/" + r.Tag
	}
	r.Base = base
	return r, nil
}
func (r Release) Newer(current string) bool {
	return semver.IsValid("v"+current) && semver.Compare(r.Tag, "v"+current) > 0
}
func (f Feed) Download(ctx context.Context, r Release) ([]byte, error) {
	return f.DownloadProgress(ctx, r, nil)
}
func (f Feed) DownloadProgress(ctx context.Context, r Release, report func(int64)) ([]byte, error) {
	b, e := f.progress(ctx, r.Base+"/"+r.Asset.Name, r.Asset.Bytes, report)
	if e != nil {
		return nil, e
	}
	if e = r.Verify(b); e != nil {
		return nil, e
	}
	return b, nil
}
func (r Release) Verify(b []byte) error {
	if int64(len(b)) != r.Asset.Bytes || !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(b)), r.Asset.SHA256) {
		return errors.New("安装包 SHA-256 或长度不符")
	}
	return nil
}
func (r Release) Extract(b []byte, name string) ([]byte, error) {
	if e := r.Verify(b); e != nil {
		return nil, e
	}
	read := func(src io.Reader, n int64) ([]byte, error) {
		if n < 1 || n > limit {
			return nil, errors.New("无效的程序大小")
		}
		data, e := io.ReadAll(io.LimitReader(src, n+1))
		if e != nil || int64(len(data)) != n {
			return nil, errors.New("程序解压失败")
		}
		return data, nil
	}
	if strings.HasSuffix(r.Asset.Name, ".zip") {
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			return nil, e
		}
		for _, file := range z.File {
			if file.Name == name && file.Mode().IsRegular() {
				s, e := file.Open()
				if e != nil {
					return nil, e
				}
				defer s.Close()
				return read(s, int64(file.UncompressedSize64))
			}
		}
	} else {
		z, e := gzip.NewReader(bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
		defer z.Close()
		t := tar.NewReader(io.LimitReader(z, 3*limit))
		for {
			h, e := t.Next()
			if e != nil {
				break
			}
			if h.Name == name && h.Typeflag == tar.TypeReg {
				return read(t, h.Size)
			}
		}
	}
	return nil, errors.New("缺少目标程序")
}
func LoadPolicy(path string) (Policy, error) {
	p := Default()
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return p, nil
	}
	if e != nil {
		return p, e
	}
	// Existing settings must explicitly opt into installation. An empty
	// or incomplete object must not reset a managed relay to agent defaults.
	p.Mode = ""
	if e = json.Unmarshal(b, &p); e != nil {
		return p, e
	}
	return p, p.Validate()
}
