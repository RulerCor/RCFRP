# 组织部署 / Organization deployment

## 管理员 / Administrator

1. 每台服务主机生成一份独立网络。节点使用固定 IPv4。每个节点分配两个不同的 TCP 端口，均为 1024–65535。示例控制端口 17443，公网服务端口 25565。在相同中继上增加第二组时更换两个端口。
2. 使用本机面板「组织网络 → 生成部署包」，或在空的受限目录中运行 `./rcfrp -init 192.0.2.10,192.0.2.11 -org Example -control 17443 -public 25565`。示例 IP 需替换。命令行额外输出兼容配置目录。
3. 按输入顺序分发 server-1、server-2 的内容。每个目录仅放到其对应的 Linux systemd 主机，加入下载包中对应 CPU 架构的 rcfrps，然后使用 root 执行以下操作。脚本会创建独立系统账户和服务，遇到同名安装或端口占用会停止。
4. 在主机防火墙和云防火墙放行选择的 TCP 端口。控制端口尽量限制到服务主机出口地址，公网服务端口只允许目标用户群。检查服务状态和外网连通性。端口注册需要主机客户端在线。
5. 令牌和私钥仅供管理员或对应服务主机使用。证书有效期三年，过期前重新生成并迁移。撤销访问时停用对应服务并关闭防火墙端口。泄露后换证和换令牌。

```sh
chmod +x rcfrps
./rcfrps verify -c frps.toml
sh install.sh
systemctl status rcfrp-17443
# Revoke this relay when needed
# systemctl disable --now rcfrp-17443
```

Generate one network per assigned service host. Provide fixed IPv4 addresses and distinct control and public TCP ports. Each additional installation on the same relay needs a new pair of ports. Use the local console or run the CLI example above in an empty private directory. Copy the numbered server directories in input order. Add the matching rcfrps Linux binary and run the commands above as root on systemd. The installer creates a dedicated OS account and unit per control port.

Open both ports in the host and cloud firewalls. Restrict the control port to trusted egress addresses where possible. Share only the client connection file privately. Stop the unit and close firewall rules to revoke access. Rotate credentials after exposure and before the three-year certificate expiry.

## 主机 / Service host

Windows 安装版从开始菜单启动，浏览器打开本机面板。Linux 解包后在独立目录下运行 `chmod +x rcfrp && ./rcfrp`，面板可通过 SSH 本地转发访问。不要向公网转发管理面板。只在可信单用户环境运行，操作系统的其他本机用户可能访问该面板。

通过「加入网络」导入接入文件。新隧道默认暂停。只转发已有访问保护的本机 IPv4 回环服务，应用看到的来源为回环地址。隧道 TLS 保护主机与中继之间的链路，访问者与中继之间的加密由业务协议提供。暂停和归档阻止新连接，现有会话继续。急需切断全部连接时停止客户端。多个入口间切换需重新连接。

可选 Minecraft Java 模式适用协议 766–774，开启服务端 accepts-transfers 并保留正版认证和白名单。其他版本使用直通。请先验证整合包兼容性。

Launch from the Start menu on Windows. On Linux run the agent from a private directory. Use local SSH forwarding for the console on headless hosts. Keep the dashboard on a trusted single-user system. Import the connection file. New tunnels start paused. Forward only authenticated loopback services. Backends see loopback source addresses. Tunnel TLS covers agent to relay only. Use application encryption for public traffic. Pausing and archiving block new sessions. Stop the agent to end all sessions.

Optional Java Transfer supports protocols 766–774 with accepts-transfers enabled. Keep authentication and a whitelist. Check mod compatibility before deployment.

## 备份与恢复 / Backup and recovery

停止客户端，备份工作目录中的 rcfrp-library.json、rcfrp-library.json.bak 和 networks 目录。后者含身份凭据，应加密离线保管。安装版默认目录为当前用户的 LocalAppData 下 Programs/RCFRP。卸载保留生成数据。恢复前先保留原文件，使用同一配置格式版本，必要时把 .bak 副本恢复为主文件名。重启后检查已启用的端口。损坏的配置不会被空白配置覆盖。

Stop the agent and back up both library files and the networks directory. Protect this credential-bearing backup offline. The installer preserves generated data on uninstall. Restore matching schema versions, retain damaged files and copy the backup to the primary name when needed. Check active ports after restart.
