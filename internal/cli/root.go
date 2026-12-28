package cli

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

//go:embed version.txt
var versionText string

var version = strings.TrimSpace(versionText)

// NewRootCommand builds the SinkCast command tree.
func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "sinkcast",
		Short:         "Local real-time transcription of system audio on Ubuntu and Windows",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(newStartCommand(), newDevicesCommand(), newMonitorCommand(), newStatusCommand(), newStopCommand())
	root.SetVersionTemplate("{{.Name}} version {{.Version}}\n")
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the SinkCast version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "sinkcast version %s\n", version)
			return err
		},
	})
	return root
}
