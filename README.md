<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="internal/branding/logo-dark.png">
  <img src="internal/branding/logo.png" alt="WinOne" width="96">
</picture>

# WinOne

截图、识字、翻译与桌面管理，常用工具放在一起。

![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-555555) ![Version](https://img.shields.io/badge/version-0.1.1-555555) [![License](https://img.shields.io/badge/license-GPLv3-555555)](LICENSE)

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

WinOne 是面向 Windows 11 的桌面工具集。截取屏幕、提取图片文字、翻译选中的内容，或管理常用程序，都可以从同一个入口完成。

在首页按需开启功能，平时通过快捷键或托盘菜单调用。界面支持简体中文和英文，主题可选浅色、深色或跟随系统。

## 可以用来做什么

- **截图与录制**：框选屏幕，添加箭头、文字、序号或马赛克；支持滚动长截图、视频和 GIF 录制。
- **提取与翻译文字**：识别图片中的文字，连续采集多个区域，修改识别结果后复制；也可翻译截图或贴在屏幕上的图片。
- **划词与快速提问**：选中文字后翻译、解释或继续提问；用快捷助手直接输入问题，或运行自定义指令。
- **英语学习**：查看选中单词的释义、例句和发音，整理需要复习的词条。
- **管理程序**：添加常用程序，设置启动顺序、时间计划和托盘收纳方式。
- **桌面便捷操作**：让指定窗口保持在最前面，配置鼠标手势和文件、文件夹链接。
- **设备间传文件**：通过互联助手发送文件、文件夹或文字，也可在局域网中分享文件。

## 下载与上手

适用于 **Windows 11 x64**。部分功能需要 **Microsoft Edge WebView2 Runtime**。

当前正式版为 **0.1.1**。请在 [Releases](https://github.com/OUBIGFA/WinOne/releases/tag/v0.1.1) 下载安装器。

取得安装包后：

1. 运行安装器，按提示完成安装。
2. 从开始菜单打开 **WinOne**，进入首页。
3. 开启“截图助手”，按 `Shift + A` 并拖动鼠标框选区域，确认截图工具栏出现。
4. 添加标注后，在选区内双击，图片即复制到剪贴板；保存图片可使用工具栏上的保存按钮。

需要翻译或 AI 问答时，先打开“AI 服务”，添加供应商或登录支持的账号，再选择日常使用的模型。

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

开启后，点击截图工具栏或贴图上的“翻译”，译文才会显示在图片中，不会自动翻译新截图或贴图。按 `Tab` 对照原图与译图。贴图中可按住 `Shift` 拖选范围，只翻译局部文字。

### 按习惯调整

- 在“设置”中切换语言和主题，选择起始页面及侧栏显示方式。
- 在划词助手或快捷助手中调整功能按钮的顺序、显示状态和自定义指令。
- 在“AI 服务”中管理多个供应商和模型；需要供其他应用使用时，可按需开启本地网关。
- 关闭设置窗口后，已开启的功能继续在托盘运行。需要结束程序时，从托盘菜单选择“退出 WinOne”。

## 注意

- 截图和本地文字识别无需连接 AI 服务。在线翻译、AI 问答和在线朗读需要网络；相应服务可能要求账号或密钥，并按其规则计费。
- 在线服务会接收你提交的文字；图片是否发送取决于所选功能和模型。处理私密内容前，请确认所用服务。
- 截图时默认连续采集文字的选项处于关闭状态，可在“截图助手 → 截图后”中开启。
- 更新前先退出 WinOne，再运行新安装器覆盖安装。在线更新尚未开放。
- 更多显示器、HDR 和长时间使用场景仍需验证，已验证范围见[开发状态](docs/development.md)。

## 来源与许可

WinOne 以 [GNU GPL v3](LICENSE) 发布。第三方代码、模型和素材保留各自的版权与许可。

感谢 Tools3000、ShareX、WinTray、Magpie、MyGo、RapidOCRLite、Umi-OCR、SnapFind 等开源项目。完整来源与许可说明见[第三方声明](THIRD-PARTY-NOTICES.md)。

更多项目资料见[文档索引](docs/README.md)。
