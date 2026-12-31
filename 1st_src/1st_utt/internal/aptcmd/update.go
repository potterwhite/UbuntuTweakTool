package aptcmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

type outputRunner interface {
	RunOutput(ctx context.Context, name string, args ...string) (string, error)
}

// Update refreshes package indexes. Some apt-get versions return exit status
// zero even when individual indexes failed to download, so inspect the output
// as well as the process status.
func Update(ctx context.Context, runner module.Runner) error {
	name := "env"
	args := []string{"LC_ALL=C", "LANGUAGE=C", "apt-get", "update"}

	var output string
	var err error
	if capture, ok := runner.(outputRunner); ok {
		output, err = capture.RunOutput(ctx, name, args...)
	} else {
		output, err = runner.Output(ctx, name, args...)
	}
	if err != nil {
		return fmt.Errorf("apt-get update: %w", err)
	}
	if HasDownloadFailure(output) {
		return fmt.Errorf("apt-get update reported failed package-index downloads despite a zero exit status")
	}
	return nil
}

func HasDownloadFailure(output string) bool {
	lines := strings.FieldsFunc(output, func(r rune) bool {
		return r == '\n' || r == '\r'
	})
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "Err:"),
			strings.HasPrefix(line, "W: Failed to fetch"),
			strings.HasPrefix(line, "E: Failed to fetch"),
			strings.HasPrefix(line, "W: Some index files failed to download"),
			strings.HasPrefix(line, "E: Some index files failed to download"):
			return true
		}
	}
	return false
}
