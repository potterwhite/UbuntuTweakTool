# 旧 Bash 功能迁移清单

对照对象：`1st_src/2nd_bash/UbuntuTweakTool.sh`。结论只表示代码中的处置方式，不表示所有新模块都已在真实 Desktop、物理机或多磁盘环境完成验收。

| 旧功能 | 新归宿 | 结论与边界 |
|---|---|---|
| 硬编码 Jammy/USTC APT 源、proposed 源和整文件覆盖 | `apt-mirror` + `apt-upgrade` | 已迁移；镜像由配置指定，只改可信 Ubuntu 条目，不自动启用 proposed |
| `apt update`、`apt upgrade -y` | `apt-upgrade` | 已迁移；增加模拟、索引新鲜度、下载失败和 held-back 检查，不执行 `full-upgrade` |
| `curl`、`git`、`vim`、`nmap`、`pigz` 等基础包 | `base-packages` / `base` | 已迁移；22.04、24.04 使用显式目录 |
| 基础段里的 `samba`、`smbclient`、`cifs-utils` | `samba`；客户端工具暂不迁移 | 服务端进入可选 `personal`；`smbclient`、`cifs-utils` 不再属于基础清单，需要时另建明确的客户端模块 |
| 凭 `$DISPLAY` 安装 VLC、screenfetch、fcitx5、gnome-tweaks、dconf-editor | `desktop-packages` / `desktop` | 已迁移；角色改看桌面元包，SSH 中也能识别 Desktop；非桌面主机会停止 |
| 重复安装 gnome-tweaks、单独安装 Chromium | `desktop-packages` | 已合并，不再按交互段落重复执行 |
| Cursor 的 `libfuse2` | `desktop-packages` | 已迁移；22.04 使用 `libfuse2`，24.04 使用 `libfuse2t64` |
| 删除 `unattended-upgrades` | `unattended-upgrades --target remove\|install` | 已迁移为显式可选模块，不进入默认 `base`，避免静默降低安全更新能力 |
| 清空 GRUB 命令行并 `update-grub` | `grub-cmdline` | 已迁移；目标必须显式提供，`--target=` 才表示空值；复杂 drop-in 会阻止修改 |
| 交互式输入 Pro token 并 `pro attach <token>` | `ubuntu-pro` | 改为纯人工状态/授权提示；token 不进入参数、JSON、日志或 Git |
| 默认 `Asia/Hong_Kong` 的时区设置 | `timezone` / `base` | 已迁移；目标必须由配置或 `--target` 明确给出，不把个人默认值当成通用值 |
| 强制 RTC 为 local | `rtc --target local\|utc` / `base` | 已迁移；两种目标都显式支持，不预置个人选择 |
| 固定三块磁盘、交互式选 UUID、任意 UUID 已存在就跳过整批 | `fstab` / `personal` | 已重写为配置中的逐 UUID、逐挂载点检查；会检查设备存在、挂载点冲突、活动挂载 UUID 和 UTT 管理块 |
| 固定 `/mnt/256gb_...` 等个人路径 | `host.json` 的 `mounts` | 已移出代码；只允许 `/mnt`、`/media` 下的专用挂载目录，选项必须含 `nofail` |
| fcitx5 中文包和 GTK/Qt frontends | `desktop-packages` | 已迁移 |
| 直接追加 `/etc/profile` 的 fcitx5 环境变量 | `fcitx5-environment` | 改为独立的 `/etc/profile.d/utt-fcitx5.sh`，带 UTT 标记、指纹、备份和幂等检查 |
| 运行交互式 `im-config`、`fcitx5-configtool` | 软件包进入桌面清单，交互配置暂不自动迁移 | UTT 不模拟图形交互；由用户在新桌面会话中运行 |
| 下载固定版本 zhwiki 词典 | 暂不迁移 | 外部下载地址、版本和每用户词库仍需单独维护；不把大型二进制词典塞进系统层 |
| clone Catppuccin fcitx5 主题并复制到用户目录 | 暂不迁移 | 属于每用户外观偏好和外部供应链，保留为人工/独立配置，不阻塞输入法核心 |
| Samba 安装、smbd/nmbd 重启、UFW 允许并启用 | `samba` / `personal` | 已迁移核心服务；只重启 `smbd`，UFW 规则可选，**不自动启用 UFW**，避免切断 SSH |
| 固定创建 `sambashare`、`sambaadmin` 账号/目录和交互设置密码 | `samba.groups/users/directories` | 已泛化；可创建系统组、把已有本地用户加入组、确保目录 owner/group/mode；不自动创建登录用户，不代设 Samba 密码 |
| 固定两个 share 和大段说明注释 | `samba.shares` | 已迁移为配置驱动，只替换 UTT 管理块；块外同名 share 会拒绝 |
| 可选外部 `batch_backup_system_origin_configs.sh` | UTT 公共文件备份；完整系统备份不迁移 | UTT 只保存被编辑文件的改前副本和索引，不替代完整系统/个人数据备份 |
| `all` 参数和每段独立确认 | 统一 profile 规划、一次确认、逐模块 Verify | 已废弃旧交互模型；外部调用可用 `--yes`，但秘密和歧义仍会停止 |
| 下载、转码、媒体、GPU、GPIO、网络备份等独立脚本 | 不进入 UTT | 继续保留在原工具目录；它们不是通用系统配置层的必要模块 |

## 明确废弃的旧做法

1. 不再根据 `$DISPLAY` 判断是否安装桌面软件。
2. 不再用“fstab 中任意位置存在 UUID”决定整批跳过。
3. 不再把机器 UUID、挂载目录、Samba 用户名和镜像地址写死在主脚本中。
4. 不再把 Pro token、Samba 密码或其他秘密放到命令行参数中。
5. 不再无提示启用 UFW、格式化磁盘、运行 `full-upgrade` 或自动删除软件包。
6. 不再把“命令执行过”当作 Verify 成功；每个模块必须重新检查目标状态。
