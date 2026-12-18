#!/usr/bin/env bash
set -euo pipefail
if [ x"${V:-}" = x"1" ]; then
  set -x
fi

# ============================================================================
# Happier 装机器：从零到 100（Ubuntu + nvm 路线）
# 事实来源：PKB 教程《Happier安装与配置：Ubuntu-nvm实战》（2026-12-01 实测）
# 两种运行时：systemd 模式（用户总线可用，装系统服务）与 container 模式
#             （无用户总线的开发容器，写 happier-daemon-ctl 走官方手动 daemon）
# 风格约定：lv1_ 编排与环境、lv2_ 可复用原语、lv3_ 分阶段作业
# ============================================================================

lv1_get_script_filename() {
  local script_path="${BASH_SOURCE[0]}"
  basename "$script_path"
}

lv1_usage() {
  cat <<EOF
从零到 100 安装 Happier：nvm → Node → CLI → 常驻 daemon → 凭证注入 → 验收

运行时模式（预检自动探测，可用开关强制）：
  systemd 模式：用户总线可用（桌面/虚拟机），装 systemd 用户服务 + linger + drop-in
  container 模式：无用户总线（开发容器），写 happier-daemon-ctl，走 happier daemon start 官方手动驻留

用法：
  bash "${SCRIPT_NAME}" --dry-run [选项]      预览全部变更，不写文件、不调用 sudo、不跑 apt/npm
  bash "${SCRIPT_NAME}" --apply [选项]        实际执行；已满足的阶段自动 skip，可反复重跑

选项：
  --profile PATH        llms profile 的 .env 绝对路径；提供后才向 daemon 注入凭证
  --purge-system-node   允许 purge apt 安装的系统 Node（NodeSource 路线），不带此选项遇到即停
  --with-extra-clis     同时安装 gemini-cli 与 codex（默认只装 happier 与 claude-code）
  --skip-pair           跳过登录尝试但仍核验登录态；未登录即退出（已登录机器重跑用）
  --container           强制容器模式（适用于无 systemd 用户总线的环境）
  --no-container        强制 systemd 模式
  --cleanup             只清理常驻注册残留：容器模式移走死 unit/drop-in/ctl（先备份），
                        systemd 模式调 happier service uninstall；不碰配对、nvm 与 profile
  --help, -h            显示帮助

版本 pin（2026-12-01 实测值）：
  nvm ${NVM_PIN_VERSION} / Node ${NODE_MAJOR} 大版本 / happier ${HAPPIER_VERSION} / claude-code ${CLAUDE_CODE_VERSION}

人工闸门（脚本无法代劳，结尾清单会再列一次）：
  阶段 6 脚本亲自执行 auth login 并阻塞等待，人只负责浏览器/手机批准；
  手机 app 设置、E2EE 密钥备份、profile 秘密文件恢复仍需手工
EOF
}

lv1_echo_step() {
  echo; echo "==== $* ===="
}

lv1_is_dry() {
  [ "$MODE" = "dry-run" ]
}

lv1_setup_env() {
  readonly SCRIPT_NAME="$(lv1_get_script_filename)"
  readonly STAMP="$(date +%Y%m%d-%H%M%S)"

  # 命名避开 nvm.sh 内部的 local NVM_VERSION，readonly 撞名会导致 default 别名解析为空
  readonly NVM_PIN_VERSION="v0.41.0"
  readonly NODE_MAJOR="24"
  readonly HAPPIER_VERSION="0.2.24"
  readonly CLAUDE_CODE_VERSION="2.1.318"
  readonly ALLOW_SCRIPTS_LIST="@homebridge/node-pty-prebuilt-multiarch,node-pty,@happier-dev/cli"

  readonly NVM_DIR="${HOME}/.nvm"
  readonly HAPPIER_SERVICE_UNIT="happier-daemon.default.service"
  readonly DROPIN_DIR="${HOME}/.config/systemd/user/happier-daemon.default.service.d"
  readonly DROPIN_FILE="${DROPIN_DIR}/llms.conf"
  # 容器模式的 daemon 控制脚本（无 systemd 用户总线时使用）
  readonly CTL_SCRIPT="${HOME}/.local/bin/happier-daemon-ctl"
  # 清理动作的备份区：移出被服务扫描的目录，破坏先备份
  readonly BACKUP_DIR="${HOME}/.local/state/install-happier/backups"
  readonly PROFILE_LIB_DIR="${HOME}/.claude-code-env_profiles"
  readonly FORWARD_VARS="ANTHROPIC_BASE_URL,ANTHROPIC_AUTH_TOKEN,ANTHROPIC_MODEL,ANTHROPIC_DEFAULT_HAIKU_MODEL,ANTHROPIC_DEFAULT_SONNET_MODEL,ANTHROPIC_DEFAULT_OPUS_MODEL,CLAUDE_CODE_MAX_CONTEXT_TOKENS,CLAUDE_CODE_SUBAGENT_MODEL,DEFAULT_MODEL"

  # 带值/开关类选项的默认值
  PROFILE_PATH=""
  PURGE_SYSTEM_NODE=0
  WITH_EXTRA_CLIS=0
  SKIP_PAIR=0
  # 运行时模式："" 待探测；FORCE_RUNTIME 非空时按参数强制（container/systemd）
  FORCE_RUNTIME=""
  RUNTIME_MODE=""
  # 清理动作开关：--cleanup 时只做常驻注册清理，不执行安装
  CLEANUP=0
}

lv1_mode_determination() {
  MODE=""
  while (( $# > 0 )); do
    case "${1}" in
      --dry-run|-n)
        MODE="dry-run"
        ;;
      --apply)
        MODE="apply"
        ;;
      --profile)
        if [ "$#" -lt 2 ]; then
          echo "错误：--profile 缺少参数值" >&2
          lv1_usage >&2
          exit 2
        fi
        PROFILE_PATH="$2"
        shift
        ;;
      --purge-system-node)
        PURGE_SYSTEM_NODE=1
        ;;
      --with-extra-clis)
        WITH_EXTRA_CLIS=1
        ;;
      --skip-pair)
        SKIP_PAIR=1
        ;;
      --container)
        FORCE_RUNTIME="container"
        ;;
      --no-container)
        FORCE_RUNTIME="systemd"
        ;;
      --cleanup)
        CLEANUP=1
        ;;
      --help|-h)
        lv1_usage
        exit 0
        ;;
      *)
        echo "未知参数：$1（用 --help 查看用法）" >&2
        lv1_usage >&2
        exit 2
        ;;
    esac
    shift
  done

  if [ -z "$MODE" ]; then
    lv1_usage
    exit 0
  fi
}

# 加载 nvm（干净机器上 nvm.sh 可能尚不存在，调用方负责判空）
lv1_load_nvm() {
  if [ -s "${NVM_DIR}/nvm.sh" ]; then
    # shellcheck disable=SC1090
    . "${NVM_DIR}/nvm.sh"
  fi
}

# apply 模式下的破坏性动作确认；dry-run 永不发问
lv2_confirm() {
  local prompt="$1"
  if lv1_is_dry; then
    return 0
  fi
  local choice
  read -r -p "${prompt} [y/N]: " choice
  case "${choice,,}" in
    y|yes)
      return 0
      ;;
    *)
      return 1
      ;;
  esac
}

# 用户属主文件写入：dry-run 打印 diff，apply 先备份 .bak.STAMP 再写入
lv2_user_write() {
  local path="$1" content="$2"
  if lv1_is_dry; then
    echo "[DRY-RUN] 将写入 $path（无需 sudo），变更预览："
    if [ -f "$path" ]; then
      diff -u "$path" <(printf '%s' "$content") || true
    else
      echo "  （文件当前不存在，将新建）"
      printf '%s' "$content" | sed 's/^/  + /'
    fi
    return
  fi
  mkdir -p "$(dirname "$path")"
  if [ -f "$path" ]; then
    cp -a "$path" "${path}.bak.${STAMP}"
    echo "已写入 $path（备份：${path}.bak.${STAMP}）"
  else
    echo "已写入 $path（新建）"
  fi
  printf '%s' "$content" > "$path"
}

# 用户总线探针：systemd 用户实例可用返回 0；开发容器（PID 1 非 systemd、无 logind）返回 1
lv2_user_bus_available() {
  systemctl --user show-environment >/dev/null 2>&1
}

# 判定运行时模式：参数强制优先，否则以用户总线探针自动探测
lv2_detect_runtime() {
  if [ -n "$FORCE_RUNTIME" ]; then
    RUNTIME_MODE="$FORCE_RUNTIME"
    echo "运行时模式（参数强制）：${RUNTIME_MODE}"
    return
  fi
  if lv2_user_bus_available; then
    RUNTIME_MODE="systemd"
  else
    RUNTIME_MODE="container"
  fi
  echo "运行时模式（自动探测）：${RUNTIME_MODE}"
  if [ "$RUNTIME_MODE" = "container" ]; then
    echo "  依据：systemctl --user 探针失败；systemctl is-system-running = $(systemctl is-system-running 2>/dev/null || true)"
  fi
}

# ---------- 阶段 1：预检 ----------
lv3_preflight() {
  lv1_echo_step "1/10 环境预检"

  if [ -f /etc/os-release ]; then
    # shellcheck disable=SC1091
    . /etc/os-release
    echo "发行版：${PRETTY_NAME:-unknown}"
    if [ "${ID:-}" != "ubuntu" ]; then
      echo "[warn] ID=${ID:-unknown} 非 ubuntu，本脚本按 Ubuntu 设计，继续请自行承担风险"
    fi
  else
    echo "[warn] 未找到 /etc/os-release，本脚本仅在 Ubuntu 上实测过"
  fi

  local missing=()
  local cmd
  for cmd in curl git make g++ python3; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
      missing+=("$cmd")
    fi
  done
  if [ ${#missing[@]} -gt 0 ]; then
    echo "缺少基础工具：${missing[*]}"
    echo "请先执行：sudo apt-get update && sudo apt-get install -y ${missing[*]}"
    exit 1
  fi
  echo "基础工具（curl/git/make/g++/python3）齐全"

  if env | grep -qi 'proxy='; then
    echo "检测到代理环境变量，安装流量走当前代理"
  else
    echo "[info] 未检测到代理变量；若 npm/github 访问受限，先 export 代理后重跑"
  fi

  lv2_detect_runtime
}

# ---------- 阶段 2：系统 Node 处置 ----------
lv3_system_node() {
  lv1_echo_step "2/10 系统 Node 探测"

  if ! command -v node >/dev/null 2>&1; then
    echo "[skip] 未检测到系统 node，无需清理"
    return 0
  fi

  local node_path
  node_path="$(command -v node)"
  echo "当前 node：${node_path}（$(node -v 2>/dev/null || echo 版本未知)）"

  case "$node_path" in
    /usr/*)
      if [ "$RUNTIME_MODE" = "container" ]; then
        echo "[info] 容器模式：系统 Node（$(node -v 2>/dev/null || echo 版本未知)）是镜像资产，保留不 purge"
        echo "[info] nvm Node 在 PATH 中优先，系统 Node 不参与 Happier 运行"
        return 0
      fi
      ;;
    *)
      echo "[skip] node 不在 /usr 下（疑似已是 nvm/用户态安装），不处理"
      return 0
      ;;
  esac

  echo "[warn] 检测到 apt 安装的系统 Node，与 nvm 路线冲突"
  if [ "$PURGE_SYSTEM_NODE" -ne 1 ]; then
    echo "处置方式（二选一）后重跑："
    echo "  1. 加 --purge-system-node 由本脚本执行 purge"
    echo "  2. 手工：sudo apt purge nodejs && sudo rm -f /usr/bin/happier /usr/bin/happier-dev /usr/bin/happier-mcp"
    exit 1
  fi

  if ! lv2_confirm "即将 purge 系统 nodejs 并清理 /usr/bin 下 happier 软链，确认"; then
    echo "已取消"
    exit 1
  fi
  if lv1_is_dry; then
    echo "[DRY-RUN] sudo rm -f /usr/bin/happier /usr/bin/happier-dev /usr/bin/happier-mcp"
    echo "[DRY-RUN] sudo apt-get purge -y nodejs"
  else
    sudo rm -f /usr/bin/happier /usr/bin/happier-dev /usr/bin/happier-mcp
    sudo apt-get purge -y nodejs
  fi
  echo "purge 只动 /usr，不碰 ~/.claude 与 ~/.claude.json"
}

# ---------- 阶段 3：nvm ----------
lv3_nvm() {
  lv1_echo_step "3/10 nvm 安装探测"

  if [ -s "${NVM_DIR}/nvm.sh" ]; then
    lv1_load_nvm
    echo "[skip] nvm 已存在（$(nvm --version)）"
    return 0
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] curl -o- https://raw.githubusercontent.com/nvm-sh/nvm/${NVM_PIN_VERSION}/install.sh | bash"
    echo "[DRY-RUN] 备用：git clone https://github.com/nvm-sh/nvm.git ${NVM_DIR} && git -C ${NVM_DIR} checkout ${NVM_PIN_VERSION}"
    return 0
  fi

  if curl -o- "https://raw.githubusercontent.com/nvm-sh/nvm/${NVM_PIN_VERSION}/install.sh" | bash; then
    :
  else
    echo "[warn] raw.githubusercontent 路线失败，改用 git clone 备用路线"
    git clone https://github.com/nvm-sh/nvm.git "${NVM_DIR}"
    git -C "${NVM_DIR}" checkout "${NVM_PIN_VERSION}"
  fi
  lv1_load_nvm
  echo "nvm 安装完成：$(nvm --version)"
}

# ---------- 阶段 4：Node ----------
lv3_node() {
  lv1_echo_step "4/10 Node ${NODE_MAJOR} 安装探测"
  lv1_load_nvm

  local current_major=""
  if command -v node >/dev/null 2>&1; then
    current_major="$(node -v | sed 's/^v\([0-9]*\).*/\1/')"
  fi

  if [ "$current_major" = "$NODE_MAJOR" ]; then
    echo "[skip] Node 已满足：$(node -v) / npm $(npm -v)"
    return 0
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] nvm install ${NODE_MAJOR} && nvm alias default ${NODE_MAJOR}"
    echo "[DRY-RUN] 卡住时备用：NVM_NODEJS_ORG_MIRROR=https://npmmirror.com/mirrors/node nvm install ${NODE_MAJOR}"
    return 0
  fi

  if ! nvm install "${NODE_MAJOR}"; then
    echo "[warn] nodejs.org 路线失败，改用 npmmirror 镜像"
    NVM_NODEJS_ORG_MIRROR=https://npmmirror.com/mirrors/node nvm install "${NODE_MAJOR}"
  fi
  nvm alias default "${NODE_MAJOR}" >/dev/null
  nvm use "${NODE_MAJOR}" >/dev/null
  echo "Node 安装完成：$(node -v) / npm $(npm -v)"
}

# ---------- 阶段 5：全局 CLI ----------
lv3_clis() {
  lv1_echo_step "5/10 全局 CLI 安装探测"
  lv1_load_nvm
  nvm use default >/dev/null 2>&1 || true

  local installed

  installed="$(happier --version 2>/dev/null || true)"
  if [ "$installed" = "$HAPPIER_VERSION" ]; then
    echo "[skip] happier 已是 pin 版本 ${HAPPIER_VERSION}"
  else
    echo "安装 @happier-dev/cli@${HAPPIER_VERSION}（当前：${installed:-未安装}）"
    if lv1_is_dry; then
      echo "[DRY-RUN] npm install -g @happier-dev/cli@${HAPPIER_VERSION}"
    else
      npm install -g "@happier-dev/cli@${HAPPIER_VERSION}"
    fi
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] npm config set allow-scripts=${ALLOW_SCRIPTS_LIST} --location=user"
  else
    npm config set allow-scripts="${ALLOW_SCRIPTS_LIST}" --location=user
  fi

  installed="$(claude --version 2>/dev/null | head -1 | sed 's/ .*//' || true)"
  if [ "$installed" = "$CLAUDE_CODE_VERSION" ]; then
    echo "[skip] claude-code 已是 pin 版本 ${CLAUDE_CODE_VERSION}"
  else
    echo "安装 @anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}（当前：${installed:-未安装}）"
    if lv1_is_dry; then
      echo "[DRY-RUN] npm install -g @anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}"
    else
      npm install -g "@anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}"
    fi
  fi

  if [ "$WITH_EXTRA_CLIS" -eq 1 ]; then
    if command -v gemini >/dev/null 2>&1 && command -v codex >/dev/null 2>&1; then
      echo "[skip] gemini-cli 与 codex 均已安装"
    elif lv1_is_dry; then
      echo "[DRY-RUN] npm install -g @google/gemini-cli @openai/codex"
    else
      echo "安装 gemini-cli 与 codex（最新版）"
      npm install -g @google/gemini-cli @openai/codex
    fi
  else
    echo "[info] 未加 --with-extra-clis，跳过 gemini/codex"
  fi
}

# ---------- 阶段 6：登录（人工闸门）----------

# 核验 Happier 云账号登录态。注意 auth status 退出码恒为 0，以 JSON 的 ok 字段为准
lv2_happier_auth_ok() {
  local status_json
  status_json="$("$node_abs" "$cli_index" auth status --json 2>/dev/null)"
  printf '%s' "$status_json" | grep -q '"ok":true'
}

lv3_pair_gate() {
  lv1_echo_step "6/10 Happier 账号登录（人工闸门）"
  lv1_resolve_node_paths

  if lv2_happier_auth_ok; then
    echo "[skip] Happier 已登录，跳过登录"
    return 0
  fi
  echo "当前未登录（auth status：not_authenticated）"

  if lv1_is_dry; then
    echo "[DRY-RUN] ${node_abs} ${cli_index} auth login --no-open"
    echo "[DRY-RUN] 登录返回后执行 auth status --json，核验到 ok:true 才进入下一阶段"
    return 0
  fi

  # --skip-pair 只跳过登录尝试，不免核验；未登录绝不带空凭证进入阶段 7
  if [ "$SKIP_PAIR" -eq 1 ]; then
    echo "错误：--skip-pair 指定但本机未登录，无法跳过" >&2
    echo "去掉 --skip-pair 重跑以执行登录，或先手工执行：happier auth login --no-open" >&2
    exit 1
  fi

  # OAuth 链接要打印到终端并阻塞等待批准，管道/CI 等非 tty 环境无法完成
  if [ ! -t 0 ] || [ ! -t 1 ]; then
    echo "错误：登录需要交互终端（打印授权链接并等待批准），当前 stdin/stdout 不是 tty" >&2
    echo "请在交互 SSH 中重跑，或先手工执行：happier auth login --no-open" >&2
    exit 1
  fi

  local attempt=1
  local max_attempts=3
  while [ "$attempt" -le "$max_attempts" ]; do
    echo "第 ${attempt}/${max_attempts} 次登录：终端将打印授权链接，用浏览器或手机 app 打开并批准"
    echo "（尚无账号时在打开的页面注册；链接过期会失败，可重新生成）"
    # 退出码不作判据，统一以登录后的 auth status 核验为准
    if "$node_abs" "$cli_index" auth login --no-open; then
      :
    else
      echo "[info] 登录命令返回非零（链接过期或未批准），以状态核验为准"
    fi

    if lv2_happier_auth_ok; then
      echo "登录核验通过：auth status ok:true"
      return 0
    fi

    echo "[warn] 核验未通过：仍为 not_authenticated"
    if [ "$attempt" -eq "$max_attempts" ]; then
      echo "已达最大尝试次数 ${max_attempts}，退出；已装软件不受影响，重跑本脚本即可续上" >&2
      exit 1
    fi
    if ! lv2_confirm "是否重新生成授权链接再试一次"; then
      echo "已放弃登录，退出；重跑本脚本可从本阶段继续" >&2
      exit 1
    fi
    attempt=$((attempt + 1))
  done
}

# ---------- 阶段 7：常驻 daemon（按运行时模式分支）----------

# 把残留路径移出服务扫描目录、归档到备份区（破坏先备份硬规则）；路径不存在直接跳过
lv2_archive_file() {
  local src="$1"
  if [ ! -e "$src" ]; then
    return 0
  fi
  if lv1_is_dry; then
    echo "[DRY-RUN] 备份并移除：${src} -> ${BACKUP_DIR}/${STAMP}/"
    return 0
  fi
  mkdir -p "${BACKUP_DIR}/${STAMP}"
  mv -v "$src" "${BACKUP_DIR}/${STAMP}/"
}

# 容器模式专用：清掉无总线环境里的服务注册残留
# 死 unit 会让 happier 误判"后台服务已安装"，从而拒绝 daemon start；只在 container 模式调用
lv3_cleanup_remnants() {
  local unit_path="${HOME}/.config/systemd/user/${HAPPIER_SERVICE_UNIT}"
  local targets=()
  local item

  if [ -f "$unit_path" ]; then
    targets+=("$unit_path")
  fi
  if [ -d "$DROPIN_DIR" ]; then
    targets+=("$DROPIN_DIR")
  fi

  if [ ${#targets[@]} -eq 0 ]; then
    echo "[skip] 无服务注册残留"
    return 0
  fi

  echo "[warn] 检测到无总线环境中的服务注册残留（会拦截手动 daemon 启动）："
  for item in "${targets[@]}"; do
    echo "  - ${item}"
  done
  if ! lv2_confirm "确认将以上 ${#targets[@]} 项备份到 ${BACKUP_DIR}/${STAMP} 并移除"; then
    echo "已取消：残留保留，daemon 启动会被 Happier 拒绝"
    exit 1
  fi
  for item in "${targets[@]}"; do
    lv2_archive_file "$item"
  done
}

# --cleanup 独立入口：容器模式归档残留与 ctl；systemd 模式走官方卸载契约
lv3_cleanup_action() {
  lv1_echo_step "清理常驻注册残留（${RUNTIME_MODE} 模式）"

  if [ "$RUNTIME_MODE" = "container" ]; then
    lv3_cleanup_remnants
    if [ -e "$CTL_SCRIPT" ]; then
      echo "[warn] 检测到容器模式控制脚本：${CTL_SCRIPT}"
      if lv2_confirm "确认一并备份并移除该控制脚本"; then
        lv2_archive_file "$CTL_SCRIPT"
      else
        echo "[skip] 保留控制脚本：${CTL_SCRIPT}"
      fi
    else
      echo "[skip] 无控制脚本：${CTL_SCRIPT}"
    fi
    echo "清理完成：配对状态（~/.happier）、nvm、profile 库均未触碰"
    return 0
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] happier service uninstall（官方契约，需要可用的用户总线）"
  else
    happier service uninstall --yes
  fi
}

# 容器模式：生成 happier-daemon-ctl 并调用官方 daemon start 手动驻留
lv3_container_ctl() {
  lv3_profile_guard
  lv3_cleanup_remnants
  lv1_render_ctl_content

  if [ -f "$CTL_SCRIPT" ] && printf '%s' "$CTL_CONTENT" | cmp -s - "$CTL_SCRIPT"; then
    echo "[skip] 控制脚本内容无漂移：${CTL_SCRIPT}"
  else
    lv2_user_write "$CTL_SCRIPT" "$CTL_CONTENT"
    if ! lv1_is_dry; then
      chmod 700 "$CTL_SCRIPT"
      echo "权限已收紧：chmod 700 ${CTL_SCRIPT}"
    else
      echo "[DRY-RUN] chmod 700 ${CTL_SCRIPT}"
    fi
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] ${CTL_SCRIPT} start（内部执行 happier daemon start --takeover）"
    return
  fi

  "$CTL_SCRIPT" start
}

lv3_service() {
  lv1_echo_step "7/10 常驻 daemon 探测（${RUNTIME_MODE} 模式）"

  if [ "$RUNTIME_MODE" = "container" ]; then
    lv3_container_ctl
    return
  fi

  local unit_path="${HOME}/.config/systemd/user/${HAPPIER_SERVICE_UNIT}"
  if [ -f "$unit_path" ]; then
    echo "[skip] 服务单元已存在：${unit_path}"
    echo "[info] 切换 Node 大版本后需手工刷新：happier service install"
    return 0
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] happier service install（用户级，无需 sudo）"
  else
    happier service install
  fi
}

# ---------- 阶段 8：linger ----------
lv3_linger() {
  lv1_echo_step "8/10 linger 状态探测"

  if [ "$RUNTIME_MODE" = "container" ]; then
    echo "[skip] 容器模式无 systemd-logind，linger 不适用；daemon 驻留由 ${CTL_SCRIPT} 负责"
    return 0
  fi

  if ! command -v loginctl >/dev/null 2>&1; then
    echo "[warn] 无 loginctl（非 systemd 系统），跳过 linger"
    return 0
  fi

  if loginctl show-user "$(id -un)" 2>/dev/null | grep -q 'Linger=yes'; then
    echo "[skip] linger 已开启"
    return 0
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] sudo loginctl enable-linger $(id -un)"
    return 0
  fi

  if ! sudo -n true 2>/dev/null; then
    echo "[warn] sudo 缓存已过期，请先在终端执行 sudo -v 后重跑本脚本"
    exit 1
  fi
  sudo loginctl enable-linger "$(id -un)"
  echo "linger 状态：$(loginctl show-user "$(id -un)" | grep Linger)"
}

# 解析 nvm node 与 Happier CLI 的绝对路径（动态生成不 pin 小版本），结果写入全局变量
# 供 systemd drop-in 与容器 ctl 脚本两处渲染共用，保证两条路线命令同源
lv1_resolve_node_paths() {
  lv1_load_nvm
  node_abs="$(nvm which default 2>/dev/null || true)"
  if [ -z "$node_abs" ] || [ ! -x "$node_abs" ]; then
    echo "未取到 nvm node 路径，Node 安装完成后带相同参数重跑本脚本" >&2
    exit 1
  fi
  node_prefix="$(dirname "$(dirname "$node_abs")")"
  cli_index="${node_prefix}/lib/node_modules/@happier-dev/cli/package-dist/index.mjs"
  if [ ! -f "$cli_index" ]; then
    echo "未找到 Happier 入口：${cli_index}，确认 CLI 已通过 nvm 全局安装" >&2
    exit 1
  fi
}

# 渲染 systemd drop-in 内容（参照教程 3.6）
lv1_render_dropin_content() {
  lv1_resolve_node_paths

  DROPIN_CONTENT="[Service]
ExecStart=
ExecStart=/bin/bash -c 'source ${PROFILE_PATH} && exec ${node_abs} ${cli_index} daemon start-sync --takeover'
Environment=HAPPIER_SESSION_FORWARD_ENV=${FORWARD_VARS}
"
}

# 渲染容器模式的 daemon 控制脚本（无 systemd 用户总线时使用）
# 全部绝对路径，绕开 .bashrc 非交互早退；凭证仍只 source profile，不复制秘密值
lv1_render_ctl_content() {
  lv1_resolve_node_paths

  CTL_CONTENT="#!/usr/bin/env bash
# ============================================================================
# happier-daemon-ctl：无 systemd 用户总线环境（开发容器）的 Happier daemon 控制
# 由 ${SCRIPT_NAME} 生成，重跑安装器会按 diff 备份后刷新本文件
# 官方手动驻留契约：daemon start（分离式）/ stop / status
# node 与入口均为绝对路径，与 systemd 单元的 ExecStart 严格同源，不依赖 PATH
# ============================================================================
set -euo pipefail

readonly PROFILE_PATH=\"${PROFILE_PATH}\"
readonly NODE_BIN=\"${node_abs}\"
readonly CLI_INDEX=\"${cli_index}\"
readonly FORWARD_VARS=\"${FORWARD_VARS}\"

ctl_is_running() {
  \"\$NODE_BIN\" \"\$CLI_INDEX\" daemon status 2>/dev/null | grep -q 'Daemon is running'
}

ctl_start() {
  if ctl_is_running; then
    echo '[skip] Happier daemon 已在运行'
    return 0
  fi
  # profile 路径为空时不 source；FORWARD_VARS 名单与 systemd drop-in 保持一致
  /bin/bash -c '
    if [ -s \"\$1\" ]; then
      . \"\$1\"
    fi
    export HAPPIER_SESSION_FORWARD_ENV=\"\$2\"
    export HAPPIER_NO_BROWSER_OPEN=1
    exec \"\$3\" \"\$4\" daemon start --takeover
  ' _ \"\$PROFILE_PATH\" \"\$FORWARD_VARS\" \"\$NODE_BIN\" \"\$CLI_INDEX\"
  echo '启动指令已发出，用本脚本 status 查看状态'
}

ctl_stop() {
  \"\$NODE_BIN\" \"\$CLI_INDEX\" daemon stop
}

ctl_status() {
  \"\$NODE_BIN\" \"\$CLI_INDEX\" daemon status
}

ctl_logs() {
  local latest
  latest=\"\$(ls -t \"\$HOME/.happier/logs/\"*.log 2>/dev/null | head -1 || true)\"
  if [ -z \"\$latest\" ]; then
    echo '暂无日志文件'
    return 0
  fi
  echo \"最新日志：\$latest\"
  tail -n 40 \"\$latest\"
}

case \"\${1:-}\" in
  start)
    ctl_start
    ;;
  stop)
    ctl_stop
    ;;
  status)
    ctl_status
    ;;
  logs)
    ctl_logs
    ;;
  *)
    echo \"用法：\$0 {start|stop|status|logs}\"
    exit 2
    ;;
esac
"
}

# profile 校验与权限加固：两条运行时路线共用；未提供 profile 只告警不失败
lv3_profile_guard() {
  if [ -z "$PROFILE_PATH" ]; then
    echo "[warn] 未提供 --profile，daemon 将无凭证，远程会话会报 Not logged in"
    return 0
  fi

  case "$PROFILE_PATH" in
    /*)
      ;;
    *)
      echo "错误：--profile 需要绝对路径，收到：${PROFILE_PATH}" >&2
      exit 2
      ;;
  esac

  if [ ! -f "$PROFILE_PATH" ]; then
    echo "profile 文件不存在：${PROFILE_PATH}"
    echo "请先从私有备份恢复 profile 库（${PROFILE_LIB_DIR}），秘密文件不进 git"
    exit 1
  fi

  # 权限加固：目录 700、文件 600
  if lv1_is_dry; then
    echo "[DRY-RUN] chmod 700 ${PROFILE_LIB_DIR}（若目录存在）"
    echo "[DRY-RUN] chmod 600 ${PROFILE_PATH}"
  else
    if [ -d "$PROFILE_LIB_DIR" ]; then
      chmod 700 "$PROFILE_LIB_DIR"
    fi
    chmod 600 "$PROFILE_PATH"
  fi
}

# ---------- 阶段 9：凭证注入 ----------
lv3_dropin() {
  lv1_echo_step "9/10 llms profile 与凭证注入探测"

  if [ "$RUNTIME_MODE" = "container" ]; then
    echo "[skip] 容器模式无 systemd drop-in；profile 校验已在阶段 7 完成，注入已并入 ${CTL_SCRIPT}"
    return 0
  fi

  if [ -z "$PROFILE_PATH" ]; then
    echo "[warn] 未提供 --profile，跳过 drop-in；远程会话将报 Not logged in"
    echo "[warn] 凭证恢复后续跑：bash ${SCRIPT_NAME} --apply --skip-pair --profile <profile.env 绝对路径>"
    return 0
  fi

  lv3_profile_guard

  lv1_render_dropin_content

  if [ -f "$DROPIN_FILE" ] && grep -Fq "source ${PROFILE_PATH}" "$DROPIN_FILE"; then
    echo "[skip] drop-in 已指向同一 profile：${DROPIN_FILE}"
  else
    lv2_user_write "$DROPIN_FILE" "$DROPIN_CONTENT"
    if ! lv1_is_dry; then
      echo "校验写入结果（只看 source 路径，不打印任何凭证值）："
      grep -F 'source ' "$DROPIN_FILE"
    fi
  fi

  if lv1_is_dry; then
    echo "[DRY-RUN] systemctl --user daemon-reload"
    echo "[DRY-RUN] systemctl --user restart ${HAPPIER_SERVICE_UNIT}"
  else
    systemctl --user daemon-reload
    systemctl --user restart "$HAPPIER_SERVICE_UNIT"
  fi
}

# 容器模式只读验收：官方 daemon status 判活、进程环境只看值长度、日志供人工判读
lv3_verify_container() {
  local failures=0

  if happier daemon status 2>/dev/null | grep -q 'Daemon is running'; then
    echo "Happier daemon：running"
  else
    echo "[info] daemon 未运行（dry-run 或未启动时属预期）"
    if ! lv1_is_dry; then
      failures=1
    fi
  fi

  if [ -f "$CTL_SCRIPT" ]; then
    echo "控制脚本：${CTL_SCRIPT}（子命令 start/stop/status/logs）"
  elif ! lv1_is_dry; then
    echo "[warn] 缺少控制脚本：${CTL_SCRIPT}"
    failures=1
  fi

  # daemon 进程环境只输出变量名与值长度，绝不打印值
  if [ -n "$PROFILE_PATH" ] && ! lv1_is_dry; then
    local daemon_pid
    daemon_pid="$(pgrep -u "$(id -un)" -f 'package-dist/index.mjs' | head -1 || true)"
    if [ -n "$daemon_pid" ] && [ -r "/proc/${daemon_pid}/environ" ]; then
      echo "daemon 注入变量（名称 => 值长度）："
      tr '\0' '\n' < "/proc/${daemon_pid}/environ" \
        | awk -F= '/^(ANTHROPIC_|CLAUDE_CODE_|DEFAULT_MODEL)/{name=$1; val=$0; sub(/^[^=]*=/,"",val); print "  " name" => "length(val)}'
    else
      echo "[warn] 未找到 daemon 进程或环境不可读"
      failures=1
    fi
  fi

  # 手动 daemon 日志正常运行也有内容，只展示路径与尾部，不做非空失败判定
  local latest
  latest="$(ls -t "${HOME}/.happier/logs/"*.log 2>/dev/null | head -1 || true)"
  if [ -n "$latest" ]; then
    echo "最新日志：${latest}"
    tail -n 10 "$latest"
  else
    echo "[info] 暂无 daemon 日志文件"
  fi

  if [ "$failures" -ne 0 ]; then
    return 1
  fi
  return 0
}

# ---------- 阶段 10：只读验收（两种模式都执行）----------
lv3_verify() {
  lv1_echo_step "10/10 只读验收"

  local failures=0

  if happier --version >/dev/null 2>&1; then
    echo "happier CLI：$(happier --version)"
  else
    echo "[warn] happier CLI 不可用（dry-run 或安装未完成时属预期）"
    if ! lv1_is_dry; then failures=1; fi
  fi

  if [ "$RUNTIME_MODE" = "container" ]; then
    lv3_verify_container || failures=1
  else
    local active
    active="$(systemctl --user is-active "$HAPPIER_SERVICE_UNIT" 2>/dev/null || true)"
    if [ "$active" = "active" ]; then
      echo "systemd 服务：active"
    else
      echo "[info] systemd 服务状态：${active:-未知}（dry-run 或未安装时属预期）"
      if ! lv1_is_dry && [ -f "${HOME}/.config/systemd/user/${HAPPIER_SERVICE_UNIT}" ]; then
        failures=1
      fi
    fi

    if command -v loginctl >/dev/null 2>&1 && loginctl show-user "$(id -un)" 2>/dev/null | grep -q 'Linger=yes'; then
      echo "linger：yes"
    else
      echo "[info] linger：未开启（dry-run 时属预期）"
    fi

    # daemon 环境只输出变量名与值长度，绝不打印值
    if [ -f "$DROPIN_FILE" ] && ! lv1_is_dry; then
      local main_pid
      main_pid="$(systemctl --user show -p MainPID --value "$HAPPIER_SERVICE_UNIT" 2>/dev/null || true)"
      if [ -n "$main_pid" ] && [ "$main_pid" != "0" ] && [ -r "/proc/${main_pid}/environ" ]; then
        echo "daemon 注入变量（名称 => 值长度）："
        tr '\0' '\n' < "/proc/${main_pid}/environ" \
          | awk -F= '/^(ANTHROPIC_|CLAUDE_CODE_|DEFAULT_MODEL)/{name=$1; val=$0; sub(/^[^=]*=/,"",val); print "  " name" => "length(val)}'
      else
        echo "[warn] 无法读取 daemon MainPID 环境"
        failures=1
      fi
      local err_log="${HOME}/.happier/logs/daemon-service.default.err.log"
      if [ -f "$err_log" ] && [ -s "$err_log" ]; then
        echo "[warn] 错误日志非空：${err_log}"
        tail -n 10 "$err_log"
      else
        echo "错误日志为空"
      fi
    fi
  fi

  if [ "$failures" -ne 0 ]; then
    echo "验收存在失败项，按上方 [warn] 排查后重跑（已完成阶段会自动 skip）"
    exit 1
  fi
}

lv3_manual_gates() {
  cat <<TIP

------------------------------------------------------------------
脚本结束后的人工动作清单（无法自动化）：
  1. 手机安装 Happier app 并登录同账号（App Store id6758554297）
  2. app Settings → Session → Default session type 改为 Direct
  3. app Settings > Account > Privacy：关闭 Analytics 与 Crash reports
  4. 通知设置：按需关闭推送明文只留角标；实测一次审批推送到达
  5. E2EE 账号恢复密钥备份进密码管理器
  6. 手机新建会话发消息验收：正常回复即全链路通过（旧失败会话不会自愈，必须新开）
重跑入口：bash "${SCRIPT_NAME}" --apply --skip-pair（已满足阶段全部 skip）
TIP

  if [ "$RUNTIME_MODE" = "container" ]; then
    cat <<TIP
容器模式专属边界：
  1. docker restart 后 daemon 不会自启，重连执行：${CTL_SCRIPT} start
  2. 容器 recreate/remove 会清空 home（nvm、配对、profile 全部蒸发），需整链重跑
------------------------------------------------------------------
TIP
  fi
}

main() {
  lv1_setup_env
  lv1_mode_determination "$@"

  echo "模式：$MODE    时间戳：$STAMP    profile：${PROFILE_PATH:-未提供}"
  lv3_preflight

  if [ "$CLEANUP" -eq 1 ]; then
    lv3_cleanup_action
    if lv1_is_dry; then
      echo
      echo "================ DRY-RUN 结束，未做任何修改 ================"
    fi
    return 0
  fi

  lv3_system_node
  lv3_nvm
  lv3_node
  lv3_clis
  lv3_pair_gate
  lv3_service
  lv3_linger
  lv3_dropin
  lv3_verify
  lv3_manual_gates

  if lv1_is_dry; then
    echo
    echo "================ DRY-RUN 结束，未做任何修改 ================"
    echo "确认预览无误后执行：bash ${SCRIPT_NAME} --apply（按需追加选项）"
  fi
}

main "$@"

