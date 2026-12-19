# 部署与使用 / Deployment and use

## 先选角色 / Choose a role

- **发布服务**　有管理员提供的 `client.rcfrp` 时，直接安装 Windows x64 客户端。安装器和该文件放在同一目录可在安装后预览。也可以双击接入文件或把它拖到[本机面板](http://127.0.0.1:17890/)。只有确认加入后才连接中继。加入本身不会公开应用。
- **访问服务**　只有 `.rcroute` 的访客可以直接导入，无需组织凭据。只有单个公网地址时，使用相应应用直接连接即可。
- **自建网络**　准备固定 IPv4 的 Linux 主机。使用 amd64 或 arm64 发行包，按下文给每台发布主机单独配置中继。
- **Publish** with a trusted `client.rcfrp`. On Windows place it beside Setup for review after installation, open the file or drag it onto the [local console](http://127.0.0.1:17890/). Joining connects to the relays. You still choose which applications to publish.
- **Visit** with a `.rcroute` file and no organization credentials. Use a single public endpoint directly in your application if preferred.
- **Host a network** on Linux systems with fixed IPv4 addresses. Use the amd64 or arm64 package and separate grants for each publishing machine.

## 一键启用 / Quick start

1. 在发布主机上启动目标应用。选「从本机选择」，按进程名或端口筛选。Windows 读取系统监听表和可见的进程名，Linux 读取本机监听表。列表支持 IPv4 与 IPv6 回环和通配监听。手动设置可指定局域网私有 IPv4 地址。
2. 核对入口、协议和来源范围。常规应用点「一键启用」，默认把同一组织网络的同号空闲入口一起分配。新建快捷隧道允许所有来源。管理或数据服务建议先选「配置」，限制来源并确认应用自身有认证和加密。只在内网使用的应用也可能默认信任本机请求。
3. 已保存的服务可在列表、工作区或 Windows 托盘中启停。「按原配置启用」会保留访问限制。启用状态跨重启保存。本机面板关掉后，客户端仍在运行。
4. 顶部「复制地址」使用第一个已注册入口。多个入口也可单独复制。选择「生成访问文件」可供访客选路。组织网络页保留当前进程最近 64 条汇总运行记录。监控数据按入口与传输协议合计，同一个端口上的多个网站会共享统计。

1. Start the application and pick a service by process name or port. Windows reads listener tables and available process names. Linux reads local socket tables. Loopback and wildcard listeners work with IPv4 and IPv6. Manual setup also supports private IPv4 LAN targets.
2. Check the chosen endpoints and exposure. One-click publishing selects free matching ports in one network and allows all sources for a new tunnel. Configure a source allowlist first for sensitive applications. Require authentication and encryption. Some applications trust loopback requests by default.
3. Use saved switches, the detail view or the Windows tray to start and pause. Resuming reuses existing restrictions. Enabled tunnels resume after restart. Closing the console leaves the agent running.
4. The header copies the first registered endpoint. Copy others individually or export an access file. The network page shows up to 64 recent in-memory events. Counters are per endpoint and transport, shared by virtual hosts on that listener.

### 应用稍后启动 / Prepare a service in advance

首次加入网络后会打开服务列表。若应用还未启动，在搜索框中输入完整的目标端口，选择协议，点「预填端口」并保存。此操作保留一条暂停的隧道，不注册公网入口。应用启动后可切换列表开关。也可以重开「从本机选择」，点击「刷新列表」查看新发现的服务，检查进程、入口和来源限制，再按原配置启用。刷新会保留搜索词、协议和选定的公网入口。

The service list opens after your first network joins. Enter the full target port, select a protocol and prepare a paused profile. No public listener is requested. When the application starts, toggle the saved profile or refresh the picker and check the newly discovered service. Refresh preserves your search, protocol and selected endpoint.

## 管理员部署 / Administrator setup

每台发布主机分配一份网络。为每个中继实例选择独立控制端口和服务端口。每次生成最多 64 个节点。同一客户端所有网络共计最多 128 个公网入口，最多 256 条配置，最多 256 个并发工作槽，供 TCP 会话和 UDP 关联等共用。不提供中心租户隔离。只将网络交给可信的服务主机。

Use one network per publishing machine. Choose distinct control and service ports for every relay installation. Generate up to 64 nodes at once. Each agent supports up to 128 public endpoints across networks, 256 profiles and 256 concurrent work slots shared by TCP sessions and UDP associations. Keep grants with trusted operators. There is no central tenant isolation.

1. 在面板「组织网络 → 生成部署包」下载私有 ZIP，或在空的受限目录中运行下面的 CLI。示例 IPv4 地址需替换。控制端口可选 1024–65535。服务端口可选 80、443 和 1024–65535。服务端口和控制端口不能重复。
2. 按照输入顺序，将每个 `server-N/` 目录单独交给对应 Linux 中继。仅将 `client.rcfrp` 交给指定的发布主机。CLI 还生成兼容的 `client/` 工作目录，两种接入方式选其一。不要把整个部署包交给访客。
3. 在对应 `server-N/` 中放入相同架构的 `rcfrps`。使用具备 systemd、iproute2、账号管理工具和 `/usr/bin/systemctl` 的 Linux。以 root 运行安装命令。脚本检查端口占用、创建独立系统账户和服务。80 或 443 需要绑定低端口权限，安装器按需授予。默认仅检查软件更新。
4. 在主机与云防火墙分别放行所需协议和端口。控制端口只需 TCP，尽量限制到发布主机出口地址。按业务放行相应服务端口的 TCP 或 UDP。未启用的隧道不会注册对外监听。真实可用性还需从外部网络使用目标应用验证。
5. 轮换或撤销时先停止该主机发布，停用对应服务和定时器，并收回防火墙权限。中继证书有效期三年。证书到期前或令牌泄露后，使用新的端口与凭据迁移，再撤销旧授权。不要覆盖正在使用的目录。

```sh
# In a new private directory on the provisioning machine
umask 077
./rcfrp -init 192.0.2.10,192.0.2.11 -org Example -control 17443 -public 20000 -ports 20001,80,443
./rcfrp -validate-network client.rcfrp

# On each relay in its assigned server-N directory
chmod +x rcfrps
./rcfrps verify -c frps.toml
sh install.sh
systemctl status rcfrp-17443
/opt/rcfrp-17443/rcfrps update --status
```

1. Download a private provisioning ZIP from the organization tab or use the CLI in an empty private directory. Replace the documentation addresses. Control ports range from 1024 to 65535. Public ports can use 80, 443 or 1024–65535 and must differ from the control port.
2. Distribute `server-N/` directories in input order. Give only `client.rcfrp` to the assigned publishing machine. The CLI also produces a compatible `client/` directory. Use one enrollment method per grant. Keep the deployment ZIP private.
3. Add the matching Linux `rcfrps` binary to the assigned server directory. Use systemd, iproute2, user management tools and `/usr/bin/systemctl`. Run the relay commands above as root. The script checks port availability and provisions a dedicated system account and unit. It grants low-port binding when needed. The default update policy checks only.
4. Configure both host and cloud firewalls. Limit the TCP control port to the agent's egress addresses wherever possible. Open only the required TCP or UDP service ports. Public listeners register on demand. Confirm connectivity using the real application from an external network.
5. To revoke, stop publishing and disable the corresponding unit and update timer. Close the firewall rules. Rotate to fresh ports and credentials before the three-year relay certificate expires or after exposure. Revoke the old grant after migrating.

## 协议与访问 / Protocols and access

| 方式 / Mode | 适用场景与条件 / Operation |
| --- | --- |
| TCP / UDP | 同号可并存。来源 IP 或 CIDR 以中继看到的地址为准。指定后端支持 PROXY 时才开启。TCP 可用 v1 或 v2，UDP 仅 v2。 Both transports can use the same port. Allowlists match the peer seen by the relay. Enable PROXY only for compatible backends. UDP supports v2 only. |
| HTTP | 按 Host 选择 HTTP 后端，同入口可配置多个域名。重建 X-Forwarded-For 等头。HTTP is routed by Host to a local HTTP server. Names can share a listener. Forwarded headers are rebuilt. |
| HTTPS 透传 / Passthrough | 按 SNI 分流，后端保存对应证书及私钥。SNI selects the backend, which terminates TLS using its own certificate. |
| 自动 HTTPS / Managed HTTPS | 自有域名指向选定的中继，公网 TCP 443 直达中继。阅读并接受订户协议。首个请求触发 Let's Encrypt TLS-ALPN-01 申请，客户端终止 TLS 并转发至 HTTP。域名会出现在证书透明度日志中。 Point an owned hostname to the selected relays and expose TCP 443 directly. Review the subscriber agreement. The first request triggers issuance via TLS-ALPN-01. The agent terminates TLS and forwards HTTP. The hostname becomes public in certificate transparency logs. |
| Java 登录 / Java login | 可选 Minecraft Java 协议 766–774。服务器开启 `accepts-transfers` 并保留正版认证与白名单。其他应用请使用通用协议。 Optional Minecraft Java transfer for protocol versions 766–774. Enable transfers on the backend, keep authentication and an allowlist, and verify mod compatibility. |

- **多入口**　TCP 和 UDP 导出的 `.rcroute` 包含名称、协议、公网入口与格式信息。访客运行 RCFRP 并连接显示的本机地址。按访客本机观察到的会话、速率和 TCP 建连耗时选路。TCP 建连失败时在 7 秒内最多尝试 4 个入口。已发送请求不会重放，已建立连接不会迁移。UDP 保持同源关联，空闲 60 秒后重新选择。UDP 缺少应答时无法可靠判断中继故障。
- **普通客户端**　可直接选择单个公网地址。HTTP 测试域名和「复制域名」依赖 [sslip.io](https://sslip.io/)、固定 IPv4 和访问方 DNS 策略。仅用于临时测试，不保证持续可用。生产域名及 DNS 健康调度由组织提供。
- **数据范围**　中继与发布主机之间使用 TLS。应用自己负责公网段和局域网后端的访问保护。启用、修改和恢复配置前确认入口。暂停停止接受新连接，UDP 关联会结束。需要立即终止已有 TCP 会话时退出客户端。
- **Multi-entry access** files contain name, protocol, endpoints and format metadata. Visitors use RCFRP and connect to a local socket. The visitor chooses paths using local session counts, receive rate and TCP connect time. Failed TCP dials try up to four endpoints within seven seconds. No request replay or live migration. UDP associations expire after 60 idle seconds. Missing replies alone cannot reliably diagnose a UDP failure.
- **Ordinary clients** can choose a direct public endpoint. Temporary test domains depend on sslip.io, a stable IP and resolver policy. Organizations manage production domains and DNS health routing.
- **Protection** covers agent-to-relay transport via TLS. Secure public traffic and any LAN hop at the application layer. Review exposure before enabling, editing or restoring. Pausing blocks new connections and ends UDP associations. Stop the agent to cut existing TCP sessions immediately.

## 网络归档 / Network archives

「组织网络 → 网络管理」可将已导入的网络移入归档。先暂停相关发布隧道并等待已有会话结束。归档会断开本机与该组织中继的连接，接入凭据仍在本机 `networks/archived/` 目录中。取回后须自行重新启用隧道。遇到重复的公网入口，请先处理现有网络的冲突。归档只影响本机。如需撤销授权，请在中继上操作。

In the organization tab, pause all associated tunnels and allow existing sessions to end before archiving a network. Archiving disconnects the local relay clients and keeps credentials under `networks/archived/`. Resolve any duplicate endpoints before restoring. Re-enable tunnels manually after restoration. Revoke credentials on the relay when needed.

## 运行和恢复 / Operations and recovery

Linux 发布主机在受限的可写工作目录中运行 `./rcfrp`。无桌面主机可使用 SSH 本地转发 `ssh -L 17890:127.0.0.1:17890 your-host`。本地面板仅适用于可信单用户机器。请勿直接向公网转发面板。

出现「等待服务」时检查本机应用、端口和地址族。「注册失败」时检查端口授权和占用。已注册但无法访问时，先核对业务协议、主机与云防火墙、来源限制以及 DNS。「组织网络」可以查看汇总记录。

归档会暂停隧道，取回后保持暂停。最近 50 版历史支持预览后恢复。整库恢复会重新应用当时的启用状态。完整备份时先停客户端，然后加密保存工作目录中的 `rcfrp-library.json`、`rcfrp-library.json.bak`、`networks/`、`rcfrp-update.json` 和存在的 `.rcfrp-certificates/`。旧版独立工作目录还要保留 `edge-*.toml` 和证书。Windows 默认位于 `%LOCALAPPDATA%\Programs\RCFRP`。另行保护中继配置、私钥及原始接入文件。恢复到相同格式前先保留现场。原文件损坏时可将备份副本恢复成主文件名，重启并核对启用状态。

On Linux run `./rcfrp` in a private writable directory. Use the local SSH forwarding command above on headless hosts. Keep the console on a trusted single-user machine and off public networks.

For a waiting service check the local application, port and address family. For a registration error check the grant and port conflicts. For registered but unreachable endpoints check the application protocol, both firewalls, allowlists and DNS. Consult the organization tab for recent activity.

Archiving pauses the tunnel. Retrieval leaves it paused. Preview the last 50 revisions before restoring. A restore reapplies enabled states. Stop the agent before making an encrypted backup of the library, backup, networks, update policy and certificate cache listed above. Include standalone TOML and certificate files for legacy setups. Protect relay credentials and original grants separately. Retain damaged files and use a compatible backup to restore the primary library. Check listeners after restart.

[软件更新 / Updates](updates.md) · [构建与归档 / Build and archive](build.md)
