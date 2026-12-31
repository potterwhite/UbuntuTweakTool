# UbuntuTweakTool

把一台 Ubuntu 机器该有的系统状态写成一份配置，然后一次装好。

装的是 APT 源、基础软件包、时区、RTC；高级 profile 再加磁盘挂载、Samba、Ubuntu Pro、Happier。配置里不放任何密码、token 或 OAuth 凭据。

## 1. 开始

### 1.1 支持范围

Ubuntu 24.04 及以上。`base` 最省事，只管源、包、时区、RTC 四件事。

> 小字：整套流程都在容器和一次性 VM 里跑过。你遇到任何问题，请到 [Issues](https://github.com/potterwhite/UbuntuTweakTool/issues) 提。

本版只承诺一句：

> v0.2.0 保证 `base` 在 Ubuntu 24.04 服务器上可用；桌面、个人存储、Samba、Pro、Happier 只作预览，不保证。

### 1.2 下载

从 v0.2.0 起，每个 Release 都带预编译文件，不用装 Go：

| 文件                      | 平台                |
| ------------------------- | ------------------- |
| `utt-linux-amd64`       | Linux x86_64        |
| `utt-linux-arm64`       | Linux arm64         |
| `utt-windows-amd64.exe` | Windows x86_64      |
| `utt-darwin-amd64`      | macOS Intel         |
| `utt-darwin-arm64`      | macOS Apple Silicon |
| `SHA256SUMS`            | 上面五个的校验值    |

同一个 Release 还附一个 `utt-<版本>.tar.gz`，就是上面这些文件的打包。

用法：

```bash
sha256sum -c SHA256SUMS
chmod +x utt-linux-amd64
```

也可以自己编译：

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

### 1.3 四条命令

```bash
utt init          # 回答几个问题，生成 host.json，并记下 profile
utt plan          # 只读，先看这次要改什么
sudo utt apply    # 执行，做完自动复查
utt verify        # 单独复查
```

参数全部可选：

1. `--config` 默认读当前目录的 `host.json`。
2. `--profile` 默认用 `host.json` 里记下的那个；`utt init` 时选过一次就记住了。
3. 想换 profile：`utt init --profile desktop` 重跑一次，或改 `host.json` 里 `"profile"` 那一行。
4. 只想临时换：`utt plan --profile personal`，这一次生效，不改文件。

`utt init --defaults` 全部走默认值。第一次请用一次性 VM 或能扔掉的测试机。

### 1.4 它会改什么

1. `/etc/apt/sources.list` 和 `sources.list.d` 里的 Ubuntu 源条目。
2. 已安装的软件包：先模拟，再升级；遇到要删包的场景会停下等你决定。
3. 12 个基础软件包。
4. `/etc/timezone` 和 RTC 设置。
5. 只有高级 profile 才会碰 `/etc/fstab`、`/etc/samba/smb.conf`、GRUB 命令行。

`base` 只做前四件。

改之前会把原件备份到 `/var/backups/utt/`，索引在 `index.jsonl`。这是文件级备份，不等于系统回滚，边界见 [`07_恢复.md`](2nd_docs/07_恢复.md)。

## 2. 文档

这一页只负责指路：

| 想知道                               | 读                                                       |
| ------------------------------------ | -------------------------------------------------------- |
| 第一次用，先把概念过一遍             | [`01_入门.md`](2nd_docs/01_入门.md)                     |
| 现在就想在 VM 或测试机上跑一遍       | [`02_试跑.md`](2nd_docs/02_试跑.md)                     |
| 按清单做人工验收并记录结果           | [`03_人工验收.md`](2nd_docs/03_人工验收.md)             |
| 查完整命令、参数、退出码和模块边界   | [`04_命令参考.md`](2nd_docs/04_命令参考.md)             |
| 查仓库每个目录、旧脚本和工具现在在哪 | [`05_仓库地图.md`](2nd_docs/05_仓库地图.md)             |
| 查旧 Bash 功能迁到哪一步了           | [`06_旧脚本迁移.md`](2nd_docs/06_旧脚本迁移.md)         |
| 备份、恢复和恢复边界                 | [`07_恢复.md`](2nd_docs/07_恢复.md)                     |
| 旧版英文 README                      | [`08_英文原版README.md`](2nd_docs/08_英文原版README.md) |

## 3. 给 AI agent 和自动化调用

1. `utt --help-all` 是完整的命令、参数和模块清单。
2. 退出码固定：`0` 成功，`1` 探测、执行、验证或运行时失败，`2` 用法或配置错误。
3. `plan` 只读；有变更待执行也返回 `0`。
4. 不传 `--config` 时读 `./host.json`，不传 `--profile` 时用其中的 `profile`，都没有则用 `base`。
5. 外部 profile JSON 可以加载，字段和校验规则见 [`04_命令参考.md`](2nd_docs/04_命令参考.md)。
6. 目前没有稳定的机器可读 JSON 契约，计划在 v0.5.0 冻结；自动化不要解析人类短帮助。
