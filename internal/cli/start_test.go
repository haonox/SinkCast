package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestStartInvalidConfiguration(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SINKCAST_MODELS_DIR", t.TempDir())
	t.Setenv("DEEPSEEK_API_KEY", "")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "make model"},
		{[]string{"--threads", "0"}, "threads"},
		{[]string{"--model", "base"}, "unknown flag"},
		{[]string{"--ai"}, "DEEPSEEK_API_KEY"},
		{[]string{"--answer"}, "DEEPSEEK_API_KEY"},
		{[]string{"--phone"}, "DEEPSEEK_API_KEY"},
		{[]string{"--background", "--phone=false"}, "--phone=false"},
		{[]string{"--background", "--answer=false"}, "--answer=false"},
		{[]string{"--background", "--ai=false"}, "--ai=false"},
		{[]string{"extra"}, "extra"},
	} {
		cmd := NewRootCommand()
		var out, status bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&status)
		cmd.SetArgs(append([]string{"start"}, tc.args...))
		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 || strings.Contains(status.String(), "Listening") {
			t.Fatalf("%v: out=%q status=%q err=%v", tc.args, out.String(), status.String(), err)
		}
	}
}
