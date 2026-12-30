# Castorice-Clipboard

一个常驻桌面的本地剪贴板历史工具。复制过的文字和图片可以按内容、收藏或时间找回，在列表右侧点一下即可再次复制。

**[下载 v1.1](https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases/tag/v1.1)** · Windows x64 / Debian Linux x64 / macOS Apple Silicon

<!-- github:start -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/workspace-dark.png">
  <img alt="左侧为剪贴板记录和分页控件，右侧为选中内容与操作栏" src="docs/workspace.png" width="100%">
</picture>

[使用与数据](#使用与数据) · [留存设置](#留存设置) · [构建与测试](#构建与测试) · [版本记录](CHANGELOG.md) · [反馈问题](https://github.com/Kokomi-maomeng/Castorice-Clipboard/issues)

<details>
<summary>查看图片网格、图文分栏、时间筛选与主题设置</summary>

| 图片网格与预览 | 分栏独立滚动与翻页 |
| --- | --- |
| ![浏览缩略图](docs/gallery.png) | ![左侧图片与右侧文字](docs/split.png) |

| 按分钟选择时间范围 | 三种显示模式与十组配色 |
| --- | --- |
| ![日历与时分滚轮](docs/range.png) | ![外观与主题色彩](docs/theme.png) |

截图使用合成记录。

</details>
<!-- github:end -->

## 快速开始

| 平台 | 下载 | 使用方式 |
| --- | --- | --- |
| Windows 10 / 11 x64 | [便携 ZIP](https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases/download/v1.1/Castorice-Clipboard-1.1-windows-x64.zip) | 解压到可写目录，启动 `Castorice-Clipboard.exe`，需要 Microsoft Edge WebView2 |
| Debian 13 Linux x64 | [安装包 DEB](https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases/download/v1.1/Castorice-Clipboard-1.1-debian-amd64.deb) | 运行 `sudo apt install ./Castorice-Clipboard-1.1-debian-amd64.deb`，从桌面菜单打开，建议使用 X11 会话 |
| macOS Apple Silicon | [应用 ZIP](https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases/download/v1.1/Castorice-Clipboard-1.1-macos-arm64.zip) | 仅适用于 M 系列 Mac。解压后将应用移至「应用程序」。使用临时签名，未公证，系统可能拦截启动。未做 Mac 桌面实测 |

每个安装包都有同名 `.sha256` 文件，见[发布页](https://github.com/Kokomi-maomeng/Castorice-Clipboard/releases/tag/v1.1)。Windows 可用 `Get-FileHash`，Linux 可用 `sha256sum -c`，Mac 可用 `shasum -a 256 -c` 进行核对。

三端共用界面与历史处理逻辑。默认关闭窗口后收至托盘或菜单栏。在 Windows 和 Linux 单击图标恢复窗口，右键选择「退出应用」停止记录。Mac 使用菜单栏图标。设置里可修改关闭行为和开机自启。桌面不提供托盘时，关闭窗口会退出应用。Linux 后台监听依赖桌面剪贴板事件，Wayland 下可能受限，未验证所有桌面环境。

## 使用与数据

| 操作 | 入口 |
| --- | --- |
| 查找文字 | 点标题栏中间的放大镜，或按 `Ctrl+K` / `Ctrl+F`，Mac 使用 `⌘`。搜索覆盖完整原文，按 Esc 清空并收起 |
| 浏览历史 | 列表显示最多三行文字和图片缩略图。「图片」筛选使用缩略图网格，点图片看原图 |
| 图文分栏 | 选「分栏」，左图右文，分别翻页与滚动。搜索只筛右侧文字，时间范围筛两栏。点卡片时间可切换相对时间 |
| 关闭预览 | 分栏中点一张卡片，在另一栏打开预览。窄窗口会覆盖两栏。点关闭或按 Esc 回到原页和滚动位置 |
| 查看某一分钟 | 打开「时间筛选」，选定日期和时分，点「同一分钟」再应用。起止分钟均包含在内 |
| 再次复制 | 点记录右侧的复制图标，或使用预览底部的「复制」 |
| 看时间与来源 | 点预览顶部时间查看多久前，点旁边的图标查看来源应用 |
| 整理记录 | 点预览顶部的图钉或右键记录可置顶或取消置顶。点星标收藏后，可在「收藏」中集中查看 |
| 导出及查看 | 文字导出为 UTF-8 TXT，图片导出为 PNG。右键图片还可用默认应用打开 |
| 调整外观 | 在「软件设置 → 主题风格」中可预览浅色、深色、跟随系统及十组主题色。取消会恢复原配色 |
| 分页与缩放 | 每页可选 50、100、200 或 500 条，输入页码后回车跳转。点标题栏百分比展开缩放控件 |

同一内容在最近 **2 分钟**内再次复制时，会合并到已有记录、更新时间并在所属分组中前移。超过窗口会保留原记录并新增一条。因此今天重新复制昨天的内容，两个时间点都能找到。置顶记录排在普通记录之前。

图片列表按可见区域读取缩略图。内存缓存仅保存压缩后的预览，最多 32 张且合计不超过 6 MiB，不另建缩略图目录。打开预览、复制和导出均使用原图。

**历史含原始数据，默认不加密。** 应用不提供云同步。单条纯文本上限 1 MiB，PNG 上限 16 MiB 和 1,600 万像素。跳过可识别的文件复制和部分系统隐私标记。应用无法保证识别所有密码或敏感内容。来源只保留可获取的应用名或标识，不记录窗口标题或程序路径。旧记录、系统未提供来源的记录会显示「来源未知」。默认应用查看会在历史目录的 `.viewer` 中创建临时 PNG，约十分钟后或退出时尝试移除。

### 迁移与备份

- Windows 的 `history/clipboard.db` 和 `settings.json` 在 EXE 同级。Debian 默认存放于 `~/.local/share/castorice-clipboard/`，支持 `XDG_DATA_HOME`。Mac 使用 `~/Library/Application Support/Castorice-Clipboard/`。
- 升级前请先从托盘退出旧版并备份数据。Windows 在原目录更新时，仅替换 ZIP 内的四个应用文件。新目录默认从空历史开始。如需带入旧记录，**在第一次打开新目录前**，将已退出的旧版的 `history` 和 `settings.json` 复制到新目录，保留原件。应用可为 v1.0 数据库建立索引，也能迁入旧版命名的 TXT 和 PNG。散文件只在成功提交后移除。
- 备份前请完全退出应用。回退时使用原版本和原备份。v1.0 会执行旧有的 500 条与 128 MiB 限制，请勿用它打开新版数据库。若移动 Windows 便携版，需更新登录自启位置。

## 留存设置

时长和条数**默认都不限**。可只开一项，或同时设置。达到任一限制即清理较早的普通记录，收藏和置顶受保护，且不占普通条数。更改规则将立即删除记录时，会先显示待清理数量。取消最后一个保护标记也可能触发清理。

- 时长按本地日历回推，最多 3,650 天、520 周、120 个月或 10 年。遇到目标月份没有对应日期时，取该月末日。
- 自定义条数可填 1 到 100,000。下表按 30 个使用日、每日有效复制次数估算，供选择预设时参考。粘贴动作本身不会新增记录。

| 使用强度 | 每天复制 | 每月估算 | 建议预设 |
| --- | ---: | ---: | ---: |
| 轻度 | 10–30 次 | 300–900 条 | 1,000 条 |
| 中度 | 30–100 次 | 900–3,000 条 | 3,000 条 |
| 重度 | 100–300 次 | 3,000–9,000 条 | 10,000 条 |
| 高频 | 300–1,000 次 | 9,000–30,000 条 | 30,000 条 |

默认不限时数据库可持续增长，图片较多时尤其要留意磁盘空间。删除后数据库会复用空闲页，磁盘文件大小可能不会立刻减少。

## 构建与测试

使用 `go.mod` 指定的 Go 工具链。界面资源随应用内嵌，运行时无需 Node.js。

- Windows x64 在 PowerShell 运行 `.\build.ps1`。
- Debian 需 `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev libx11-dev dpkg-dev`，运行 `sh build-unix.sh`。
- Apple 芯片 Mac 需 Xcode 命令行工具和 macOS SDK，运行 `sh build-unix.sh`。脚本使用本机临时签名，尚未完成分发签名和公证。
- 产物与校验文件在 `dist/`。版本由 `VERSION` 控制。
- Windows 运行 `go test ./...`，Debian 加 `-tags webkit2_41`。在安装 Python Playwright 和对应浏览器后，可运行 `python tests/ui.py` 及 `python tests/ui.py --engine webkit`。界面测试只用合成数据。

采用 Apache License 2.0。部分主题配色与样式来自 Castorice-WebRuleAnalyzer，遵循 MIT 许可证。第三方许可收录于包内的 `THIRD-PARTY-LICENSES.txt`。

<!-- github:start -->
维护与发布参见 [发布流程与隐私审计](RELEASING.md)。反馈问题时请用合成数据复现，避免附上历史数据库、真实剪贴板内容或未脱敏截图。
<!-- github:end -->
