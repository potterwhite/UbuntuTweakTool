package aptmirror

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/module"
	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/platform"
)

type fakeRunner struct {
	runs         [][]string
	runErr       error
	updateOutput string
}

func (f *fakeRunner) Output(_ context.Context, name string, _ ...string) (string, error) {
	return "", errors.New("unexpected Output call: " + name)
}

func (f *fakeRunner) RunOutput(_ context.Context, name string, args ...string) (string, error) {
	if name != "env" || len(args) != 4 || args[0] != "LC_ALL=C" || args[1] != "LANGUAGE=C" ||
		args[2] != "apt-get" || args[3] != "update" {
		return "", errors.New("unexpected apt update command")
	}
	f.runs = append(f.runs, append([]string{name}, args...))
	return f.updateOutput, f.runErr
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	return f.runErr
}

func testInfo(version string) platform.Info {
	return platform.Info{ID: "ubuntu", VersionID: version, Arch: "amd64"}
}

func writeSource(t *testing.T, name, content string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	return path, filepath.Join(dir, "backups")
}

func newTestModule(t *testing.T, version, path, backupRoot string, runner module.Runner) *Module {
	t.Helper()
	mod, err := New(
		testInfo(version),
		"https://mirror.example.test/ubuntu",
		runner,
		Options{SourcePath: path, BackupRoot: backupRoot},
	)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return mod
}

func TestNewRejectsMirrorPathThatCannotBeVerified(t *testing.T) {
	_, err := New(
		testInfo("24.04"),
		"https://mirror.example.test/not-ubuntu",
		&fakeRunner{},
		Options{},
	)
	if err == nil || !strings.Contains(err.Error(), "/ubuntu") {
		t.Fatalf("New error = %v, want unsupported mirror path rejection", err)
	}

	for _, target := range []string{
		"https://mirror.example.test/ubuntu",
		"https://mirror.example.test/ubuntu-ports/",
	} {
		if _, err := New(testInfo("24.04"), target, &fakeRunner{}, Options{}); err != nil {
			t.Fatalf("New rejected valid Ubuntu mirror %q: %v", target, err)
		}
	}
}

func TestDeb822ChangesOnlyUbuntuStanzas(t *testing.T) {
	original := `Types: deb
URIs: http://archive.ubuntu.com/ubuntu/
Suites: noble noble-updates noble-backports
Components: main restricted universe multiverse
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg

Types: deb
URIs: http://security.ubuntu.com/ubuntu/
Suites: noble-security
Components: main restricted universe multiverse

Types: deb
URIs: https://third-party.example/repo/
Suites: noble
Components: main
`
	path, backups := writeSource(t, "ubuntu.sources", original)
	runner := &fakeRunner{}
	mod := newTestModule(t, "24.04", path, backups, runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if !change.Needed {
		t.Fatal("Needed = false, want true")
	}
	if !strings.Contains(change.Current, "archive.ubuntu.com") {
		t.Errorf("Current = %q, want old URI", change.Current)
	}
	if change.Fingerprint == "" {
		t.Fatal("Plan did not set a file fingerprint")
	}

	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "https://mirror.example.test/ubuntu/") != 2 {
		t.Errorf("Ubuntu URIs were not both replaced:\n%s", text)
	}
	if strings.Count(text, "Signed-By:") != 2 {
		t.Errorf("official stanzas must retain explicit Ubuntu key trust after rewrite:\n%s", text)
	}
	if !strings.Contains(text, "https://third-party.example/repo/") {
		t.Errorf("third-party stanza was changed:\n%s", text)
	}
	if len(runner.runs) != 1 || strings.Join(runner.runs[0], " ") != "env LC_ALL=C LANGUAGE=C apt-get update" {
		t.Errorf("commands = %v, want checked apt-get update", runner.runs)
	}
	if mod.LastBackup() == "" {
		t.Fatal("LastBackup is empty")
	}
	backup, err := os.ReadFile(mod.LastBackup())
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	if string(backup) != original {
		t.Error("backup does not contain the original source file")
	}

	if err := mod.Verify(context.Background()); err != nil {
		t.Fatalf("Verify returned error: %v", err)
	}
	second, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("second Plan returned error: %v", err)
	}
	if second.Needed {
		t.Fatal("second Plan still reports changes")
	}
}

func TestDeb822IgnoresDisabledUbuntuStanza(t *testing.T) {
	disabled := `Types: deb
URIs: http://security.ubuntu.com/ubuntu/
Suites: noble-security
Components: main
Enabled: no
`
	after, uris, managed, err := transform("ubuntu.sources", []byte(disabled), "https://mirror.example.test/ubuntu/", "noble")
	if err != nil {
		t.Fatalf("transform returned error: %v", err)
	}
	if managed != 0 || len(uris) != 0 {
		t.Fatalf("disabled stanza counted as active: managed=%d uris=%v", managed, uris)
	}
	if string(after) != disabled {
		t.Fatalf("disabled stanza was rewritten:\n%s", after)
	}

	active := `
Types: deb
URIs: http://archive.ubuntu.com/ubuntu/
Suites: noble
Components: main
Signed-By: /usr/share/keyrings/ubuntu-archive-keyring.gpg
`
	after, _, managed, err = transform(
		"ubuntu.sources",
		[]byte(disabled+active),
		"https://mirror.example.test/ubuntu/",
		"noble",
	)
	if err != nil {
		t.Fatalf("transform mixed stanzas returned error: %v", err)
	}
	if managed != 1 {
		t.Fatalf("managed = %d, want only the active stanza", managed)
	}
	text := string(after)
	if !strings.Contains(text, "URIs: http://security.ubuntu.com/ubuntu/") {
		t.Errorf("disabled security stanza was rewritten:\n%s", text)
	}
	if strings.Count(text, "URIs: https://mirror.example.test/ubuntu/") != 1 {
		t.Errorf("active stanza was not rewritten exactly once:\n%s", text)
	}
}

func TestSourcesListPreservesOptionsAndComments(t *testing.T) {
	original := `# Ubuntu official
deb [arch=amd64] http://archive.ubuntu.com/ubuntu/ jammy main restricted
deb-src http://archive.ubuntu.com/ubuntu/ jammy-updates main
deb https://third-party.example/repo/ jammy main
`
	path, backups := writeSource(t, "sources.list", original)
	runner := &fakeRunner{}
	mod := newTestModule(t, "22.04", path, backups, runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply returned error: %v", err)
	}

	data, _ := os.ReadFile(path)
	text := string(data)
	keyOption := "signed-by=" + ubuntuArchiveKeyring
	if !strings.Contains(text, "deb [arch=amd64 "+keyOption+"] https://mirror.example.test/ubuntu/ jammy main") {
		t.Errorf("options, trust, or suite were not preserved:\n%s", text)
	}
	if !strings.Contains(text, "deb-src ["+keyOption+"] https://mirror.example.test/ubuntu/ jammy-updates main") {
		t.Errorf("deb-src was not changed and pinned to the Ubuntu key:\n%s", text)
	}
	if !strings.Contains(text, "deb https://third-party.example/repo/ jammy main") {
		t.Errorf("third-party line was changed:\n%s", text)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatalf("Verify after unsigned-to-custom migration failed: %v", err)
	}
	second, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatalf("second Plan returned error: %v", err)
	}
	if second.Needed {
		t.Fatalf("second Plan still reports changes after trust pinning: %+v", second)
	}
}

func TestNoRecognizableUbuntuEntries(t *testing.T) {
	path, backups := writeSource(t, "sources.list", "deb https://third-party.example/repo/ noble main\n")
	mod := newTestModule(t, "24.04", path, backups, &fakeRunner{})
	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no recognizable Ubuntu source entries") {
		t.Fatalf("Plan error = %v, want no recognizable entries", err)
	}
}

func TestApplyRefusesFileChangedAfterPlan(t *testing.T) {
	original := "deb http://archive.ubuntu.com/ubuntu/ noble main\n"
	path, backups := writeSource(t, "sources.list", original)
	runner := &fakeRunner{}
	mod := newTestModule(t, "24.04", path, backups, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(original+"# manual edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err = mod.Apply(context.Background(), change)
	if err == nil || !strings.Contains(err.Error(), "changed after planning") {
		t.Fatalf("Apply error = %v, want drift refusal", err)
	}
	if len(runner.runs) != 0 {
		t.Fatalf("commands ran after drift: %v", runner.runs)
	}
}

func TestAptUpdateFailureRestoresSource(t *testing.T) {
	original := "deb http://archive.ubuntu.com/ubuntu/ noble main\n"
	path, backups := writeSource(t, "sources.list", original)
	sentinel := errors.New("network unavailable")
	runner := &fakeRunner{runErr: sentinel}
	mod := newTestModule(t, "24.04", path, backups, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	err = mod.Apply(context.Background(), change)
	if !errors.Is(err, sentinel) {
		t.Fatalf("Apply error = %v, want apt failure", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Errorf("source was not restored after apt update failure:\n%s", data)
	}
}

func TestAptUpdateZeroExitWithDownloadErrorsRestoresSource(t *testing.T) {
	original := "deb http://archive.ubuntu.com/ubuntu/ noble main\n"
	path, backups := writeSource(t, "sources.list", original)
	runner := &fakeRunner{
		updateOutput: "Err:1 http://127.0.0.1:9/ubuntu noble InRelease\n" +
			"W: Failed to fetch http://127.0.0.1:9/ubuntu/dists/noble/InRelease\n" +
			"W: Some index files failed to download. They have been ignored, or old ones used instead.\n",
	}
	mod := newTestModule(t, "24.04", path, backups, runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	err = mod.Apply(context.Background(), change)
	if err == nil || !strings.Contains(err.Error(), "failed package-index downloads") {
		t.Fatalf("Apply error = %v, want hidden APT download failure", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Errorf("source was not restored after hidden update failure:\n%s", data)
	}
}

func TestTrustClassifierRejectsLookalikeThirdPartyRepositories(t *testing.T) {
	components := []string{"main"}
	if trustedUbuntuSource(
		"https://download.docker.com/linux/ubuntu",
		"/etc/apt/keyrings/docker.asc",
		components,
	) {
		t.Fatal("Docker repository with /ubuntu path was trusted")
	}
	if trustedUbuntuSource(
		"https://ppa.launchpadcontent.net/someone/ppa/ubuntu/",
		"/etc/apt/keyrings/ppa.gpg",
		components,
	) {
		t.Fatal("PPA with /ubuntu path was trusted")
	}
	if !trustedUbuntuSource(
		"https://mirror.custom.example/ubuntu/",
		"/usr/share/keyrings/ubuntu-archive-keyring.gpg",
		components,
	) {
		t.Fatal("custom mirror using Ubuntu archive keyring was rejected")
	}
	if !trustedUbuntuSource("http://archive.ubuntu.com/ubuntu/", "", components) {
		t.Fatal("official Ubuntu host was rejected without Signed-By")
	}
	if trustedUbuntuSource("http://archive.ubuntu.com/ubuntu/", "", []string{"stable"}) {
		t.Fatal("repository with non-Ubuntu components was trusted")
	}
}

func TestPlanRedactsExistingURICredentials(t *testing.T) {
	original := "deb https://user:secret@archive.ubuntu.com/ubuntu/ noble main\n"
	path, backups := writeSource(t, "sources.list", original)
	mod := newTestModule(t, "24.04", path, backups, &fakeRunner{})
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(change.Current, "secret") || strings.Contains(change.Current, "user:") {
		t.Fatalf("Current leaked URI credentials: %q", change.Current)
	}
	if !strings.Contains(change.Current, "archive.ubuntu.com") {
		t.Fatalf("Current = %q, want redacted URI with host", change.Current)
	}
}

func TestInvalidMirrors(t *testing.T) {
	info := testInfo("24.04")
	for _, target := range []string{
		"",
		"ftp://mirror.example/ubuntu/",
		"https:///ubuntu/",
		"https://user:secret@mirror.example/ubuntu/",
		"https://mirror.example/ubuntu/?token=secret",
		"https://mirror.example/ubuntu/\n",
	} {
		if _, err := New(info, target, &fakeRunner{}, Options{}); err == nil {
			t.Errorf("New accepted invalid target %q", target)
		}
	}
}

func TestApplyRejectsWrongTarget(t *testing.T) {
	path, backups := writeSource(t, "sources.list", "deb http://archive.ubuntu.com/ubuntu/ noble main\n")
	mod := newTestModule(t, "24.04", path, backups, &fakeRunner{})
	err := mod.Apply(context.Background(), module.Change{Module: name, Target: "other", Needed: true})
	if err == nil {
		t.Fatal("Apply accepted wrong target")
	}
}
