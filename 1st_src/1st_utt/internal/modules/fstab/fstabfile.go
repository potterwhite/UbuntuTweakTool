package fstab

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/potterwhite/ubuntutweaktool/1st_src/1st_utt/internal/hostconfig"
)

var (
	standardUUIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	smallUUIDPattern    = regexp.MustCompile(`^[0-9a-fA-F]{8}$|^[0-9a-fA-F]{16}$`)
	fatUUIDPattern      = regexp.MustCompile(`^[0-9a-fA-F]{4}-[0-9a-fA-F]{4}$`)
	fsTypePattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

func validFilesystemUUID(uuid string) bool {
	return standardUUIDPattern.MatchString(uuid) ||
		smallUUIDPattern.MatchString(uuid) ||
		fatUUIDPattern.MatchString(uuid)
}

type mountSpec struct {
	uuid    string
	target  string
	fsType  string
	options string
	dump    int
	pass    int
}

func validateMount(input hostconfig.MountConfig) (mountSpec, error) {
	uuid := strings.TrimSpace(input.UUID)
	if !validFilesystemUUID(uuid) {
		return mountSpec{}, fmt.Errorf(
			"invalid filesystem UUID %q; use the UUID from blkid, without the UUID= prefix",
			input.UUID,
		)
	}

	if strings.ContainsAny(input.Target, " \t\r\n#\x00") {
		return mountSpec{}, fmt.Errorf("mountpoint for UUID %s contains whitespace, '#', or NUL; use a dedicated path without spaces", uuid)
	}
	target := filepath.Clean(input.Target)
	if !filepath.IsAbs(target) {
		return mountSpec{}, fmt.Errorf("mountpoint %q for UUID %s must be absolute", input.Target, uuid)
	}
	relative, err := filepath.Rel("/mnt", target)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		relative, err = filepath.Rel("/media", target)
	}
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return mountSpec{}, fmt.Errorf(
			"mountpoint %q for UUID %s must be a dedicated directory below /mnt or /media; refusing a system directory",
			input.Target,
			uuid,
		)
	}

	fsType := strings.TrimSpace(input.FSType)
	if !fsTypePattern.MatchString(fsType) {
		return mountSpec{}, fmt.Errorf("invalid fstype %q for UUID %s", input.FSType, uuid)
	}

	options := strings.TrimSpace(input.Options)
	if options == "" {
		options = "defaults,nofail"
	}
	if strings.ContainsAny(options, " \t\r\n#\x00") {
		return mountSpec{}, fmt.Errorf("mount options for UUID %s must be comma-separated without whitespace", uuid)
	}
	optionNames := make(map[string]bool)
	for _, option := range strings.Split(options, ",") {
		if option == "" {
			return mountSpec{}, fmt.Errorf("mount options for UUID %s contain an empty item", uuid)
		}
		name := strings.SplitN(option, "=", 2)[0]
		optionNames[name] = true
	}
	if !optionNames["nofail"] {
		return mountSpec{}, fmt.Errorf(
			"mount options for UUID %s must include nofail so an absent data disk cannot block boot",
			uuid,
		)
	}

	dump := 0
	if input.Dump != nil {
		dump = *input.Dump
	}
	if dump != 0 && dump != 1 {
		return mountSpec{}, fmt.Errorf("dump for UUID %s must be 0 or 1", uuid)
	}
	pass := 0
	if input.Pass != nil {
		pass = *input.Pass
	}
	if pass < 0 || pass > 2 {
		return mountSpec{}, fmt.Errorf("pass for UUID %s must be 0, 1, or 2", uuid)
	}

	return mountSpec{
		uuid:    uuid,
		target:  target,
		fsType:  fsType,
		options: options,
		dump:    dump,
		pass:    pass,
	}, nil
}

func validateMounts(inputs []hostconfig.MountConfig) ([]mountSpec, error) {
	mounts := make([]mountSpec, 0, len(inputs))
	byUUID := make(map[string]bool)
	byTarget := make(map[string]bool)
	for _, input := range inputs {
		mount, err := validateMount(input)
		if err != nil {
			return nil, err
		}
		foldUUID := strings.ToLower(mount.uuid)
		if byUUID[foldUUID] {
			return nil, fmt.Errorf("duplicate mount UUID %s in host config", mount.uuid)
		}
		if byTarget[mount.target] {
			return nil, fmt.Errorf("duplicate mountpoint %s in host config", mount.target)
		}
		byUUID[foldUUID] = true
		byTarget[mount.target] = true
		mounts = append(mounts, mount)
	}
	return mounts, nil
}

func (m mountSpec) optionsEqual(other string) bool {
	requested := strings.Split(m.options, ",")
	actual := strings.Split(other, ",")
	if len(requested) != len(actual) {
		return false
	}
	for index := range requested {
		if strings.TrimSpace(requested[index]) != strings.TrimSpace(actual[index]) {
			return false
		}
	}
	return true
}

func (m mountSpec) entryLine() string {
	return fmt.Sprintf(
		"UUID=%s\t%s\t%s\t%s\t%d\t%d",
		m.uuid,
		m.target,
		m.fsType,
		m.options,
		m.dump,
		m.pass,
	)
}

func (m mountSpec) beginMarker() string {
	return "# BEGIN UTT MOUNT UUID=" + m.uuid
}

func (m mountSpec) endMarker() string {
	return "# END UTT MOUNT UUID=" + m.uuid
}

type fstabEntry struct {
	source  string
	target  string
	fsType  string
	options string
	dump    int
	pass    int
	line    int
	managed string
}

type managedBlock struct {
	uuid      string
	begin     int
	end       int
	entryLine int
}

type fstabFile struct {
	lines   []string
	entries []fstabEntry
	blocks  map[string]*managedBlock
}

func parseFstab(data []byte) (*fstabFile, error) {
	text := string(data)
	lines := strings.Split(text, "\n")
	file := &fstabFile{
		lines:  lines,
		blocks: make(map[string]*managedBlock),
	}

	var active *managedBlock
	for index, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "# BEGIN UTT MOUNT UUID=") {
			if active != nil {
				return nil, fmt.Errorf("nested UTT mount marker at line %d", index+1)
			}
			uuid := strings.TrimPrefix(trimmed, "# BEGIN UTT MOUNT UUID=")
			if !validFilesystemUUID(uuid) {
				return nil, fmt.Errorf("invalid UTT mount UUID marker at line %d", index+1)
			}
			key := strings.ToLower(uuid)
			if file.blocks[key] != nil {
				return nil, fmt.Errorf("duplicate UTT mount block for UUID %s", uuid)
			}
			active = &managedBlock{uuid: uuid, begin: index, end: -1, entryLine: -1}
			file.blocks[key] = active
			continue
		}
		if strings.HasPrefix(trimmed, "# END UTT MOUNT UUID=") {
			uuid := strings.TrimPrefix(trimmed, "# END UTT MOUNT UUID=")
			if active == nil {
				return nil, fmt.Errorf("unexpected UTT mount end marker at line %d", index+1)
			}
			if !strings.EqualFold(active.uuid, uuid) {
				return nil, fmt.Errorf("UTT mount marker mismatch at lines %d and %d", active.begin+1, index+1)
			}
			active.end = index
			active = nil
			continue
		}

		content := raw
		if comment := strings.Index(content, "#"); comment >= 0 {
			content = content[:comment]
		}
		content = strings.TrimSpace(content)
		if content == "" {
			continue
		}
		fields := strings.Fields(content)
		if len(fields) < 3 || len(fields) > 6 {
			return nil, fmt.Errorf(
				"invalid fstab entry at line %d: expected 3 to 6 fields, got %d; refusing to rewrite an ambiguous file",
				index+1,
				len(fields),
			)
		}
		dump, pass := 0, 0
		var err error
		if len(fields) >= 5 {
			dump, err = strconv.Atoi(fields[4])
			if err != nil {
				return nil, fmt.Errorf("invalid dump field at fstab line %d", index+1)
			}
		}
		if len(fields) == 6 {
			pass, err = strconv.Atoi(fields[5])
			if err != nil {
				return nil, fmt.Errorf("invalid pass field at fstab line %d", index+1)
			}
		}
		options := "defaults"
		if len(fields) >= 4 {
			options = fields[3]
		}
		entry := fstabEntry{
			source:  fields[0],
			target:  filepath.Clean(fields[1]),
			fsType:  fields[2],
			options: options,
			dump:    dump,
			pass:    pass,
			line:    index,
		}
		if active != nil {
			if active.entryLine >= 0 {
				return nil, fmt.Errorf("multiple active entries inside UTT mount block at lines %d and %d", active.entryLine+1, index+1)
			}
			entryUUID, ok := uuidSource(entry.source)
			if !ok || !strings.EqualFold(entryUUID, active.uuid) {
				return nil, fmt.Errorf(
					"UTT mount block for UUID %s contains a different source at line %d; resolve the inconsistent block manually",
					active.uuid,
					index+1,
				)
			}
			active.entryLine = index
			entry.managed = active.uuid
		}
		file.entries = append(file.entries, entry)
	}
	if active != nil {
		return nil, fmt.Errorf("unterminated UTT mount block beginning at line %d", active.begin+1)
	}

	return file, nil
}

func uuidSource(source string) (string, bool) {
	if len(source) < len("UUID=") || !strings.EqualFold(source[:len("UUID=")], "UUID=") {
		return "", false
	}
	return source[len("UUID="):], true
}

func (f *fstabFile) entriesForUUID(uuid string) []fstabEntry {
	var matches []fstabEntry
	for _, entry := range f.entries {
		entryUUID, ok := uuidSource(entry.source)
		if ok && strings.EqualFold(entryUUID, uuid) {
			matches = append(matches, entry)
		}
	}
	return matches
}

func (f *fstabFile) entriesForTarget(target string) []fstabEntry {
	var matches []fstabEntry
	for _, entry := range f.entries {
		if entry.target == target {
			matches = append(matches, entry)
		}
	}
	return matches
}

func (m mountSpec) matches(entry fstabEntry) bool {
	return entry.target == m.target &&
		strings.EqualFold(entry.fsType, m.fsType) &&
		m.optionsEqual(entry.options) &&
		entry.dump == m.dump &&
		entry.pass == m.pass
}

func (f *fstabFile) render(mounts []mountSpec, updates map[string]bool, additions []mountSpec) []byte {
	skipUntil := -1
	output := make([]string, 0, len(f.lines)+4*len(additions))
	for index, line := range f.lines {
		if index <= skipUntil {
			continue
		}
		replaced := false
		for _, mount := range mounts {
			block := f.blocks[strings.ToLower(mount.uuid)]
			if block != nil && block.begin == index && updates[mount.uuid] {
				output = append(output, mount.beginMarker(), mount.entryLine(), mount.endMarker())
				skipUntil = block.end
				replaced = true
				break
			}
		}
		if !replaced {
			// strings.Split on a trailing newline produces one final empty line.
			if index == len(f.lines)-1 && line == "" {
				continue
			}
			output = append(output, line)
		}
	}
	if len(additions) > 0 && len(output) > 0 && strings.TrimSpace(output[len(output)-1]) != "" {
		output = append(output, "")
	}
	for _, mount := range additions {
		output = append(output, mount.beginMarker(), mount.entryLine(), mount.endMarker())
	}
	return []byte(strings.Join(output, "\n") + "\n")
}
