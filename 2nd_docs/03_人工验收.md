# 人工验收：第一次只跑通 base

> 第一次接触 UTT 时，先读 [`1st_START-HERE.md`](1st_START-HERE.md)，理解 `profile`、`plan`、`apply` 和 `verify`。

这是一份操作手册。

1. 第一次不需要懂 JSON、Go、磁盘 UUID 或 Git。
2. 不要在日常主机上执行 `apply`。
3. 请使用一次性 Ubuntu VM 或可恢复的测试机。

本轮目标只有一个：在 VM 里把 `base` profile 从零跑通，并确认第二次运行不会重复修改。

## 1. 进入一次性 Ubuntu VM

前提：

1. 机器所有者已经创建并启动 `/tmp/utt-manual`。
2. 宿主机存在 `/tmp/utt-manual/run/ssh_config`。
3. VM 内的二进制位于 `/home/utt/utt`，登录后可写作 `~/utt`。
4. 如果 SSH 连不上，先由机器所有者检查 VM 电源和网络。
5. 不要假设它仍在运行。

**现在做什么**：在宿主机终端执行 SSH 登录。

```bash
ssh -F /tmp/utt-manual/run/ssh_config utt-vm
```

**为什么使用指定的 ssh 配置**：VM 的端口和主机密钥都记录在 `/tmp/utt-manual/run/ssh_config` 中。

进入 VM 后确认程序和系统信息：

```bash
~/utt version
~/utt info
```

**你会看到**：

1. 版本号 `utt 0.2.0-dev`。
2. `role: headless` 或 `role: server`。

云镜像没有桌面，因此这里不能验收 desktop profile。

**下一步**：保持 SSH 会话，进入第 2 节生成配置。

## 2. 从零生成配置

**现在做什么**：运行交互式初始化。

```bash
~/utt init
```

然后回答四个问题。第一次全部按 Enter 即可：

1. `Machine type`：默认 `base Ubuntu`。
2. `Timezone`：默认当前时区。
3. `RTC`：默认 `utc`。
4. `APT mirror`：默认 Ubuntu 官方源。

**你会看到**：

1. 程序在当前目录创建 `host.json`。
2. 屏幕打印下一步命令。

不需要打开或编辑 `host.json`。

如果想完全跳过提问：

```bash
~/utt init --defaults
```

覆盖规则：

1. 已有 `host.json` 不会被自动覆盖。
2. 确认可以替换时，才使用 `--force`。

## 3. 先看计划

**现在做什么**：对 `base` 运行只读计划。

```bash
~/utt plan --profile base --config ~/host.json
```

**为什么**：在修改系统前确认将要发生的动作。

这一步只读，不会安装或修改任何东西。

判断方法：

1. `change` 表示准备修改。
2. `skip` 或 `already correct` 表示已经符合目标。
3. 有变化但命令正常结束时，退出码仍为 `0`。

**下一步**：确认计划可以接受后，进入第 4 节执行。

## 4. 真正执行并验证

**现在做什么**：在一次性 VM 中依次执行应用和复查。

```bash
sudo ~/utt apply --profile base --config ~/host.json --yes
~/utt verify --profile base --config ~/host.json
```

**你会看到**：

1. 第一次会刷新 APT、升级软件包并安装基础包，可能需要几分钟。
2. 各模块出现 `applied` 或 `skipped`。
3. `apply` 末尾会自动运行验证。

成功标准：

1. `apply` 退出码为 `0`。
2. 各模块出现 `applied` 或 `skipped`，最后自动验证通过。
3. 单独执行的 `verify` 也以 `0` 结束。

如果失败：

1. 保留完整输出。
2. 不要反复执行破坏性命令。
3. 先读 [`7th_RECOVERY.md`](7th_RECOVERY.md)。

## 5. 再跑一次，确认不会重复修改

**现在做什么**：再次执行相同的 `apply`。

```bash
sudo ~/utt apply --profile base --config ~/host.json --yes
```

**为什么**：验证 UTT 是幂等的，已经符合目标的模块不应被重复修改。

成功标准：

1. 已完成模块显示 `skip (already correct)`。
2. 输出包含 `nothing to apply; running verification`。
3. 最后的验证仍然通过。

## 6. 确认 base 没有安装个人功能

**现在做什么**：检查 Samba 和 Happier 是否不存在。

```bash
dpkg-query -W samba smbclient cifs-utils 2>/dev/null || echo "samba not installed"
command -v happier || echo "happier not installed"
```

**你会看到**：

1. Samba 相关软件包未安装，或输出 `samba not installed`。
2. Happier 命令不存在，或输出 `happier not installed`。

这符合 `base` 的边界：它不会管理个人磁盘、Samba、Pro 授权或 Happier。

## 7. 结束第一轮

到这里，第一次人工验收完成。

**现在做什么**：把以下结果告诉助手。

1. `plan` 是否能正常显示。
2. `apply` 和 `verify` 是否退出 `0`。
3. 第二次 `apply` 是否全部跳过。
4. 任何报错的完整输出。

关闭和清理 VM 的步骤见附录 B。

# 附录

## 附录A：后续专项验收

这些项目不属于第一次 `base` 验收，也不需要手写第一轮配置。

1. fstab：
   - 需要额外测试盘和由磁盘 UUID 生成的配置。
   - 不要在存有真实数据的磁盘上尝试。
2. Samba：需要测试共享目录、一次性 Samba 密码和 `testparm`。
3. Desktop：需要 Ubuntu Desktop VM，并实际登录桌面检查 fcitx5。
4. Happier：
   - 需要目标用户交互完成 OAuth。
   - UTT 不接收或保存凭据。
5. Ubuntu Pro：需要机器所有者自己执行 `sudo pro attach`，token 不进入 UTT。
6. 完整批量矩阵见 [`../4th_tests/1st_integration/README.md`](../4th_tests/1st_integration/README.md)。
7. 个人配置字段见 [`../3rd_configs/1st_examples/host.personal.example.json`](../3rd_configs/1st_examples/host.personal.example.json)。

## 附录B：关闭并清理 VM

确认日志已保存后，在 VM 内执行：

```bash
sudo poweroff
```

VM 的磁盘都在宿主机 `/tmp/utt-manual` 下。

1. 宿主机确认 QEMU 已退出后，可由助手删除该临时目录。
2. 不要删除其他磁盘。
3. 不要删除既有 SSH 主机配置。
