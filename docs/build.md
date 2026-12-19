# 构建与归档 / Build and archive

版本以 VERSION 为准，格式为主版本.次版本.修订号。主版本标识不兼容变更，次版本增加功能，修订号用于兼容修复。0.x 为早期版本，升级前先备份；配置格式和组织接入文件独立标号。标签使用 v 前缀。每个版本发布独立清单和 SHA-256 文件。已发布标签和安装包不覆盖。

VERSION is the source for major.minor.patch, with a v-prefixed tag. Major changes break compatibility, minor changes add features and patches fix compatible behavior. Back up before upgrading early 0.x builds. Library and network schemas are versioned independently. Published tags and packages are immutable.

## 开发 / Development

Go 1.26+, Git. Build from the repository root.

```sh
go build -tags noweb -o rcfrps ./cmd/rcfrps
go build -tags noweb -o rcfrp ./cmd/rcfrp
SMART_TEST_FRPS="$PWD/rcfrps" go test -tags noweb -count=1 ./...
go vet -tags noweb ./...
```

Windows 打包使用 PowerShell 7.4+、Inno Setup 6 和 tar。使用干净检出，在本地先提交并创建版本标签。打包脚本使用真实回环中继运行集成测试。归档脚本收集完整 Git 历史、发行文件、版本、模块清单和测试日志。个人配置单独离线保存。检查恢复后的提交和校验和，轮换到其他介质。

Use a clean, committed checkout with a matching local tag. Packaging requires PowerShell 7.4+, Inno Setup 6 and tar on Windows. The release script exercises real loopback relays. Archive history, packages, module inventory and tests separately from private configuration. Verify files against a trusted index and clone the bundle to test recovery. Store another copy off host.

```powershell
./scripts/release.ps1 -Compiler 'ISCC.exe'
./scripts/archive.ps1
./scripts/verify.ps1 -Archive 'archives/<version-commit>'
git clone -b main 'archives/<version-commit>/history.bundle' restored
```

部署回滚时先停止新版本，恢复上一个发行包和同一时间点的配置。不要用较旧的客户端覆写新格式的存档。

For rollback stop the new version and restore the previous binaries and matching data together.
