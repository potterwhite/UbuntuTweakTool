package samba

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

type fakeRunner struct {
	runs        [][]string
	dpkgOutput  string
	installConf string
}

func (f *fakeRunner) Output(_ context.Context, name string, args ...string) (string, error) {
	switch name {
	case "dpkg-query":
		if f.dpkgOutput != "" {
			return f.dpkgOutput, nil
		}
		return "samba\tinstalled\n", nil
	case "getent":
		return "group:x:1000:\n", nil
	case "id":
		return "user group\n", nil
	case "systemctl":
		if len(args) >= 2 && args[0] == "is-enabled" {
			return "enabled\n", nil
		}
		if len(args) >= 2 && args[0] == "is-active" {
			return "active\n", nil
		}
	case "ufw":
		return "### tuple ### allow tcp 445\n", nil
	case "testparm":
		return "Loaded services file OK.\n", nil
	}
	return "", nil
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	f.runs = append(f.runs, append([]string{name}, args...))
	if name == "env" && f.installConf != "" {
		if err := os.WriteFile(f.installConf, []byte("[global]\n   workgroup = WORKGROUP\n"), 0o644); err != nil {
			return err
		}
		f.dpkgOutput = "samba\tinstalled\n"
	}
	return nil
}

func boolPtr(value bool) *bool { return &value }

func testSambaConfig(sharePath string) *hostconfig.SambaConfig {
	return &hostconfig.SambaConfig{
		Shares: []hostconfig.SambaShareConfig{{
			Name:       "data",
			Path:       sharePath,
			Comment:    "test share",
			ReadOnly:   boolPtr(false),
			ValidUsers: []string{"@sambashare"},
			WriteList:  []string{"@sambashare"},
		}},
	}
}

func TestManagedBlockRenderIsIdempotentAndPreservesOtherConfig(t *testing.T) {
	config := testSambaConfig("/srv/data")
	shares, _, err := validateConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	initial := "[global]\n   workgroup = WORKGROUP\n\n[printers]\n   path = /var/spool/samba\n"
	first, changed, err := renderSMBConf([]byte(initial), shares)
	if err != nil || !changed {
		t.Fatalf("first render changed=%t err=%v", changed, err)
	}
	if !strings.Contains(string(first), "workgroup = WORKGROUP") || !strings.Contains(string(first), "[printers]") {
		t.Fatalf("render removed unrelated config:\n%s", first)
	}
	second, changed, err := renderSMBConf(first, shares)
	if err != nil {
		t.Fatal(err)
	}
	if changed || string(second) != string(first) {
		t.Fatal("second render was not byte-for-byte idempotent")
	}
	if strings.Count(string(first), beginMarker) != 1 {
		t.Fatalf("managed marker count wrong:\n%s", first)
	}
}

func TestUnmanagedDuplicateShareIsRefused(t *testing.T) {
	config := testSambaConfig("/srv/data")
	shares, _, _ := validateConfig(config)
	err := unmanagedShareConflicts([]byte("[global]\nworkgroup=X\n[data]\npath=/srv/other\n"), shares)
	if err == nil || !strings.Contains(err.Error(), "already exists outside") {
		t.Fatalf("error = %v, want duplicate refusal", err)
	}
}

func TestValidateSambaRejectsUnsafeValues(t *testing.T) {
	valid := testSambaConfig("/srv/data")
	tests := []struct {
		name   string
		mutate func(*hostconfig.SambaConfig)
	}{
		{"reserved name", func(c *hostconfig.SambaConfig) { c.Shares[0].Name = "global" }},
		{"sensitive path", func(c *hostconfig.SambaConfig) { c.Shares[0].Path = "/etc" }},
		{"sensitive descendant", func(c *hostconfig.SambaConfig) { c.Shares[0].Path = "/root/.ssh" }},
		{"sensitive directory declaration", func(c *hostconfig.SambaConfig) {
			c.Directories = []hostconfig.SambaDirectoryConfig{{Path: "/etc/samba", Mode: "0755"}}
		}},
		{"newline comment", func(c *hostconfig.SambaConfig) { c.Shares[0].Comment = "x\n[global]" }},
		{"unsafe principal", func(c *hostconfig.SambaConfig) { c.Shares[0].ValidUsers = []string{"bad user"} }},
		{"bad mask", func(c *hostconfig.SambaConfig) { c.Shares[0].CreateMask = "9999" }},
		{"no shares", func(c *hostconfig.SambaConfig) { c.Shares = nil }},
		{"bad directory mode", func(c *hostconfig.SambaConfig) {
			c.Directories = []hostconfig.SambaDirectoryConfig{{Path: "/srv/data", Mode: "7778"}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := *valid
			input.Shares = append([]hostconfig.SambaShareConfig(nil), valid.Shares...)
			test.mutate(&input)
			if _, _, err := validateConfig(&input); err == nil {
				t.Fatal("validateConfig accepted unsafe input")
			}
		})
	}
}

func TestPlanApplyVerifyLifecycle(t *testing.T) {
	sharePath := t.TempDir()
	confPath := filepath.Join(t.TempDir(), "smb.conf")
	if err := os.WriteFile(confPath, []byte("[global]\n   workgroup = WORKGROUP\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	mod, err := New(testSambaConfig(sharePath), runner, Options{
		SMBConfPath: confPath,
		BackupRoot:  t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !change.Needed {
		t.Fatalf("initial Plan did not request config write: %+v", change)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if mod.LastBackup() == "" {
		t.Error("Apply did not report smb.conf backup")
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatalf("Verify after Apply: %v", err)
	}
	second, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second.Needed {
		t.Fatalf("second Plan still needs changes: %+v", second)
	}
}

func TestFirstPackageInstallCanBackUpDistributedSmbdConf(t *testing.T) {
	sharePath := t.TempDir()
	confPath := filepath.Join(t.TempDir(), "smb.conf")
	runner := &fakeRunner{
		dpkgOutput:  "samba\tconfig-files\n",
		installConf: confPath,
	}
	mod, err := New(testSambaConfig(sharePath), runner, Options{
		SMBConfPath: confPath,
		BackupRoot:  t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatalf("first package install Apply: %v", err)
	}
	if mod.LastBackup() == "" {
		t.Fatal("distribution smb.conf created during package install was not backed up")
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestMissingShareDirectoryRequiresDeclaration(t *testing.T) {
	config := testSambaConfig(filepath.Join(t.TempDir(), "missing"))
	mod, err := New(config, &fakeRunner{}, Options{SMBConfPath: filepath.Join(t.TempDir(), "smb.conf")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = mod.Plan(context.Background())
	if err == nil || !strings.Contains(err.Error(), "has no samba.directories entry") {
		t.Fatalf("Plan error = %v, want missing directory declaration", err)
	}
}

func TestDisabledModuleIsNoop(t *testing.T) {
	mod, err := New(nil, &fakeRunner{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	change, err := mod.Plan(context.Background())
	if err != nil || change.Needed {
		t.Fatalf("disabled Plan = %+v, %v", change, err)
	}
	if err := mod.Apply(context.Background(), change); err != nil {
		t.Fatal(err)
	}
	if err := mod.Verify(context.Background()); err != nil {
		t.Fatal(err)
	}
}
