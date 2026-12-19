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

- `SMART_TEST_FRPS` 指向绝对路径，启用真实回环中继集成测试。Go 竞态测试可加入 `-race`，需要 CGO 和受支持的 C 工具链。
- 空出本机端口 17890 后，可设置 `RCFRP_TEST_UPDATE=1` 执行临时签名、真实程序替换和回滚测试。Windows 交互式会话中可设置 `RCFRP_TEST_TRAY=1` 测试系统托盘图标的注册和移除。
- 面板测试使用 Node.js 22+、Playwright 和 Chromium。浏览器路径可用 `BROWSER_EXE` 指定。测试通过本机临时网络运行。设置 `PANEL_LOAD=1` 追加 30 条并发连接测试及单节点退出后的建连验证。只反映当前机器回环性能。
- Set an absolute `SMART_TEST_FRPS` path for real loopback integration. Race detection needs CGO and a supported C toolchain.
- With local port 17890 free, set `RCFRP_TEST_UPDATE=1` for a disposable signed update, executable replacement and rollback test. Set `RCFRP_TEST_TRAY=1` in an interactive Windows session to exercise tray registration and removal.
- Use Node.js 22+, Playwright and Chromium for console tests. Optionally set `BROWSER_EXE` to the browser path. The additional load test runs 30 connections over local relays, then repeats new dials after one relay exits. It measures local loopback performance only.

```sh
PANEL_LOAD=1 node scripts/panel.test.cjs dist/rcfrp dist/rcfrps
```

## 发布 / Release

Windows 构建机需要 PowerShell 7.4+、Go、Git、GNU windres 和 Inno Setup 6。只从可信的干净源码构建。同步修改 `VERSION` 和 `CHANGELOG.md` 首节，提交后创建对应注释标签。保留旧的发行目录，使用全新检出打包。签名工具从当前 Windows 用户的 DPAPI 文件加载私钥，并核对源码中的公钥。私钥应单独安全保管，不能进入源码、构建目录、公开归档或发行包。

On Windows use PowerShell 7.4+, Go, Git, GNU windres and Inno Setup 6. Build only from trusted clean source. Update `VERSION` and the first changelog section, commit and create the matching annotated tag. Preserve existing distribution directories and use a fresh checkout. The signer loads a DPAPI-protected key for the current Windows user and compares it to the embedded public key. Keep signing material separate from source, output and archives.

```powershell
./scripts/release.ps1 -Compiler 'ISCC.exe' -SigningKey $env:RCFRP_SIGNING_KEY
go run ./cmd/verify dist/release
./scripts/archive.ps1
./scripts/verify.ps1 -Archive 'archives/<version-commit>'
git clone -b main 'archives/<version-commit>/history.bundle' restored
# After publication, from the same release checkout
go run ./cmd/verify --online
```

独立发行者应在受保护目录中用 `go run ./cmd/sign init <new-key.dpapi> <new-public.txt>` 生成自己的密钥对，两个路径必须不存在。仅在自己的分支中配置自己的 `internal/update/release.pub`、项目标识和发行源。镜像官方签名发行包无需签名密钥。自建中继同样不需要签名密钥。

Independent distributors can use the initialization command above with two unused private-directory paths. Configure a separate public key, identity and release source in the fork. Mirroring official releases and self-hosting relays require no signing key.

分发已签名版本时，可用 `go run ./cmd/verify --mirror-from dist/release next/stable` 验证并生成新目录，详见[组织更新镜像](updates.md)。运行在线校验时使用与最新公开稳定版一致的源码。

To prepare a verified tree from the signed release, run `go run ./cmd/verify --mirror-from dist/release next/stable`. See [organization mirrors](updates.md). Online verification checks against the latest stable version and needs the matching source.

## 归档和恢复 / Archive and restore

归档存放 Git 分支与标签的完整历史、带签名清单的发行文件、版本、模块清单和测试记录。可在 `dist/validation/` 存放额外的本机构建验证结果。目录只供本地维护，禁止直接上传。每版保留不可变副本，并在独立介质保护可信的校验索引。验证归档后，从 bundle 恢复，检查 HEAD、标签和签名包。v0.2.0 尚无签名，旧档依赖可信校验索引。

The local archive includes branch and tag history, releases, signed manifests, module inventory and test results. Optional validation records belong in `dist/validation/`. Keep archives private. Retain immutable copies and protect a trusted checksum index on separate media. Verify the archive, clone the bundle and compare HEAD, tags and signed packages. The unsigned v0.2.0 archive relies on its trusted index.

实际网络和客户端数据应[单独加密备份](deployment.md)。部署回退时先停止新版本，恢复上一版程序和相同时间点的配置。

[Back up private configuration separately](deployment.md). For recovery stop the new version and restore the previous executable and matching data together.
