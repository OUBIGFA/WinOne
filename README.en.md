<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="internal/branding/logo-dark.png">
  <img src="internal/branding/logo.png" alt="WinOne" width="96">
</picture>

# WinOne

Screen capture, text recognition, translation, and desktop tools in one place.

![Platform](https://img.shields.io/badge/platform-Windows%2011%20x64-555555) ![Version](https://img.shields.io/badge/version-0.1.1-555555) [![License](https://img.shields.io/badge/license-GPLv3-555555)](LICENSE)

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

WinOne brings everyday desktop tools together on Windows 11. Capture your screen, extract text from images, translate selected text, or manage your apps from one place.

Enable the tools you need on Home, then use shortcuts or the system tray menu. Choose English or Simplified Chinese, with a light, dark, or system theme.

## What you can do

- **Capture and record**: select a screen region and add arrows, text, numbered steps, or mosaic effects. Capture scrolling pages or record videos and GIFs.
- **Extract and translate text**: collect text from multiple screen regions, correct recognition results, and copy them. Translate captures or images pinned to your screen.
- **Ask from anywhere**: select text to translate, explain, or ask follow-up questions. Open Quick assistant to type a question or use a custom action.
- **Learn English**: look up word meanings, examples, and pronunciation, and organize words for review.
- **Manage apps**: add programs, set their startup order and schedule, and manage them from the system tray.
- **Work with windows and files**: keep a window on top, configure mouse gestures, and create file or folder links.
- **Transfer between devices**: use Interconnect to send files, folders, or text, or share files on your local network.

## Download and get started

Requires **Windows 11 x64**. Some features need **Microsoft Edge WebView2 Runtime**.

The current official release is **0.1.1**. Download the installer from [Releases](https://github.com/OUBIGFA/WinOne/releases/tag/v0.1.1).

Once you have an installer:

1. Run the installer and follow the installation steps.
2. Open **WinOne** from the Start menu to see Home.
3. Enable **Capture assistant**. Press `Shift + A` and drag to select a region. The capture toolbar appears.
4. Add annotations, then double-click inside the region to copy the image. Use the toolbar's save button to save it.

For translation or AI questions, open **AI services** first. Add a provider or sign in with a supported account, then select your everyday model.

## Make it yours

### Common shortcuts

These defaults apply when the related tools are enabled. Your existing custom shortcuts are kept.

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

Under **Capture assistant → After capture**, enable **Translate captures and pinned images in place**. This option is off by default. Changes are saved automatically.

Translation starts when you click **Translate** on the capture toolbar or a pinned image. New images are not translated automatically. Press `Tab` to compare the original and translated image. On a pinned image, hold `Shift` and drag to translate only a selected area.

### Adjust everyday behavior

- Use **Settings** to change the language, theme, start page, and sidebar display.
- In Selection assistant or Quick assistant, change action order, hide actions, or add custom instructions.
- Manage multiple providers and models in **AI services**. Enable the local gateway if you want other apps to use them.
- Enabled tools keep running in the system tray after you close Settings. Choose **Exit WinOne** from the tray menu to quit.

## Before you use it

- Screen capture and local text recognition do not need an AI service. Online translation, AI questions, and online speech need a network connection. Services may require an account or key and may charge for use.
- Online services receive the text you submit. Whether images are sent depends on the feature and model. Check your chosen service before submitting private content.
- Starting each capture in text collection mode is off by default. Enable it under **Capture assistant → After capture** if needed.
- Quit WinOne before running a newer installer to update it. In-app updates are not available yet.
- Further testing is needed for additional display setups, HDR, and extended use. See the [development status](docs/development.md) for verified coverage (Chinese).

## Credits and license

WinOne is released under the [GNU GPL v3](LICENSE). Third-party code, models, and assets retain their own copyrights and licenses.

Thanks to Tools3000, ShareX, WinTray, Magpie, MyGo, RapidOCRLite, Umi-OCR, SnapFind, and the other open-source projects used by WinOne. See the [third-party notices](THIRD-PARTY-NOTICES.md) for full attribution and license details.

More project information is available in the [documentation index](docs/README.md) (Chinese).
