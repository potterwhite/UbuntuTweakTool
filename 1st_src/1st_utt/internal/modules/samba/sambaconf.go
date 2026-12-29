package samba

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

const (
	beginMarker = "# BEGIN UTT SAMBA MANAGED SHARES"
	endMarker   = "# END UTT SAMBA MANAGED SHARES"
)

var (
	shareNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	principalPattern = regexp.MustCompile(`^@?[A-Za-z0-9._-]+$`)
	modePattern      = regexp.MustCompile(`^[0-7]{3,4}$`)
)

type shareSpec struct {
	name          string
	path          string
	comment       string
	readOnly      bool
	browseable    bool
	guestOK       bool
	validUsers    []string
	writeList     []string
	createMask    string
	directoryMask string
}

type directorySpec struct {
	path  string
	owner string
	group string
	mode  uint32
}

func validatePrincipal(value string) error {
	if !principalPattern.MatchString(value) {
		return fmt.Errorf("invalid Samba user/group %q; use local names and an optional @group prefix without spaces or backslashes", value)
	}
	return nil
}

func validateSambaPath(path string) error {
	for _, root := range []string{
		"/etc", "/usr", "/boot", "/proc", "/sys", "/dev", "/run", "/root",
		"/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32",
		"/var/lib", "/var/log", "/var/cache", "/var/spool", "/var/backups",
	} {
		if path == root || strings.HasPrefix(path, root+string(filepath.Separator)) {
			return fmt.Errorf("refusing to use sensitive system directory %s or its descendants", root)
		}
	}
	switch path {
	case "/home", "/mnt", "/media", "/srv":
		return fmt.Errorf("refusing to share or change the collective directory %s; choose a dedicated subdirectory", path)
	}
	for _, component := range strings.Split(path, string(filepath.Separator)) {
		switch component {
		case ".ssh", ".gnupg", ".aws":
			return fmt.Errorf("refusing to expose credential-related path %s", path)
		}
	}
	return nil
}

func validateShare(input hostconfig.SambaShareConfig) (shareSpec, error) {
	if !shareNamePattern.MatchString(input.Name) || len(input.Name) > 64 {
		return shareSpec{}, fmt.Errorf("invalid Samba share name %q", input.Name)
	}
	switch strings.ToLower(input.Name) {
	case "global", "homes", "printers", "print$":
		return shareSpec{}, fmt.Errorf("Samba share name [%s] is reserved", input.Name)
	}
	if input.Path == "" || strings.ContainsAny(input.Path, "\r\n\x00") {
		return shareSpec{}, fmt.Errorf("Samba share [%s] has an empty or control-character path", input.Name)
	}
	path := filepath.Clean(input.Path)
	if !filepath.IsAbs(path) || path == "/" {
		return shareSpec{}, fmt.Errorf("Samba share [%s] path must be an absolute non-root directory", input.Name)
	}
	if err := validateSambaPath(path); err != nil {
		return shareSpec{}, fmt.Errorf("Samba share [%s]: %w", input.Name, err)
	}
	if strings.ContainsAny(input.Comment, "\r\n\x00") {
		return shareSpec{}, fmt.Errorf("Samba share [%s] comment contains a newline", input.Name)
	}

	for _, list := range [][]string{input.ValidUsers, input.WriteList} {
		for _, principal := range list {
			if err := validatePrincipal(principal); err != nil {
				return shareSpec{}, err
			}
		}
	}
	for _, mask := range []string{input.CreateMask, input.DirectoryMask} {
		if mask != "" && !modePattern.MatchString(mask) {
			return shareSpec{}, fmt.Errorf("invalid Samba create/directory mask %q for [%s]; use octal like 0660 or 2770", mask, input.Name)
		}
	}

	readOnly := true
	if input.ReadOnly != nil {
		readOnly = *input.ReadOnly
	}
	browseable := true
	if input.Browseable != nil {
		browseable = *input.Browseable
	}
	guestOK := false
	if input.GuestOK != nil {
		guestOK = *input.GuestOK
	}

	return shareSpec{
		name:          input.Name,
		path:          path,
		comment:       strings.TrimSpace(input.Comment),
		readOnly:      readOnly,
		browseable:    browseable,
		guestOK:       guestOK,
		validUsers:    append([]string(nil), input.ValidUsers...),
		writeList:     append([]string(nil), input.WriteList...),
		createMask:    input.CreateMask,
		directoryMask: input.DirectoryMask,
	}, nil
}

func validateConfig(config *hostconfig.SambaConfig) ([]shareSpec, []directorySpec, error) {
	if config == nil {
		return nil, nil, nil
	}
	if len(config.Shares) == 0 {
		return nil, nil, fmt.Errorf("samba config is present but shares is empty; remove the samba object to disable the module")
	}

	shares := make([]shareSpec, 0, len(config.Shares))
	names := make(map[string]bool)
	paths := make(map[string]bool)
	for _, input := range config.Shares {
		share, err := validateShare(input)
		if err != nil {
			return nil, nil, err
		}
		key := strings.ToLower(share.name)
		if names[key] {
			return nil, nil, fmt.Errorf("duplicate Samba share [%s]", share.name)
		}
		if paths[share.path] {
			return nil, nil, fmt.Errorf("duplicate Samba share path %s", share.path)
		}
		names[key] = true
		paths[share.path] = true
		shares = append(shares, share)
	}

	directories := make([]directorySpec, 0, len(config.Directories))
	directoryPaths := make(map[string]bool)
	for _, input := range config.Directories {
		if input.Path == "" || strings.ContainsAny(input.Path, "\r\n\x00") {
			return nil, nil, fmt.Errorf("invalid Samba directory path %q", input.Path)
		}
		path := filepath.Clean(input.Path)
		if !filepath.IsAbs(path) || path == "/" {
			return nil, nil, fmt.Errorf("Samba directory %q must be an absolute non-root path", input.Path)
		}
		if err := validateSambaPath(path); err != nil {
			return nil, nil, fmt.Errorf("Samba directory %s: %w", path, err)
		}
		if directoryPaths[path] {
			return nil, nil, fmt.Errorf("duplicate Samba directory %s", path)
		}
		if !modePattern.MatchString(input.Mode) {
			return nil, nil, fmt.Errorf("Samba directory %s has invalid mode %q; use octal like 2775", path, input.Mode)
		}
		mode, err := strconv.ParseUint(input.Mode, 8, 32)
		if err != nil || mode > 0o7777 {
			return nil, nil, fmt.Errorf("Samba directory %s has invalid mode %q", path, input.Mode)
		}
		if input.Owner != "" {
			if err := validatePrincipal(strings.TrimPrefix(input.Owner, "@")); err != nil || strings.HasPrefix(input.Owner, "@") {
				return nil, nil, fmt.Errorf("invalid Samba directory owner %q", input.Owner)
			}
		}
		if input.Group != "" {
			if err := validatePrincipal(strings.TrimPrefix(input.Group, "@")); err != nil || strings.HasPrefix(input.Group, "@") {
				return nil, nil, fmt.Errorf("invalid Samba directory group %q", input.Group)
			}
		}
		directoryPaths[path] = true
		directories = append(directories, directorySpec{
			path:  path,
			owner: input.Owner,
			group: input.Group,
			mode:  uint32(mode),
		})
	}

	for _, share := range shares {
		found := false
		for _, directory := range directories {
			if directory.path == share.path {
				found = true
				break
			}
		}
		if !found {
			// An already-existing path is checked at plan time. A missing path
			// without a directory declaration is an error there.
			continue
		}
	}

	for _, group := range config.Groups {
		if err := validatePrincipal(group.Name); err != nil || strings.HasPrefix(group.Name, "@") {
			return nil, nil, fmt.Errorf("invalid Samba group name %q", group.Name)
		}
	}
	for _, user := range config.Users {
		if err := validatePrincipal(user.Name); err != nil || strings.HasPrefix(user.Name, "@") {
			return nil, nil, fmt.Errorf("invalid Samba user name %q", user.Name)
		}
		for _, group := range user.Groups {
			if err := validatePrincipal(group); err != nil || strings.HasPrefix(group, "@") {
				return nil, nil, fmt.Errorf("invalid supplementary group %q for Samba user %s", group, user.Name)
			}
		}
	}

	return shares, directories, nil
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func renderBlock(shares []shareSpec) string {
	var out strings.Builder
	out.WriteString(beginMarker + "\n")
	for _, share := range shares {
		fmt.Fprintf(&out, "[%s]\n", share.name)
		if share.comment != "" {
			fmt.Fprintf(&out, "   comment = %s\n", share.comment)
		}
		fmt.Fprintf(&out, "   path = %s\n", share.path)
		fmt.Fprintf(&out, "   browseable = %s\n", yesNo(share.browseable))
		fmt.Fprintf(&out, "   read only = %s\n", yesNo(share.readOnly))
		fmt.Fprintf(&out, "   guest ok = %s\n", yesNo(share.guestOK))
		if len(share.validUsers) > 0 {
			fmt.Fprintf(&out, "   valid users = %s\n", strings.Join(share.validUsers, " "))
		}
		if len(share.writeList) > 0 {
			fmt.Fprintf(&out, "   write list = %s\n", strings.Join(share.writeList, " "))
		}
		if share.createMask != "" {
			fmt.Fprintf(&out, "   create mask = %s\n", share.createMask)
		}
		if share.directoryMask != "" {
			fmt.Fprintf(&out, "   directory mask = %s\n", share.directoryMask)
		}
		out.WriteString("\n")
	}
	out.WriteString(endMarker + "\n")
	return out.String()
}

type managedConfig struct {
	prefix string
	suffix string
	block  string
}

func splitManagedConfig(data []byte) (managedConfig, error) {
	text := string(data)
	beginCount := strings.Count(text, beginMarker)
	endCount := strings.Count(text, endMarker)
	if beginCount != endCount || beginCount > 1 {
		return managedConfig{}, fmt.Errorf(
			"expected zero or one UTT Samba managed block, found %d begin and %d end markers; resolve %s manually",
			beginCount,
			endCount,
			defaultSMBConfPath,
		)
	}
	if beginCount == 0 {
		return managedConfig{prefix: text}, nil
	}
	begin := strings.Index(text, beginMarker)
	end := strings.Index(text, endMarker)
	if end < begin {
		return managedConfig{}, fmt.Errorf("UTT Samba end marker appears before its begin marker")
	}
	endLine := strings.Index(text[end:], "\n")
	if endLine < 0 {
		endLine = len(text) - end
	} else {
		endLine++
	}
	return managedConfig{
		prefix: text[:begin],
		suffix: text[end+endLine:],
		block:  text[begin : end+endLine],
	}, nil
}

func renderSMBConf(data []byte, shares []shareSpec) ([]byte, bool, error) {
	parts, err := splitManagedConfig(data)
	if err != nil {
		return nil, false, err
	}
	block := renderBlock(shares)
	if parts.block == block {
		return data, false, nil
	}

	prefix := parts.prefix
	if prefix != "" && !strings.HasSuffix(prefix, "\n") {
		prefix += "\n"
	}
	if prefix != "" && !strings.HasSuffix(prefix, "\n\n") {
		prefix += "\n"
	}
	suffix := parts.suffix
	if suffix != "" && !strings.HasPrefix(suffix, "\n") {
		suffix = "\n" + suffix
	}
	result := prefix + block
	if suffix != "" {
		result += suffix
	}
	return []byte(result), true, nil
}

func unmanagedShareConflicts(data []byte, shares []shareSpec) error {
	managed := false
	seen := make(map[string]bool)
	for lineNumber, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == beginMarker {
			managed = true
			continue
		}
		if trimmed == endMarker {
			managed = false
			continue
		}
		if managed || !strings.HasPrefix(trimmed, "[") || !strings.HasSuffix(trimmed, "]") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
		seen[strings.ToLower(name)] = true
		for _, share := range shares {
			if strings.EqualFold(name, share.name) {
				return fmt.Errorf(
					"Samba share [%s] already exists outside the UTT managed block at line %d; rename it or merge it manually",
					share.name,
					lineNumber+1,
				)
			}
		}
	}
	return nil
}
