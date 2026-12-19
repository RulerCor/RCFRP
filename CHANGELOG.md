# RCFRP v0.2.0

首个独立发行版。支持组织自建中继，分发独立接入文件，管理多个 TCP 入口。新增本地隧道管理、暂停、归档、单条导入导出和 50 版配置历史。包含可选 Java 登录分流。

First standalone release. Provision self-hosted relays, issue connection files and manage multiple TCP endpoints. Includes a local dashboard, pause and archive controls, profile import and export, 50 revisions of history and optional Java login routing.

- Windows x64 安装版和便携版。Windows x64 installer and portable agent.
- Linux amd64 / arm64 主机程序和中继。Linux agents and relays for amd64 and arm64.
- 配置与接入格式均为 1。Library and network schemas are both version 1.
- Windows 回环集成测试覆盖双节点、故障恢复和通用 TCP。Linux ARM64 为交叉编译，未做实机验收。Windows loopback integration covers dual relays, recovery and TCP. Linux ARM64 is cross-compiled without device validation.

[部署指南 / Deployment](https://github.com/RulerCor/RCFRP/blob/v0.2.0/docs/deployment.md)
