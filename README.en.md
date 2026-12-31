<div align="center">
  <h1>UbuntuTweakTool</h1>
  <p><i>Write down the system state an Ubuntu host should have, then install it with one command</i></p>
</div>

<p align="center">
  <a href="README.md">简体中文</a> · <strong>English</strong>
</p>

<p align="center">
  <a href="https://github.com/potterwhite/UbuntuTweakTool/releases"><img src="https://img.shields.io/github/v/release/potterwhite/UbuntuTweakTool?color=blue&label=version" alt="version"></a>
  <img src="https://img.shields.io/github/release-date/potterwhite/UbuntuTweakTool?style=flat-square&color=green" alt="release date">
  <img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="license">
  <img src="https://img.shields.io/badge/host-Ubuntu-E95420?style=flat-square&logo=ubuntu&logoColor=white" alt="host">
</p>

---

## 1. Get started

Four commands:

```bash
utt init          # create host.json and remember the profile
utt plan          # read-only, shows what would change
sudo utt apply    # apply, then verify automatically
utt verify        # verify on its own
```

`--config` defaults to `./host.json`; `--profile` defaults to the one recorded there. Every flag is optional, and `utt init` remembers the profile you picked once.

### 1.1 Support

Only Ubuntu is supported as the target system. Operating system and release, in one table:

| Operating system | Release | Code support | Actually run |
| --- | --- | --- | --- |
| **Ubuntu** | 24.04 LTS | ✅ | ✅ containers and throwaway VMs, all five `base` modules passed |
| **Ubuntu** | 22.04 LTS | ✅ | 🟡 not tested; package or format differences may show up, only a real run will tell |
| **Ubuntu** | 20.04 and older | ❌ unsupported; stops before any change | — |
| **Ubuntu** | 24.10, 25.04 and newer | ❌ same | — |
| **Debian** | any release | ❌ | — |
| **CentOS** | any release | ❌ | — |
| **Windows** | any release | ❌ | — |
| **macOS** | any release | ❌ | — |

> Small print: the whole flow ran in containers and throwaway VMs. Please report anything odd in [Issues](https://github.com/potterwhite/UbuntuTweakTool/issues).

This version, v0.2.0, promises exactly one thing: `base` works on Ubuntu 24.04. <!-- x-release-please-version -->

### 1.2 What each profile changes

| What gets changed | base | desktop | personal | personal-desktop |
| --- | --- | --- | --- | --- |
| APT sources | ✅ | ✅ | ✅ | ✅ |
| Installed packages (simulate, then upgrade) | ✅ | ✅ | ✅ | ✅ |
| The 12 base packages | ✅ | ✅ | ✅ | ✅ |
| `/etc/timezone` and RTC | ✅ | ✅ | ✅ | ✅ |
| Desktop packages, `/etc/profile.d/utt-fcitx5.sh` | — | ✅ | — | ✅ |
| `/etc/fstab` | — | — | ✅ | ✅ |
| Samba: groups, directories, `smb.conf` | — | — | ✅ | ✅ |
| Happier installation | — | — | ✅ | ✅ |
| Ubuntu Pro | prints manual guidance only, never attaches | same | same | same |

`personal` does not install desktop packages; `personal-desktop` combines both. Before any edit the original file is copied to `/var/backups/utt/`, indexed in `index.jsonl`. That is a file-level backup, not a system rollback; see [`08_恢复.md`](2nd_docs/08_恢复.md) for the boundaries.

### 1.3 Download

Every Release page carries five prebuilt binaries (linux/amd64, linux/arm64, windows/amd64, darwin/amd64, darwin/arm64) and one `SHA256SUMS`; only the two linux ones run. Starting with v0.2.0, each Release also ships `utt-<version>.tar.gz`. <!-- x-release-please-version -->

Or build it yourself:

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

Requires Go 1.22 or newer; installing Go, the QEMU bits and creating a throwaway VM are all in [`02_试跑.md`](2nd_docs/02_试跑.md) section 1 and [`03_人工验收.md`](2nd_docs/03_人工验收.md) section 1 (Chinese).

Use a throwaway VM or a test machine the first time.

## 2. Documentation

This page only points the way (documents are in Chinese):

| If you want to know | Read |
| --- | --- |
| Concepts first, a guided tour | [`01_入门.md`](2nd_docs/01_入门.md) |
| Run it right now on a VM or test machine | [`02_试跑.md`](2nd_docs/02_试跑.md) |
| Create a throwaway VM, follow the manual acceptance checklist, record results | [`03_人工验收.md`](2nd_docs/03_人工验收.md) |
| Commands, flags, exit codes, profiles, external profiles | [`04_命令参考.md`](2nd_docs/04_命令参考.md) |
| What each module changes and where its limits are | [`05_模块手册.md`](2nd_docs/05_模块手册.md) |
| Where every directory, legacy script and tool lives now | [`06_仓库地图.md`](2nd_docs/06_仓库地图.md) |
| How far the old Bash features have been migrated | [`07_旧脚本迁移.md`](2nd_docs/07_旧脚本迁移.md) |
| Backups, recovery and its boundaries | [`08_恢复.md`](2nd_docs/08_恢复.md) |

The original English README from the Bash era is kept as [`09_英文旧版README.md`](2nd_docs/09_英文旧版README.md).

## 3. For AI agents and automation

1. `utt --help-all` lists every command, flag and module.
2. Exit codes are fixed: `0` success, `1` probe/apply/verify/runtime failure, `2` usage or configuration error.
3. `plan` is read-only and still returns `0` when changes are pending.
4. Without `--config` it reads `./host.json`; without `--profile` it uses the `profile` recorded there, falling back to `base`.
5. External profile JSON can be loaded; field and validation rules are in [`04_命令参考.md`](2nd_docs/04_命令参考.md).
6. There is no stable machine-readable JSON contract yet (planned for v0.5.0); do not parse human-facing help output.
