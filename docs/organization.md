# GitHub 组织网络 / GitHub accounts on a self-hosted network

[使用桌面端](#desktop) · [Minecraft Java](#java) · [自建中继](#deploy) · [账号与权限](#roles) · [恢复与限制](#recover) · [English](#english)

[RCU](https://github.com/RulerCor/RCU) · [RCPROXY](https://github.com/RulerCor/RCPROXY) · [RCRemote](https://github.com/Computerization/RCRemote)

**RCU CORE** 可在 Linux x64 / ARM64 运行组织节点。先执行 `rcu up` 和 `rcu install rcfrp-org --as relay-one`。把组织包中该节点的 `node.json` 及配套文件放入 `data/relay-one/`，再执行 `rcu start relay-one`。每个节点使用独立实例名和配置。RCFRP 的组织 Hub 继续管理账号、配额和线路。

**RCU CORE** can supervise organization nodes on Linux x64 / ARM64. Run `rcu up` and `rcu install rcfrp-org --as relay-one`. Place the node's assigned `node.json` and accompanying files in `data/relay-one/` and run `rcu start relay-one`. Use distinct IDs and configurations. The RCFRP organization Hub continues to manage accounts, quotas and routing.

<a id="desktop"></a>
## 发布者只需登录和选应用

**发布者**是在自己电脑上开放服务的人。**访问者**直接在对应应用里使用分享的公网地址。访问者不需要组织身份。只有主动选择专用 TCP 均衡或导入 `.rcroute` 时，访问者才使用 RCFRP。

1. Windows x64 安装器和管理员给的 `organization.rcorg` 放在同一目录。安装完成后预览，也可以拖入桌面端。核对组织名称、标识、节点地址和管理员提供的信息。
2. 点击「登录并接入」。客户端会尝试复制一次性设备码并打开 [GitHub 设备授权](https://github.com/login/device)。剪贴板忙时可以直接输入屏幕上的码，或选中后重试复制。浏览器没有打开时可手动访问官方链接。只在该页面输入本次操作生成的码，确认应用和权限。无需授权仓库、邮箱或写入权限。不要转发设备码。
3. 首次加入默认需要审批。批准后在「隧道 → 发布服务」搜索进程或端口。确认应用可以公开，点击「启用」。可以先配置来源 IP/CIDR。若程序还没启动，输入完整端口后选择预填并保存为暂停。
4. 启用后会回到「隧道」并选中对应的隧道。核对注册结果和本机监听状态，再复制地址。需要更换接入文件或查看中继时，打开「接入与中继」。公开前还需检查云防火墙、主机防火墙、应用认证及外部访问。公网侧流量的加密取决于应用，HTTP 或普通游戏协议不会自动变成 HTTPS。
5. 「账号与用量」显示当前身份、额度和占用。暂停保留端口与名额，归档后释放。设备丢失后可在新设备登录，确认释放原设备的名额。旧端口有可能被重新分配，请停止传播过期地址。

手动新建隧道时，先从按地区分组的列表选节点。节点卡片显示地区和连接状态。点击「公网端口」旁的 ⓘ 查看分配范围。可以手动输入，或点击输入框旁的随机空闲端口图标从 Hub 最新返回的空闲端口里挑选。公网端口在组织内共用，多节点隧道在每台节点使用同一个端口。Hub 在保存时确认并占用端口。如果另一条隧道先占用了同一端口，刷新后重选即可。点击节点旁的双向箭头可保留表单内容，来源限制与 PROXY protocol 在「高级设置」中。套餐限一条隧道时仅支持单节点。支持多节点的套餐可为同一条隧道选同组中继。

### 在桌面端保存账号

- 想先登录时，打开「账号与用量 → 登录 GitHub」。官方客户端已预设统一的 GitHub 登录服务，可直接登录。自建发行可通过安装包随附的公开 `organization.rcorg` 或首次选择受信任的邀请来指定登录服务。登录只保存身份，接入前不会向目标组织申请成员资格或开通隧道。
- 核对 GitHub 账号和应用。授权完成后，窗口会显示用户名和数字 ID。选择「接入组织」，或者打开另一份邀请并确认。信任该登录服务的组织会自动识别账号，并按自己的审批、等级和管理员规则处理。登录凭证过期、已被撤销或换电脑后，需要重新授权。旧版只保存了组织会话，升级会保留会话。要保存独立登录，可以在方便断开连接时退出旧会话再登录一次。
- 「断开组织」停止本机的组织隧道，保留账号与隧道配置。之后接入同一组织时，之前已启用的隧道会尝试重新连接。「退出 GitHub」会同时注销本机的身份凭证和当前组织会话。仅清除本机登录不会远程注销会话。每次操作只影响当前工作目录。
- Windows 用当前用户的 DPAPI 加密工作目录中的 `.rcfrp-account/login`。Linux 使用权限为 0600 的文件。客户端保存的是登录服务签发的凭证。GitHub 访问令牌只用于读取公开身份，随后丢弃。独立登录与组织会话各自有效 30 天，每类每账号最多保留 12 份。账号凭证不能直接调用组织管理接口。

<a id="java"></a>
## Minecraft Java 单地址

**给玩家**　进入「多人游戏 → 添加服务器」，将服主复制的内容原样填入「服务器地址」。保留非默认端口，不要添加 `https://`。只需游戏本身及该服务器要求的模组。无需安装 RCFRP、导入文件、选择线路或登录组织。

**给服主**　使用兼容客户端和服务端。在游戏服的 `server.properties` 里启用 `accepts-transfers=true`，保留 `online-mode=true` 和白名单，重启游戏服。桌面端的「检查服务器设置」及 `RCFRP.exe -minecraft-settings` 只在你点「备份并开启」后修改转移项，并在原目录保留 `.bak`。原配置可能含有管理凭据，请保护备份。工具不会启动、停止或修改穿透服务。

1. 「发布本机服务」会识别由 Java 进程监听的 25565。若使用其他端口或启动器，手选「Minecraft Java 单地址」。同一游戏服在两台以上中继登记同一端口即可参与分流。只开一个入口仍能直达。
2. 等待本机监听且中继注册完成，点击玩家地址旁的复制图标。程序会把第一个就绪的 IPv4 入口转换为 `rcfrp.192-0-2-10.sslip.io` 这类名称，非默认端口自动附加。示例地址不可用。无需配置网站、证书或访问文件。
3. 先用两个外部游戏客户端验证。服务器列表查询走原入口。在新登录阶段，协议号 766–775 的客户端可收到游戏内置的 Transfer 通知并自动改连一次。第二次连接由真实游戏服执行认证、白名单、模组和版本检查。未覆盖的协议保持直达。若模组、代理或服务端不允许转移，选择「Minecraft Java 直通」。
4. 新登录选择分值最低的在线入口。分值为近期平滑下行 Mbps 加上活动会话和临时预留总数的 3 倍，当前入口再减 1 以减少无意义的转移。转移最多预留 5 秒。多人同时加入时能避免全部选中同一空闲节点。单个会话不会跨线路叠加带宽，也不会在游戏中途迁移。
5. 两台带宽相同且负载相近时通常接近均分。实际比例还受大流量会话、掉线和网络状态影响。机房总出口、发布主机上行、服务端算力、账号额度和运营商约束共同决定容量。

**入口可用性**　`sslip.io` 是第三方免费解析，依赖固定公网 IP、服务可用性及本地 DNS 策略，不保证永久。该地址只指向首入口。首入口不可达时，游戏无法先连上来接收转移通知，请临时改发备用地址。组织有自己的域名时，可将其解析到首入口并使用独立的 DNS 健康检查。域名解析缓存有延迟。普通 TCP、UDP 应用没有统一的游戏转移机制。

<a id="deploy"></a>
## 自建一套组织网络

第一台中继兼任 Hub，统一负责 GitHub 登录、权限、节点状态、端口和配额。每个节点独立接受流量。使用相同版本的 Linux amd64 或 arm64 程序，固定 IPv4，带有 systemd、iproute2 及 `/usr/bin/systemctl`。保证系统时间正确。组织主节点需要能访问 `github.com` 和 `api.github.com` 的 HTTPS 服务。

1. 在官方客户端的「账号与用量 → 搭建组织」生成部署包时会预设统一登录服务。填写组织名称、中继 IPv4、Owner 数字 ID、控制端口及服务端口池。可用 `gh api user --jq .id` 查看当前 GitHub 数字 ID。
2. 命令行生成部署包时，使用 `--issuer` 指定管理员核实过的公开登录服务邀请。独立运营登录服务时，在 GitHub 注册 OAuth App 并启用 Device Flow，使用 `--client-id` 传入公开 Client ID。示例使用保留的文档 IP，请替换。控制端口和 17890 必须与业务池分离。

```sh
umask 077
./rcfrps organization bundle --name Studio \
  --nodes 192.0.2.10,192.0.2.11 --control 18443 \
  --pool 20000-20099 --owner "$GITHUB_OWNER_ID" \
  --issuer public-login.rcorg --output organization.zip
```

3. 在可信机器解压。用 `rcfrp -validate-network organization.rcorg` 离线核对组织标识和节点数量。每个 `server-N/` 只发给对应的服务器，将已验证的同架构 `rcfrps` 放在里面。节点配置、部署 ZIP 和备份都含凭据。不要放在公共仓库、共享盘或可被下载的网站目录。向成员只分发 `organization.rcorg`，它包含公开节点地址和固定证书。
4. 在对应的 Linux 主机上以 root 运行下面的命令。安装器拒绝覆盖已有安装。默认签名自动更新，安装时可用 `RCFRP_UPDATE_MODE=notify sh install.sh` 或 `fixed`。服务以独立的 systemd 动态用户运行，节点配置由 systemd 打开后作为标准输入传递。

```sh
cd server-1
chmod 0755 rcfrps
chmod 0600 node.json
./rcfrps organization verify -c node.json
sh install.sh
systemctl is-active rcfrp-org-18443.service
/opt/rcfrp-org-18443/rcfrps update --status
```

5. 在云和主机防火墙放行 TCP 控制端口，确保成员可访问各中继、其他中继可到达主节点。按业务需要放行池中的 TCP 和 UDP。端口池接受逗号分隔的端口或闭区间，例如 `20000-24999,26000-30999` 是 10,000 个端口号。只开放已检查且确有需要的范围。程序只为在线隧道监听，但同一机器上的其他程序也可能使用这些公网端口。
6. 使用 Owner 对应的 GitHub 登录并查看「组织管理」。先用测试服务从外部网络验证。服务端和桌面端采用 TLS 1.3 和固定叶证书。中继间有独立凭据。不会把账号会话发给从节点。组织流量使用复用连接，公网业务入口由中继实际监听。

**无界面客户端**　在权限受限的同一工作目录中运行 `./rcfrp`，另开一个终端执行以下命令。设备码只能用于本人发起的登录。登录状态只在本机查询，避免把包含设备码的输出粘贴到公开日志。发布配置命令见[部署指南](deployment.md)。

```sh
jq '{Action:"login", Network:.}' organization.rcorg | ./rcfrp -ctl organization
./rcfrp -ctl status | jq '.account | {Name, Code, SignedIn, Error}'
./rcfrp -ctl status | jq '.account.Status, .nodes'
printf '%s' '{"Action":"refresh"}' | ./rcfrp -ctl organization
```

如需分步操作，先用 `Action` 为 `github` 的请求选择登录服务并完成设备授权，再用 `login` 接入目标组织。`leave` 保留身份，`logout` 退出两种会话，`cancel` 取消待确认的设备授权。请勿分享包含设备码的状态输出。

### 可选的 Hub 设置

可以在 Hub 的 `node.json` 顶层添加 `Locations`，以 `Network.Nodes` 的顺序从 `0` 开始标注节点。缺省时桌面端使用通用节点名称。添加中继时，将它追加到现有节点列表末尾，沿用已有节点的顺序、地址和固定证书。新版桌面端在组织登录后从 Hub 获取追加的节点，已发出的邀请继续可用。

```json
{
  "Locations": {
    "0": {"Category": "中国大陆", "Region": "上海 1"},
    "1": {"Category": "中国大陆", "Region": "上海 2"},
    "2": {"Category": "中国香港", "Region": "香港"}
  }
}
```

已有自建 Hub 接入官方客户端前需先升级，并将 `RCFRP_GITHUB_ISSUER_FILE` 指向管理员核实过的统一登录服务公开邀请。文件必须允许 systemd 服务读取。新部署包可用 `Issuer` 配置项预设该信任。登录服务能为包括 Owner 在内的数字 ID 证明身份，信任关系由 Hub 的运维人员设置。

每次接入时，客户端只把可复用凭证交给原登录服务。目标 Hub 得到的是绑定自身证书、45 秒有效、仅限一次的交换码。它向预设的登录服务核实身份，按数字 ID 和客户端设备 ID 保存会话摘要，自己决定成员资格、权限和配额。登录服务在 `github-logins.json` 保存身份、到期时间和凭证摘要。撤销组织会话不会删除独立登录，若丢失设备需阻止再次接入，应同时停用该成员。

多节点 Hub 可临时设置 `RCFRP_OWNER_JAVA_PORT=25565`，为当前组织 Owner 保留一个 TCP 入口。默认关闭。该端口必须在普通池外，避开控制端口及 17890，并在参与的中继可用。默认所有中继参与。Hub 可用 `OwnerJavaNodes` 指定节点位掩码，例如 `3` 仅选前两台。它优先占一个隧道名额，遵守 Owner 自定义的带宽和流量额度。提前配置同一端口的云与主机防火墙。修改前先在 Hub 目录离线检查，以下为示例。

```sh
RCFRP_OWNER_JAVA_PORT=25565 ./rcfrps organization verify -c node.json
```

选择维护窗口，为 Hub 服务配置相应的 systemd 环境变量并重启。在 `rcfrps update --status` 中核对 `Organization.OwnerJavaPort`。使用 Owner 账号在开服电脑接入，打开「隧道 → Minecraft Java · 专属」。首次默认暂停，确认本机服务为 `127.0.0.1:25565` 后点击「一键启用」。同时只能有一台设备的会话占用这些入口。旧程序若仍占同一端口，需要先安排切换。暂停保留授权，移除 Hub 设置并重启后取消保留。组织普通成员继续按端口池分配。

### GitHub 登录遇到超时

Hub 对 GitHub 的连接超时会触发重新解析。申请设备码、读取公开身份遇到临时故障时可再请求一次。每一步有总时限。授权令牌的交换按 GitHub 的轮询间隔进行。遇到限流请稍后重试，证书验证失败时请检查系统时间和根证书。若持续超时，请从 Hub 所在网络检查 `github.com` 和 `api.github.com` 的 HTTPS 连通性。请勿将设备码、令牌或配置私钥放入工单。

可选设置 `RCFRP_GITHUB_WEB_IPS` 只需配在 Hub 服务进程中。系统解析的地址持续超时时，可以填入从可信网络确认的 `github.com` 公网 IPv4，以逗号分隔，最多三个。先用系统解析，连接失败时尝试备用地址。程序始终验证 `github.com` 的 TLS 证书。此设置不改变系统 DNS、个人资料 API 或显式代理地址。地址可能变化，请定期复核，过期后移除。保持未设置即可使用系统解析。

### 管理 Hub 和节点

在桌面端「组织管理」点击「节点」。每台中继每 8 秒向同一个 Hub 汇报版本、登记隧道数、会话和进程启动后的双向流量。Hub 按本机收到报告的时间判断状态，24 秒没有新报告后显示心跳超时。「刷新状态」可以重新读取数据。节点状态与应用公网可达性需要分别核实。

Owner 可暂停某一台节点的新隧道注册。已有登记仍接受应用连接，断线后会等到恢复接入再注册。该操作写入管理记录，重启后仍生效。它不会关闭 Hub 的登录或授权服务。维护前请通知使用者并等待业务连接结束。运行 `rcfrps update --status` 可在本机查看节点角色和连接情况，Hub 还显示在线节点总数。

<a id="roles"></a>
## 账号、权限与流量

- GitHub 设备授权只请求公开身份。主节点向 GitHub 读取数字 ID 和用户名，之后丢弃 GitHub 令牌。组织以数字 ID 判断身份，改名不会转移权限。组织角色由本部署保存，GitHub 组织或仓库角色不会自动同步。
- 首次加入默认待批准。Owner 可开启新成员自动批准，也可恢复审批。开启后持有邀请且能完成 GitHub 授权的人均可加入。Owner 由部署配置固定。管理员和 Owner 才能看到管理页，服务端逐次检查权限。
- 管理员能审批普通成员、分配普通或 VIP 等级、停用、撤销会话和回收端口。只有 Owner 能改变管理权限、调整各等级额度和新成员策略。管理员仍使用自己的普通或 VIP 额度。保留最近 200 条管理记录。
- 默认普通用户每条隧道 10 Mbps、1 条、每月 100 GB。VIP 为 25 Mbps、2 条、500 GB。Owner 默认三项均为 0，表示不设套餐限制。每个账号跨设备合计。多节点同一条隧道使用一个公网端口号，只占一个名额。每个端口号仅分配给一条组织隧道。
- 所有入口、连接和方向共享每条隧道的速率，令牌桶允许短时突发。主节点按 UTC 自然月记录公网侧双向业务数据，1 GB 等于 10 亿字节。运营商统计还可能包含协议开销。正常关闭会退回未用的预留量，异常中断可能保留最后一段预扣量。流量用尽时停止向该账号发放额度。
- 降级超额时优先保留最早分配的隧道。其余配置留存，可逐条归档。撤销会话、变更额度或禁用后，在线隧道会在下一轮授权核对中断开或重新连接，正常心跳间隔 3 秒。禁用时保留名额，永久释放需回收端口。
- 组织会话有效期 30 天，每个账号最多 12 个有效设备会话。Windows 使用当前用户的 DPAPI，Linux 使用权限为 0600 的文件。保护工作目录。退出登录会让该会话失效，重新登录同一账号可使用原配置。「仅清除本机登录」无法远程吊销会话。

<a id="recover"></a>
## 运行边界与恢复

主节点是本版的集中授权点。它不可用时无法登录、核发端口或续领配额，已连接的托管隧道也会在续期失败后关闭。请监控它的健康情况并保留可恢复的备份。单个工作目录可保存 256 条配置，包含归档项。默认 256 个并发工作槽由各种会话共享。组织可按需部署多台发布主机。账户套餐上限、程序资源和网络容量分别生效。

- **组织备份**　在维护窗口暂停相关服务并确认没有活动会话。加密备份每台的 `/opt/rcfrp-org-<port>/node.json`、`update.json`、邀请和主节点 `/var/lib/rcfrp-org-<port>/` 的内容，包含 `organization.json`、`github-logins.json`（如有）与 `traffic/`。备份自定义的 systemd 环境配置和可选登录服务文件。注意 systemd 动态用户目录可能是符号链接。备份实际内容，并保留访问权限。不要导入其他组织的账号文件。
- **恢复**　保留故障现场，停服务后用同一组织、证书、节点顺序、端口、版本和匹配的状态恢复。确认文件权限，先启主节点再启动其他节点。用 `update --status`、管理员登录、当前流量、端口分配和外部连接核对结果。证书有效期三年，过期或更换公网 IP 前安排重新签发、重新分发邀请和迁移。新建部署包会更换信任根。
- **客户端备份**　退出程序后备份配置库、网络、更新策略及发布证书目录。原始登录文件包含设备会话，不应传给他人。换电脑请重新登录并确认已释放或迁移旧入口。恢复历史时只恢复当前账号及独立网络可见的项目，端口仍要重新获批。游戏世界和应用数据由应用自行备份。

<a id="english"></a>
## English

**Saved GitHub sign-in** works before enrollment. The official client has a built-in sign-in service. Independent builds can use a trusted invitation for sign-in. Choose sign in first, then connect, or sign in and join from an invitation. A busy clipboard leaves the code selectable. You can still open the official page and type the code. Disconnecting keeps the personal login while stopping managed tunnels. Previously enabled tunnels can reconnect on rejoining. Sign out to invalidate both credentials on this device. A local erase alone cannot invalidate server records. Older organization sessions are preserved and need one new authorization to save a separate identity.

**Choosing a relay and a public port.** The tunnel editor shows relay locations and connection status. After selecting relays, enter an available port from the organization pool or ask the editor to pick one at random using a fresh Hub snapshot. All selected relays use the same organization-wide port. The Hub reserves it atomically when you save. Hub operators can set `Locations` in `node.json` using zero-based node indices. Existing invitations continue to work when the Hub appends relays and preserves the address, certificate and order of the original nodes.

**Operating a shared login service.** An existing self-hosted Hub needs an update and `RCFRP_GITHUB_ISSUER_FILE` pointing to the verified public issuer invitation to accept sign-in from the official client. A new deployment can set this with the `Issuer` config field. The Hub trusts the issuer for all identities, including the Owner. The desktop sends its reusable credential only to the sign-in service. A destination receives a one-use grant bound to its certificate for 45 seconds. The Hub records the numeric GitHub ID, device ID and a session digest. Personal credentials and organization sessions have separate 30-day lifetimes and 12-session caps. To deny re-entry after device loss, disable the member as well as revoking sessions.

**A temporary Owner reservation** can be enabled on a multi-node Hub with `RCFRP_OWNER_JAVA_PORT=25565`. Select a free TCP port outside the pool and control ports. Check the setting offline with `organization verify`, then restart the Hub during maintenance with the same environment. This counts as one prioritized slot and respects custom limits. Only the Owner sees the paused preset. Start on the publishing computer with the game listening on `127.0.0.1:25565`. Only one Owner session can publish it at a time. Stop before switching computers. Remove the setting and restart to withdraw it.

**Players and visitors** use a normal address in the application. In Minecraft Java, paste the full shared value into Multiplayer including any nonstandard port. The publisher can choose Java single address in the service list. A Java process on port 25565 is recognized automatically. Use the host tool or `RCFRP.exe -minecraft-settings` to preview the selected `server.properties`, back it up, enable `accepts-transfers=true` and restart the game server. Keep online authentication and an allowlist. Check the specific server, mods and login plugins. Players need only their game and required mods.

For Java protocols 766–775 the publishing host scores each registered path by smoothed downstream Mbps plus three times the number of active and pending sessions, with a one-point preference for the current path. A native transfer reserves a slot for five seconds. Status pings, transfer reconnects and unknown protocol versions stay on the incoming relay. Existing sessions remain on a single link. A generated `sslip.io` address depends on external DNS and the first relay. Use a replacement address if that relay fails. Generic TCP and UDP clients may always use an individual direct endpoint. Optional `.rcroute` routing requires RCFRP on the visitor device.

**Administrators** prepare Linux relays with stable IPv4 addresses and systemd. The official desktop deployment wizard configures the shared login service. The bundle CLI also supports `--issuer`. To operate an independent sign-in service, register an OAuth App for device flow and supply its public Client ID. Set the numeric owner ID in both cases. Protect the private ZIP and put only the matching `server-N/` and verified relay binary on each server. Install the primary first. Allow the control TCP port and required application ports in both firewall layers. See [the installation commands](#deploy).

Share `organization.rcorg` with publishers. It contains node addresses and pinned certificates. Publishers review it in the Windows client and enter the device code only at [GitHub](https://github.com/login/device). The coordinator requests public identity only, reads the numeric ID and login, and discards the GitHub token. Membership and roles are local to this deployment. By default, new accounts require approval. Only owners can change plans, assign administrators and enable automatic approval. Administrators can approve members, set plans, disable accounts, revoke sessions and reclaim assignments. Keep the last 200 audit entries. Device sessions last 30 days with up to 12 per account. Windows uses user-bound DPAPI and Linux uses mode 0600.

**Troubleshooting sign-in**. On a connection timeout the Hub resolves the original GitHub hostname again. Initial challenges and public profile lookups get one extra attempt on transient errors within a fixed time limit. Token polling follows GitHub's interval. Check time, trust roots and connectivity to `github.com` and `api.github.com` from the Hub. Keep codes and tokens out of logs and support requests.

If a resolver repeatedly returns an unreachable address, an operator can set `RCFRP_GITHUB_WEB_IPS` on the Hub service only. Use up to three comma-separated public IPv4 addresses verified for `github.com`. The system resolver comes first. Additional TCP destinations are used on failure with the original GitHub TLS name and certificate checks. They do not replace the system DNS configuration, profile API or explicit proxy. Recheck the addresses periodically and remove obsolete entries. Leave unset for normal DNS.

**One Hub** manages every node. The first node accepts authenticated relay reports every eight seconds. The desktop administration view lists the last report, version, sessions, listeners and bytes since startup. A report expires after 24 seconds. A missed report does not prove an application outage. Owners may pause new tunnel registrations per node. Existing registrations still accept traffic. Reconnection waits for resumption. This setting survives restarts and does not stop Hub authorization. Run `rcfrps update --status` locally to review the Hub or relay connection summary.

**Limits** apply across devices. Standard starts at 10 Mbps per tunnel, one tunnel and 100 GB/month. VIP starts at 25 Mbps, two tunnels and 500 GB/month. Owner limits default to zero for unlimited. Administrators keep their own plan. A managed tunnel shares one port across relays. Pausing retains its slot. Archiving releases it. Members may release their own lost-device ports. A shared token bucket covers all paths, connections and directions of a tunnel. Short bursts are possible. Monthly traffic counts both directions in decimal GB and resets on the UTC month boundary. Crashes can leave the last reservation charged. On downgrade the oldest assignments retain priority. The normal authorization heartbeat is three seconds.

**Operations** require the coordinator for login and lease renewal. Its outage can interrupt all managed tunnels. A local workspace holds up to 256 profiles and shares 256 work slots. Plan capacity, network throughput and these implementation limits are independent. In a maintenance window, stop the services and encrypt backups of each `node.json` and `update.json`, the invitation and the primary state directory including the account database, login records, custom systemd settings, optional issuer file and traffic records. Preserve the actual contents of systemd state directories. Restore the same identity, version, addresses, order and ports before starting the primary and then followers. Plan ahead for three-year certificate expiry. Keep agent workspaces private. Session files are device credentials. Recover on a new machine by signing in again and checking old assignments. See [updates](updates.md) and [workspace recovery](deployment.md).
