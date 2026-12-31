package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

func chdirForTest(t *testing.T, dir string) {
	t.Helper()

	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(old); err != nil {
			t.Fatal(err)
		}
	})
}

func TestEffectiveProfile(t *testing.T) {
	tests := []struct {
		name     string
		explicit string
		config   hostconfig.Config
		want     string
	}{
		{
			name:     "explicit flag wins over the recorded profile",
			explicit: "desktop",
			config:   hostconfig.Config{Profile: "personal"},
			want:     "desktop",
		},
		{
			name:   "host.json profile is used when no flag is given",
			config: hostconfig.Config{Profile: "personal"},
			want:   "personal",
		},
		{
			name: "bare config falls back to base",
			want: "base",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := effectiveProfile(test.explicit, test.config); got != test.want {
				t.Fatalf("effectiveProfile = %q, want %q", got, test.want)
			}
		})
	}
}

func TestLoadHostConfigFallsBackToHostJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, defaultHostConfig)
	content := `{"profile":"desktop","timezone":"Etc/UTC","rtc":"utc","apt_mirror":"https://mirror.example/ubuntu/"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	chdirForTest(t, dir)

	config, source, err := loadHostConfig("", true)
	if err != nil {
		t.Fatalf("loadHostConfig: %v", err)
	}
	if source != defaultHostConfig {
		t.Fatalf("source = %q, want %q", source, defaultHostConfig)
	}
	if config.Profile != "desktop" {
		t.Fatalf("profile = %q, want desktop", config.Profile)
	}
}

func TestLoadHostConfigExplicitPathWins(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, defaultHostConfig), `{"profile":"base","timezone":"Etc/UTC","rtc":"utc","apt_mirror":"https://mirror.example/ubuntu/"}`)
	writeTestFile(t, filepath.Join(dir, "custom.json"), `{"profile":"personal","timezone":"Etc/UTC","rtc":"utc","apt_mirror":"https://mirror.example/ubuntu/"}`)
	chdirForTest(t, dir)

	config, source, err := loadHostConfig("custom.json", true)
	if err != nil {
		t.Fatalf("loadHostConfig: %v", err)
	}
	if source != "custom.json" {
		t.Fatalf("source = %q, want custom.json", source)
	}
	if config.Profile != "personal" {
		t.Fatalf("profile = %q, want personal", config.Profile)
	}
}

func TestLoadHostConfigMissingFileRules(t *testing.T) {
	dir := t.TempDir()
	chdirForTest(t, dir)

	if _, _, err := loadHostConfig("", true); err == nil {
		t.Fatal("profile mode accepted a missing config")
	}

	config, _, err := loadHostConfig("", false)
	if err != nil {
		t.Fatalf("module mode rejected a missing config: %v", err)
	}
	if config.Profile != "" {
		t.Fatalf("module mode invented a profile: %q", config.Profile)
	}

	if _, _, err := loadHostConfig("absent.json", false); err == nil {
		t.Fatal("an explicit missing --config path must fail")
	}
}

func TestPlanWithoutConfigPointsAtInit(t *testing.T) {
	dir := t.TempDir()
	chdirForTest(t, dir)

	err := run(context.Background(), []string{"plan"}, strings.NewReader(""), io.Discard)
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Fatalf("error = %v, want usageError", err)
	}
	if !strings.Contains(err.Error(), "utt init") {
		t.Fatalf("error does not point at init: %v", err)
	}
}

func TestFlagOnlyActionUsesProfileMode(t *testing.T) {
	dir := t.TempDir()
	chdirForTest(t, dir)

	err := run(context.Background(), []string{"plan", "--bogus"}, strings.NewReader(""), io.Discard)
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Fatalf("error = %v, want usageError", err)
	}
	if !strings.Contains(err.Error(), "-bogus") {
		t.Fatalf("a leading flag should be parsed as a profile-mode flag, got: %v", err)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
