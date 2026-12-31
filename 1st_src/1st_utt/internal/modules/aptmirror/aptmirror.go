package aptmirror

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/aptcmd"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

const name = "apt-mirror"

var codenames = map[string]string{
	"22.04": "jammy",
	"24.04": "noble",
}

var officialHosts = map[string]bool{
	"archive.ubuntu.com":      true,
	"security.ubuntu.com":     true,
	"ports.ubuntu.com":        true,
	"old-releases.ubuntu.com": true,
}

var officialComponents = map[string]bool{
	"main":       true,
	"restricted": true,
	"universe":   true,
	"multiverse": true,
}

type Options struct {
	SourcePath string
	BackupRoot string
}

type filePlan struct {
	path        string
	mode        os.FileMode
	before      []byte
	after       []byte
	currentURIs []string
}

type Module struct {
	info       platform.Info
	target     string
	sourcePath string
	backupRoot string
	runner     module.Runner

	plannedPath  string
	plannedAfter []byte
	lastBackup   string
}

func New(info platform.Info, target string, runner module.Runner, options Options) (*Module, error) {
	if info.ID != "ubuntu" {
		return nil, fmt.Errorf("apt-mirror requires Ubuntu, detected %q", info.ID)
	}
	if _, ok := codenames[info.VersionID]; !ok {
		return nil, fmt.Errorf("unsupported Ubuntu %q for apt-mirror", info.VersionID)
	}

	normalized, err := ValidateTarget(target)
	if err != nil {
		return nil, err
	}
	if options.BackupRoot == "" {
		options.BackupRoot = "/var/backups/utt"
	}

	return &Module{
		info:       info,
		target:     normalized,
		sourcePath: options.SourcePath,
		backupRoot: options.BackupRoot,
		runner:     runner,
	}, nil
}

// ValidateTarget normalizes and checks an Ubuntu mirror URL without probing.
func ValidateTarget(target string) (string, error) {
	normalized, err := validateMirror(target)
	if err != nil {
		return "", err
	}
	if !looksUbuntuURI(normalized) {
		return "", fmt.Errorf("APT mirror path must end in /ubuntu or /ubuntu-ports so later plans can recognize the managed Ubuntu entries")
	}
	return normalized, nil
}

func validateMirror(target string) (string, error) {
	if target == "" {
		return "", fmt.Errorf("APT mirror URL cannot be empty")
	}
	if strings.ContainsAny(target, " \t\r\n") {
		return "", fmt.Errorf("APT mirror URL cannot contain whitespace")
	}

	u, err := url.Parse(target)
	if err != nil {
		return "", fmt.Errorf("invalid APT mirror URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("APT mirror must use http or https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("APT mirror URL must include a host")
	}
	if u.User != nil {
		return "", fmt.Errorf("APT mirror URL must not contain credentials")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("APT mirror URL must not contain query parameters or fragments")
	}
	if u.Path == "" {
		return "", fmt.Errorf("APT mirror URL must include the repository path, for example /ubuntu/")
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}

	return u.String(), nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) LastBackup() string {
	return m.lastBackup
}

func (m *Module) codename() string {
	return codenames[m.info.VersionID]
}

func (m *Module) inspect() (filePlan, error) {
	paths := []string{m.sourcePath}
	if m.sourcePath == "" {
		var err error
		paths, err = defaultSourceCandidates()
		if err != nil {
			return filePlan{}, err
		}
	}

	var matches []filePlan
	for _, path := range paths {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) && m.sourcePath == "" {
			continue
		}
		if err != nil {
			return filePlan{}, fmt.Errorf("inspect APT source %s: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return filePlan{}, fmt.Errorf("APT source %s is not a regular file; refusing to follow symlinks or special files", path)
		}

		before, err := os.ReadFile(path)
		if err != nil {
			return filePlan{}, fmt.Errorf("read APT source %s: %w", path, err)
		}

		after, currentURIs, managed, err := transform(path, before, m.target, m.codename())
		if err != nil {
			return filePlan{}, fmt.Errorf("parse APT source %s: %w", path, err)
		}
		if managed == 0 {
			continue
		}

		matches = append(matches, filePlan{
			path:        path,
			mode:        info.Mode(),
			before:      before,
			after:       after,
			currentURIs: currentURIs,
		})
	}

	if len(matches) == 0 {
		return filePlan{}, fmt.Errorf("no recognizable Ubuntu source entries found; refusing to guess which file or URI to change")
	}
	if len(matches) > 1 {
		paths := make([]string, 0, len(matches))
		for _, match := range matches {
			paths = append(paths, match.path)
		}
		return filePlan{}, fmt.Errorf("multiple active source files contain Ubuntu entries (%s); migrate them manually before using apt-mirror", strings.Join(paths, ", "))
	}

	return matches[0], nil
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	plan, err := m.inspect()
	if err != nil {
		return module.Change{}, err
	}

	m.plannedPath = plan.path
	m.plannedAfter = append([]byte(nil), plan.after...)
	current := strings.Join(unique(plan.currentURIs), ", ")
	if current == "" {
		current = "Ubuntu source entries present"
	}

	return module.Change{
		Module:      name,
		Current:     current,
		Target:      m.target,
		Needed:      string(plan.before) != string(plan.after),
		Fingerprint: filechange.Fingerprint(plan.before),
		Recovery:    fmt.Sprintf("the original %s will be saved under %s before writing", plan.path, m.backupRoot),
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
		return fmt.Errorf("re-read APT source before apply: %w", err)
	}
	if filechange.Fingerprint(before) != change.Fingerprint {
		return fmt.Errorf("APT source %s changed after planning; refusing to overwrite it", m.plannedPath)
	}

	info, err := os.Stat(m.plannedPath)
	if err != nil {
		return fmt.Errorf("stat APT source before apply: %w", err)
	}
	backupPath, err := filechange.Backup(m.backupRoot, m.plannedPath, before)
	if err != nil {
		return err
	}
	m.lastBackup = backupPath

	if err := filechange.AtomicWrite(m.plannedPath, m.plannedAfter, info.Mode()); err != nil {
		return err
	}

	if err := aptcmd.Update(ctx, m.runner); err != nil {
		restoreErr := filechange.AtomicWrite(m.plannedPath, before, info.Mode())
		if restoreErr != nil {
			return fmt.Errorf("apt-get update failed: %w; restoring %s also failed: %v; backup: %s", err, m.plannedPath, restoreErr, backupPath)
		}
		return fmt.Errorf("apt-get update failed after changing %s; original file restored, backup: %s: %w", m.plannedPath, backupPath, err)
	}

	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	plan, err := m.inspect()
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}
	if string(plan.before) != string(plan.after) {
		return fmt.Errorf("APT source %s does not use %s", plan.path, m.target)
	}

	return nil
}

func unique(values []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func ubuntuSuite(suite, codename string) bool {
	return suite == codename || strings.HasPrefix(suite, codename+"-")
}

func looksUbuntuURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	path := strings.TrimSuffix(filepath.Clean(u.Path), "/")
	base := filepath.Base(path)
	return base == "ubuntu" || base == "ubuntu-ports"
}

func trustedUbuntuSource(rawURI, signedBy string, components []string) bool {
	u, err := url.Parse(rawURI)
	if err != nil || !looksUbuntuURI(rawURI) {
		return false
	}
	if len(components) == 0 {
		return false
	}
	for _, component := range components {
		if !officialComponents[component] {
			return false
		}
	}

	if signedBy != "" {
		return filepath.Base(strings.TrimSpace(signedBy)) == "ubuntu-archive-keyring.gpg"
	}

	return officialHosts[strings.ToLower(u.Hostname())]
}

func redactURI(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<unparseable URI>"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func defaultSourceCandidates() ([]string, error) {
	paths := []string{"/etc/apt/sources.list"}
	dir := "/etc/apt/sources.list.d"
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return paths, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read APT source directory %s: %w", dir, err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := filepath.Ext(entry.Name())
		if ext != ".list" && ext != ".sources" {
			continue
		}
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}
	return paths, nil
}
