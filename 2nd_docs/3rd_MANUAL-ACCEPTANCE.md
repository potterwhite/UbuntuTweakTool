# 人工验收：第一次只跑通 base

> 第一次接触 UTT 时，先读 [`START-HERE.md`](1st_START-HERE.md) 理解 `profile`、`plan`、`apply` 和 `verify`。

这是一份操作手册。第一次不需要懂 JSON、Go、磁盘 UUID 或 Git；也不要在日常主机上执行 `apply`。

## 1. 进入一次性 Ubuntu VM

助手已经创建好测试 VM，并把 `utt` 放到 `/home/utt/utt`。在宿主机终端执行：

```bash
ssh -F /tmp/utt-manual/run/ssh_config utt-vm
```

进入 VM 后确认：

```bash
~/utt version
~/utt info
```

应看到 `utt 0.2.0-dev`，以及 `role: headless` 或 `role: server`。云镜像没有桌面，因此这里不能验收 desktop。

## 2. 从零生成配置

只执行：

```bash
~/utt init
```

然后回答四个问题。第一次全部按 Enter 即可：

1. `Profile`：默认 `base`。
2. `Timezone`：默认当前时区。
3. `RTC`：默认 `utc`。
4. `APT mirror`：默认 Ubuntu 官方源。

程序会创建 `host.json`，并打印下一步命令。不需要打开或编辑这个文件。

如果想完全跳过提问：

```bash
~/utt init --defaults
```

已有 `host.json` 不会被自动覆盖；确认可以替换时才使用 `--force`。

## 3. 先看计划

```bash
~/utt plan --profile base --config ~/host.json
```

这一步只读，不会安装或修改任何东西。

判断方法：

1. `change` 表示准备修改。
2. `skip` 或 `already correct` 表示已经符合目标。
3. 有变化但命令正常结束，退出码仍为 `0`。

## 4. 真正执行并验证

在一次性 VM 中执行：

```bash
sudo ~/utt apply --profile base --config ~/host.json --yes
~/utt verify --profile base --config ~/host.json
```

第一次会刷新 APT、升级软件包并安装基础包，可能需要几分钟。

成功标准：

1. `apply` 退出码为 `0`。
2. 各模块出现 `applied` 或 `skipped`，最后自动验证通过。
3. 单独执行的 `verify` 也以 `0` 结束。
4. 如果失败，保留完整输出，不要反复执行破坏性命令；先看 `2nd_docs/7th_RECOVERY.md`。

## 5. 再跑一次，确认不会重复修改

```bash
sudo ~/utt apply --profile base --config ~/host.json --yes
```

成功标准：

1. 已完成模块显示 `skip (already correct)`。
2. 输出包含 `nothing to apply; running verification`。
3. 最后的验证仍然通过。

## 6. 确认 base 没有安装个人功能

```bash
dpkg-query -W samba smbclient cifs-utils 2>/dev/null || echo "samba not installed"
command -v happier || echo "happier not installed"
```

应看到 Samba 未安装、Happier 不存在。`base` 不会管理个人磁盘、Samba、Pro 授权或 Happier。

## 7. 结束第一轮

到这里，第一次人工验收完成。请把以下结果告诉助手：

1. `plan` 是否能正常显示。
2. `apply` 和 `verify` 是否退出 `0`。
3. 第二次 `apply` 是否全部跳过。
4. 任何报错的完整输出。

# 附录

## 附录A：后续专项验收

1. fstab：需要额外测试盘和由磁盘 UUID 生成的配置；不要在存有真实数据的磁盘上尝试。
2. Samba：需要测试共享目录、一次性 Samba 密码和 `testparm`。
3. Desktop：需要 Ubuntu Desktop VM，并实际登录桌面检查 fcitx5。
4. Happier：需要目标用户交互完成 OAuth；UTT 不接收或保存凭据。
5. Ubuntu Pro：需要机器所有者自己执行 `sudo pro attach`，token 不进入 UTT。
6. 完整批量矩阵见 `4th_tests/1st_integration/README.md`；个人配置字段见 `3rd_configs/1st_examples/host.personal.example.json`。

这些项目不属于第一次 `base` 验收，也不需要手写第一轮配置。

## 附录B：关闭并清理 VM

确认日志已保存后，在 VM 内执行：

```bash
sudo poweroff
```

VM 的磁盘都在宿主机 `/tmp/utt-manual` 下。宿主机确认 QEMU 已退出后，可由助手删除该临时目录；不要删除其他磁盘或既有 SSH 主机。
