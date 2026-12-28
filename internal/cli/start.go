package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/haonox/SinkCast/internal/asr"
	"github.com/haonox/SinkCast/internal/audio"
	"github.com/haonox/SinkCast/internal/deepseek"
	"github.com/haonox/SinkCast/internal/output"
	"github.com/haonox/SinkCast/internal/phone"
	"github.com/haonox/SinkCast/internal/pipeline"
)

func newStartCommand() *cobra.Command {
	var opts recognitionOptions
	cmd := &cobra.Command{
		Use:     "start",
		Short:   "Transcribe a playback device live in Chinese",
		Example: "  sinkcast start -o transcripts/meeting.txt\n  sinkcast start --ai -o transcripts/interview.txt\n  sinkcast start --answer\n  sinkcast start --phone\n  sinkcast start --phone --background",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("partial") {
				opts.partial = isTerminal(cmd.OutOrStdout())
			}
			return withSignals(cmd.Context(), func(ctx context.Context) error {
				if opts.background {
					return startBackground(ctx, cmd, opts)
				}
				return start(ctx, cmd, opts)
			})
		},
	}
	opts.flags(cmd)
	return cmd
}

func start(ctx context.Context, cmd *cobra.Command, opts recognitionOptions) error {
	var ai captionAI
	if opts.ai {
		client, err := deepseek.FromEnv()
		if err != nil {
			return err
		}
		ai.correct = client.Correct
		opts.info(cmd, "AI enabled | Sending finalized text and full interview history to DeepSeek")
		if opts.answer {
			profile, err := loadWorkspace("workspace")
			if err != nil {
				return fmt.Errorf("load interview workspace: %w", err)
			}
			opts.info(cmd, "Reference answers enabled | Sending workspace/resume.md and job.md to DeepSeek for answers")
			if profile.Resume == "" {
				opts.info(cmd, "Empty resume.md | Personal answers require resume evidence")
			}
			if profile.Job == "" {
				opts.info(cmd, "Empty job.md | No job-specific context")
			}
			ai.answer = func(ctx context.Context, q deepseek.Question) (string, error) {
				return client.Answer(ctx, profile, q)
			}
		}
	}
	dir := asr.ModelDir()
	opts.info(cmd, "Loading X-ASR...")
	begin := time.Now()
	engine, err := asr.New(dir, opts.threads)
	if err != nil {
		return err
	}
	defer engine.Close()
	opts.debug(cmd, "model loaded", "path", dir, "threads", opts.threads, "load", time.Since(begin))
	sink, err := selectOutput(ctx, opts.device)
	if err != nil {
		return err
	}
	opts.debug(cmd, "audio input", "sink", sink.Name, "source_rate", sink.SampleRate, "pcm_rate", audio.SampleRate, "frame", audio.FrameDuration)
	if opts.phoneMode {
		opts.viewer, err = phone.Listen(opts.phoneAddr)
		if err != nil {
			return fmt.Errorf("start phone viewer: %w", err)
		}
		defer opts.viewer.Close()
	}
	terminal := output.NewTerminal(cmd.OutOrStdout(), cmd.ErrOrStderr(), opts.partial)
	return opts.writeCaptions(ctx, cmd, terminal, ai, func(ctx context.Context, emit func(pipeline.Event) error) error {
		if opts.startup != nil {
			if err := opts.startup.Pair(opts.viewer.URL(), opts.viewer.QR()); err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-opts.viewer.Paired():
			}
			return pipeline.Run(ctx, pairedSource{sink, opts.startup}, engine, emit)
		}
		opts.info(cmd, "Monitor: %s\nListening | Ctrl+C to stop", sink.Monitor)
		if opts.viewer != nil {
			cmd.PrintErrf("手机与电脑连同一可信局域网，扫码或打开完整链接（HTTP 明文，请勿分享）\n%s\n", opts.viewer.URL())
			if isTerminal(cmd.ErrOrStderr()) {
				cmd.PrintErr(opts.viewer.QR())
			}
		}
		return pipeline.Run(ctx, sink, engine, emit)
	})
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func selectOutput(ctx context.Context, index int) (audio.Sink, error) {
	lookup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	devices, err := audio.Discover(lookup)
	if err != nil {
		return audio.Sink{}, err
	}
	return devices.Output(index)
}

func withSignals(parent context.Context, run func(context.Context) error) error {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := run(ctx)
	if err == context.Canceled && ctx.Err() != nil {
		return nil
	}
	return err
}
