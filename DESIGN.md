---
version: alpha
name: WinOne
description: 克制的 Windows 原生桌面效率工具设计系统：90% 中性灰阶、近黑/近白强调色、色阶分层与 4 DIP 网格。
---

# WinOne Design System（界面设计规范）

本文是 WinOne 所有原生界面的唯一视觉基准（版本 `2.0`，2026-12-06，由原 [docs/界面设计规范.md](docs/界面设计规范.md) 1.0 升级，遵循 [google-labs-code/design.md](https://github.com/google-labs-code/design.md) 格式规范）。新做或修改界面时，先按本文取值，再写代码；评审和验收也按本文核对。

所有数值以本文和令牌源文件为准；两者不一致时先修正其中错误的一方，不在页面里另取近似值。交互、导航、文案、快捷键与状态反馈等行为约定见 `@docs/working-rules/ui.md`。

## Overview

WinOne 是一个 **Windows 原生桌面实用工具（Operate surface）**，服务于需要高效完成截图、OCR、翻译、划词、快捷助手、程序管理与 AI 服务配置的桌面用户。界面气质追求像精密桌面仪表与系统控制面板一样的克制、哑光与务实——不追求装饰性的“第一印象”，而是通过清晰组织、稳定对齐与可靠默认值，让用户快速扫读并完成操作。

设计语言确立以下四项核心原则（强调色保持近黑/近白已由用户确认）：

1. **克制与双层色彩边界**：界面框架层 90% 面积由黑、白、灰中性色构成，强调色只标核心操作和关键状态；承载实际信息的数据层（用量统计图表、模型 Free 徽标、供应商与程序图标、文件与目录链接类型底色）保留各自原色，不为了统一而灰阶化。
2. **排版与留白表达层级**：用字号、行高、留白和色阶对比建立结构，不堆砌卡片嵌套、装饰阴影、标语或解释性副标题；简洁来自组织，不来自缩小字号或删减能力。
3. **一处取值，处处生效**：颜色、字号、间距、圆角、动效与提示样式只从统一令牌源读取，页面不写字面颜色值或随意间距。
4. **必需信息不隐藏**：风险、限制、不可逆后果、禁用原因、错误原因、状态与数据值始终可见，不把关键信息藏进折叠帮助或悬停提示。

**适用范围**：WinOne 安装包内所有由 WinOne 绘制的原生界面（见 `## Surface Inventory`）。保留的兼容路线 `apps/desktop`、`apps/desktop-rust` 及旧 C# 截图不在本规范范围内。

## Colors

色彩架构围绕**可读性对比、中性层级与极简语义强调**建立：

- **中性退让与分层**：浅色画布 `#f5f5f7` 比纯白面板 `#ffffff` 退后一档，使分组面板无需粗边框即可清晰成块；深色侧栏 `#121212` 必须比画布 `#161616` 更暗（由 `@apps/desktop-mygo/kit/theme_test.go` 校验），确保导航区不与正文阅读区竞争。
- **对比度安全底线**：次要文字浅色取 `#666666` 而非 `#6a6a6a`，因为后者在 `#e4e4e7` 选中面上对比度仅 4.11:1，低于 WCAG AA 的 4.5:1 基准；`@apps/desktop-mygo/kit/theme_test.go` 自动校验所有文字与共享不透明表面之间的对比度。白底上的边框和文字不得浅于 `Border` / `Hairline` 取值。
- **近黑/近白强调色**：主强调色取 `#181818`（深色 `#ececec`），只用于核心主按钮、开关打开、复选框选中标记与单选点；深色分段控件的选中项用 `SurfacePressed`，浅色用 `Panel`。
- **禁止装饰色彩**：不使用渐变、霓虹、高饱和装饰色、彩色状态点或彩色左边框；语义色只用于真实状态与后果警示，重试等普通动作不继承错误色。

```yaml
colors:
  primary: "#181818"
  light-background: "#f5f5f7"
  light-panel: "#ffffff"
  light-sidebar: "#ececee"
  light-surface: "#ececee"
  light-surface-hover: "#e8e8eb"
  light-surface-pressed: "#dcdce0"
  light-selected: "#e4e4e7"
  light-hairline: "rgba(0, 0, 0, 0.13)"
  light-text: "#181818"
  light-text-muted: "#666666"
  light-primary-hover: "#333333"
  light-primary-pressed: "#000000"
  light-on-primary: "#ffffff"
  light-danger: "#c42b1c"
  light-on-danger: "#ffffff"
  light-danger-soft: "rgba(196, 43, 28, 0.07)"
  light-warning: "#9d5d00"
  light-warning-soft: "rgba(157, 93, 0, 0.1)"
  light-success: "#0f7b0f"
  light-success-soft: "rgba(15, 123, 15, 0.1)"
  light-info-soft: "#ececee"
  light-skeleton: "#e8e8eb"
  dark-background: "#161616"
  dark-panel: "#1f1f1f"
  dark-sidebar: "#121212"
  dark-surface: "#242424"
  dark-surface-hover: "#2e2e2e"
  dark-surface-pressed: "#383838"
  dark-selected: "#303030"
  dark-hairline: "rgba(255, 255, 255, 0.12)"
  dark-text: "#ececec"
  dark-text-muted: "#a0a0a0"
  dark-primary: "#ececec"
  dark-primary-hover: "#ffffff"
  dark-primary-pressed: "#cccccc"
  dark-on-primary: "#161616"
  dark-danger: "#ff99a4"
  dark-on-danger: "#1a1a1a"
  dark-danger-soft: "rgba(255, 153, 164, 0.08)"
  dark-warning: "#fce100"
  dark-warning-soft: "rgba(252, 225, 0, 0.1)"
  dark-success: "#6ccb5f"
  dark-success-soft: "rgba(108, 203, 95, 0.12)"
  dark-info-soft: "#262626"
  dark-skeleton: "#2b2b2b"
  tooltip-background: "#181818"
  tooltip-text: "#fafafa"
```

### 中性色、强调色与描边/交互辅助色（Go 完整映射）

对应源文件：`@modules/nativeui/design/theme.go`、`@apps/desktop-mygo/kit/theme.go`

| 角色 | 浅色 | 深色 | 用途 |
| --- | --- | --- | --- |
| `Background` 画布 | `#f5f5f7` | `#161616` | 窗口底色 |
| `Panel` 面板 | `#ffffff` | `#1f1f1f` | 设置分组、弹出层、对话框 |
| `Sidebar` 侧栏 | `#ececee` | `#121212` | 导航层；深色必须比画布暗 |
| `Surface` 控件面 | `#ececee` | `#242424` | 输入框、选择框、分段轨道 |
| `SurfaceHover` 悬停 | `#e8e8eb` | `#2e2e2e` | 悬停底色 |
| `SurfacePressed` 按下 | `#dcdce0` | `#383838` | 按下底色；深色分段控件选中底色 |
| `Selected` 选中 | `#e4e4e7` | `#303030` | 选中的导航项、列表行 |
| `Border` 控件边框 | `#c6c6cb` | `#4a4a4a` | 输入框、按钮描边 |
| `Hairline` 细线 | `rgba(0, 0, 0, 0.13)` | `rgba(255, 255, 255, 0.12)` | 面板外框、面板内行分隔、区域分界 |
| `Text` 主文字 | `#181818` | `#ececec` | 标题、名称、正文 |
| `TextMuted` 次要文字 | `#666666` | `#a0a0a0` | 说明、元数据、未选中标签 |
| `Accent` 强调 | `#181818` | `#ececec` | 主按钮、开关打开、选中标记、单选点 |
| `AccentHover` / `AccentPressed` | `#333333` / `#000000` | `#ffffff` / `#cccccc` | 主按钮悬停与按下状态 |
| `AccentText` | `#ffffff` | `#161616` | 强调色上的文字与勾 |
| `Selection` 文本选区 | `rgba(24, 24, 24, 0.16)` | `rgba(233, 233, 233, 0.22)` | 可选中文本高亮底色 |
| `Focus` 焦点环 | `rgba(24, 24, 24, 0.6)` | `rgba(233, 233, 233, 0.65)` | 键盘焦点轮廓（高对比度模式下回退为 `Accent`） |
| `Scrollbar` 滚动条 | `rgba(0, 0, 0, 0.3)` | `rgba(255, 255, 255, 0.3)` | 仅在实际溢出时占空间的滚动滑块 |
| `Skeleton` 骨架屏 | `#e8e8eb` | `#2b2b2b` | 列表或卡片加载占位条 |

### 语义色与数据色

| 角色 | 浅色 | 深色 | 只用于 |
| --- | --- | --- | --- |
| `Danger` | `#c42b1c` | `#ff99a4` | 错误文字与图标、删除确认按钮（按钮悬停/按下分别参考 `@apps/desktop-mygo/kit/controls.go` 与 `@build/capture-native-visual.mjs`） |
| `DangerSoft` / `DangerLine` | `rgba(196, 43, 28, 0.07)` / `0.32` | `rgba(255, 153, 164, 0.08)` / `0.35` | 错误提示条与徽标底色/边线 |
| `Warning` / `WarningSoft` | `#9d5d00` / `rgba(157, 93, 0, 0.1)` | `#fce100` / `rgba(252, 225, 0, 0.1)` | 后果警示、暂停或鼠标穿透警示 |
| `Success` / `SuccessSoft` | `#0f7b0f` / `rgba(15, 123, 15, 0.1)` | `#6ccb5f` / `rgba(108, 203, 95, 0.12)` | 已开启、已成功的徽标与完成指示 |
| `InfoSoft` | `#ececee` | `#262626` | 中性提示条底色 |
| 模型 `Free` 徽标（数据色） | `#166534` on `#dcfce7` | `#86efac` on `#143322` | 结果窗模型菜单免费标识（`@apps/result-ui/theme.go`，高对比度回退为 `Text` on `SurfaceHover`） |

### 其他原生使用面映射

| 使用面 | 取值 |
| --- | --- |
| 悬停提示（`@modules/nativeui/hint/style.json`） | 底 `#181818`、字 `#fafafa`、边 `#3a3a3a`、阴影 `#000000`（24% 不透明度，`0 4 12`），深浅色相同 |
| 截图界面（工具栏、二级栏、菜单、录制/长截图控制条、贴图工具条） | 面板 `#ffffff`/`#1f1f1f`，悬停 `#e8e8eb`/`#2e2e2e`，边框 `#c6c6cb`/`#4a4a4a`，主文字 `#181818`/`#ececec`，次要 `#666666`/`#a0a0a0`，按下 `#dcdce0`/`#383838`，强调 `#181818`/`#ececec`，强调浅底 `#e4e4e7`/`#303030`，标签 `#ececee`/`#242424` |
| 截图语义色 | 完成按钮用强调色；开始录制、录制中圆点、删除用 `Danger`；暂停、滚动过快、贴图鼠标穿透用 `Warning`；录制完成、音量用 `Success`。只读信息条（尺寸、放大镜、提示）用悬停提示的深色样式 |
| 截图画面内辅助线 | 对齐虚线、放大镜十字线保留蓝色，因为它们画在任意截图内容上，需要在各种颜色上都能看见；这是中性色规则的唯一例外。标注颜色、外壳背景预设属于用户内容，不受本规范约束 |
| 托盘菜单（`@third_party/systray/menu_style_windows.go`） | 字 `0x181818`/`0xececec`，底 `0xffffff`/`0x1f1f1f`，悬停 `0xe8e8e8`/`0x2e2e2e`，禁用 `0x666666`/`0xa0a0a0`，分隔线 `0xdedede`/`0x3a3a3a`；Win32 `COLORREF` 为 BGR，非灰色需倒序书写 |

## Typography

WinOne 全部使用 Windows 本机字体，不下载在线字体，也不依赖外部 CDN：

- **界面字体**：`Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI`（以中文字形覆盖完整的 `Microsoft YaHei UI` 为首字体）。
- **等宽字体**：`Cascadia Mono, Consolas, Microsoft YaHei UI`（用于代码、路径、日志与逐字符比对的标识符）。
- **缩放与字重纪律**：基准字号为 14 DIP（YAML 令牌中以 `1px = 1 DIP` 表达），随 Windows 文字大小和 DPI 缩放；最大字重 `600`，不使用 black/heavy；层级靠字号与间距表达，不靠选中态加粗；不新增小于 `12px` 的字号。
- **长文阅读**：AI 输出、OCR/翻译长文与 Markdown 使用 `@apps/desktop-mygo/kit/reading.go` 的 `ReadingTheme`（15 DIP / 1.65 行高，兼容中英文混排）。

```yaml
typography:
  title:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 24px
    fontWeight: 600
    lineHeight: 1.3
  dialog-title:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 20px
    fontWeight: 600
    lineHeight: 1.3
  heading:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 1.35
  label:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 1.4
  reading:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 1.65
  body:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.45
  strong:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 14px
    fontWeight: 600
    lineHeight: 1.45
  help:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.45
  caption:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 1.4
  tooltip:
    fontFamily: "Microsoft YaHei UI"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 1.45
  mono:
    fontFamily: "Cascadia Mono, Consolas, Microsoft YaHei UI"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.55
  result-primary:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 16px
    fontWeight: 400
    lineHeight: 1.55
  result-body:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 15px
    fontWeight: 400
    lineHeight: 1.65
  result-label:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 14px
    fontWeight: 400
    lineHeight: 1.45
  result-meta:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 13px
    fontWeight: 400
    lineHeight: 1.4
  result-badge:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.3
  result-empty:
    fontFamily: "Microsoft YaHei UI, Segoe UI Variable Text, Segoe UI"
    fontSize: 18px
    fontWeight: 600
    lineHeight: 1.35
```

| 角色（`kit` 函数） | 字号（DIP） | 字重 | 颜色 | 用途 |
| --- | --- | --- | --- | --- |
| `kit.Title` | 24（对话框标题 20） | 600 | `Text` | 空状态等最大标题、对话框标题 |
| `kit.Heading` | 18 | 600 | `Text` | 分组标题 |
| `kit.Label` | 15 | 400 | `Text` | 设置行名称 |
| `kit.Body` | 14 | 400 | `Text` | 正文，行高 1.45 |
| `kit.Help` | 14 | 400 | `TextMuted` | 可见说明，行高 1.45 |
| `kit.Caption` | 13 | 400 | `TextMuted` | 计数、时间、徽标旁文字 |
| `kit.Strong` | 14 | 600 | `Text` | 列表项名称、提示标题 |
| `kit.Mono` | 14 | 400 | `Text` | 路径、代码、标识符 |
| 结果窗（`@apps/result-ui/theme.go`） | 12–18 | 400 / 600 | `Text` / `TextMuted` | 徽标 12、元数据 13、标签/按钮 14、回复与输入 15、首个识别/翻译结果 16、空状态标题 18 |

## Layout

WinOne 的所有间距、内边距和外边距均严格取 **4 DIP 的整数倍**（`1 DIP` 仅用于 `Hairline` 细线本身，即 `Gap(1)` + `Dividers`）：

- **组内紧、组间松**：一个功能分组由 `kit.Heading` + 一个 `kit.Panel` 构成（标题与面板间距 `12px`）。面板内行与行之间保留一条 `1px` `Hairline` 细线，行内边距统一 `16 × 24`（手写面板行也必须使用 `kit.RowPadY` / `kit.RowPadX`）；不同分组之间只用 `40px` `kit.GroupGap` 留白，不加组间分割线。
- **单列阅读线与自适应折行**：常规设置页居中限宽 `880px`（`kit.Page`），双栏列表/详情工作区限宽 `1200px`（`kit.WidePage`）。窄窗口下 `kit.Row` 自动将右侧控件折行到名称下方；同一可见间距只保留一个控制点，子项不叠加外边距或 padding。
- **结果窗阅读几何**：结果窗（`@apps/result-ui/theme.go`）使用 `40px` 表头、`32px` 左右留白（`gutter`）、`760px` 最大阅读宽度，并将首个结果区与输入框背景向外扩展 `16px`（`bleed`），使所有文字共享同一条左侧阅读线、所有容器面共享另一条外边线；结果区内用留白分隔原文与结果，不加分割线。
- **滚动与溢出**：滚动条仅在实际溢出时占空间，不全局预留固定槽位；程序列表和详情各自在区域内滚动，导航与工具栏不随列表滚动。

```yaml
spacing:
  unit: 4px
  heading-help-gap: 4px
  tooltip-pad-y: 4px
  control-gap: 8px
  tooltip-offset: 8px
  heading-gap: 12px
  notice-icon-gap: 12px
  tooltip-pad-x: 12px
  row-pad-y: 16px
  notice-pad-y: 16px
  notice-pad-x: 20px
  dialog-gap: 20px
  row-pad-x: 24px
  row-gap-x: 24px
  indent: 32px
  dialog-pad: 32px
  empty-pad-x: 32px
  group-gap: 40px
  empty-pad-y: 48px
  row-min-height: 64px
  page-max-width: 880px
  wide-page-max-width: 1200px
  result-header-height: 40px
  result-gutter: 32px
  result-bleed: 16px
  result-reading-max-width: 760px
```

| 令牌 | 值（DIP） | 用途 |
| --- | --- | --- |
| `kit.GroupGap` | 40 | 页面上分组之间 |
| `kit.HeadingGap` | 12 | 分组标题与面板之间 |
| `kit.RowPadY` × `kit.RowPadX` | 16 × 24 | 面板内每一行的内边距；手写面板行也必须使用 |
| `kit.RowMinHeight` | 64 | 单行设置行最小高度 |
| `kit.IndentWidth` | 32 | 依赖上一行开关的子选项缩进（`kit.Indented`） |
| 行内名称与控件 | 横 24、纵 8 | `kit.Row` 换行时控件移到名称下方 |
| 控件之间 | 8 | 按钮组、图标与文字 |
| 标题与可见说明 | 4 | `kit.SectionHeading` |
| 对话框（`kit.Dialog`） | 内边距 32、块间距 20 | 宽 420（按文字缩放比例放大），最大占视口 92% × 88% |
| 提示条（`kit.Notice`） | 16 × 20，图标与文字 12 | 页面流内提示 |
| 空状态（`kit.Empty`） | 48 × 32 | 无内容时的居中引导 |
| 页面宽度 | 880 / 1200 | `kit.Page` / `kit.WidePage` |
| 结果窗 | 表头 40、留白 32、外扩 16、阅读宽 760 | `@apps/result-ui/theme.go` |

## Elevation & Depth

WinOne 采用**色阶分层（Tonal Layering）**与 **1px 细线描边**确立深度，默认不使用阴影、玻璃模糊、高光内边或渐变：

| 层级 | 使用面 | 表面表达 | 阴影 / 遮罩 |
| --- | --- | --- | --- |
| Level 0 · 导航层 | `Sidebar` 侧栏 | `#ececee` / `#121212`，深色比画布暗 | 无阴影 |
| Level 1 · 画布层 | 窗口底色 `Background` | `#f5f5f7` / `#161616` | 无阴影 |
| Level 2 · 内容层 | 分组面板 `Panel`、折叠组 `Disclosure` | `#ffffff` / `#1f1f1f` + `1px` `Hairline` 描边，不嵌套卡片 | 无阴影 |
| Level 3 · 浮层与模态 | 悬停提示、下拉菜单、浮动按钮、对话框 | `Panel`（悬停提示为深底 `#181818` + 边 `#3a3a3a`） | 仅此处允许单层柔和阴影：悬停提示 `0 4 12` @ 24%；下拉菜单 `0 8 24` @ 浅 16% / 深 70%；浮动轮廓按钮 `0 4 12` @ 浅 8% / 深 35%；对话框 `0 12 32` @ 浅 16% / 深 70%（背景遮罩浅 28% / 深 50%） |

- **不嵌套卡片**：面板内需要再分块时，使用间距、对齐或 `Surface` 控件面底色，不再套一层带边框的面板；卡片只用于独立、可交互或模态的内容。
- **系统窗口装饰**：Windows 装饰窗口的外框与系统圆角由操作系统负责，客户端只填充背景；网页 Popup（保留路线）只绘一层外边界。

## Shapes

圆角尺度遵循**同心几何关系（外圆角 ≈ 内圆角 + 内边距）**，确保嵌套面板与内部控件边缘贴合。除 16 DIP 复选框专用 `4px`（更大会被误认为单选圆点）外，所有可见圆角均不小于 `8px`：

```yaml
rounded:
  mark: 4px
  xs: 8px
  sm: 8px
  md: 12px
  lg: 16px
  xl: 24px
  full: 999px
```

| 令牌 | 值（DIP） | 用于 |
| --- | --- | --- |
| `RadiusMark` / `kit.MarkRadius` | 4 | 只用于 16 DIP 复选框；更大会被看成单选圆点 |
| `RadiusXS` / `kit.MicroRadius` | 8 | 徽标、小标签、骨架屏占位条 |
| `RadiusSM` / `kit.ItemRadius` | 8 | 面板或弹出层内的条目、分段项、紧凑图标按钮、悬停提示、截图工具栏按钮 |
| `RadiusMD` / `kit.ControlRadius` | 12 | 按钮、输入框、选择框、导航行、标签页、下拉面板、托盘菜单悬停行、截图菜单 |
| `RadiusLG` / `kit.PanelRadius` | 16 | 设置面板、折叠组、提示条、结果区、输入框外框、截图工具栏 |
| `RadiusXL` / `kit.DialogRadius` | 24 | 对话框 |
| `RadiusFull` / `kit.PillRadius` | 999 | 胶囊徽标、圆形按钮、开关轨道、单选点、说明“i” |

**悬停提示统一样式**（唯一样式源 `@modules/nativeui/hint/style.json`）：圆角 `8px`、字体 `Microsoft YaHei UI`、字号 `13px`（行高 `1.45`、字重 `400`）、边框 `1px`、内边距 `4 × 12`、锚点间距 `8px`、最大宽度 `320px`、单层柔和阴影 `0 4 12`。边框与间距随 DPI 缩放，文字采用灰度抗锯齿并按小数缩放保留真实字高。

## Motion & Micro-interaction

WinOne 的动效是**克制、机械且功能性的**，只用于引导注意、确认操作和状态切换：

- **节奏与曲线**：标准时长落在 140–200 ms（不超出 250 ms），使用 `ease-out` 或非过冲减速曲线；功能性位移统一采用 `design.MotionStandard`（Fluent UI `durationNormal = 200ms`、`curveDecelerateMin = cubic-bezier(0.33, 0, 0.1, 1)`，见 `@modules/nativeui/design/motion.go`）。
- **无装饰运动**：从当前位置平滑重定向，不弹跳、不放大、不悬停上浮、不延迟首帧出现、不做装饰性循环动画（仅进度加载指示器使用 `1s linear` 旋转）。
- **提示与控件微交互**：悬停提示在 450 ms 停留延时（连续悬停热切换 350 ms）后以 140 ms `ease-out` 淡入（MyGo 与划词浮窗共用）；“i”说明图标在所在行悬停或聚焦时以 150 ms 淡入；开关滑块使用 140 ms 位移；多级菜单实现开启延时、关闭延时与安全三角区。
- **减少动效尊重**：系统开启“减少动效”偏好时，所有位移与过渡立即就位（时长归零）。

| 场景 | 时长 | 延时 | 曲线 | 来源 |
| --- | --- | --- | --- | --- |
| 开关与状态切换 | `140ms` | `0ms` | `ease-out` | `@apps/desktop-mygo/kit/layout.go` |
| “i” 说明图标显隐 | `150ms` | `0ms` | `ease-out` | `@apps/desktop-mygo/kit/layout.go` |
| 悬停提示淡入（含热切换） | `140ms` | `450ms`（热切换 `350ms`） | `ease-out` | `@modules/nativeui/hint/style.json` |
| 标准功能性位移（`design.MotionStandard`） | `200ms` | `0ms` | `cubic-bezier(0.33, 0, 0.1, 1)` | `@modules/nativeui/design/motion.go` |

## Voice & Content Strategy

界面文案是设计系统不可分割的一部分，统一遵守以下内容准则（行为细节见 `@docs/working-rules/ui.md`）：

- **语气与表达**：直白、克制、面向用户任务与结果。文案只说明当前操作、可观察结果和必要限制，不暴露配置迁移、内部架构等实现过程，不写与实际位置相反的方位词，不使用营销夸饰或口语感叹。
- **标点规范（强约束）**：所有自有中英文 UI 文案**不加句末标点，文案中禁止使用句号**（按钮、标题、说明、悬停提示、占位提示、状态、确认框、错误及通知均遵守；每段或每行末尾不留句号、问号、感叹号、省略号、逗号、分号或冒号）。内部需要分句时用逗号、分号或换行，成对引号与括号保留；网址、文件名、版本号、小数、代码中的点以及用户输入/OCR/AI 输出原文保持原样。
- **标题与分组命名**：采用任务或对象名称（如“外观”“快捷键”“本地网关”），不写“基础能力”“配置项”等内部术语；页面顶部不重复显示大标题，标签已命名的唯一分组不再重复标题；中英文长度变动不导致标题或导航无谓换行。
- **按钮与状态文案**：动作按钮使用明确动词短语（如“启用”“批量移除”“添加”“预设”“设置”），避免空泛的“确定/提交”；空闲表单不单独显示“空闲”状态行；空状态说明缺什么并提供直接操作入口；错误提示必须说明失败原因与下一步动作。
- **说明文字分类策略**：

| 内容类型 | 呈现方式 | 写法与入口 |
| --- | --- | --- |
| 重复标题含义、只描述“点这里做什么”的说明 | 删除 | — |
| 有用的补充（格式、范围、默认行为） | 名称旁的“i”悬停提示 | 直接传给 `kit.Row` / `Toggle` / `Stack` / `Choices` / `Section` 的说明参数 |
| 字段下方的格式说明（没有可挂靠的名称） | 只显示“i”，文字在提示里 | `kit.HelpHint(c, text)` |
| 风险、限制、不可逆后果、禁用原因、错误原因、状态、数据值、空列表说明 | 名称下方常显 | `kit.Visible(text)` |
| 操作失败反馈 | 页面内提示条或字段旁内联错误 | `kit.Notice`（相关内容上方）或 `kit.InlineError`（字段旁），写原因和下一步 |

- **“i”与悬停提示边界**：“i”在所在行悬停或获得焦点时显示（150 ms 淡入），可用 `Tab` 到达，聚焦后立即显示提示，读屏通过描述读到全文；开关与单选的提示直接挂在控件本身，“i”只作视觉标记；没有名称的 `kit.Stack` 把“i”放在行右上角。悬停提示仅用于纯图标按钮、“i”与折叠侧栏项；文字按钮、标签、选择框、列表和分隔线不加重复提示。

## Components

WinOne 原生组件直接复用 `apps/desktop-mygo/kit` 与共享模块，不自绘近似控件或另造设计系统：

- **按钮与加载** → `@apps/desktop-mygo/kit/controls.go` — `Button`, `PrimaryButton`, `DangerButton`, `GhostButton`, `IconButton`, `CompactIconButton`, `OutlineIconButton`, `Loader`
- **输入、选择与分段** → `@apps/desktop-mygo/kit/fields.go` — `Select`, `Segmented`, `PathField`, `TextInput`
- **分组、行、开关与折叠组** → `@apps/desktop-mygo/kit/layout.go` — `Page`, `WidePage`, `Section`, `Group`, `Panel`, `Row`, `Stack`, `Indented`, `Toggle`, `Choices`, `Facts`, `Disclosure`, `HelpHint`
- **标签页** → `@apps/desktop-mygo/kit/tabs.go` — `Tabs`, `SubTabs`
- **对话框** → `@apps/desktop-mygo/kit/dialog.go` — `Dialog`
- **提示条、状态、空状态与徽标** → `@apps/desktop-mygo/kit/notice.go` — `Notice`, `InlineError`, `Status`, `Empty`, `Skeleton`, `Badge`, `SuccessBadge`
- **长文阅读与代码块** → `@apps/desktop-mygo/kit/reading.go` — `ReadingTheme`, `CodeBlock`
- **悬停提示样式源** → `@modules/nativeui/hint/style.json`
- **结果窗与托盘菜单** → `@apps/result-ui/theme.go`, `@third_party/systray/menu_style_windows.go`

```yaml
components:
  canvas:
    backgroundColor: "{colors.light-background}"
    textColor: "{colors.light-text}"
    typography: "{typography.body}"
  panel:
    backgroundColor: "{colors.light-panel}"
    textColor: "{colors.light-text}"
    typography: "{typography.label}"
    rounded: "{rounded.lg}"
    padding: "{spacing.row-pad-y}"
  panel-divider:
    backgroundColor: "{colors.light-hairline}"
    height: 1px
  sidebar:
    backgroundColor: "{colors.light-sidebar}"
    textColor: "{colors.light-text-muted}"
    typography: "{typography.body}"
  nav-item-selected:
    backgroundColor: "{colors.light-selected}"
    textColor: "{colors.light-text}"
    rounded: "{rounded.md}"
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.light-on-primary}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 14px
  button-primary-hover:
    backgroundColor: "{colors.light-primary-hover}"
    textColor: "{colors.light-on-primary}"
  button-primary-pressed:
    backgroundColor: "{colors.light-primary-pressed}"
    textColor: "{colors.light-on-primary}"
  button-secondary:
    backgroundColor: "{colors.light-surface}"
    textColor: "{colors.light-text}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 14px
  button-secondary-hover:
    backgroundColor: "{colors.light-surface-hover}"
    textColor: "{colors.light-text}"
  button-secondary-pressed:
    backgroundColor: "{colors.light-surface-pressed}"
    textColor: "{colors.light-text}"
  button-danger:
    backgroundColor: "{colors.light-danger}"
    textColor: "{colors.light-on-danger}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 16px
  input:
    backgroundColor: "{colors.light-surface}"
    textColor: "{colors.light-text}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 12px
  notice-info:
    backgroundColor: "{colors.light-info-soft}"
    textColor: "{colors.light-text}"
    typography: "{typography.help}"
    rounded: "{rounded.lg}"
    padding: "{spacing.notice-pad-y}"
  notice-error:
    backgroundColor: "{colors.light-danger-soft}"
    rounded: "{rounded.lg}"
    padding: "{spacing.notice-pad-y}"
  inline-error:
    backgroundColor: "{colors.light-panel}"
    textColor: "{colors.light-danger}"
    typography: "{typography.help}"
  notice-warning:
    backgroundColor: "{colors.light-warning-soft}"
    rounded: "{rounded.lg}"
    padding: "{spacing.notice-pad-y}"
  status-warning:
    backgroundColor: "{colors.light-panel}"
    textColor: "{colors.light-warning}"
    typography: "{typography.caption}"
  badge-success:
    backgroundColor: "{colors.light-success-soft}"
    rounded: "{rounded.full}"
    padding: "{spacing.tooltip-pad-y}"
  status-success:
    backgroundColor: "{colors.light-panel}"
    textColor: "{colors.light-success}"
    typography: "{typography.caption}"
  skeleton:
    backgroundColor: "{colors.light-skeleton}"
    rounded: "{rounded.xs}"
    height: 14px
  dialog:
    backgroundColor: "{colors.light-panel}"
    textColor: "{colors.light-text}"
    typography: "{typography.dialog-title}"
    rounded: "{rounded.xl}"
    padding: "{spacing.dialog-pad}"
    width: 420px
  canvas-dark:
    backgroundColor: "{colors.dark-background}"
    textColor: "{colors.dark-text}"
    typography: "{typography.body}"
  panel-dark:
    backgroundColor: "{colors.dark-panel}"
    textColor: "{colors.dark-text}"
    typography: "{typography.label}"
    rounded: "{rounded.lg}"
    padding: "{spacing.row-pad-y}"
  panel-divider-dark:
    backgroundColor: "{colors.dark-hairline}"
    height: 1px
  sidebar-dark:
    backgroundColor: "{colors.dark-sidebar}"
    textColor: "{colors.dark-text-muted}"
    typography: "{typography.body}"
  nav-item-selected-dark:
    backgroundColor: "{colors.dark-selected}"
    textColor: "{colors.dark-text}"
    rounded: "{rounded.md}"
  button-primary-dark:
    backgroundColor: "{colors.dark-primary}"
    textColor: "{colors.dark-on-primary}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 14px
  button-primary-dark-hover:
    backgroundColor: "{colors.dark-primary-hover}"
    textColor: "{colors.dark-on-primary}"
  button-primary-dark-pressed:
    backgroundColor: "{colors.dark-primary-pressed}"
    textColor: "{colors.dark-on-primary}"
  button-secondary-dark:
    backgroundColor: "{colors.dark-surface}"
    textColor: "{colors.dark-text}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 14px
  button-secondary-dark-hover:
    backgroundColor: "{colors.dark-surface-hover}"
    textColor: "{colors.dark-text}"
  button-secondary-dark-pressed:
    backgroundColor: "{colors.dark-surface-pressed}"
    textColor: "{colors.dark-text}"
  button-danger-dark:
    backgroundColor: "{colors.dark-danger}"
    textColor: "{colors.dark-on-danger}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 16px
  input-dark:
    backgroundColor: "{colors.dark-surface}"
    textColor: "{colors.dark-text}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 12px
  notice-info-dark:
    backgroundColor: "{colors.dark-info-soft}"
    textColor: "{colors.dark-text}"
    typography: "{typography.help}"
    rounded: "{rounded.lg}"
    padding: "{spacing.notice-pad-y}"
  notice-error-dark:
    backgroundColor: "{colors.dark-danger-soft}"
    rounded: "{rounded.lg}"
    padding: "{spacing.notice-pad-y}"
  inline-error-dark:
    backgroundColor: "{colors.dark-panel}"
    textColor: "{colors.dark-danger}"
    typography: "{typography.help}"
  notice-warning-dark:
    backgroundColor: "{colors.dark-warning-soft}"
    rounded: "{rounded.lg}"
    padding: "{spacing.notice-pad-y}"
  status-warning-dark:
    backgroundColor: "{colors.dark-panel}"
    textColor: "{colors.dark-warning}"
    typography: "{typography.caption}"
  badge-success-dark:
    backgroundColor: "{colors.dark-success-soft}"
    rounded: "{rounded.full}"
    padding: "{spacing.tooltip-pad-y}"
  status-success-dark:
    backgroundColor: "{colors.dark-panel}"
    textColor: "{colors.dark-success}"
    typography: "{typography.caption}"
  skeleton-dark:
    backgroundColor: "{colors.dark-skeleton}"
    rounded: "{rounded.xs}"
    height: 14px
  dialog-dark:
    backgroundColor: "{colors.dark-panel}"
    textColor: "{colors.dark-text}"
    typography: "{typography.dialog-title}"
    rounded: "{rounded.xl}"
    padding: "{spacing.dialog-pad}"
    width: 420px
  tooltip:
    backgroundColor: "{colors.tooltip-background}"
    textColor: "{colors.tooltip-text}"
    typography: "{typography.tooltip}"
    rounded: "{rounded.sm}"
    padding: "{spacing.tooltip-pad-x}"
```

### 控件尺寸

| 元素 | 尺寸（DIP） |
| --- | --- |
| 按钮、输入框、选择框高度（`kit.ControlHeight`） | 36；危险按钮内边距 `8 × 16`，幽灵按钮 `8 × 12`；`kit.Button` / `kit.PrimaryButton` 沿用 MyGo 默认 `6 × 14`（库内用它补偿非活动窗口主按钮的 1 DIP 边框，改动会让按钮在窗口失焦时变宽），这是 4 DIP 网格的唯一例外 |
| 图标按钮 / 紧凑图标按钮 / 浮动轮廓按钮 | 36 × 36 / 28 × 28 / 40 × 40 |
| 普通图标 / 紧凑按钮内图标 | 16 / 15 |
| 开关（`kit.Toggle`） | 36 × 20 |
| 复选框、单选点 | 16 × 16 |
| 说明“i” | 20 圆形热区，图标 16 |
| 托盘菜单（`@third_party/systray/menu_style_windows.go`） | 行高 40，左侧图标区 `12 + 20`，文字起点 `44`，右侧 `12`，分隔行 `12`（内绘 1 物理像素线） |

### 控件选用模式

- **常规设置行**：左边名称，右边控件（`kit.Row`）；整行宽控件如路径、长文本、列表用 `kit.Stack`；整行可点击开关用 `kit.Toggle`。
- **互斥选择**：带后果说明的互斥选项用 `kit.Choices`；少量互斥短选项用 `kit.Segmented`；长列表或带图标用 `kit.Select`。
- **折叠分组**：页面级折叠组使用 `kit.Disclosure`（标题与面板行共用 `24` DIP 左对齐）；行内次级选项使用 `ui.Collapsible`。

## Do's and Don'ts

### Do

- **Do** 保持界面层 90% 为黑、白、灰中性色，将 `Primary`（近黑/近白）严格保留给主按钮、开关打开、选中标记与单选点。
- **Do** 保留数据与状态颜色（图表序列、模型 `Free` 徽标、应用与供应商图标、链接类型底色），区分“界面中性”与“数据有色”。
- **Do** 让所有普通文本和次要文本在共享不透明表面上保持 WCAG AA（≥ 4.5:1）对比度，并通过 `kit/theme_test.go` 校验。
- **Do** 严格采用 4 DIP 间距网格与 `kit` 排版角色，面板行内边距使用 `16 × 24`，分组之间保留 `40` DIP 留白。
- **Do** 将风险、限制、不可逆后果、禁用原因、错误原因、状态和空列表说明用 `kit.Visible` 保持常显，补充说明收进“i”悬停提示并保持键盘可达。

### Don't

- **Don't** 在页面代码里硬编码字面颜色值、随意字号或非 4 倍数间距。
- **Don't** 使用渐变、玻璃高光、霓虹色、彩色状态点、彩色左边框或装饰性悬停上浮/弹跳动画。
- **Don't** 卡片套卡片（不在 `Panel` 内再套带边框面板），不在分组之间额外画分割线，不在页面顶部写重复大标题。
- **Don't** 使用大于 `600` 的字重，不靠加粗表现选中态，不新增小于 `12px` 的字号。
- **Don't** 在 16 DIP 复选框之外使用小于 `8px` 的圆角。
- **Don't** 在自有中英文 UI 文案末尾加句号等任何句末标点，也不为文字按钮、标签、选择框或列表添加重复悬停提示。

## Token Sources & Sync

下图说明 WinOne 各原生界面从哪里读取令牌（实线表示代码直接读取，虚线表示数值手工同步）：

```mermaid
flowchart LR
    D[modules/nativeui/design/theme.go<br>颜色·圆角·字体] --> K[apps/desktop-mygo/kit<br>字号·间距·组件]
    D --> R[apps/result-ui/theme.go<br>结果窗尺寸]
    H[modules/nativeui/hint/style.json<br>悬停提示] --> K
    H --> R
    H --> P[build/prepare-capture-native.mjs<br>winone/hint_style.h]
    C[build/capture-native-visual.mjs<br>截图界面视觉适配] -. 数值手工同步 .- D
    N[modules/capture-native<br>连续采集窗、工具栏自定义] -. 数值手工同步 .- D
    I[build/windows/installer.nsi<br>安装器] -. 数值手工同步 .- D
    T[third_party/systray/menu_style_windows.go<br>托盘菜单] -. 数值手工同步 .- D
```

截图界面、安装器和托盘菜单无法直接导入 Go 令牌，数值按 `## Colors` 手工同步。截图上游代码不直接修改：`@build/capture-native-visual.mjs` 在构建时把上游的石板蓝灰、翡翠绿、玫红和玻璃渐变映射到本规范（`winone/visual_tokens.h`），锚点变化时构建失败。改动任一令牌时，同一提交内同步修改令牌源、所有使用面与本文。

## Surface Inventory

| 界面 | 实现 | 对齐方式 |
| --- | --- | --- |
| 设置窗口 | `apps/desktop-mygo`（MyGo） | `kit` 组件与 `modules/nativeui/design` 令牌 |
| 结果窗口、划词工具栏、快捷助手、学习、模型菜单 | `apps/result-ui`、`modules/nativeui/modelmenu` | 同一份令牌；结果区内用留白分隔原文与结果，不加分割线 |
| 悬停提示 | `modules/nativeui/hint/style.json` | 设置、结果窗（含链接预览）、划词工具栏（`WinOneHintPopup`）、截图/贴图工具栏与 OCR 反馈（`WinOneHintPopup`）共用 |
| 截图界面 | 上游截图代码 + `@build/capture-native-visual.mjs` | 构建时映射到本规范色彩与圆角；工具栏间距 8、按钮圆角 8、提示 8、菜单 12、工具栏 16 |
| 连续采集窗、工具栏自定义菜单、录制/工具栏选项对话框 | `modules/capture-native` | 手写 Win32/D2D 颜色、圆角 12、间距 16/8、控件高 36、字体 `Microsoft YaHei UI`；列表选中色由系统绘制 |
| 托盘菜单 | `@third_party/systray/menu_style_windows.go` | `## Colors`（托盘菜单）与 `## Components`（控件尺寸） |
| 互联悬浮收件窗 | `apps/host/interconnect_entry_windows.go` | 系统按钮；白底、`Microsoft YaHei UI` 14、边距 12、按钮间距 8、高 36 |
| 安装器与卸载器 | `@build/windows/installer.nsi`（NSIS MUI2） | 白色页头、主文字 `#181818`、不写页头副标题；完成和中断状态保留 |
| 置顶边框、手势轨迹 | 用户设置 | 颜色由用户选择或跟随系统强调色，不按本规范改写 |
| 系统通知、文件对话框、系统托盘提示 | Windows 绘制 | 不在 WinOne 控制范围 |

## Workflow & Verification

### 新增或修改界面的步骤

1. 先查找现成 `kit` 组件；没有时用令牌组合，不在页面硬编码颜色、字号或非 4 倍数间距。
2. 说明文字按 `## Voice & Content Strategy` 分类：删除、放进“i”提示或使用 `kit.Visible`。
3. 生成截图：`WINONE_SHOTS=<_temp 目录>` 运行页面的 `TestShots`，得到深浅色、1000/560 宽度图片；结果窗、托盘菜单分别使用 `WINONE_SHOTS` 和 `WINONE_MENU_RENDER_OUTPUT`。
4. 按下方验收清单逐项核对截图，修复后再看一次。
5. 若改动了本文或令牌，运行规范校验与原生 UI 编译测试：
   - `npx -y -p "@google/design.md" designmd lint DESIGN.md`
   - `build/build-desktop-mygo.ps1` 与 `build/test-native-ui.ps1`

### 验收清单

- [ ] `npx -y -p "@google/design.md" designmd lint DESIGN.md` 输出 0 error、0 warning。
- [ ] 颜色只来自 `## Colors`，白底上没有过浅的边框或文字。
- [ ] 间距全是 4 的倍数；面板行内边距 `16 × 24`，组间距 `40`。
- [ ] 圆角符合 `## Shapes`，复选框以外没有小于 `8` 的圆角。
- [ ] 标题 `600` 字重、主文字色；说明与元数据用次要文字色。
- [ ] 没有卡片套卡片、没有多余分割线、没有解释性副标题。
- [ ] 常显文字只剩名称、必需信息和数据；补充说明都在“i”里。
- [ ] 深色、浅色、1000 与 560 宽度下没有错位、截断、遮挡和不必要换行。
- [ ] 键盘可以到达所有“i”和隐藏的次要操作。

### 修改本规范

- **改令牌**：同一提交内修改令牌源文件（`@modules/nativeui/design/theme.go`、`@modules/nativeui/hint/style.json` 等）、手工同步使用面、本文对应 YAML 与说明表格，运行 `designmd lint DESIGN.md` 并重新截图验收。
- **新增组件或模式**：先写入本文，再实现。
- **历史设计资料**：`@docs/WinOne设置设计语言.md`、`@docs/统一体验与设计依据.md`、`@docs/体验重构计划.md` 只作研究依据；数值与本文冲突时以本文为准。
