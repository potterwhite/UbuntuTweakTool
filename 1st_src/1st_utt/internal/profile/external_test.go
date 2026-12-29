package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func writeExternal(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadExternalProfile(t *testing.T) {
	modules, err := LoadFile(writeExternal(t, `{
  "name":"caller",
  "modules":["base-packages","timezone"]
}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(modules) != 2 || modules[0] != "base-packages" || modules[1] != "timezone" {
		t.Fatalf("modules = %v", modules)
	}
}

func TestExternalProfileRejectsUnknownDuplicateAndEmpty(t *testing.T) {
	tests := []string{
		`{"modules":["not-a-module"]}`,
		`{"modules":["timezone","timezone"]}`,
		`{"modules":[]}`,
		`{"modules":["timezone"],"secret":"x"}`,
		`{"modules":["timezone"]} {"modules":["rtc"]}`,
	}
	for _, content := range tests {
		if _, err := LoadFile(writeExternal(t, content)); err == nil {
			t.Fatalf("LoadFile accepted invalid profile: %s", content)
		}
	}
}

func TestLooksLikeFile(t *testing.T) {
	if !LooksLikeFile("./profile.json") || !LooksLikeFile("/tmp/profile") || LooksLikeFile("base") {
		t.Fatal("LooksLikeFile classification is incorrect")
	}
}
