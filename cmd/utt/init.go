package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/aptmirror"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/rtc"
	"github.com/potterwhite/ubuntutweaktool/internal/modules/timezone"
	"github.com/potterwhite/ubuntutweaktool/internal/profile"
)

const initUsage = `Usage:
  utt init [--output HOST.json] [--profile NAME] [--timezone ZONE]
           [--rtc local|utc] [--mirror URL] [--defaults] [--force]

Answer the short prompts to create a host config without writing JSON.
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
				reader, stdout, "Profile (base, desktop, personal, personal-desktop)", "base",
				validateInitProfile,
			)
			if err != nil {
				return err
			}
			*profileName = value
		}
	}
	if err := validateInitProfile(*profileName); err != nil {
		return asUsage(err)
	}

	if !setFlags["timezone"] {
		if *defaults {
			*timezoneValue = defaultTimezone
		} else {
			value, err := askInitValue(reader, stdout, "Timezone", defaultTimezone, timezone.ValidateTarget)
			if err != nil {
				return err
			}
			*timezoneValue = value
		}
	}
	if err := timezone.ValidateTarget(*timezoneValue); err != nil {
		return asUsage(err)
	}

	if !setFlags["rtc"] {
		if *defaults {
			*rtcValue = defaultRTC
		} else {
			value, err := askInitValue(reader, stdout, "RTC (local or utc)", defaultRTC, rtc.ValidateTarget)
			if err != nil {
				return err
			}
			*rtcValue = value
		}
	}
	if err := rtc.ValidateTarget(*rtcValue); err != nil {
		return asUsage(err)
	}

	if !setFlags["mirror"] {
		if *defaults {
			*mirrorValue = defaultMirror
		} else {
			value, err := askInitValue(reader, stdout, "APT mirror", defaultMirror, nil)
			if err != nil {
				return err
			}
			*mirrorValue = value
		}
	}
	normalizedMirror, err := aptmirror.ValidateTarget(*mirrorValue)
	if err != nil {
		return asUsage(err)
	}
	*mirrorValue = normalizedMirror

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

	fcitxEnabled := true
	config := hostconfig.Config{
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
	configArg := shellQuote(*outputPath)
	profileArg := *profileName
	fmt.Fprintf(stdout, "\nCreated %s\n", *outputPath)
	fmt.Fprintln(stdout, "No disk, Samba, Pro token, or Happier settings were guessed.")
	fmt.Fprintln(stdout, "Next commands:")
	fmt.Fprintf(stdout, "  %s plan --profile %s --config %s\n", program, profileArg, configArg)
	fmt.Fprintf(stdout, "  sudo %s apply --profile %s --config %s --yes\n", program, profileArg, configArg)
	fmt.Fprintf(stdout, "  %s verify --profile %s --config %s\n", program, profileArg, configArg)
	return nil
}

func askInitValue(
	reader *bufio.Reader,
	stdout io.Writer,
	label string,
	defaultValue string,
	validate func(string) error,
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
		if validate == nil {
			validate = func(candidate string) error {
				_, err := aptmirror.ValidateTarget(candidate)
				return err
			}
		}
		if err := validate(value); err != nil {
			fmt.Fprintf(stdout, "  %v\n", err)
			if errors.Is(readErr, io.EOF) {
				return "", usagef("input ended before a valid answer; rerun with --defaults or explicit flags")
			}
			continue
		}
		return value, nil
	}
}

func validateInitProfile(value string) error {
	_, err := profile.Modules(value)
	if err != nil {
		return err
	}
	return nil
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
