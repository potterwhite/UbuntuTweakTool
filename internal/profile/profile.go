package profile

import (
	"fmt"
	"sort"
	"strings"
)

var definitions = map[string][]string{
	"base": {
		"apt-mirror",
		"apt-upgrade",
		"base-packages",
		"timezone",
		"rtc",
	},
}

func Modules(name string) ([]string, error) {
	modules, ok := definitions[name]
	if !ok {
		names := make([]string, 0, len(definitions))
		for profileName := range definitions {
			names = append(names, profileName)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("unknown profile %q; available profiles: %s", name, strings.Join(names, ", "))
	}

	return append([]string(nil), modules...), nil
}
