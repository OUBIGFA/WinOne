# 划词通用读取（2026-11-15）

目标：优先按来源提供的只读选区能力取词，覆盖消息列表、自绘正文、标准输入框及浏览器；对缺少只读选区接口的程序，仅在明确满足文本选区证据或手动快捷键意图时才进入剪贴板复制回退，避免日常拖动、点击和对象选择误触发复制。已有用户主动设置的应用排除仍保留。

## 原因

本机 AyuGram 版本为 7.2.9。对应上游消息区域把消息暴露为 `QAccessible::ListItem`，子项为 `Cell`，选中文字通过 `QKeySequence::Copy` 交给 `copySelectedText()`。原读取器仅允许若干文本控件类型，或当前光标为 I-beam 的容器进入兼容复制，因此这类可正常复制的消息区域会被拒绝。

另一个独立问题是鼠标目标与键盘焦点的读取结果混在一起：目标缺少选区接口时，另一个焦点控件的 `empty` / `unrelated` 可覆盖它，阻止后续取词。单独增补一个软件名称不能修正这两个控制点。

## 当前流程

1. 在独立读取进程中核对前台窗口、进程、焦点和鼠标起止点的归属；检查候选路径的密码属性。来源失效或敏感字段立即停止。
2. 按鼠标起点、终点、焦点收集并去重候选路径。鼠标按下时，空闲读取器可先请求正文的文本接口，让按需加载的应用准备选区。读取时优先取文档提供的完整选区，文档没给出选文时再查命中路径上的段落和文本。遇到输入框就留在框内。该路径没有选区能力时，再读取旧无障碍接口明确返回的选中文字。`Name`、`Value` 和整篇文档均不作为选区。
3. 读取器按实际目标记录失败状态。其他控件的空选区不覆盖目标的“接口不支持”。只有原生窗口代理、正文树尚未就绪时，保留有上限的结构事件等待；成功路径不等待。
4. 自动触发的兼容复制回退遵循对象选择与手势门禁（2026-12-24 收紧）：
   - 有些自绘文档声明支持选区，实际只返回空列表或空指针。此时，仅当用户确实拖动且按下或松开时出现文本光标，才允许进一步尝试兼容复制。复制前复用鼠标松开后的单次只读重查，以最新结果为准。只有插入光标的范围仍算空选区。
   - UIA `SelectionItemPattern` 已选对象项（无 `TextPattern` 的 `TreeItem`、`TabItem`、`DataItem`）及 MSAA `IAccessible::get_accSelection` 返回的非文本对象角色统一标记为 `non_text`，直接拒绝自动与手动复制回退，避免复制文件、树节点或表格行对象。
   - 桌面与任务栏壳层窗口（`Progman`、`WorkerW`、`Shell_TrayWnd`、`Shell_SecondaryTrayWnd`）在非 `IDC_IBEAM` 光标下的鼠标拖拽、双击不发起自动读取；`Shift+Click` 仅在无 `Ctrl`/`Alt` 修饰且同一窗口内存在前一次点击锚点时才识别为扩选。
   - 自动 `Ctrl+A` 仅允许 UIA/MSAA 只读选区读取，绝不合成复制按键；鼠标操作命中滚动条、滑块、标题栏、标签页、按钮、表头、菜单、工具栏、树控件等交互控件，或呈缩放/自定义非标准光标时，均不进入自动复制回退。
   - 鼠标自动回退要求按下或抬起任一时刻采样到 `IDC_IBEAM`，或标准箭头/手型光标落在 `Edit`、`Document`、`Text`、`Group` 文本容器上；键盘 `Shift+方向/起止/翻页` 自动回退要求焦点位于 `Edit`、`Document`、`Text`。手动取词快捷键在来源无 `non_text` 与敏感字段时仍允许对 `unsupported` / `empty` 发起复制回退。
5. Host 等待选择组合键释放，优先发送带专用标记的 `Ctrl+Insert`，非终端 GUI 程序在超时未响应时回退尝试 `Ctrl+C`；终端类进程排除 `Ctrl+C`，避免误发中断信号。
6. 保存原剪贴板，等待内容变化后读取；收到内容即可继续。按所有者和用户复制/剪切版本检查并发变化，在同一剪贴板锁内恢复原内容，并写入 `ExcludeClipboardContentFromMonitorProcessing`、`CanIncludeInClipboardHistory=0` 与 `CanUploadToCloudClipboard=0` 零值标记（快照阶段不保存旧标记），避免剪贴板还原动作再次写入 `Win+V` 历史或触发外部剪贴板监听工具。带文件载荷的结果不当作选中文字。取消和读取超时不会发布工具栏成功结果。

恢复剪贴板所需的短命窗口在发送复制键前创建。无法保存原格式、恢复失败、按键注入失败等仍返回真实错误。读取进程保留单实例队列、总超时和 Job Object 子进程回收；剪贴板清理不随读取取消而中断。没有新增常驻进程或后台持续轮询。

键盘和手动取词优先把工具栏放在选区旁；复制回退没有选区位置时使用当前鼠标位置，不再落到屏幕原点。

## WinOne 自身的标准复制

MyGo 0.9.0 的基础输入框与可选段落原先只接受 `Ctrl+C`。在共享输入派发中把 `Ctrl+Insert` 交给原复制命令，保持输入框、跨段选区、富文本复制和密码保护一致。原始按键观察、自定义输入回调和其他快捷键不变，不为某个页面分别补处理。

版本仍为核对到的最新正式版 0.9.0，来源提交及许可未变。改编输入和新增测试登记在 `third_party/mygo-winone/source.json`；构建从锁定模块生成仓库内副本，不修改系统 Go 模块缓存。

## 验证入口与边界

- `build/test-selection.ps1`：离线检查手势、复制键、组合键释放、用户并发复制/剪切识别、手动意图与鼠标来源传递、读取取消和子进程回收，以及 Host 的选区会话与诊断。
- `build/build-selection.ps1`：读取决策回归与 Rust 读取器编译。已用旧逻辑复现焦点结果覆盖目标的问题。
- 在私有桌面运行 `build/test-selection-reader.ps1 -DocumentOnly`，配合独立的 `-OutputDirectory` 和本地工具链，检查跨进程文档与段落选区、延迟加载、复制资格和敏感字段。该模式不切换前台，不发送复制键。
- `build/test-native-ui.ps1 -Modules desktop-mygo -Packages github.com/egoist/mygo/ui -Run '^TestWinOneStandardCopy'`：真实组件的内存渲染，覆盖精确跨段选区、输入内容不变、原复制键、空选区及密码。旧实现复现不响应标准复制键，第一次接入还暴露只复制末段的问题；最终由共享派发统一处理。

Go 协议测试的独立测试程序在 `TestMain` 先处理读取协议，避免递归运行整套测试和污染 JSON 输出。协议断言使用测试专用启动预算，产品 1.5 秒读取超时未放宽；取消与挂起进程树仍单独验证。

最终受影响范围检查通过：Host/selection 两包全部测试和静态检查、Rust 决策测试与编译、MyGo UI 库及设置/结果窗口全部测试。扩大源码检查中的 `TestResultWriteTimesOutAndRejectsReuseOfTruncatedStream` 曾超过测试的 3 秒等待；对应生产代码未修改，随后的完整 Host/selection 两包复测通过。保留原失败记录，不把未重新完整执行的整库检查改记为通过。

私有桌面的原生读词夹具无法取得前台，返回 `Owned selection fixture could not become foreground`，输入桌面未切换。本次没有操作用户正在使用的 AyuGram，也没有把源码对照或组件测试记为 AyuGram 聊天窗口的实测通过。完整验证和安装器来源以 `dist/reports/selection-robustness-20261115/` 的交付记录为准。

完整程序包从干净提交 `84d14fa18a52e5e407023f23faa8ac02a1e0b47f` 重建，8 个本项目 Go 程序与 3 个安装辅助程序均核对同一来源。5,883 个包文件、安装器及对应卸载器通过校验。固定安装器已更新为 261,515,465 字节，SHA-256 为 `39e90fd93faa60c2ed080086a78753adf92249e74b36949d70118b3c91db0eef`；配套卸载器 SHA-256 为 `b9d313dc7f4e1f9747aa9172f09d0140da70f0b38b05d85b78104e8801c0e697`。校验文件和 `release-info.json` 同步，旧包保留在 `_temp/selection-robustness-20261115-01a1dda3/prior-release/`。

本次脚本、候选包、构建中间目录和对应的临时源码登记已进入回收站，5 份回收凭据及旧包备份均核对通过。第一次源码目录回收被 Windows 取消；该目录有 10 条超过 260 字符的路径，缩短本次临时目录名后最长路径由 289 降至 249 字符，使用同一回收实现完成清理。原失败、路径变更和最终结果分别保存在交付证据目录的 `cleanup-first-attempt.json`、`cleanup-path-shortening.json` 和 `cleanup-summary.json`，没有永久删除回退。

能力边界：应用既不提供可读取的选区、也不接受标准复制时仍无法取词；密码、禁止复制内容、权限边界及来源已改变的请求不会强行读取。不承诺所有软件或网站可用，不用 OCR 或整篇文档冒充精确选区。

## 对照来源

仅核对接口行为，没有引入上游源码或新的第三方依赖。

- [Cherry Studio 2.2.12](https://github.com/CherryHQ/cherry-studio/blob/v2.2.12/src/main/services/selection/SelectionService.ts) 使用 [selection-hook 2.1.2](https://github.com/0xfullex/selection-hook/blob/v2.1.2/src/windows/core/engine.cc)，依次尝试 UIA、旧无障碍接口与受限的兼容复制。
- OpenCode 桌面端的 [Rune 文本接口](https://github.com/anomalyco/rune/blob/68bbb641ccfa3d4f0539004b57fbacc8cc7c52cd/crates/rune-a11y/src/windows/text_move.rs) 可以在文档支持选区时返回空指针。[文本节点加载条件](https://github.com/anomalyco/rune/blob/68bbb641ccfa3d4f0539004b57fbacc8cc7c52cd/crates/rune-a11y/src/windows/wrapper.rs) 说明了哪些接口查询会请求生成正文行。

- [AyuGram 7.2.9 消息列表实现](https://github.com/AyuGram/AyuGramDesktop/blob/d4b7546e77f93ac4c9bb53a3fcf7e9ffbbecf1b5/Telegram/SourceFiles/history/history_inner_widget.cpp)：消息角色、复制命令与复制限制。
- [Qt 标准快捷键](https://doc.qt.io/qt-6/qkeysequence.html#standard-shortcuts)：Windows Copy 的 `Ctrl+C` 和 `Ctrl+Ins`。
- [MyGo 0.9.0](https://github.com/egoist/mygo/tree/4811a2869b5a66d2b7e21a9eb5993fcff544460b)：共享输入派发、基础编辑器与跨段选区的复制路径。
