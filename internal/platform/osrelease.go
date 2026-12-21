package platform

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Info describes the Ubuntu installation running UTT.
type Info struct {
	ID        string
	VersionID string
	Arch      string
}

// ReadOSRelease reads and parses an os-release file. The architecture is the
// architecture of the running UTT binary, which is executed on the target host.
func ReadOSRelease(path string) (Info, error) {
	file, err := os.Open(path)
	if err != nil {
		return Info{}, fmt.Errorf("read %s: %w", path, err)
	}
	defer file.Close()

	info, err := ParseOSRelease(file)
	if err != nil {
		return Info{}, fmt.Errorf("parse %s: %w", path, err)
	}
	info.Arch = runtime.GOARCH

	return info, nil
}

// ParseOSRelease parses the small subset of os-release fields UTT needs.
func ParseOSRelease(r io.Reader) (Info, error) {
	values := make(map[string]string)
	scanner := bufio.NewScanner(r)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value, err := parseValue(strings.TrimSpace(value))
		if err != nil {
			return Info{}, fmt.Errorf("parse %s: %w", key, err)
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return Info{}, fmt.Errorf("scan os-release: %w", err)
	}

	info := Info{
		ID:        values["ID"],
		VersionID: values["VERSION_ID"],
	}
	if info.ID == "" {
		return Info{}, fmt.Errorf("os-release does not contain ID")
	}
	if info.VersionID == "" {
		return Info{}, fmt.Errorf("os-release does not contain VERSION_ID")
	}

	return info, nil
}

func parseValue(value string) (string, error) {
	if strings.HasPrefix(value, `"`) || strings.HasSuffix(value, `"`) {
		if len(value) < 2 || !strings.HasPrefix(value, `"`) || !strings.HasSuffix(value, `"`) {
			return "", fmt.Errorf("unterminated double-quoted value")
		}
		unquoted, err := strconv.Unquote(value)
		if err != nil {
			return "", err
		}
		return unquoted, nil
	}

	if strings.HasPrefix(value, `'`) || strings.HasSuffix(value, `'`) {
		if len(value) < 2 || !strings.HasPrefix(value, `'`) || !strings.HasSuffix(value, `'`) {
			return "", fmt.Errorf("unterminated single-quoted value")
		}
		return value[1 : len(value)-1], nil
	}

	return value, nil
}

// ValidateUbuntu stops UTT from guessing package names on another distro or
// on an Ubuntu derivative that may have different repositories.
func (i Info) ValidateUbuntu() error {
	if i.ID != "ubuntu" {
		return fmt.Errorf("only Ubuntu is supported for this operation; detected ID=%q", i.ID)
	}
	if i.VersionID == "" {
		return fmt.Errorf("Ubuntu VERSION_ID is empty")
	}

	return nil
}
