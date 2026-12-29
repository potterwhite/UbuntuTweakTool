package profile

import (
	"fmt"
	"sort"
	"strings"
)

var baseModules = []string{
	"apt-mirror",
	"apt-upgrade",
	"base-packages",
	"timezone",
	"rtc",
}

var desktopModules = []string{
	"desktop-packages",
	"fcitx5-environment",
}

var personalModules = []string{
	"fstab",
	"samba",
	"ubuntu-pro",
	"happier",
}

var definitions = map[string][]string{
	"base":             clone(baseModules),
	"desktop":          append(clone(baseModules), desktopModules...),
	"personal":         append(clone(baseModules), personalModules...),
	"personal-desktop": append(append(clone(baseModules), desktopModules...), personalModules...),
}

func Names() []string {
	names := make([]string, 0, len(definitions))
	for name := range definitions {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func Modules(name string) ([]string, error) {
	modules, ok := definitions[name]
	if !ok {
		return nil, fmt.Errorf("unknown profile %q; available profiles: %s", name, strings.Join(Names(), ", "))
	}
	return clone(modules), nil
}

func clone(input []string) []string {
	return append([]string(nil), input...)
}
