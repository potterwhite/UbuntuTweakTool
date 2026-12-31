package profile

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/catalog"
)

type externalFile struct {
	Name    string   `json:"name,omitempty"`
	Modules []string `json:"modules"`
}

// LoadFile loads an external task profile. It intentionally supports only a
// name and a module list; machine-specific values stay in the host config.
func LoadFile(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open external profile %s: %w", path, err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var external externalFile
	if err := decoder.Decode(&external); err != nil {
		return nil, fmt.Errorf("parse external profile %s: %w", path, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("parse external profile %s: multiple JSON values are not allowed", path)
		}
		return nil, fmt.Errorf("parse external profile %s: %w", path, err)
	}
	if len(external.Modules) == 0 {
		return nil, fmt.Errorf("external profile %s must contain at least one module", path)
	}

	seen := make(map[string]bool)
	for _, moduleName := range external.Modules {
		if !catalog.IsKnown(moduleName) {
			return nil, fmt.Errorf("external profile %s contains unknown module %q; known modules: %s", path, moduleName, strings.Join(catalog.Names(), ", "))
		}
		if seen[moduleName] {
			return nil, fmt.Errorf("external profile %s contains duplicate module %q", path, moduleName)
		}
		seen[moduleName] = true
	}
	return append([]string(nil), external.Modules...), nil
}

func LooksLikeFile(value string) bool {
	return strings.ContainsAny(value, `/\`) || strings.HasSuffix(strings.ToLower(value), ".json")
}
