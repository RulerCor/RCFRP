# RCFRP

RCFRP 是面向组织和个人的自建多节点内网穿透工具。管理员掌握服务器、端口和凭据。使用者从本机应用列表选择服务，一键启用隧道，在托盘或浏览器管理连接。

RCFRP connects local and private-network services to relays you operate. Administrators control hosts, ports and credentials. Users can pick a running application, publish it in one click and manage it from the Windows tray or a local browser.

[下载 / Releases](https://github.com/RulerCor/RCFRP/releases/latest) · [部署 / Deployment](docs/deployment.md) · [更新 / Updates](docs/updates.md) · [版本 / Versions](CHANGELOG.md) · [构建与归档 / Build and archive](docs/build.md)

## 第一次使用 / First steps

1. 安装 Windows x64 版。将可信管理员提供的 `client.rcfrp` 放在安装器旁，安装后可直接预览，核对组织和入口后加入。也可以双击该文件或拖到[本机面板](http://127.0.0.1:17890/)。首次自建请先阅读[部署指南](docs/deployment.md)。
2. 首次加入后会直接打开本机服务列表，以后点击「从本机选择」。应用未启动时可搜索端口，点「预填端口」保存为暂停。启动后刷新即可找到新服务。核对列出的公网地址和访问保护，点击「一键启用」。默认选择同一网络的同号空闲入口。需要局域网地址、域名或来源限制时选择「配置」。
3. 入口注册后复制地址给访问者。关闭面板不会停止服务。列表开关或托盘右键都能启停隧道，重启后沿用上次状态。
4. 希望普通 TCP 或 UDP 服务使用多个入口时，生成 `.rcroute` 访问文件。访客安装 RCFRP、导入文件并启用，在自己的应用里连接显示的本机地址即可。

1. Install the Windows x64 agent. Open a trusted `client.rcfrp` file or drag it into the [local console](http://127.0.0.1:17890/). Review the relays and join. For a new deployment, start with the [administrator guide](docs/deployment.md).
2. Pick a local service after joining. You can also search for an unused port and save a paused profile before starting the application. Refresh to see new listeners. Review the public endpoints before enabling the service. Quick start groups free matching ports on the same network. Use manual setup for LAN addresses, hostnames or source restrictions.
3. Copy a registered endpoint. Keep the agent running after closing the console. List switches and the Windows tray toggle saved tunnels. Enabled tunnels resume when the agent restarts.
4. For multi-entry TCP or UDP access, share a `.rcroute` file. Visitors can import it into RCFRP and point their application at the displayed loopback address.

## 能力 / Features

| 用途 / Use | 使用方式 / Details |
| --- | --- |
| TCP、UDP | 同号端口独立启停。支持服务端先发数据、本机 IPv4/IPv6、私有 IPv4 目标、IP 和 CIDR 白名单。 Independent listeners, server-first TCP, IPv4/IPv6 loopback, private IPv4 targets and IP/CIDR allowlists. |
| 网站 / Websites | HTTP Host 路由、HTTPS SNI 透传、可选自动 HTTPS。同协议不同域名可共用入口。 Host-based HTTP, SNI passthrough and optional managed HTTPS with multiple names per compatible listener. |
| 分流 / Routing | 访客端按本机观察到的会话、速率和 TCP 建连耗时选路。TCP 建连失败时尝试其他入口，UDP 同一来源保持线路。 Visitor-side selection uses local load and TCP connect time. TCP retries failed dials. UDP preserves source affinity. |
| 管理 / Operations | 服务发现、托盘开关、活动记录、网络与隧道归档、最近 50 版隧道历史、签名更新和失败回滚。 Service discovery, tray controls, activity records, network and tunnel archives, 50 tunnel revisions, signed updates and rollback. |
| 部署 / Deployment | 每个服务主机独立分配中继配置，提供 Linux amd64、arm64 和 systemd 脚本。 Per-host grants, Linux amd64 and arm64 binaries, systemd installer and rolling update script. |

## 边界和安全 / Scope and security

- 普通客户端可直连任意一个公网入口。多入口访问文件需要访客也运行 RCFRP。连接分流不会将单条连接的带宽叠加，也不会在线迁移既有会话。Minecraft Java 登录分流是可选的专用模式。
- 接入文件含长期令牌，限指定服务主机使用。访问文件仅包含名称、协议、入口和格式信息。启用前确认应用自身的认证和加密。控制链路的 TLS 只覆盖中继与主机之间。
- 当前适用于可信管理员和服务主机。没有集中租户账号、设备远程控制或计费系统。客户端面板为中文，本机其他用户可能访问。
- Visitors can use an ordinary application with a single public endpoint. Multi-entry access files require RCFRP on the visitor device. Connections use individual paths and cannot migrate live. Minecraft Java login routing is optional.
- A network file contains long-lived credentials. Share it only with its assigned host. Access files carry a display name, protocol, endpoints and format metadata. Require application authentication and encryption. Tunnel TLS covers the agent-to-relay hop.
- Designed for trusted operators. Central tenant accounts, remote device administration and billing are outside this release. The console is in Chinese and may be accessible to other local users.

## License

[Apache-2.0](LICENSE) · Built on [frp v0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1). See [NOTICE](NOTICE).
