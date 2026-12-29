# UTT 入门地图：先看懂它在做什么

> 这是入门型文档，不是完整参数手册。第一次使用时按本文顺序阅读即可。

## 1. 一分钟理解 UTT

UTT 是一个 Ubuntu 主机配置引擎。它把过去写在一个大 Bash 脚本里的操作，拆成一个个可以单独预览、执行和复查的模块。

四个核心概念：

1. `module`：一件具体任务，例如设置时区、配置 APT 源、安装基础包。
2. `profile`：一张任务清单，例如 `base` 会按顺序执行 5 个基础模块。
3. `host.json`：当前机器的配置值，例如时区、RTC 模式、镜像地址、磁盘 UUID。
4. `plan / apply / verify`：预览、执行、复查三个阶段。

可以把它理解成装修：

```text
host.json   = 这套房子的具体参数
module      = 水电、网络、家具等单独工种
profile     = 基础装修包、桌面装修包、个人定制包
plan        = 先给你看报价和施工范围
apply       = 真正施工
verify      = 完工验收
```

## 2. 命令之间如何流动

```mermaid
flowchart LR
A["utt init<br/>生成 host.json"] --> B["utt plan<br/>只读预览"]
B --> C["sudo utt apply<br/>执行必要修改"]
C --> D["utt verify<br/>重新检查结果"]
D --> E["再次 apply<br/>已完成项应跳过"]
```

各命令是否修改系统：

| 命令 | 作用 | 是否修改系统 |
|---|---|---|
| `utt --help` | 查看命令摘要 | 否 |
| `utt init` | 生成当前目录下的 `host.json` | 只写配置文件，不改系统设置 |
| `utt list` | 列出 profile 和模块 | 否 |
| `utt info` | 查看系统版本、架构、桌面角色 | 否 |
| `utt plan` | 预览准备做什么 | 否 |
| `utt verify` | 按目标配置复查 | 通常只读 |
| `utt apply` | 真正执行修改 | 是，需要 root 的模块会要求 sudo |

## 3. 第一次应该从哪个入口进入

### 3.1 人在终端前操作

使用：

```bash
utt init
```

它会问几个问题并生成 `host.json`。如果不想回答问题：

```bash
utt init --defaults
```

然后执行它打印出来的三条命令：

```bash
utt plan --profile base --config host.json
sudo utt apply --profile base --config host.json --yes
utt verify --profile base --config host.json
```

### 3.2 只想在自己电脑上看，不想改系统

只运行只读命令：

```bash
utt --help
utt list
utt info
utt plan timezone --target Asia/Hong_Kong
utt list --profile base --config 3rd_configs/1st_examples/host.example.json
```

不要在日常主机上直接执行 `sudo utt apply --profile personal`。

### 3.3 给脚本、AI Agent 或其他工具调用

当前稳定的调用约定是：

1. 先运行 `utt version` 检查版本。
2. 用 `utt plan` 预览。
3. 用 `sudo utt apply --yes` 执行。
4. 用 `utt verify` 验收。
5. 根据退出码判断结果。

退出码：

| 退出码 | 含义 |
|---|---|
| `0` | 成功；`plan` 有变更待执行也算成功 |
| `1` | 探测、执行、验证或运行时失败 |
| `2` | 命令语法、未知模块/profile、配置 JSON 或外部 profile 用法错误 |

目前还没有稳定的机器可读 JSON 输出契约。外部程序不要解析人类可读文本，应优先使用退出码和明确命令。

## 4. `utt init` 的问题应该怎么回答

### 4.1 Profile

可以输入名称，也可以输入编号：

| 输入 | Profile | 内容 |
|---|---|---|
| `1` 或 `base` | `base` | APT 源、系统升级、基础包、时区、RTC |
| `2` 或 `desktop` | `desktop` | `base` 加桌面软件包和 fcitx5 环境 |
| `3` 或 `personal` | `personal` | `base` 加 fstab、Samba、Ubuntu Pro、Happier |
| `4` 或 `personal-desktop` | `personal-desktop` | 桌面和个人功能的组合 |

第一次验收建议只选 `base`。

### 4.2 Timezone

必须是 IANA 时区名，不能输入 `hongkong`、`HongKong` 或 `Hong Kong` 这类自然语言。

常用值：

```text
Asia/Hong_Kong
Asia/Shanghai
Asia/Taipei
Asia/Singapore
Asia/Tokyo
UTC
Etc/UTC
```

在 Ubuntu 上搜索完整时区列表：

```bash
timedatectl list-timezones | grep -i hong
timedatectl list-timezones | grep -i shanghai
```

### 4.3 RTC

只接受两个值：

```text
utc
local
```

选择建议：

1. 普通 Ubuntu、服务器、云主机：用 `utc`。
2. Windows/Ubuntu 双系统且需要 Windows 与 Ubuntu 都显示本地时间：才考虑 `local`。

### 4.4 APT mirror

镜像 URL 必须明确到 Ubuntu 仓库路径，通常以 `/ubuntu/` 或 `/ubuntu-ports/` 结尾。

示例：

```text
http://archive.ubuntu.com/ubuntu/
http://ports.ubuntu.com/ubuntu-ports/
https://mirror.nju.edu.cn/ubuntu/
https://mirrors.tuna.tsinghua.edu.cn/ubuntu/
https://mirrors.ustc.edu.cn/ubuntu/
https://mirrors.aliyun.com/ubuntu/
```

1. x86 常见云镜像默认使用 `archive.ubuntu.com`。
2. ARM 常见路径是 `ubuntu-ports`。
3. URL 中不要放用户名、密码、token、查询参数或 fragment。

## 5. Profile 和模块到底是什么关系

当前内置 profile 的真实顺序在 `1st_src/1st_utt/internal/profile/profile.go`：

```text
base:
  apt-mirror → apt-upgrade → base-packages → timezone → rtc

desktop:
  base → desktop-packages → fcitx5-environment

personal:
  base → fstab → samba → ubuntu-pro → happier

personal-desktop:
  desktop → fstab → samba → ubuntu-pro → happier
```

隔离规则：

1. `base` 不碰个人磁盘、Samba、Ubuntu Pro、Happier、GRUB。
2. `desktop` 不运行 fstab、Samba、Ubuntu Pro、Happier。
3. `personal` 不安装桌面软件包。
4. `grub-cmdline` 和 `unattended-upgrades` 必须单独显式调用，不能藏在 profile 里隐式执行。

## 6. 为什么屏幕上会出现 `skip`、`change`、`manual`

1. `skip` 或 `already correct`：当前系统已经符合目标，不需要修改。
2. `change`：当前状态和目标不同，`apply` 时会处理。
3. `pending`：还需要完成某些工作，例如安装缺失软件包或刷新 APT 索引。
4. `manual`：UTT 不能安全代做，例如输入 Samba 密码、执行 Ubuntu Pro 授权、完成 Happier OAuth。

UTT 不会把“命令执行过”当成成功；每个模块都要有独立的 `Verify`。

## 7. 遇到报错先看什么

按这个顺序：

1. 报错标题：是语法错误、配置错误，还是系统状态阻止继续。
2. `Reason`：为什么停止。
3. `Check`：可以运行哪些只读命令确认。
4. `Next`：下一步应该人工处理什么。
5. `2nd_docs/7th_RECOVERY.md`：失败后如何重跑、备份在哪里、哪些内容不能自动回滚。

文件备份位置：

```text
/var/backups/utt/<UTC时间戳>/<原始绝对路径>
/var/backups/utt/index.jsonl
```

注意：文件备份不等于软件包、用户组、服务、挂载状态的完整回滚。

## 8. 推荐阅读顺序

1. 本文：建立整体心智模型。
2. `2nd_docs/2nd_TRY-IT.md`：第一次命令体验。
3. `2nd_docs/3rd_MANUAL-ACCEPTANCE.md`：一次性 VM 人工验收步骤。
4. `README.md`：完整命令、模块边界、退出码和兼容说明。
5. `2nd_docs/6th_LEGACY-MIGRATION.md`：旧 `1st_src/2nd_bash/UbuntuTweakTool.sh` 的功能迁移明细。
6. `2nd_docs/5th_REPOSITORY-MAP.md`：仓库里其余 Bash/Python 脚本现在属于什么入口。
7. `2nd_docs/7th_RECOVERY.md`：失败恢复和备份边界。

## 9. 旧 Bash/Python 脚本是不是都进入 `utt` 了

没有。

1. 只有旧的 `1st_src/2nd_bash/UbuntuTweakTool.sh` 是 UTT 的前身，其中的系统配置功能被拆成 Go 模块。
2. 下载、视频转码、媒体处理、硬件监控、Git 工具、Python 转换器等脚本仍然是独立工具。
3. 它们没有被删除，也没有全部变成 `utt` 子命令。
4. 完整分类见 `2nd_docs/5th_REPOSITORY-MAP.md`。
