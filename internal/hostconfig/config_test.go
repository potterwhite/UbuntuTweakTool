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

func TestSecretFieldsAreRejected(t *testing.T) {
	tests := []string{
		`{"samba_password":"secret"}`,
		`{"pro_token":"secret"}`,
		`{"happier_token":"secret"}`,
		`{"samba":{"password":"secret","shares":[]}}`,
		`{"happier":{"enabled":true,"api_token":"secret"}}`,
	}
	for _, content := range tests {
		if _, err := Load(writeConfig(t, content)); err == nil {
			t.Fatalf("Load accepted secret-bearing config: %s", content)
		}
	}
}

func TestPersonalMachineValuesLoad(t *testing.T) {
	path := writeConfig(t, `{
  "timezone":"Asia/Hong_Kong",
  "mounts":[{"uuid":"11111111-1111-1111-1111-111111111111","target":"/mnt/data","fstype":"ext4"}],
  "samba":{
    "shares":[{"name":"data","path":"/mnt/data","valid_users":["@sambashare"]}],
    "groups":[{"name":"sambashare","create":true}],
    "users":[{"name":"james","groups":["sambashare"]}],
    "directories":[{"path":"/mnt/data","group":"sambashare","mode":"2775"}]
  },
  "happier":{"enabled":false,"installer":"/opt/utt/install-happier.sh","skip_pair":true}
}`)
	config, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Mounts) != 1 || config.Samba == nil || len(config.Samba.Shares) != 1 || config.Happier == nil {
		t.Fatalf("personal values did not decode: %+v", config)
	}
}
