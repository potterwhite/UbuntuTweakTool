# UbuntuTweakTool

UbuntuTweakTool（UTT）是一个用 Go 编写的 Ubuntu 操作系统基线配置与恢复引擎。

它解决的问题是：

1. 新装或恢复一台 Ubuntu 机器时，不用再手改旧脚本正文。
2. 先看计划，再执行，最后复查。
3. 已符合目标的内容会跳过，不重复修改。
4. 机器差异放在机器档案中，不写死在程序里。

核心流程是：

```text
plan → apply → verify
```

> **v0.2.0 当前口径：** 第一条完整人工验收主线是 Ubuntu 24.04 的 `base`。
>
> 1. `base` 覆盖 APT、基础软件包、时区和 RTC。
> 2. `desktop` 代码已完成，但仍需要真实 Ubuntu Desktop 会话验收。
> 3. `personal` 中的 fstab、Samba、Ubuntu Pro、Happier 属于高级场景。
> 4. 高级场景不要作为第一次装机的默认选择。

---

## 1. 普通人类用户怎么用

第一次使用时，只走最短路径。

### 第一步：生成机器档案

```bash
./utt init
```

不确定的问题直接按 Enter。

不想回答问题时：

```bash
./utt init --defaults
```

程序会生成：

```text
host.json
```

它相当于这台机器的“配置单”或“非秘密版 .env”。

1. 不需要手写 JSON。
2. 不需要理解全部 module。
3. 不要把密码、token 或 OAuth 凭据写进去。

### 第二步：先看计划

```bash
./utt plan --profile base --config host.json
```

这一步只读，不会修改系统。

### 第三步：在可恢复环境中执行

第一次 `apply` 请使用一次性 VM、测试机或可恢复环境。

```bash
sudo ./utt apply --profile base --config host.json --yes
./utt verify --profile base --config host.json
```

更细的新手操作见：

```text
2nd_docs/2nd_TRY-IT.md
```

人工 VM 验收步骤见：

```text
2nd_docs/3rd_MANUAL-ACCEPTANCE.md
```

---

## 2. 三类入口，不要混在一起

| 使用场景                                        | 入口                              | 使用者                                    |
| ----------------------------------------------- | --------------------------------- | ----------------------------------------- |
| 第一次配置基础 Ubuntu                           | `utt init` + `base` profile   | 普通人类用户                              |
| 配置 Ubuntu 桌面                                | `utt init` 后选择 `desktop`   | 桌面用户，仍需桌面环境验收                |
| 磁盘、Samba、Pro、Happier、单模块、外部 profile | `utt --help-all` 和完整命令参考 | 高级用户、AI agent、DeckHand、HarborPilot |

普通用户不需要先理解：

1. `module` 的完整列表。
2. 外部 profile JSON。
3. `--target` 的特殊规则。
4. 退出码的程序化用法。

这些是引擎和自动化层的接口，不是新手任务清单。

查看短帮助：

```bash
./utt --help
```

查看完整高级命令：

```bash
./utt --help-all
```

---

## 3. UTT 管什么，不管什么

### 属于 UTT 主线

1. APT 镜像、软件包索引和基础软件包。
2. 时区和 RTC。
3. Ubuntu 桌面软件包和 fcitx5 环境。
4. fstab、Samba 等可声明的系统状态。
5. Ubuntu Pro、Happier 等需要人工闸门或外部安装器的可选集成。
6. 备份、指纹、恢复提示和验收命令。

### 不属于第一次装机主线

1. Node、Claude Code、Google release-please 等开发应用层工具。
2. Happier 的 OAuth、手机配对和守护进程验收。
3. YouTube 下载、视频转码、Excel 转换、GPU 监控等独立工具箱脚本。
4. GitHub 发版流程本身。
5. 多机 SSH 编排、Windows 支持和其他 Linux 发行版。

其中一部分以后可以通过可选模块或独立仓库承接，但不应挤占 v0.2.0 的基础装机入口。

---

## 4. 没有 `utt` 二进制时

新克隆的仓库可能没有根目录 `./utt`。

在仓库根目录运行：

```bash
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

如果 `go` 已在 `PATH` 中：

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

---

## 5. 文档地图

| 顺序 | 文档                                                             | 适合什么时候读                            |
| ---- | ---------------------------------------------------------------- | ----------------------------------------- |
| 1    | [`1st_START-HERE.md`](2nd_docs/1st_START-HERE.md)               | 第一次使用，建立基本概念                  |
| 2    | [`2nd_TRY-IT.md`](2nd_docs/2nd_TRY-IT.md)                       | 想立刻在 VM 或测试机上走一遍              |
| 3    | [`3rd_MANUAL-ACCEPTANCE.md`](2nd_docs/3rd_MANUAL-ACCEPTANCE.md) | 做人工验收并记录结果                      |
| 4    | [`4th_COMMAND-REFERENCE.md`](2nd_docs/4th_COMMAND-REFERENCE.md) | 查完整命令、参数、profile、模块边界和风险 |
| 5    | [`5th_REPOSITORY-MAP.md`](2nd_docs/5th_REPOSITORY-MAP.md)       | 查旧脚本、Python 工具和安装器的位置       |
| 6    | [`6th_LEGACY-MIGRATION.md`](2nd_docs/6th_LEGACY-MIGRATION.md)   | 查旧功能是否已迁移、如何迁移              |
| 7    | [`7th_RECOVERY.md`](2nd_docs/7th_RECOVERY.md)                   | 需要备份、恢复或理解恢复边界              |
| 归档 | [`8th_README-EN.md`](2nd_docs/8th_README-EN.md)                 | 旧版英文根 README                         |

---

## 6. 仓库大类

根目录按物品类型划分：

```text
UbuntuTweakTool/
├── 1st_src/        # UTT 核心、旧脚本、安装器、独立工具箱
├── 2nd_docs/       # 中文入门、验收、参考、恢复文档
├── 3rd_configs/    # 配置示例、模板、systemd unit
├── 4th_tests/      # 集成验收矩阵和测试记录
├── go.mod          # Go 模块根文件
├── CHANGELOG.md    # 版本变更记录
└── LICENSE
```

`1st_src/` 内部再按产品职责划分：

```text
1st_src/
├── 1st_utt/          # UTT 产品核心：Go CLI、模块、profile、测试
├── 2nd_legacy/       # 旧 Bash 主脚本，只作迁移对照
├── 3rd_installers/   # 仍被 UTT 包装调用的外部安装器
└── 9th_toolbox/      # 与装机主线无关的独立 Bash/Python 工具
```

注意：

1. `2nd_legacy/UbuntuTweakTool.sh` 不会被 Go UTT 自动执行。
2. 它是旧行为清单和迁移对照样本。
3. `3rd_installers/happier/install-happier.sh` 会被 Happier 模块按显式配置调用。
4. `9th_toolbox/` 中的脚本继续独立使用，但不是 `utt` 子命令。

详细地图见：

```text
2nd_docs/5th_REPOSITORY-MAP.md
```

---

## 7. 安全边界

1. 不要把 Ubuntu Pro token、Samba 密码、API secret、Happier/OAuth 凭据写进命令行、聊天记录、Git 提交和普通文档。
2. `1st_src/9th_toolbox/bash/gitlab-harbor-backup/` 中存在疑似敏感备份材料。不要读取、打印或粘贴其中的密钥内容。
3. UTT 的代码重构不能替代凭据轮换。
4. 未经明确授权，不要改写公开 Git 历史。
5. 第一次 `apply` 不要直接在日常主力机上运行 personal profile。

---

## 8. 英文旧版归档

旧版英文根 README 已移动到：

```text
2nd_docs/8th_README-EN.md
```
