package hostconfig

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Config contains machine-specific values. Secrets such as Samba passwords,
// Ubuntu Pro tokens, and Happier API credentials are deliberately not accepted
// here; they must be entered interactively at the proper system prompt.
type Config struct {
	// Profile is the profile chosen at init time. Commands reuse it when
	// --profile is omitted, so the user does not repeat long flags.
	Profile   string         `json:"profile,omitempty"`
	Timezone  string         `json:"timezone"`
	RTC       string         `json:"rtc"`
	APTMirror string         `json:"apt_mirror"`
	Desktop   DesktopConfig  `json:"desktop,omitempty"`
	Mounts    []MountConfig  `json:"mounts,omitempty"`
	Samba     *SambaConfig   `json:"samba,omitempty"`
	Happier   *HappierConfig `json:"happier,omitempty"`
}

type DesktopConfig struct {
	// FcitxEnvironment controls the managed /etc/profile.d fcitx5 file.
	// It defaults to true when omitted.
	FcitxEnvironment *bool `json:"fcitx_environment,omitempty"`
}

type MountConfig struct {
	UUID    string `json:"uuid"`
	Target  string `json:"target"`
	FSType  string `json:"fstype"`
	Options string `json:"options,omitempty"`
	Dump    *int   `json:"dump,omitempty"`
	Pass    *int   `json:"pass,omitempty"`
}

type SambaConfig struct {
	Shares         []SambaShareConfig     `json:"shares"`
	Groups         []SambaGroupConfig     `json:"groups,omitempty"`
	Users          []SambaUserConfig      `json:"users,omitempty"`
	Directories    []SambaDirectoryConfig `json:"directories,omitempty"`
	ManageFirewall bool                   `json:"manage_firewall,omitempty"`
}

type SambaShareConfig struct {
	Name          string   `json:"name"`
	Path          string   `json:"path"`
	Comment       string   `json:"comment,omitempty"`
	ReadOnly      *bool    `json:"read_only,omitempty"`
	Browseable    *bool    `json:"browseable,omitempty"`
	GuestOK       *bool    `json:"guest_ok,omitempty"`
	ValidUsers    []string `json:"valid_users,omitempty"`
	WriteList     []string `json:"write_list,omitempty"`
	CreateMask    string   `json:"create_mask,omitempty"`
	DirectoryMask string   `json:"directory_mask,omitempty"`
}

type SambaGroupConfig struct {
	Name   string `json:"name"`
	Create bool   `json:"create,omitempty"`
}

type SambaUserConfig struct {
	Name   string   `json:"name"`
	Groups []string `json:"groups,omitempty"`
}

type SambaDirectoryConfig struct {
	Path  string `json:"path"`
	Owner string `json:"owner,omitempty"`
	Group string `json:"group,omitempty"`
	Mode  string `json:"mode"`
}

type HappierConfig struct {
	Enabled       bool   `json:"enabled"`
	Installer     string `json:"installer"`
	User          string `json:"user,omitempty"`
	Mode          string `json:"mode,omitempty"`
	Profile       string `json:"profile,omitempty"`
	WithExtraCLIs bool   `json:"with_extra_clis,omitempty"`
	SkipPair      bool   `json:"skip_pair,omitempty"`
}

func Load(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open host config %s: %w", path, err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()

	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("parse host config %s: %w", path, err)
	}
	if err := ensureEOF(decoder); err != nil {
		return Config{}, fmt.Errorf("parse host config %s: %w", path, err)
	}

	return config, nil
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}
