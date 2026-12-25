package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/haonox/SinkCast/internal/deepseek"
)

// Load once per --answer session. Never replace user files or write profile
// contents to diagnostics. New checkouts get two editable, private templates.
func loadWorkspace(dir string) (deepseek.Profile, error) {
	var p deepseek.Profile
	if err := os.MkdirAll(dir, 0700); err != nil {
		return p, err
	}
	for _, item := range []struct {
		name, hint string
		dst        *string
	}{
		{"resume.md", "在下方填写真实的个人简介、技能、项目职责、做法与可核实的成果。建议省略联系方式和保密信息。", &p.Resume},
		{"job.md", "在下方粘贴本次面试的岗位名称、工作职责、任职要求和团队关注点。", &p.Job},
	} {
		path := filepath.Join(dir, item.name)
		hint := "<!-- " + item.hint + " -->"
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, writeErr := fmt.Fprintln(f, hint)
			if err := errors.Join(writeErr, f.Close()); err != nil {
				return p, err
			}
			continue
		}
		if !errors.Is(err, os.ErrExist) {
			return p, err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return p, err
		}
		if !info.Mode().IsRegular() {
			return p, fmt.Errorf("%s must be a regular Markdown file", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return p, err
		}
		if !utf8.Valid(data) {
			return p, fmt.Errorf("%s must be UTF-8", path)
		}
		text := strings.TrimSpace(strings.TrimPrefix(string(data), "\uFEFF"))
		*item.dst = strings.TrimSpace(strings.TrimPrefix(text, hint))
	}
	return p, nil
}
