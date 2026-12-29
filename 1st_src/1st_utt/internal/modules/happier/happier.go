package happier

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/filechange"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
)

const name = "happier"

var safePathPattern = regexp.MustCompile(`^/[A-Za-z0-9._/-]+$`)

type Options struct {
	// EUID and DefaultUser exist for deterministic tests; production leaves
	// them at zero/empty.
	EUID           int
	DefaultUser    string
	StatePath      string
	RuntimeDirBase string
}

type Module struct {
	config      *hostconfig.HappierConfig
	runner      module.Runner
	euid        int
	defaultUser string
	statePath   string
	runtimeBase string
	targetUser  *user.User
	settings    string
	pathEnv     string
}

type stateFile struct {
	Fingerprint string `json:"fingerprint"`
	VerifiedAt  string `json:"verified_at"`
}

func New(config *hostconfig.HappierConfig, runner module.Runner, options Options) (*Module, error) {
	euid := options.EUID
	if euid == 0 {
		euid = os.Geteuid()
	}
	defaultUser := options.DefaultUser
	if defaultUser == "" {
		defaultUser = os.Getenv("SUDO_USER")
	}
	if defaultUser == "" {
		current, err := user.Current()
		if err == nil {
			defaultUser = current.Username
		}
	}
	m := &Module{
		config:      config,
		runner:      runner,
		euid:        euid,
		defaultUser: defaultUser,
		runtimeBase: options.RuntimeDirBase,
	}
	if m.runtimeBase == "" {
		m.runtimeBase = "/run/user"
	}
	if config == nil || !config.Enabled {
		return m, nil
	}
	if !config.SkipPair {
		return nil, fmt.Errorf("happier requires skip_pair=true in host config; authenticate Happier interactively before unattended UTT apply")
	}
	if config.Installer == "" || !filepath.IsAbs(config.Installer) {
		return nil, fmt.Errorf("happier.installer must be an absolute path to install-happier.sh")
	}
	info, err := os.Stat(config.Installer)
	if err != nil {
		return nil, fmt.Errorf("inspect happier.installer: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("happier.installer must point to a regular file")
	}
	if config.Mode != "" && config.Mode != "container" && config.Mode != "no-container" {
		return nil, fmt.Errorf("happier.mode must be empty, container, or no-container")
	}
	if config.Profile != "" {
		if !safePathPattern.MatchString(config.Profile) || strings.Contains(config.Profile, "//") {
			return nil, fmt.Errorf("happier.profile contains characters unsupported by the current installer; use an absolute path with letters, digits, dot, underscore, hyphen, and slash only")
		}
		profileInfo, err := os.Stat(config.Profile)
		if err != nil {
			return nil, fmt.Errorf("inspect happier.profile: %w", err)
		}
		if !profileInfo.Mode().IsRegular() {
			return nil, fmt.Errorf("happier.profile must be a regular shell environment file")
		}
		if profileInfo.Mode().Perm()&0o077 != 0 {
			return nil, fmt.Errorf("happier.profile must be private (mode 0600); run `chmod 600 %s` yourself", config.Profile)
		}
	}

	username := config.User
	if username == "" {
		username = defaultUser
	}
	if username == "" || (euid == 0 && username == "root" && config.User == "") {
		return nil, fmt.Errorf("happier.user is required when UTT runs as root without SUDO_USER; use the non-root account that owns the Happier installation")
	}
	targetUser, err := user.Lookup(username)
	if err != nil {
		return nil, fmt.Errorf("resolve happier.user %q: %w", username, err)
	}
	if targetUser.Uid == "0" {
		return nil, fmt.Errorf("refusing to install Happier as root; set happier.user to the intended non-root account")
	}
	if euid != 0 {
		current, err := user.Current()
		if err != nil || current.Uid != targetUser.Uid {
			return nil, fmt.Errorf("non-root UTT can only manage Happier for the current user; rerun as root to use happier.user=%s", username)
		}
	}
	m.targetUser = targetUser
	if options.StatePath != "" {
		m.statePath = options.StatePath
	} else {
		m.statePath = filepath.Join(targetUser.HomeDir, ".local", "state", "utt", "happier.json")
	}
	settingsFingerprint, err := m.computeSettingsFingerprint()
	if err != nil {
		return nil, err
	}
	m.settings = settingsFingerprint
	return m, nil
}

func (m *Module) Name() string {
	return name
}

func (m *Module) enabled() bool {
	return m.config != nil && m.config.Enabled
}

func (m *Module) RequiresRoot() bool {
	return false
}

func (m *Module) target() string {
	if !m.enabled() {
		return "disabled (happier.enabled is false or happier object absent)"
	}
	return fmt.Sprintf("Happier installer %s for user %s, with existing authentication and skip-pair", m.config.Installer, m.targetUser.Username)
}

func (m *Module) ManualSteps() []string {
	if !m.enabled() {
		return nil
	}
	return []string{
		"before apply, authenticate as the target user if needed: run `happier auth login --no-open` in that user's interactive terminal",
		"after apply, send a test message from the Happier mobile/web client; UTT verifies CLI/auth JSON but not end-to-end encryption, daemon logs, or message delivery",
	}
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (m *Module) computeSettingsFingerprint() (string, error) {
	installerHash, err := fileSHA256(m.config.Installer)
	if err != nil {
		return "", fmt.Errorf("hash Happier installer: %w", err)
	}
	profileHash := ""
	if m.config.Profile != "" {
		profileHash, err = fileSHA256(m.config.Profile)
		if err != nil {
			return "", fmt.Errorf("hash Happier profile: %w", err)
		}
	}
	canonical := strings.Join([]string{
		m.targetUser.Username,
		m.config.Installer,
		installerHash,
		m.config.Mode,
		m.config.Profile,
		profileHash,
		strconv.FormatBool(m.config.WithExtraCLIs),
		strconv.FormatBool(m.config.SkipPair),
	}, "\n")
	sum := sha256.Sum256([]byte(canonical))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func (m *Module) command(name string, args ...string) (string, []string) {
	if m.euid != 0 {
		return name, args
	}
	env := []string{
		"HOME=" + m.targetUser.HomeDir,
		"USER=" + m.targetUser.Username,
		"LOGNAME=" + m.targetUser.Username,
	}
	if m.pathEnv != "" {
		env = append(env, "PATH="+m.pathEnv)
	}
	runtimeDir := filepath.Join(m.runtimeBase, m.targetUser.Uid)
	if info, err := os.Stat(runtimeDir); err == nil && info.IsDir() {
		env = append(env,
			"XDG_RUNTIME_DIR="+runtimeDir,
			"DBUS_SESSION_BUS_ADDRESS=unix:path="+filepath.Join(runtimeDir, "bus"),
		)
	}
	return "runuser", append([]string{"-u", m.targetUser.Username, "--", "env"}, append(env, append([]string{name}, args...)...)...)
}

func (m *Module) installerArgs(apply bool) []string {
	args := []string{m.config.Installer}
	if apply {
		args = append(args, "--apply")
	} else {
		args = append(args, "--dry-run")
	}
	args = append(args, "--skip-pair")
	if m.config.Mode == "container" {
		args = append(args, "--container")
	}
	if m.config.Mode == "no-container" {
		args = append(args, "--no-container")
	}
	if m.config.Profile != "" {
		args = append(args, "--profile", m.config.Profile)
	}
	if m.config.WithExtraCLIs {
		args = append(args, "--with-extra-clis")
	}
	return args
}

// runuser does not source the target user's shell profile. Resolve the login
// PATH once so nvm-installed node/npm CLIs remain usable under sudo.
func (m *Module) prepareCLI(ctx context.Context) error {
	if m.euid != 0 || m.pathEnv != "" {
		return nil
	}
	name, args := m.command("/bin/bash", "-lc", `printf '%s\n' "$PATH"`)
	output, err := m.runner.Output(ctx, name, args...)
	if err != nil {
		return fmt.Errorf("resolve login PATH for %s: %w", m.targetUser.Username, err)
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	path := strings.TrimSpace(lines[len(lines)-1])
	if path == "" || !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "\r\n") {
		return fmt.Errorf("could not determine a valid login PATH for %s", m.targetUser.Username)
	}
	m.pathEnv = path
	return nil
}

func (m *Module) checkCLI(ctx context.Context) error {
	if err := m.prepareCLI(ctx); err != nil {
		return err
	}
	for _, command := range []string{"happier", "claude"} {
		name, args := m.command(command, "--version")
		if _, err := m.runner.Output(ctx, name, args...); err != nil {
			return fmt.Errorf("%s is not available for %s: %w", command, m.targetUser.Username, err)
		}
	}
	name, args := m.command("happier", "auth", "status", "--json")
	output, err := m.runner.Output(ctx, name, args...)
	if err != nil {
		return fmt.Errorf("cannot inspect Happier authentication for %s; run `happier auth status` as that user", m.targetUser.Username)
	}
	var status struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &status); err != nil {
		return fmt.Errorf("cannot parse Happier auth status JSON for %s; run `happier auth status --json` as that user", m.targetUser.Username)
	}
	if !status.OK {
		return fmt.Errorf("Happier is not authenticated for %s; run `happier auth login --no-open` in that user's interactive terminal first", m.targetUser.Username)
	}
	return nil
}

func (m *Module) readState(expectedFingerprint string) (bool, error) {
	data, err := os.ReadFile(m.statePath)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read Happier UTT state %s: %w", m.statePath, err)
	}
	var state stateFile
	if err := json.Unmarshal(data, &state); err != nil {
		return false, fmt.Errorf("parse Happier UTT state %s: %w", m.statePath, err)
	}
	return state.Fingerprint == expectedFingerprint, nil
}

func (m *Module) writeState() error {
	uid, err := strconv.Atoi(m.targetUser.Uid)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(m.targetUser.Gid)
	if err != nil {
		return err
	}
	dir := filepath.Dir(m.statePath)
	var missing []string
	for path := dir; path != m.targetUser.HomeDir && path != "/" && strings.HasPrefix(path, m.targetUser.HomeDir+string(filepath.Separator)); path = filepath.Dir(path) {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			missing = append(missing, path)
			continue
		}
		break
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create Happier UTT state directory: %w", err)
	}
	if m.euid == 0 {
		for _, path := range missing {
			_ = os.Chown(path, uid, gid)
		}
	}
	data, err := json.MarshalIndent(stateFile{Fingerprint: m.settings, VerifiedAt: time.Now().UTC().Format(time.RFC3339)}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := filechange.AtomicWrite(m.statePath, data, 0o600); err != nil {
		return err
	}
	if m.euid == 0 {
		if err := os.Chown(m.statePath, uid, gid); err != nil {
			return fmt.Errorf("chown Happier UTT state: %w", err)
		}
	}
	return nil
}

func (m *Module) Plan(ctx context.Context) (module.Change, error) {
	if !m.enabled() {
		return module.Change{Module: name, Current: "disabled", Target: m.target()}, nil
	}
	latest, err := m.computeSettingsFingerprint()
	if err != nil {
		return module.Change{}, err
	}
	m.settings = latest
	matched, err := m.readState(latest)
	if err != nil {
		return module.Change{}, err
	}
	verifyErr := m.checkCLI(ctx)
	needed := !matched || verifyErr != nil
	current := "previous UTT success record matches; CLI and authentication checks passed"
	if !matched {
		current = "no matching UTT success record for the current installer/profile settings"
	}
	if verifyErr != nil {
		current = "CLI/authentication verification requires attention: " + verifyErr.Error()
	}
	pending := []string{"run existing Happier installer with --apply --skip-pair, then verify CLI and auth"}
	if verifyErr != nil {
		pending = append(pending, "if authentication is absent, complete `happier auth login --no-open` interactively before retrying")
	}
	return module.Change{
		Module:      name,
		Current:     current,
		Target:      m.target(),
		Needed:      needed,
		Pending:     pending,
		Fingerprint: m.settings,
		Recovery:    "UTT has no global rollback for nvm, npm packages, or ~/.happier auth state; use the installer's own timestamped backups under ~/.local/state/install-happier/backups when present",
		Guidance:    m.ManualSteps(),
	}, nil
}

func (m *Module) preflightLinger(ctx context.Context) error {
	if m.config.Mode == "container" {
		return nil
	}
	command := "loginctl"
	args := []string{"show-user", m.targetUser.Username, "--property=Linger", "--value"}
	if m.euid == 0 {
		// Query directly as root; this does not need a user D-Bus session.
		command = "loginctl"
	}
	output, err := m.runner.Output(ctx, command, args...)
	if err != nil || strings.TrimSpace(output) != "no" {
		return nil
	}
	if m.euid != 0 {
		return fmt.Errorf("Happier needs systemd user linger for %s; run `sudo loginctl enable-linger %s`, then rerun UTT", m.targetUser.Username, m.targetUser.Username)
	}
	if err := m.runner.Run(ctx, "loginctl", "enable-linger", m.targetUser.Username); err != nil {
		return fmt.Errorf("enable linger for %s: %w", m.targetUser.Username, err)
	}
	return nil
}

func (m *Module) Apply(ctx context.Context, change module.Change) error {
	if change.Module != name {
		return fmt.Errorf("change belongs to %q, not %q", change.Module, name)
	}
	if change.Target != m.target() {
		return fmt.Errorf("plan target %q does not match requested target %q", change.Target, m.target())
	}
	if !change.Needed || !m.enabled() {
		return nil
	}
	latest, err := m.computeSettingsFingerprint()
	if err != nil {
		return err
	}
	if latest != change.Fingerprint {
		return fmt.Errorf("Happier installer or profile changed after planning; replan before applying")
	}
	m.settings = latest

	if err := m.prepareCLI(ctx); err != nil {
		return err
	}
	// If the CLI already exists, fail before the long npm/nvm run when auth is
	// missing. The installer's --skip-pair mode cannot perform OAuth.
	probeName, probeArgs := m.command("happier", "--version")
	if _, err := m.runner.Output(ctx, probeName, probeArgs...); err == nil {
		name, args := m.command("happier", "auth", "status", "--json")
		output, authErr := m.runner.Output(ctx, name, args...)
		var status struct {
			OK bool `json:"ok"`
		}
		if authErr != nil || json.Unmarshal([]byte(strings.TrimSpace(output)), &status) != nil || !status.OK {
			return fmt.Errorf("authenticate Happier for %s first with `happier auth login --no-open` in that user's terminal; UTT will not handle OAuth or tokens", m.targetUser.Username)
		}
	}
	if err := m.preflightLinger(ctx); err != nil {
		return err
	}

	name, args := m.command("bash", m.installerArgs(true)...)
	if err := m.runner.Run(ctx, name, args...); err != nil {
		return fmt.Errorf("Happier installer failed: %w; rerun plan/apply after resolving the reported blocker (UTT does not answer destructive prompts)", err)
	}
	if err := m.checkCLI(ctx); err != nil {
		return fmt.Errorf("Happier installer exited but UTT verification failed: %w", err)
	}
	if err := m.writeState(); err != nil {
		return fmt.Errorf("record Happier success: %w", err)
	}
	return nil
}

func (m *Module) Verify(ctx context.Context) error {
	if !m.enabled() {
		return nil
	}
	if err := m.checkCLI(ctx); err != nil {
		return err
	}
	latest, err := m.computeSettingsFingerprint()
	if err != nil {
		return err
	}
	matched, err := m.readState(latest)
	if err != nil {
		return err
	}
	if !matched {
		return fmt.Errorf("no matching UTT success record for current Happier settings; run `utt plan happier --config HOST.json` and apply to let the external installer reconcile")
	}
	return nil
}
