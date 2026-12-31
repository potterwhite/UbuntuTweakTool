package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

func TestInitWithExplicitFlagsNeedsNoInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.json")
	var stdout bytes.Buffer

	err := run(context.Background(), []string{
		"init",
		"--output", path,
		"--profile", "base",
		"--timezone", "Etc/UTC",
		"--rtc", "utc",
		"--mirror", "https://mirror.nju.edu.cn/ubuntu",
	}, strings.NewReader(""), &stdout)
	if err != nil {
		t.Fatalf("run init: %v", err)
	}

	config, err := hostconfig.Load(path)
	if err != nil {
		t.Fatalf("load generated config: %v", err)
	}
	if config.Timezone != "Etc/UTC" || config.RTC != "utc" {
		t.Fatalf("unexpected time config: %+v", config)
	}
	if config.APTMirror != "https://mirror.nju.edu.cn/ubuntu/" {
		t.Fatalf("mirror = %q, want normalized trailing slash", config.APTMirror)
	}
	if config.Desktop.FcitxEnvironment == nil || !*config.Desktop.FcitxEnvironment {
		t.Fatalf("fcitx default was not enabled: %+v", config.Desktop)
	}
	if config.Samba != nil || config.Happier != nil || len(config.Mounts) != 0 {
		t.Fatalf("personal settings were guessed: %+v", config)
	}
	if config.Profile != "base" {
		t.Fatalf("profile was not recorded: %+v", config)
	}
	output := stdout.String()
	for _, want := range []string{"plan --config", "apply --config", "verify --config", path} {
		if !strings.Contains(output, want) {
			t.Errorf("output %q does not contain %q", output, want)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %o, want 600", info.Mode().Perm())
	}
}

func TestInitPromptsAndRepromptsAfterInvalidTimezone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.json")
	input := strings.NewReader(strings.Join([]string{
		"desktop",
		"Not/AZone",
		"Asia/Shanghai",
		"local",
		"https://mirror.nju.edu.cn/ubuntu/",
		"",
	}, "\n"))
	var stdout bytes.Buffer

	err := runInit([]string{"--output", path}, input, &stdout)
	if err != nil {
		t.Fatalf("run init: %v", err)
	}
	config, err := hostconfig.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Timezone != "Asia/Shanghai" || config.RTC != "local" {
		t.Fatalf("answers not saved: %+v", config)
	}
	if !strings.Contains(stdout.String(), "unknown timezone") {
		t.Fatalf("output did not explain invalid timezone:\n%s", stdout.String())
	}
	if config.Profile != "desktop" {
		t.Fatalf("selected profile was not recorded: %+v", config)
	}
	if !strings.Contains(stdout.String(), "profile: desktop") {
		t.Fatalf("output did not confirm the selected profile:\n%s", stdout.String())
	}
}

func TestInitDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.json")
	var stdout bytes.Buffer
	if err := runInit([]string{"--output", path, "--defaults"}, strings.NewReader(""), &stdout); err != nil {
		t.Fatalf("run init --defaults: %v", err)
	}
	config, err := hostconfig.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Timezone != detectTimezone() || config.RTC != detectRTC() || config.APTMirror != defaultAptMirror() {
		t.Fatalf("defaults not saved: %+v", config)
	}
	if config.Profile != "base" {
		t.Fatalf("default profile is not base: %+v", config)
	}
	if !strings.Contains(stdout.String(), "plan --config") {
		t.Fatalf("next commands were not printed:\n%s", stdout.String())
	}
}

func TestInitRefusesOverwriteUnlessForced(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.json")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--output", path, "--defaults"}
	err := runInit(args, strings.NewReader(""), io.Discard)
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Fatalf("error = %v, want usageError", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep me" {
		t.Fatalf("existing file changed to %q", data)
	}

	args = append(args, "--force")
	if err := runInit(args, strings.NewReader(""), io.Discard); err != nil {
		t.Fatalf("force overwrite: %v", err)
	}
	if _, err := hostconfig.Load(path); err != nil {
		t.Fatalf("replacement is not valid config: %v", err)
	}
}

func TestInitRejectsInvalidProfileAndMirror(t *testing.T) {
	for _, args := range [][]string{
		{"--profile", "missing"},
		{"--profile", "base", "--mirror", "https://example.com/debian/"},
	} {
		path := filepath.Join(t.TempDir(), "host.json")
		args = append(args, "--output", path, "--defaults")
		err := runInit(args, strings.NewReader(""), io.Discard)
		var usage *usageError
		if !errors.As(err, &usage) {
			t.Fatalf("args %v: error = %v, want usageError", args, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("args %v: config should not be created, stat error=%v", args, err)
		}
	}
}

func TestInitExistingStopsBeforeAskingQuestions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "host.json")
	if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := runInit([]string{"--output", path}, strings.NewReader(""), io.Discard)
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Fatalf("error = %v, want usageError before prompts", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep me" {
		t.Fatalf("existing file changed to %q", data)
	}
}

func TestTopLevelHelp(t *testing.T) {
	var stdout bytes.Buffer
	if err := run(context.Background(), []string{"--help"}, strings.NewReader(""), &stdout); err != nil {
		t.Fatalf("run --help: %v", err)
	}
	output := stdout.String()
	for _, want := range []string{"Usage:", "utt init", "utt plan", "2nd_docs/01_入门.md"} {
		if !strings.Contains(output, want) {
			t.Fatalf("help output %q does not contain %q", output, want)
		}
	}
}

func TestBareCommandShowsShortHelp(t *testing.T) {
	var stdout bytes.Buffer
	if err := run(context.Background(), nil, strings.NewReader(""), &stdout); err != nil {
		t.Fatalf("bare utt: %v", err)
	}
	output := stdout.String()
	for _, want := range []string{"第一次使用", "utt init", "utt --help-all"} {
		if !strings.Contains(output, want) {
			t.Fatalf("short help %q does not contain %q", output, want)
		}
	}
	if strings.Contains(output, "Modules:") {
		t.Fatalf("bare help should hide the advanced module table:\n%s", output)
	}
}

func TestHelpAllShowsAdvancedReference(t *testing.T) {
	var stdout bytes.Buffer
	if err := run(context.Background(), []string{"--help-all"}, strings.NewReader(""), &stdout); err != nil {
		t.Fatalf("run --help-all: %v", err)
	}
	output := stdout.String()
	for _, want := range []string{"Usage:", "Modules:", "grub-cmdline", "unattended-upgrades"} {
		if !strings.Contains(output, want) {
			t.Fatalf("full help %q does not contain %q", output, want)
		}
	}
}

func TestInitHelp(t *testing.T) {
	var stdout bytes.Buffer
	if err := runInit([]string{"--help"}, strings.NewReader(""), &stdout); err != nil {
		t.Fatalf("--help: %v", err)
	}
	if !strings.Contains(stdout.String(), "utt init") {
		t.Fatalf("help output = %q", stdout.String())
	}
}
