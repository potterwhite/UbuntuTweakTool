package hostconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadValidConfig(t *testing.T) {
	path := writeConfig(t, `{
  "timezone": "Asia/Hong_Kong",
  "rtc": "utc",
  "apt_mirror": "https://mirror.example/ubuntu/"
}`)
	config, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if config.Timezone != "Asia/Hong_Kong" || config.RTC != "utc" {
		t.Fatalf("unexpected config: %+v", config)
	}
}

func TestUnknownFieldIsRejected(t *testing.T) {
	path := writeConfig(t, `{"timezone":"UTC","secret":"unexpected"}`)
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted an unknown field")
	}
}

func TestMultipleJSONValuesAreRejected(t *testing.T) {
	path := writeConfig(t, `{"timezone":"UTC"} {"rtc":"utc"}`)
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted multiple JSON values")
	}
}
