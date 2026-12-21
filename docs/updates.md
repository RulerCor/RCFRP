# 软件更新 / Software updates

[RCU](https://github.com/RulerCor/RCU) · [RCPROXY](https://github.com/RulerCor/RCPROXY) · [RCRemote](https://github.com/Computerization/RCRemote)

## RCU 托管的程序 / Programs managed by RCU

使用 CORE 时，发布客户端在实例目录使用 `fixed` 更新模式。保留该设置。先备份数据并安排维护时间，再运行 `rcu refresh`、`rcu upgrade ID` 和 `rcu verify ID`。服务端也应避免多个更新器同时替换同一程序。`rcu rollback` 只恢复上次部署的程序版本和运行配置。以下原生更新流程适用于独立安装。

With CORE, leave the publishing client's update mode set to `fixed`. Back up data and choose a maintenance window before running `rcu refresh`, `rcu upgrade ID` and `rcu verify ID`. Use a single updater per program on servers as well. `rcu rollback` restores the previous program versions and runtime settings. The native update instructions below apply to standalone installations.

## 使用者 / For users

v0.3.0 首次提供自动更新。旧版需手动安装一次。备份工作目录，选择没有活动会话的时间，从托盘退出客户端。在原安装目录升级。便携版保留原有数据目录，只换同平台的程序文件。不要同时启动两份相同的接入配置。

从 0.4.0 起，Windows 使用 .NET Framework 4.8 原生窗口。0.3.x 可原地自动升级并保留已有隧道，关闭旧网页后从托盘打开。首次启动会在工作目录的 `.rcfrp-desktop/` 写入并核对桌面组件。自动更新只替换主程序，补装快捷方式和文件关联请运行新版安装器。

打开「设置与更新 → 修改设置」，按需要选择策略和通道。启动约 10 秒后检查一次，此后每 6 小时检查。检查时只获取公开的版本文件，更新不上传接入配置。下载失败可重新检查。安装会短暂重启程序，网络恢复时间取决于中继和连接状况。

Automatic updates begin with v0.3.0. Install this version manually on older systems. Back up the working directory, wait for an idle window, exit the client and install in place. For portable installs replace the executable and retain the working directory. Run only one instance of a given grant.

From 0.4.0 onward Windows uses a native .NET Framework 4.8 window. Automatic upgrades from 0.3.x preserve profiles. Close any old browser tab and open the window from the tray. The program extracts and checks its desktop component under `.rcfrp-desktop/`. Automatic updates replace the main executable. Run Setup to add shortcuts or file associations.

Open Settings and updates and choose an install policy and channel. The first scheduled check runs about 10 seconds after startup, then every six hours. No local network files are sent to the update service. Retry failed downloads with a manual check. Installation restarts the program briefly. Reconnection time depends on relay availability.

| 策略 / Mode | 客户端 / Agent | systemd 中继 / Relay |
| --- | --- | --- |
| `auto` | 默认。验证、下载、连续空闲 60 秒后安装。 Default, install after 60 idle seconds. | 明确启用后，定时任务在空闲至少 90 秒时安装。 Opt in to install on a scheduled check with 90 idle seconds. |
| `notify` | 检查并提示，用户安排安装。 Check and prompt. | 默认。只检查并记入 systemd 日志。 Default, check and log only. |
| `fixed` | 关闭定时检查，仍可手动操作。 Manual only. | 安装时不启用定时器。 No automatic timer on initial installation. |

- 客户端可取消检查或下载、跳过指定版本、延后 24 小时。手动安装会跳过等待期，仍需结束活动会话并完成桌面中的编辑。保存新设置会清除跳过和延后。
- 官方稳定通道使用 [GitHub 最新发行版](https://github.com/RulerCor/RCFRP/releases/latest)。预览通道在最近 30 个已发布条目中选择最高的语义化版本号，包含稳定版。切回稳定版时等待更新的版本，不会自动降级。
- 组织镜像必须为无用户信息、查询参数和片段的 HTTPS 根目录。每个通道建立 `stable/` 或 `preview/`，放入原始的 `manifest.json`、`manifest.json.sig` 及所需平台的原名压缩包。完整同步并验证后再切换目录。官方二进制仅信任内置公钥。
- Cancel a check or download, skip a version or defer an installation for 24 hours. Finish edits and wait for active sessions to end even when installing manually. Saving settings resets the skip and deferral.
- Stable follows the latest GitHub release. Preview selects the highest semantic version in the most recent 30 published entries, including stable versions. Switching to stable never downgrades.
- Supply an HTTPS mirror root without credentials, query or fragment. Publish an intact `manifest.json`, its `.sig` and the original platform archives under `stable/` or `preview/`. Switch directories only after verifying a complete mirror. Official binaries trust the embedded public key.

## 组织更新镜像 / Organization mirrors

v0.3.1 起，大于 512 KiB 的安装包优先分段下载，同时最多使用 3 路请求。传输中断会在本次任务内重试，普通静态服务器也可直接返回完整文件。每包最多下载 6 分钟，连续 35 秒没有进展时中止该请求。v0.6.0 起，中断或取消后，下一次更新重新获取清单和首段。支持分段的更新源可复用同一大小与摘要对应的已完成后续分段。缓存 `.rcfrp-download.partial` 只存公开包数据和校验信息，成功或整包摘要不符时清除。停机后可手动删除缓存。程序始终要求有效的签名清单、完整大小及 SHA-256。官方源在下载页不可用时可通过 GitHub 官方 API 取回发行文件。自定义更新源不会自动切回官方源。

From v0.3.1, archives over 512 KiB use up to three simultaneous range requests. Transient failures retry during the current transfer. A static server can return the entire archive. Each package has a six-minute budget and each request a 35-second stall limit. From v0.6.0, a retry fetches fresh metadata and the first range. Completed later ranges in `.rcfrp-download.partial` can be reused if the signed size and digest match. The cache contains only public package data and checksums and may be deleted while stopped. Successful verification or a final hash mismatch clears it. Installation always requires a valid manifest signature, length and full SHA-256. The public feed can use GitHub's release API if the download endpoint is unavailable. Custom mirrors never fall back to the public feed.

管理员在可信源码目录执行下列任一命令。目标 `stable` 目录必须尚未存在。第一条同步官方稳定版，第二条从已下载的正式发行文件离线生成。无需签名私钥。

Run either command from trusted source with Go installed. Use a **new** destination directory. The first downloads the latest stable release. The second uses local release files. Neither needs a signing key.

```sh
go run ./cmd/verify --mirror next/stable
# Or, with a complete downloaded release in packages/
go run ./cmd/verify --mirror-from packages next/stable
```

1. 工具会验证原始签名、五个文件的名称、大小和摘要，并校验所需程序可以解包。全部通过才生成目标目录。目录含两个清单文件、Windows 安装器和 ZIP、两个 Linux 包和源码包。不要把下载中的暂存目录对外发布。
2. 在可信 HTTPS 站点发布 `next/stable/` 内的七个文件，例如 `https://updates.example.org/rcfrp/stable/manifest.json`。整批切换站点指向的目录，保留上个版本以便切回。不要修改清单内容或换行符。
3. 客户端的「组织镜像」或中继的 `Source` 只填写 `https://updates.example.org/rcfrp`，选择稳定版。先在测试安装中点「检查更新」，确认版本和签名再扩大部署。此工具只生成稳定通道。

1. The tool checks the original signature, all five names, sizes and hashes and the expected executable entries. Only a complete set is published to the new directory. Keep temporary staging folders outside the web root.
2. Serve the seven files under `next/stable/` on a trusted HTTPS site. Switch the whole directory together. Preserve the previous tree and the exact manifest bytes.
3. For the example above set the mirror root to `https://updates.example.org/rcfrp` and use the stable channel. Check the signed version on a test installation before rollout. The tool only prepares the stable channel.

## GitHub 组织中继 / GitHub organization relays

组织模式的服务和策略分别位于 `rcfrp-org-<port>.service` 及 `/opt/rcfrp-org-<port>/update.json`。安装时默认采用稳定版自动更新。可设置 `RCFRP_UPDATE_MODE=notify` 或 `fixed`。自动检查在启动 15 分钟后开始，每 6 小时触发，另有最长 45 分钟的随机延迟。中继通过本机活动套接字检查 90 秒空闲期，主节点也会参考从节点上报的会话和待处理登录。候选程序会先核对 `node.json`，重启后检查版本、进程和监听恢复，异常时尝试恢复原程序。更新前保护组织数据，主节点中断可能影响全部中继。手动维护时逐台升级从节点，确认恢复后再处理主节点。

GitHub-backed instances use `rcfrp-org-<port>.service` and `/opt/rcfrp-org-<port>/update.json`. The default is automatic stable releases. Set `RCFRP_UPDATE_MODE=notify` or `fixed` at installation if needed. Checks start after 15 minutes, repeat every six hours and add up to 45 minutes of jitter. A local socket reports the 90-second idle condition. The coordinator also accounts for pending logins and reported remote sessions. The updater verifies the node config, checks process, version and listener recovery and attempts rollback on failure. Back up state before upgrades. For a planned rollout, verify followers one at a time before updating the primary.

```sh
cd /opt/rcfrp-org-18443
./rcfrps update --status
./rcfrps update
systemctl list-timers rcfrp-org-18443-update.timer
journalctl -u rcfrp-org-18443-update.service -n 40
```

在已配置 SSH 别名和可信主机密钥的管理机上，可按从节点在前、主节点在后的顺序执行 `sh scripts/rollout.sh --organization v0.6.0 18443 follower primary`。替换版本、端口和主机别名。脚本先检查所有节点，再依次安装，遇错即停。

Use `--organization` for a managed rollout with trusted SSH host aliases. Specify followers first and the primary last. The script checks all nodes before installing and stops at the first error.

## 独立网络中继 / Standalone Linux relays

安装时使用 `sh install.sh`，或明确设置 `RCFRP_UPDATES=auto sh install.sh`。安装器在 `/opt/rcfrp-<控制端口>/update.json` 写入策略。以 root 管理该文件。默认定时器在开机 10 分钟后开始，其后每 6 小时触发，另有最多 30 分钟随机延迟。将策略从固定改为其他策略后需启用定时器。

Install with `sh install.sh` or opt in via `RCFRP_UPDATES=auto sh install.sh`. The administrator controls the root-owned `update.json` in the installation directory. The timer runs after ten minutes of uptime and then every six hours with up to 30 minutes of jitter. Enable the timer when moving from an initially pinned installation.

```json
{"Mode":"notify","Channel":"stable","Source":"","Skip":"","DeferUntil":0}
```

`Skip` 是不带前缀 v 的版本，`DeferUntil` 是 Unix 毫秒时间戳。二者用于定时安装。手动 `--apply` 仍会检查活动会话。下列命令在管理员终端中单独按需运行，端口示例为 17443。

`Skip` is a version without the v prefix. `DeferUntil` is a Unix timestamp in milliseconds. Both apply to scheduled installations. Explicit `--apply` still checks activity. Use individual commands as root as appropriate for the example control port.

```sh
cd /opt/rcfrp-17443
./rcfrps update --status
./rcfrps update
journalctl -u rcfrp-17443-update.service -n 40
systemctl list-timers rcfrp-17443-update.timer
# Optional after changing a pinned policy
systemctl enable --now rcfrp-17443-update.timer
# Explicit installation in a maintenance window
./rcfrps update --apply
```

滚动升级只用于本版安装器管理的节点。预先配置 SSH 别名、核实主机密钥，并为限定的更新命令配置非交互式 sudo。使用 Linux 包中的 `scripts/rollout.sh`。以当前签名版本作为目标。脚本先逐台确认目标版本，再逐台安装。繁忙、版本不符或检查失败时停止。已成功节点保留新版本。

For managed installations, use preconfigured SSH aliases with verified host keys and narrowly scoped noninteractive sudo. The script in the Linux package first checks the requested signed tag on every node and then applies it sequentially. A busy node, version mismatch or failure stops the rollout. Earlier successful nodes keep their versions.

```sh
sh scripts/rollout.sh v0.6.0 17443 node-a node-b
sh scripts/rollout.sh --organization v0.6.0 18443 relay-b hub-a
```

## 校验与恢复 / Validation and recovery

- 清单使用 Ed25519 签名。校验产品、平台、通道、版本、协议、存档格式、包长度与 SHA-256。Windows 使用便携包内的 `RCFRP.exe`，Linux 使用 `rcfrp` 或 `rcfrps`。签名覆盖清单，安装器通过清单中的散列核验。Windows 文件属性中的代码签名是另一种机制。
- 客户端安装助手再次验签，检查程序身份、存档修订号和先前在线的监听。中继检查候选程序、配置、systemd 进程、客户端数与监听数。中继状态来自仅本机可读的 Unix 套接字。升级期间新连接可能短暂失败。
- 启动检查失败时尝试恢复旧程序，失败版本会阻止自动重试。若手动恢复，先停程序，保留现场，将同目录的 `.previous` 备份还原到正确的程序名，Linux 中继恢复为 root 所有且权限 0755。需要时同时还原匹配的配置。请用匹配的旧版备份回退，含多人均衡的配置不能直接交给 0.3.x。启动后检查桌面窗口或 `rcfrp -ctl status`，逐个验证实际入口。
- Ed25519 authenticates the manifest. The updater checks product, platform, channel, version, protocol, schema, archive length and SHA-256. It selects the exact program from the Windows ZIP or Linux tarball. The Setup digest is in the signed manifest. Windows Authenticode is a separate mechanism.
- The agent helper repeats verification, then checks a fresh boot identifier, version, revision and restored listeners. Relays verify the candidate and config, then check systemd PID, version and client/listener counts over a local Unix socket. New connections may briefly fail during restart.
- Failed startup checks trigger a rollback attempt and block automatic retries for that version. For manual recovery, stop the process, retain the failed state, restore the adjacent `.previous` executable with the original name and restore matching data as needed. On Linux restore root ownership and mode 0755 for the relay executable. Restore matching older data when downgrading. Coordinated profiles require 0.4.0 or later. Check the window or `rcfrp -ctl status` and each real service after startup.
