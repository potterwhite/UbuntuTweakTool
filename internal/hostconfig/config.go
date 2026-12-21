package hostconfig

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// Config contains machine-specific values. It deliberately has no disk UUIDs,
// Samba passwords, Pro tokens, or other personal secrets in the base profile.
type Config struct {
	Timezone  string `json:"timezone"`
	RTC       string `json:"rtc"`
	APTMirror string `json:"apt_mirror"`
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
