<div align="center">

<img src="resources/icon.png" width="88" height="88" alt="阑山桌面 Logo" />

# 阑山桌面 (LanMountainDesktop)

**轻量、原生、可扩展的跨平台组件化桌面与看板工具**

Pure Go (`CGO_ENABLED=0`) · [MyGo](https://github.com/egoist/mygo) + [TinadecUI](https://github.com/Tinadec/TinadecUI) · Windows / macOS / Linux

[下载安装包](https://github.com/wwiinnddyy/LanMountainDesktop/releases) · [官方插件市场](https://github.com/wwiinnddyy/LanAirApp/tree/mygo) · [插件开发示例](examples/plugins/README.md) · [反馈问题](https://github.com/wwiinnddyy/LanMountainDesktop/issues)

</div>

<p align="center">
  <img src="docs/images/desktop-light.png" alt="阑山桌面浅色模式实机截图" width="100%" />
</p>

---

## 一眼看懂阑山桌面

阑山桌面把常用的时钟、天气、便签、日程、词典、歌单与网页小工具，收纳进一套 **1:1 正方形网格系统** 中，支持 **桌面模式** 与 **看板模式** 独立共存，并通过 **JS + Wasm 双沙盒插件引擎** 与 **原生 WebView** 持续扩展。

### 浅色 / 深色双主题（Monochrome Zinc）

遵循纯净单色设计体系，支持 **无效果 / 毛玻璃 / 液态玻璃** 三档材质与系统壁纸（图片、动态图与视频壁纸）。

<p align="center">
  <img src="docs/images/desktop-dark.png" alt="阑山桌面深色模式实机截图" width="100%" />
</p>

---

## 核心特性

### 1. 双模式独立工作流：桌面模式 & 看板模式
- **桌面模式（全屏）**：支持多页面左右滑动切换，拖动组件靠近边缘即可跨页或自动新建页面，带来接近手机桌面的编排体验。
- **看板模式（窗口化）**：独立窗口容器与独立布局文件，互不覆盖；编辑模式下可自由调整看板大小、长按底部 Dock 移动窗口，并支持 **置顶 / 常规 / 置底** 层级切换。

### 2. 1:1 正方形网格与细腻交互
- 仅需调整一个 **网格密度** 参数，即可在任意屏幕比例下自动算出居中、等比的 `1:1` 方格矩阵。
- 支持鼠标与触控 **拖拽抬升、邻居自动让位、组件叠层（轮播 / 扇形展开）** 以及拖至 Dock 栏快速删除。
- 时钟、天气类组件支持 **等比缩放** 防止变形；便签与部分插件组件支持 **自由拉伸**。

### 3. 七大分类组件库与底部双向抽屉
在编辑模式下打开底部组件库抽屉：**上下滑动切换分类、左右滑动浏览组件**，长按或拖拽即可把组件直接拉到桌面网格上（松手自动回弹归位）。

<p align="center">
  <img src="docs/images/widget-drawer.png" alt="底部组件库抽屉与七大分类" width="100%" />
</p>

| 分类 | 代表组件 |
| :--- | :--- |
| **时间** | 数字时钟（2×1 / 4×2）、转盘大时钟（2×2 / 3×3 / 4×4）、世界时钟（4×2 / 2×1）、极简时刻 |
| **天气** | 实时天气、今日天气、逐小时预报、多日预报（统一天气设置中心） |
| **效率** | Markdown 便签公告板、下一件事、今日时间线（Canvas 2D）、今日作战板、专注计数 |
| **学习** | 每日一词、单词速查、Classworks 班级作业板 |
| **资讯** | 知乎热榜 |
| **影音** | VoiceHub 校园歌单、声波脉冲（Wasm Canvas 2D） |
| **工具** | 微信文件传输助手（原生 WebView）、空白组件位 |

### 4. JS + Wasm 插件系统与官方插件市场
- 共享同一套 `manifest.json`、声明式 UI / Canvas 2D DSL、`settingsSchema`、独立插件窗口与原生 `webview` 节点协议。
- 内置 **goja (JS)** 与 **wazero (Wasm)** 双沙盒运行时，免编译导入 `.lmdpkg` / `.zip` 插件包，重启即可加载。
- 设置内集成 **官方插件市场（[LanAirApp](https://github.com/wwiinnddyy/LanAirApp/tree/mygo)）**，支持关键词搜索、运行时筛选（JS / Wasm）、分类筛选与 SHA-256 校验安装。

<p align="center">
  <img src="docs/images/settings-market.png" alt="设置窗口中的官方插件市场" width="100%" />
</p>

<details>
<summary><b>展开查看全部 9 款官方插件</b></summary>

| 插件名称 | ID | 运行时 | 分类 | 功能简介 |
| :--- | :--- | :--- | :--- | :--- |
| **阑山计划** | `com.lanmountain.schedule` | JS | 效率 | 下一件事、今日时间线（Canvas 2D）、今日作战板与独立「新建日程」窗口 |
| **每日词典** | `com.lanmountain.word` | JS | 学习 | 每日一词卡片、单词速查与独立查词窗口 |
| **Classworks 作业** | `com.lanmountain.classworks` | JS | 学习 | 内置 WebView 登录 / Token 配置、本地勾选完成、新增/编辑/删除与云端双向同步 |
| **知乎热榜** | `com.lanmountain.hot` | JS | 资讯 | 实时热门话题榜单、本地缓存与独立详情阅读窗口 |
| **VoiceHub 校园歌单** | `com.voicehub.landesktop` | JS | 影音 | 声动校园广播电台公开排期歌单与详情窗口 |
| **极简息屏** | `com.lanmountain.aod` | JS | 时间 | 极简大字时钟、今日进度与独立大屏时钟窗口 |
| **微信文件传输助手** | `com.lanmountain.filehelper` | JS | 工具 | 原样内嵌微信网页版文件传输助手（扫码登录、持久会话、真实文件下载与放大窗口） |
| **专注计数器 (JS)** | `com.lanmountain.example.hello-js` | JS | 效率 | `goja` 示例插件：演示声明式 DSL、动作回传与持久化存储 |
| **声波脉冲 (Wasm)** | `com.lanmountain.example.pulse-wasm` | Wasm | 影音 | `wazero` 示例插件：使用 Go `//go:wasmexport` 绘制矢量脉冲波形 |

</details>

### 5. 更多细节
- **四语国际化 (i18n)**：简体中文、繁体中文、English、日本語，实时切换并同步至整个桌面、设置与组件库。
- **状态栏与 Dock 自定义**：可调整状态栏高度与显示项，可按需开关内容与边缘手势防误触（Windows）。
- **自动更新**：支持正式版 / 预发布版（RC / Beta）双通道，雨云 S3 加速与 GitHub Releases 自动回退，Ed25519 签名校验。
- **应用内反馈中心**：在「设置 → 关于与更新」中一键生成预填环境诊断信息的 GitHub Issue（自动隐私脱敏）。

---

## 下载与使用

前往 **[GitHub Releases](https://github.com/wwiinnddyy/LanMountainDesktop/releases)** 下载对应平台的安装包或程序包：

- **Windows**：`amd64` / `arm64`（需要 WebView2 运行时以使用网页类插件）
- **macOS**：`universal`
- **Linux**：`amd64` / `arm64`（启用 WebKitGTK 支持）

---

## 本地构建与开发

环境要求：**Go 1.27+**，全链路纯 Go 编译（`CGO_ENABLED=0`），全部依赖均来自远程 Go Module，无需本地 `replace`。

```powershell
# 克隆仓库（默认分支为 mygo）
git clone https://github.com/wwiinnddyy/LanMountainDesktop.git
cd LanMountainDesktop

# 校验与运行测试
$env:CGO_ENABLED = '0'
go vet ./...
go test ./...

# 编译可执行文件
go build -o build/LanMountainDesktop.exe .
```

macOS / Linux：

```bash
CGO_ENABLED=0 go vet ./...
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go build -o build/lanmountain-desktop .
```

---

## 目录结构

```text
LanMountainDesktop/
├── main.go                    # 应用入口
├── mygo.json                  # 打包与更新配置
├── internal/
│   ├── app/                   # 桌面模式、看板模式、组件库、抽屉、设置、插件宿主与自动更新
│   ├── grid/                  # 1:1 正方形网格算法与叠层布局引擎
│   ├── i18n/                  # 简体中文 / 繁体中文 / English / 日本語
│   └── plugin/                # 插件清单、DSL、JS (goja) / Wasm (wazero) 运行时与市场客户端
├── examples/plugins/          # 全部 9 款官方插件源码
├── resources/                 # 应用图标与三套品牌矢量标志
└── docs/
    ├── images/                # README 实机截图
    └── RELEASE.md             # 发布与自动更新工作流说明
```

## 相关链接

- **官方插件市场仓库**：[wwiinnddyy/LanAirApp (`mygo`)](https://github.com/wwiinnddyy/LanAirApp/tree/mygo)
- **发布与 S3 同步说明**：[docs/RELEASE.md](docs/RELEASE.md)
- **插件开发与打包说明**：[examples/plugins/README.md](examples/plugins/README.md)
