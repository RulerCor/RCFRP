# RCFRP

自建多节点 TCP 内网穿透网络。组织自己管理中继、端口和接入文件，主机用户通过本机面板选择入口、发布服务和恢复配置。访问者直接使用原有 TCP 客户端。

RCFRP lets organizations run their own TCP relays. Administrators issue per-host connection files. Operators choose endpoints, publish local services and restore previous configurations through a local web console. Visitors use their usual TCP clients.

[下载 / Releases](https://github.com/RulerCor/RCFRP/releases) · [部署 / Deployment](docs/deployment.md) · [版本 / Versions](CHANGELOG.md) · [构建与归档 / Builds and archives](docs/build.md)

## 使用 / Getting started

1. 安装 Windows x64 客户端，打开 [本机面板](http://127.0.0.1:17890/)。在「组织网络」生成部署包，输入一组中继 IPv4 和两个不同的 TCP 端口。面板也可以直接加入现有网络。
2. 管理员将每个 `server-N` 目录与匹配架构的 Linux `rcfrps` 放到对应主机。按部署文档安装并配置防火墙。只给指定的服务主机发送 `client.rcfrp`。
3. 服务主机选择「加入网络」。在「隧道管理」新建通用 TCP 隧道，选择本机端口和一个或多个入口。确认目标提供身份验证后启用，复制公网地址给访问者。
4. 需要保留配置时移入归档，取回后默认暂停。版本历史可预览并恢复最近 50 次修改。隧道 JSON 不含中继令牌，仍可能包含节点地址。

1. Install the Windows x64 agent and open the [local console](http://127.0.0.1:17890/). Generate a network with relay IPv4 addresses and two distinct TCP ports, or join an existing one.
2. Place the matching Linux relay binary beside each node's configuration and follow the deployment guide. Send only `client.rcfrp` to the assigned service host.
3. Join the network, save a TCP tunnel and select one or more endpoints. Verify application authentication before enabling public access. Copy an endpoint address for visitors.
4. Archive a tunnel to retain it offline. Retrieved tunnels start paused. Preview and restore up to 50 past revisions. Tunnel exports omit relay credentials but include endpoint addresses.

## 能力边界 / Scope

- 每个中继实例授权一个公网端口。多个入口可转发到同一本机服务，或分别分配给不同服务。通用 TCP 由访问者选择入口，支持服务端先发数据。可选 Minecraft Java 自动模式按发送速率和会话数调度支持 Transfer 的登录。
- 当前面向可信管理员和服务主机，接入文件含长期凭据。每台服务主机需要独立授权的入口。无集中账号、计费、UDP、自动 DNS 或在线迁移。面板为中文，监听本机回环。
- Each relay instance grants one public port. Assign multiple endpoints to one service or split them across services. Standard TCP clients select an endpoint. Optional Minecraft Java login steering uses session counts and measured traffic on compatible clients.
- Designed for trusted operators. Issue separate endpoints for each service host. Connection files contain long-lived credentials. The Chinese console listens on loopback. No central accounts, billing, UDP, automatic DNS failover or live session migration.

## License

[Apache-2.0](LICENSE) · Built on [frp v0.72.1](https://github.com/fatedier/frp/releases/tag/v0.72.1). See [NOTICE](NOTICE).
