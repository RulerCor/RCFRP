# 构建与归档 / Build and archive

## 版号 / Versioning

版本以 `VERSION` 为准，格式是主版本.次版本.修订号。主版本标识不兼容变更，次版本增加功能，修订号用于兼容修复。0.x 为早期版本，请先备份。存档、组织接入文件、访问文件和更新协议独立标号。每个发布版本使用以 v 开头的注释标签。发布后的标签和发行包不可覆盖。

`VERSION` contains major.minor.patch. Major changes break compatibility, minor changes add features and patches fix compatible behavior. Back up before upgrading early 0.x builds. The library, network file, access file and update protocol are versioned separately. Use an annotated v-prefixed tag per release. Keep published tags and packages immutable.

## 开发 / Development

Go 1.26+ and Git. Build from the repository root. Build products are separate from the working directory used to store agent data.

```sh
mkdir -p dist
go mod verify
go build -tags noweb -o dist/rcfrps ./cmd/rcfrps
go build -tags noweb -o dist/rcfrp ./cmd/rcfrp
SMART_TEST_FRPS="$PWD/dist/rcfrps" go test -tags noweb -count=1 ./...
go vet -tags noweb ./...
```

- `SMART_TEST_FRPS` 指向中继的绝对路径，启用真实回环集成测试。使用 `-race` 需要 CGO 和受支持的 C 工具链。设置 `RCFRP_TEST_VOLUME=1` 可追加大流量独立访客验证，结果只反映本机回环。
- 空出本机端口 17890 后，可设置 `RCFRP_TEST_UPDATE=1` 进行临时签名、程序替换和回滚测试。Windows 交互式会话中设置 `RCFRP_TEST_TRAY=1` 可测试托盘图标注册和移除。
- Point `SMART_TEST_FRPS` at an absolute relay path to exercise loopback integration. Race detection requires CGO and a supported C toolchain. Set `RCFRP_TEST_VOLUME=1` for a larger independent visitor test. Local throughput does not predict WAN capacity.
- Free local port 17890 before setting `RCFRP_TEST_UPDATE=1` for the disposable signed update and rollback test. Set `RCFRP_TEST_TRAY=1` in an interactive Windows session to test tray registration and removal.

### 组织和 Java 协议验证 / Organization and Java wire tests

默认测试会在回环上启动两个独立的组织节点。`TestGitHubThenJoin` 和 `TestRememberGitHubBeforeJoining` 覆盖独立身份、凭证重用、拒绝错误身份与撤销。`TestOwnerJavaFromHub` 在动态测试端口验证专属隧道。`TestResumeInterruptedDownload` 验证断点续传。GitHub 登录使用本地替身，验证权限、配额、注销、跨设备和流量计量。`TestOrganizationJavaOneAddress` 同时发起 30 个模拟 Java 登录并校验双向数据。`RCFRP_TEST_OAUTH_CLIENT_ID` 可选填专用应用的公开 Client ID，仅用于测试设备码申请及等待授权。不会执行真人授权。

The default integration tests start two isolated organization nodes, use a fixture for GitHub and verify saved credentials, cross-organization trust, authorization, reservations, usage and revocation. Download tests exercise interrupted transfers and untrusted checkpoints. An optional independent protocol check uses PrismarineJS on Node 24. It tests login, native transfer and keepalive for versions 766–775. This is a protocol check with synthetic traffic. Actual game capacity and mod compatibility require application-level tests. For an optional pending device grant, supply a public `RCFRP_TEST_OAUTH_CLIENT_ID`.

```sh
npm install --prefix .local/java-compat --ignore-scripts minecraft-protocol@1.68.0 minecraft-data@3.120.0
NODE_PATH="$PWD/.local/java-compat/node_modules" RCFRP_TEST_JAVA=1 \
  go test -tags noweb -v -count=1 -run '^TestOrganizationJavaInterop$' ./cmd/rcfrp
```

### Windows 桌面 / Windows desktop

纯 Go 命令只构建核心。桌面构建需要 Windows x64、PowerShell 7.4+、.NET Framework 4.8 自带的 64 位 C# 编译器与 WPF，以及 GNU windres。运行下列命令可验证桌面操作并生成单文件客户端。构建脚本使用 `noweb,desktop` 编译标签将原生界面嵌入程序。可选图解生成需要 Python、ReportLab、pypdf、Pillow 和本机字体。

The Go-only commands above build the core. For the single-file desktop program use Windows x64, PowerShell 7.4+, the .NET Framework 4.8 x64 C# compiler and WPF, and GNU windres. The script embeds the native shell with the `noweb,desktop` tags. Generating a local illustrated guide is optional and requires Python, ReportLab, pypdf, Pillow and system fonts.

```powershell
./scripts/test-desktop.ps1
./scripts/build-windows.ps1
# dist/dev/RCFRP.exe
# Optional, after generating screenshots with test-desktop.ps1
python scripts/guide.py
```

## 发布 / Release

Windows 构建机需要 PowerShell 7.4+、Go、Git、.NET Framework 4.8、GNU windres 和 Inno Setup 6。只从可信的干净源码构建。同步修改 `VERSION` 和 `CHANGELOG.md` 首节，提交后创建对应注释标签。保留旧的发行目录，使用全新检出打包。签名工具从当前 Windows 用户的 DPAPI 文件加载私钥，并核对源码中的公钥。私钥应单独安全保管，不能进入源码、构建目录、公开归档或发行包。

On Windows use PowerShell 7.4+, Go, Git, .NET Framework 4.8, GNU windres and Inno Setup 6. Build only from trusted clean source. Update `VERSION` and the first changelog section, commit and create the matching annotated tag. Preserve existing distribution directories and use a fresh checkout. The signer loads a DPAPI-protected key for the current Windows user and compares it to the embedded public key. Keep signing material separate from source, output and archives.

```powershell
./scripts/release.ps1 -Compiler 'ISCC.exe' -SigningKey $env:RCFRP_SIGNING_KEY
go run ./cmd/verify dist/release
./scripts/archive.ps1
./scripts/verify.ps1 -Archive 'archives/<version-commit>'
git clone -b main 'archives/<version-commit>/history.bundle' restored
# After publication, from the same release checkout
go run ./cmd/verify --online
```

官方发行使用 `-OfficialInvite <public-login.rcorg>` 固定 GitHub 登录服务。此文件只包含公开地址和证书，可随发行包分发。自建发行可以省略此参数，继续由本组织提供登录服务。

Official builds use `-OfficialInvite <public-login.rcorg>` to pin the GitHub sign-in service. This file contains only public endpoints and certificates. Independent builds can omit the option and choose their own issuer.

独立发行者应在受保护目录中用 `go run ./cmd/sign init <new-key.dpapi> <new-public.txt>` 生成自己的密钥对，两个路径必须不存在。仅在自己的分支中配置自己的 `internal/update/release.pub`、项目标识和发行源。镜像官方签名发行包无需签名密钥。自建中继同样不需要签名密钥。

Independent distributors can use the initialization command above with two unused private-directory paths. Configure a separate public key, identity and release source in the fork. Mirroring official releases and self-hosting relays require no signing key.

分发已签名版本时，可用 `go run ./cmd/verify --mirror-from dist/release next/stable` 验证并生成新目录，详见[组织更新镜像](updates.md)。运行在线校验时使用与最新公开稳定版一致的源码。

To prepare a verified tree from the signed release, run `go run ./cmd/verify --mirror-from dist/release next/stable`. See [organization mirrors](updates.md). Online verification checks against the latest stable version and needs the matching source.

## RCU 模块描述 / RCU descriptor

稳定发行包发布后，在运行中的 RCU 执行 `rcu refresh`，用 `rcu manifest RCFRP` 导出目录。核对目标系统、入口、字节数与 SHA-256 后，更新仓库根目录的 [`rcu.json`](https://github.com/RulerCor/RCFRP/blob/main/rcu.json)。执行 `rcu validate rcu.json`，并在目标平台预览 [客户端方案](https://github.com/RulerCor/RCFRP/blob/main/rcu.plan.json)。避免把记录本包摘要的描述放进该包。

After publishing stable assets, run `rcu refresh` with CORE running, then export `rcu manifest RCFRP`. Check platforms, entry points, lengths and SHA-256 values before updating the root descriptor. Run `rcu validate rcu.json` and preview the client plan on the target platform. Keep the descriptor outside the package whose digest it contains.

[接入规范](https://github.com/RulerCor/RCU/blob/main/docs/modules.md) · [Module contract](https://github.com/RulerCor/RCU/blob/main/docs/modules.en.md)

## 归档和恢复 / Archive and restore

归档存放 Git 分支与标签的完整历史、带签名清单的发行文件、版本、模块清单和测试记录。可在 `dist/validation/` 存放额外的本机构建验证结果。目录只供本地维护，禁止直接上传。每版保留不可变副本，并在独立介质保护可信的校验索引。验证归档后，从 bundle 恢复，检查 HEAD、标签和签名包。v0.2.0 尚无签名，旧档依赖可信校验索引。

The local archive includes branch and tag history, releases, signed manifests, module inventory and test results. Optional validation records belong in `dist/validation/`. Keep archives private. Retain immutable copies and protect a trusted checksum index on separate media. Verify the archive, clone the bundle and compare HEAD, tags and signed packages. The unsigned v0.2.0 archive relies on its trusted index.

实际网络和客户端数据应[单独加密备份](deployment.md)。部署回退时先停止新版本，恢复上一版程序和相同时间点的配置。

[Back up private configuration separately](deployment.md). For recovery stop the new version and restore the previous executable and matching data together.
