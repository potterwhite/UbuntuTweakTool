# UbuntuTweakTool

> Archive note: this is the previous English root README, preserved after the Chinese root README became the default entry.

UTT is a modular Ubuntu host configuration and recovery engine written in Go. It plans changes before execution, asks for one confirmation, applies only needed work, and verifies the resulting system state.

> **Validation status:** the Server 24.04 disposable-VM acceptance covered CLI behavior, base, fstab, and Samba. Desktop/fcitx5, full Happier/OAuth, Ubuntu Pro attachment, and several cross-machine/recovery edges remain unvalidated. See [`03_人工验收.md`](03_人工验收.md) and [`4th_tests/1st_integration/README.md`](../4th_tests/1st_integration/README.md).

## 1. First entry

If the root `./utt` binary already exists:

```bash
./utt --help
./utt init
```

After a fresh clone, rebuild it from the moved Go entry:

```bash
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
./utt --help
```

## 2. Read documents in this order

1. [`01_入门.md`](01_入门.md) — concepts and first-run flow.
2. [`02_试跑.md`](02_试跑.md) — short command walkthrough.
3. [`03_人工验收.md`](03_人工验收.md) — disposable-VM acceptance.
4. [`04_命令参考.md`](04_命令参考.md) — full reference, moved from the old root README.
5. [`06_仓库地图.md`](06_仓库地图.md) — where old Bash/Python tools now live.
6. [`07_旧脚本迁移.md`](07_旧脚本迁移.md) — old UbuntuTweakTool feature disposition.
7. [`08_恢复.md`](08_恢复.md) — backups, resume, and recovery boundaries.

## 3. Repository tree

```text
UbuntuTweakTool/
├── utt                              # local compiled entry; ignored by Git
├── 1st_src/                         # all source code and wrapped installers
│   ├── 1st_utt/                     # Go implementation of the utt command
│   │   ├── cmd/utt/                 # CLI entry point
│   │   └── internal/                # modules, profiles, config, platform code
│   ├── 2nd_bash/                    # retained standalone Bash tools and legacy UTT
│   ├── 3rd_python/                  # retained standalone Python tools
│   └── 4th_installers/happier/      # installer wrapped by the Happier module
├── 2nd_docs/                        # numbered reading order and reference docs
├── 3rd_configs/                     # configuration artifacts
│   ├── 1st_examples/                # host JSON and external profile examples
│   └── 2nd_systemd/                 # systemd unit templates
├── 4th_tests/                       # test matrices and integration evidence
│   └── 1st_integration/
├── .github/                         # GitHub workflow entry; path is fixed by GitHub
├── go.mod                           # Go module root; path is fixed by Go tooling
├── release-please-config.json       # release tool entry; path is fixed by workflow
├── .release-please-manifest.json
├── CHANGELOG.md
└── LICENSE
```

## 4. Numbering rules

1. Level 1 directories classify the artifact kind: `src`, `docs`, `configs`, `tests`.
2. Level 2 directories classify by component, runtime, or usage domain.
3. Go keeps canonical `cmd/` and `internal/` directory names inside `1st_src/1st_utt/` so Go tooling and import semantics remain standard.
4. `.github/`, `go.mod`, `CHANGELOG.md`, and release-please files stay at the root because external tools require their conventional locations.
5. Useful legacy scripts were moved, not deleted. Their map is in [`06_仓库地图.md`](06_仓库地图.md).

## 5. Core commands

```bash
./utt init
./utt list
./utt info

./utt plan   --profile base --config 3rd_configs/1st_examples/host.example.json
sudo ./utt apply --profile base --config 3rd_configs/1st_examples/host.example.json --yes
./utt verify --profile base --config 3rd_configs/1st_examples/host.example.json
```

Do not run `apply --profile personal` on a daily-use host before reading the relevant module boundaries in the command reference.
