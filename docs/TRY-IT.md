# 先体验 UTT（不改系统）

## 1. 不需要安装 Go

`utt` 是已经编译好的单文件程序，放在仓库根目录：

```bash
cd /path/to/UbuntuTweakTool
./utt version
```

如果你把整个仓库打包到另一台 Ubuntu 机器，直接运行同一目录下的 `utt` 即可；只有想重新编译时才需要 Go：

```bash
go build -trimpath -o utt ./cmd/utt
```

## 2. 只读命令：可以在这台电脑直接跑

以下命令只读取系统状态，不修改任何配置：

```bash
./utt version
./utt list
./utt info
./utt plan timezone --target Etc/UTC
./utt plan rtc --target utc
./utt list --profile base --config configs/host.example.json
./utt plan --profile base --config configs/host.example.json
```

输出含义：

1. `[ok]`：当前已经符合目标，执行时会跳过。
2. `[change]`：当前与目标不同，执行时会修改。
3. `[manual]`：需要人自己完成，例如 Ubuntu Pro 授权。
4. `plan` 有差异仍返回 `0`；探测失败或配置错误才返回非 `0`。

## 3. 会修改系统的命令

`apply` 和部分 `verify` 需要 root：

```bash
sudo ./utt apply timezone --target Etc/UTC --yes
./utt verify timezone --target Etc/UTC
```

1. 不要在正在使用的主机上直接跑 `apply --profile personal`。
2. 个人磁盘、Samba、Happier 会修改 `/etc/fstab`、`/etc/samba/smb.conf`、用户组和服务状态。
3. 第一次完整验收请使用一次性 VM，步骤见 `tests/integration/README.md`。
4. 备份在 `/var/backups/utt/`，索引是 `index.jsonl`；有备份不等于自动回滚。

## 4. 建议的体验顺序

1. 先跑 `list`、`info`、`plan`，熟悉输出。
2. 在自己的机器上只体验 `plan`，不要执行 `apply`。
3. 需要看真实 `apply/verify/重复执行` 时，用一次性 VM 跑 `base`。
4. 桌面、额外磁盘、Samba、Happier 分别用对应环境验收，不要混在一台日常主机上。
