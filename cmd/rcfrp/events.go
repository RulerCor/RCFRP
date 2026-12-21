// SPDX-License-Identifier: LicenseRef-MITNC-1.0
package main

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

type activityEvent struct {
	At                       int64
	Level, Endpoint, Message string
}
type observations struct {
	phase                          [2]string
	rejected, unreachable, limited atomic.Uint64
}

// A short, memory-only log of changes and aggregated outcomes. Never collect
// request payloads, credentials, peer IPs, application names or file paths.
func (r *router) record(level, endpoint, message string) {
	ev := activityEvent{time.Now().UnixMilli(), level, endpoint, message}
	if len(r.events) >= 64 {
		copy(r.events, r.events[1:])
		r.events = r.events[:63]
	}
	r.events = append(r.events, ev)
}
func (r *router) observe(n *edge) {
	if r.book == nil {
		return
	}
	for i, proto := range []string{"tcp", "udp"} {
		_, used := r.lookup(n, i == 1)
		changed := "off"
		if used {
			on, phase := n.status(proto)
			switch {
			case on:
				changed = "on"
			case phase == "error":
				changed = "error"
			default:
				changed = "joining"
			}
		}
		prev := n.info.phase[i]
		if prev == changed {
			continue
		}
		n.info.phase[i] = changed
		ep := strings.ToUpper(proto) + " / " + n.key()
		switch changed {
		case "off":
			if prev != "" {
				r.record("", ep, "停止接收新连接")
			}
		case "joining":
			r.record("", ep, "正在连接中继并申请监听")
		case "error":
			r.record("warn", ep, "注册失败，请检查中继端口授权和占用情况")
		case "on":
			r.record("ok", ep, "已注册监听，公网访问仍取决于防火墙和目标服务")
		}
	}
	if total := n.info.rejected.Swap(0); total > 0 {
		r.record("warn", n.key(), fmt.Sprintf("来源限制拒绝了 %d 次请求或数据包", total))
	}
	if total := n.info.unreachable.Swap(0); total > 0 {
		r.record("warn", n.key(), fmt.Sprintf("目标服务连接失败 %d 次，请检查目标地址和端口", total))
	}
	if total := n.info.limited.Swap(0); total > 0 {
		r.record("warn", n.key(), fmt.Sprintf("会话容量不足，拒绝了 %d 次新连接", total))
	}
}
