# WinOne 文档索引

## 使用与维护

| 主题 | 当前入口 |
| --- | --- |
| 使用与更新 | [使用说明](使用说明.md)、[0.1.5 发布说明](releases/v0.1.5.md)、[0.1.4 发布说明](releases/v0.1.4.md)、[0.1.3 发布说明](releases/v0.1.3.md)、[0.1.2 发布说明](releases/v0.1.2.md)、[0.1.1 发布说明](releases/v0.1.1.md)、[首次正式发布](releases/v0.1.0.md) |
| 工程、构建与验证 | [工程导航](engineering-map.md)、[仓库目录与构建入口](repository.md)、[开发状态与验证范围](development.md) |
| 功能范围与性能 | [架构与性能约定](working-rules/architecture-performance.md)、[性能测量](performance-baseline.md) |
| 界面、导航与设置保存 | [界面约定](working-rules/ui.md)、[界面设计规范（DESIGN.md）](../DESIGN.md)、[设置保存机制](settings-persistence-20261201.md) |
| 截图、贴图、录制与划词 | [截图与划词约定](working-rules/capture-selection.md)、[Tools3000 原生截图接入](native-capture-20261125.md) |
| AI 服务、网关、OCR 与结果对话 | [AI 服务与结果窗约定](working-rules/ai-results.md)、[AI 基座与插件接入](ai-plugins-20261205.md) |
| 快捷助手和英语学习 | [快捷助手](快捷助手.md)、[默认提示词](助手默认提示词.md)、[英语学习](english-learning.md) |
| 模块、配置与程序管理 | [模块与配置约定](working-rules/modules-configuration.md)、[WinTray 接入对照](WinTray功能接入对照.md)、[管理员运行副本兼容](wintray-sync-20261129.md) |
| 安装、在线更新与退出 | [安装与进程约定](working-rules/installation-processes.md)、[在线更新](检查更新计划.md)、[安装与覆盖更新](安装与覆盖更新.md)、[打包命令](打包与安装.md) |
| 互联助手 | [使用入口与功能](../README.md#可以用来做什么) |

## 历史记录

下面的设计和验收记录对应当时版本。当前工作约定由 [AGENTS.md](../AGENTS.md) 索引。

| 主题 | 记录 |
| --- | --- |
| 2026-11-28 结构审核、缺陷修复与性能对照 | [2026-11-28 审核与治理](architecture-audit-20261128.md) |
| 0.1.1 之后的三轮发布审核 | [2026-12-05 审核与验证边界](release-audit-20261205.md) |
| AI 基座、截图与录制响应（2026-11-28） | [功能对照与性能验证](performance-ai-20261128.md) |
| 上游 AI 基座及程序管理完整同步（2026-11-19） | [AI 功能对照](ai-base-update-20261119.md)、[WinTray 功能对照](wintray-sync-20261119.md) |
| 2026-11-12 主分支模块移除记录 | [main 模块精简与验收](module-removal-20261112.md) |
| 安装包体积、截图与 Shift+C 闲置待命 | [实现与验证记录](capture-readiness-20261113.md) |
| 多选区、跨界面采集、OCR 改字与预热复用 | [SnapFind 功能接入](snapfind-capture-integration.md) |
| RapidOCRLite 替换、OCR 与截图减重 | [2026-11-23 接入与对照](rapidocrlite-20261123.md) |
| OCR 自然段复制及进一步减重 | [2026-11-24 实施与验证](slim-paragraphs-20261124.md) |
| 发布前全面审核、启动/资源与修复验证 | [2026-11-20 发布前审核](release-audit-20261120.md)；[2026-11-08 历史审核](audit-2026-11-08.md) |
| AI 服务模型优先、设置分组与细节核查 | [2026-11-20 AI 服务体验重构](ai-experience-20261120.md) |
| 安装后重新打开提示无法连接后台（2026-11-11） | [根因、修复与验证](backend-reopen-20261111.md) |
| 模型测试等慢请求出现 EOF、移除默认联网验证（2026-11-15） | [根因、修复与离线验证](backend-eof-20261115.md) |
| 早期架构与体验设计 | [架构计划](WinOne架构与开发计划.md)、[统一体验](统一体验与设计依据.md)、[体验重构](体验重构计划.md) |
| 互联设计与最初实施范围 | [调研与设计](互联助手调研与设计.md)、[实施计划](互联助手实施计划.md)、[2026-10-31 界面对照](mygo-parity/interconnect.md) |
| 已移除的 Chat、OneBot、闪聊、通用插件及旧 AI 服务 | [移除记录](module-removal-20261112.md)、[移除前的完整文档](https://github.com/OUBIGFA/WinOne/tree/bbd7a2166e41f7787d460a5ead13bcb30d5fa42e/docs) |
| 早期测试与调研 | [归档](archive/)、[调研依据](调研依据.md) |
