package cli

import (
	"context"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/haonox/SinkCast/internal/audio"
)

func newMonitorCommand() *cobra.Command {
	var device int
	cmd := &cobra.Command{
		Use:   "monitor",
		Short: "Show live levels of a playback device without saving audio",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return withSignals(cmd.Context(), func(ctx context.Context) error {
				return monitor(ctx, cmd.OutOrStdout(), device)
			})
		},
	}
	cmd.Flags().IntVar(&device, "device", -1, "playback index from sinkcast devices (-1 uses the default output)")
	return cmd
}

func monitor(ctx context.Context, out io.Writer, device int) error {
	sink, err := selectOutput(ctx, device)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Monitor: %s\n%d Hz, mono, S16LE, %s frames | Ctrl+C to stop\n", sink.Monitor, audio.SampleRate, audio.FrameDuration); err != nil {
		return err
	}

	m := meter{out: out, interactive: isTerminal(out)}
	err = sink.Capture(ctx, m.add)
	if m.interactive {
		fmt.Fprintln(out)
	}
	return err
}

// meter aggregates five frames per display update so short sounds contribute
// to the reading even when they fall between refreshes.
type meter struct {
	out         io.Writer
	interactive bool
	frames      int64
	energy      float64
}

func (m *meter) add(frame audio.Frame) error {
	const window = int64(100 * time.Millisecond / audio.FrameDuration)
	rms := frame.RMS()
	m.energy += rms * rms
	m.frames++
	if m.frames%window != 0 {
		return nil
	}

	db := 10 * math.Log10(m.energy/float64(window))
	m.energy = 0
	const width = 24
	filled := int(math.Round(width * (1 + max(-60, db)/60)))
	bar := strings.Repeat("=", filled) + strings.Repeat(" ", width-filled)
	secs := m.frames * int64(audio.FrameDuration) / int64(time.Second)
	start, end := "", "\n"
	if m.interactive {
		start, end = "\r", ""
	}
	_, err := fmt.Fprintf(m.out, "%s[%s] %6.1f dBFS  Frames %7d  %02d:%02d:%02d%s",
		start, bar, db, m.frames, secs/3600, secs/60%60, secs%60, end)
	return err
}
