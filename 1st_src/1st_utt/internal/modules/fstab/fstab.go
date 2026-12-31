package fstab

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const (
	name               = "fstab"
	defaultFstabPath   = "/etc/fstab"
	defaultDiskByUUID  = "/dev/disk/by-uuid"
	missingFingerprint = "missing"
)

type Options struct {
	FstabPath     string
	DiskByUUIDDir string
	BackupRoot    string
	// Root prefixes mountpoint directories in tests; production leaves it empty.
	Root string
}

type mountState struct {
	spec           mountSpec
	fileAction     string // correct, add, or update
	dirExists      bool
	mounted        bool
	mountUUID      string
	runtimeMissing []string
}

type analysis struct {
	data      []byte
	exists    bool
	mode      os.FileMode
	file      *fstabFile
	states    []mountState
	updates   map[string]bool
	additions []mountSpec
}

type Module struct {
	mounts     []mountSpec
	runner     module.Runner
	fstabPath  string
	diskDir    string
	backupRoot string
	root       string
	lastBackup string
}

func New(config []hostconfig.MountConfig, runner module.Runner, options Options) (*Module, error) {
	mounts, err := validateMounts(config)
	if err != nil {
		return nil, err
	}
	path := options.FstabPath
	if path == "" {
		path = defaultFstabPath
	}
	diskDir := options.DiskByUUIDDir
	if diskDir == "" {
		diskDir = defaultDiskByUUID
	}
	backupRoot := options.BackupRoot
	if backupRoot == "" {
		backupRoot = "/var/backups/utt"
	}
	return &Module{
		mounts:     mounts,
		runner:     runner,
		fstabPath:  path,
		diskDir:    diskDir,
		backupRoot: backupRoot,
		root:       options.Root,
	}, nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) LastBackup() string {
	return m.lastBackup
}

func (m *Module) target() string {
	if len(m.mounts) == 0 {
		return "no managed mounts configured"
	}
	return fmt.Sprintf("%d configured UUID mount(s) present in %s and active at their targets", len(m.mounts), m.fstabPath)
}

func (m *Module) checkDevice(uuid string) error {
	entries, err := os.ReadDir(m.diskDir)
	if err != nil {
		return fmt.Errorf("inspect disk UUID directory %s: %w", m.diskDir, err)
	}
	for _, entry := range entries {
		if !strings.EqualFold(entry.Name(), uuid) {
			continue
		}
		if _, err := os.Stat(filepath.Join(m.diskDir, entry.Name())); err != nil {
			return fmt.Errorf("disk UUID %s exists as %s but cannot be resolved: %w", uuid, entry.Name(), err)
		}
		return nil
	}
	return fmt.Errorf(
		"disk UUID %s is not present in %s; connect/identify the disk before changing fstab (UTT will not guess a device)",
		uuid,
		m.diskDir,
	)
}

func (m *Module) hostPath(path string) string {
	if m.root == "" {
		return path
	}
	return filepath.Join(m.root, strings.TrimPrefix(path, string(filepath.Separator)))
}

func mountBase(target string) (string, string, bool) {
	for _, base := range []string{"/mnt", "/media"} {
		relative, err := filepath.Rel(base, target)
		if err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return base, relative, true
		}
	}
	return "", "", false
}

// Reject symlinked parent components so lexical /mnt or /media containment
// cannot redirect creation or mounting into another part of the filesystem.
func (m *Module) validateMountpointPath(target string) error {
	base, relative, ok := mountBase(target)
	if !ok {
		return fmt.Errorf("mountpoint %s is not below /mnt or /media", target)
	}
	current := m.hostPath(base)
	check := func(path string) (bool, error) {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return false, fmt.Errorf("mountpoint parent %s is a symlink or non-directory; refusing to follow it", path)
		}
		return true, nil
	}
	exists, err := check(current)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		exists, err = check(current)
		if err != nil {
			return err
		}
		if !exists {
			break
		}
	}
	return nil
}

func (m *Module) mountRuntime(ctx context.Context, target string) (string, map[string]bool, bool, error) {
	output, err := m.runner.Output(
		ctx,
		"findmnt",
		"--mountpoint", target,
		"--output", "UUID,OPTIONS",
		"--noheadings",
	)
	if err != nil {
		// findmnt exits nonzero when no filesystem is mounted at target.
		return "", nil, false, nil
	}
	fields := strings.Fields(strings.TrimSpace(output))
	if len(fields) == 0 {
		return "", nil, false, nil
	}
	if len(fields) != 2 || fields[0] == "" {
		return "", nil, true, fmt.Errorf(
			"%s is mounted, but findmnt returned unexpected UUID/options output; refusing to guess the active filesystem state",
			target,
		)
	}
	activeOptions := make(map[string]bool)
	for _, option := range strings.Split(fields[1], ",") {
		if option != "" {
			activeOptions[option] = true
		}
	}
	return fields[0], activeOptions, true, nil
}

func runtimeOptionsMissing(spec mountSpec, active map[string]bool) []string {
	ignore := map[string]bool{
		"defaults": true, "nofail": true, "auto": true, "noauto": true,
		"user": true, "nouser": true, "users": true, "owner": true,
		"group": true, "_netdev": true, "nobootwait": true, "comment": true,
	}
	var missing []string
	for _, option := range strings.Split(spec.options, ",") {
		name := strings.SplitN(option, "=", 2)[0]
		if ignore[name] || strings.HasPrefix(name, "x-") {
			continue
		}
		if !active[option] {
			missing = append(missing, option)
		}
	}
	return missing
}

func (m *Module) analyze(ctx context.Context, checkRuntime bool) (*analysis, error) {
	data, mode, exists, err := filechange.ReadRegular(m.fstabPath)
	if err != nil {
		return nil, err
	}
	file, err := parseFstab(data)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", m.fstabPath, err)
	}

	result := &analysis{
		data:      data,
		exists:    exists,
		mode:      mode,
		file:      file,
		states:    make([]mountState, 0, len(m.mounts)),
		updates:   make(map[string]bool),
		additions: make([]mountSpec, 0),
	}

	for _, spec := range m.mounts {
		if err := m.checkDevice(spec.uuid); err != nil {
			return nil, err
		}

		matches := file.entriesForUUID(spec.uuid)
		if len(matches) > 1 {
			return nil, fmt.Errorf("UUID %s appears more than once in %s; resolve the duplicate manually", spec.uuid, m.fstabPath)
		}

		targetMatches := file.entriesForTarget(spec.target)
		for _, entry := range targetMatches {
			entryUUID, ok := uuidSource(entry.source)
			if !ok || !strings.EqualFold(entryUUID, spec.uuid) {
				return nil, fmt.Errorf(
					"mountpoint %s is already used by fstab source %s; refusing to replace an unmanaged or conflicting entry",
					spec.target,
					entry.source,
				)
			}
		}

		state := mountState{spec: spec, fileAction: "add"}
		block := file.blocks[strings.ToLower(spec.uuid)]
		switch {
		case len(matches) == 1 && spec.matches(matches[0]):
			state.fileAction = "correct"
		case len(matches) == 1:
			entry := matches[0]
			if entry.managed == "" || block == nil {
				return nil, fmt.Errorf(
					"existing fstab entry for UUID %s at line %d differs from config and is not UTT-managed; merge it manually or move it aside before rerunning",
					spec.uuid,
					entry.line+1,
				)
			}
			state.fileAction = "update"
			result.updates[spec.uuid] = true
		case block != nil && block.entryLine < 0:
			state.fileAction = "update"
			result.updates[spec.uuid] = true
		default:
			result.additions = append(result.additions, spec)
		}

		if err := m.validateMountpointPath(spec.target); err != nil {
			return nil, err
		}
		info, lstatErr := os.Lstat(m.hostPath(spec.target))
		switch {
		case os.IsNotExist(lstatErr):
			state.dirExists = false
		case lstatErr != nil:
			return nil, fmt.Errorf("inspect mountpoint %s: %w", spec.target, lstatErr)
		case info.Mode()&os.ModeSymlink != 0 || !info.IsDir():
			return nil, fmt.Errorf("mountpoint %s exists but is not a real directory; refusing to use it", spec.target)
		default:
			state.dirExists = true
		}

		if checkRuntime {
			uuid, activeOptions, mounted, err := m.mountRuntime(ctx, spec.target)
			if err != nil {
				return nil, err
			}
			if mounted && !strings.EqualFold(uuid, spec.uuid) {
				return nil, fmt.Errorf(
					"mountpoint %s currently contains UUID %s, but configured UUID is %s; refusing to mount over or replace the active filesystem",
					spec.target,
					uuid,
					spec.uuid,
				)
			}
			state.mounted = mounted
			state.mountUUID = uuid
			if mounted {
				state.runtimeMissing = runtimeOptionsMissing(spec, activeOptions)
			}
		}

		result.states = append(result.states, state)
	}

	return result, nil
}

func (a *analysis) pending() []string {
	var pending []string
	for _, state := range a.states {
		switch state.fileAction {
		case "add":
			pending = append(pending, "add fstab entry for "+state.spec.uuid+" at "+state.spec.target)
		case "update":
			pending = append(pending, "repair UTT-managed fstab entry for "+state.spec.uuid)
		}
		if !state.dirExists {
			pending = append(pending, "create mountpoint "+state.spec.target)
		}
		if !state.mounted {
			pending = append(pending, "mount "+state.spec.target)
		} else if len(state.runtimeMissing) > 0 {
			pending = append(pending, fmt.Sprintf(
				"remount %s or reboot to activate active mount option(s) %s",
				state.spec.target,
				strings.Join(state.runtimeMissing, ","),
			))
		}
	}
	return pending
}

func (a *analysis) fileChangeCount() int {
	count := 0
	for _, state := range a.states {
		if state.fileAction != "correct" {
			count++
		}
	}
	return count
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	if len(m.mounts) == 0 {
		return module.Change{
			Module:   name,
			Current:  "no mounts configured",
			Target:   m.target(),
			Recovery: "no fstab changes are made when mount list is empty",
		}, nil
	}

	result, err := m.analyze(ctx, true)
	if err != nil {
		return module.Change{}, err
	}
	pending := result.pending()
	fingerprint := missingFingerprint
	if result.exists {
		fingerprint = filechange.Fingerprint(result.data)
	}

	return module.Change{
		Module:      name,
		Current:     fmt.Sprintf("%d configured mount(s); %d fstab entry change(s) needed", len(m.mounts), result.fileChangeCount()),
		Target:      m.target(),
		Needed:      len(pending) > 0,
		Pending:     pending,
		Fingerprint: fingerprint,
		Recovery:    "restore the timestamped pre-edit fstab copy if needed; UTT does not automatically unmount filesystems or restore data",
		Guidance:    []string{"review mount options before rebooting; UTT never formats a disk or changes its UUID"},
	}, nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target() {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target())
	}
	if !change.Needed || len(m.mounts) == 0 {
		return nil
	}

	data, _, exists, err := filechange.ReadRegular(m.fstabPath)
	if err != nil {
		return err
	}
	actualFingerprint := missingFingerprint
	if exists {
		actualFingerprint = filechange.Fingerprint(data)
	}
	if actualFingerprint != change.Fingerprint {
		return fmt.Errorf("%s changed after planning; replan before applying", m.fstabPath)
	}

	result, err := m.analyze(ctx, true)
	if err != nil {
		return err
	}

	if len(result.updates) > 0 || len(result.additions) > 0 {
		if exists {
			backup, err := filechange.Backup(m.backupRoot, m.fstabPath, result.data)
			if err != nil {
				return err
			}
			m.lastBackup = backup
		}
		newData := result.file.render(m.mounts, result.updates, result.additions)
		if err := filechange.AtomicWrite(m.fstabPath, newData, result.mode); err != nil {
			return err
		}
		if _, err := os.Stat("/run/systemd/system"); err == nil {
			if err := m.runner.Run(ctx, "systemctl", "daemon-reload"); err != nil {
				return fmt.Errorf("fstab was written but systemd daemon-reload failed: %w", err)
			}
		}
	}

	for _, state := range result.states {
		if err := m.validateMountpointPath(state.spec.target); err != nil {
			return err
		}
		if !state.dirExists {
			if err := os.MkdirAll(m.hostPath(state.spec.target), 0o755); err != nil {
				return fmt.Errorf("create mountpoint %s: %w", state.spec.target, err)
			}
		}
	}
	for _, state := range result.states {
		if state.mounted {
			continue
		}
		if err := m.runner.Run(ctx, "mount", state.spec.target); err != nil {
			return fmt.Errorf(
				"mount %s: %w; fstab may already be updated, inspect `findmnt %s` and `systemctl status`",
				state.spec.target,
				err,
				state.spec.target,
			)
		}
	}
	var remountProblems []string
	for _, state := range result.states {
		if state.mounted && len(state.runtimeMissing) > 0 {
			remountProblems = append(remountProblems, fmt.Sprintf(
				"%s is missing active option(s) %s",
				state.spec.target,
				strings.Join(state.runtimeMissing, ","),
			))
		}
	}
	if len(remountProblems) > 0 {
		return fmt.Errorf(
			"fstab may be updated, but active mount options are not yet applied: %s; reboot or remount the affected filesystem manually with the intended options, then run verify",
			strings.Join(remountProblems, "; "),
		)
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	if len(m.mounts) == 0 {
		return nil
	}
	result, err := m.analyze(ctx, true)
	if err != nil {
		return err
	}
	var problems []string
	for _, state := range result.states {
		if state.fileAction != "correct" {
			problems = append(problems, state.spec.uuid+" fstab entry is not in the requested state")
		}
		if !state.dirExists {
			problems = append(problems, "mountpoint "+state.spec.target+" is missing")
		}
		if !state.mounted {
			problems = append(problems, fmt.Sprintf("%s is not mounted; run `sudo mount %s` after checking the device", state.spec.target, state.spec.target))
		} else if len(state.runtimeMissing) > 0 {
			problems = append(problems, fmt.Sprintf(
				"%s is mounted but lacks active option(s) %s; reboot or remount it manually with the requested options",
				state.spec.target,
				strings.Join(state.runtimeMissing, ","),
			))
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}
