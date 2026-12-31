# 失败恢复与重跑

本文按以下顺序组织：

1. 先判断失败发生在哪个阶段。
2. 再查找备份并执行恢复或重跑。
3. 最后按模块验证结果。

完整命令、flag 和退出码见 [`4th_COMMAND-REFERENCE.md`](4th_COMMAND-REFERENCE.md)。

## 1. 先判断失败发生在哪里

1. 看命令输出中的 `plan <module>`、`apply <module>` 或 `verify <module>` 前缀。
2. `plan` 失败：UTT 无法安全理解当前系统。此时这批修改尚未开始执行。
3. `apply` 失败：该模块或它依赖的系统命令失败。前面的模块可能已经完成。
4. `verify` 失败：命令执行结束后仍未达到目标。不能把它当成成功。
5. 保存完整终端输出。不要只复制最后一行。
6. APT、`testparm`、mount 和 systemd 的具体失败原因通常在更靠前的输出中。

## 2. 恢复前先找到改前文件

### 2.1 备份位置

所有使用 UTT 公共备份能力的文件编辑，都保存到：

```text
/var/backups/utt/<UTC时间戳>/<原始绝对路径>
```

例如原文件是 `/etc/fstab`，且 UTC 时间戳目录为 `20261222T083000Z`，对应备份类似：

```text
/var/backups/utt/20261222T083000Z/etc/fstab
```

### 2.2 查询备份索引

备份索引是 JSON Lines 文件 `/var/backups/utt/index.jsonl`。每行的 JSON 字段为：

1. `source`：源文件路径。
2. `backup`：备份文件路径。
3. `sha256`：备份内容的 SHA-256 哈希。
4. `bytes`：备份文件字节数。
5. `timestamp`：记录时间，格式为 RFC3339。

查看最近 30 条备份记录：

```bash
sudo tail -n 30 /var/backups/utt/index.jsonl
```

只查看某一个源文件，例如 `/etc/fstab`：

```bash
sudo grep '"source":"/etc/fstab"' /var/backups/utt/index.jsonl
```

### 2.3 手动恢复单个文件的通用步骤

“有备份”不代表可以自动完整回滚。需要恢复某个文本文件时，按以下步骤手动操作：

1. 用 2.2 的索引确认备份路径。
2. 先用 `diff` 比较备份与当前文件，确认差异内容：

```bash
sudo diff -u /var/backups/utt/<UTC时间戳>/etc/fstab /etc/fstab
```

3. 确认需要回退后，用 `cp -a` 复制回原始路径：

```bash
sudo cp -a /var/backups/utt/<UTC时间戳>/etc/fstab /etc/fstab
```

4. 用 `ls -l` 核对恢复后文件的 owner、group 和权限。如有偏差，用 `sudo chown` 或 `sudo chmod` 修正。
5. 注意备份文件保存权限通常为 `0600`。`cp -a` 会保留该权限，恢复系统文件后可能需要改回原权限。例如 `/etc/fstab` 通常是 `0644`。
6. 按第 3、4 节完成对应模块的后续命令和验证。

注意：

1. 上面的 `/etc/fstab` 只是示例，请替换成索引中查到的真实备份路径和原始路径。
2. 恢复 `/etc/fstab` 后需要执行 `sudo systemctl daemon-reload`。
3. 恢复 `/etc/default/grub` 后需要执行 `sudo update-grub`。
4. 非 UTT 标记的文件不会被 UTT 覆盖，也不在 UTT 备份范围内。

### 2.4 备份不能回滚的内容

以下状态不会因为恢复一个文本文件而自动复原：

1. 软件包的安装、升级和删除结果。
2. 账号和用户组。
3. 服务运行状态。
4. 防火墙规则。
5. 已挂载的文件系统。
6. Happier 的 nvm/npm 状态和认证状态。

`/var/backups/utt` 只是文件级改前备份，不是个人数据备份，也不是整盘镜像。

## 3. 修复与重跑

### 3.1 重跑的基本顺序

```bash
cd /path/to/UbuntuTweakTool
./utt plan --profile YOUR_PROFILE --config ./host.json
sudo ./utt apply --profile YOUR_PROFILE --config ./host.json
./utt verify --profile YOUR_PROFILE --config ./host.json
```

执行要点：

1. 先重新运行 `plan`，不要沿用失败前的旧计划。
2. 先处理输出中明确要求人工处理的事项。例如磁盘未连接、用户不存在、Happier 未登录、Ubuntu Pro 未授权。
3. 再次运行 `apply`。已完成的模块会跳过。
4. 文件指纹和 UTT 块标记用于防止重复追加。

### 3.2 APT/dpkg 中断后的修复

如果 APT 在软件包配置阶段中断，先检查并修复 APT/dpkg，再考虑人工执行：

```bash
sudo dpkg --configure -a
sudo apt-get -f install
```

### 3.3 UTT 不会自动执行的恢复动作

1. 不会自动执行 `full-upgrade`。
2. 不会自动删除软件包。
3. 不会格式化磁盘。
4. 不会卸载文件系统。
5. 不会回滚软件包升级。

## 4. 各模块的恢复与人工步骤

| 模块 | 失败后怎么处理 | 需要的重启或人工步骤 |
|---|---|---|
| `timezone` | 检查时区名和 `timedatectl` 错误，再重跑 | 通常不需要重启。已有程序可能需要重启才能使用新时区 |
| `rtc` | 检查权限、虚拟化环境和硬件 RTC 支持 | 不需要重启。双系统时间策略需人工确认 |
| `apt-mirror` | APT 更新失败时 UTT 会恢复原 sources。仍失败则检查网络、代理和源信任配置 | 不需要重启 |
| `apt-upgrade` | 查看 held-back、依赖冲突和 dpkg 错误。UTT 不执行 `full-upgrade` 或删除包 | 若升级了内核、libc 或关键服务，按 APT 提示重启 |
| `base-packages` | 查看 APT 历史和依赖错误。安装不会自动回滚 | 按安装的服务决定是否重启 |
| `desktop-packages` | 先确认桌面角色，再查看 APT 错误。不会在 SSH 会话中仅凭 `$DISPLAY` 判断 | 注销并重新登录。部分组件需要重启 |
| `fcitx5-environment` | 可用索引中的备份恢复。非 UTT 标记文件不会被覆盖 | 必须打开新的桌面会话。外部词库和主题需另行安装 |
| `grub-cmdline` | 恢复备份后执行 `sudo update-grub`。drop-in 冲突需先人工合并 | 必须重启才能最终确认 |
| `unattended-upgrades` | 明确使用 `install` 或 `remove` 重跑。不要把删除误认为安全加固 | 通常不需要重启 |
| `fstab` | 先确认磁盘已连接且 UUID 正确。挂载失败时不要反复执行 `mount -a`。必要时恢复 fstab 备份并执行 `sudo systemctl daemon-reload` | 不格式化、不自动卸载。修复后可执行 `sudo mount <target>`，重启后再次 Verify |
| `samba` | `testparm` 失败时 UTT 尝试恢复本次 smb.conf 备份。用户、组、目录和防火墙需按错误单独处理 | 需人工设置并启用 Samba 密码。UTT 不自动启用 UFW |
| `ubuntu-pro` | UTT 不执行 attach，也不保存 token | 必须由人交互授权并启用服务 |
| `happier` | 先完成交互登录，再处理安装器报告的 Node、systemd、D-Bus、linger 或 sudo 阻塞。参考安装器自己的备份 | OAuth、端到端加密、守护进程日志和消息送达仍需人工确认 |

## 5. 恢复后按模块验证

| 模块 | 验证方法 |
|---|---|
| `timezone` | `timedatectl`<br>`utt verify timezone --target ...` |
| `rtc` | `timedatectl` 中的 RTC 状态 |
| `apt-mirror` | `apt-cache policy`<br>`apt-get update`<br>UTT Verify |
| `apt-upgrade` | `apt list --upgradable`<br>UTT Verify 和更新时间戳 |
| `base-packages` | `dpkg-query -W <package>`<br>UTT Verify |
| `desktop-packages` | 桌面元包存在，且所需软件包状态为 installed |
| `fcitx5-environment` | 检查 `/etc/profile.d/utt-fcitx5.sh`，并重新登录测试 |
| `grub-cmdline` | 检查 `/etc/default/grub`<br>重启后查看 `/proc/cmdline` |
| `unattended-upgrades` | `systemctl status unattended-upgrades` 和软件包状态 |
| `fstab` | `findmnt --mountpoint <target>`<br>UTT Verify 逐 UUID、逐挂载点检查 |
| `samba` | `testparm -s`<br>`systemctl status smbd`<br>UTT Verify |
| `ubuntu-pro` | `pro status`<br>`pro security-status` |
| `happier` | 目标用户执行 `happier auth status --json`<br>UTT Verify<br>用手机或网页发送测试消息 |

通用验证顺序：

1. 先运行对应模块的 `./utt verify MODULE`。
2. 再运行表中的只读系统命令交叉确认。
3. 需要重启或重新登录的模块，完成后再执行一次 verify。
4. 验证仍失败时，回到第 1 节重新判断阶段，不要反复执行破坏性命令。

## 6. 不应做的事

1. 不要把 Ubuntu Pro token、Samba 密码或 Happier 凭据写进 host JSON、命令行参数、Git 或工单。
2. 不要在磁盘 UUID 不明确时手工复制旧 fstab 条目。
3. 不要为了让 Verify 通过而删除未知的 fstab、Samba 或 GRUB 配置。
4. 不要把 `/var/backups/utt` 当成个人数据备份或整盘镜像。
5. 不要在没有确认 SSH 规则的情况下执行 `sudo ufw enable`。
