# 发布与自动更新说明（MyGo 版）

## 1. 工作流划分

| 工作流 | 文件 | 触发条件 | 作用 |
| --- | --- | --- | --- |
| **CI** | `.github/workflows/ci.yml` | push / PR 到 `mygo`、手动 | `go vet` + `go test` + 三平台打包验证 |
| **Release** | `.github/workflows/release.yml` | 推送 `v*` 标签、或在 Actions 页面点 **Run workflow** | 完整校验、三平台构建、生成 Ed25519 签名更新清单并创建 **Draft Release**（不依赖 S3，绝不阻塞发版） |
| **Sync S3** | `.github/workflows/sync-s3.yml` | Release 正式发布 / 预发布时自动触发，或手动指定标签补传 | 将 GitHub Release 产物同步到雨云 S3 (`lmdesktop-2`) 的 `updates/stable/` 或 `updates/rc/`，最后发布 `no-cache` 清单并自检 HTTP 200 |

## 2. 发起一次发布（两种方式）

### 方式 A：GitHub 网页一键发版（推荐）
1. 打开仓库 **Actions → Release → Run workflow**（分支选择 `mygo`）；
2. 填写版本号（不含 `v`），例如 `1.0.0-rc.1` 或 `1.0.0`；
3. 默认勾选 `draft: true`（先生成草稿，人工核对说明与附件后再点击 **Publish release**）；
4. 版本号包含 `-`（如 `1.0.0-rc.1`、`1.0.0-beta.1`）会自动标记为 **Pre-release**。

### 方式 B：推送 Git 标签
```bash
git tag v1.0.0-rc.1
git push origin v1.0.0-rc.1
```

## 3. 自动更新（`mygo` Ed25519 签名）

- `mygo.json` 已配置：
  - `updates.github`: `wwiinnddyy/LanMountainDesktop`
  - `updates.publicKey`: 已填入公钥（与 `MYGO_UPDATER_PRIVATE_KEY` 配对）
- **私钥位置**：本机 `%APPDATA%\mygo\update-keys\mygo-update.key`（**切勿提交进仓库**，请务必备份到密码管理器；丢失私钥后已安装用户将无法收到后续更新）。
- **CI 密钥**：已同步至 GitHub 仓库 Secret `MYGO_UPDATER_PRIVATE_KEY`。
- Release 工作流会自动为每个平台生成并上传：
  - `update-windows-amd64.json` / `update-windows-arm64.json`
  - `update-darwin-universal.json`
  - `update-linux-amd64.json` / `update-linux-arm64.json`
  - 对应更新归档与增量更新文件（`.delta`）。
- 正式发布（取消 Draft 且非 Pre-release）后，客户端通过 `mygo.Updater` 从 `releases/latest/download/` 自动拉取并校验签名。
