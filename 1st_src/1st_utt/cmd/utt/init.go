package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/aptmirror"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/rtc"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/modules/timezone"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/profile"
)

const initUsage = `Usage:
  utt init [--output HOST.json] [--profile NAME]
           [--timezone ZONE] [--rtc local|utc] [--mirror URL]
           [--defaults] [--force]

Answer the short prompts to create a basic host config without writing JSON.
The interactive menu covers base Ubuntu and Ubuntu desktop.
Advanced personal profiles remain available through explicit --profile.
The chosen profile is recorded in HOST.json, so later commands do not repeat it.
Press Enter at a prompt to accept the value in brackets.
--defaults accepts every default that was not supplied as a flag.
Existing configs are not overwritten unless --force is explicit.
`

func runInit(args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	outputPath := flags.String("output", "host.json", "host config file to create")
	profileName := flags.String("profile", "", "base, desktop, personal, or personal-desktop")
	timezoneValue := flags.String("timezone", "", "IANA timezone, for example Asia/Hong_Kong")
	rtcValue := flags.String("rtc", "", "local or utc")
	mirrorValue := flags.String("mirror", "", "Ubuntu mirror URL ending in /ubuntu/ or /ubuntu-ports/")
	defaults := flags.Bool("defaults", false, "accept defaults for unanswered values")
	force := flags.Bool("force", false, "replace an existing regular config file")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, initUsage)
			return nil
		}
		return asUsage(err)
	}
	if flags.NArg() != 0 {
		return usagef("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}
	if *outputPath == "" {
		return usagef("--output cannot be empty")
	}

	existingMode := os.FileMode(0o600)
	if info, err := os.Lstat(*outputPath); err == nil {
		if !*force {
			return usagef("%s already exists; use --force only if you mean to replace it", *outputPath)
		}
		if !info.Mode().IsRegular() {
			return usagef("refusing to replace non-regular path %s", *outputPath)
		}
		existingMode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect %s: %w", *outputPath, err)
	}

	setFlags := make(map[string]bool)
	flags.Visit(func(item *flag.Flag) {
		setFlags[item.Name] = true
	})

	defaultTimezone := detectTimezone()
	defaultRTC := detectRTC()
	defaultMirror := defaultAptMirror()
	reader := bufio.NewReader(stdin)

	if !setFlags["profile"] {
		if *defaults {
			*profileName = "base"
		} else {
			value, err := askInitValue(
				reader, stdout,
				"Machine type (1=base Ubuntu, 2=Ubuntu desktop; advanced profiles use --profile NAME)",
				"base",
				normalizeInitProfile,
			)
			if err != nil {
				return err
			}
			*profileName = value
		}
	}
	if _, err := normalizeInitProfile(*profileName); err != nil {
		return asUsage(err)
	}

	if !setFlags["timezone"] {
		if *defaults {
			*timezoneValue = defaultTimezone
		} else {
			value, err := askInitValue(
				reader, stdout,
				"Timezone (IANA name; examples: Asia/Hong_Kong, Asia/Shanghai, UTC)",
				defaultTimezone, normalizeInitTimezone,
			)
			if err != nil {
				return err
			}
			*timezoneValue = value
		}
	}
	normalizedTimezone, err := normalizeInitTimezone(*timezoneValue)
	if err != nil {
		return asUsage(err)
	}
	*timezoneValue = normalizedTimezone

	if !setFlags["rtc"] {
		if *defaults {
			*rtcValue = defaultRTC
		} else {
			value, err := askInitValue(
				reader, stdout,
				"RTC (utc recommended; local is mainly for Windows dual-boot)",
				defaultRTC, normalizeInitRTC,
			)
			if err != nil {
				return err
			}
			*rtcValue = value
		}
	}
	normalizedRTC, err := normalizeInitRTC(*rtcValue)
	if err != nil {
		return asUsage(err)
	}
	*rtcValue = normalizedRTC

	if !setFlags["mirror"] {
		if *defaults {
			*mirrorValue = defaultMirror
		} else {
			value, err := askInitValue(
				reader, stdout,
				"APT mirror (example: https://mirror.nju.edu.cn/ubuntu/)",
				defaultMirror, normalizeInitMirror,
			)
			if err != nil {
				return err
			}
			*mirrorValue = value
		}
	}
	normalizedMirror, err := normalizeInitMirror(*mirrorValue)
	if err != nil {
		return asUsage(err)
	}
	*mirrorValue = normalizedMirror

	fcitxEnabled := true
	config := hostconfig.Config{
		Profile:   *profileName,
		Timezone:  *timezoneValue,
		RTC:       *rtcValue,
		APTMirror: *mirrorValue,
		Desktop: hostconfig.DesktopConfig{
			FcitxEnvironment: &fcitxEnabled,
		},
		Mounts: []hostconfig.MountConfig{},
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("encode host config: %w", err)
	}
	data = append(data, '\n')
	if err := filechange.AtomicWrite(*outputPath, data, existingMode); err != nil {
		return err
	}

	program := os.Args[0]
	if program == "" {
		program = "utt"
	}
	suffix := ""
	if filepath.Clean(*outputPath) != defaultHostConfig {
		suffix = " --config " + shellQuote(*outputPath)
	}
	fmt.Fprintf(stdout, "\nCreated %s (profile: %s)\n", *outputPath, *profileName)
	fmt.Fprintln(stdout, "No disk, Samba, Pro token, or Happier settings were guessed.")
	if *profileName == "personal" || *profileName == "personal-desktop" {
		fmt.Fprintln(stdout, "Note: init wrote only the basic machine fields.")
		fmt.Fprintln(stdout, "Add mounts, Samba and Happier settings to the machine config before relying on those modules.")
		fmt.Fprintln(stdout, "See 3rd_configs/1st_examples/host.personal.example.json and 2nd_docs/04_命令参考.md.")
	}
	fmt.Fprintln(stdout, "Next commands, in this directory:")
	fmt.Fprintf(stdout, "  %s plan%s\n", program, suffix)
	fmt.Fprintf(stdout, "  sudo %s apply%s\n", program, suffix)
	fmt.Fprintf(stdout, "  %s verify%s\n", program, suffix)
	return nil
}

func askInitValue(
	reader *bufio.Reader,
	stdout io.Writer,
	label string,
	defaultValue string,
	normalize func(string) (string, error),
) (string, error) {
	for {
		fmt.Fprintf(stdout, "%s [%s]: ", label, defaultValue)
		line, readErr := reader.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return "", fmt.Errorf("read answer: %w", readErr)
		}
		value := strings.TrimSpace(line)
		if value == "" {
			value = defaultValue
		}
		normalized, err := normalize(value)
		if err != nil {
			fmt.Fprintf(stdout, "  invalid: %v\n", err)
			if errors.Is(readErr, io.EOF) {
				return "", usagef("input ended before a valid answer; rerun with --defaults or explicit flags")
			}
			continue
		}
		return normalized, nil
	}
}

func normalizeInitProfile(value string) (string, error) {
	switch value {
	case "1":
		value = "base"
	case "2":
		value = "desktop"
	case "3":
		value = "personal"
	case "4":
		value = "personal-desktop"
	}
	if err := validateInitProfile(value); err != nil {
		return "", err
	}
	return value, nil
}

func validateInitProfile(value string) error {
	_, err := profile.Modules(value)
	return err
}

func normalizeInitTimezone(value string) (string, error) {
	if err := timezone.ValidateTarget(value); err != nil {
		return "", fmt.Errorf("%w; use an exact IANA name such as Asia/Hong_Kong, Asia/Shanghai, or UTC; discover names with: timedatectl list-timezones | grep -i <city>", err)
	}
	return value, nil
}

func normalizeInitRTC(value string) (string, error) {
	if err := rtc.ValidateTarget(value); err != nil {
		return "", fmt.Errorf("%w; choose utc or local", err)
	}
	return value, nil
}

func normalizeInitMirror(value string) (string, error) {
	normalized, err := aptmirror.ValidateTarget(value)
	if err != nil {
		return "", err
	}
	return normalized, nil
}

func detectTimezone() string {
	data, err := os.ReadFile("/etc/timezone")
	if err == nil {
		value := strings.TrimSpace(string(data))
		if timezone.ValidateTarget(value) == nil {
			return value
		}
	}
	return "Etc/UTC"
}

func detectRTC() string {
	data, err := os.ReadFile("/etc/adjtime")
	if err == nil {
		fields := strings.Fields(string(data))
		if len(fields) >= 3 {
			switch strings.ToLower(fields[2]) {
			case "local":
				return "local"
			case "utc":
				return "utc"
			}
		}
	}
	return "utc"
}

func defaultAptMirror() string {
	if runtime.GOARCH == "amd64" || runtime.GOARCH == "386" {
		return "http://archive.ubuntu.com/ubuntu/"
	}
	return "http://ports.ubuntu.com/ubuntu-ports/"
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
