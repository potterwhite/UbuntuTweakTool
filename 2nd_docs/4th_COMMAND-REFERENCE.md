# UbuntuTweakTool 命令参考

UTT 是用 Go 编写的模块化 Ubuntu 主机配置与恢复引擎。

工作方式：

1. 执行前先做计划。
2. 调用外部命令时使用参数数组（argument arrays），不拼接 shell 字符串。
3. 已经符合目标状态的工作会跳过。
4. 每个模块 apply 后都会执行 verify。

> **验证状态：**
>
> 1. 2026-12-22 的一次 Ubuntu 24.04 Server 一次性 VM 批次，记录了 CLI 退出码、`base` 隔离、fstab、Samba、备份索引和 Happier 未启用时 skip。
> 2. 桌面/fcitx5 与完整的 Happier 安装、OAuth 流程仍需要单独的环境运行验证。
> 3. `grub-cmdline` 和 `unattended-upgrades` 已有模块单元测试。
>    1. 当前仓库的集成验收记录没有保留独立真实系统批次。
>    2. 因此不写成“已完成 VM 验收”。
> 4. Ubuntu 22.04、物理 Server/Desktop、arm64、复杂第三方 APT 布局均未验证。
> 5. 旧主脚本保留在 `1st_src/2nd_legacy/`，仅作为迁移参考。
> 6. 独立 Bash/Python 工具箱保留在 `1st_src/9th_toolbox/`，不属于 UTT profile。

## 文档导航

1. 新用户或非代码阅读路径：[`2nd_docs/1st_START-HERE.md`](1st_START-HERE.md)
2. 第一批命令：[`2nd_docs/2nd_TRY-IT.md`](2nd_TRY-IT.md)
3. 手动 VM 验收：[`2nd_docs/3rd_MANUAL-ACCEPTANCE.md`](3rd_MANUAL-ACCEPTANCE.md)
4. 旧 Bash/Python 工具去向：[`2nd_docs/5th_REPOSITORY-MAP.md`](5th_REPOSITORY-MAP.md)
5. 旧 UbuntuTweakTool 功能迁移明细：[`2nd_docs/6th_LEGACY-MIGRATION.md`](6th_LEGACY-MIGRATION.md)
6. 恢复与备份边界：[`2nd_docs/7th_RECOVERY.md`](7th_RECOVERY.md)

## 构建与测试

```bash
/usr/local/go/bin/go test -count=1 ./...
/usr/local/go/bin/go vet ./...
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

注意：

1. 实现只使用 Go 标准库。
2. 如果 `go` 已经在 `PATH` 上，不需要显式添加 `/usr/local/go/bin/` 前缀。

## 命令总览

```bash
./utt --help
./utt --help-all
./utt init
./utt list
./utt info
./utt version
./utt plan   MODULE [--target VALUE] [--config HOST.json]
./utt apply  MODULE [--target VALUE] [--config HOST.json] [--yes]
./utt verify MODULE [--target VALUE] [--config HOST.json]
```

帮助层级：

1. `utt` 或 `utt --help`：新手短路径。
2. `utt --help-all`：完整模块、flag 和高级命令。

是否修改系统一览：

| 命令 | 作用 | 是否修改系统 |
|---|---|---|
| `init` | 问答式生成主机 JSON 配置 | 只写配置文件，不执行任何系统修改 |
| `list` | 列出 profile、模块，或预览某个 profile | 否 |
| `info` | 打印操作系统、架构、角色证据 | 否 |
| `version` | 打印版本 | 否 |
| `plan` | 只读探测并打印计划 | 否 |
| `apply` | 执行计划中的必要修改并逐项验证 | 是 |
| `verify` | 重新检查目标状态 | 否 |

### `init`

1. 作用：询问少量基础问题，使用探测到的值或安全默认值，写出主机 JSON 配置。
2. 不会 apply 任何变更。
3. 不会索要任何密钥。
4. 交互菜单突出 `base` 和 `desktop`。
5. `personal` 与 `personal-desktop` 可通过显式 `--profile` 使用，但 init 只生成基础字段。
6. 每一项括号中的默认值，直接按 Enter 即可接受。
7. 非交互方式：

```bash
./utt init --defaults
```

也可以显式传入 `--profile`、`--timezone`、`--rtc`、`--mirror`。

8. 默认输出文件是 `host.json`。
9. 使用 `--output` 选择其他路径。
10. 已存在的文件不会被覆盖，除非显式设置 `--force`。

### `list`

1. 不带 `--profile` 时：列出内置 profile 和模块。
2. 该列表不代表实时系统状态。
3. 带 `--profile NAME --config HOST.json` 时：对该 profile 做计划，每个模块打印一行简明状态。

通用形式：

```bash
./utt list --profile NAME --config HOST.json
```

示例：

```bash
./utt list --profile base --config ./host.json
```

### `info`

打印 OS、架构和系统角色的判断证据。

### `version`

打印 UTT 版本。外部调用方应先执行本命令确认版本。

### `plan`

1. 执行只读探测。
2. 打印当前状态、目标状态、待办工作和人工指引。
3. 计划中包含待执行变更时，命令仍然算成功，退出码为 `0`。

```bash
./utt plan MODULE [--target VALUE] [--config HOST.json]
```

### `apply`

1. 先对整个选择范围做计划。
2. 展示将要发生的变更。
3. 除非设置 `--yes`，否则只询问一次确认。
4. 只应用需要执行的模块。
5. 每个模块 apply 后立即 verify。

```bash
sudo ./utt apply MODULE [--target VALUE] [--config HOST.json] [--yes]
```

### `verify`

1. 绝不修改系统。
2. 按请求的目标状态重新检查一遍。

```bash
./utt verify MODULE [--target VALUE] [--config HOST.json]
```

### 退出码

| 退出码 | 含义 |
|---|---|
| `0` | 命令完成。对于 `plan`，也包括“计划成功且存在待执行变更”的情况 |
| `1` | 计划探测、apply、验证或运行时失败。检查输出中的 `plan/apply/verify <module>` 上下文 |
| `2` | 命令语法错误、未知模块/profile、主机配置不可读或无效、外部 profile 无效 |

### 机器可读输出约定

1. 目前还没有稳定的机器可读 JSON 输出契约。
2. 外部调用方应先检查 `utt version`。
3. 然后使用 `plan`、`apply --yes`、`verify`，并依据上述退出码判断结果。
4. 不要把面向人类的输出文本当成稳定 API 解析。

## 内置 Profile

| Profile | 模块顺序 |
|---|---|
| `base` | `apt-mirror → apt-upgrade → base-packages → timezone → rtc` |
| `desktop` | `base` 加 `desktop-packages → fcitx5-environment` |
| `personal` | `base` 加 `fstab → samba → ubuntu-pro → happier` |
| `personal-desktop` | `desktop` 再加 personal 的全部模块 |

Profile 隔离规则：

1. `base` 绝不触碰个人挂载、Samba、Ubuntu Pro、Happier、GRUB 或 unattended-upgrades。
2. `desktop` 绝不运行 fstab、Samba、Ubuntu Pro 或 Happier。
3. `personal` 不安装桌面软件包。
4. `personal-desktop` 是上述两者的显式组合。
5. `samba` 或 `happier` 对象缺失时，对应模块禁用。
6. `mounts` 为空时，`fstab` 是空操作（no-op）。
7. `ubuntu-pro` 只能人工执行，UTT 不会自行附加账号。

### 生成配置并跑通 `base`

不想手写 JSON 时，运行：

```bash
./utt init
```

然后按照 `init` 打印的命令执行。等价的手动流程：

```bash
./utt plan --profile base --config ./host.json
sudo ./utt apply --profile base --config ./host.json --yes
./utt verify --profile base --config ./host.json
```

生成的配置不会填写个人磁盘、Samba 和 Happier。UTT 不会猜测任何个人值。

完整的个人配置示例在 [`3rd_configs/1st_examples/host.personal.example.json`](../3rd_configs/1st_examples/host.personal.example.json)。

JSON 解码使用 `DisallowUnknownFields`：

1. 拼写错误的设置字段会被拒绝。
2. 显式写入的 password/token 字段会被拒绝。

## 外部任务 Profile

外部 profile 只包含一个名称和一个模块列表。机器相关的值仍然放在主机 JSON 中。

```json
{
  "name": "my-server",
  "modules": ["base-packages", "timezone", "rtc"]
}
```

当 `--profile` 参数是包含 `/`、`\` 或以 `.json` 结尾的路径时，UTT 把它当作外部 profile 文件加载：

```bash
./utt plan --profile ./my-profile.json --config ./host.json
sudo ./utt apply --profile ./my-profile.json --config ./host.json --yes
./utt verify --profile ./my-profile.json --config ./host.json
```

加载与执行限制：

1. 未知模块（unknown modules）会在 apply 前停止。
2. 重复模块名（duplicate module names）会在 apply 前停止。
3. 空模块列表（empty lists）会在 apply 前停止。
4. 未知 JSON 字段（unknown JSON fields）会在 apply 前停止。
5. `grub-cmdline` 和 `unattended-upgrades` 必须配合显式 `--target` 直接运行。
6. profile 无法推断空的 GRUB target，也无法推断 unattended-upgrades 动作。
7. 设计目的是让其他工具只选择自己需要的能力，而不必继承 UTT 的 personal profile。

## 模块说明

### APT 镜像与基础包

镜像 URL 规则：

1. 必须以 `/ubuntu` 或 `/ubuntu-ports` 结尾。
2. 已存在的自定义镜像如果没有显式声明 Ubuntu 归档的 `signed-by`，UTT 不会自动采纳。
3. 仅凭 URL 路径本身，永远不构成信任证明。

`apt-upgrade` 行为：

1. 刷新过期的软件包索引。
2. 在 `apt-mirror` 之后重新计划。
3. 遇到 held-back（被保留）或 not-upgraded（未升级）的软件包时停止。
4. UTT 绝不运行 `full-upgrade`。
5. UTT 绝不自动删除软件包。
6. 即使 `apt-get update` 退出码为 `0`，也会检查 APT 输出中的下载失败信息。

### 桌面：`desktop-packages` 与 `fcitx5-environment`

前置条件：

1. 必须已安装 Ubuntu 桌面 meta 软件包。
2. 两个模块都不依赖 `$DISPLAY`。
3. 因此在桌面机器上通过 SSH 会话运行，不会被错误判定为“无桌面（headless）”。

软件包清单包括：

1. VLC。
2. screenfetch。
3. fcitx5 中文、GTK、Qt 组件。
4. GNOME tweaks。
5. dconf editor。
6. Chromium。
7. 与发行版对应的 FUSE 软件包。

不会自动下载的内容：

1. 外部 zhwiki 词典。
2. Catppuccin 主题。

安装方法见 [`6th_LEGACY-MIGRATION.md`](6th_LEGACY-MIGRATION.md)。

配置开关：

1. `desktop.fcitx_environment: false` 会禁用受 UTT 管理的 `/etc/profile.d/utt-fcitx5.sh` 文件。
2. 启用该文件后，需要注销并重新登录。

### GRUB 内核命令行

`grub-cmdline` 是可选模块，不在 `base` 内。

```bash
./utt plan grub-cmdline --target 'quiet splash'
sudo ./utt apply grub-cmdline --target 'quiet splash' --yes
./utt verify grub-cmdline --target 'quiet splash'
```

注意事项：

1. 要设置为空的内核命令行，使用 `--target=`（等号后留空）。
2. 只要存在引用任一 GRUB 命令行变量的活动 drop-in 文件，UTT 就会停止。
3. 修改后必须重启，才能检查 `/proc/cmdline`。

### unattended-upgrades

`unattended-upgrades` 是可选模块，不在 `base` 内。target 必须显式指定动作：

```bash
./utt plan unattended-upgrades --target remove
./utt plan unattended-upgrades --target install
```

### fstab 与个人磁盘

每个挂载项必须提供：

1. 文件系统 UUID。
2. 位于 `/mnt` 或 `/media` 之下的专用挂载点。
3. 文件系统类型 fstype。
4. 包含 `nofail` 的挂载选项。

UTT 会做的检查与操作：

1. 检查该 UUID 当前确实存在。
2. 拒绝重复或冲突的挂载目标。
3. 创建缺失的挂载点目录。
4. 只挂载配置中声明的那个目标，不会执行 `mount -a`。

边界与冲突规则：

1. 与 UTT 条目完全相同的非受管 fstab 条目会被接受。
2. 存在差异的非受管条目会停止，等待人工合并。
3. UTT 创建的块可以被修复，且不会重复追加条目。
4. 从 JSON 中删除某个挂载，不会删除它对应的旧 fstab 块。删除条目仍是人工操作。
5. UTT 绝不格式化磁盘。
6. UTT 绝不修改 UUID。
7. UTT 绝不自动重新挂载活动文件系统，也不卸载文件系统。
8. 如果活动挂载选项与请求选项不同，apply/verify 会报告仍需人工重新挂载或重启。
9. UTT 会检查可通过 `findmnt` 看到的常见 VFS/文件系统选项。
10. `nofail` 这类仅作用于用户空间的选项，不会被当作活动内核选项检查。
11. 挂载点路径必须是 `/mnt` 或 `/media` 之下不带空白字符的专用目录。
12. 如果路径上已存在父级符号链接，UTT 会拒绝。

### Samba

`samba` 模块的 apply 流程：

1. 安装 Samba 服务端。
2. 确保配置中的用户组存在。
3. 确保已存在的本地用户拥有补充组成员身份。
4. 只创建或修正声明过的共享目录。
5. 写入一个受 UTT 管理的 smb.conf 块。
6. 运行 `testparm`。
7. 重启 `smbd`。

共享与权限规则：

1. 共享路径不存在时，必须有匹配的 `samba.directories` 声明，包含 owner、group、mode。
2. UTT 不创建登录用户，也不选择用户的 shell 或家目录。
3. 每个已配置的 Samba 用户需要人工交互式设置密码：

```bash
sudo smbpasswd -a YOUR_USER
sudo smbpasswd -e YOUR_USER
```

4. `manage_firewall: true` 会添加 Samba 的 UFW 应用规则。
5. UTT 绝不运行 `ufw enable`。
6. 已存在的非受管共享名如果与配置的共享冲突，UTT 会停止。
7. 敏感系统路径及其子路径不能用作共享或受管目录声明，例如 `/etc`、`/root/.ssh`、`/var/lib` 以及与凭据相关的点目录。
8. `/mnt`、`/media`、`/srv`、`/home` 目录本身不能作为共享根被 chown。

### Ubuntu Pro

`ubuntu-pro` 是一个人工门槛模块：

1. UTT 只打印 `pro status` 相关指引。
2. UTT 绝不通过命令行参数或 JSON 接受 token。
3. 确实需要附加（attach）时，由你自己运行 `sudo pro attach`。

### Happier

`happier` 对象是对 `1st_src/3rd_installers/happier/install-happier.sh` 的封装，不会重写该安装器。

运行身份要求：

1. target 必须是非 root 用户。
2. 当 UTT 以 root 运行时，会通过 `runuser` 并使用该用户的 `HOME` 调用安装器。
3. 当该用户的运行时目录存在时，UTT 会提供 `XDG_RUNTIME_DIR` 与 D-Bus 相关环境变量。

无人值守 apply 前的准备：

1. 把安装器安装到 UTT 可见的绝对路径。
2. 设置 `skip_pair: true`。
3. 如果 `happier` CLI 已存在且尚未认证，以目标用户身份交互式完成 `happier auth login --no-open`。
4. 自行解决系统 Node 或容器服务的歧义。UTT 不会批准破坏性的 purge/cleanup 提示。
5. 如果 systemd-user linger 被禁用且 UTT 以 root 运行，UTT 会执行 `loginctl enable-linger USER`。
6. 非 root 的 UTT 遇到 linger 禁用时会停止，并打印需要人工执行的命令。

状态记录与验证边界：

1. UTT 会在目标用户的 `~/.local/state/utt/happier.json` 中记录安装器的 SHA-256 指纹，以及可选 shell profile 的指纹。
2. 上述任一文件发生变化，成功记录都会失效。
3. 验证会检查 `happier`、`claude` 以及 `happier auth status --json`。
4. 验证不能证明手机消息收发、端到端加密（E2EE）或守护进程日志健康。
5. 对于 nvm、npm 软件包和认证状态，安装器没有全局回滚能力。

## 备份与恢复

受管文件编辑使用 SHA-256 指纹：

1. 如果文件在计划之后被改动，UTT 会拒绝覆盖。
2. 以 root 运行时，原子替换会保留原有 owner/group。

备份位置：

```text
/var/backups/utt/<UTC timestamp>/<original absolute path>
```

每次备份还会追加一行 JSON 到 `/var/backups/utt/index.jsonl`，字段包括：

1. `source`：源文件路径。
2. `backup`：备份文件路径。
3. `sha256`：SHA-256 哈希。
4. `bytes`：文件大小（字节）。
5. `timestamp`：时间戳（RFC3339）。

恢复或从部分失败中继续之前，务必先阅读 [`7th_RECOVERY.md`](7th_RECOVERY.md)。文件备份不等于自动的全系统回滚。

旧功能的处置结论（已迁移、已推迟、已放弃）见 [`6th_LEGACY-MIGRATION.md`](6th_LEGACY-MIGRATION.md)。

## 兼容性规则

1. Ubuntu 24.04 是主要目标。
2. 存在 Ubuntu 22.04 的目录与解析器支持，但未经真实系统验证。
3. 未知 Ubuntu 版本会在任何与发行版相关的修改之前停止，而不是猜测软件包名。
4. Ubuntu Server、Ubuntu Desktop、Server-with-Desktop（带桌面的 Server）、容器和最小化系统不被视为可互换。
5. 范围仅限本地 Ubuntu 主机配置。
6. 不包含 SSH 编排、Windows 支持、资产清单数据库，也没有 HarborPilot 专属耦合。
7. 外部调用方应固定（pin）一个已发布版本。
8. 不要依赖不稳定的人类可读输出。
9. Release-please 配置会更新 `1st_src/1st_utt/internal/version/version.go`。
