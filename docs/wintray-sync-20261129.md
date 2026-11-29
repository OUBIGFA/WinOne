# 程序管理：管理员运行副本兼容

本次按用户指定范围采用 WinTray 提交 `8747013f4f9eacfffb3a14a7e5c07e975aeb03bd`。完整基线仍为 `89c246a`，不将同期独立 WinTray 的界面调整记为已同步。

## 问题与处理

Argus 这类程序可能从原始入口启动改名后的运行副本。原始入口退出后，仅按文件名或原路径查找会漏认运行状态、窗口和托盘图标。

现在读取副本旁的 `grant.json`，不存在时读取 `launch.json`。记录必须指向当前副本文件名和原始 EXE 的绝对路径，且副本与原始文件的 SHA-256 相同，才建立关联。文件或记录变化后重新核验；没有匹配记录的服务程序即使内容相同也不会被归入。

用户继续选择原始程序路径。配置结构和操作入口不变。

| 上游修复 | WinOne 接入 | 验证 |
| --- | --- | --- |
| 明确记录且内容相同的副本身份 | `executablecopy` | `TestSourceRequiresRecordForThisExactCopy`，含普通/管理员记录、记录缺失、其他文件与源文件更新 |
| 副本窗口归属 | `orchestrator/executablePathsMatch` | `TestAdministratorCopyWindowIdentity`，含副本修改及记录错配 |
| 改名进程运行状态、启动时间 | `orchestrator/process_scan_windows.go` | `TestAdministratorCopyRunningState`，使用真实隔离进程并检查同名其他程序不会获得该状态 |
| 已运行与后启动副本托盘收纳 | `traybox/process_windows.go`、`bridge_manager_windows.go` | `TestAdministratorCopyProcess`，检查选中后启动的副本、图标刷新和路径匹配 |
| 原生托盘过滤、图标映射与取消 | `traybox/listener_windows.go` 和既有原生桥 | `TestShellBridgeCollectsRecordedCopy` 的 x64/x86 隔离进程用例 |
| 原生消息回调中稳定的测试缓冲区 | `orchestrator/window_enum_windows_test.go` | 原有窗口枚举重入回归 |

表中实现路径相对 `modules/wintray/internal/`。WinOne 已有的目录联接识别、跨权限桥接消息、统一托盘命名及 Host/Worker 边界保留。

## 来源与验证记录

完整导入 10 个上游修改文件，逐文件来源与改编摘要在 `third_party/wintray-source.json` 的 `recordedExecutableCopies` 和 `files` 中。MIT 许可保持原文；没有新增第三方依赖。

修改前，三个管理员副本回归分别复现窗口漏认、运行状态漏认和托盘进程漏认；修改后均通过，来源记录校验通过。x64/x86 的副本收纳、取消收纳与原有接收端隔离原生测试均通过。

完整模块检查中，启动编排包通过（200.609 秒），其余包除托盘包外通过。托盘包的 `TestListenerAcceptsLowerIntegrityBridgeMessages` 因低权限子进程 USER32 初始化失败，`TestCollectedIconPositionUsesShell32WireLayout` 因私有桌面无可用托盘坐标失败。使用修改前的三个托盘实现文件叠加同一测试，两项均复现同样失败；不将整轮记为全量通过，不放宽断言或改到用户桌面运行。

工作区检查另被已有 README 行尾空格拦住，本次差异检查通过。构建使用独立源码副本，只包含已提交基线和本次修复，排除同时进行的设置页改动。完整模块、原生流程与安装器的最终证据归档于 `dist/reports/wintray-argus-20261129/`。

交付时，另一个任务的设置后台保存修复 `7f5cc4fa` 已提交并完成组件验证，固定安装器合并其设置窗口与本次程序管理组件。以已验证安装包为基线复用未改动组件，实际载荷仅四个文件变化；最终 474 个文件经成品解码和 SHA-256 核对通过。安装器为 118,178,279 字节，SHA-256 为 `5a8323a00f80db32abad61bc0a2e7764ccbdffb7e6545e5e35f086a638d17eb4`。未声称全量重建。

自动测试使用仓库内临时数据和私有桌面。没有启动、退出或更改用户的 Argus、独立 WinTray、真实 WinOne 安装或配置。真实 Argus 的管理员授权与安装后操作留待用户验证。
