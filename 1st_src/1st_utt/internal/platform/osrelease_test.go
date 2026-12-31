package platform

import (
	"strings"
	"testing"
)

func TestParseOSRelease(t *testing.T) {
	input := `NAME="Ubuntu"
VERSION="24.04 LTS (Noble Numbat)"
ID=ubuntu
VERSION_ID="24.04"
PRETTY_NAME="Ubuntu 24.04 LTS"
# comment
`
	info, err := ParseOSRelease(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseOSRelease returned error: %v", err)
	}
	if info.ID != "ubuntu" {
		t.Errorf("ID = %q, want ubuntu", info.ID)
	}
	if info.VersionID != "24.04" {
		t.Errorf("VersionID = %q, want 24.04", info.VersionID)
	}
	if err := info.ValidateUbuntu(); err != nil {
		t.Errorf("ValidateUbuntu rejected Ubuntu: %v", err)
	}
}

func TestParseOSReleaseSingleQuotes(t *testing.T) {
	input := "ID='ubuntu'\nVERSION_ID='22.04'\n"
	info, err := ParseOSRelease(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ParseOSRelease returned error: %v", err)
	}
	if info.VersionID != "22.04" {
		t.Errorf("VersionID = %q, want 22.04", info.VersionID)
	}
}

func TestParseOSReleaseMissingVersion(t *testing.T) {
	_, err := ParseOSRelease(strings.NewReader("ID=ubuntu\n"))
	if err == nil || !strings.Contains(err.Error(), "VERSION_ID") {
		t.Fatalf("error = %v, want missing VERSION_ID error", err)
	}
}

func TestValidateUbuntuRejectsOtherDistro(t *testing.T) {
	info := Info{ID: "debian", VersionID: "12"}
	err := info.ValidateUbuntu()
	if err == nil || !strings.Contains(err.Error(), "only Ubuntu") {
		t.Fatalf("error = %v, want non-Ubuntu rejection", err)
	}
}

func TestReadOSReleaseMissingFile(t *testing.T) {
	_, err := ReadOSRelease("/path/that/does/not/exist/os-release")
	if err == nil {
		t.Fatal("ReadOSRelease succeeded for missing file")
	}
}

func TestParseOSReleaseInvalidDoubleQuotes(t *testing.T) {
	_, err := ParseOSRelease(strings.NewReader("ID=\"ubuntu\nVERSION_ID=24.04\n"))
	if err == nil {
		t.Fatal("ParseOSRelease accepted an unterminated quoted value")
	}
}
