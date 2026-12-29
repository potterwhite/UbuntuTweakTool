# UbuntuTweakTool

UTT is a modular Ubuntu host configuration and recovery engine written in Go. It plans changes before execution, uses argument arrays instead of shell string concatenation, skips work that already matches the requested state, and verifies each module after apply.

> **Validation status:** the base profile and optional GRUB/unattended-upgrades flows passed concentrated testing on a disposable Ubuntu 24.04 amd64 cloud-image VM. On 2026-12-22 the same disposable-VM approach also validated CLI exit codes, base isolation, fstab add/idempotence/conflict/reboot persistence, and Samba service/directory/config/authentication. Desktop/fcitx5 and the full Happier install/OAuth flow still need separate environment runs. Ubuntu 22.04, physical Server/Desktop, arm64, and complex third-party APT layouts remain unvalidated. The legacy Bash script remains under `1st_src/2nd_bash/` only as a migration reference.

## Documentation

1. New user or non-code walkthrough: [`2nd_docs/1st_START-HERE.md`](1st_START-HERE.md)
2. First commands: [`2nd_docs/2nd_TRY-IT.md`](2nd_TRY-IT.md)
3. Manual VM acceptance: [`2nd_docs/3rd_MANUAL-ACCEPTANCE.md`](3rd_MANUAL-ACCEPTANCE.md)
4. Where the old Bash/Python tools went: [`2nd_docs/5th_REPOSITORY-MAP.md`](5th_REPOSITORY-MAP.md)
5. Legacy UbuntuTweakTool feature migration: [`2nd_docs/6th_LEGACY-MIGRATION.md`](6th_LEGACY-MIGRATION.md)
6. Recovery and backup boundaries: [`2nd_docs/7th_RECOVERY.md`](7th_RECOVERY.md)

## Build and test

```bash
/usr/local/go/bin/go test -count=1 ./...
/usr/local/go/bin/go vet ./...
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

The implementation uses only the Go standard library. If `go` is already on `PATH`, the explicit `/usr/local/go/bin/` prefix is unnecessary.

## Command meaning

```bash
./utt init
./utt list
./utt info
./utt version
./utt plan   MODULE [--target VALUE] [--config HOST.json]
./utt apply  MODULE [--target VALUE] [--config HOST.json] [--yes]
./utt verify MODULE [--target VALUE] [--config HOST.json]
```

1. `init` asks a few questions with detected/safe defaults and writes a host JSON config; it never applies changes or asks for secrets.
2. `list` without `--profile` lists built-in profiles and modules; it does not claim live system state.
3. `list --profile NAME --config HOST.json` plans that profile and prints one concise status line per module.
4. `plan` performs read-only probing and prints current state, target, pending work, and human guidance. A plan containing changes is still a successful command.
5. `apply` plans the whole selection first, shows the changes, asks once unless `--yes` is set, applies only needed modules, and verifies each one.
6. `verify` never modifies the system; it checks the requested state again.
7. `info` prints OS, architecture, and role evidence.

Exit codes:

| Code | Meaning |
|---|---|
| `0` | Command completed; for `plan`, this includes a successful plan with pending changes |
| `1` | Planning probe, apply, verification, or runtime failure; inspect the `plan/apply/verify <module>` context |
| `2` | Invalid command syntax, unknown module/profile, unreadable/invalid host config, or invalid external profile |

There is not yet a stable machine-readable JSON output contract. External callers should first check `utt version`, then use `plan`, `apply --yes`, and `verify` with these exit codes. Do not parse human-oriented output as a stable API.

## Profiles

| Profile | Modules |
|---|---|
| `base` | `apt-mirror → apt-upgrade → base-packages → timezone → rtc` |
| `desktop` | `base` plus `desktop-packages → fcitx5-environment` |
| `personal` | `base` plus `fstab → samba → ubuntu-pro → happier` |
| `personal-desktop` | `desktop` plus the personal modules |

Profile isolation rules:

1. `base` never touches personal mounts, Samba, Ubuntu Pro, Happier, GRUB, or unattended-upgrades.
2. `desktop` never runs fstab, Samba, Ubuntu Pro, or Happier.
3. `personal` does not install desktop packages.
4. `personal-desktop` is the explicit combination of both.
5. An absent `samba` or `happier` object disables those modules; empty `mounts` makes `fstab` a no-op.
6. `ubuntu-pro` is manual-only and never attaches an account by itself.

Create a config without writing JSON:

```bash
./utt init
```

Press Enter to accept each bracketed default. For non-interactive setup, use `./utt init --defaults`, or pass `--profile`, `--timezone`, `--rtc`, and `--mirror` explicitly. The default output is `host.json`; use `--output` to choose another path. Existing files are not replaced unless `--force` is set.

Then run the commands printed by `init`, or:

```bash
./utt plan --profile base --config ./host.json
sudo ./utt apply --profile base --config ./host.json --yes
./utt verify --profile base --config ./host.json
```

The generated config leaves personal disks, Samba, and Happier unconfigured; no personal values are guessed. The fuller personal example is `3rd_configs/1st_examples/host.personal.example.json`. JSON decoding uses `DisallowUnknownFields`, so misspelled settings and explicit password/token fields are rejected.

## External task profiles

An external profile contains only a name and a module list. Machine values remain in the host JSON:

```json
{
  "name": "my-server",
  "modules": ["base-packages", "timezone", "rtc"]
}
```

Run it by passing a path containing `/`, `\`, or ending in `.json`:

```bash
./utt plan --profile ./my-profile.json --config ./host.json
sudo ./utt apply --profile ./my-profile.json --config ./host.json --yes
./utt verify --profile ./my-profile.json --config ./host.json
```

Unknown modules, duplicate module names, empty lists, and unknown JSON fields stop before apply. `grub-cmdline` and `unattended-upgrades` must be run directly with an explicit `--target`; profiles cannot infer an empty GRUB target or an unattended-upgrades action. This lets another tool select only the capabilities it needs without inheriting UTT's personal profile.

## Module notes

### APT and base packages

Mirror URLs must end in `/ubuntu` or `/ubuntu-ports`. An existing custom mirror without an explicit Ubuntu archive `signed-by` declaration is not adopted automatically. A URL path alone is never treated as proof of trust.

`apt-upgrade` refreshes stale indexes, replans after `apt-mirror`, and stops for held-back/not-upgraded packages. UTT never runs `full-upgrade` or automatic package removals. APT update output is checked for failed downloads even when `apt-get update` exits zero.

### Desktop

`desktop-packages` and `fcitx5-environment` require an installed Ubuntu desktop meta package. They do not use `$DISPLAY`, so an SSH session on a desktop does not cause a false “headless” decision.

The package list includes VLC, screenfetch, fcitx5 Chinese/GTK/Qt components, GNOME tweaks, dconf editor, Chromium, and the release-specific FUSE package. External zhwiki dictionaries and the Catppuccin theme are not downloaded automatically; see `2nd_docs/6th_LEGACY-MIGRATION.md`.

`desktop.fcitx_environment: false` disables the managed `/etc/profile.d/utt-fcitx5.sh` file. Log out and back in after enabling it.

### GRUB and unattended-upgrades

Both are optional and outside `base`:

```bash
./utt plan grub-cmdline --target 'quiet splash'
sudo ./utt apply grub-cmdline --target 'quiet splash' --yes
./utt verify grub-cmdline --target 'quiet splash'
```

Use `--target=` for an empty kernel command line. Active drop-ins that reference either GRUB command-line variable cause a stop. A reboot is required before checking `/proc/cmdline`.

```bash
./utt plan unattended-upgrades --target remove
./utt plan unattended-upgrades --target install
```

### fstab / personal disks

Each mount needs the filesystem UUID, a dedicated target below `/mnt` or `/media`, fstype, and options containing `nofail`. UTT checks that the UUID currently exists, refuses duplicate/conflicting targets, creates missing mountpoint directories, and mounts only the configured target—not `mount -a`.

1. An identical unmanaged fstab entry is accepted.
2. A differing unmanaged entry stops for manual merge.
3. UTT-created blocks can be repaired without duplicating entries.
4. Removing a mount from JSON does not delete its old fstab block; removal remains a manual operation.
5. UTT never formats a disk, changes a UUID, automatically remounts an active filesystem, or unmounts a filesystem.
6. If active mount options differ from the requested options, apply/verify report that a manual remount or reboot is still required. UTT checks common VFS/filesystem options visible through `findmnt`; userspace-only options such as `nofail` are not treated as active kernel options.
7. Mountpoint paths must be dedicated whitespace-free directories below `/mnt` or `/media`, and existing parent symlinks are refused.

### Samba

The Samba module installs the server, ensures configured groups and existing local-user supplementary memberships, creates/corrects only the declared share directories, writes one UTT-managed smb.conf block, runs `testparm`, and restarts `smbd`.

1. A share path that is missing requires a matching `samba.directories` declaration with owner/group/mode.
2. UTT does not create login users or choose their shells/home directories.
3. For each configured Samba user, set the password interactively:

```bash
sudo smbpasswd -a YOUR_USER
sudo smbpasswd -e YOUR_USER
```

4. `manage_firewall: true` adds the Samba UFW application rule, but UTT never runs `ufw enable`.
5. Existing unmanaged share names that collide with configured shares cause a stop.
6. Sensitive system paths and their descendants (for example `/etc`, `/root/.ssh`, `/var/lib`, and credential-related dot directories) cannot be used as share or managed-directory declarations; `/mnt`, `/media`, `/srv`, and `/home` themselves must not be chowned as share roots.

### Ubuntu Pro

`ubuntu-pro` is a manual gate. UTT prints `pro status` guidance and never accepts a token on the command line or in JSON. Run `sudo pro attach` yourself when attachment is intended.

### Happier

The Happier object wraps `1st_src/4th_installers/happier/install-happier.sh`; it does not rewrite that installer. The target must be a non-root user. When UTT runs as root, it invokes the installer through `runuser` with that user's `HOME`, and supplies `XDG_RUNTIME_DIR`/D-Bus settings when the user runtime directory exists.

Before unattended apply:

1. Install the installer at an absolute path visible to UTT.
2. Set `skip_pair: true`.
3. Complete `happier auth login --no-open` interactively as the target user if the CLI already exists and is not authenticated.
4. Resolve system Node or container-service ambiguities yourself; UTT does not approve destructive purge/cleanup prompts.
5. If systemd-user linger is disabled and UTT is root, UTT runs `loginctl enable-linger USER`; non-root UTT stops with the manual command.

UTT records a SHA-256 fingerprint of the installer and optional shell profile in the target user's `~/.local/state/utt/happier.json`. Changes to either invalidate the success record. Verification checks `happier`, `claude`, and `happier auth status --json`; it does not prove mobile messaging, E2EE, or healthy daemon logs. The installer has no global rollback for nvm, npm packages, or authentication state.

## Backups and recovery

Managed file edits use SHA-256 fingerprints to refuse overwriting changes made after planning. Atomic replacement preserves the existing owner/group when running as root. Backups live under:

```text
/var/backups/utt/<UTC timestamp>/<original absolute path>
```

Each backup is also appended to `/var/backups/utt/index.jsonl` with its source, backup path, hash, size, and timestamp.

Read `2nd_docs/7th_RECOVERY.md` before restoring or resuming after a partial failure. A file backup is not an automatic full-system rollback.

The old-feature disposition—migrated, deferred, or discarded—is in `2nd_docs/6th_LEGACY-MIGRATION.md`.

## Compatibility rules

1. Ubuntu 24.04 is the primary target; 22.04 catalog/parser support exists but is not real-system validated.
2. Unknown Ubuntu releases stop before release-sensitive modifications instead of guessing package names.
3. Ubuntu Server, Ubuntu Desktop, Server-with-Desktop, containers, and minimal systems are not treated as interchangeable.
4. Only local Ubuntu host configuration is in scope; there is no SSH orchestration, Windows support, inventory database, or HarborPilot-specific coupling.
5. Existing external callers should pin a released version and avoid depending on unstable human-readable output. Release-please configuration updates `1st_src/1st_utt/internal/version/version.go`.
