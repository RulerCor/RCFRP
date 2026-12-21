// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (p profile) target() string {
	h := p.Host
	if h == "" {
		h = "127.0.0.1"
	}
	return net.JoinHostPort(h, strconv.Itoa(p.Port))
}
func (p profile) web() bool { return p.Mode == "http" || p.Mode == "https" }

func (p profile) permits(peer string) bool {
	if len(p.Allow) == 0 {
		return true
	}
	ip, e := netip.ParseAddr(peer)
	if e != nil {
		return false
	}
	ip = ip.Unmap()
	for _, rule := range p.Allow {
		if a, err := netip.ParseAddr(rule); err == nil && a.Unmap() == ip {
			return true
		}
		if cidr, err := netip.ParsePrefix(rule); err == nil && cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func validDomain(v string) bool {
	if len(v) > 253 || !strings.Contains(v, ".") {
		return false
	}
	if _, err := netip.ParseAddr(v); err == nil {
		return false
	}
	for _, part := range strings.Split(v, ".") {
		if len(part) < 1 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, c := range part {
			if c != '-' && (c < '0' || c > '9') && (c < 'a' || c > 'z') {
				return false
			}
		}
	}
	return true
}

func validate(items []profile) error {
	if len(items) > 256 {
		return errors.New("最多保存 256 条隧道")
	}
	ids := map[string]bool{}
	type binding struct {
		owner   profile
		domains map[string]string
	}
	used := map[string]binding{}
	local := map[string]string{}
	sources := map[string]bool{}
	for _, p := range items {
		if ids[p.ID] || p.ID == "" || len(p.ID) > 64 || strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 48 || strings.ContainsAny(p.Name, "\x00\r\n") {
			return errors.New("名称须为 1 至 48 字，标识不能重复")
		}
		ids[p.ID] = true
		switch p.Mode {
		case "tcp", "udp", "http", "https", "auto", "direct", "access-tcp", "access-udp", "balanced", "access-balanced":
		default:
			return errors.New("不支持的协议")
		}
		if p.Mode == "balanced" || p.Mode == "access-balanced" {
			if len(p.Edges) < 2 || len(p.Edges) > 64 {
				return errors.New("多人均衡需要 2 至 64 个入口")
			}
		}
		if p.Mode == "access-balanced" {
			if _, e := routeLeaf(p.Certificate); e != nil {
				return e
			}
		} else if p.Certificate != "" {
			return errors.New("此隧道类型不支持访问证书")
		}
		if p.Host != "" {
			addr, err := netip.ParseAddr(p.Host)
			if err != nil || p.Host != "::1" && (!addr.Is4() || !(addr.IsPrivate() || addr.IsLoopback())) {
				return errors.New("目标请填写本机回环地址或局域网私有 IPv4 地址")
			}
		}
		if p.Port < 1 || p.Port > 65535 || p.Port == 17890 {
			return errors.New("端口须在 1 至 65535，不能转发客户端的管理端口")
		}
		if p.web() && !validDomain(p.Domain) || !p.web() && p.Domain != "" {
			return errors.New("网站请填写完整域名，不含协议、通配符、路径或端口")
		}
		if p.AutoTLS && p.Mode != "https" {
			return errors.New("自动证书只适用于 HTTPS 入口")
		}
		if p.Proxy != "" {
			if p.Mode != "tcp" && p.Mode != "balanced" && p.Mode != "udp" && p.Mode != "https" || p.AutoTLS || p.Proxy != "v1" && p.Proxy != "v2" || p.Mode == "udp" && p.Proxy != "v2" {
				return errors.New("当前模式不支持所选 PROXY 协议")
			}
		}
		if len(p.Allow) > 64 {
			return errors.New("最多 64 条来源限制")
		}
		for _, rule := range p.Allow {
			ip, e := netip.ParseAddr(rule)
			if e == nil && ip.Zone() == "" {
				continue
			}
			cidr, err := netip.ParsePrefix(rule)
			if err != nil || cidr.Addr().Is4In6() || cidr != cidr.Masked() {
				return errors.New("来源请使用 IP 或标准 CIDR 网段，如 192.168.1.0/24")
			}
		}
		if p.Enabled && p.Archived || len(p.Edges) == 0 || len(p.Edges) > 128 {
			return errors.New("请至少选择一个入口，已归档隧道不能启用")
		}
		if p.visitor() {
			if p.Host != "" || p.Port < 1024 || len(p.Allow) != 0 || len(p.Edges) > 64 {
				return errors.New("访问端口应在 1024 至 65535，最多选择 64 个入口")
			}
			if p.Enabled {
				key := p.transport() + "/" + p.target()
				if prior, ok := local[key]; ok {
					return fmt.Errorf("本机访问端口由「%s」使用", prior)
				}
				local[key] = p.Name
			}
		} else if p.Enabled {
			sources[p.transport()+"/"+p.target()] = true
		}
		seen := map[string]bool{}
		for _, k := range p.Edges {
			if k == "" || len(k) > 128 || seen[k] {
				return errors.New("入口无效或重复")
			}
			seen[k] = true
			if p.visitor() {
				addr, e := netip.ParseAddrPort(k)
				if e != nil || !addr.Addr().Is4() || addr.Port() == 0 || addr.Port() == 17890 || addr.Addr().IsUnspecified() || addr.Addr().IsMulticast() || addr.Addr().IsLinkLocalUnicast() || addr.String() != k {
					return errors.New("访问文件包含无效入口")
				}
				if p.Enabled {
					sources[p.transport()+"/"+k] = true
				}
				continue
			}
			if p.AutoTLS && !strings.HasSuffix(k, ":443") {
				return errors.New("自动 HTTPS 必须选择公网 443 端口")
			}
			if !p.Enabled {
				continue
			}
			key := "tcp/" + k
			if p.Mode == "udp" {
				key = "udp/" + k
			}
			key = p.Scope + "|" + key
			v, ok := used[key]
			if !ok {
				used[key] = binding{p, map[string]string{p.Domain: p.Name}}
				continue
			}
			owner := v.owner.Name
			if p.web() && v.owner.Mode == p.Mode {
				if name, found := v.domains[p.Domain]; found {
					owner = name
				} else {
					v.domains[p.Domain] = p.Name
					continue
				}
			}
			return fmt.Errorf("入口 %s 正由「%s」使用，请先暂停或更换入口", k, owner)
		}
	}
	for key := range local {
		if sources[key] {
			return errors.New("访问端口不能同时用作转发目标，请更换本机端口")
		}
	}
	return nil
}

// The caller holds r.mu. Web routes are resolved once more by Host or SNI.
func (r *router) lookup(n *edge, datagram bool) (profile, bool) {
	if r.book == nil {
		return profile{}, !datagram
	}
	key := n.key()
	for _, p := range r.book.Current.Items {
		if !p.visitor() && p.on(n) && p.Enabled && (p.Mode == "udp") == datagram && slices.Contains(p.Edges, key) {
			if p.Mode == "balanced" && r.routeKeys[p.ID] == nil {
				return profile{}, false
			}
			return p, true
		}
	}
	return profile{}, false
}
func (r *router) website(n *edge, mode, domain, peer string, challenge bool) (profile, bool) {
	domain = strings.TrimSuffix(strings.ToLower(domain), ".")
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.book.Current.Items {
		if p.Enabled && p.on(n) && p.Mode == mode && p.Domain == domain && slices.Contains(p.Edges, n.key()) {
			if !p.permits(peer) && !(challenge && p.AutoTLS) {
				n.info.rejected.Add(1)
				return profile{}, false
			}
			return p, true
		}
	}
	return profile{}, false
}
