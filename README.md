# Castorice-Clipboard

Castorice-Clipboard 是一个 Windows 剪贴板历史工具。剪贴板监听和本地存储使用 Go，桌面窗口通过 Wails 和 Windows WebView2 呈现 Material Design 3 风格的界面。

从 [GitHub Releases](https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases) 下载 Windows x64 便携包。

## 使用方法

1. 把 ZIP 完整解压到有写入权限的目录，双击 `Castorice-Clipboard.exe`。支持 Windows 10 / 11 x64，需要 Microsoft Edge WebView2 运行时。
2. 应用启动后，复制文字或图片即可在窗口中查看。默认点窗口右上角的 × 会收进系统托盘并继续记录。点击托盘图标可恢复窗口，右键图标选择「退出应用」可彻底退出。图标也可能在任务栏的隐藏图标区。
3. 可按文字或图片筛选，按 `Ctrl+K` 搜索文字。选中记录后可以预览、导出、重新复制或删除。文字导出为 UTF-8 TXT，图片导出为 PNG。
4. 右上角「设置」可打开历史目录、开关开机自启，或把关闭行为改为「退出应用」。开机自启默认关闭，开启后会在当前用户登录 Windows 时启动到托盘。关闭行为保存在 EXE 同级的 `settings.json`。
5. 历史统一保存在 EXE 同级的 `history/clipboard.db`。覆盖旧版 EXE 后首次启动，会将旧版 TXT 和 PNG 历史迁入数据库，并在提交成功后移除已导入的散文件。备份时先退出应用再复制数据库。移动应用时请一并移动历史和设置，并重新注册开机自启。

文字以纯文本保存，每条最多 1 MiB。图片保存为 PNG，每张最多 16 MiB、1600 万像素。文件和文件夹复制会跳过。系统标记为不应记录的剪贴板内容也会跳过。从应用内重新复制历史时，不会重复写入历史。

历史最多保留 500 条且有效内容合计不超过 128 MiB，达到上限时从最早的记录开始清理。数据库复用已释放的空间，文件大小可能大于有效内容。

历史数据库和应用设置留在本机。数据库包含剪贴板原始内容，备份时请妥善保管。

## 构建

在 Windows x64 上使用 `go.mod` 指定的 Go 工具链和 PowerShell。在源码目录运行 `.uild.ps1`，输出位于 `dist`，版本号由 `VERSION` 提供。构建会下载 Go 依赖和 Windows 资源生成工具，页面资源随 EXE 打包。单独运行 `go test ./...` 可检查历史读写和数据处理。

## 许可证

项目采用 Apache License 2.0，见 `LICENSE`。分发包中的 `THIRD-PARTY-LICENSES.txt` 收录了 Go 标准库和第三方依赖的许可证。

维护者发布新版本时参照 [发布与隐私审计](RELEASING.md)。
