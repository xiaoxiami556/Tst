# Tst

Tst is a GPL-3.0-or-later fork of [Tomoru](https://github.com/ACAne0320/Tomoru), focused on Windows and fully on-device models: it detects the computer's memory and graphics card, recommends a local recognition + translation model pair, and downloads it in one click. It also adds an English email reply assistant and casual Chinese-to-English translation for chat and comments. Tomoru's name, icon and mascot are not used; upstream attribution and license notices are preserved.

> MVP in development. Releases and installers are not published yet; do not use the upstream Tomoru downloads for Tst.


- **Subtitles for anything**: videos, streams, games, meetings. Listen to all of your computer's
  sound, or just one app's (say, a stream in the browser while you play a game). Drag the subtitles
  anywhere, onto another screen too, resize and lock them so clicks pass through, and hide them
  from screen recordings.
- **On your computer or in the cloud, your call**: speech recognition and translation can both run
  fully offline on your computer, or use cloud services. Pick local, and your audio and text never
  leave your computer; pick the cloud, and data goes only to the service you chose.
- **Translate ahead**: no waiting for the speaker to finish. You see the gist of the first half
  right away, then the full translation once the sentence ends, so you're never stuck waiting on a
  stream.
- **Scenes and glossaries**: speech recognition often mishears names and moves as similar words
  (*ニンフィア / Sylveon* heard as *インフィア*, *メテオ / Meteor* as *メデオ*), and translators often
  take names literally (*クラウド / Cloud* translated as "cloud"). Make a scene for the anime,
  streamers or games you watch: names stay consistent, misheard originals get fixed too, and with
  your own chat API, Tst can learn new names from your subtitle history.
- **Translate text on screen too**: unvoiced game dialogue, signs in a video, stream chat. Press
  `⌥⇧S` (`Alt+Shift+S` on Windows and Linux) and select part of the screen, or take a screenshot first and
  press the shortcut, and the translation shows up. The same card's toolbar translates, saves the
  original, pins the picture, recognizes its text (shown for selecting: drag over any
  part and copy just that, or copy it all; `Alt+Shift+O` screenshots and recognizes in
  one go), or copies the original.
  On macOS, Windows, and Linux with GNOME, KDE
  Plasma or X11, you can also turn on selection translation: select text in a browser, a PDF or a
  game wiki, and click the button that appears next to it.
- **Reply in English, formally or not**: write your points in Chinese and get a ready-to-send
  English email, with a literal back-translation to check it against your points. For chat and
  comments, casual translation (`Alt+Shift+C`) turns Chinese into short, natural English with
  contractions — no greetings or sign-offs, emoji kept, and the same literal back-translation
  check that it has not drifted from what you wrote.
- In English, Simplified and Traditional Chinese, Japanese and Korean, light and dark.

## Download

| Platform | Requirements |
|---|---|
| macOS | macOS 26 or later, Apple silicon |
| Windows | Windows 10/11, x64 or arm64 |
| Linux | x64, Ubuntu 22.04 or newer; arm64, Ubuntu 24.04 or newer (GNOME or KDE) |

### Install from Releases

Download the latest installer from [Releases](https://github.com/xiaoxiami556/Tst/releases). Tst updates itself after installation.

- **macOS**: Open the `.dmg` and drag Tst to Applications. On first launch, allow it in System Settings › Privacy & Security › **Open Anyway** (not yet notarized by Apple).
- **Windows**: Run the setup installer. When SmartScreen warns, click **More info**, then **Run anyway**.
- **Linux**: Use the terminal command below for auto-updates across distributions. A `.deb` package is also in Releases (without auto-updates).

### Install from terminal

Downloads, verifies, and installs the latest version (no first-launch warning on macOS or Windows; auto-updates on Linux):

```sh
# macOS and Linux
curl -fsSL https://github.com/xiaoxiami556/Tst/releases/latest/download/install.sh | sh
```

```powershell
# Windows (PowerShell)
irm https://github.com/xiaoxiami556/Tst/releases/latest/download/install.ps1 | iex
```

## Privacy

- **No microphone**: Tst listens only to what your computer plays, never your microphone.
- **Local or cloud, your choice**: Local engines keep audio and text on your computer. Cloud engines send data only to the service you pick.
- **Nothing saved unless you want it**: Subtitle history is off by default and stays on your computer when turned on. Screen and selection translations are not saved.
- **Selection translation is opt-in**: Off by default, never touches your clipboard, and translates text only when you click the button.

For details on permissions, audio capture, and how each feature handles data, see [docs/privacy.md](docs/privacy.md).

## Making bilingual videos

Tst is for watching. If you make videos with bilingual subtitles and care about getting them
right, try [OpenBBQ](https://github.com/ACAne0320/OpenBBQ), another project of mine: give an AI
agent a video link or file, and you get bilingual subtitles you can edit (ASS) and the video with
them burned in. Names it learns from one creator's videos carry over to their next ones, and you
can polish every line in its review view or in Aegisub before you publish.

## Development

To build from source, run checks, or explore the codebase, see the
[development guide](docs/development.md) and [architecture](docs/architecture.md).

Want to contribute? See [CONTRIBUTING](CONTRIBUTING.md). Report security issues as
[SECURITY](SECURITY.md) says.

## Credits

| For | Project | By |
|---|---|---|
| Email, casual translation, pictures, recognition and subtitles (the recommended on-device 4B / 8B models) | [Qwen3-VL](https://github.com/QwenLM/Qwen3-VL) | [Qwen team](https://huggingface.co/Qwen) |
| Translation (the free cloud API, 2B / 9B / 35B; the on-device 2B / 9B models) | [Index-Translate](https://github.com/bilibili/Index-Translate) | [bilibili's Index team](https://huggingface.co/IndexTeam) |
| Translation (the on-device 1.8B / 7B models) | [Hy-MT3](https://github.com/Tencent-Hunyuan/Hy-MT3) | [Tencent Hunyuan](https://github.com/Tencent-Hunyuan) |
| Speech recognition | [SenseVoice](https://github.com/QwenAudio/SenseVoice) | [Alibaba's Qwen Audio team](https://github.com/QwenAudio) |
| Speech recognition | [Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) | [Alibaba's Qwen team](https://github.com/QwenLM) |
| Speech recognition on macOS | [Apple speech recognition](https://developer.apple.com/documentation/speech/speechanalyzer) | [Apple](https://www.apple.com) |
| UI framework | [MyGo](https://github.com/egoist/mygo) | [EGOIST](https://github.com/egoist) |
| Running on-device recognition | [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) | [k2-fsa](https://github.com/k2-fsa) |
| Running on-device translation and Qwen3-ASR | [llama.cpp](https://github.com/ggml-org/llama.cpp) | [ggml-org](https://github.com/ggml-org) |
| Voice activity detection | [Silero VAD](https://github.com/snakers4/silero-vad), converted to Core ML by [FluidInference](https://huggingface.co/FluidInference/silero-vad-coreml) | [Silero](https://silero.ai) |
| Icons | [Kubai Icons](https://icons.kubai.design) | [Kubai087](https://github.com/kubai087) |
| Icons | [Lucide](https://lucide.dev) | [Lucide contributors](https://github.com/lucide-icons) |
| Live2D modeling guide for the website | [build-live2d](https://github.com/stvlynn/build-live2d) | [stvlynn](https://github.com/stvlynn) |

The free cloud translation model is Index-Translate's. If you like it, give it a star on
[GitHub](https://github.com/bilibili/Index-Translate)!

The [third-party license inventory](docs/third-party-licenses.md) has each project's version,
license and notices.

Special thanks to:

- [LINUX DO](https://linux.do) for supporting open-source software
- [Appinn](https://www.appinn.com) for supporting open-source software
- [Awesome MyGo](https://awesomemygo.dev/apps/tomoru) for listing Tst in its showcase
- [Ruanyifeng's Weekly (Issue 420)](https://www.ruanyifeng.com/blog/2026/11/weekly-issue-420.html) for featuring Tst


## Contributors

<p align="center">
  <a href="https://tomoru.acane.dev/en/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-0-left.svg" width="0.5%" alt=""></a><a href="https://github.com/elviscai"><img align="top" src="https://tomoru.acane.dev/staff/elviscai.svg" width="11%" alt="elviscai"></a><a href="https://github.com/benisakura"><img align="top" src="https://tomoru.acane.dev/staff/benisakura.svg" width="11%" alt="benisakura"></a><a href="https://github.com/ShirazuNagisa"><img align="top" src="https://tomoru.acane.dev/staff/shirazunagisa.svg" width="11%" alt="ShirazuNagisa"></a><a href="https://github.com/TARS-snail"><img align="top" src="https://tomoru.acane.dev/staff/tars-snail.svg" width="11%" alt="TARS-snail"></a><a href="https://github.com/JapanACGlover"><img align="top" src="https://tomoru.acane.dev/staff/japanacglover.svg" width="11%" alt="JapanACGlover"></a><a href="https://github.com/NikoCat233"><img align="top" src="https://tomoru.acane.dev/staff/nikocat233.svg" width="11%" alt="NikoCat233"></a><a href="https://github.com/zhangnjsd"><img align="top" src="https://tomoru.acane.dev/staff/zhangnjsd.svg" width="11%" alt="zhangnjsd"></a><a href="https://github.com/fisk26449-sketch"><img align="top" src="https://tomoru.acane.dev/staff/fisk26449-sketch.svg" width="11%" alt="fisk26449-sketch"></a><a href="https://github.com/vanjune"><img align="top" src="https://tomoru.acane.dev/staff/vanjune.svg" width="11%" alt="vanjune"></a><a href="https://tomoru.acane.dev/en/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-0-right.svg" width="0.5%" alt=""></a><br><a href="https://tomoru.acane.dev/en/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-1-left.svg" width="6%" alt=""></a><a href="https://github.com/GBoxer"><img align="top" src="https://tomoru.acane.dev/staff/gboxer.svg" width="11%" alt="GBoxer"></a><a href="https://github.com/Axianixx"><img align="top" src="https://tomoru.acane.dev/staff/axianixx.svg" width="11%" alt="Axianixx"></a><a href="https://github.com/yihanglee-cn"><img align="top" src="https://tomoru.acane.dev/staff/yihanglee-cn.svg" width="11%" alt="yihanglee-cn"></a><a href="https://github.com/7Mrlan"><img align="top" src="https://tomoru.acane.dev/staff/7mrlan.svg" width="11%" alt="7Mrlan"></a><a href="https://github.com/Miser117"><img align="top" src="https://tomoru.acane.dev/staff/miser117.svg" width="11%" alt="Miser117"></a><a href="https://github.com/atiati123"><img align="top" src="https://tomoru.acane.dev/staff/atiati123.svg" width="11%" alt="atiati123"></a><a href="https://github.com/N0rth-W1nd"><img align="top" src="https://tomoru.acane.dev/staff/n0rth-w1nd.svg" width="11%" alt="N0rth-W1nd"></a><a href="https://github.com/Hao4Wang"><img align="top" src="https://tomoru.acane.dev/staff/hao4wang.svg" width="11%" alt="Hao4Wang"></a><a href="https://tomoru.acane.dev/en/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-1-right.svg" width="6%" alt=""></a>
</p>

<p align="center"><a href="https://tomoru.acane.dev/en/contributors/">See what each of them did</a></p>


## License

The code is licensed under the GNU General Public License v3.0 or later ([LICENSE](LICENSE)). The
name, icons and mascot are not: see [TRADEMARKS](TRADEMARKS.md).
