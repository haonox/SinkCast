package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/haonox/SinkCast/internal/audio"
	"github.com/haonox/SinkCast/internal/background"
)

func startBackground(ctx context.Context, cmd *cobra.Command, opts recognitionOptions) error {
	if background.IsWorker() {
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		opts.partial = false
		return background.Worker(ctx, func(ctx context.Context, h *background.Handshake) error {
			opts.startup = h
			return start(ctx, cmd, opts)
		})
	}
	opts.info(cmd, "正在启动手机问答。配对后会将转写文字、上下文和简历、岗位资料发给 DeepSeek。")
	err := background.Launch(ctx, os.Args[1:], func(url, qr string) {
		cmd.PrintErrf("请用同一可信局域网的手机扫码或打开完整链接（HTTP 明文，请勿分享）\n%s\n", url)
		if isTerminal(cmd.ErrOrStderr()) {
			cmd.PrintErr(qr)
		}
		cmd.PrintErrln("等待手机连接，按 Ctrl+C 取消。")
	})
	if err != nil {
		return err
	}
	cmd.PrintErrln("手机已连接，SinkCast 已在后台运行。现在可以关闭终端。")
	if runtime.GOOS == "windows" {
		cmd.PrintErrln(`查看状态请运行 .\sinkcast.exe status，结束请双击 stop.bat。`)
	} else {
		cmd.PrintErrln("在项目目录运行 ./bin/sinkcast status 查看状态，运行 ./bin/sinkcast stop 结束。")
	}
	return nil
}

// Wait for actual audio frames before telling the launcher it can exit.
type pairedSource struct {
	audio.Sink
	startup *background.Handshake
}

func (s pairedSource) Capture(ctx context.Context, consume func(audio.Frame) error) error {
	ready := false
	return s.Sink.Capture(ctx, func(frame audio.Frame) error {
		if !ready {
			if err := s.startup.Ready(ctx); err != nil {
				return err
			}
			ready = true
		}
		return consume(frame)
	})
}

func newStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Check for a background phone session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			running, err := background.Running()
			if err != nil {
				return err
			}
			if running {
				fmt.Fprintln(cmd.OutOrStdout(), "SinkCast 后台会话正在运行或等待配对。")
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "SinkCast 后台未运行。")
			}
			return nil
		},
	}
}

func newStopCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the background phone session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := background.Stop(cmd.Context()); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "SinkCast 后台已停止。")
			return nil
		},
	}
}
