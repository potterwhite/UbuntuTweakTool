package fstab

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

const (
	testUUID       = "11111111-1111-1111-1111-111111111111"
	otherUUID      = "22222222-2222-2222-2222-222222222222"
	testMountpoint = "/mnt/utt-data"
)

type fakeRunner struct {
	mounted map[string]string
	options map[string]string
	runs    [][]string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	if name == "findmnt" {
		target := args[1]
		if uuid, ok := f.mounted[target]; ok {
			options := f.options[target]
			if options == "" {
				options = "rw,noatime"
			}
			return uuid + " " + options, nil
		}
		return "", errors.New("not mounted")
	}
	return "", nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	if name == "mount" && len(args) == 1 {
		if f.mounted == nil {
			f.mounted = make(map[string]string)
		}
		f.mounted[args[0]] = testUUID
	}
	return nil
}

func testConfig(uuid, target string) []hostconfig.MountConfig {
	return []hostconfig.MountConfig{{
		UUID:    uuid,
		Target:  target,
		FSType:  "ext4",
		Options: "defaults,noatime,nofail",
	}}
}

func newTestModule(t *testing.T, initial string, config []hostconfig.MountConfig, runner *fakeRunner) (*Module, string) {
	t.Helper()
	root := t.TempDir()
	diskDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(diskDir, testUUID), []byte("fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(diskDir, otherUUID), []byte("fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	fstabPath := filepath.Join(t.TempDir(), "fstab")
	if err := os.WriteFile(fstabPath, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	mod, err := New(config, runner, Options{
		FstabPath:     fstabPath,
		DiskByUUIDDir: diskDir,
		BackupRoot:    t.TempDir(),
		Root:          root,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return mod, fstabPath
}

func TestAddsOnlyMissingUUIDAndIsIdempotent(t *testing.T) {
	initial := "UUID=" + otherUUID + " /mnt/other ext4 defaults,nofail 0 2\n"
	runner := &fakeRunner{mounted: map[string]string{"/mnt/other": otherUUID}}
	mod, fstabPath := newTestModule(t, initial, testConfig(testUUID, testMountpoint), runner)

	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed || len(change.Pending) == 0 {
		t.Fatalf("Plan did not request missing mount: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	data, _ := os.ReadFile(fstabPath)
	text := string(data)
	if !strings.Contains(text, "UUID="+otherUUID+" /mnt/other") {
		t.Error("Apply removed an unrelated fstab entry")
	}
	if strings.Count(text, "BEGIN UTT MOUNT UUID=") != 1 {
		t.Fatalf("managed block count wrong:\n%s", text)
	}
	if mod.LastBackup() == "" {
		t.Error("Apply did not report a backup")
	}

	second, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second.Needed {
		t.Fatalf("second Plan still needs changes: %+v", second)
	}
}

func TestUnmanagedDriftIsRefused(t *testing.T) {
	initial := "UUID=" + testUUID + " /mnt/wrong-target ext4 defaults,nofail 0 2\n"
	runner := &fakeRunner{}
	mod, _ := newTestModule(t, initial, testConfig(testUUID, testMountpoint), runner)
	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not UTT-managed") {
		t.Fatalf("Plan error = %v, want unmanaged drift refusal", err)
	}
}

func TestSameTargetDifferentUUIDIsRefused(t *testing.T) {
	initial := "UUID=" + otherUUID + " " + testMountpoint + " ext4 defaults,nofail 0 2\n"
	runner := &fakeRunner{}
	mod, _ := newTestModule(t, initial, testConfig(testUUID, testMountpoint), runner)
	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "already used by fstab source") {
		t.Fatalf("Plan error = %v, want target conflict", err)
	}
}

func TestManagedEntryIsUpdatedWithoutDuplication(t *testing.T) {
	initial := "# BEGIN UTT MOUNT UUID=" + testUUID + "\n" +
		"UUID=" + testUUID + " " + testMountpoint + " ext4 defaults,nofail 0 2\n" +
		"# END UTT MOUNT UUID=" + testUUID + "\n"
	runner := &fakeRunner{}
	mod, fstabPath := newTestModule(t, initial, testConfig(testUUID, testMountpoint), runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed {
		t.Fatal("Plan did not detect managed option drift")
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(fstabPath)
	if strings.Count(string(data), "BEGIN UTT MOUNT") != 1 {
		t.Fatalf("update duplicated block:\n%s", data)
	}
	if !strings.Contains(string(data), "defaults,noatime,nofail") {
		t.Fatalf("new options missing:\n%s", data)
	}
}

func TestFileChangedAfterPlanningIsRefused(t *testing.T) {
	runner := &fakeRunner{}
	mod, fstabPath := newTestModule(t, "", testConfig(testUUID, testMountpoint), runner)
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fstabPath, []byte("# human edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mod.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "changed after planning") {
		t.Fatalf("Apply error = %v, want fingerprint refusal", err)
	}
}

func TestMissingDeviceStopsBeforeChange(t *testing.T) {
	runner := &fakeRunner{}
	mod, _ := newTestModule(t, "", testConfig("33333333-3333-3333-3333-333333333333", testMountpoint), runner)
	_, err := mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "is not present") {
		t.Fatalf("Plan error = %v, want missing device stop", err)
	}
}

func TestValidateMountRejectsUnsafeValues(t *testing.T) {
	valid := testConfig(testUUID, testMountpoint)[0]
	tests := []struct {
		name   string
		mutate func(*hostconfig.MountConfig)
	}{
		{"bad uuid", func(m *hostconfig.MountConfig) { m.UUID = "not-a-uuid" }},
		{"system target", func(m *hostconfig.MountConfig) { m.Target = "/etc" }},
		{"relative target", func(m *hostconfig.MountConfig) { m.Target = "mnt/data" }},
		{"missing nofail", func(m *hostconfig.MountConfig) { m.Options = "defaults,noatime" }},
		{"whitespace options", func(m *hostconfig.MountConfig) { m.Options = "defaults,nofail,bad option" }},
		{"bad fstype", func(m *hostconfig.MountConfig) { m.FSType = "ext4\nnonsense" }},
		{"target whitespace", func(m *hostconfig.MountConfig) { m.Target = "/mnt/my data" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := valid
			test.mutate(&input)
			if _, err := validateMount(input); err == nil {
				t.Fatal("validateMount accepted unsafe input")
			}
		})
	}
}

func TestFATUUIDAndOptionOrder(t *testing.T) {
	input := testConfig("1234-ABCD", testMountpoint)[0]
	mount, err := validateMount(input)
	if err != nil {
		t.Fatalf("FAT UUID rejected: %v", err)
	}
	if !mount.optionsEqual("defaults,noatime,nofail") {
		t.Fatal("identical ordered options were not equal")
	}
	if mount.optionsEqual("noatime,defaults,nofail") {
		t.Fatal("different option order was treated as equal")
	}
}

func TestFstabAcceptsShortEntryAndMatchesLowercaseUUID(t *testing.T) {
	data := []byte("uuid=" + testUUID + " " + testMountpoint + " ext4\n")
	file, err := parseFstab(data)
	if err != nil {
		t.Fatalf("short valid fstab entry rejected: %v", err)
	}
	matches := file.entriesForUUID(testUUID)
	if len(matches) != 1 || matches[0].options != "defaults" || matches[0].dump != 0 || matches[0].pass != 0 {
		t.Fatalf("unexpected matches: %+v", matches)
	}
}

func TestInconsistentManagedBlockIsRefused(t *testing.T) {
	data := []byte("# BEGIN UTT MOUNT UUID=" + testUUID + "\n" +
		"UUID=" + otherUUID + " " + testMountpoint + " ext4 defaults,nofail 0 0\n" +
		"# END UTT MOUNT UUID=" + testUUID + "\n")
	if _, err := parseFstab(data); err == nil || !strings.Contains(err.Error(), "different source") {
		t.Fatalf("parse error = %v, want inconsistent block refusal", err)
	}
}

func TestSymlinkedParentMountpointIsRefused(t *testing.T) {
	runner := &fakeRunner{}
	mod, _ := newTestModule(t, "", testConfig(testUUID, "/mnt/link/data"), runner)
	root := mod.root
	if err := os.MkdirAll(filepath.Join(root, "mnt"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "mnt", "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := mod.Plan(context.Background()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Plan error = %v, want parent symlink refusal", err)
	}
}

func TestActiveOptionDriftStaysPendingUntilRemount(t *testing.T) {
	initial := "# BEGIN UTT MOUNT UUID=" + testUUID + "\n" +
		"UUID=" + testUUID + " " + testMountpoint + " ext4 defaults,noatime,nofail 0 0\n" +
		"# END UTT MOUNT UUID=" + testUUID + "\n"
	runner := &fakeRunner{
		mounted: map[string]string{testMountpoint: testUUID},
		options: map[string]string{testMountpoint: "rw,relatime"},
	}
	mod, _ := newTestModule(t, initial, testConfig(testUUID, testMountpoint), runner)
	if err := os.MkdirAll(mod.hostPath(testMountpoint), 0o755); err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed || !strings.Contains(strings.Join(change.Pending, ";"), "remount") {
		t.Fatalf("Plan did not report active option drift: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err == nil || !strings.Contains(err.Error(), "active mount options") {
		t.Fatalf("Apply error = %v, want explicit remount requirement", err)
	}
	if err := mod.Verify(context.Background()); err == nil || !strings.Contains(err.Error(), "active option") {
		t.Fatalf("Verify error = %v, want active option failure", err)
	}
	runner.options[testMountpoint] = "rw,noatime"
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatalf("Verify after runtime correction: %v", err)
	}
	again, err := mod.Plan(context.Background())
	if err != nil || again.Needed {
		t.Fatalf("Plan after runtime correction = %+v, %v", again, err)
	}
}
