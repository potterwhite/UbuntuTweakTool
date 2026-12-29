# 批量系统验收清单

本目录用于把需要真实 Ubuntu 环境的检查攒成一批执行。这里的清单不是已经通过的测试报告；截至 v0.2.0-dev，桌面、fstab、Samba 和 Happier 包装器只通过了单元测试，尚未完成下列真实环境验收。

## 1. 安全边界

1. 只在专门创建的一次性本地 VM、可丢弃的测试磁盘或已明确授权的测试机上执行。
2. 不得在日常工作站、存有重要数据的磁盘或未获明确许可的 SSH 主机、容器上执行 apply。
3. fstab 测试只能使用空白虚拟磁盘或测试镜像；UTT 本身不会格式化磁盘，测试人员也不得对真实数据盘执行格式化。
4. 不把 Ubuntu Pro token、Samba 密码、Happier/OAuth 凭据写入 host JSON、命令行参数、日志或聊天。
5. 每个场景保存完整终端输出，并记录 UTT 二进制 SHA-256、Git commit、Ubuntu 版本和 VM 形态。

## 2. 准备一次性批次

1. 构建并检查二进制：

```bash
/usr/local/go/bin/gofmt -l cmd internal
/usr/local/go/bin/go test -count=1 ./...
/usr/local/go/bin/go vet ./...
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
sha256sum utt
```

2. 准备 Ubuntu 24.04 amd64 测试 VM；桌面场景需要 Ubuntu Desktop 或明确安装桌面元包的独立 VM。
3. 为 fstab 场景额外准备两块空白虚拟磁盘；也可在 VM 内部创建仅用于测试的 loop 镜像。
4. 将二进制、安装器副本和一份不含秘密的测试 host JSON 复制到 VM。
5. 将示例 UUID、挂载点、Samba 用户名和 Happier 路径全部替换成测试环境自己的值。
6. 先执行只读检查：

```bash
./utt version
./utt list
./utt info
./utt plan --profile personal --config ./host.json
```

`plan` 应展示差异且退出码为 `0`。如果规划阶段失败，先解决环境或配置问题，不要直接 apply。

## 3. CLI 与外部 profile

1. `utt version` 输出 `0.2.0-dev` 或发布版本。
2. `utt list` 显示 `base`、`desktop`、`personal`、`personal-desktop` 和全部已注册模块。
3. 未知命令、未知模块、未知内置 profile、无效 host JSON、未知 host 字段均应以退出码 `2` 停止。
4. 规划探测、apply、verify 失败应以退出码 `1` 停止。
5. 准备只含 `base-packages`、`timezone`、`rtc` 的外部 profile；重复模块、空模块列表、未知模块和未知字段都应以 `2` 拒绝。
6. 外部 profile 的 `plan/apply/verify` 不执行 fstab、Samba、Pro 或 Happier。
7. `plan` 存在待执行修改时仍返回 `0`；`apply --yes` 不交互询问，但遇到磁盘歧义、未认证 Happier 或秘密步骤时仍应停止并给出人工指导。

## 4. base 与 profile 隔离

1. 在 Server/cloud-image VM 上执行 `base`，确认只包含 APT、升级、基础包、timezone 和 RTC。
2. 第二次执行时所有已符合目标的模块跳过，随后 verify 全部通过。
3. 检查 `/etc/fstab`、Samba 包和 Happier 状态没有因 `base` 被修改。
4. 在没有桌面元包的系统上执行 `plan --profile desktop`，应在软件包修改前明确报告桌面角色不满足。
5. 在桌面系统上检查 `desktop` 的模块列表不包含 fstab、Samba、Ubuntu Pro 和 Happier。
6. 检查 `personal` 不安装桌面包；`personal-desktop` 才组合两组模块。

## 5. fstab：首配、幂等、冲突与重启

1. 在 VM 中格式化两块空白测试盘并记录文件系统 UUID；不要使用宿主机磁盘。
2. 在 host JSON 中配置两个 target，例如 `/mnt/utt-test-a`、`/mnt/utt-test-b`，options 包含 `nofail`。
3. 执行 `plan fstab`，确认能看到 UUID、target、待创建目录、待挂载状态和备份位置说明。
4. 执行 `apply fstab --yes`，再执行 `verify fstab`；两个 target 均应已挂载，且 `findmnt` 显示的 UUID 与配置一致。
5. 保存 `/etc/fstab` 的 SHA-256，再次 apply；文件不应变化，也不应出现重复 UTT block。
6. 删除一个测试挂载目录或卸载一个 target 后重新 plan，应分别显示目录或挂载待修复；apply 只处理对应 target，不执行 `mount -a`。在已挂载文件系统上改变 `noatime`/`ro` 等可见选项时，UTT 必须提示手动 remount 或重启，不得声称运行时选项已经生效，也不得擅自 remount。
7. 制造以下歧义并确认 plan 在写入前拒绝：不存在的 UUID、重复 UUID、两个配置使用同一 target、target 不在 `/mnt` 或 `/media` 下、options 缺少 `nofail`、活动挂载 UUID 不符、非 UTT 管理的同 target 差异条目。
8. 重启 VM，再次执行 `verify fstab`，确认两个测试挂载仍正确。
9. 从 JSON 删除一个 mount 后 apply，确认旧 UTT block 不会被自动删除；按 `2nd_docs/7th_RECOVERY.md` 人工清理测试条目。
10. 恢复测试前的 fstab 备份只能作为测试清理手段；恢复后需执行 `systemctl daemon-reload`，且不要卸载仍在使用的文件系统。

## 6. Samba：服务、目录、幂等与人工密码

1. 使用一个已经存在的本地测试用户；UTT 不应自动创建该登录用户。
2. 配置一个测试组、该用户的补充组成员关系、一个测试 share 和专用目录。
3. 执行 `plan samba`，检查包、组、用户、目录、配置和服务的待办事项。
4. 执行 `apply samba --yes`；确认 `testparm` 成功、`smbd` 已启动、目录 owner/group/mode 正确、用户已加入补充组。
5. 再次 apply，smb.conf 不应出现重复 share，且无不必要的服务重启或配置改写。
6. 在 UTT 管理块外添加一个同名 share，plan/apply 必须停止，不得删除未知配置。
7. 在 UTT 管理块内制造受控漂移，plan 应显示差异；确认后 apply 应通过指纹检查并修复。
8. 把 `manage_firewall` 设为 `true` 时只添加 Samba 应用规则；任何情况下都不得自动执行 `ufw enable`。
9. Samba 密码只能由测试人员在自己的交互终端执行：

```bash
sudo smbpasswd -a TEST_USER
sudo smbpasswd -e TEST_USER
```

10. 如进行真实客户端访问测试，应从另一台已授权测试机验证认证和读写；不要把密码写入测试日志。

## 7. 桌面与 fcitx5

1. 在 Ubuntu Desktop VM 中确认 `info` 能依据桌面元包识别 desktop，而不是依赖 SSH 会话的 `$DISPLAY`。
2. 执行 `plan --profile desktop`，检查桌面软件包和 fcitx5 环境差异。
3. 执行 `apply --profile desktop --yes`，确认所需软件包安装成功，`/etc/profile.d/utt-fcitx5.sh` 内容正确，verify 通过。
4. 再次 apply，不应重复追加环境变量或覆盖无漂移文件。
5. 将 `desktop.fcitx_environment` 设为 `false`，确认该模块完全跳过，且不强制进行桌面角色检查。
6. 对没有 UTT 标记的同名文件制造不同内容，模块应拒绝覆盖；带 UTT 标记的漂移文件可备份后修复。
7. 注销并重新登录测试输入法；交互式 `im-config`、主题和外部词典不在自动验收范围内。

## 8. Happier 包装器

1. `happier: null` 或 `enabled: false` 时，profile 应完全跳过安装器。
2. `enabled: true` 且 `skip_pair: false`、root 目标用户、相对安装器路径、不可读 profile 或过宽 profile 权限都应在执行前拒绝。
3. 如果 CLI 已存在但 `happier auth status --json` 不是 `ok:true`，应在长时间安装前停止，并提示目标用户交互执行 `happier auth login --no-open`。
4. 非 root 测试用户执行时检查 HOME、D-Bus、XDG_RUNTIME_DIR 和 linger 提示；root 通过 `runuser` 执行时不得把文件写到 `/root`。
5. 修改安装器或 shell profile 后，已保存的成功 fingerprint 必须失效并触发重新规划。
6. 只有在测试人员已完成交互认证、明确接受 Node/容器模式且安装器不会等待破坏性清理提示时，才执行完整安装。
7. verify 只证明 CLI 和认证状态；还需人工通过手机或网页发送测试消息，并检查守护进程日志。消息送达、E2EE、后台存活和移动端配对不能由当前 verify 单独证明。

## 9. 备份、恢复与中断

1. 修改 fstab、smb.conf、fcitx5 profile 前，确认 `/var/backups/utt/index.jsonl` 新增记录，且备份路径和 SHA-256 可查询。
2. 在 plan 后人工修改目标文件，再 apply；指纹不一致时必须停止，不能覆盖人工修改。
3. 在一次测试 apply 中模拟失败，例如使用不可挂载的测试 UUID 或无效 Samba 配置；确认错误带模块前缀，重跑前会重新 plan。
4. 修复测试环境后重跑，已完成模块跳过，未完成模块继续；不得重复追加 fstab block 或 Samba share。
5. 验证恢复文档中的备份查询命令；不要把恢复单个文件描述成回滚软件包、账号、组、服务、挂载或 Happier 状态。
6. 最后执行一次完整 verify，并保存所有失败输出和实际结果。

## 10. 批次验收记录

复制下表到测试记录或 PKB，不要把“执行了命令”直接写成“验收通过”。

| 项目 | 结果 | 证据/日志 | 未覆盖或人工步骤 |
|---|---|---|---|
| Git commit / 二进制 SHA-256 | 待填写 | 待填写 | 待填写 |
| Ubuntu 版本 / VM 形态 | 待填写 | 待填写 | 待填写 |
| CLI 与退出码 | 未执行 | 待填写 | 待填写 |
| base 与隔离性 | 未执行 | 待填写 | 待填写 |
| fstab 首配/幂等/重启/冲突 | 未执行 | 待填写 | 待填写 |
| Samba 服务/目录/冲突 | 未执行 | 待填写 | 密码和客户端访问需人工 |
| Desktop/fcitx5 | 未执行 | 待填写 | 需独立桌面 VM |
| Happier | 未执行 | 待填写 | OAuth、移动端和守护进程需人工 |
| 备份/指纹/失败续跑 | 未执行 | 待填写 | 待填写 |

测试结束后关闭并删除一次性 VM、测试磁盘和临时密钥；如使用了 loop 镜像，仅在对应测试挂载已卸载后清理。不要删除仍需保留的日志或备份证据。

## 11. 2026-12-22 一次性 Server VM 执行记录

环境：本机 QEMU/KVM 新建的一次性 Ubuntu 24.04 amd64 cloud-image VM，4 vCPU、4 GiB 内存、20 GiB 根盘、两块 1 GiB 空白 virtio 测试盘；没有连接任何既有 SSH 主机或容器。

| 项目 | 结果 | 证据 | 未覆盖 |
|---|---|---|---|
| CLI 与退出码 | 通过 | `version`/`list`/`info` 正常；未知动作和未知模块均返回 `2` | 稳定 JSON 输出未实现 |
| base 首配与幂等 | 通过 | 换源、升级、12/12 基础包完成；第二次执行五项全部 skip，Verify 五项通过 | 22.04 未验证 |
| base 隔离性 | 通过 | `/etc/fstab` 哈希不变；Samba 未安装；Happier 不存在 | — |
| desktop 角色闸门 | 通过 | 在 headless VM 上 `plan --profile desktop` 修改前退出 `1` | 真实 Desktop 未验证 |
| fstab 首配 | 通过 | 两块测试盘写入 UTT 块、创建挂载点并挂载；备份进入索引 | — |
| fstab 幂等与冲突 | 通过 | 第二次 apply 未重写 `/etc/fstab`；同 target 不同 UUID 的 plan 退出 `1` | 非 UTT 条目的人工合并场景未单独演练 |
| fstab 重启持久性 | 通过 | 重启后 `verify fstab` 通过，两个 target 仍挂载 | — |
| Samba 生命周期 | 通过 | `testparm` 通过；`smbd` enabled/active；目录 `2775 utt:utt`；第二次 apply 未重写且 share 唯一 | 组创建和用户补充组未单独演练 |
| Samba 认证访问 | 通过 | 一次性测试密码经 `smbclient -A` 列出共享目录 | 真实客户端跨机读写未验证 |
| 备份 | 通过 | `index.jsonl` 含 APT 源、fstab、smb.conf 三条改前副本记录 | 中断续跑和指纹漂移未在真实 VM 制造 |
| Happier 边界 | 部分通过 | 未启用时正确 skip；配置/认证前置逻辑由单元测试覆盖 | 完整安装、OAuth、移动端和守护进程未验证 |

本轮没有在真实桌面环境验证 `desktop-packages`、`fcitx5-environment` 或 fcitx5 登录会话；也没有验证 Ubuntu Pro 的实际授权流程。测试结束后 VM 已关闭，虚拟盘和镜像已删除，仅保留日志证据。
