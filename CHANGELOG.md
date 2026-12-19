# RCFRP v0.3.0

## 一键启用与多入口分流

- Windows 安装版支持托盘启停、复制地址和双击接入文件。将管理员提供的 `client.rcfrp` 与安装器放在一起，安装后可直接预览。选择本机应用，一键注册同一网络的多个入口。再次启用时保留原有访问限制。
- 新增 UDP、HTTP 域名分发、HTTPS 透传和可选自动 HTTPS。支持私有 IPv4、本机 IPv6 回环、来源白名单和 PROXY 协议。使用前检查目标应用的认证和加密。
- 通用 TCP 和 UDP 可以生成 `.rcroute` 访问文件。访客运行 RCFRP 后使用固定本机地址，新连接按访客观察到的负载选择入口。单个公网地址只对应指定入口。
- 客户端默认空闲时安装签名稳定版。新装 Linux 中继默认只检查，可改为空闲更新或使用滚动升级脚本。更新失败会尝试回滚。
- v0.2.0 升级请先备份，再手动安装。原有配置和接入格式仍为 1。旧中继需单独安排维护以采用新管理功能。域名、端口授权、DNS 和防火墙由部署者管理。

## One-click tunnels and multi-relay access

- Manage saved tunnels and copy endpoints from the Windows tray. Review a trusted `client.rcfrp` alongside Setup or open it by association. Choose a local service and enable multiple matching endpoints in one click. Resuming preserves access restrictions.
- Publish TCP, UDP, HTTP virtual hosts and HTTPS with SNI passthrough or optional managed certificates. Use private IPv4 targets, IPv6 loopback, source allowlists and PROXY protocol. Secure each application before publishing.
- Import a `.rcroute` file on a visitor device to select paths for new TCP connections or UDP associations using local observations. Direct public endpoints stay independent.
- Agents now support signed stable updates when idle. New Linux relay installations default to checks only. Opt in to idle updates or use the rolling deployment script. Failed starts trigger a rollback attempt.
- Back up and manually upgrade from v0.2.0. Library and network formats remain at version 1. Older relays need separate maintenance for managed updates. Operators manage DNS, listener grants and firewall rules.

[部署 / Deployment](https://github.com/RulerCor/RCFRP/blob/v0.3.0/docs/deployment.md) · [更新 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.3.0/docs/updates.md)

# RCFRP v0.2.0

首个独立发行版。支持组织自建中继，分发独立接入文件，管理多个 TCP 入口。新增本地隧道管理、暂停、归档、单条导入导出和 50 版配置历史。包含可选 Java 登录分流。

First standalone release. Provision self-hosted relays, issue connection files and manage multiple TCP endpoints. Includes a local dashboard, pause and archive controls, profile import and export, 50 revisions of history and optional Java login routing.

- Windows x64 安装版和便携版。Windows x64 installer and portable agent.
- Linux amd64 / arm64 主机程序和中继。Linux agents and relays for amd64 and arm64.
- 配置与接入格式均为 1。Library and network schemas are both version 1.
- Windows 回环集成测试覆盖双节点、故障恢复和通用 TCP。Linux ARM64 为交叉编译，未做实机验收。Windows loopback integration covers dual relays, recovery and TCP. Linux ARM64 is cross-compiled without device validation.

[部署指南 / Deployment](https://github.com/RulerCor/RCFRP/blob/v0.2.0/docs/deployment.md)
