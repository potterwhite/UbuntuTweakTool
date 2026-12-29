# UbuntuTweakTool

UbuntuTweakTool（UTT）是一个用 Go 编写的 Ubuntu 主机配置与恢复引擎。

它把装机后的常见操作拆成可检查的模块，例如：

1. APT 镜像与软件包。
2. 时区与 RTC。
3. 桌面与输入法。
4. fstab、Samba、Ubuntu Pro、Happier。

执行顺序固定为：

```text
plan → apply → verify
```

也就是：

1. 先计划。
2. 再执行。
3. 最后验证。

> **当前状态：** 已在 Ubuntu 24.04 Server 一次性 VM 中验证基础流程、fstab 和 Samba 的部分路径。桌面、完整 Happier/OAuth、Ubuntu Pro、跨机访问和部分恢复场景仍未完成真实验收。

---

## 1. 第一次使用：从这里开始

如果你是第一次接触 UTT，不要先读 Go 源码。

按下面顺序走：

1. 读入门文档：[`2nd_docs/1st_START-HERE.md`](2nd_docs/1st_START-HERE.md)
2. 在安全环境中生成配置：

   ```bash
   ./utt init
   ```

   想先接受默认值，可以运行：

   ```bash
   ./utt init --defaults
   ```
3. 先做只读计划：

   ```bash
   ./utt plan --profile base --config host.json
   ```
4. 真正修改系统前，先读：
   [`2nd_docs/2nd_TRY-IT.md`](2nd_docs/2nd_TRY-IT.md)

> **安全提醒：** `apply` 会修改系统。第一次验收请使用一次性 VM、测试机或可恢复环境，不要直接在日常主力机上尝试 personal profile。

---

## 2. 没有 `utt` 二进制时

新克隆的仓库可能没有根目录 `./utt`。

在仓库根目录运行：

```bash
/usr/local/go/bin/go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

如果 `go` 已在 `PATH` 中，可以简化为：

```bash
go build -trimpath -o utt ./1st_src/1st_utt/cmd/utt
```

查看顶层帮助：

```bash
./utt --help
```

---

## 3. 文档地图

| 顺序 | 文档                                                             | 适合什么时候读                                                 |
| ---- | ---------------------------------------------------------------- | -------------------------------------------------------------- |
| 1    | [`1st_START-HERE.md`](2nd_docs/1st_START-HERE.md)               | 第一次使用。理解 module、profile、配置文件和 plan/apply/verify |
| 2    | [`2nd_TRY-IT.md`](2nd_docs/2nd_TRY-IT.md)                       | 想立刻在 VM 或测试机上走一遍                                   |
| 3    | [`3rd_MANUAL-ACCEPTANCE.md`](2nd_docs/3rd_MANUAL-ACCEPTANCE.md) | 想做人工验收并记录结果                                         |
| 4    | [`4th_COMMAND-REFERENCE.md`](2nd_docs/4th_COMMAND-REFERENCE.md) | 查完整命令、参数、profile、模块边界和风险                      |
| 5    | [`5th_REPOSITORY-MAP.md`](2nd_docs/5th_REPOSITORY-MAP.md)       | 想知道旧 Bash/Python 脚本现在在哪里                            |
| 6    | [`6th_LEGACY-MIGRATION.md`](2nd_docs/6th_LEGACY-MIGRATION.md)   | 想查旧功能是否已迁移、如何迁移                                 |
| 7    | [`7th_RECOVERY.md`](2nd_docs/7th_RECOVERY.md)                   | 需要备份、回滚、恢复或理解恢复边界                             |
| 归档 | [`8th_README-EN.md`](2nd_docs/8th_README-EN.md)                 | 旧版英文根 README，保留原始完整参考内容                        |

---

## 4. 仓库大类

根目录只保留“物品类型”级别的大分类：

```text
UbuntuTweakTool/
├── 1st_src/        # 源码、旧脚本、Python 工具、安装器
├── 2nd_docs/       # 中文入门、验收、参考、恢复文档
├── 3rd_configs/    # 配置示例、模板、systemd unit
├── 4th_tests/      # 集成验收矩阵和测试记录
├── go.mod          # Go 模块根文件
├── CHANGELOG.md    # 版本变更记录
└── LICENSE
```

更细的目录说明见：

```text
2nd_docs/5th_REPOSITORY-MAP.md
```

---

## 5. 常用命令速览

```bash
# 生成 host.json
./utt init

# 查看模块和 profile
./utt list
./utt info

# 只读计划
./utt plan --profile base --config host.json

# 执行和验证
# 请先确认环境可丢弃或可恢复
sudo ./utt apply --profile base --config host.json --yes
./utt verify --profile base --config host.json
```

完整参数和模块说明：

```text
2nd_docs/4th_COMMAND-REFERENCE.md
```

---

## 6. 旧脚本在哪里

旧仓库中的 Bash/Python 工具没有被删除。

它们分成三类：

1. 已被 Go 版 UTT 吸收的主机配置能力。
2. 仍可直接运行的独立脚本。
3. 由 UTT 包装调用的外部安装器。

具体位置和用途见：

```text
2nd_docs/5th_REPOSITORY-MAP.md
```

---

## 7. 安全边界

1. 不要把 Ubuntu Pro token、Samba 密码、API secret 或其他密钥写进命令行、聊天记录、Git 提交和普通文档。
2. `1st_src/2nd_bash/gitlab-harbor-backup/` 中存在疑似敏感备份材料。不要读取、打印或粘贴其中的密钥内容。
3. UTT 的重构不能替代凭据轮换。
4. 未经明确授权，不要改写公开 Git 历史。

---

## 8. 英文旧版归档

旧版英文根 README 已移动到：

```text
2nd_docs/8th_README-EN.md
```
