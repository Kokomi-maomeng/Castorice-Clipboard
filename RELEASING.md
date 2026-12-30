# 发布与隐私审计

## 准备

1. 更新 `VERSION`，确保 Git 标签、归档名和 EXE 文件版本对应。正式版本使用 `v<版本号>` 标签。
2. 用 `git status --short`、`git diff --cached --name-only` 和 `git ls-tree -r --name-only HEAD` 核对提交范围。只提交源码、合成测试、构建配置、图标和项目文档。剪贴板内容、数据库、设置、日志、构建缓存、个人配置及旧发行包留在本地。
3. 检查候选提交和即将推送的 Git 历史。用 Gitleaks 等工具做脱敏扫描，同时人工检查源码、测试和配置里的邮箱、个人路径、地址、内部主机和凭据。检查图像元数据、提交者和标签作者、提交说明及发包说明。作者邮箱使用 GitHub 提供的 noreply 地址。对合法的上游许可署名保留原文。
4. 把扫描结果和人工复核结论记入发布说明。只写检查范围、结论和例外，避免贴出敏感值或原始扫描报告。如发现真实密钥，先撤销或轮换，再审查所有待推送的历史和产物。

## 构建与核验

1. 从已审计的干净提交构建。在 Windows x64 运行 `go mod verify`、`go test ./...`、`go vet -tags desktop,production ./...`、`node --check frontend/app.js` 和 `./build.ps1`。对生产构建运行 `govulncheck -tags desktop,production ./...`，记录依赖检查结果。运行 `python scripts/check-version.py`，同步下载链接、安装示例与变更记录。
2. 解包检查 ZIP，确认只包含 `Castorice-Clipboard.exe`、`README.md`、`LICENSE` 和 `THIRD-PARTY-LICENSES.txt`。检查 EXE 内嵌资源、产品版本和可见字符串，排除本机路径及个人信息。功能验收时在临时目录用合成剪贴板数据测试迁移、导出与退出。
3. 构建脚本随 ZIP 生成 `.sha256` 校验文件。通过 GitHub Release 草稿上传三个包及其各自的 SHA-256 文件。核对远端标签指向已审计的提交，检查资产文件名与 SHA-256，再转为正式发布。
4. 发布后确认链接公开可用、版本和资产正确，将发布页、版本与审计结果记入发布记录。

## 多平台补充核验

- 本地试用包与正式版本分开记录。本地试用不创建远端标签、PR 或 Release。Windows、Debian 和 Apple 芯片 Mac 的文件名和版本从 `VERSION` 读取。
- 逐个对 `frontend/*.js` 运行 `node --check`。安装 Playwright 的 Chromium 和 WebKit 后，分别执行 `python tests/ui.py` 与 `python tests/ui.py --engine webkit`。截图只能使用 `tests/fixture.js` 的合成内容。
- Debian 使用 `sh build-unix.sh` 构建，在干净用户目录安装 DEB，核验包清单、动态依赖、菜单入口和数据路径。分别验证 X11 和目标 Wayland 合成器，记录可用的托盘与来源能力。
- Linux 回写必须用包含中文、表情与换行的合成数据，分别比对 `text/plain`、`text/plain;charset=utf-8`、`UTF8_STRING` 和 PNG 的原始字节。检查无 XEmbed 托盘时关闭窗口能正常退出。
- Mac 仅发布 Apple Silicon。使用 Apple 芯片机器或 GitHub Actions 的 `macos-26` 执行 `sh build-unix.sh`。解压后复核 arm64、Info.plist、可执行权限及临时签名。无 Mac 设备时明确标注未做桌面验收、未公证。原生验收另查剪贴板授权、图片、菜单栏、自启和默认应用。
- 原生验收覆盖从旧库副本迁移、分钟边界、短期去重与跨天复制、留存清理确认、后台恢复、导出和退出。原数据库备份不要用旧版覆盖。

## 候选提交与发布后回读

1. 仅在发布获得授权后，将审计通过的候选提交推到 `release/` 分支。`.github/workflows/desktop.yml` 在该分支和 `main` 上检查三端。工作流只读源码，不自动发布。Apple Silicon 产物保留 3 天。Linux 工作流用于回归，正式 DEB 在 Debian 13 amd64 原生构建。
2. 记录工作流运行号和提交 SHA，以 `gh run download <运行号> -n macos-arm64 -D <候选目录>` 获取 Mac 包。不要混用不同提交的产物。将已验证的同一提交快进到 `main`，核对工作流与远程提交。若合并产生新提交，使用新提交重新构建与核验。
3. 发布前创建匹配 `VERSION` 的标签，上传三个原包及各自的校验文件到草稿。若标签已存在且指向不同提交，停止并排查。禁止覆盖既有发布或强推。下载草稿附件，逐个比对发布前的本地哈希。
4. 发布后从公开 Release 重新下载全部附件和 GitHub 自动生成的源码归档。比较包、校验清单和候选文件，验证首页链接、Latest、标签、默认分支、源码清单和版本标识。升级使用原路径并保留用户历史，清理范围只包括已确认的旧程序、旧包与临时构建资料。
