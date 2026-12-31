# 旧 Bash 功能迁移清单

对照对象：[`1st_src/2nd_legacy/UbuntuTweakTool.sh`](../1st_src/2nd_legacy/UbuntuTweakTool.sh)。

结论范围：

1. 下表“已迁移”等结论只表示代码中的处置方式。
2. 它们不表示所有新模块都已在真实 Desktop、物理机或多磁盘环境完成验收。
3. 真实验收状态见 [批量系统验收记录](../4th_tests/1st_integration/README.md)。

## 1. 状态词含义

1. **已迁移**：旧逻辑已有对应的 Go 模块或配置归宿。
2. **已重写**：保留目标，但实现模型改为配置驱动、幂等检查和指纹保护。
3. **显式可选**：模块存在，但不进入默认 profile，必须显式指定目标。
4. **暂不迁移**：保留人工或独立配置方式，不进入 UTT。
5. **已废弃**：旧交互模型或旧做法明确不再使用。
6. **验收状态另计**：代码迁移不等于真实验收，速览见第 3 节。

## 2. 逐项迁移表

| # | 旧功能 | 新归宿 | 处置结论与边界 |
|---|---|---|---|
| 1 | 硬编码 Jammy/USTC APT 源、proposed 源和整文件覆盖 | `apt-mirror` + `apt-upgrade` | 已迁移。<br>镜像由配置指定。<br>只改可信 Ubuntu 条目。<br>不自动启用 proposed。 |
| 2 | `apt update`、`apt upgrade -y` | `apt-upgrade` | 已迁移。<br>增加模拟、索引新鲜度、下载失败和 held-back 检查。<br>不执行 `full-upgrade`。 |
| 3 | `curl`、`git`、`vim`、`nmap`、`pigz` 等基础包 | `base-packages` / `base` | 已迁移。<br>22.04、24.04 使用显式目录。 |
| 4 | 基础段里的 `samba`、`smbclient`、`cifs-utils` | `samba`<br>客户端工具暂不迁移 | 服务端进入可选 `personal`。<br>`smbclient`、`cifs-utils` 不再属于基础清单。<br>需要时另建明确的客户端模块。 |
| 5 | 凭 `$DISPLAY` 安装 VLC、screenfetch、fcitx5、gnome-tweaks、dconf-editor | `desktop-packages` / `desktop` | 已迁移。<br>角色改看桌面元包。<br>SSH 中也能识别 Desktop。<br>非桌面主机会停止。 |
| 6 | 重复安装 gnome-tweaks、单独安装 Chromium | `desktop-packages` | 已合并。<br>不再按交互段落重复执行。 |
| 7 | Cursor 的 `libfuse2` | `desktop-packages` | 已迁移。<br>22.04 使用 `libfuse2`。<br>24.04 使用 `libfuse2t64`。 |
| 8 | 删除 `unattended-upgrades` | `unattended-upgrades --target remove\|install` | 已迁移为显式可选模块。<br>不进入默认 `base`。<br>避免静默降低安全更新能力。 |
| 9 | 清空 GRUB 命令行并 `update-grub` | `grub-cmdline` | 已迁移。<br>目标必须显式提供。<br>`--target=` 才表示空值。<br>复杂 drop-in 会阻止修改。 |
| 10 | 交互式输入 Pro token 并 `pro attach <token>` | `ubuntu-pro` | 改为纯人工状态/授权提示。<br>token 不进入参数、JSON、日志或 Git。 |
| 11 | 默认 `Asia/Hong_Kong` 的时区设置 | `timezone` / `base` | 已迁移。<br>目标必须由配置或 `--target` 明确给出。<br>不把个人默认值当成通用值。 |
| 12 | 强制 RTC 为 local | `rtc --target local\|utc` / `base` | 已迁移。<br>两种目标都显式支持。<br>不预置个人选择。 |
| 13 | 固定三块磁盘、交互式选 UUID、任意 UUID 已存在就跳过整批 | `fstab` / `personal` | 已重写为配置中的逐 UUID、逐挂载点检查。<br>检查设备存在、挂载点冲突、活动挂载 UUID 和 UTT 管理块。 |
| 14 | 固定 `/mnt/256gb_...` 等个人路径 | `host.json` 的 `mounts` | 已移出代码。<br>只允许 `/mnt`、`/media` 下的专用挂载目录。<br>选项必须含 `nofail`。 |
| 15 | fcitx5 中文包和 GTK/Qt frontends | `desktop-packages` | 已迁移。 |
| 16 | 直接追加 `/etc/profile` 的 fcitx5 环境变量 | `fcitx5-environment` | 改为独立的 `/etc/profile.d/utt-fcitx5.sh`。<br>带 UTT 标记、指纹、备份和幂等检查。 |
| 17 | 运行交互式 `im-config`、`fcitx5-configtool` | 软件包进入桌面清单<br>交互配置暂不自动迁移 | UTT 不模拟图形交互。<br>由用户在新桌面会话中运行。 |
| 18 | 下载固定版本 zhwiki 词典 | 暂不迁移 | 外部下载地址、版本和每用户词库仍需单独维护。<br>不把大型二进制词典塞进系统层。 |
| 19 | clone Catppuccin fcitx5 主题并复制到用户目录 | 暂不迁移 | 属于每用户外观偏好和外部供应链。<br>保留为人工/独立配置。<br>不阻塞输入法核心。 |
| 20 | Samba 安装、smbd/nmbd 重启、UFW 允许并启用 | `samba` / `personal` | 已迁移核心服务。<br>只重启 `smbd`。<br>UFW 规则可选。<br>**不自动启用 UFW**，避免切断 SSH。 |
| 21 | 固定创建 `sambashare`、`sambaadmin` 账号/目录和交互设置密码 | `samba.groups/users/directories` | 已泛化。<br>可创建系统组。<br>可把已有本地用户加入组。<br>确保目录 owner/group/mode。<br>不自动创建登录用户。<br>不代设 Samba 密码。 |
| 22 | 固定两个 share 和大段说明注释 | `samba.shares` | 已迁移为配置驱动。<br>只替换 UTT 管理块。<br>块外同名 share 会拒绝。 |
| 23 | 可选外部 `batch_backup_system_origin_configs.sh` | UTT 公共文件备份<br>完整系统备份不迁移 | UTT 只保存被编辑文件的改前副本和索引。<br>不替代完整系统/个人数据备份。 |
| 24 | `all` 参数和每段独立确认 | 统一 profile 规划、一次确认、逐模块 Verify | 已废弃旧交互模型。<br>外部调用可用 `--yes`。<br>但遇到秘密和歧义仍会停止。 |
| 25 | 下载、转码、媒体、GPU、GPIO、网络备份等独立脚本 | 不进入 UTT | 继续保留在原工具目录。<br>它们不是通用系统配置层的必要模块。 |

模块实现代码位于 [`1st_src/1st_utt/internal/modules/`](../1st_src/1st_utt/internal/modules/)，模块摘要位于 [`1st_src/1st_utt/internal/catalog/catalog.go`](../1st_src/1st_utt/internal/catalog/catalog.go)。

## 3. 真实验收状态速览

截至 `v0.2.0-dev` 与 2026-12-22 单次一次性 Server VM 批次。完整证据和未覆盖项见 [集成验收记录](../4th_tests/1st_integration/README.md) 第 11 节。

| 模块或能力组 | 代码迁移状态 | 真实验收状态 |
|---|---|---|
| `apt-mirror`、`apt-upgrade`、`base-packages`、`timezone`、`rtc` | 已迁移 | 单次 Ubuntu 24.04 Server VM 批次通过。<br>22.04 未验证/待验收。 |
| `fstab` | 已重写 | 单次 VM 的首配、幂等、冲突、重启持久性通过。<br>非 UTT 条目的人工合并场景未单独演练，待验收。 |
| `samba` | 已迁移、已泛化 | 单次 VM 的服务生命周期和 `smbclient -A` 本机认证通过。<br>组创建、用户补充组未单独演练。<br>真实客户端跨机读写未验证/待验收。 |
| `desktop-packages`、`fcitx5-environment` | 已迁移 | 未验证/待验收，需要独立桌面 VM 和桌面会话。 |
| `ubuntu-pro` | 改为纯人工提示 | 未验证/待验收，真实授权流程未走。 |
| `happier` | 包装器已接入 | 部分通过。<br>未启用时正确 skip。<br>配置和认证前置逻辑由单元测试覆盖。<br>完整安装、OAuth、移动端配对和守护进程未验证/待验收。 |
| `grub-cmdline`、`unattended-upgrades` | 显式可选模块 | 未验证/待验收。 |
| 改前备份、指纹、失败续跑 | 已迁移 | 备份索引在单次 VM 验证通过。<br>指纹漂移和中断续跑未在真实 VM 制造，待验收。 |
| zhwiki 词典、Catppuccin 主题、图形 `im-config` | 暂不迁移或人工 | 不适用自动化验收。 |

## 4. 明确废弃的旧做法

1. 不再根据 `$DISPLAY` 判断是否安装桌面软件。
2. 不再用“fstab 中任意位置存在 UUID”决定整批跳过。
3. 不再把机器 UUID、挂载目录、Samba 用户名和镜像地址写死在主脚本中。
4. 不再把 Pro token、Samba 密码或其他秘密放到命令行参数中。
5. 不再无提示启用 UFW、格式化磁盘、运行 `full-upgrade` 或自动删除软件包。
6. 不再把“命令执行过”当作 Verify 成功。
   1. 每个模块必须重新检查目标状态。

## 5. 相关文档

1. 脚本和目录总地图：[5th_REPOSITORY-MAP.md](5th_REPOSITORY-MAP.md)。
2. 批量系统验收清单：[`4th_tests/1st_integration/README.md`](../4th_tests/1st_integration/README.md)。
3. 失败恢复与重跑边界：[7th_RECOVERY.md](7th_RECOVERY.md)。
