<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="internal/branding/logo-dark.png">
  <img src="internal/branding/logo.png" alt="WinOne" width="96">
</picture>

# WinOne

在一个应用中截图、识别文字、翻译内容和管理桌面。

![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-555555) [![Version](https://img.shields.io/github/v/release/OUBIGFA/WinOne?color=555555)](https://github.com/OUBIGFA/WinOne/releases/latest) [![License](https://img.shields.io/badge/license-GPLv3-555555)](LICENSE)

简体中文 | [English](README.en.md)

</div>

## 界面预览

[![WinOne 首页：按需开启截图助手、划词助手、快捷助手、程序管理和便捷功能](docs/images/readme/home.png)](docs/images/readme/home.png)

<details>
<summary>截图设置：复制、贴图、原位翻译与连续采集</summary>

[![截图设置：截图后处理、原位翻译、连续采集和保存位置](docs/images/readme/capture.png)](docs/images/readme/capture.png)

</details>

<details>
<summary>AI 服务：管理供应商与选择模型</summary>

[![AI 服务设置：示例供应商、模型列表与连接设置](docs/images/readme/ai-services.png)](docs/images/readme/ai-services.png)

</details>

<details>
<summary>外观设置：主题、语言与起始页面</summary>

[![外观设置：深浅主题、中英文界面、侧栏和起始页面](docs/images/readme/settings.png)](docs/images/readme/settings.png)

</details>

四张预览使用中文界面与示例设置，点击图片可查看原图。

## 项目说明

WinOne 是 Windows 11 桌面工具集。你可以截取屏幕、提取图片文字、翻译内容和管理常用程序。

在首页开启需要的功能，然后通过快捷键或托盘菜单使用。界面支持简体中文和英文。主题可选浅色、深色或跟随系统。

## 可以用来做什么

- **截图与录制**：截取屏幕区域或滚动长图。添加箭头、文字、序号或马赛克。录制视频或 GIF。
- **识别与翻译**：提取图片文字，修改后复制。连续采集多个区域的文字。翻译截图或贴图。
- **划词与提问**：翻译或解释选中的文字，并继续提问。通过快捷助手输入问题或执行自定义指令。
- **英语学习**：查看单词释义、例句和发音。整理需要复习的词条。
- **程序管理**：设置程序的启动顺序和时间。将程序收纳到托盘。
- **便捷功能**：置顶窗口、设置鼠标手势、创建文件和文件夹链接，或安排定时关机。
- **互联助手**：在设备之间传送文件、文件夹或文字。在局域网中分享文件。

## 下载与上手

适用于 **Windows 11 x64**。部分功能需要 **Microsoft Edge WebView2 Runtime**。

从[正式版下载页](https://github.com/OUBIGFA/WinOne/releases/latest)下载 `WinOne-setup.exe`。

1. 运行 `WinOne-setup.exe`，按提示完成安装。
2. 从开始菜单打开 **WinOne**。窗口显示首页。
3. 在首页开启“截图助手”。
4. 按 `Shift + A`，进入截图选区。
5. 拖动鼠标框选区域。选区旁出现截图工具栏。
6. 在选区内双击，将图片复制到剪贴板。

需要标注或保存图片时，使用截图工具栏上的对应按钮。

需要翻译或 AI 问答时，先在“AI 服务”中添加供应商或登录支持的账号。勾选可用模型后，选择日常模型。

## 按需使用

### 常用快捷键

相关功能开启后可使用以下默认快捷键；已有自定义设置会保留。

| 操作 | 默认快捷键 |
| --- | --- |
| 打开 WinOne | `Alt + A` |
| 开始截图 | `Shift + A` |
| 识别选区文字并复制 | `Shift + C` |
| 截图翻译 | `Alt + Shift + A` |
| 打开快捷助手 | `Ctrl + Shift + Q` |
| 切换鼠标所在窗口的置顶状态 | `Alt + Q` |

可在对应功能的快捷键设置中改键；“打开 WinOne”位于“设置 → 启动与快捷键”。

### 在图片中显示译文

在“截图助手 → 截图后”中开启“截图与贴图原位翻译”。这个选项默认关闭，更改后自动保存。

开启后，点击截图工具栏或贴图上的“翻译”，在图片中显示译文。新截图和贴图不会自动翻译。按 `Tab` 对照原图与译图。只翻译贴图中的一部分时，先按住 `Shift` 拖选范围，再点击“翻译”。

### 在线更新

在线更新从 0.1.2 开始提供。使用 0.1.1 或更早版本时，请从正式版下载页取得新版安装器。

支持在线更新的版本按以下步骤操作：

1. 打开“设置 → 关于与诊断”。
2. 点击“检查更新”。
3. 发现新版本后，点击“下载更新”。
4. 下载完成后，点击“立即更新”。
5. 如果出现未保存内容提示，先处理提示。WinOne 随后退出并安装新版本。
6. 安装完成后，点击“完成”。保留勾选“立即启动 WinOne”即可重新打开程序。

“自动更新”默认关闭。开启后，WinOne 自动检查和下载新版，仍需点击“立即更新”才安装。关闭设置窗口不会中断下载。下载失败时可重试，现有配置会保留。

### 按习惯调整

- 在“设置”中切换语言和主题，选择起始页面及侧栏显示方式。
- 在划词助手或快捷助手中调整功能按钮的顺序、显示状态和自定义指令。
- 在“AI 服务”中管理多个供应商和模型；需要供其他应用使用时，可按需开启本地网关。
- 关闭设置窗口后，已开启的功能继续在托盘运行。需要结束程序时，从托盘菜单选择“退出 WinOne”。

## 注意

- 截图和本地文字识别不需要 AI 服务。在线翻译、AI 问答和在线朗读需要网络。服务可能要求账号或密钥，也可能收取费用。
- 在线服务会接收你提交的文字。是否发送图片取决于所选功能和模型。处理私密内容前，请确认所用服务。
- 截图时默认连续采集文字的选项处于关闭状态，可在“截图助手 → 截图后”中开启。
- 手动运行新安装器前，先从托盘选择“退出 WinOne”。覆盖安装会保留现有配置。
- 更多显示器、HDR 和长时间使用场景仍需验证，已验证范围见[开发状态](docs/development.md)。

## 来源与许可

WinOne 以 [GNU GPL v3](LICENSE) 发布。第三方代码、模型和素材保留各自的版权与许可。

感谢 Tools3000、ShareX、WinTray、Magpie、MyGo、RapidOCRLite、Umi-OCR、SnapFind 等开源项目。完整来源与许可说明见[第三方声明](THIRD-PARTY-NOTICES.md)。

更多项目资料见[文档索引](docs/README.md)。
