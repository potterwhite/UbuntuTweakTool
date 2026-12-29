# 第一次使用 UTT：从生成配置开始

> 先建立整体概念：读 [`START-HERE.md`](1st_START-HERE.md)。
>
> 想知道旧 Bash/Python 脚本去了哪里：读 [`REPOSITORY-MAP.md`](5th_REPOSITORY-MAP.md)。

## 1. 不需要安装 Go

`utt` 是已经编译好的单文件程序。进入它所在的目录：

```bash
cd /path/to/UbuntuTweakTool
./utt version
```

能看到 `utt 0.2.0-dev` 就可以继续。

只有想从源码重新编译时才需要 Go：

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

## 2. 回答几个问题，自动生成配置

```bash
./utt init
```

屏幕会依次询问：

1. `Profile`：先按 Enter，使用默认的 `base`。
2. `Timezone`：先按 Enter，使用检测到的当前时区。
3. `RTC`：不确定时按 Enter，使用默认值 `utc`。
4. `APT mirror`：先按 Enter，使用默认 Ubuntu 源。

生成的文件是 `host.json`。不需要手写或编辑 JSON。

也可以一条命令接受全部默认值：

```bash
./utt init --defaults
```

默认不覆盖已有文件；确实要替换时才加 `--force`。

## 3. 先看计划，不修改系统

```bash
./utt plan --profile base --config host.json
```

输出里的含义：

1. `change`：当前状态与目标不同，apply 时会修改。
2. `skip` 或 `already correct`：已经符合目标，不需要修改。
3. `pending`：还需要刷新索引、安装软件包或完成其他工作。

`plan` 只读取和模拟，不会真正应用修改。有变化时退出码仍为 `0`。

## 4. 在一次性 Ubuntu VM 里真正执行

警告：不要在日常使用的电脑上第一次执行 `apply`。

```bash
sudo ./utt apply --profile base --config host.json --yes
./utt verify --profile base --config host.json
```

成功标准：

1. 命令退出码为 `0`。
2. 最后显示各模块验证通过。
3. 再执行一次同样的 `apply`，已完成模块应全部跳过。

`apply` 会更换 APT 源、升级软件包、安装基础软件包，并按配置设置时区和 RTC。

## 5. 可以在自己电脑上只看不改

```bash
./utt list
./utt info
./utt list --profile base --config host.json
```

这些命令只查看能力、系统信息和计划，不执行修改。

## 6. 个人功能不要第一次就全选

1. `base`：只处理通用基础项。
2. `desktop`：额外安装桌面软件和输入法环境；需要真正的 Ubuntu Desktop。
3. `personal`：额外处理磁盘挂载、Samba、Ubuntu Pro 和 Happier。
4. `personal-desktop`：同时选择桌面和个人功能。

`utt init` 不会猜测磁盘 UUID、Samba 共享或 Happier 安装路径，也不会索取密码、Pro token 或 OAuth 凭据。

个人配置和真实桌面/Happier 验收见 `2nd_docs/3rd_MANUAL-ACCEPTANCE.md`。备份位于 `/var/backups/utt/`；有备份不等于自动完整回滚，恢复前先读 `2nd_docs/7th_RECOVERY.md`。
