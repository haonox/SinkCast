# SinkCast

[![Apache License 2.0](doc/license.svg)](LICENSE)

**把远程面试里的提问变成实时中文字幕，让手机跟上每一次追问。**

[项目主页](https://haonox.github.io/SinkCast/) · [下载 Ubuntu 版](https://github.com/haonox/SinkCast/releases/latest) · [技术报告](doc/technical-report.md) · [反馈问题](https://github.com/haonox/SinkCast/issues)

![SinkCast 手机问答示意图。面试官询问如何避免重复扣库存，手机显示简短的参考回答。](doc/preview.svg)

面试官先讲了半分钟背景，最后只问了一句「那你会怎么处理？」SinkCast 可以保留前面的条件，帮你看清这句追问指什么。适合模拟面试、面试复盘和允许使用辅助工具的一对一远程面试。

- **边听边看。** 腾讯会议、Zoom 或浏览器的声音只要走系统默认输出，就能在电脑上实时转成字幕。默认本地运行，无需 GPU 或 API Key。
- **跟上追问。** 可选 DeepSeek 校对技术术语，结合本场对话补充省略的条件。推断内容单独标注，方便核对原话。
- **用自己的经历回答。** 提供简历和岗位说明后，每道题都会尝试生成一到三句口语化参考回答。简历依据不足时会提示你按真实经历回答。
- **扫码就能看。** 手机浏览器先显示问题，再更新回答。支持五档字号、深色模式和最近 30 道题，断线后自动重连。

## 先试试本地字幕

在 Ubuntu x86-64 桌面上下载并解压 [Linux amd64 发行包](https://github.com/haonox/SinkCast/releases/latest)，在解压后的目录中打开终端。首次使用需要联网下载约 128 MiB 的识别模型。

```bash
sudo apt install pulseaudio-utils curl bzip2
./scripts/download-model.sh
./bin/sinkcast start
```

看到 `Listening` 后，播放一段中文对话试试。按 Ctrl+C 结束。没有字幕时，运行 `./bin/sinkcast monitor` 检查音量。

## 把问答送到手机

1. 在当前目录新建 `.env`，写入一行 `DEEPSEEK_API_KEY=你的密钥`。
2. 将个人经历写入 `workspace/resume.md`，岗位要求写入 `workspace/job.md`。也可先执行下一步，让程序创建模板，填写后重新启动。
3. 手机和电脑连入同一个可信局域网，运行下面的命令，用手机相机扫描终端里的二维码。

```bash
./bin/sinkcast start --phone
```

只想在电脑上看回答，用 `--answer`。只想校对字幕，用 `--ai`。需要保存文字时，加上 `-o transcripts/interview.txt`。

> **使用前请确认参与者同意，并遵守面试规则。** 默认输出中的其他声音也会被转写。AI 模式会将文字和历史发送给 DeepSeek，生成回答时还会发送简历与岗位说明，可能产生费用。请移除敏感信息并核对 AI 结果。手机网页使用明文 HTTP，请勿分享配对链接或二维码。

[从源码构建、配置说明和常见问题 →](doc/technical-report.md)

## 开源许可

Copyright 2026 haonox。SinkCast 采用 [Apache License 2.0](LICENSE)，详见 [NOTICE](NOTICE)。第三方组件和单独下载的语音模型遵循各自的许可条款。
