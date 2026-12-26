# RCFRP v0.10.2

- 在「账号与用量」粘贴 RCU 组织码，核对组织和中继后登录 GitHub 并接入。
- 支持在本机控制命令的组织登录请求中提供 `Code`，便于无界面使用。

# RCFRP v0.10.1

- 组织节点和独立中继通过 RCU CORE 统一安装、启动和升级。服务器角色启动时验证 RCU 发放的本地许可。
- Organization nodes and relays use RCU CORE for installation, startup and upgrades. The server roles verify a local launch grant from RCU.

# RCFRP v0.10.0

## 服务收发速率

- 「我的隧道」分别显示本地服务发给访问者和从访问者收到的数据速率，汇总所有发布入口的 TCP 和 UDP 流量。宽窗口下，黄色实线表示发送，蓝色虚线表示接收，两条曲线共用刻度。
- 统计栏内各列垂直居中。连接详情和入口管理也可查看各入口的收发速率。
- 现有配置继续可用，Hub 和中继无需为此升级。

## Service traffic

- My Tunnels now shows how fast published services send data to visitors and receive data from them across all TCP and UDP entries. In wide windows, a solid yellow line shows outgoing traffic and a dashed blue line shows incoming traffic on the same scale.
- The summary bar aligns each column vertically in the center. Connection details and entry management also show both rates per entry.
- Existing configurations remain valid. No Hub or relay upgrade is required.

# RCFRP v0.9.1

## Windows 界面精简

- 隧道详情优先显示可分享的地址。多节点均衡和 Minecraft Java 单地址隧道的入口全部就绪后，可展开「连接详情」查看各线路状态。
- 新建或编辑隧道时，点击字段旁的 ⓘ 查看说明。切换协议时说明会同步更新，按 Esc 可先收起说明，保留当前输入。
- 编辑、刷新和复制地址改用图标，悬停可查看用途。复制域名、导出配置和归档保留文字。
- 隧道配置和网络协议保持兼容，使用 v0.9.0 的 Hub 和中继无需为这次界面更新升级。

## Windows interface

- Tunnel details put the address to share first. For balanced TCP and Minecraft Java single-address tunnels, expand connection details to inspect individual routes once all entries are ready.
- Select ⓘ beside a field to read help alongside the tunnel editor. The explanation follows the selected protocol. Press Esc to dismiss it without losing the draft.
- Edit, refresh and copy-address buttons now use icons with tooltips. Copying a domain, exporting a configuration and archiving a tunnel retain distinct labels.
- Existing profiles and network protocols remain compatible. Hubs and relays running v0.9.0 do not need an upgrade for these desktop changes.

# RCFRP v0.9.0

## Windows 桌面工作台

- 顶部导航给隧道列表和详情留出更多空间。选择隧道后，可以直接查看本机监听状态、允许来源和各入口的会话分布，复制地址或生成访问文件。
- 发布服务时先选发布方式和公网入口，再按进程、端口或协议筛选。编辑隧道时可以更换节点并保留表单内容，按 Esc 可取消编辑。
- 运行记录支持搜索入口或消息，也可以只显示警告。存档与配置历史分区展示，方便核对要恢复的版本。
- 账号用量、组织管理和更新设置采用新布局。本次更新不更改隧道配置格式和网络协议，使用 v0.8.0 的 Hub 无需为界面更新单独升级。

## Windows desktop workspace

- Top navigation leaves more space for tunnels and their details. Select a tunnel to check the local listener, allowed sources and session distribution, copy an address or generate a visitor file.
- Choose a publishing mode and public endpoint, then filter services by process, port or protocol. Switching relays keeps your draft. Press Esc to cancel editing.
- Search events by endpoint or message and filter for warnings. Separate archive and history sections make it easier to review a version before restoring it.
- Redesigned account usage, organization management and update settings. The tunnel configuration format and network protocol are unchanged. This desktop update works with v0.8.0 Hubs.

# RCFRP v0.8.0

## 按地区选节点和公网端口

- 新建隧道时，中继按地区分组，卡片只显示地区和连接状态。更换中继会保留已填内容。
- 选完节点后，可以手动填写公网端口，或从 Hub 的空闲端口中随机挑选。保存时由 Hub 占用端口，同一条隧道在不同节点共用这个端口。
- Hub 可以追加节点。新版桌面端登录组织后会发现新节点，原邀请继续可用。

## Choose relays by location and select a public port

- The tunnel editor groups relays by location and shows their connection state. Switching relays keeps your inputs.
- Enter an available public port or pick a random free port from the Hub. The Hub claims the port on save. The tunnel uses the same port on every selected relay.
- Hubs can append relays. Updated desktop clients discover them after signing in to the organization with an existing invitation.

# RCFRP v0.7.0

## 选节点后填写隧道配置

- 新建时先选单节点或多节点。选完后可以在顶部核对节点和公网端口，点击「更换节点」可保留已填内容。来源限制与 PROXY protocol 收在「高级设置」。
- 套餐最多一条隧道时仅开放单节点。升级后的 Hub 校验发布节点，桌面端会随账号套餐刷新。仅 Owner 可用的 Java 专属隧道通过已保存的专属入口启用。
- 官方客户端内置统一 GitHub 登录服务，接入信任该服务的 Hub 时沿用本机凭证。各 Hub 按 GitHub 数字 ID 识别账号，按设备区分会话，自行管理权限和套餐。已有邀请继续可用。

## Choose relays before configuring a tunnel

- Pick one relay or multiple relays first. The summary shows the chosen relays and public port. Change relays without losing your inputs. Source restrictions and PROXY protocol are in Advanced settings.
- Plans capped at one tunnel allow one relay. Updated Hubs validate the selection, and the desktop editor reflects plan changes. Owners start their reserved Java tunnel separately from the regular node picker.
- Official clients use a built-in GitHub sign-in service. Trusted Hubs recognize the GitHub numeric ID and record a distinct session per device. Each Hub sets its own roles and plans. Existing invitations remain valid.

[组织与玩家指南 / Organizations and players](https://github.com/RulerCor/RCFRP/blob/v0.7.0/docs/organization.md) · [更新指南 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.7.0/docs/updates.md)

# RCFRP v0.6.1

## 一个隧道入口

- 在「隧道」启停或编辑已保存的隧道，并复制访问地址。点「发布本机服务」选择运行中的程序，或手动填写端口。启用后会自动选中对应的隧道。
- 从同一页面打开「接入与中继」，导入组织邀请、查看公网入口或生成自建部署包。
- 已接入组织的用户可以直接更新 Windows 客户端。账号、隧道和邀请继续有效，无需升级节点就能使用新版界面。

## One tunnel workspace

- Use Tunnels to start or edit saved tunnels and copy access addresses. Publish a local service by picking a running app or entering its port. After publishing, the client opens the saved tunnel.
- Open Access and Relays from the same workspace to import invitations, inspect public endpoints or create self-hosted deployment packages.
- Windows clients can use the new interface with existing nodes, accounts, tunnels and invitations.

[组织与玩家指南 / Organizations and players](https://github.com/RulerCor/RCFRP/blob/v0.6.1/docs/organization.md) · [更新指南 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.6.1/docs/updates.md)

# RCFRP v0.6.0

## 先登录 GitHub，再接入组织

- 在 Windows 桌面端登录 GitHub，用当前 Windows 账号加密保存登录凭证。也可从邀请直接「登录并接入」。再接入信任同一登录服务的组织时自动识别数字身份。断开组织可保留登录，退出 GitHub 会撤销本机两种会话。
- 修复剪贴板被占用时授权页打不开的问题。设备码可选中或手动输入。遇到短暂断网时客户端会继续轮询，取消登录会通知登录服务。
- Hub 可为 Owner 预留一条默认暂停的 Java 双入口隧道。只有对应账号能在开服电脑上启用。玩家只需服务器地址。此选项默认关闭，普通组织和现有端口池保持原样。
- 更新中断后可复用同一安装包的完整分段。安装前仍校验签名、长度和整包摘要。升级前先备份，空闲时按中继、Hub、桌面端的顺序升级。原邀请继续有效，旧会话首次保存独立身份需要一次 GitHub 授权。

## Sign in to GitHub before joining an organization

- Sign in from the Windows client and save a user-protected credential. An invitation can combine both steps. Trusted organizations recognize the GitHub numeric ID and assign their own roles. Disconnect to keep the login or sign out to revoke both sessions on this device.
- The GitHub page opens even if another program holds the clipboard. Select the device code or enter it manually. Polling tolerates brief disconnections and the login service receives cancellation requests.
- A Hub can reserve a paused Java tunnel for its Owner across multiple relays. Only the matching account can start it. Players enter one server address. The option defaults to off and leaves regular port pools intact.
- Interrupted updates can reuse complete ranges for the same archive. Manifest signature, size and full digest checks remain mandatory. Back up and upgrade idle relays, the Hub and then desktops. Existing invitations remain valid. Legacy sessions require GitHub authorization once to save a separate login.

[组织与玩家指南 / Organizations and players](https://github.com/RulerCor/RCFRP/blob/v0.6.0/docs/organization.md) · [更新指南 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.6.0/docs/updates.md)

# RCFRP v0.5.1

## GitHub 登录连接恢复与归档还原

- Hub 连接 GitHub 超时时会重新解析官方域名。管理员可选配备用地址。申请设备码和查询公开身份遇到临时网络故障时可自动重试一次。保持 TLS 证书验证，遵守授权轮询间隔，遇到限流、拒绝授权或证书失败时会提示原因。
- 修正从开发归档直接克隆时可能找不到默认分支的问题。既有组织邀请、隧道和套餐设置继续有效。登录修复需要升级 Hub。请先备份，再于空闲时依次升级中继和 Hub。

## GitHub sign-in recovery and archive restores

- The Hub resolves GitHub's official hostname again after a connection timeout. Operators can provide alternate addresses. The device code request and public identity lookup can retry once after a temporary failure. Certificate verification and authorization polling intervals stay in effect. The client reports rate limits, authorization denials and certificate errors.
- Developer archives now include HEAD for a normal clone. Existing invitations, tunnels and plan settings remain valid. The sign-in fix runs on the Hub. Back up first and roll out while idle.

[组织与玩家指南 / Organizations and players](https://github.com/RulerCor/RCFRP/blob/v0.5.1/docs/organization.md) · [更新指南 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.5.1/docs/updates.md)

# RCFRP v0.5.0

## 统一 Hub、GitHub 登录与 Minecraft 单地址

- Minecraft Java 玩家在多人游戏中填入服主复制的地址即可连接，无需安装 RCFRP 或登录组织。支持协议 766–775 的新登录可按会话和下行负载自动分流。其他版本沿原入口直达。服主可用桌面工具备份并开启 `accepts-transfers`，重启游戏服后验证模组兼容性。免费测试域名依赖第三方 DNS 和首入口。
- 一个 Hub 统一管理多台 Linux 中继。Windows 原生桌面端支持 GitHub 设备授权、成员审批、管理员、设备端口回收和中继状态查看。Owner 可暂停节点的新隧道注册、调整各等级额度。新组织默认需要审批。
- 普通用户默认每条 10 Mbps、1 条、每月 100 GB。VIP 每条 25 Mbps、2 条、每月 500 GB。Owner 默认不限。多设备共享名额，同一隧道的节点和上下行共享速率。月流量按 UTC 自然月双向统计。
- 发布者只需组织邀请 `organization.rcorg`。部署包和节点配置需要保密。保留原独立网络及通用 TCP、UDP、网站和可选访客选路。升级前备份工作区。新服务支持签名空闲更新，Hub 不可用时托管隧道的授权续期也会受影响。

## Shared Hub, GitHub accounts and a single Minecraft address

- Java players paste one address in Multiplayer. No RCFRP installation or organization login is required. New logins on protocols 766–775 can follow native transfers based on sessions and downstream load. Other versions stay on the original path. Hosts can back up and enable `accepts-transfers` in the desktop tool, restart the game server and check their mods. Temporary names depend on external DNS and the first relay.
- Manage Linux relays from one Hub. The native Windows client supports GitHub device login, member approval, roles, port recovery and relay status. Owners control new tunnel registrations and plan limits. Approval is required by default.
- Standard starts at 10 Mbps per tunnel, one tunnel and 100 GB/month. VIP starts at 25 Mbps, two tunnels and 500 GB/month. Owner defaults to unlimited. Devices share assignments. All paths and directions share the tunnel rate. Monthly usage counts both directions in UTC.
- Send only `organization.rcorg` to publishers. Keep deployment bundles and node files private. Standalone networks, TCP, UDP, web and optional visitor routing remain available. Back up before upgrading. Managed nodes support signed idle updates and depend on the Hub to renew authorization.

[组织和玩家指南 / Organizations and players](https://github.com/RulerCor/RCFRP/blob/v0.5.0/docs/organization.md) · [独立部署 / Standalone](https://github.com/RulerCor/RCFRP/blob/v0.5.0/docs/deployment.md) · [软件更新 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.5.0/docs/updates.md)

# RCFRP v0.4.0

## Windows 原生桌面与多人均衡

- 原生 Windows x64 窗口支持搜索本机应用、一键启用、拖入文件、关闭到托盘、登录启动和查看入口会话分布。需 .NET Framework 4.8。本版移除网页面板。
- 打开「本机服务」发布通用 TCP、UDP 或配置网站。敏感应用请先限制来源。新建快捷隧道默认允许所有来源。
- 勾选「多人均衡 TCP」并生成访问文件。访客用 RCFRP 0.4.0 或更新版本打开，发布端根据会话和负载分配新连接。普通 TCP 和 UDP 仍能直接分享地址。请妥善备份发布端证书和私钥。
- Linux 主机使用同一工作目录下的 `rcfrp -ctl`。从 0.3.x 升级可保留原配置。回退前保留当前数据，并恢复旧版本和对应备份。

## Native Windows desktop and coordinated TCP

- Find local applications, enable tunnels, drop files, manage startup and view per-relay sessions in the native Windows x64 client. Closing the window keeps the tray running. Requires .NET Framework 4.8. Web controls have been removed.
- Publish TCP, UDP or web services. New quick-start profiles accept all sources. Choose source restrictions first for sensitive applications.
- Enable coordinated TCP and share an access file. Visitors open it with RCFRP 0.4.0 or later. The publisher assigns new connections using live load and session counts. Direct TCP and UDP addresses remain available in their respective modes. Back up publisher certificates and keys.
- On Linux, use `rcfrp -ctl` from the same workspace. Existing 0.3.x configurations carry forward. To downgrade, preserve the current data and restore the old release with its matching backup.

[使用指南 / Quick start](https://github.com/RulerCor/RCFRP/blob/v0.4.0/docs/deployment.md) · [软件更新 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.4.0/docs/updates.md)

# RCFRP v0.3.1

## 更快启用与可靠更新

- 首次加入组织后直接选择本机应用。按进程名或端口搜索，核对入口和访问范围后点「一键启用」。再次使用时直接拨动隧道开关，或在 Windows 托盘右键启停。
- 应用还没运行时，搜索目标端口并选择「预填端口」，可以先保存为暂停。刷新时保留筛选条件，标出新发现的服务。「按原配置启用」会保留原有入口与白名单。
- 更新显示下载量和进度。大包分段传输，短暂中断会自动重试。官方源支持通过 GitHub API 获取发行文件。安装前仍会验证签名和完整文件摘要。
- 管理员可从 GitHub 或本地正式发行包生成经过验证的 HTTPS 镜像目录。配置与接入格式不变。v0.3.0 若因旧版下载超时而无法更新，退出空闲客户端后安装新版，或使用组织镜像。

## Faster setup and reliable updates

- Pick an application immediately after joining your first network. Review the endpoints and exposure before enabling it. Toggle saved services from the console or the Windows tray.
- Prepare a paused tunnel by port before starting an application. Refresh keeps the filters and marks new listeners. Resuming an existing profile preserves its endpoints and source allowlist.
- See download size and progress. Large packages use range requests with bounded retries. GitHub's release API provides a second official download path. Signature and full archive verification still precede installation.
- Administrators can stage a verified HTTPS mirror from GitHub or a local release. Configuration formats are unchanged. If the previous v0.3.0 downloader times out, close the idle client and run Setup or use an organization mirror.

[使用指南 / Quick start](https://github.com/RulerCor/RCFRP/blob/v0.3.1/docs/deployment.md) · [软件更新 / Updates](https://github.com/RulerCor/RCFRP/blob/v0.3.1/docs/updates.md)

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
