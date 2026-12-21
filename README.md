# UbuntuTweakTool

UTT is becoming a modular Ubuntu host configuration and recovery tool written in Go.

> **Status: v0.2 preview.** The base profile and optional GRUB/unattended-upgrades flows have passed concentrated validation on a disposable Ubuntu 24.04 amd64 cloud-image VM. Ubuntu 22.04, physical Server/Desktop variants, and more complex APT layouts are not yet validated. The legacy Bash script remains available under `bash/` as a migration reference.

## Goals

1. Preview every change before applying it.
2. Skip work that already matches the requested state.
3. Verify the result after applying it.
4. Keep machine-specific values in a host config instead of editing script bodies.
5. Avoid shell string concatenation: Go executes system commands with argument arrays.

## Build and test

```bash
go test ./...
go vet ./...
go build -o utt ./cmd/utt
```

The current implementation uses only the Go standard library.

## Supported releases

1. Ubuntu 24.04 is the first validation target.
2. Ubuntu 22.04 has an initial package catalog and parser support, but still needs real-system validation.
3. Non-Ubuntu systems and unknown Ubuntu releases stop before changes for modules that require release-specific data.

## Usage

Read-only host detection:

```bash
./utt info
```

Plan, apply, and verify one module:

```bash
./utt plan timezone --target Asia/Hong_Kong
sudo ./utt apply timezone --target Asia/Hong_Kong
./utt verify timezone --target Asia/Hong_Kong
```

```bash
./utt plan base-packages
sudo ./utt apply base-packages
./utt verify base-packages
```

```bash
./utt plan rtc --target utc
./utt plan apt-mirror --target https://mirror.example/ubuntu/
./utt plan apt-upgrade
```

`grub-cmdline` is intentionally optional and is not part of the default `base` profile:

```bash
./utt plan grub-cmdline --target 'quiet splash'
sudo ./utt apply grub-cmdline --target 'quiet splash' --yes
./utt verify grub-cmdline --target 'quiet splash'
```

Use `--target=` for an empty GRUB kernel command line.

Removing `unattended-upgrades` is also explicit because it can reduce automatic security updates:

```bash
./utt plan unattended-upgrades --target remove
```

## Base profile

The initial `base` profile contains:

1. `apt-mirror`
2. `apt-upgrade`
3. `base-packages`
4. `timezone`
5. `rtc`

It does **not** install Samba, Samba client tools, CIFS utilities, Happier, personal disk mounts, or GRUB changes.

Copy and edit the example host config:

```bash
cp configs/host.example.json ./host.json
```

Then preview or apply the profile:

```bash
./utt plan --profile base --config ./host.json
sudo ./utt apply --profile base --config ./host.json
./utt verify --profile base --config ./host.json
```

For arm64 Ubuntu mirrors, use the mirror's `ubuntu-ports` path instead of `ubuntu` when required.

Mirror URLs must end in `/ubuntu` or `/ubuntu-ports`. An existing custom mirror without an explicit Ubuntu archive `signed-by` declaration is not adopted automatically; add that declaration manually only after confirming that the repository is a genuine Ubuntu archive. UTT deliberately does not infer trust from a URL path alone.

The profile plans every module before the first modification. If planning fails or confirmation is declined, no module is applied. `apt-upgrade` refreshes APT indexes before upgrading, so the exact upgrade set can differ from the initial simulation. When an earlier module such as `apt-mirror` refreshes indexes, `apt-upgrade` is planned again immediately before its apply step.

`apt-upgrade` also treats package indexes older than 24 hours as stale. After a successful direct `apt-get update`, UTT records the update time in `/var/lib/utt/apt-update-success` so verification can distinguish fresh indexes from stale local data.

If APT reports packages held back or not upgraded, `apt-upgrade` stops with a request for manual review rather than claiming success. UTT never runs `full-upgrade` or package removals automatically. Both APT modules inspect `apt-get update` output for failed index downloads because some APT versions can return exit status zero despite such failures; `apt-mirror` restores the source file in that case.

## Safety behavior

1. APT source and GRUB edits refuse unsupported or ambiguous file layouts.
2. `apt-mirror` scans active `.list` and `.sources` files, but only rewrites entries trusted as Ubuntu archives: official Ubuntu hosts, or an explicit `signed-by` path to `ubuntu-archive-keyring.gpg`, with only Ubuntu components. Disabled deb822 stanzas are ignored. Lookalike Docker, PPA, and other third-party repositories are left untouched.
3. GRUB management refuses to proceed when a `/etc/default/grub.d/*.cfg` drop-in references `GRUB_CMDLINE_LINUX_DEFAULT`; merge those settings manually first.
4. These file edits save the original under `/var/backups/utt/` before replacement.
5. They also refuse to apply if the file changed after planning.
6. Existing APT URI passwords and query parameters are redacted from plan output.
7. `apt-mirror` restores the original source file if its `apt-get update` check fails.
8. `grub-cmdline` restores the file if `update-grub` fails, but manual GRUB regeneration may still be needed.
9. Package upgrades and package removals are not automatically rolled back.

## Legacy script

The original Bash entry point is `bash/UbuntuTweakTool.sh`. It contains personal and machine-specific behavior and should not be treated as a universal baseline.
