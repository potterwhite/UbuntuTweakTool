# UbuntuTweakTool

把一台 Ubuntu 机器该有的系统状态写成一份配置，然后一次装好。

1. 装什么：APT 源、基础软件包、时区、RTC。
2. 怎么装：先看清它要做什么，再执行，执行完自己复查。
3. 不装什么：不格式化磁盘，不保存任何密码、token 或 OAuth 凭据。

---

## 1. 这个版本能用在哪

| 系统                   | 角色                            | 状态                |
| ---------------------- | ------------------------------- | ------------------- |
| Ubuntu 24.04 Server    | `base`                        | 已在一次性 VM 上验收 |
| Ubuntu 24.04 Desktop   | `desktop`                       | 代码完成，未做真实桌面验收 |
| 任意 Ubuntu            | 磁盘、Samba、Pro、Happier       | 预览，不保证        |
| 22.04、arm64、物理机   | 任意                            | 未验证              |

承诺只有一句：

> v0.2.0 保证 `base` 在 Ubuntu 24.04 服务器上可用；桌面、个人存储、Samba、Pro、Happier 只作预览，不保证。

---

## 2. 下载

每个正式 Release 都带五个可执行文件和一个校验文件：

| 文件                      | 系统                |
| ------------------------- | ------------------- |
| `utt-linux-amd64`       | Linux x86_64        |
| `utt-linux-arm64`       | Linux arm64         |
| `utt-windows-amd64.exe` | Windows x86_64      |
| `utt-darwin-amd64`      | macOS Intel         |
| `utt-darwin-arm64`      | macOS Apple Silicon |
| `SHA256SUMS`            | 上面五个的校验值    |

用法：

1. 从 Releases 页面下载对应文件。
2. 校验：`sha256sum -c SHA256SUMS`。
3. 赋权：`chmod +x utt-linux-amd64`。
4. 也可以自己编译：`go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt`。

---

## 3. 三条命令走完一次

1. 生成这台机器的配置单：

```bash
./utt init
```

不想回答问题就用 `./utt init --defaults`。产物是 `host.json`，不要往里面写密码、token 或 OAuth 凭据。

2. 先看它要做什么，这一步只读，不改系统：

```bash
./utt plan --profile base --config host.json
```

3. 执行，做完会自动复查：

```bash
sudo ./utt apply --profile base --config host.json
```

复查也可以单独跑：

```bash
./utt verify --profile base --config host.json
```

第一次执行请用一次性 VM、测试机或其他可丢弃的机器。

---

## 4. 它改什么，不改什么

会改：

1. `/etc/apt/sources.list` 与 `sources.list.d` 里的 Ubuntu 条目。
2. 已安装软件包，方式是先模拟再升级，遇到要删包的场景会停。
3. 12 个基础软件包。
4. `/etc/timezone` 与 RTC 设置。
5. 高级模块才会碰：`/etc/fstab`、`/etc/samba/smb.conf`、GRUB 命令行。

不会做：

1. 不格式化磁盘，不自动执行 `full-upgrade` 删包。
2. 不自动 `ufw enable`。
3. 不保存 Samba 密码、Ubuntu Pro token、OAuth 凭据。
4. 不承诺回滚软件包、用户组、服务、防火墙和挂载。

改前副本会进 `/var/backups/utt/`，索引在 `/var/backups/utt/index.jsonl`。文件级备份不等于系统回滚，边界见 [`2nd_docs/7th_RECOVERY.md`](2nd_docs/7th_RECOVERY.md)。

---

## 5. 仓库结构

```text
UbuntuTweakTool/
├── 1st_src/        UTT 核心、旧脚本、安装器、独立工具箱
├── 2nd_docs/       入门、验收、命令参考、恢复文档
├── 3rd_configs/    配置示例、模板、systemd unit
├── 4th_tests/      集成验收矩阵和批次记录
├── go.mod          Go 模块根文件
├── CHANGELOG.md    版本变更记录
└── LICENSE
```

`1st_src/` 内部按职责划分：

1. `1st_utt/`：产品核心，Go CLI、模块、profile、测试。
2. `2nd_legacy/`：旧 Bash 主脚本，只作迁移对照，不会被自动执行。
3. `3rd_installers/`：仍被模块按显式配置调用的外部安装器。
4. `9th_toolbox/`：与装机主线无关的独立工具，不是 `utt` 子命令。

详细地图见 [`2nd_docs/5th_REPOSITORY-MAP.md`](2nd_docs/5th_REPOSITORY-MAP.md)。

---

## 6. 文档

| 文档                                                             | 什么时候读                     |
| ---------------------------------------------------------------- | ------------------------------ |
| [`1st_START-HERE.md`](2nd_docs/1st_START-HERE.md)               | 第一次使用，建立基本概念       |
| [`2nd_TRY-IT.md`](2nd_docs/2nd_TRY-IT.md)                       | 想立刻在 VM 或测试机上走一遍   |
| [`3rd_MANUAL-ACCEPTANCE.md`](2nd_docs/3rd_MANUAL-ACCEPTANCE.md) | 做人工验收并记录结果           |
| [`4th_COMMAND-REFERENCE.md`](2nd_docs/4th_COMMAND-REFERENCE.md) | 查完整命令、参数、模块边界和风险 |
| [`5th_REPOSITORY-MAP.md`](2nd_docs/5th_REPOSITORY-MAP.md)       | 查旧脚本、工具箱和安装器的位置 |
| [`6th_LEGACY-MIGRATION.md`](2nd_docs/6th_LEGACY-MIGRATION.md)   | 查旧功能是否已迁移、怎么迁移   |
| [`7th_RECOVERY.md`](2nd_docs/7th_RECOVERY.md)                   | 备份、恢复和恢复边界           |
| [`8th_README-EN.md`](2nd_docs/8th_README-EN.md)                 | 旧版英文 README                |

---

## 7. 安全

1. 不要把 Ubuntu Pro token、Samba 密码、API secret、OAuth 凭据写进命令行、聊天记录、Git 提交或文档。
2. 改系统前先备份，备份索引在 `/var/backups/utt/index.jsonl`。
3. 第一次不要在日常主力机上跑 `personal` profile。
4. 未经明确授权，不要改写公开 Git 历史。
5. 仓库曾包含主机备份材料，现已从工作区和全部历史中清除，不要重新加入。

---

## 8. 给 AI agent 和自动化调用

人类看前面的章节就够。机器调用走这一节。

1. `utt --help-all` 是完整的命令、参数和模块清单。
2. 退出码固定：`0` 成功，`1` 探测、执行、验证或运行时失败，`2` 用法或配置错误。
3. `plan` 有变更待执行也算成功，返回 `0`。
4. 外部 profile JSON 可以加载，字段和校验规则见 [`2nd_docs/4th_COMMAND-REFERENCE.md`](2nd_docs/4th_COMMAND-REFERENCE.md)。
5. 目前还没有稳定的机器可读 JSON 输出契约，计划在 v0.5.0 冻结。
6. 自动化调用不要解析人类短帮助文本，只认 `--help-all`、退出码和文档里的显式契约。
