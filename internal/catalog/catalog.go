// Package catalog is the stable registry of UTT module names and user-facing
// metadata. It contains no execution logic.
package catalog

import "sort"

type Module struct {
	Name    string
	Summary string
	Target  string
	Manual  string
}

var all = []Module{
	{Name: "timezone", Summary: "set the system IANA timezone", Target: "IANA_ZONE", Manual: "timedatectl"},
	{Name: "rtc", Summary: "set the hardware RTC to local or UTC", Target: "local|utc", Manual: "timedatectl"},
	{Name: "apt-mirror", Summary: "rewrite trusted Ubuntu APT mirrors safely", Target: "https://mirror.example/ubuntu/", Manual: "apt-cache policy"},
	{Name: "apt-upgrade", Summary: "refresh indexes and apply non-removing upgrades", Manual: "apt list --upgradable"},
	{Name: "base-packages", Summary: "install the fixed Ubuntu base package set", Manual: "dpkg-query -W <package>"},
	{Name: "desktop-packages", Summary: "install desktop applications and fcitx5 packages", Manual: "dpkg-query -W <package>"},
	{Name: "fcitx5-environment", Summary: "manage /etc/profile.d fcitx5 environment", Manual: "log out/in, then test input method"},
	{Name: "grub-cmdline", Summary: "manage GRUB_CMDLINE_LINUX_DEFAULT", Target: "KERNEL_ARGS; --target= for empty", Manual: "reboot, then inspect /proc/cmdline"},
	{Name: "unattended-upgrades", Summary: "install or remove unattended-upgrades", Target: "install|remove", Manual: "systemctl status unattended-upgrades"},
	{Name: "fstab", Summary: "add/repair configured UUID mounts and mount them", Manual: "findmnt --mountpoint <target>"},
	{Name: "samba", Summary: "manage UTT's Samba share block, groups, directories, and service", Manual: "testparm -s; systemctl status smbd; smbpasswd"},
	{Name: "ubuntu-pro", Summary: "show manual Ubuntu Pro authorization guidance", Manual: "pro status"},
	{Name: "happier", Summary: "wrap the existing Happier installer for a non-root user", Manual: "happier auth status; send a test client message"},
}

func All() []Module {
	result := append([]Module(nil), all...)
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func IsKnown(name string) bool {
	for _, module := range all {
		if module.Name == name {
			return true
		}
	}
	return false
}

func Names() []string {
	modules := All()
	names := make([]string, 0, len(modules))
	for _, module := range modules {
		names = append(names, module.Name)
	}
	return names
}
