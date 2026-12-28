package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/haonox/SinkCast/internal/audio"
)

func newDevicesCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "devices",
		Short: "List audio outputs and their monitor sources",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 5*time.Second)
			defer cancel()

			devices, err := audio.Discover(ctx)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprint(cmd.OutOrStdout(), formatDevices(devices)); err != nil {
				return err
			}
			_, err = devices.DefaultOutput()
			return err
		},
	}
}

func formatDevices(devices audio.Devices) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Audio server: %s\nOutput devices: %d\n", devices.Server, len(devices.Outputs))
	for _, sink := range devices.Outputs {
		label := sink.Description
		if label == "" {
			label = sink.Name
		}
		if sink.Name == devices.DefaultSink {
			label += " (default)"
		}
		monitor := sink.Monitor
		if monitor == "" {
			monitor = "unavailable"
		}
		fmt.Fprintf(&out, "\n[%d] %s\n", sink.Index, label)
		fmt.Fprintf(&out, "  Sink:     %s\n  Monitor:  %s\n", sink.Name, monitor)
		fmt.Fprintf(&out, "  State:    %s\n", sink.State)
		if sink.SampleRate == 0 {
			continue
		}
		fmt.Fprintf(&out, "  Audio:    %d Hz, %d ch, %s\n", sink.SampleRate, sink.Channels, sink.Format)
	}
	return out.String()
}
