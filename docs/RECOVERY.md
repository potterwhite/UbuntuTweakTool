# 失败恢复与重跑

## 1. 先判断失败发生在哪里

1. 看命令输出的 `plan <module>`、`apply <module>` 或 `verify <module>` 前缀。
2. `plan` 失败表示 UTT 无法安全理解当前系统，此时尚未开始执行这批修改。
3. `apply` 失败表示该模块或它依赖的系统命令失败；前面的模块可能已经完成。
4. `verify` 失败表示命令执行结束后仍未达到目标，不能把它当成成功。
5. 保存完整终端输出；不要只复制最后一行，因为 APT、`testparm`、mount 和 systemd 的具体原因通常在前面的输出中。

## 2. 重跑的基本顺序

```bash
cd /path/to/UbuntuTweakTool
./utt plan --profile YOUR_PROFILE --config ./host.json
sudo ./utt apply --profile YOUR_PROFILE --config ./host.json
./utt verify --profile YOUR_PROFILE --config ./host.json
```

1. 先重新 `plan`，不要沿用失败前的计划。
2. 处理输出中明确要求人工处理的事项，例如磁盘未连接、用户不存在、Happier 未登录或 Ubuntu Pro 未授权。
3. 再次 `apply`。已完成的模块会跳过；文件指纹和块标记用于防止重复追加。
4. 如果 APT 在软件包配置阶段中断，先检查并修复 APT/dpkg，再考虑人工执行：

```bash
sudo dpkg --configure -a
sudo apt-get -f install
```

5. UTT 不会自动执行 `full-upgrade`、删除软件包、格式化磁盘、卸载文件系统或回滚软件包升级。

## 3. 查找改前文件

所有使用 UTT 公共备份能力的文件编辑都保存到：

```text
/var/backups/utt/<UTC时间戳>/<原始绝对路径>
```

备份索引是 JSON Lines，每行记录源文件、备份文件、SHA-256 和字节数：

```bash
sudo tail -n 30 /var/backups/utt/index.jsonl
```

只查看某一个源文件：

```bash
sudo grep '"source":"/etc/fstab"' /var/backups/utt/index.jsonl
```

“有备份”不等于“自动完整回滚”。软件包、账号、用户组、服务状态、防火墙规则、已挂载文件系统和 Happier 的 nvm/npm 状态都不会因为恢复一个文本文件而自动复原。

## 4. 各模块的验收与恢复

| 模块 | 怎么验收 | 失败后怎么处理 | 是否需要重启或人工步骤 |
|---|---|---|---|
| `timezone` | `timedatectl`；`utt verify timezone --target ...` | 检查时区名和 `timedatectl` 错误，再重跑 | 通常不需要重启；已有程序可能需要重启才能使用新时区 |
| `rtc` | `timedatectl` 中的 RTC 状态 | 检查权限、虚拟化环境和硬件 RTC 支持 | 不需要重启；双系统时间策略需人工确认 |
| `apt-mirror` | `apt-cache policy`、`apt-get update`、UTT Verify | APT 更新失败时 UTT 会恢复原 sources；仍失败则检查网络、代理和源信任配置 | 不需要重启 |
| `apt-upgrade` | `apt list --upgradable`、UTT Verify 和更新时间戳 | 看 held-back、依赖冲突和 dpkg 错误；UTT 不执行 `full-upgrade` 或删除包 | 若升级了内核、libc 或关键服务，按 APT 提示重启 |
| `base-packages` | `dpkg-query -W <package>`；UTT Verify | 看 APT 历史和依赖错误；安装不会自动回滚 | 按安装的服务决定是否重启 |
| `desktop-packages` | 桌面元包存在且所需软件包为 installed | 先确认桌面角色，再看 APT 错误；不会在 SSH 会话中仅凭 `$DISPLAY` 判断 | 注销/重新登录；部分组件需要重启 |
| `fcitx5-environment` | 检查 `/etc/profile.d/utt-fcitx5.sh` 并重新登录测试 | 可用索引中的备份恢复；非 UTT 标记文件不会被覆盖 | 必须打开新的桌面会话；外部词库和主题需另行安装 |
| `grub-cmdline` | 检查 `/etc/default/grub`；重启后看 `/proc/cmdline` | 恢复备份后执行 `sudo update-grub`；drop-in 冲突需先人工合并 | 必须重启才能最终确认 |
| `unattended-upgrades` | `systemctl status unattended-upgrades` 和软件包状态 | 明确使用 `install` 或 `remove` 重跑；不要把删除误认为安全加固 | 通常不需要重启 |
| `fstab` | `findmnt --mountpoint <target>`；UTT Verify 逐 UUID、逐挂载点检查 | 先确认磁盘已连接且 UUID 正确；挂载失败时不要反复 `mount -a`。必要时恢复 fstab 备份并执行 `sudo systemctl daemon-reload` | 不格式化、不自动卸载；修复后可执行 `sudo mount <target>`，重启后再次 Verify |
| `samba` | `testparm -s`、`systemctl status smbd`、UTT Verify | `testparm` 失败时 UTT 尝试恢复本次 smb.conf 备份；用户、组、目录和防火墙需按错误单独处理 | 需人工设置/启用 Samba 密码；UTT 不自动启用 UFW |
| `ubuntu-pro` | `pro status`、`pro security-status` | UTT 不执行 attach，也不保存 token | 必须由人交互授权和启用服务 |
| `happier` | 目标用户执行 `happier auth status --json`；UTT Verify；手机/网页发测试消息 | 先完成交互登录，再处理安装器报告的 Node、systemd、D-Bus、linger 或 sudo 阻塞；参考安装器自己的备份 | OAuth、端到端加密、守护进程日志和消息送达仍需人工确认 |

## 5. 不应做的事

1. 不要把 Ubuntu Pro token、Samba 密码或 Happier 凭据写进 host JSON、命令行参数、Git 或工单。
2. 不要在磁盘 UUID 不明确时手工复制旧 fstab 条目。
3. 不要为了让 Verify 通过而删除未知的 fstab、Samba 或 GRUB 配置。
4. 不要把 `/var/backups/utt` 当成个人数据备份或整盘镜像。
5. 不要在没有确认 SSH 规则的情况下执行 `sudo ufw enable`。
