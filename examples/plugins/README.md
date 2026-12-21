# 阑山桌面插件示例（JS + Wasm 双运行时）

两套运行时共享同一份 `manifest.json`、声明式 UI/Canvas DSL 与 `settingsSchema` 协议，导入 `.lmdpkg` / `.zip` 或放入 `%APPDATA%\LanMountainDesktop\plugins\` 后重启生效。

## 目录

- `hello-js/`：纯 JS 示例（`goja` 沙盒），演示 `render(ctx)`、`onAction(ev)` 与 `host.storage` 持久化计数。
- `pulse-wasm/`：纯 Go 编写的 Wasm 示例（`wazero` 沙盒），演示 `//go:wasmexport` + GPU `canvas` 2D 绘制原语。

## 编译 Wasm 示例插件

```powershell
$env:GOOS = "wasip1"
$env:GOARCH = "wasm"
go build -buildmode=c-shared -o examples/plugins/pulse-wasm/widget.wasm ./examples/plugins/pulse-wasm
```

## 打包为 `.lmdpkg`

将插件目录内文件（含 `manifest.json` 与入口文件）压缩为 `.zip` 并可重命名为 `.lmdpkg`，在「设置 → 插件 → 导入插件包」中安装即可。
