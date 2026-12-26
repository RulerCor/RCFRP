// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/RulerCor/RCFRP/internal/cluster"
)

func resolveOrganizationCode(ctx context.Context, code string) (cluster.Network, error) {
	var network cluster.Network
	invalid := errors.New("请粘贴完整的 RCU 组织码")
	if len(code) > 1024 {
		return network, invalid
	}
	code = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, code)
	encoded, ok := strings.CutPrefix(code, "RCU-ORG1-")
	if !ok {
		return network, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	origin, token, split := strings.Cut(string(data), "|")
	if err != nil || !split || len(token) != 64 {
		return network, invalid
	}
	if _, err := hex.DecodeString(token); err != nil {
		return network, invalid
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawPath != "" || u.ForceQuery ||
		u.RawQuery != "" || strings.Contains(origin, "#") || u.Port() == "0" || len(origin) > 300 {
		return network, invalid
	}
	u.Path = "/rcu/organization/v1/rcfrp"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), nil)
	if err != nil {
		return network, invalid
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{
		Timeout: 8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return network, errors.New("无法连接 RCU 组织服务，请检查网络或联系管理员")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return network, errors.New("RCU 组织码已失效，请向管理员获取当前组织码")
	}
	if resp.StatusCode != http.StatusOK {
		return network, errors.New("RCU 暂未提供 RCFRP 接入信息")
	}
	const limit = 640 << 10
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit || cluster.Decode(body, &network) != nil || network.Validate() != nil {
		return cluster.Network{}, errors.New("RCU 返回的 RCFRP 组织邀请无效")
	}
	return network, nil
}
