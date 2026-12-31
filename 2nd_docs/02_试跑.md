# 第一次使用 UTT：从生成配置开始

> 先建立整体概念：读 [`1st_START-HERE.md`](1st_START-HERE.md)。
>
> 想知道旧 Bash/Python 脚本去了哪里：读 [`5th_REPOSITORY-MAP.md`](5th_REPOSITORY-MAP.md)。

这份指南带你在安全环境里走一遍最短流程：

```text
确认程序 → 生成 host.json → 只读预览 → VM 里执行 → 复查
```

## 1. 确认 `utt` 可以运行

`utt` 是已经编译好的单文件程序，不需要安装 Go。

**现在做什么**：进入仓库所在目录，查看版本。

```bash
cd /path/to/UbuntuTweakTool
./utt version
```

**你会看到**：版本号 `utt 0.2.0-dev`。

看到这个版本号就可以继续。

只有想从源码重新编译时才需要 Go：

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

## 2. 回答几个问题，自动生成配置

**现在做什么**：运行初始化命令。

```bash
./utt init
```

**为什么**：UTT 会把这台机器的配置值写进 `host.json`，后续命令都读取这个文件。

**你会看到**：屏幕依次询问四个问题。

1. `Machine type`：先按 Enter，使用默认的 `base Ubuntu`。
2. `Timezone`：先按 Enter，使用检测到的当前时区。
3. `RTC`：不确定时按 Enter，使用默认值 `utc`。
4. `APT mirror`：先按 Enter，使用默认 Ubuntu 源。

交互菜单只突出 `base` 和 `desktop`。

1. `personal` 属于高级配置，需要额外机器档案字段。
2. 第一次体验不要选择个人功能。

生成的文件是当前目录下的 `host.json`。

1. 不需要手写 JSON。
2. 不需要手动编辑 JSON。

不想回答问题时，可以一条命令接受全部默认值：

```bash
./utt init --defaults
```

覆盖规则：

1. 默认不覆盖已有 `host.json`。
2. 确实要替换时，才加 `--force`。

**下一步**：进入第 3 节，先看计划。

## 3. 先看计划，不修改系统

**现在做什么**：对 `base` profile 运行只读计划。

```bash
./utt plan --profile base --config host.json
```

**为什么**：先确认 UTT 准备做什么，再决定是否执行。

输出里的状态词含义：

1. `change`：当前状态与目标不同，`apply` 时会修改。
2. `skip` 或 `already correct`：已经符合目标，不需要修改。
3. `pending`：还需要刷新索引、安装软件包或完成其他工作。

**你会看到**：每个模块的计划动作和汇总。

注意：

1. `plan` 只读取和模拟，不会真正应用修改。
2. 有变化时退出码仍为 `0`。

**下一步**：确认计划内容无误后，在一次性 Ubuntu VM 里进入第 4 节。

## 4. 在一次性 Ubuntu VM 里真正执行

警告：不要在日常使用的电脑上第一次执行 `apply`。

**现在做什么**：依次执行应用和复查。

```bash
sudo ./utt apply --profile base --config host.json --yes
./utt verify --profile base --config host.json
```

**为什么需要 sudo**：`base` 会更换 APT 源、升级软件包、安装基础软件包，并按配置设置时区和 RTC，其中部分操作需要 root。

**你会看到**：

1. 第一次执行会刷新 APT、升级软件包并安装基础包，可能需要几分钟。
2. 各模块显示 `applied`、`skipped` 或类似状态。
3. 最后输出验证结果。

成功标准：

1. 命令退出码为 `0`。
2. 最后显示各模块验证通过。
3. 再执行一次同样的 `apply`，已完成模块应全部跳过。

**下一步**：按 [`3rd_MANUAL-ACCEPTANCE.md`](3rd_MANUAL-ACCEPTANCE.md) 第 5 节验证幂等性，并完成第一轮人工验收记录。

## 5. 可以在自己电脑上只看不改

如果暂时没有 VM，先运行这些只读命令：

```bash
./utt list
./utt info
./utt list --profile base --config host.json
```

**你会看到**：

1. `utt list`：所有 profile 和模块。
2. `utt info`：系统版本、架构和桌面角色。
3. 带 `--profile` 和 `--config` 的 `list`：该 profile 在当前配置下的模块清单。

这些命令只查看能力、系统信息和计划，不执行修改。

## 6. 桌面和个人功能不要第一次全选

当前场景分三层：

1. `base`：第一次验收主线。只处理 APT、基础包、时区和 RTC。
2. `desktop`：额外安装桌面软件和 fcitx5 环境，需要真正的 Ubuntu Desktop 会话验收。
3. `personal` / `personal-desktop`：高级场景，包含磁盘挂载、Samba、Ubuntu Pro 和 Happier。

`utt init` 不会替你猜测或索取以下内容：

1. 不会猜测磁盘 UUID。
2. 不会猜测 Samba 共享或密码。
3. 不会猜测 Happier 安装路径。
4. 不会索取密码、Pro token 或 OAuth 凭据。

因此，即使显式运行：

```bash
./utt init --profile personal
```

生成的也只是基础机器档案骨架。

1. fstab 和 Samba 字段需要按示例补充。
2. Happier 需要显式安装器路径和目标用户。
3. 完整示例见 [`../3rd_configs/1st_examples/host.personal.example.json`](../3rd_configs/1st_examples/host.personal.example.json)。

Node、Claude Code、release-please 等开发应用层工具也不属于第一次操作系统基线。

后续阅读：

1. 桌面和个人专项验收，见 [`3rd_MANUAL-ACCEPTANCE.md`](3rd_MANUAL-ACCEPTANCE.md) 附录 A。
2. 文件备份位于 `/var/backups/utt/`。
3. 有备份不等于自动完整回滚，恢复前先读 [`7th_RECOVERY.md`](7th_RECOVERY.md)。
4. 完整命令和参数见 [`4th_COMMAND-REFERENCE.md`](4th_COMMAND-REFERENCE.md)。
