package cli

import (
	"bytes"
	"strings"
	"testing"
)

func execute(args ...string) (string, error) {
	var out bytes.Buffer
	cmd := NewRootCommand()
	cmd.SetOut(&out)
	cmd.SetArgs(append([]string{}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version", "-v"} {
		got, err := execute(arg)
		if err != nil {
			t.Fatalf("%s: %v", arg, err)
		}
		if want := "sinkcast version " + version + "\n"; got != want {
			t.Errorf("%s: got %q, want %q", arg, got, want)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{}, {"--help"}} {
		got, err := execute(args...)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if !strings.Contains(got, "sinkcast [command]") || !strings.Contains(got, "version") {
			t.Errorf("%v: missing command help in %q", args, got)
		}
	}
}

func TestInvalidArguments(t *testing.T) {
	for _, args := range [][]string{{"unknown"}, {"--unknown"}, {"version", "extra"}, {"devices", "extra"}, {"monitor", "extra"}} {
		if got, err := execute(args...); err == nil || got != "" {
			t.Errorf("%v: expected an error and no output, got %q, %v", args, got, err)
		}
	}
}
