package fcitxenv

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/desktop"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const (
	name             = "fcitx5-environment"
	defaultPath      = "/etc/profile.d/utt-fcitx5.sh"
	managedMarker    = "# Managed by UTT (fcitx5-environment)"
	missingPrintHash = "missing"
)

var desiredContent = []byte(`# Managed by UTT (fcitx5-environment); do not edit manually.
export XMODIFIERS="@im=fcitx"
export GTK_IM_MODULE=fcitx
export QT_IM_MODULE=fcitx
`)

type Options struct {
	Path               string
	InstallerMediaPath string
	Enabled            *bool
	BackupRoot         string
}

type Module struct {
	runner             module.Runner
	path               string
	installerMediaPath string
	backupRoot         string
	disabled           bool
	lastBackup         string
}

func New(runner module.Runner, options Options) *Module {
	path := options.Path
	if path == "" {
		path = defaultPath
	}
	return &Module{
		runner:             runner,
		path:               path,
		installerMediaPath: options.InstallerMediaPath,
		backupRoot:         options.BackupRoot,
		disabled:           options.Enabled != nil && !*options.Enabled,
	}
}

func (m *Module) Name() string {
	return name
}

func (m *Module) target() string {
	return fmt.Sprintf("fcitx5 environment exported by %s", m.path)
}

func (m *Module) LastBackup() string {
	return m.lastBackup
}

func (m *Module) ManualSteps() []string {
	if m.disabled {
		return nil
	}
	return []string{"log out and log back in (or open a new desktop session) so the fcitx5 environment variables take effect"}
}

func (m *Module) read() ([]byte, bool, error) {
	data, err := os.ReadFile(m.path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", m.path, err)
	}
	return data, true, nil
}

func managedFile(data []byte) bool {
	return bytes.HasPrefix(data, []byte(managedMarker))
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	if m.disabled {
		return module.Change{Module: name, Current: "disabled by desktop.fcitx_environment=false", Target: "not managed"}, nil
	}
	if err := desktop.EnsureRole(ctx, m.runner, m.installerMediaPath); err != nil {
		return module.Change{}, err
	}

	data, exists, err := m.read()
	if err != nil {
		return module.Change{}, err
	}

	change := module.Change{
		Module:   name,
		Target:   m.target(),
		Guidance: m.ManualSteps(),
	}
	if !exists {
		change.Current = m.path + " is missing"
		change.Needed = true
		change.Pending = []string{"create " + m.path}
		change.Fingerprint = missingPrintHash
		change.Recovery = fmt.Sprintf("remove %s to undo this managed environment file", m.path)
		return change, nil
	}
	if bytes.Equal(data, desiredContent) {
		change.Current = m.path + " already matches the managed fcitx5 environment"
		return change, nil
	}
	change.Fingerprint = filechange.Fingerprint(data)
	if !managedFile(data) {
		return module.Change{}, fmt.Errorf(
			"refusing to overwrite %s because it lacks the UTT managed marker; move it aside or merge its contents manually (current fingerprint %s)",
			m.path,
			change.Fingerprint,
		)
	}
	change.Current = m.path + " exists but differs from the managed fcitx5 environment"
	change.Needed = true
	change.Pending = []string{"replace " + m.path}
	change.Recovery = "restore the pre-edit copy reported after apply"
	return change, nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if m.disabled || !change.Needed {
		return nil
	}
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target() {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target())
	}
	if err := desktop.EnsureRole(ctx, m.runner, m.installerMediaPath); err != nil {
		return err
	}

	data, exists, err := m.read()
	if err != nil {
		return err
	}
	if change.Fingerprint == missingPrintHash {
		if exists {
			return fmt.Errorf("%s appeared after planning; replan before applying", m.path)
		}
	} else {
		if !exists {
			return fmt.Errorf("%s disappeared after planning; replan before applying", m.path)
		}
		if filechange.Fingerprint(data) != change.Fingerprint {
			return fmt.Errorf("%s changed after planning; replan before applying", m.path)
		}
		if !managedFile(data) {
			return fmt.Errorf("%s is not a UTT-managed file; refusing to overwrite", m.path)
		}
		backupRoot := m.backupRoot
		if backupRoot == "" {
			backupRoot = "/var/backups/utt"
		}
		backup, err := filechange.Backup(backupRoot, m.path, data)
		if err != nil {
			return err
		}
		m.lastBackup = backup
	}

	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", m.path, err)
	}
	if err := filechange.AtomicWrite(m.path, desiredContent, 0o644); err != nil {
		return err
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	if m.disabled {
		return nil
	}
	if err := desktop.EnsureRole(ctx, m.runner, m.installerMediaPath); err != nil {
		return err
	}
	data, exists, err := m.read()
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%s is missing", m.path)
	}
	if !bytes.Equal(data, desiredContent) {
		return fmt.Errorf("%s does not match the managed fcitx5 environment (fingerprint %s)", m.path, filechange.Fingerprint(data))
	}
	if !strings.HasPrefix(string(data), managedMarker) {
		return fmt.Errorf("%s lacks the UTT managed marker", m.path)
	}
	return nil
}
