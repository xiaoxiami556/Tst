# Tst

Tst 是 [Tomoru](https://github.com/ACAne0320/Tomoru) 的 GPL-3.0-or-later 分支，专注 Windows 与完全本地模型：自动检测电脑内存和显卡，推荐本地识别 + 翻译模型组合并一键下载；同时增加英文邮件回复助手和聊天、评论用的口语中译英。本项目不使用 Tomoru 的名称、图标和吉祥物，上游署名与许可证声明予以保留。

> MVP 开发中，尚未发布安装包；请不要把上游 Tomoru 的下载当作 Tst。


- **看什么都能配字幕**：视频、直播、游戏、会议都能用。可以听系统的全部声音，也可以指定只听某一个应用（比如边打游戏边只听浏览器里的直播）。字幕可以自由拖动（也能拖到另一块屏幕）、缩放、锁定点击穿透，也能在录屏时自动隐藏。
- **本机或云端，自己决定**：语音识别和翻译都可以完全在本机离线运行，也可以使用云端服务。选择本地时，声音和文字不会离开你的电脑；选择云端时，数据只会发送给你所选的云端服务。
- **抢先翻译**：不等对方把整句话说完，先实时显示前半句的大意，说完后再更新为完整译文，看直播不用干等。
- **翻译场景和专名对照表**：语音识别容易把角色或招式听成近音词（比如把「ニンフィア（仙子伊布）」听成「インフィア」、把「メテオ（陨石）」听成「メデオ」），翻译模型也常把名字按字面硬翻（比如把「クラウド（克劳德）」译成「云」）。你可以按常看的番剧、主播或游戏建「场景」词表，不仅保证译名统一，连识别听错的原文字幕也会一起改对；接上你自己的对话 API，还能从字幕记录里学到新名字。
- **顺手翻译屏幕上的文字**：遇到没配音的游戏对话框、视频里的招牌或直播间弹幕，按 `⌥⇧S`（Windows 和 Linux 为 `Alt+Shift+S`）直接框选屏幕，或先截图再按快捷键，就能看到译文。同一张卡片的工具栏可翻译、保存原图、固定图片、识别文字（识别结果可拖选任意一段复制，也可复制全部；`Alt+Shift+O` 截图后直接识别）和复制原图。在 macOS、Windows，以及 GNOME、KDE Plasma 或 X11 下的 Linux 上，还可以打开划词翻译：在浏览器、PDF 或游戏 Wiki 里选中文字，点旁边出现的按钮就行。
- **用英文回复，正式随意都行**：用中文写要点，生成可直接发送的英文邮件，还能回译成中文逐字核对。聊天和评论则用口语翻译（`Alt+Shift+C`）：把中文翻成简洁地道的英文口语，带缩略形式，没有称呼和落款，emoji 保留；同样能回译成中文逐字核对，确认没有偏离原意。
- 界面支持简体中文、繁体中文、英文、日文和韩文；支持浅色和深色外观。

## 下载

| 平台 | 要求 |
|---|---|
| macOS | macOS 26 或更新，Apple 芯片 |
| Windows | Windows 10/11，x64 或 arm64 |
| Linux | x64：Ubuntu 22.04 或同样新的发行版；arm64：Ubuntu 24.04 或同样新的发行版（GNOME 或 KDE） |

### 安装包

从 [Releases](https://github.com/xiaoxiami556/Tst/releases) 下载最新版本，安装后会自动更新。

- **macOS**：打开 `.dmg` 并将 Tst 拖入「应用程序」。首次打开若提示无法验证（尚未经 Apple 公证），前往 系统设置 › 隐私与安全性，点击 **仍要打开**。
- **Windows**：运行安装程序。若 SmartScreen 警告，点击 **更多信息** › **仍要运行**。
- **Linux**：建议使用下方终端命令安装（适用各发行版且支持自动更新）。Releases 中也提供 `.deb` 安装包，但不支持自动更新。

### 终端安装

自动下载、校验并安装最新版本（macOS 和 Windows 无需上述首次打开步骤，Linux 支持自动更新）：

```sh
# macOS 和 Linux
curl -fsSL https://github.com/xiaoxiami556/Tst/releases/latest/download/install.sh | sh
```

```powershell
# Windows（PowerShell）
irm https://github.com/xiaoxiami556/Tst/releases/latest/download/install.ps1 | iex
```

## 隐私

- **不使用麦克风**：Tst 只听电脑播放的声音，不接触麦克风。
- **本地或云端由你决定**：选择本地引擎时，声音和文字都不会离开你的电脑；选择云端引擎时，数据只发给你选定的服务。
- **默认不保存记录**：字幕记录默认关闭，开启后也只存在你的电脑上，可随时删除；屏幕翻译和划词翻译不保存图片与译文。
- **划词翻译默认关闭**：不碰剪贴板，只在你点击翻译按钮后才把选中文字发给翻译引擎。

各功能的权限与数据处理详情见 [隐私与数据说明](docs/privacy_zh.md)。

## 制作双语视频

Tst 是用来边看边翻译的。如果你要制作双语字幕视频，对字幕质量有要求，可以试试我的另一个项目 [OpenBBQ](https://github.com/ACAne0320/OpenBBQ)：把视频链接或本地文件交给 AI Agent，就能得到可编辑的双语字幕（ASS）和烧录好字幕的成片。它从一位创作者的视频里学到的名字，会沿用到这位创作者之后的视频。发布前你还可以在它的校对界面或 Aegisub 里逐句精修。

## 开发

从源码构建、运行检查与测试见 [开发指南](docs/development_zh.md)，代码结构见 [架构说明](docs/architecture_zh.md)。

想要参与贡献？见 [贡献指南](CONTRIBUTING_zh.md)。安全问题请按 [安全策略](SECURITY_zh.md) 报告。

## 致谢

| 用途 | 项目 | 来自 |
|---|---|---|
| 邮件、口语翻译、截图、识别与字幕（推荐的本机 4B / 8B 模型） | [Qwen3-VL](https://github.com/QwenLM/Qwen3-VL) | [Qwen 团队](https://huggingface.co/Qwen) |
| 翻译（免费云端接口 2B / 9B / 35B、本机 2B / 9B 模型） | [Index-Translate](https://github.com/bilibili/Index-Translate) | [哔哩哔哩 Index 团队](https://huggingface.co/IndexTeam) |
| 翻译（本机 1.8B / 7B 模型） | [Hy-MT3](https://github.com/Tencent-Hunyuan/Hy-MT3) | [腾讯混元](https://github.com/Tencent-Hunyuan) |
| 语音识别 | [SenseVoice](https://github.com/QwenAudio/SenseVoice) | [阿里千问语音团队](https://github.com/QwenAudio) |
| 语音识别 | [Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) | [阿里千问团队](https://github.com/QwenLM) |
| 语音识别（macOS） | [Apple 语音识别](https://developer.apple.com/documentation/speech/speechanalyzer) | [Apple](https://www.apple.com.cn) |
| 界面框架 | [MyGo](https://github.com/egoist/mygo) | [EGOIST](https://github.com/egoist) |
| 运行本机识别模型 | [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) | [k2-fsa](https://github.com/k2-fsa) |
| 运行本机翻译模型和 Qwen3-ASR | [llama.cpp](https://github.com/ggml-org/llama.cpp) | [ggml-org](https://github.com/ggml-org) |
| 人声检测 | [Silero VAD](https://github.com/snakers4/silero-vad)，Core ML 版本由 [FluidInference](https://huggingface.co/FluidInference/silero-vad-coreml) 转换 | [Silero](https://silero.ai) |
| 图标 | [Kubai Icons](https://icons.kubai.design) | [Kubai087](https://github.com/kubai087) |
| 图标 | [Lucide](https://lucide.dev) | [Lucide 社区](https://github.com/lucide-icons) |
| 官网 Live2D 模型制作参考 | [build-live2d](https://github.com/stvlynn/build-live2d) | [stvlynn](https://github.com/stvlynn) |

默认的免费云端翻译模型由 Index-Translate 提供，喜欢的话去 [GitHub](https://github.com/bilibili/Index-Translate) 给它点个 Star 吧！

各项目的版本、许可证和声明见[第三方许可证清单](docs/third-party-licenses_zh.md)。

特别感谢：

- [LINUX DO](https://linux.do) 社区对开源项目的支持
- [小众软件](https://www.appinn.com) 对开源项目的支持
- [Awesome MyGo](https://awesomemygo.dev/apps/tomoru) 收录 Tst
- [阮一峰科技爱好者周刊（第 420 期）](https://www.ruanyifeng.com/blog/2026/11/weekly-issue-420.html) 介绍 Tst


## 贡献者

<p align="center">
  <a href="https://tomoru.acane.dev/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-0-left.svg" width="0.5%" alt=""></a><a href="https://github.com/elviscai"><img align="top" src="https://tomoru.acane.dev/staff/elviscai.svg" width="11%" alt="elviscai"></a><a href="https://github.com/benisakura"><img align="top" src="https://tomoru.acane.dev/staff/benisakura.svg" width="11%" alt="benisakura"></a><a href="https://github.com/ShirazuNagisa"><img align="top" src="https://tomoru.acane.dev/staff/shirazunagisa.svg" width="11%" alt="ShirazuNagisa"></a><a href="https://github.com/TARS-snail"><img align="top" src="https://tomoru.acane.dev/staff/tars-snail.svg" width="11%" alt="TARS-snail"></a><a href="https://github.com/JapanACGlover"><img align="top" src="https://tomoru.acane.dev/staff/japanacglover.svg" width="11%" alt="JapanACGlover"></a><a href="https://github.com/NikoCat233"><img align="top" src="https://tomoru.acane.dev/staff/nikocat233.svg" width="11%" alt="NikoCat233"></a><a href="https://github.com/zhangnjsd"><img align="top" src="https://tomoru.acane.dev/staff/zhangnjsd.svg" width="11%" alt="zhangnjsd"></a><a href="https://github.com/fisk26449-sketch"><img align="top" src="https://tomoru.acane.dev/staff/fisk26449-sketch.svg" width="11%" alt="fisk26449-sketch"></a><a href="https://github.com/vanjune"><img align="top" src="https://tomoru.acane.dev/staff/vanjune.svg" width="11%" alt="vanjune"></a><a href="https://tomoru.acane.dev/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-0-right.svg" width="0.5%" alt=""></a><br><a href="https://tomoru.acane.dev/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-1-left.svg" width="6%" alt=""></a><a href="https://github.com/GBoxer"><img align="top" src="https://tomoru.acane.dev/staff/gboxer.svg" width="11%" alt="GBoxer"></a><a href="https://github.com/Axianixx"><img align="top" src="https://tomoru.acane.dev/staff/axianixx.svg" width="11%" alt="Axianixx"></a><a href="https://github.com/yihanglee-cn"><img align="top" src="https://tomoru.acane.dev/staff/yihanglee-cn.svg" width="11%" alt="yihanglee-cn"></a><a href="https://github.com/7Mrlan"><img align="top" src="https://tomoru.acane.dev/staff/7mrlan.svg" width="11%" alt="7Mrlan"></a><a href="https://github.com/Miser117"><img align="top" src="https://tomoru.acane.dev/staff/miser117.svg" width="11%" alt="Miser117"></a><a href="https://github.com/atiati123"><img align="top" src="https://tomoru.acane.dev/staff/atiati123.svg" width="11%" alt="atiati123"></a><a href="https://github.com/N0rth-W1nd"><img align="top" src="https://tomoru.acane.dev/staff/n0rth-w1nd.svg" width="11%" alt="N0rth-W1nd"></a><a href="https://github.com/Hao4Wang"><img align="top" src="https://tomoru.acane.dev/staff/hao4wang.svg" width="11%" alt="Hao4Wang"></a><a href="https://tomoru.acane.dev/contributors/"><img align="top" src="https://tomoru.acane.dev/staff/row-1-right.svg" width="6%" alt=""></a>
</p>

<p align="center"><a href="https://tomoru.acane.dev/contributors/">看看每个人做了什么</a></p>


## 许可证

代码以 GNU 通用公共许可证 v3.0 或更新版本授权（[LICENSE](LICENSE)）。名称、图标和吉祥物不在此列：见 [商标说明](TRADEMARKS_zh.md)。
