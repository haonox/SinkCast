# SinkCast

[![Apache License 2.0](doc/license.svg)](LICENSE)

**SinkCast** 是一款面向一对一中文远程面试的实时转写工具。它通过 Ubuntu 的**播放镜像（Monitor Source）**或 Windows 的**音频回环（WASAPI Loopback）**，直接采集经播放设备输出的声音。无论是浏览器中的视频，还是腾讯会议或 Zoom 中的通话，都无需单独适配。

SinkCast 在本地将面试官的提问实时转写为中文字幕。启用 DeepSeek 后，程序可结合面试上下文校对专业术语、补全追问中省略的信息，并根据你预先填写的简历和岗位要求，用一到三句话给出参考回答。

将手机与电脑接入同一可信局域网，在 Ubuntu 上运行 `./bin/sinkcast start --phone`，或在 Windows 上双击 `start.bat`，再用手机扫描终端中的二维码，即可在浏览器中实时查看问答。页面会先显示校对后的问题，参考回答生成后会自动显示在题目下方。

**Ubuntu 性能实测**　使用单个 CPU 推理线程转写 18 段合成语音时，测试进程的峰值内存约为 300 MiB。在两轮模拟面试中，SinkCast 为 28 道题中的 27 道生成了完整回答。从面试官问完到电脑端显示完整回答，等待时间中位数为 **3.11 秒**，不含手机端的传输和显示时间。[查看测试详情](doc/technical-report.md#6-验证与性能)

[项目主页](https://haonox.github.io/SinkCast/) · [下载 Ubuntu 版](https://github.com/haonox/SinkCast/releases/latest) · [下载 Windows x64 预览版](https://github.com/haonox/SinkCast/releases/download/v0.2.0-preview.2/sinkcast-v0.2.0-preview.2-windows-amd64.zip) · [技术报告](doc/technical-report.md) · [反馈问题](https://github.com/haonox/SinkCast/issues)

![SinkCast 手机问答示意图。面试官询问如何避免重复扣库存，手机显示简短的参考回答。](doc/preview.svg)

## Windows 10 / 11 x64 预览版

[下载 v0.2.0-preview.2](https://github.com/haonox/SinkCast/releases/download/v0.2.0-preview.2/sinkcast-v0.2.0-preview.2-windows-amd64.zip)，完整解压即可使用，已包含语音模型和运行库。想先试本地字幕，在解压目录打开 PowerShell，运行 `.\sinkcast.exe start`，再播放一段中文视频。

要在手机上查看问答，在 `.env` 中填写 DeepSeek API Key，双击 `start.bat` 后扫码。简历和岗位要求可选，分别填入 `workspace/resume.md` 和 `workspace/job.md`。新增的后台运行功能已在 Wine 中测试，尚待原生 Windows 真机验证。[Windows 使用说明](doc/windows.md) · [预览版发布页](https://github.com/haonox/SinkCast/releases/tag/v0.2.0-preview.2)

## Ubuntu · 先试试本地字幕

在 Ubuntu x86-64 桌面上下载并解压 [Linux amd64 发行包](https://github.com/haonox/SinkCast/releases/latest)，在解压后的目录中打开终端。首次使用需要联网下载约 128 MiB 的识别模型。

```bash
sudo apt install pulseaudio-utils curl bzip2
./scripts/download-model.sh
./bin/sinkcast start
```

本地字幕无需 GPU 或 API Key。看到 `Listening` 后，播放一段中文对话试试。按 Ctrl+C 结束。没有字幕时，运行 `./bin/sinkcast monitor` 检查音量。

## Ubuntu · 把问答送到手机

1. 在当前目录新建 `.env`，写入一行 `DEEPSEEK_API_KEY=你的密钥`。
2. 将个人经历写入 `workspace/resume.md`，岗位要求写入 `workspace/job.md`。也可先执行下一步，让程序创建模板，填写后重新启动。
3. 手机和电脑连入同一个可信局域网，运行下面的命令，用手机相机扫描终端里的二维码。

```bash
./bin/sinkcast start --phone
```

手机浏览器可以查看最近 30 道问答，支持五档字号、深色模式和断线重连。

只想在电脑上看回答，用 `--answer`。只想校对字幕，用 `--ai`。需要保存文字时，加上 `-o transcripts/interview.txt`。

> **使用前请确认参与者同意，并遵守面试规则。** 默认输出中的其他声音也会被转写。AI 模式会将文字和历史发送给 DeepSeek，生成回答时还会发送简历与岗位说明，可能产生费用。请移除敏感信息并核对 AI 结果。手机网页使用明文 HTTP，请勿分享配对链接或二维码。

[从源码构建、配置说明和常见问题 →](doc/technical-report.md)

## 扫码后关闭终端

手机问答从 **v0.2.0-preview.2** 开始支持后台运行，默认仍在前台运行。请下载 [Ubuntu x86-64 预览版](https://github.com/haonox/SinkCast/releases/download/v0.2.0-preview.2/sinkcast-v0.2.0-preview.2-linux-amd64.tar.gz) 或 [Windows x64 预览版](https://github.com/haonox/SinkCast/releases/download/v0.2.0-preview.2/sinkcast-v0.2.0-preview.2-windows-amd64.zip)。

| 操作 | Ubuntu | Windows PowerShell |
| --- | --- | --- |
| 启动并等待扫码 | `./bin/sinkcast start --phone --background` | `.\start.bat --background` |
| 查看状态 | `./bin/sinkcast status` | `.\sinkcast.exe status` |
| 停止 | `./bin/sinkcast stop` | `.\sinkcast.exe stop` |

看到“已在后台运行”后即可关闭终端。Windows 也可以双击 `start-background.bat`，配对成功后该窗口会自动关闭。**手机断开后转写和 AI 请求仍会继续**，面试结束请执行停止命令，或在 Windows 上双击 `stop.bat`。

## 开源许可

Copyright 2026 haonox。SinkCast 采用 [Apache License 2.0](LICENSE)，详见 [NOTICE](NOTICE)。第三方组件和语音模型遵循各自的许可条款。
