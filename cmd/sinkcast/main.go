package main

import (
	"fmt"
	"os"

	"github.com/haonox/SinkCast/internal/cli"
)

func main() {
	restore := prepareConsole()
	err := cli.NewRootCommand().Execute()
	restore()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sinkcast:", err)
		os.Exit(1)
	}
}
