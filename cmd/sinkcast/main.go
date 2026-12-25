package main

import (
	"fmt"
	"os"

	"github.com/haonox/SinkCast/internal/cli"
)

func main() {
	if err := cli.NewRootCommand().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "sinkcast:", err)
		os.Exit(1)
	}
}
