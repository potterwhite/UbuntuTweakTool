# 仓库脚本与入口地图

> 回答一个问题：以前仓库里的 Bash/Python 现在去哪里了？它们是不是都变成了 `utt` 命令？

## 1. 最重要的结论

1. Go 版 `utt` 只吸收“Ubuntu 主机配置与恢复引擎”相关能力。
2. 旧的 `1st_src/2nd_bash/UbuntuTweakTool.sh` 是新引擎的主要迁移对象。
3. 下载、转码、媒体、硬件监控、文档转换、Git 辅助等脚本仍然是独立工具。
4. 独立脚本没有被删除，也没有全部挂到 `utt` 下面。
5. `1st_src/4th_installers/happier/install-happier.sh` 仍由 Happier 模块包装调用，没有被 Go 完全重写。

## 1.1 目录分类原则

一级目录只按“物品类型”划分：

1. `1st_src/`：会被运行、编译或被程序调用的源码与安装器。
2. `2nd_docs/`：给人阅读的文档。
3. `3rd_configs/`：配置示例、模板和 systemd unit。
4. `4th_tests/`：集成验收矩阵、测试记录和非单元测试资产。

容易放错的两类：

1. `examples/` 不是一级类型；它是 `configs/` 的用途细分，所以位于 `3rd_configs/1st_examples/`。
2. `components/` 不是一级类型；脚本和安装器属于源码，systemd unit 属于配置模板，因此已拆开归入 `src/` 与 `configs/`。

## 2. 现在的三个使用层次

### 2.1 新的统一入口

```bash
utt init
utt list
utt info
utt plan
utt apply
utt verify
```

代码入口：

```text
1st_src/1st_utt/cmd/utt/main.go
1st_src/1st_utt/cmd/utt/init.go
1st_src/1st_utt/internal/profile/profile.go
1st_src/1st_utt/internal/modules/
```

### 2.2 仍直接运行的独立脚本

例如：

```bash
1st_src/2nd_bash/youtube-download-best.sh <URL>
1st_src/2nd_bash/convert_2_h264.sh
1st_src/3rd_python/excel_converter/ec-v6-markwhen.py
```

这些工具不通过 `utt` 调用，因为它们不是通用主机配置层的一部分。

### 2.3 被 UTT 包装的外部安装器

```text
1st_src/4th_installers/happier/install-happier.sh
```

`happier` 模块会校验配置、目标用户、认证状态、PATH 和安装器指纹，再调用这个安装器。

## 3. 旧 UbuntuTweakTool 主脚本的去向

详细逐项对照见 `2nd_docs/6th_LEGACY-MIGRATION.md`。这里先给逻辑图。

```mermaid
flowchart TD
A["1st_src/2nd_bash/UbuntuTweakTool.sh<br/>旧交互式大脚本"] --> B["base profile"]
A --> C["desktop profile"]
A --> D["personal profile"]
A --> E["独立可选模块"]
A --> F["暂不迁移或废弃"]

B --> B1["apt-mirror"]
B --> B2["apt-upgrade"]
B --> B3["base-packages"]
B --> B4["timezone"]
B --> B5["rtc"]

C --> C1["desktop-packages"]
C --> C2["fcitx5-environment"]

D --> D1["fstab"]
D --> D2["samba"]
D --> D3["ubuntu-pro"]
D --> D4["happier"]

E --> E1["grub-cmdline"]
E --> E2["unattended-upgrades"]

F --> F1["zhwiki 词典下载"]
F --> F2["Catppuccin 主题克隆"]
F --> F3["图形化 im-config 操作"]
```

### 3.1 已进入 `base` 的旧功能

1. Ubuntu APT 镜像配置。
2. APT 索引更新和软件包升级。
3. 基础命令行软件包安装。
4. 时区设置。
5. RTC `local/utc` 设置。

### 3.2 已进入 `desktop` 的旧功能

1. 桌面软件包、浏览器、输入法相关包。
2. fcitx5 环境变量文件。
3. 基于桌面元包识别 Desktop，而不是只看 `$DISPLAY`。

### 3.3 已进入 `personal` 的旧功能

1. 个人磁盘 `/etc/fstab` 管理。
2. Samba 共享、目录、组和已有用户补充组。
3. Ubuntu Pro 人工授权提示。
4. Happier 安装器包装。

### 3.4 保留为独立模块、不进默认 profile

1. `grub-cmdline`：必须显式提供内核参数。
2. `unattended-upgrades`：必须显式选择 `install` 或 `remove`。

### 3.5 没有伪装成“已迁移”的功能

1. 固定版本 zhwiki 词典下载。
2. Catppuccin fcitx5 主题克隆和用户目录复制。
3. 图形界面里的 `im-config`、`fcitx5-configtool` 点击操作。
4. 完整系统备份、个人数据备份和自动回滚。

## 4. 其余 Bash 脚本分类

### 4.1 下载与媒体处理

| 文件 | 现在的使用方式 |
|---|---|
| `1st_src/2nd_bash/downloader.sh` | 独立下载辅助脚本 |
| `1st_src/2nd_bash/youtube-download-best.sh` | 直接传入 URL 运行 |
| `1st_src/2nd_bash/youtube-download-best-audio.sh` | 独立音频下载和转码脚本 |
| `1st_src/2nd_bash/convert_2_h264.sh` | 独立 H.264 转码脚本 |
| `1st_src/2nd_bash/convert_2_h264-cuda.sh` | 使用 CUDA 的独立转码脚本 |
| `1st_src/2nd_bash/convert-markdown.sh` | Markdown/Obsidian 文本批处理脚本 |

这些不是 `utt` 模块，因为它们处理的是用户内容和媒体任务，不是每台 Ubuntu 主机都需要的系统状态。

### 4.2 服务器、备份和服务运维

| 路径 | 用途分类 |
|---|---|
| `1st_src/2nd_bash/backup_vps.sh` | VPS 备份辅助 |
| `1st_src/2nd_bash/server-backup-restore.sh` | GitLab/Harbor 备份恢复脚本 |
| `1st_src/2nd_bash/harbor_startup.sh` | Harbor 启动辅助 |
| `1st_src/2nd_bash/gitlab-harbor-backup/` | GitLab/Harbor 备份脚本和历史备份材料 |
| `1st_src/2nd_bash/system/batch-set-proxy.sh` | 批量代理配置辅助 |
| `1st_src/2nd_bash/proxy.sh` | 代理环境变量辅助 |
| `1st_src/2nd_bash/sync-create.sh` | Syncthing Docker 管理辅助 |
| `1st_src/2nd_bash/system/`、`1st_src/2nd_bash/templates/`、`1st_src/2nd_bash/svn/` | 系统模板和 SVN 辅助脚本 |

这些脚本以后可以被抽象成新的 UTT 模块，但前提是先移除机器固定值、秘密、交互假设和未经真实验证的危险操作。

### 4.3 硬件与系统诊断

| 文件 | 用途分类 |
|---|---|
| `1st_src/2nd_bash/kernel_debug.sh` | 内核调试辅助 |
| `1st_src/2nd_bash/record_gpu.sh` | GPU 状态记录 |
| `1st_src/2nd_bash/temperature_monitor.sh` | 温度监控 |
| `1st_src/2nd_bash/cpu-usage-percentage.sh` | CPU 使用率展示 |
| `1st_src/2nd_bash/seek_du.sh` | 目录占用排序 |

这些更像诊断工具，不适合混入装机主流程。

### 4.4 用户和开发环境维护

| 文件 | 用途分类 |
|---|---|
| `1st_src/2nd_bash/delete-linux-user.sh` | 分步删除 Linux 用户 |
| `1st_src/2nd_bash/fixcursor.sh` | 光标相关修复 |
| `1st_src/2nd_bash/add_copyright.sh` | 批量添加版权头 |
| `1st_src/2nd_bash/setup-git-rewrite-author.sh` | 安装 Git 作者改写辅助命令 |
| `1st_src/2nd_bash/llm-switch` | 切换 LLM 相关环境变量 |
| `1st_src/2nd_bash/svn/` | SVN 操作辅助 |

它们继续作为独立维护工具存在；是否进入 UTT，要看是否属于“每台机器都要稳定复现的系统状态”。

## 5. Python 工具在哪里

| 路径 | 类型 | 当前入口 |
|---|---|---|
| `1st_src/3rd_python/dts_analyzer.py` | 设备树/DTS 分析 | 直接用 Python 运行 |
| `1st_src/3rd_python/excel_converter/ec-v6-markwhen.py` | Excel 到 Markwhen/Markdown 转换 | 直接运行对应版本脚本 |
| `1st_src/3rd_python/notion_convert_obsidian/convert_notion-v7.py` | Notion/CSV 到 Obsidian 日记转换 | 直接运行 v7 脚本 |
| `1st_src/3rd_python/pin-map-calculation/pin-map-calculation.py` | 引脚映射计算 | 直接运行 |
| `1st_src/3rd_python/web-resources-fetcher/fetch.py` | 网页资源抓取 | 按该目录的 `requirements.txt` 准备环境后运行 |

Python 工具没有被编译进 `utt` 二进制。它们的依赖、输入文件和运行节奏与系统配置引擎不同。

## 6. 其他目录

### 6.1 `3rd_configs/1st_examples/`

| 文件 | 作用 |
|---|---|
| `3rd_configs/1st_examples/host.example.json` | 最小主机配置示例 |
| `3rd_configs/1st_examples/host.personal.example.json` | 包含个人配置字段的完整示例 |
| `3rd_configs/1st_examples/profile.example.json` | 外部 profile 示例，只包含名称和模块列表 |

### 6.2 `3rd_configs/2nd_systemd/`

```text
3rd_configs/2nd_systemd/harbor.service
3rd_configs/2nd_systemd/syncthing.service
3rd_configs/2nd_systemd/wireguard.service
```

这些是服务单元模板或参考文件。当前 UTT 的基础 profile 不会自动安装或启用它们。

### 6.3 `4th_tests/1st_integration/`

这里保存批量 VM 验收矩阵和真实执行记录。它不是普通用户入口；准备做集中验收时再读。

## 7. 安全历史提醒

`1st_src/2nd_bash/gitlab-harbor-backup/` 的文件名中包含 GitLab/Harbor 配置、证书压缩包和 secrets 相关材料。

1. 不要把这些文件内容粘贴到聊天、工单或公开文档。
2. 不要在未确认前公开整个 Git 历史。
3. 如果其中曾有真实凭据，正确处理顺序是先轮换凭据，再决定是否清理公开历史。
4. UTT 代码重构不能替代凭据轮换。

## 8. 如果你想追踪一个旧功能

按这个顺序查：

1. 在 `2nd_docs/6th_LEGACY-MIGRATION.md` 搜索旧功能关键词。
2. 在 `1st_src/1st_utt/internal/catalog/` 查模块名和摘要。
3. 在 `1st_src/1st_utt/internal/modules/<module>/` 查具体实现。
4. 在 `1st_src/1st_utt/cmd/utt/main.go` 的 `newModule` 查它如何接入 CLI。
5. 在 `1st_src/1st_utt/internal/profile/profile.go` 查它属于哪个 profile。
6. 在 `4th_tests/1st_integration/README.md` 查真实系统验收记录。
