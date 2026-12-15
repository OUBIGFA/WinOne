# 截图工作流和 AI 基座更新

截图交互参考 [SnowAir Lite v0.1.33](https://github.com/CM-idea/SnowAir/tree/ef40880c3c9eeebec5b6105da48d2b3a243e474d)。继续使用 Tools3000 原生画布、WinOne 录制引擎和本机 OCR。直接引入的显示器采集代码、修改说明和许可见 `third_party/import-notices.json`；扫码引擎及依赖见 `third_party/capture-native-notices.json`。

## 截图功能对照

下表列出默认按键。截图助手的快捷键页可修改画布动作。输入文字时先处理文字编辑。

| 优先级与功能 | 入口与行为 | 接入与核对 |
| --- | --- | --- |
| 高 · 截图回溯 | 设置中选关闭、5、10 或 30 张。截图时 `Alt+P` 回看、`Alt+N` 前进，`Ctrl+H` 列表或清空 | `capture_history.cpp`；`repeat` 检查标注恢复和同一窗口。默认关闭，保留遮盖前原图，仅限当前截图进程 |
| 高 · 重截同一区域 | 可设置独立全局快捷键，默认不绑定。画布 `Ctrl+E` 复用上次选区。范围越界时重新框选 | `hotkeys_windows.go`、`capture_history.cpp`；`repeat` 检查选区与旧标注隔离 |
| 高 · 二维码和条码 | 普通未标注选区自动识别，`Ctrl+Q` 深度扫描。点击编号或结果可复制，网址需另行确认打开。贴图与文字一起识别 | `barcode.cpp`、`capture_collection.cpp`；真实 QR、Code 128 样本检查内容和坐标。另支持 EAN、UPC、Code 39、ITF |
| 高 · 双向长截图 | 手动向上、向下都可扩展，走过的区域不重复添加。保留自动滚动、过快提示与手动重拍 | `prepare-capture-native.mjs`；反复回滚的 480×320 视口与 480×640 原页面比对，覆盖内存和分段暂存 |
| 高 · 多选标注 | 移动工具下框选、Ctrl 或 Shift 点选、Ctrl+A 全选。拖动、加减键缩放、Ctrl+9 旋转位置、Ctrl+1 至 4 改色、Delete 删除，整组撤销 | `capture_group.cpp`；`repeat` 覆盖组操作。旋转改变几何坐标，不旋转字形 |
| 高 · 连续合并 | 连续采集至少两张，调序后横拼或竖拼，保留原尺寸，短边居中补白。进入当前画布继续标注和输出 | `capture_collection.h`、`collection_window.cpp`；`collection` 检查窗口、像素尺寸、顺序和撤销。上限 134217728 像素 |
| 高 · HDR 与多显示器 | 按显示器处理色调映射和旋转，采集失败回退，普通单屏保留既有路径 | `WinOneDisplay.cpp` 由构建适配生成；未在物理 HDR、异构显卡组合验收 |
| 中 · 录屏标注 | 录制控制栏右键选箭头、矩形、文字、撤销或清空。右键绘图区可恢复穿透 | `recording_overlay.h`；`recording` 检查箭头、矩形、撤销、清空、穿透 |
| 中 · 鼠标演示 | 同一菜单独立开关高亮、左键涟漪、轨迹和局部放大 | `recording_overlay.h`；放大镜要求至少 160×120 像素，取样限选区 |
| 中 · 按键显示 | 显式开启后显示方向键、翻页、Home、End、Esc、F5、F11 和组合修饰键，重复操作合并计数 | `recording_overlay.h`；不读取字母数字正文，不写按键日志。暂停时停止更新 |
| 中 · 原指针 | `Ctrl+M` 切换本次截图开始时的指针，不使用后来移动的位置 | `capture_history.cpp`、社区 `CursorOverlay`；仅实时截图，需系统指针可见 |
| 中 · 贴图专注 | 贴图右键选「只显示此贴图」，再次选择或关闭时恢复此前隐藏的贴图 | `PinWindow` 和 `PinContextMenuModel` 适配；不改变其他程序的窗口状态 |
| 中 · 动态贴图 | 贴图右键打开 GIF、动态 WebP 或 APNG，支持暂停、播放；录制完成后右键贴出 GIF | `animated_pin.h`；三格式两帧颜色和时长测试。文件上限 128 MiB，最多 1800 帧，解码像素总量上限 96×1024² |
| 中 · 标注复制 | 移动工具选中标注后 `Ctrl+C/V`。粘贴产生独立对象；没有选中时保留截图复制 | `capture_group.cpp`；`repeat` 检查粘贴、删除和撤销 |
| 中 · 连线与端点 | `L` 使用社区连线工具，切换折线、平滑和起止端点样式 | `CaptureInput`、`markup_preferences.h`；不替换原有箭头 |
| 中 · 荧光、聚光、水印 | `J/K/U` 或在自定义工具栏勾选。水印可输入文字、选择角度和透明度 | `capture_history.cpp`、社区 `MarkupEngine`，复用原有草稿字段；旧布局不自动扩展 |
| 中 · 静默反馈 | 不打开编辑器时，可分别启用完成提示、快门声。按实际输出区分复制、保存和贴图 | `CaptureApp::deliver`；两个开关默认关闭，取消或失败不提示成功 |
| 中 · 历史文字检索 | 启用回溯和本机识别后，`Ctrl+H` 输入关键词，留空查看全部 | `OcrClient::layout` 复用本机 OCR，不经云端。只索引启用后完成的截图；关闭索引清除文字 |

录屏探针在私有桌面操作真实控件，用合成源驱动真实 MP4、GIF 编码器。它验证文件、暂停、结束、自动停止、取消和绘图层生命周期，不能证明 Windows 实际采集画面中的叠加效果或高刷新率性能。未对真实用户桌面录制。

## Magpie 变更与接入

从 [v0.1.5728](https://github.com/yetone/magpie/tree/e26eb52900a4c2d5a13f188e102abb88e5e3de54) 更新到 [v0.1.6553](https://github.com/yetone/magpie/releases/tag/v0.1.6553)，固定提交 `35325438a252b143e7ff6084e7532afdacfa1fe7`。账号资源取自 [社区目录](https://github.com/magpie-community/plugins/tree/d2d161b2e85b081dce0f8401b0b4255bea6b20cd)，59 个更新到 62 个。保留既有凭据、用户指定的适配器、本机 OCR 和原翻译引擎。

| 上游变化 | WinOne 功能、保存与执行 | 核对方式 |
| --- | --- | --- |
| 模型目录、日期名称、自动发现和匹配规则 | 自定义供应商和账号的模型选择沿用本地偏好。发现、定时刷新和校验复用 `prepare-ai-discovery.mjs` 提取的上游规则，未主动覆盖的能力继续跟随目录 | `internal/ai` 发现与模型测试；AI 构建执行供应商测试 |
| 账号授权、重新授权和插件注册 | `build/build-ai.ps1` 适配 `AuthorizeAgain`。账号私有授权目录与共享插件代码分离。已安装插件只经内存登记的目录加载，拒绝未登记插件 | `provider_accounts_test.go`、`internal/plugin`，不读取真实账号 |
| 连接示例、请求头、代理测试 | 重生成 5 类 API 示例、7 组请求头、32 个界面标签和原代理探测函数。供应商和账号继续使用已有地址配置与保存入口 | `generate-native-magpie-*`、`sync-magpie-proxy.mjs`、`prepare-ai-proxy-probe.mjs` 校验并执行测试 |
| 网关路由、模型请求与流式响应 | `gateway_backend.go` 使用上游网关；已有账号限额、密钥、预算与协议路径继续使用原配置。独立聊天页隔离适配移至 `localkey.go`，进程内存检测跟随 `internal/proc` | `build/build-ai.ps1 -Test`，覆盖适配器、网关、供应商和插件，不调用真实在线服务 |
| 新增依赖与本地替换 | 对照 `go version -m` 登记 `winres`、`nfnt/resize` 及上游本地 `govalidator`。上游替换的 `clipboard` 不在本次 AI 程序依赖表中 | `verify-ai-source.mjs`、`verify-ocr-ai-notices.ps1` 逐项校验来源、锁文件、许可证和打包依赖 |

本次更新对象是已嵌入的 AI 基座，不引入 Magpie 独立桌面。上游命名代理库的故障切换组、模型路由组的别名和禁止改道、独立聊天、外部客户端接管、脱敏和同步界面不属于当前 WinOne 的入口。同步类型定义不代表在 WinOne 中提供了这些独立页面。
