package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/haonox/SinkCast/internal/background"
	"github.com/haonox/SinkCast/internal/deepseek"
	"github.com/haonox/SinkCast/internal/output"
	"github.com/haonox/SinkCast/internal/phone"
	"github.com/haonox/SinkCast/internal/pipeline"
)

type recognitionOptions struct {
	ai, answer, phoneMode bool
	phoneAddr             string
	background            bool
	startup               *background.Handshake
	viewer                *phone.Server
	threads               int
	device                int
	path                  string
	partial, timestamps   bool
	verbose, quiet        bool
}

func (o *recognitionOptions) flags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.IntVar(&o.device, "device", -1, "playback index from sinkcast devices (-1 uses the default output)")
	flags.BoolVar(&o.ai, "ai", false, "send finalized text and full session history to DeepSeek (requires DEEPSEEK_API_KEY)")
	flags.BoolVar(&o.answer, "answer", false, "show short reference answers using workspace/resume.md and job.md (sends both to DeepSeek, implies --ai)")
	flags.BoolVar(&o.phoneMode, "phone", false, "serve questions and answers on the LAN (implies --answer and --ai)")
	flags.BoolVar(&o.background, "background", false, "run independently after phone pairing (implies --phone, use sinkcast stop to end)")
	flags.StringVar(&o.phoneAddr, "phone-addr", "", "private IPv4:port for --phone (default: Wi-Fi or Ethernet, automatic port)")
	flags.IntVar(&o.threads, "threads", 1, "CPU inference threads")
	flags.BoolVar(&o.partial, "partial", false, "show interim text (automatic on terminals)")
	flags.StringVarP(&o.path, "output", "o", "", "save finalized lines to a new UTF-8 text file")
	flags.BoolVar(&o.timestamps, "timestamps", true, "prefix captions and saved lines with audio time")
	flags.BoolVar(&o.verbose, "verbose", false, "include model, input and timing diagnostics on stderr")
	flags.BoolVarP(&o.quiet, "quiet", "q", false, "hide status and statistics, keep warnings and errors")
	cmd.MarkFlagsMutuallyExclusive("verbose", "quiet")
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		if o.background {
			if flags.Changed("phone") && !o.phoneMode {
				return errors.New("--background cannot be used with --phone=false")
			}
			o.phoneMode = true
		}
		if flags.Changed("phone-addr") && (!o.phoneMode || o.phoneAddr == "") {
			return errors.New("--phone-addr requires --phone and an IPv4 address with a port")
		}
		if o.phoneMode {
			if flags.Changed("answer") && !o.answer {
				return errors.New("--phone cannot be used with --answer=false")
			}
			o.answer = true
		}
		if o.answer {
			if flags.Changed("ai") && !o.ai {
				return errors.New("--answer cannot be used with --ai=false")
			}
			o.ai = true
		}
		if flags.Changed("output") && (strings.TrimSpace(o.path) == "" || strings.HasSuffix(o.path, "/")) {
			return errors.New("--output requires a file path")
		}
		return nil
	}
}

func (o recognitionOptions) info(cmd *cobra.Command, format string, args ...any) {
	if !o.quiet {
		cmd.PrintErrf(format+"\n", args...)
	}
}

func (o recognitionOptions) debug(cmd *cobra.Command, message string, attrs ...any) {
	if o.verbose {
		log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: slog.LevelDebug}))
		log.Debug(message, attrs...)
	}
}

// writeCaptions saves finalized lines during capture and reports session statistics.
func (o recognitionOptions) writeCaptions(ctx context.Context, cmd *cobra.Command, terminal *output.Terminal, ai captionAI, run captionRun) (err error) {
	var audioTime, skipped time.Duration
	var lines, corrected, fallback int
	terminal.ShowTimestamps = o.timestamps
	if o.path != "" {
		file, openErr := output.CreateText(o.path)
		if openErr != nil {
			return openErr
		}
		if ai.correct != nil {
			rawPath := strings.TrimSuffix(o.path, ".txt") + ".raw.txt"
			raw, openErr := output.CreateText(rawPath)
			if openErr != nil {
				return errors.Join(openErr, file.Close(), os.Remove(o.path))
			}
			terminal.Originals = raw
			defer func() {
				if closeErr := raw.Close(); closeErr != nil {
					err = errors.Join(err, fmt.Errorf("close original transcript: %w", closeErr))
				}
			}()
			o.info(cmd, "Local transcript: %s", rawPath)
		}
		terminal.Finals = file
		defer func() {
			if closeErr := file.Close(); closeErr != nil {
				err = errors.Join(err, fmt.Errorf("close transcript: %w", closeErr))
			} else if err == nil || err == context.Canceled {
				o.info(cmd, "Saved %s (lines: %d)", o.path, lines)
			}
		}()
		o.info(cmd, "Transcript: %s", o.path)
	}
	write := terminal.WriteEvent
	if ai.correct != nil {
		write = terminal.WriteLocal
	}
	local := func(event pipeline.Event) error {
		audioTime = event.At
		skipped += event.Skipped
		if event.Result.Final && event.Result.Text != "" {
			lines++
		}
		return write(event)
	}
	if ai.correct == nil {
		err = run(ctx, local)
	} else {
		var answered, skippedAnswers int
		ai.showAnswer = func(result answerResult) error {
			if result.err != nil || result.text == "" {
				notice := "本题暂无参考回答。"
				noEvidence := errors.Is(result.err, deepseek.ErrNoEvidence)
				if noEvidence {
					notice = "简历依据不足，请按真实经历回答。"
				}
				if o.viewer != nil {
					o.viewer.Answer(result.number, "", notice)
				}
				skippedAnswers++
				if noEvidence {
					return terminal.WriteAnswer(result.at, result.number, notice, true)
				}
				if result.err != nil {
					cmd.PrintErrf("sinkcast: skipped answer #%d (%v)\n", result.number, result.err)
				}
				return nil
			}
			if o.viewer != nil {
				o.viewer.Answer(result.number, result.text, "")
			}
			answered++
			return terminal.WriteAnswer(result.at, result.number, result.text, false)
		}
		err = correctCaptions(ctx, run, ai, local, func(event pipeline.Event, number int, cause error) error {
			if cause != nil {
				fallback++
				cmd.PrintErrf("sinkcast: keeping local text at %s (%v)\n", event.At, cause)
			} else {
				corrected++
			}
			if o.viewer != nil && number > 0 {
				o.viewer.Question(number, event.At, event.Result.Text)
			}
			return terminal.WriteCorrection(event, number)
		})
		if ai.answer != nil {
			o.debug(cmd, "answers finished", "answer_ok", answered, "answer_skipped", skippedAnswers)
		}
		o.debug(cmd, "corrections finished", "ai_ok", corrected, "ai_fallback", fallback)
	}
	if err == context.Canceled && !o.verbose {
		o.info(cmd, "Stopped | Audio %s | Lines %d", audioTime.Round(time.Second), lines)
	}
	o.debug(cmd, "transcription finished", "audio", audioTime, "lines", lines, "skipped", skipped)
	return err
}
