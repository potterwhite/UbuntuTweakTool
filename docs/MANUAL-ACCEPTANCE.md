# 人工验收指南（第一次做就看这一页）

## 0. 先分清两件事

1. `plan`、`list`、`info` 是只读：可以随时在自己电脑上跑，不会改系统。
2. `apply`、部分 `verify` 会改系统：必须在一次性 VM 里跑，不要在日常主机上跑。

## 1. 第一轮：自己的电脑上只看不改（约 5 分钟）

打开终端，进入仓库目录：

```bash
cd /mnt/2tb_wd_purpleSurveillance_hdd/system-redirection/Development/UbuntuTweakTool.git
```

依次执行：

```bash
./utt version
./utt list
./utt info
./utt plan timezone --target Etc/UTC
./utt list --profile base --config configs/host.example.json
```

判断标准：

1. `version` 打印 `utt 0.2.0-dev`。
2. `list` 列出 4 个 profile 和 13 个模块。
3. `info` 打印 os、arch、role；你是桌面机，role 应为 `desktop`。
4. `plan timezone` 会显示当前时区和目标时区，`action: change` 或 `skip` 都可接受。
5. `list --profile base` 每行以 `[ok]` 或 `[change]` 开头。
6. 结束后执行 `git status --short`，应该没有任何变化。

这一轮不修改任何系统文件。

## 2. 第二轮：一次性 VM 里看 apply 和 verify

准备工作由助手完成：创建一台一次性 Ubuntu 24.04 VM，安装 `~/utt`。你只需要连进去。

连接命令会由助手给出，形式是：

```bash
ssh -F /tmp/utt-manual/run/ssh_config utt-vm
```

进入 VM 后只做以下 5 步。

### 第 1 步：确认程序

```bash
~/utt version
~/utt info
```

应看到 `utt 0.2.0-dev` 和 `role: headless`（Server 云镜像没有桌面）。

### 第 2 步：写一份测试配置

```bash
cat > ~/host-base.json <<'EOF'
{"timezone":"Etc/UTC","rtc":"utc","apt_mirror":"https://mirror.nju.edu.cn/ubuntu/","desktop":{"fcitx_environment":true},"mounts":[],"samba":null,"happier":null}
EOF
```

### 第 3 步：先看计划

```bash
~/utt plan --profile base --config ~/host-base.json
```

应看到 apt-mirror、apt-upgrade、base-packages 有 `change` 或 `pending`；timezone、rtc 可能已正确。

### 第 4 步：执行并验收

```bash
sudo ~/utt apply --profile base --config ~/host-base.json --yes
~/utt verify --profile base --config ~/host-base.json
```

判断标准：

1. 输出中出现 `applied: apt-mirror`、`applied: apt-upgrade`、`applied: base-packages`。
2. 五个模块最后都出现 `verified: ... matches requested state`。
3. 命令退出码为 0。

### 第 5 步：再执行一次，必须全部跳过

```bash
sudo ~/utt apply --profile base --config ~/host-base.json --yes
```

判断标准：

1. 每个模块都显示 `action: skip (already correct)`。
2. 输出包含 `nothing to apply; running verification`。
3. 最后五项 Verify 仍然通过。

### 第 6 步：确认 base 没有碰个人配置

```bash
sha256sum /etc/fstab
dpkg-query -W samba smbclient cifs-utils 2>/dev/null || echo "samba not installed"
command -v happier || echo "happier not installed"
```

判断标准：fstab 哈希在 apply 前后相同；Samba 未安装；Happier 不存在。

## 3. 第三轮：fstab 和 Samba（确认前两轮通过后再做）

### fstab

```bash
sudo mkfs.ext4 -F /dev/vdb
sudo mkfs.ext4 -F /dev/vdc
UU_A=$(sudo blkid -s UUID -o value /dev/vdb)
UU_B=$(sudo blkid -s UUID -o value /dev/vdc)
cat > ~/host-fstab.json <<EOF
{"timezone":"Etc/UTC","rtc":"utc","apt_mirror":"https://mirror.nju.edu.cn/ubuntu/","mounts":[
 {"uuid":"$UU_A","target":"/mnt/utt-a","fstype":"ext4","options":"defaults,noatime,nofail"},
 {"uuid":"$UU_B","target":"/mnt/utt-b","fstype":"ext4","options":"defaults,noatime,nofail"}
],"samba":null,"happier":null}
EOF
```

```bash
sudo ~/utt apply fstab --config ~/host-fstab.json --yes
~/utt verify fstab --config ~/host-fstab.json
findmnt /mnt/utt-a
findmnt /mnt/utt-b
sudo ~/utt apply fstab --config ~/host-fstab.json --yes
```

判断标准：

1. 两个 `findmnt` 都有输出。
2. 第二次 apply 显示 `skip`，不重写 fstab。
3. `sudo grep -c 'BEGIN UTT MOUNT' /etc/fstab` 应为 2。

### Samba

```bash
cat > ~/host-samba.json <<'EOF'
{"timezone":"Etc/UTC","rtc":"utc","apt_mirror":"https://mirror.nju.edu.cn/ubuntu/",
 "samba":{
  "shares":[{"name":"utt-share","path":"/srv/utt-share","read_only":false,"valid_users":["utt"],"write_list":["utt"]}],
  "users":[{"name":"utt"}],
  "directories":[{"path":"/srv/utt-share","owner":"utt","group":"utt","mode":"2775"}],
  "manage_firewall":false
 },"happier":null}
EOF
```

```bash
~/utt plan samba --config ~/host-samba.json
sudo ~/utt apply samba --config ~/host-samba.json --yes
~/utt verify samba --config ~/host-samba.json
sudo testparm -s
systemctl is-enabled smbd
systemctl is-active smbd
sudo ~/utt apply samba --config ~/host-samba.json --yes
```

判断标准：`testparm` 通过；`enabled`、`active`；第二次 apply 不重写，`[utt-share]` 只出现一次。

## 4. 需要另开环境的项目

1. 桌面：需要 Ubuntu Desktop VM，验证桌面包和 fcitx5 环境文件；服务器 VM 不能代替。
2. Happier：完整安装需要你在目标用户终端里交互完成 OAuth，UTT 不会代填凭据。
3. Ubuntu Pro：`sudo pro attach` 必须在你的交互终端完成，token 不进入 UTT。
4. Samba 密码：`sudo smbpasswd -a utt`，密码由你自己输入。
5. 跨机 Samba 访问：需要第二台已授权客户机。

## 5. 结束

VM 内：

```bash
sudo poweroff
```

宿主机确认 QEMU 退出后，由助手删除 `/tmp/utt-manual`。日志在 VM 的 `~/logs`，需要保留就先复制出来。
