<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="internal/branding/logo-dark.png">
  <img src="internal/branding/logo.png" alt="WinOne" width="96">
</picture>

# WinOne

Capture your screen, recognize text, translate content, and manage desktop tools in one application.

![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-555555) [![Version](https://img.shields.io/github/v/release/OUBIGFA/WinOne?color=555555)](https://github.com/OUBIGFA/WinOne/releases/latest) [![License](https://img.shields.io/badge/license-GPLv3-555555)](LICENSE)

[简体中文](README.md) | English

</div>

## Preview

[![WinOne Home: enable Capture assistant, Selection assistant, Quick assistant, Program management, and Convenience](docs/images/readme/home.png)](docs/images/readme/home.png)

<details>
<summary>Capture settings: copying, pinned images, translation, and text collection</summary>

[![Capture settings: capture actions, in-place translation, text collection, and save location](docs/images/readme/capture.png)](docs/images/readme/capture.png)

</details>

<details>
<summary>AI services: manage providers and select models</summary>

[![AI services: a sample provider, model selection, and connection settings](docs/images/readme/ai-services.png)](docs/images/readme/ai-services.png)

</details>

<details>
<summary>Appearance: theme, language, and start page</summary>

[![Appearance settings: light and dark themes, interface language, sidebar, and start page](docs/images/readme/settings.png)](docs/images/readme/settings.png)

</details>

The four previews show the Chinese interface with sample settings. Click an image to view it at full size.

## About

WinOne is a set of desktop tools for Windows 11. It includes screen capture, text recognition, translation, and program management.

Enable the tools you need on Home. Use keyboard shortcuts or the system tray menu to operate them. The interface supports English and Simplified Chinese. You can select a light or dark theme, or use the system theme.

## What you can do

- **Capture and recording**: capture a screen region or a scrolling page. Add arrows, text, numbers, or mosaic effects. Record videos or GIFs.
- **Text recognition and translation**: extract text from images. Correct the text before you copy it. Collect text from several regions. Translate captures or pinned images.
- **Selection and questions**: translate or explain selected text. Ask more questions in the result window. Use Quick assistant for questions or custom actions.
- **English learning**: look up word meanings, examples, and pronunciation. Organize words for review.
- **Program management**: set program startup order and times. Move programs to the system tray.
- **Convenience tools**: keep windows on top, set mouse gestures, create file and folder links, or schedule a shutdown.
- **Interconnect**: transfer files, folders, or text between devices. Share files on your local network.

## Download and get started

Requires **Windows 11 x64**. Some features need **Microsoft Edge WebView2 Runtime**.

Download `WinOne-setup.exe` from the [official release page](https://github.com/OUBIGFA/WinOne/releases/latest).

1. Run `WinOne-setup.exe` and follow the installation instructions.
2. Open **WinOne** from the Start menu. The Home page appears.
3. Enable **Capture assistant** on Home.
4. Press `Shift + A` to start a capture.
5. Drag the pointer to select a region. The capture toolbar appears beside the region.
6. Double-click inside the region to copy the image.

To annotate or save the image, use the applicable capture toolbar button.

For translation or AI questions, open **AI services** first. Add a provider or sign in with a supported account. Enable the models you need. Then select your everyday model.

## Optional settings

### Common shortcuts

These defaults apply after you enable the related tools. WinOne keeps your existing custom shortcuts.

| Action | Default shortcut |
| --- | --- |
| Open WinOne | `Alt + A` |
| Start a capture | `Shift + A` |
| Recognize and copy text from a region | `Shift + C` |
| Capture and translate | `Alt + Shift + A` |
| Open Quick assistant | `Ctrl + Shift + Q` |
| Toggle always-on-top for the window under the pointer | `Alt + Q` |

Change shortcuts in each tool's settings. The shortcut for opening WinOne is under **Settings → Startup and shortcuts**.

### Show translations inside images

Under **Capture assistant → After capture**, enable **Translate captures and pinned images in place**. This option is off by default. WinOne saves changes automatically.

Click **Translate** on the capture toolbar or a pinned image to show the translation in that image. WinOne does not translate new images automatically. Press `Tab` to compare the original and translated images. To select part of a pinned image, hold `Shift` and drag the pointer. Then click **Translate**.

### Online updates

Online updates are a new feature for the next official release. For the published version 0.1.1, get a newer installer from the official release page.

In a version that supports online updates:

1. Open **Settings → About and diagnostics**.
2. Click **Check for updates**.
3. If a newer version is available, click **Download update**.
4. When the download is complete, click **Update now**.
5. If an unsaved work prompt appears, respond to it. WinOne then closes and installs the update.
6. When installation is complete, click **Finish**. Keep **Launch WinOne now** selected to open the program again.

**Automatic updates** is off by default. When enabled, WinOne checks for and downloads new versions. Installation starts only when you click **Update now**. Downloads continue after you close Settings. You can retry a failed download. Updates keep your existing settings.

### Adjust everyday behavior

- Use **Settings** to change the language, theme, start page, and sidebar display.
- In Selection assistant or Quick assistant, change the action order, hide actions, or add custom instructions.
- Manage providers and models in **AI services**. Enable the local gateway to let other applications use them.
- To close the program, select **Exit WinOne** from the tray menu. Closing Settings keeps enabled tools running.

## Before you use it

- Screen capture and local text recognition do not need an AI service. Online translation, AI questions, and online speech need a network connection. Services can require an account or key. Charges can apply.
- Online services receive the text you submit. The selected feature and model determine whether WinOne sends images. Check the selected service before you submit private content.
- Starting each capture in text collection mode is off by default. Enable it under **Capture assistant → After capture** if needed.
- Before you run a newer installer manually, select **Exit WinOne** from the tray menu. Installation keeps your settings.
- Further testing is needed for additional display setups, HDR, and extended use. See the [development status](docs/development.md) for verified coverage (Chinese).

## Credits and license

WinOne uses the [GNU GPL v3](LICENSE). Third-party code, models, and assets retain their own copyrights and licenses.

Thanks to Tools3000, ShareX, WinTray, Magpie, MyGo, RapidOCRLite, Umi-OCR, SnapFind, and the other open-source projects used by WinOne. See the [third-party notices](THIRD-PARTY-NOTICES.md) for full attribution and license details.

More project information is available in the [documentation index](docs/README.md) (Chinese).
