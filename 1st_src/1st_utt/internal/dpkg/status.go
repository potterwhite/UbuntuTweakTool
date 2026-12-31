package dpkg

import (
	"context"
	"fmt"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

// QueryStatus returns package statuses from one dpkg-query invocation. Every
// known package is included; packages absent from the requested package list
// simply have no entry.
func QueryStatus(ctx context.Context, runner module.Runner) (map[string]string, error) {
	out, err := runner.Output(
		ctx,
		"dpkg-query",
		"-W",
		"-f=${Package}\\t${db:Status-Status}\\n",
	)
	if err != nil {
		return nil, fmt.Errorf("query dpkg package status: %w", err)
	}

	return ParseStatus(out)
}

func ParseStatus(out string) (map[string]string, error) {
	statuses := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		packageName, status, ok := strings.Cut(line, "\t")
		if !ok || packageName == "" || status == "" {
			return nil, fmt.Errorf("unexpected dpkg-query output line %q", line)
		}
		statuses[packageName] = status
	}

	return statuses, nil
}
