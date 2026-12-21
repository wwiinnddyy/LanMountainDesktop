# 阑山桌面 (LanMountainDesktop)

`mygo` 分支为全新重写工程，仅保留「阑山桌面」名称，不保留旧版 .NET / Avalonia 兼容性。

- **框架**：Pure Go (`CGO_ENABLED=0`) + [`github.com/egoist/mygo`](../../mygo!!!!!/mygo)
- **UI 库**：直接通过 `go.mod` `replace` 引用 [`github.com/Tinadec/TinadecUI/mygo`](../../agent/TinadecUI/mygo)（未复制源码）
- **核心设计**：
  - **1:1 正方形单参数网格系统**：只配置一个「网格密度（短边格数 `3–12`）」参数，另一轴按窗口比例自动排布完整方格并居中，确保所有组件严格 `1:1` 等比缩放。
  - **纯净桌面主界面**：无常驻侧边栏，仅保留极简顶部浮条（`添加插槽` / `编辑·完成` / `设置`），支持 GPU 弹簧动效、拿起抬升、邻居自动让位重排、鼠标与触控拖拽/三向缩放。
  - **独立设置窗口**：点击「设置」弹出原生 `mygo.Window`（TinadecUI 构建），改动实时同步至主桌面并持久化。

## 运行与验证

```powershell
$env:CGO_ENABLED = '0'
go vet ./...
go test -v ./...
go build -o build/LanMountainDesktop.exe .
```
