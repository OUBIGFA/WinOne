# MyGo Windows 文件拖入兼容

按[架构与性能约定](../../docs/working-rules/architecture-performance.md)跟进 `github.com/egoist/mygo` 的最新开发版。模块版本、完整提交、Go h1 校验值和 MIT 许可全文路径见 [source.json](source.json)。

`build/prepare-mygo-filedrop.ps1` 校验锁定模块和许可，把完整上游复制到仓库生成缓存 `dist/resources/sources/mygo-winone-<版本>/`，再应用 `source.json` 声明的文件拖入、表格换行、标准复制键与首次绘制适配。脚本保存并逐文件校验缓存摘要，不改用户的 Go 模块缓存。构建设置窗、结果窗和运行 `test-native-ui` 时自动准备，直接调用 Go 前须先执行此入口。

兼容方式直接移植 WinOne 原 Rust `component_file_drop.rs`：只为管理员进程建立 Shell `WM_DROPFILES` 接收窗口，仅放行文件转移消息，外部拖动期间才显示；普通 OLE 路径原样保留。不自建 UI 命中派送：消息立即调用上游 `surface.dropFiles`，沿用 MyGo 已有的剪裁、模态层、嵌套入口与文件事件。不改证书、代理、系统设置、持久化服务或原生输入行为。

升级 MyGo 时重新查上游、核对基线/钩子并运行真实普通/管理员拖放，以及共享结果窗、设置窗口全套。上游正式修复该兼容路径后删除本适配，恢复直接模块依赖。

## Windows 原生窗口启动

普通不透明窗口先用 CPU 绘制页面。MyGo 在后台创建 D3D11 设备。部分驱动要到第一次绘制时才编译着色器。若此时有窗口已登记异步回调，`prepare_draw_windows.go` 在交出设备前用离屏纹理绘制通用、纯色和带样式的填充，完成后释放临时资源。失败时记录原因，窗口仍按上游流程绘制。软件设备和仅有同步合成窗口的启动不执行这一步。

窗口线程仍负责创建交换链和显示页面。首次启动测试须保留驱动初始化耗时，分别核对按钮可用时间和首次 GPU 帧。升级时在生成的 MyGo 模块中运行 `go test ./internal/gpu/d3d11 -run 'WinOne|PrepareMakesTheDevice|RendererWaitsForPrepare'`，检查设备交接与释放。

真实窗口检查入口为 `build/test-desktop-mygo-close.ps1 -UseGPU`。性能诊断 `build/benchmark-native-startup.ps1 -ObserveGPUHandoff` 单独记录 GPU 接管，不参与 300 ms 启动预算判定。

## Windows 标准复制键

`copy_shortcut.go` 在共享输入派发处把 `Ctrl+Insert` 交给已有复制命令。输入框、可选段落、跨段富文本与密码保护共用原逻辑；保留 `Ctrl+C`，不改变粘贴、剪切或其他快捷键。原始按键观察和自定义输入回调仍收到实际按键。该标准动作供用户和通用划词读取使用，不含软件名或窗口类的匹配规则。`copy_shortcut_windows_test.go` 在真实组件的内存渲染器中验证精确跨段选区、原快捷键、输入内容不变、空选区和密码。
