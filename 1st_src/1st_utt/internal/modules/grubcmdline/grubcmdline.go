package grubcmdline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "grub-cmdline"
const key = "GRUB_CMDLINE_LINUX_DEFAULT"
const linuxKey = "GRUB_CMDLINE_LINUX"
const defaultPath = "/etc/default/grub"

type Options struct {
	ConfigPath string
	DropInDir  string
	BackupRoot string
}

type Module struct {
	target     string
	configPath string
	dropInDir  string
	backupRoot string
	runner     module.Runner

	plannedPath  string
	plannedAfter []byte
	lastBackup   string
}

func New(target string, runner module.Runner, options Options) (*Module, error) {
	normalized, err := validateTarget(target)
	if err != nil {
		return nil, err
	}
	if options.ConfigPath == "" {
		options.ConfigPath = defaultPath
	}
	if options.DropInDir == "" {
		options.DropInDir = filepath.Join(
			filepath.Dir(options.ConfigPath),
			filepath.Base(options.ConfigPath)+".d",
		)
	}
	if options.BackupRoot == "" {
		options.BackupRoot = "/var/backups/utt"
	}

	return &Module{
		target:     normalized,
		configPath: options.ConfigPath,
		dropInDir:  options.DropInDir,
		backupRoot: options.BackupRoot,
		runner:     runner,
	}, nil
}

func validateTarget(target string) (string, error) {
	target = strings.TrimSpace(target)
	if strings.ContainsAny(target, "\r\n") {
		return "", fmt.Errorf("GRUB kernel command line cannot contain newlines")
	}
	for _, char := range target {
		if char >= 'a' && char <= 'z' ||
			char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' ||
			strings.ContainsRune(" ._=:,/+-%", char) {
			continue
		}
		return "", fmt.Errorf("GRUB kernel command line contains unsupported character %q; edit it manually", char)
	}
	return strings.Join(strings.Fields(target), " "), nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) LastBackup() string {
	return m.lastBackup
}

func (m *Module) RebootNotice() string {
	return "if this GRUB setting was changed since the last boot, reboot before checking the running kernel command line"
}

type configPlan struct {
	current string
	before  []byte
	after   []byte
	mode    os.FileMode
}

func (m *Module) inspect() (configPlan, error) {
	if err := m.checkDropIns(); err != nil {
		return configPlan{}, err
	}

	info, err := os.Lstat(m.configPath)
	if err != nil {
		return configPlan{}, fmt.Errorf("inspect GRUB config %s: %w", m.configPath, err)
	}
	if !info.Mode().IsRegular() {
		return configPlan{}, fmt.Errorf("GRUB config %s is not a regular file; refusing to follow symlinks", m.configPath)
	}

	before, err := os.ReadFile(m.configPath)
	if err != nil {
		return configPlan{}, fmt.Errorf("read GRUB config: %w", err)
	}

	lines := strings.SplitAfter(string(before), "\n")
	found := 0
	lineIndex := -1
	current := ""
	for i, raw := range lines {
		body, _ := splitLine(raw)
		trimmed := strings.TrimSpace(body)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, linuxKey+"=") {
			rawValue := strings.TrimSpace(strings.SplitN(body, "=", 2)[1])
			linuxValue, err := parseSimpleValue(rawValue)
			if err != nil {
				return configPlan{}, fmt.Errorf("parse %s: %w", m.configPath, err)
			}
			if linuxValue != "" {
				return configPlan{}, fmt.Errorf("%s contains non-empty %s; merge it manually before managing %s", m.configPath, linuxKey, key)
			}
			continue
		}
		if !strings.HasPrefix(trimmed, key+"=") {
			continue
		}

		found++
		lineIndex = i
		rawValue := strings.TrimSpace(strings.SplitN(body, "=", 2)[1])
		current, err = parseSimpleValue(rawValue)
		if err != nil {
			return configPlan{}, fmt.Errorf("parse %s: %w", m.configPath, err)
		}
	}

	if found == 0 {
		return configPlan{}, fmt.Errorf("%s has no active %s assignment; refusing to append a guess", m.configPath, key)
	}
	if found > 1 {
		return configPlan{}, fmt.Errorf("%s has %d active %s assignments; resolve duplicates manually", m.configPath, found, key)
	}

	after := before
	if current != m.target {
		raw := lines[lineIndex]
		body, ending := splitLine(raw)
		prefix := body[:len(body)-len(strings.TrimLeft(body, " \t"))]
		lines[lineIndex] = prefix + key + `="` + m.target + `"` + ending
		after = []byte(strings.Join(lines, ""))
	}

	return configPlan{current: current, before: before, after: after, mode: info.Mode()}, nil
}

func (m *Module) checkDropIns() error {
	entries, err := os.ReadDir(m.dropInDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read GRUB drop-in directory %s: %w", m.dropInDir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".cfg" {
			continue
		}
		path := filepath.Join(m.dropInDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read GRUB drop-in %s: %w", path, err)
		}
		for _, raw := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(raw)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.Contains(raw, key) || strings.Contains(raw, linuxKey) {
				return fmt.Errorf("GRUB drop-in %s references a kernel command-line variable; UTT refuses to claim an effective value until drop-ins are merged manually", path)
			}
		}
	}
	return nil
}

func parseSimpleValue(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, "$`\\") {
		return "", fmt.Errorf("shell expansion or escape sequences are not supported; edit manually")
	}

	if raw[0] == '"' {
		if len(raw) < 2 || raw[len(raw)-1] != '"' {
			return "", fmt.Errorf("unsupported trailing content or unterminated double-quoted value %q", raw)
		}
		return raw[1 : len(raw)-1], nil
	}
	if raw[0] == '\'' {
		if len(raw) < 2 || raw[len(raw)-1] != '\'' {
			return "", fmt.Errorf("unsupported trailing content or unterminated single-quoted value %q", raw)
		}
		return raw[1 : len(raw)-1], nil
	}
	if strings.ContainsAny(raw, " \t#") {
		return "", fmt.Errorf("unquoted value with spaces or comment is not supported: %q", raw)
	}
	return raw, nil
}

func splitLine(raw string) (body, ending string) {
	body = raw
	if strings.HasSuffix(body, "\n") {
		body = strings.TrimSuffix(body, "\n")
		ending = "\n"
	}
	if strings.HasSuffix(body, "\r") {
		body = strings.TrimSuffix(body, "\r")
		ending = "\r" + ending
	}
	return body, ending
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	plan, err := m.inspect()
	if err != nil {
		return module.Change{}, err
	}
	m.plannedPath = m.configPath
	m.plannedAfter = append([]byte(nil), plan.after...)

	return module.Change{
		Module:      name,
		Current:     plan.current,
		Target:      m.target,
		Needed:      plan.current != m.target,
		Fingerprint: filechange.Fingerprint(plan.before),
		Recovery:    fmt.Sprintf("original GRUB config will be saved under %s; run update-grub if manual recovery is needed", m.backupRoot),
		NeedsReboot: plan.current != m.target,
	}, nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target)
	}
	if !change.Needed {
		return nil
	}
	if m.plannedPath == "" || m.plannedAfter == nil {
		return fmt.Errorf("Apply requires a successful Plan for this module instance")
	}

	before, err := os.ReadFile(m.plannedPath)
	if err != nil {
		return err
	}
	if filechange.Fingerprint(before) != change.Fingerprint {
		return fmt.Errorf("GRUB config changed after planning; refusing to overwrite it")
	}
	info, err := os.Stat(m.plannedPath)
	if err != nil {
		return err
	}

	backupPath, err := filechange.Backup(m.backupRoot, m.plannedPath, before)
	if err != nil {
		return err
	}
	m.lastBackup = backupPath

	if err := filechange.AtomicWrite(m.plannedPath, m.plannedAfter, info.Mode()); err != nil {
		return err
	}
	if err := m.runner.Run(ctx, "update-grub"); err != nil {
		restoreErr := filechange.AtomicWrite(m.plannedPath, before, info.Mode())
		if restoreErr != nil {
			return fmt.Errorf("update-grub failed: %w; restoring config also failed: %v; backup: %s", err, restoreErr, backupPath)
		}
		return fmt.Errorf("update-grub failed; original config restored but regenerate GRUB manually with update-grub: %w; backup: %s", err, backupPath)
	}

	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	plan, err := m.inspect()
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	if plan.current != m.target {
		return fmt.Errorf("%s is %q after apply, expected %q", key, plan.current, m.target)
	}
	return nil
}
