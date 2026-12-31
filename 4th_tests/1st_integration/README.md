# 批量系统验收清单

本目录用于把需要真实 Ubuntu 环境的检查攒成一批执行。

## 0. 当前状态（截至 `v0.2.0-dev`）

1. 本清单不是“全部功能已通过”的测试报告。
2. 仓库当前保留两次 Ubuntu 24.04 Server 一次性 VM 批次记录：
   1. 2026-12-22 批次，见第 11 节。
   2. 2026-12-30 批次，见第 12 节。
3. 该批次记录覆盖：
   1. CLI 退出码。
   2. `base` profile 与隔离性。
   3. fstab 首配、幂等、冲突和重启持久性。
   4. Samba 服务、目录、配置和本机认证。
   5. 备份索引。
   6. Happier 未启用时跳过。
4. 以下项目仍为“未验证/待验收”：
   1. 真实桌面与会话内 fcitx5。
   2. 完整 Happier 安装、OAuth、移动端和守护进程。
   3. Ubuntu Pro 真实授权。
   4. Samba 跨机客户端访问。
   5. 指纹漂移、中断续跑和完整恢复演练。
   6. Ubuntu 22.04、物理机、arm64 和复杂 APT 布局。
5. 单元测试通过不等于真实系统验收。

相关文档：

1. 人工验收指南：[`2nd_docs/3rd_MANUAL-ACCEPTANCE.md`](../../2nd_docs/3rd_MANUAL-ACCEPTANCE.md)。
2. 失败恢复与重跑：[`2nd_docs/7th_RECOVERY.md`](../../2nd_docs/7th_RECOVERY.md)。
3. 仓库脚本地图：[`2nd_docs/5th_REPOSITORY-MAP.md`](../../2nd_docs/5th_REPOSITORY-MAP.md)。
4. 模块实现目录：[`1st_src/1st_utt/internal/modules/`](../../1st_src/1st_utt/internal/modules/)。
5. 示例配置目录：[`3rd_configs/1st_examples/`](../../3rd_configs/1st_examples/)。

## 1. 安全边界

1. 只在专门创建的一次性本地 VM、可丢弃的测试磁盘或已明确授权的测试机上执行。
2. 不得在以下环境执行 apply：
   1. 日常工作站。
   2. 存有重要数据的磁盘。
   3. 未获明确许可的 SSH 主机或容器。
3. fstab 测试只能使用空白虚拟磁盘或测试镜像。
   1. UTT 本身不会格式化磁盘。
   2. 测试人员也不得对真实数据盘执行格式化。
4. 不把以下秘密写入 host JSON、命令行参数、日志或聊天：
   1. Ubuntu Pro token。
   2. Samba 密码。
   3. Happier/OAuth 凭据。
5. 每个场景保存完整终端输出，并记录：
   1. UTT 二进制 SHA-256。
   2. Git commit。
   3. Ubuntu 版本。
   4. VM 形态。
6. 测试中如遇到疑似密钥、私钥或凭据文件，不要读取、打印或粘贴其内容。

## 2. 准备一次性批次

批次主流程（每一步的详细要求见后续小节）：

```mermaid
flowchart LR
A["一次性 VM<br/>+ 空白测试盘"] --> B["只读 plan"]
B --> C{"规划成功且退出码 0?"}
C -- "否" --> X["先修环境或配置<br/>不要 apply"]
C -- "是" --> D["apply --yes"]
D --> E["verify"]
E --> F["保存输出与哈希<br/>填写第 10/11 节记录"]
F --> G["关闭并删除 VM、测试盘、临时密钥"]
```

1. 在仓库根目录构建并检查二进制：

```bash
/usr/local/go/bin/gofmt -l 1st_src/1st_utt/cmd 1st_src/1st_utt/internal
/usr/local/go/bin/go test -count=1 ./...
/usr/local/go/bin/go vet ./...
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
sha256sum utt
```

判断方法：

1. `gofmt -l` 没有输出，表示格式正确。
2. `go test`、`go vet` 和 `go build` 退出码为 `0`。
3. 如果 `go` 和 `gofmt` 已在 `PATH` 中，可以省略 `/usr/local/go/bin/` 前缀。

2. 准备 Ubuntu 24.04 amd64 测试 VM。
   1. 桌面场景需要 Ubuntu Desktop。
   2. 或使用明确安装桌面元包的独立 VM。
3. 为 fstab 场景额外准备两块空白虚拟磁盘。
   1. 也可在 VM 内部创建仅用于测试的 loop 镜像。
4. 将以下文件复制到 VM：
   1. 二进制。
   2. 安装器副本。
   3. 一份不含秘密的测试 host JSON。
5. 将示例值全部替换成测试环境自己的值：
   1. UUID。
   2. 挂载点。
   3. Samba 用户名。
   4. Happier 路径。
6. 先执行只读检查：

```bash
./utt version
./utt list
./utt info
./utt plan --profile personal --config ./host.json
```

`plan` 应展示差异且退出码为 `0`。

1. 如果规划阶段失败，先解决环境或配置问题。
2. 不要直接 apply。

## 3. CLI 与外部 profile

以下为待执行验收项。

除第 11 节记录的批次外，状态均为“未验证/待验收”。

1. `utt version` 输出 `0.2.0-dev` 或发布版本。
2. `utt list` 显示 `base`、`desktop`、`personal`、`personal-desktop` 和全部已注册模块。
3. 以下错误均应以退出码 `2` 停止：
   1. 未知命令。
   2. 未知模块。
   3. 未知内置 profile。
   4. 无效 host JSON。
   5. 未知 host 字段。
4. 以下失败应以退出码 `1` 停止：
   1. 规划探测失败。
   2. apply 失败。
   3. verify 失败。
5. 准备只含 `base-packages`、`timezone`、`rtc` 的外部 profile。
   1. 重复模块应以 `2` 拒绝。
   2. 空模块列表应以 `2` 拒绝。
   3. 未知模块应以 `2` 拒绝。
   4. 未知字段应以 `2` 拒绝。
6. 外部 profile 的 `plan/apply/verify` 不执行：
   1. fstab。
   2. Samba。
   3. Pro。
   4. Happier。
7. 退出码与交互边界：
   1. `plan` 存在待执行修改时仍返回 `0`。
   2. `apply --yes` 不交互询问。
   3. 遇到磁盘歧义、未认证 Happier 或秘密步骤时仍应停止并给出人工指导。

## 4. base 与 profile 隔离

1. 在 Server/cloud-image VM 上执行 `base`。
   1. 确认只包含 APT、升级、基础包、timezone 和 RTC。
2. 第二次执行时：
   1. 所有已符合目标的模块跳过。
   2. 随后 verify 全部通过。
3. 检查以下内容没有因 `base` 被修改：
   1. `/etc/fstab`。
   2. Samba 包。
   3. Happier 状态。
4. 在没有桌面元包的系统上执行 `plan --profile desktop`。
   1. 应在软件包修改前明确报告桌面角色不满足。
5. 在桌面系统上检查 `desktop` 的模块列表不包含：
   1. fstab。
   2. Samba。
   3. Ubuntu Pro。
   4. Happier。
6. profile 组合边界：
   1. `personal` 不安装桌面包。
   2. `personal-desktop` 才组合两组模块。

## 5. fstab：首配、幂等、冲突与重启

1. 在 VM 中格式化两块空白测试盘并记录文件系统 UUID。
   1. 不要使用宿主机磁盘。
2. 在 host JSON 中配置两个 target。
   1. 例如 `/mnt/utt-test-a`、`/mnt/utt-test-b`。
   2. options 必须包含 `nofail`。
3. 执行 `plan fstab`，确认能看到：
   1. UUID。
   2. target。
   3. 待创建目录。
   4. 待挂载状态。
   5. 备份位置说明。
4. 执行 `apply fstab --yes`，再执行 `verify fstab`。
   1. 两个 target 均应已挂载。
   2. `findmnt` 显示的 UUID 应与配置一致。
5. 保存 `/etc/fstab` 的 SHA-256，再次 apply。
   1. 文件不应变化。
   2. 不应出现重复 UTT block。
6. 删除一个测试挂载目录或卸载一个 target 后重新 plan：
   1. plan 应分别显示目录或挂载待修复。
   2. apply 只处理对应 target。
   3. apply 不执行 `mount -a`。
   4. 在已挂载文件系统上改变 `noatime`/`ro` 等可见选项时，UTT 必须提示手动 remount 或重启。
   5. 不得声称运行时选项已经生效，也不得擅自 remount。
7. 制造以下歧义，并确认 plan 在写入前拒绝：
   1. 不存在的 UUID。
   2. 重复 UUID。
   3. 两个配置使用同一 target。
   4. target 不在 `/mnt` 或 `/media` 下。
   5. options 缺少 `nofail`。
   6. 活动挂载 UUID 不符。
   7. 非 UTT 管理的同 target 差异条目。
8. 重启 VM，再次执行 `verify fstab`。
   1. 确认两个测试挂载仍正确。
9. 从 JSON 删除一个 mount 后 apply。
   1. 确认旧 UTT block 不会被自动删除。
   2. 按 [`2nd_docs/7th_RECOVERY.md`](../../2nd_docs/7th_RECOVERY.md) 人工清理测试条目。
10. 恢复测试前的 fstab 备份只能作为测试清理手段。
    1. 恢复后需执行 `systemctl daemon-reload`。
    2. 不要卸载仍在使用的文件系统。

## 6. Samba：服务、目录、幂等与人工密码

1. 使用一个已经存在的本地测试用户。
   1. UTT 不应自动创建该登录用户。
2. 配置以下测试对象：
   1. 一个测试组。
   2. 该用户的补充组成员关系。
   3. 一个测试 share。
   4. 专用目录。
3. 执行 `plan samba`，检查以下各项的待办事项：
   1. 包。
   2. 组。
   3. 用户。
   4. 目录。
   5. 配置。
   6. 服务。
4. 执行 `apply samba --yes`，确认：
   1. `testparm` 成功。
   2. `smbd` 已启动。
   3. 目录 owner/group/mode 正确。
   4. 用户已加入补充组。
5. 再次 apply。
   1. smb.conf 不应出现重复 share。
   2. 无不必要的服务重启或配置改写。
6. 在 UTT 管理块外添加一个同名 share。
   1. plan/apply 必须停止。
   2. 不得删除未知配置。
7. 在 UTT 管理块内制造受控漂移。
   1. plan 应显示差异。
   2. 确认后 apply 应通过指纹检查并修复。
8. 防火墙边界：
   1. 把 `manage_firewall` 设为 `true` 时只添加 Samba 应用规则。
   2. 任何情况下都不得自动执行 `ufw enable`。
9. Samba 密码只能由测试人员在自己的交互终端执行：

```bash
sudo smbpasswd -a TEST_USER
sudo smbpasswd -e TEST_USER
```

10. 如进行真实客户端访问测试：
    1. 应从另一台已授权测试机验证认证和读写。
    2. 不要把密码写入测试日志。

## 7. 桌面与 fcitx5

本节全部为未验证/待验收，需要独立桌面 VM。

1. 在 Ubuntu Desktop VM 中确认 `info` 能依据桌面元包识别 desktop。
   1. 识别不得依赖 SSH 会话的 `$DISPLAY`。
2. 执行 `plan --profile desktop`，检查：
   1. 桌面软件包差异。
   2. fcitx5 环境差异。
3. 执行 `apply --profile desktop --yes`，确认：
   1. 所需软件包安装成功。
   2. `/etc/profile.d/utt-fcitx5.sh` 内容正确。
   3. verify 通过。
4. 再次 apply。
   1. 不应重复追加环境变量。
   2. 不应覆盖无漂移文件。
5. 将 `desktop.fcitx_environment` 设为 `false`。
   1. 确认该模块完全跳过。
   2. 确认不强制进行桌面角色检查。
6. 文件保护边界：
   1. 对没有 UTT 标记的同名文件制造不同内容，模块应拒绝覆盖。
   2. 带 UTT 标记的漂移文件可备份后修复。
7. 注销并重新登录测试输入法。
   1. 交互式 `im-config`、主题和外部词典不在自动验收范围内。

## 8. Happier 包装器

本节除“未启用时 skip”的单元测试外，完整链路均为未验证/待验收。

1. 跳过条件：
   1. `happier: null` 时 profile 应完全跳过安装器。
   2. `enabled: false` 时 profile 应完全跳过安装器。
2. 以下情况都应在执行前拒绝：
   1. `enabled: true` 且 `skip_pair: false`。
   2. root 目标用户。
   3. 相对安装器路径。
   4. 不可读 profile。
   5. 过宽 profile 权限。
3. 如果 CLI 已存在但 `happier auth status --json` 不是 `ok:true`：
   1. 应在长时间安装前停止。
   2. 提示目标用户交互执行 `happier auth login --no-open`。
4. 运行身份与运行时环境：
   1. 非 root 测试用户执行时检查 HOME、D-Bus、XDG_RUNTIME_DIR 和 linger 提示。
   2. root 通过 `runuser` 执行时不得把文件写到 `/root`。
5. 修改安装器或 shell profile 后：
   1. 已保存的成功 fingerprint 必须失效。
   2. 必须触发重新规划。
6. 完整安装的前置条件：
   1. 测试人员已完成交互认证。
   2. 明确接受 Node/容器模式。
   3. 安装器不会等待破坏性清理提示。
7. verify 的证明范围有限：
   1. verify 只证明 CLI 和认证状态。
   2. 还需人工通过手机或网页发送测试消息。
   3. 需检查守护进程日志。
   4. 消息送达、E2EE、后台存活和移动端配对不能由当前 verify 单独证明。

## 9. 备份、恢复与中断

1. 修改 fstab、smb.conf、fcitx5 profile 前，确认：
   1. `/var/backups/utt/index.jsonl` 新增记录。
   2. 备份路径和 SHA-256 可查询。
2. 在 plan 后人工修改目标文件，再 apply。
   1. 指纹不一致时必须停止。
   2. 不能覆盖人工修改。
3. 在一次测试 apply 中模拟失败，例如：
   1. 使用不可挂载的测试 UUID。
   2. 写入无效 Samba 配置。
   3. 确认错误带模块前缀。
   4. 确认重跑前会重新 plan。
4. 修复测试环境后重跑：
   1. 已完成模块跳过。
   2. 未完成模块继续。
   3. 不得重复追加 fstab block 或 Samba share。
5. 验证恢复文档中的备份查询命令。
   1. 不要把恢复单个文件描述成回滚以下状态：
      1. 软件包。
      2. 账号。
      3. 组。
      4. 服务。
      5. 挂载。
      6. Happier 状态。
6. 最后执行一次完整 verify。
   1. 保存所有失败输出和实际结果。

## 10. 批次验收记录（空白模板）

复制下表到测试记录或 PKB。

1. 不要把“执行了命令”直接写成“验收通过”。
2. 本表是留给后续批次的空白模板。
3. 已有一次 2026-12-22 批次记录，见第 11 节。

| 项目 | 结果 | 证据/日志 | 未覆盖或人工步骤 |
|---|---|---|---|
| Git commit / 二进制 SHA-256 | 待填写 | 待填写 | 待填写 |
| Ubuntu 版本 / VM 形态 | 待填写 | 待填写 | 待填写 |
| CLI 与退出码 | 未执行/待验收 | 待填写 | 待填写 |
| base 与隔离性 | 未执行/待验收 | 待填写 | 待填写 |
| fstab 首配/幂等/重启/冲突 | 未执行/待验收 | 待填写 | 待填写 |
| Samba 服务/目录/冲突 | 未执行/待验收 | 待填写 | 密码和客户端访问需人工 |
| Desktop/fcitx5 | 未执行/待验收 | 待填写 | 需独立桌面 VM |
| Happier | 未执行/待验收 | 待填写 | OAuth、移动端和守护进程需人工 |
| 备份/指纹/失败续跑 | 未执行/待验收 | 待填写 | 待填写 |

测试结束后的清理：

1. 关闭并删除一次性 VM、测试磁盘和临时密钥。
2. 如使用了 loop 镜像，仅在对应测试挂载已卸载后清理。
3. 不要删除仍需保留的日志或备份证据。

## 11. 2026-12-22 一次性 Server VM 执行记录

记录性质：

1. 这是一次已执行批次的历史证据。
2. 它只代表当时那台一次性 QEMU/KVM VM。
3. 它不代表桌面、物理机、多磁盘或跨机场景已验收。

环境：

1. 本机 QEMU/KVM 新建的一次性 Ubuntu 24.04 amd64 cloud-image VM。
2. 配置：4 vCPU、4 GiB 内存、20 GiB 根盘。
3. 两块 1 GiB 空白 virtio 测试盘。
4. 没有连接任何既有 SSH 主机或容器。

| 项目 | 结果 | 证据 | 未覆盖 |
|---|---|---|---|
| CLI 与退出码 | 通过（仅该批次） | `version`/`list`/`info` 正常。<br>未知动作和未知模块均返回 `2`。 | 稳定 JSON 输出未实现。 |
| base 首配与幂等 | 通过（仅该批次） | 换源、升级、12/12 基础包完成。<br>第二次执行五项全部 skip。<br>Verify 五项通过。 | 22.04 未验证。 |
| base 隔离性 | 通过（仅该批次） | `/etc/fstab` 哈希不变。<br>Samba 未安装。<br>Happier 不存在。 | — |
| desktop 角色闸门 | 通过（仅该批次） | 在 headless VM 上 `plan --profile desktop` 修改前退出 `1`。 | 真实 Desktop 未验证。 |
| fstab 首配 | 通过（仅该批次） | 两块测试盘写入 UTT 块、创建挂载点并挂载。<br>备份进入索引。 | — |
| fstab 幂等与冲突 | 通过（仅该批次） | 第二次 apply 未重写 `/etc/fstab`。<br>同 target 不同 UUID 的 plan 退出 `1`。 | 非 UTT 条目的人工合并场景未单独演练。 |
| fstab 重启持久性 | 通过（仅该批次） | 重启后 `verify fstab` 通过。<br>两个 target 仍挂载。 | — |
| Samba 生命周期 | 通过（仅该批次） | `testparm` 通过。<br>`smbd` enabled/active。<br>目录 `2775 utt:utt`。<br>第二次 apply 未重写且 share 唯一。 | 组创建和用户补充组未单独演练。 |
| Samba 认证访问 | 通过（仅该批次） | 一次性测试密码经 `smbclient -A` 列出共享目录。 | 真实客户端跨机读写未验证。 |
| 备份 | 通过（仅该批次） | `index.jsonl` 含 APT 源、fstab、smb.conf 三条改前副本记录。 | 中断续跑和指纹漂移未在真实 VM 制造。 |
| Happier 边界 | 部分通过 | 未启用时正确 skip。<br>配置/认证前置逻辑由单元测试覆盖。 | 完整安装、OAuth、移动端和守护进程未验证。 |

本轮明确没有验证的范围：

1. 未在真实桌面环境验证 `desktop-packages`、`fcitx5-environment` 或 fcitx5 登录会话。
2. 未验证 Ubuntu Pro 的实际授权流程。

该批次当时的结束状态：

1. 该批次 VM 已关闭。
2. 该批次创建的虚拟盘和镜像已删除。
3. 仅保留日志证据。

如果之后为人工验收重新创建了 `/tmp/utt-manual`，它属于另一套环境：

1. 不要根据本节判断那台人工验收 VM 仍在运行或已经删除。
2. 当前电源和 SSH 状态由机器所有者在宿主机确认。
3. 未经明确许可，助手不连接该 VM。

## 12. 2026-12-30 一次性 Server VM 执行记录

记录性质：

1. 这是在 2026-12-22 批次之后，于代码提交 `1f2a02e` 上做的第二次一次性批次。
2. 它只代表那台一次性 QEMU/KVM VM `utt-vm`。
3. 它仍是 E2 证据，不构成桌面、物理机或跨机承诺。

环境：

1. 本机 QEMU/KVM 新建的一次性 Ubuntu 24.04.5 LTS VM，x86_64，内核 `6.8.0-163-generic`。
2. 两块空白 virtio 测试盘，`/dev/vdb` 与 `/dev/vdc`。
3. 工作区干净，无未提交改动。

过程：

1. 初始状态下 VM 有 6 个内核保留包，`apt-upgrade` 按设计安全停止并给出指引。
2. 先模拟 `full-upgrade`，确认不删除任何软件包。
3. 经机主授权后执行 `full-upgrade` 并重启。
4. 重启后重跑 `apply --profile base`，确认全部 skip。

| 项目 | 结果 | 证据 | 未覆盖 |
|---|---|---|---|
| base 首配与幂等 | 通过（仅该批次） | 换源、升级、12/12 基础包完成。<br>第二次执行五项全部 skip。<br>Verify 五项通过。 | 22.04 未验证。 |
| 内核保留包处置 | 通过（仅该批次） | 初次 apply 按设计停止，未自动删除软件包。 | 自动处置策略仍是人工决策。 |
| fstab 挂载 | 通过（仅该批次） | 两块盘按 UUID 挂载，重启后仍在。 | NTFS、NFS 与冲突合并未演练。 |
| Samba 生命周期 | 通过（仅该批次） | 重启后 `smbd` 仍为 active 且 enabled。 | 跨机客户端读写未验证。 |
| 备份索引 | 通过（仅该批次） | 改前副本进入 `/var/backups/utt/`。 | 恢复演练未做。 |
| 重启持久性 | 通过（仅该批次） | 2026-12-30 复查：两个挂载点仍为 ext4 且带 `noatime`。 | — |

本轮使用的二进制：

1. SHA-256：`05f680490264be94ff25b6009a97fff9a112c09aa220494d185e35fb30ab8395`。
2. 该哈希只对应当次构建，不代表发布产物。

backups：

1. fstab：`/var/backups/utt/20261229T143858Z/etc/fstab`。
2. smb.conf：`/var/backups/utt/20261229T144137Z/etc/samba/smb.conf`。
3. 索引：`/var/backups/utt/index.jsonl`。

证据等级：

1. `base`：E2。
2. fstab 与 Samba：E2 单机预览。
