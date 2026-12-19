# RCFRP

RCFRP 是面向组织和个人的自建多节点内网穿透工具。管理员在自己的 Linux 服务器上部署中继，使用者在 Windows 桌面选择本机应用，一键启用隧道。可以直接分享公网地址，也可以让多个访客的新连接按负载分配到不同入口。

RCFRP connects local and LAN services to Linux relays you operate. Pick a running application in the native Windows client and publish it in one click. Share a direct address or let the publishing host distribute new TCP connections across relays.

[下载 / Releases](https://github.com/RulerCor/RCFRP/releases/latest) · [部署 / Deployment](docs/deployment.md) · [更新 / Updates](docs/updates.md) · [版本 / Versions](CHANGELOG.md) · [构建与归档 / Build and archive](docs/build.md)

## Windows 快速开始 / Windows quick start

1. 安装 Windows x64 版，需要 .NET Framework 4.8。将可信管理员提供的 `client.rcfrp` 放在安装器旁即可在安装后预览。也可以双击接入文件或拖入桌面窗口。自建组织请先阅读[部署指南](docs/deployment.md)。
2. 核对中继后加入。打开「本机服务」，搜索应用名或端口，检查入口和允许来源，点击「一键启用」。新建快捷隧道默认允许所有来源。敏感服务请先用「配置」限制来源，确认应用有身份验证和加密。
3. 应用还没开时，输入完整端口并「预填端口」，先保存为暂停。以后点隧道开关或托盘菜单即可恢复。关闭窗口后程序留在托盘中。
4. 选择下表中的分享方式。入口注册成功后，仍需从外部网络验证应用。组织接入文件含长期凭据，请勿发给访客。

1. Install the Windows x64 client with .NET Framework 4.8. Put a trusted `client.rcfrp` beside Setup or open it in the desktop window. For a new network, follow the [deployment guide](docs/deployment.md).
2. Review the relays, join and search for your application or port in the service list. Review exposure before enabling. New quick-start profiles accept all sources. Restrict sensitive services and require application authentication and encryption.
3. For an application you plan to start later, search by port and save a paused profile. Resume it with the list switch or tray menu. Closing the window keeps the agent running.
4. Choose a sharing method below. Test from an external network after registration. Keep the private organization file on the assigned publishing machine.

## 分享方式 / Sharing options

| 方式 / Mode | 发布者 / Host | 访问者 / Visitor |
| --- | --- | --- |
| 直接访问 / Direct | 通用 TCP、UDP 或网站，复制一个入口地址。 Share an address for TCP, UDP or a website. | 在原应用中连接该入口。 Use the original application. |
| 多人均衡 TCP / Coordinated TCP | 勾选「多人均衡 TCP」，启用两个以上入口并生成 `.rcroute`。发布端按会话、速率和已预留的位置分配新连接。 Enable two or more endpoints and export a route file. The host considers sessions, throughput and pending reservations. | 使用 RCFRP 0.4.0+ 打开文件并启用访问，把本机地址填入应用。 Open the file with RCFRP 0.4.0+ and connect to the displayed loopback address. |
| 访客选路 / Local selection | 也可将普通 TCP、UDP 入口导出为 `.rcroute`。 Ordinary TCP and UDP listeners also support access files. | RCFRP 根据该设备的负载和建连耗时选路。 Selection uses local load and TCP connection time. |

每条连接使用一条线路。中继故障后，需要重新建立已中断的连接。多人均衡的访问文件带有发布端公开证书，方便访客核对服务身份。它不提供访客登录。普通 TCP 或 UDP 客户端若希望直接连接，选择通用协议。Minecraft Java 登录分流是单独的可选模式。

Each connection uses one path. Reconnect interrupted sessions after a relay failure. Coordinated access files include the host's public certificate for server authentication. Applications remain responsible for visitor sign-in. Choose ordinary TCP or UDP for direct clients. Minecraft Java login transfers are optional.

## 功能与边界 / Features and scope

- **协议**　同号 TCP 和 UDP、HTTP Host、HTTPS SNI 透传、可选自管域名自动证书、IP/CIDR 来源限制、兼容后端的 PROXY protocol、本机 IPv4/IPv6 和私有 IPv4 目标。
- **桌面**　中文 WPF 原生窗口、开关和托盘操作、登录启动、入口会话分布、活动记录、网络与隧道归档、最近 50 版隧道历史、签名更新和失败回滚。
- **部署**　Linux amd64、arm64 中继与无界面客户端。支持 systemd、滚动更新和同工作目录的 `rcfrp -ctl` 命令。客户端不提供网页面板。只在可信机器上保存凭据。
- **范围**　每台发布主机单独授权。当前没有集中租户账号、设备远程控制或计费。公网可用性取决于实际授权、云防火墙、带宽及 DNS。

- **Protocols** include independent TCP and UDP listeners on the same port, HTTP Host, TLS SNI, optional managed certificates, IP/CIDR rules, compatible PROXY protocol backends, IPv4/IPv6 loopback and private IPv4 targets.
- **Desktop** includes a Chinese-language WPF window, tray controls, sign-in startup, live connection distribution, event summaries, archives, 50 revisions, signed updates and rollback.
- **Deployment** supports Linux amd64 and arm64 relays and headless agents, systemd, rolling updates and workspace-local `rcfrp -ctl` commands. No web dashboard is served.
- **Scope** is one trusted grant per publishing host. Central tenant accounts, remote device control and billing are outside this release. Public reachability depends on relay permissions, firewalls, bandwidth and DNS.

## License

[Apache-2.0](LICENSE) · Built on [frp v0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1). See [NOTICE](NOTICE).
