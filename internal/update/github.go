// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

const githubAPI = "https://api.github.com/repos/RulerCor/RCFRP/releases"

type githubRelease struct {
	Tag        string `json:"tag_name"`
	Draft      bool
	Prerelease bool
	Assets     []struct {
		ID   int64
		Name string
	}
}

// Construct URLs from numeric asset IDs. Never follow URLs from the JSON body.
func (g *githubRelease) url(name string) string {
	if g != nil {
		for _, a := range g.Assets {
			if a.Name == name && a.ID > 0 {
				return fmt.Sprintf("%s/assets/%d", githubAPI, a.ID)
			}
		}
	}
	return ""
}

func setUpdateHeaders(req *http.Request) {
	req.Header.Set("User-Agent", "RCFRP-Update")
	if strings.HasPrefix(req.URL.String(), githubAPI+"/assets/") {
		req.Header.Set("Accept", "application/octet-stream")
	}
}

func (f Feed) githubInfo(ctx context.Context, channel, tag string) (*githubRelease, error) {
	path := "/latest"
	if tag != "" {
		path = "/tags/" + tag
	} else if channel == "preview" {
		path = "?per_page=30"
	}
	b, e := f.get(ctx, githubAPI+path, 4<<20)
	if e != nil {
		return nil, e
	}
	var g githubRelease
	if path[0] == '?' {
		var entries []githubRelease
		if json.Unmarshal(b, &entries) == nil {
			for _, x := range entries {
				if !x.Draft && semver.IsValid(x.Tag) && semver.Compare(x.Tag, g.Tag) > 0 {
					g = x
				}
			}
		}
	} else if json.Unmarshal(b, &g) != nil {
		return nil, errors.New("无法读取官方版本信息")
	}
	if g.Draft || !semver.IsValid(g.Tag) || semver.Canonical(g.Tag) != g.Tag ||
		tag != "" && g.Tag != tag || channel == "stable" && (g.Prerelease || semver.Prerelease(g.Tag) != "") {
		return nil, errors.New("未找到匹配的官方发行版本")
	}
	return &g, nil
}

func (f Feed) checkOfficial(ctx context.Context, channel string) (Release, error) {
	var raw, sig []byte
	var e error
	var g *githubRelease
	if channel == "stable" {
		// Prefer the public browser download endpoints. When unavailable, use
		// GitHub's release API instead. Neither path requires an account or token.
		quick, cancel := context.WithTimeout(ctx, 14*time.Second)
		raw, e = f.getOnce(quick, upstream+"/latest/download/manifest.json", 512<<10)
		if e == nil {
			sig, e = f.getOnce(quick, upstream+"/latest/download/manifest.json.sig", 256)
		}
		cancel()
	}
	if channel == "preview" || e != nil {
		g, e = f.githubInfo(ctx, channel, "")
		if e != nil {
			return Release{}, e
		}
		m, s := g.url("manifest.json"), g.url("manifest.json.sig")
		if m == "" || s == "" {
			return Release{}, errors.New("官方版本缺少签名清单")
		}
		if raw, e = f.get(ctx, m, 512<<10); e != nil {
			return Release{}, e
		}
		if sig, e = f.get(ctx, s, 256); e != nil {
			return Release{}, e
		}
	}
	r, e := f.Parse(raw, sig, channel, runtime.GOOS, runtime.GOARCH)
	if e != nil {
		return Release{}, e
	}
	if g != nil && g.Tag != r.Tag {
		return Release{}, errors.New("版本与发布标签不符")
	}
	r.github = g
	r.Base = upstream + "/download/" + r.Tag
	return r, nil
}
