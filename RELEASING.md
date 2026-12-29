# 发布与隐私审计

## 准备

1. 更新 `VERSION`，确保 Git 标签、归档名和 EXE 文件版本对应。正式版本使用 `v<版本号>` 标签。
2. 用 `git status --short`、`git diff --cached --name-only` 和 `git ls-tree -r --name-only HEAD` 核对提交范围。只提交源码、合成测试、构建配置、图标和项目文档。剪贴板内容、数据库、设置、日志、构建缓存、个人配置及旧发行包留在本地。
3. 检查候选提交和即将推送的 Git 历史。用 Gitleaks 等工具做脱敏扫描，同时人工检查源码、测试和配置里的邮箱、个人路径、地址、内部主机和凭据。检查图像元数据、提交者和标签作者、提交说明及发包说明。作者邮箱使用 GitHub 提供的 noreply 地址。对合法的上游许可署名保留原文。
4. 把扫描结果和人工复核结论记入发布说明。只写检查范围、结论和例外，避免贴出敏感值或原始扫描报告。如发现真实密钥，先撤销或轮换，再审查所有待推送的历史和产物。

## 构建与核验

1. 从已审计的干净提交构建。在 Windows x64 运行 `go mod verify`、`go test ./...`、`go vet -tags desktop,production ./...`、`node --check frontend/app.js` 和 `./build.ps1`。对生产构建运行 `govulncheck -tags desktop,production ./...`，记录依赖检查结果。
2. 解包检查 ZIP，确认只包含 `Castorice-Clipboard.exe`、`README.md`、`LICENSE` 和 `THIRD-PARTY-LICENSES.txt`。检查 EXE 内嵌资源、产品版本和可见字符串，排除本机路径及个人信息。功能验收时在临时目录用合成剪贴板数据测试迁移、导出与退出。
3. 构建脚本随 ZIP 生成 `.sha256` 校验文件。通过 GitHub Release 草稿上传，核对远端标签指向已审计的提交，检查资产文件名及 SHA-256，再转为正式发布。
4. 发布后确认链接公开可用、版本和资产正确，将发布页、版本与审计结果记入发布记录。
