# RCFRP

在自己的 Linux 中继上搭建分布式内网穿透网络。发布者在 Windows 原生桌面端用 GitHub 登录，选择本机应用，一键启用。普通访客直接使用应用地址。Minecraft Java 玩家只需要在游戏里填一个服务器地址。

Run a distributed relay network on your own Linux machines. Publishers sign in with GitHub in the native Windows client and enable local services in one click. Visitors can use their own applications. Minecraft Java players share one server address.

[下载 / Releases](https://github.com/RulerCor/RCFRP/releases/latest) · [组织部署 / Organizations](docs/organization.md) · [协议 / Protocols](docs/deployment.md) · [更新 / Updates](docs/updates.md) · [版号 / Versions](CHANGELOG.md) · [开发与归档 / Build and archive](docs/build.md)

**RC 系列 / RC family**　[RCU](https://github.com/RulerCor/RCU) · [RCPROXY](https://github.com/RulerCor/RCPROXY) · [RCRemote](https://github.com/Computerization/RCRemote)

## 用 RCU 统一部署 / Deploy with RCU

[RCU CORE](https://github.com/RulerCor/RCU/blob/main/docs/deployment.md) 可按角色安装和管理 RCFRP。Windows x64 与 Linux x64 / ARM64 提供发布客户端 `rcfrp`。Linux 另有组织节点 `rcfrp-org` 和独立中继 `rcfrp-relay`。在中央 RCU CORE 的「部署」中，可以给 CORE 所在机器或任意已登记的 RCU 节点分配角色。运行 `rcfrp-org` 前，在对应目标准备组织签发的 `node.json`。从 v0.10.1 起，服务器角色必须由 RCU v0.2.0 或更新版本启动。已有节点迁移时沿用组织身份、地址和数据目录。

[RCU CORE](https://github.com/RulerCor/RCU/blob/main/docs/deployment.en.md) manages the `rcfrp` publishing client on Windows x64 and Linux x64 / ARM64. Linux also supports the `rcfrp-org` organization node and `rcfrp-relay` standalone relay. One deployment plan can assign roles to the CORE host and its enrolled RCU nodes. Place the organization-issued `node.json` on each target before starting `rcfrp-org`. Starting with v0.10.1, server roles require RCU v0.2.0 or newer. Migrating servers retain their organization identity, addresses and data.

```sh
rcu up
rcu install rcfrp
rcu start rcfrp
```

Windows 可用 `rcu show rcfrp` 打开客户端。发布客户端只允许一份进程占用端口 17890。服务器角色应先安装，再把节点配置放到实例目录并启动。[模块描述 / Descriptor](https://github.com/RulerCor/RCFRP/blob/main/rcu.json) · [客户端方案 / Client plan](https://github.com/RulerCor/RCFRP/blob/main/rcu.plan.json)

On Windows, `rcu show rcfrp` opens the client. Only one publishing client can own port 17890. For server roles, install first, place the node configuration in the data directory and then start.

## 开始使用 / Start here

从 RCFRP v0.10.2 起，可以在「账号与用量 → 输入组织码」使用与 RCRemote 相同的 RCU 组织码。核对组织后登录 GitHub 并申请加入。[RCU 组织码说明](https://github.com/RulerCor/RCU/blob/main/docs/deployment.md#发布组织码)

Starting with RCFRP v0.10.2, open the account page and choose **输入组织码** (Enter organization code) to use the same RCU code as RCRemote. Review the organization, then sign in with GitHub and request access. [Shared organization code](https://github.com/RulerCor/RCU/blob/main/docs/deployment.en.md#publish-a-shared-organization-code)

1. **管理员**　在「账号与用量 → 搭建组织」创建独立部署包。按[组织部署指南](docs/organization.md)安装各节点。只向发布者分发 `organization.rcorg`。
2. **发布者**　将邀请与 Windows x64 安装器放在同一目录，或直接把邀请拖进客户端。核对组织后点「登录并接入」，或在「账号与用量」先登录 GitHub，稍后再接入。首次在 GitHub 官方页确认，Windows 加密保存登录凭证。接入信任同一登录服务的组织时自动识别数字身份。获批后在「隧道」点击「发布服务」，按进程或端口选择程序。Windows 需要 .NET Framework 4.8。
3. **一键启用**　确认可以公开后再启用。快捷隧道默认接受所有来源，敏感服务请先点「配置」，限制来源并启用应用自身的认证与加密。应用未启动时也能预填端口并保存为暂停。关闭窗口后程序留在托盘。
4. **访问者**　使用发布者复制的地址，在原应用里直接连接。组织登录仅用于管理网络和发布服务。请从其他网络实际验证目标应用。

1. **Administrators** create an organization bundle, deploy the numbered nodes using the [organization guide](docs/organization.md), and distribute only `organization.rcorg` to publishers.
2. **Publishers** put that invitation beside Windows x64 Setup or open it in the desktop client. Verify the organization and choose sign in and join, or sign in first from the account page. Confirm on GitHub once. Windows protects the saved credential. Organizations trusting the same login service can then recognize your numeric ID. After approval, find your application by name or port. Windows requires .NET Framework 4.8.
3. **Enable** a service when it is safe to expose. Quick publishing accepts all sources. For sensitive services configure an allowlist, authentication and encryption first. You can prefill a port and save a paused profile. Closing the window keeps the agent running.
4. **Visitors** enter the shared address in their application. GitHub sign-in is for publishers and administrators. Verify the actual application from an external network.

## 地址与分流 / Addresses and routing

| 方式 / Mode | 发布者 / Host | 访问者 / Visitor |
| --- | --- | --- |
| Minecraft Java 单地址 | 自动识别 Java 的 25565 或手选此模式，确认开启转移，点击玩家地址旁的复制图标。 Choose Java single address, enable transfers and copy the address. | 在「多人游戏 → 添加服务器」粘贴地址即可。 Paste the same address in Multiplayer. No RCFRP installation or GitHub login. |
| TCP、UDP、网站 / Direct | 复制已注册的入口地址或网站链接。 Copy a registered address or URL. | 直接连接该入口。 Use the original application. |
| 客户端均衡 TCP / Coordinated TCP | 选两个以上入口，导出 `.rcroute`。 Select two or more endpoints and export a route file. | 此可选模式需要 RCFRP 0.4.0+。 This optional mode requires RCFRP 0.4.0+ on both sides. |
| 访客选路 / Local selection | 普通 TCP 或 UDP 也可导出访问文件。 Ordinary TCP and UDP can also export route files. | RCFRP 按本机观测到的负载和耗时选路。 RCFRP selects a path using local observations. |

Java 协议 766–775 可在新登录时按入口下行速率、活动会话和预留名额自动分流。服主可通过玩家地址区的设置图标备份并启用 `accepts-transfers=true`，重启游戏服生效。继续使用正版验证和白名单。其他协议版本留在首入口。每条连接使用一条线路。自动生成的 `sslip.io` 地址依赖第三方 DNS，首入口离线时需要改发备用地址。[单地址说明](docs/organization.md#java)

Java protocol versions 766–775 can transfer new logins based on downstream load, active sessions and pending reservations. Back up and enable `accepts-transfers=true` in the host tool, then restart the game server. Keep online authentication and an allowlist. Other versions stay on the first relay. Each connection uses one path. Generated `sslip.io` names depend on third-party DNS. If the initial relay fails, distribute a replacement address.

## 一个 Hub 管理所有节点 / One Hub for the fleet

部署包的第一台节点兼任 Hub。管理员登录桌面端的「组织管理」，点击「节点」即可核对各中继的在线状态、版本、隧道数、会话和本次启动后的流量。Owner 可单独暂停某台中继的新隧道接入，现有登记继续转发。成员使用同一份组织邀请。每个组织拥有独立的账号库和证书。

The first node also serves as the Hub. Administrators use the desktop node list to check relay availability, version, registered tunnels, sessions and transferred bytes since startup. Owners can suspend new registrations on an individual relay while existing tunnels continue to serve. Each organization has its own account database, certificates and invitation.

## 账号与配额 / Accounts and limits

| 默认等级 / Default plan | 每条隧道 / Per tunnel | 隧道数 / Tunnels | 每月 / Month |
| --- | ---: | ---: | ---: |
| 普通用户 / Standard | 10 Mbps | 1 | 100 GB |
| VIP | 25 Mbps | 2 | 500 GB |
| Owner | 不限 / Unlimited | 不限 / Unlimited | 不限 / Unlimited |

Owner 可单独修改三档。管理员权限与等级独立。组织主节点按 GitHub 数字 ID 执行权限、端口和配额，带宽在同一隧道的中继、方向和连接之间共享。月流量按 UTC 自然月计算，上下行合计。停用隧道保留名额，归档后释放。物理带宽和可用端口仍有上限。

Owners can customize every plan. Administrative roles are independent of subscriptions. The coordinator enforces rights and quotas by numeric GitHub ID. Each tunnel shares bandwidth across relays, directions and connections. Monthly usage counts both directions in UTC calendar months. Paused tunnels retain their allocation. Archiving releases it. Physical bandwidth and available ports still apply.

## 平台和兼容性 / Platforms and compatibility

- 中文 WPF 桌面端支持托盘开关、登录启动、入口会话分布、组织管理、最近 50 版隧道历史和签名自动更新。Linux amd64 与 arm64 支持中继和 `rcfrp -ctl`。客户端没有网页面板。
- 支持 HTTP Host、HTTPS SNI 透传、可选自动证书、IP/CIDR、PROXY protocol 和局域网目标。已有 `client.rcfrp` 独立网络继续使用原有凭据。管理式网络的每条隧道独占一个端口号，独立部署另支持 TCP 和 UDP 同号。
- The WPF client offers tray controls, login startup, live relay sessions, organization administration, 50 revisions and signed automatic updates. Linux amd64 and arm64 support relays and headless agents. The client serves no web dashboard.
- HTTP Host, TLS SNI, optional managed certificates, IP/CIDR rules, PROXY protocol and LAN targets are supported. Standalone `client.rcfrp` deployments continue to use their private grants. Managed tunnels reserve distinct port numbers. Standalone networks can also bind TCP and UDP on the same port.

## License

原创代码 / Original code: [MITNC 1.0](LICENSE) · 上游及派生部分 / Upstream and derived material: [Apache-2.0](LICENSE.frp) · Built on [frp v0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1). See [NOTICE](NOTICE).
