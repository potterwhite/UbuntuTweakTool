<div align="center">
  <h1>UbuntuTweakTool</h1>
  <p><i>把一台 Ubuntu 该有的系统状态写成一份配置，然后一条命令装好</i></p>
</div>

<p align="center">
  <strong>简体中文</strong> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/potterwhite/UbuntuTweakTool/releases"><img src="https://img.shields.io/github/v/release/potterwhite/UbuntuTweakTool?color=blue&label=version" alt="version"></a>
  <img src="https://img.shields.io/github/release-date/potterwhite/UbuntuTweakTool?style=flat-square&color=green" alt="release date">
  <img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="license">
  <img src="https://img.shields.io/badge/host-Ubuntu-E95420?style=flat-square&logo=ubuntu&logoColor=white" alt="host">
</p>

---

## 1. 开始

四条命令：

```bash
utt init          # 生成 host.json，并记下 profile
utt plan          # 只读，先看这次要改什么
sudo utt apply    # 执行，做完自动复查
utt verify        # 单独复查
```

`--config` 默认读当前目录的 `host.json`，`--profile` 默认用里面记着的那个。所有参数都可省略；`utt init` 时选过一次 profile 就记住了。

### 1.1 支持范围

只支持把 Ubuntu 当目标系统。操作系统和版本看同一张表：

| 操作系统          | 版本                | 代码支持                      | 实际跑过                                      |
| ----------------- | ------------------- | ----------------------------- | --------------------------------------------- |
| **Ubuntu**  | 24.04 LTS           | ✅                            | ✅ 容器与一次性 VM，`base` 五项全过         |
| **Ubuntu**  | 22.04 LTS           | ✅                            | 🟡 没实测，可能有包名或格式差异，跑一次才知道 |
| **Ubuntu**  | 20.04 及以下        | ❌ 不支持，会在任何改动前停止 | —                                            |
| **Ubuntu**  | 24.10、25.04 及以上 | ❌ 同上                       | —                                            |
| **Debian**  | 任意版本            | ❌                            | —                                            |
| **CentOS**  | 任意版本            | ❌                            | —                                            |
| **Windows** | 任意版本            | ❌                            | —                                            |
| **macOS**   | 任意版本            | ❌                            | —                                            |

> 小字：整套流程都在容器和一次性 VM 里跑过。遇到问题请到 [Issues](https://github.com/potterwhite/UbuntuTweakTool/issues) 提。

本版 v0.2.0 只承诺一件事：`base` 在 Ubuntu 24.04 上可用。 <!-- x-release-please-version -->

### 1.2 每个 profile 会改什么

| 会改的东西                               | base                        | desktop | personal | personal-desktop |
| ---------------------------------------- | --------------------------- | ------- | -------- | ---------------- |
| APT 源                                   | ✅                          | ✅      | ✅       | ✅               |
| 已装软件包（先模拟，再升级）             | ✅                          | ✅      | ✅       | ✅               |
| 12 个基础包                              | ✅                          | ✅      | ✅       | ✅               |
| `/etc/timezone` 与 RTC                 | ✅                          | ✅      | ✅       | ✅               |
| 桌面包、`/etc/profile.d/utt-fcitx5.sh` | —                          | ✅      | —       | ✅               |
| `/etc/fstab`                           | —                          | —      | ✅       | ✅               |
| Samba：组、目录、`smb.conf`            | —                          | —      | ✅       | ✅               |
| Happier 安装                             | —                          | —      | ✅       | ✅               |
| Ubuntu Pro                               | 只打印人工指引，不会 attach | 同左    | 同左     | 同左             |

`personal` 不装桌面包，`personal-desktop` 是两者的组合。每次改动前会把原件备份到 `/var/backups/utt/`，索引在 `index.jsonl`；这是文件级备份，不等于系统回滚，边界见 [`08_恢复.md`](2nd_docs/08_恢复.md)。

### 1.3 下载

Release 页有五个预编译文件（linux/amd64、linux/arm64、windows/amd64、darwin/amd64、darwin/arm64）和一个 `SHA256SUMS`，其中只有两个 linux 文件能跑。从 v0.2.0 起，每个 Release 还附一个 `utt-<版本>.tar.gz`。 <!-- x-release-please-version -->

也可以自己编：

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

需要 Go 1.22 或更新；装法、VM 依赖和建一台一次性 VM 的命令都在 [`02_试跑.md`](2nd_docs/02_试跑.md) 第 1 节和 [`03_人工验收.md`](2nd_docs/03_人工验收.md) 第 1 节。

第一次请用一次性 VM 或能扔掉的测试机。

## 2. 文档

这一页只负责指路：

| 想知道                                       | 读                                               |
| -------------------------------------------- | ------------------------------------------------ |
| 第一次用，先把概念过一遍                     | [`01_入门.md`](2nd_docs/01_入门.md)             |
| 现在就想在 VM 或测试机上跑一遍               | [`02_试跑.md`](2nd_docs/02_试跑.md)             |
| 建一台一次性 VM，按清单做人工验收并记录结果   | [`03_人工验收.md`](2nd_docs/03_人工验收.md)     |
| 查命令、参数、退出码、profile 与外部 profile | [`04_命令参考.md`](2nd_docs/04_命令参考.md)     |
| 查每个模块具体改什么、边界在哪               | [`05_模块手册.md`](2nd_docs/05_模块手册.md)     |
| 查仓库每个目录、旧脚本和工具现在在哪         | [`06_仓库地图.md`](2nd_docs/06_仓库地图.md)     |
| 查旧 Bash 功能迁到哪一步了                   | [`07_旧脚本迁移.md`](2nd_docs/07_旧脚本迁移.md) |
| 备份、恢复和恢复边界                         | [`08_恢复.md`](2nd_docs/08_恢复.md)             |

## 3. 给 AI agent 和自动化调用

1. `utt --help-all` 是完整的命令、参数和模块清单。
2. 退出码固定：`0` 成功，`1` 探测、执行、验证或运行时失败，`2` 用法或配置错误。
3. `plan` 只读；有变更待执行也返回 `0`。
4. 不传 `--config` 时读 `./host.json`，不传 `--profile` 时用其中的 `profile`，都没有则用 `base`。
5. 外部 profile JSON 可以加载，字段和校验规则见 [`04_命令参考.md`](2nd_docs/04_命令参考.md)。
6. 目前没有稳定的机器可读 JSON 契约，计划在 v0.5.0 冻结；自动化不要解析人类短帮助。
