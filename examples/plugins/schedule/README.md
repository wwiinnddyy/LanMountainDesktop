# 阑山计划 (`com.lanmountain.schedule`)

移植自旧版 C# 插件 `LanMountainDesktop.SchedulePlugin` 的纯 JS (`goja`) 沙盒插件。

## 包含组件

| 组件 ID | 名称 | 默认尺寸 | 功能说明 |
| --- | --- | --- | --- |
| `next_plan` | 下一件事 | `2×2` | 自动挑选进行中或即将开始的日程，展示倒计时/进度条与一键「完成 / 跳过」 |
| `today_timeline` | 今日时间线 | `4×2` | 使用 GPU Canvas 2D 原语绘制全天日程块与当前时间指针，下方预览即将开始的两项 |
| `today_board` | 今日作战板 | `4×4` | 可勾选的今日待办列表，支持快速新增、清理已完成与恢复示例日程 |

三个组件共享同一个 `host.storage` 持久化键 (`schedule_items_v1`)，任意组件内的操作都会实时同步。

## 权限

- `storage`：在插件独立存储空间中保存日程列表（无网络、无文件系统、无子进程权限）。
