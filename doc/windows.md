# SinkCast · Windows x64 预览版

适用于 Windows 10 / 11 x64。压缩包已包含本地语音模型和运行库。

## 手机查看提问和参考回答

1. 将整个 ZIP 解压到一个新目录，例如 C:\SinkCast。升级时请保留旧目录里的个人配置。
2. 用记事本打开 .env，在 DEEPSEEK_API_KEY= 后填入自己的密钥，保存为 UTF-8，保留原文件名。
3. 可选。在 workspace\resume.md 填写简历，在 workspace\job.md 填写岗位要求。建议省略联系方式和保密信息。
4. 手机和电脑连上同一可信局域网。双击 start.bat，扫描终端中的二维码。若防火墙提示，请仅允许专用网络访问。
5. 可以最小化终端。按 Ctrl+C 停止，手机链接随后失效。

请在获得同意后使用。音频在本地识别。手机模式会将定稿文字、面试上下文、简历和岗位信息发给 DeepSeek。手机页面使用局域网 HTTP，请保管好含令牌的链接和二维码。

## 扫码后关闭终端（从 v0.2.0-preview.2 开始支持）

双击 start-background.bat，或在解压目录打开 PowerShell，运行

    .\start.bat --background

手机扫码并连接后，程序收到第一帧音频就会转入后台。双击脚本打开的窗口会自动关闭，原有的 PowerShell 会返回命令提示符，此时可以关闭窗口。配对前按 Ctrl+C 或关掉窗口会取消启动。

手机断开连接或关闭网页后，电脑仍会继续转写并调用 DeepSeek。面试结束请双击 stop.bat。也可以在解压目录用下面两条命令查看状态和结束后台会话。

    .\sinkcast.exe status
    .\sinkcast.exe stop

同一用户同时只能运行一个后台会话。需要指定耳机或热点地址时，将 --device 或 --phone-addr 参数追加到启动命令后面。

## 检查音频

在解压目录中打开 PowerShell。播放一段中文语音，运行以下命令即可离线测试，无需 API Key。

    .\sinkcast.exe start

默认监听一个播放设备。请让会议软件使用同一设备。其他应用在该设备上播放的声音也会被采集。SinkCast 不主动打开麦克风。

若看不到字幕，先列出播放设备，再用方括号内的编号检查音量。以下以 1 为例。

    .\sinkcast.exe devices
    .\sinkcast.exe monitor --device 1

按 Ctrl+C 停止。确认音量随播放变化后，指定该设备启动手机模式。

    .\start.bat --device 1

插拔耳机或更换输出设备后，请重新查看设备编号并重启。若手机连接失败，请确认 Wi-Fi 没有开启客户端隔离。也可以在 ipconfig 查到电脑的 Wi-Fi IPv4 地址后手动指定，例如

    .\start.bat --phone-addr 192.168.1.23:0

端口 0 表示自动选择空闲端口，请扫描新二维码。

## 从源码打包

在 Ubuntu 上安装 Go 1.25 或更新版本、Make、gcc-mingw-w64-x86-64、zip、curl 和 bzip2，在项目根目录执行 make package-windows。生成的 ZIP 和 SHA-256 文件位于 dist 目录。需要指定交叉编译器时设置 WINDOWS_CC。
