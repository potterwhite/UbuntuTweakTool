#!/usr/bin/env bash
set -euo pipefail
if [ x"${V:-}" = x"1" ]; then
  set -x
fi



lv1_get_script_filename(){
  local script_path="${BASH_SOURCE[0]}"
  local script_name
  script_name="$(basename "$script_path")"
  echo "$script_name"
}

lv1_usage() {
  cat <<EOF
一键修复本机代理：所有入口统一指向 ${PROXY_URL}，免疫 LAN IP 变动

用法：
  bash "${SCRIPT_NAME}" [选项]

选项：
  --dry-run, -n        预览全部变更，不写文件、不调用 sudo、不跑 apt
  --apply              实际执行（自动备份被修改的系统文件）
  --restore            回滚到脚本首次修改前的状态（最早的 .bak 备份）
  --help, -h           显示帮助
  --proxy-host HOST    代理监听地址，默认 127.0.0.1（禁止写 LAN IP，DHCP 会变）
  --proxy-port PORT    代理监听端口，默认 7890；以上两个带值选项均可省略，省略即默认值

本脚本写入的环境变量（profile.d 与 environment.d 两处，共八个）：
  http_proxy  https_proxy  all_proxy
  HTTP_PROXY  HTTPS_PROXY  ALL_PROXY   默认值均为 ${PROXY_URL}
  no_proxy    NO_PROXY                   默认值：${NO_PROXY}
  协议匹配：
    http:// 请求读 http_proxy，
    https:// 请求读 https_proxy，
    all_proxy 兜底
EOF
}


lv1_echo_step() {
   echo; echo "==== $* ====";
}

lv1_is_dry() {
   [ "$MODE" = "dry-run" ];
}

lv1_validate_proxy_target() {
  if [ -z "$PROXY_HOST" ]; then
    echo "错误：--proxy-host 不能为空" >&2
    exit 2
  fi
  if ! [[ "$PROXY_PORT" =~ ^[0-9]+$ ]]; then
    echo "错误：端口必须是数字，收到：$PROXY_PORT" >&2
    exit 2
  fi
  if [ "$PROXY_PORT" -lt 1 ] || [ "$PROXY_PORT" -gt 65535 ]; then
    echo "错误：端口超出 1-65535，收到：$PROXY_PORT" >&2
    exit 2
  fi
  PROXY_URL="http://${PROXY_HOST}:${PROXY_PORT}"
  readonly PROXY_URL
  readonly PROXY_HOST PROXY_PORT
}

lv1_mode_determination(){
  MODE=""
  while (( $# > 0 )); do
    case "${1}" in
      --dry-run|-n) MODE="dry-run" ;;
      --apply)      MODE="apply" ;;
      --restore)    MODE="restore" ;;
      --help|-h)      lv1_usage; exit 0 ;;
      --proxy-host)
        if [ "$#" -lt 2 ]; then
          echo "错误：--proxy-host 缺少参数值" >&2
          lv1_usage >&2
          exit 2
        fi
        PROXY_HOST="$2"
        shift
        ;;
      --proxy-port)
        if [ "$#" -lt 2 ]; then
          echo "错误：--proxy-port 缺少参数值" >&2
          lv1_usage >&2
          exit 2
        fi
        PROXY_PORT="$2"
        shift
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

lv1_setup_env(){
  readonly SCRIPT_NAME="$(lv1_get_script_filename)"
  PROXY_HOST="127.0.0.1"
  PROXY_PORT="7890"
  PROXY_URL="http://${PROXY_HOST}:${PROXY_PORT}"   # 普通变量，给 --help 提供默认展示值

  readonly NO_PROXY="localhost,127.0.0.1,::1,.local,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10"
  readonly STAMP="$(date +%Y%m%d-%H%M%S)"
  APT_FILE=/etc/apt/apt.conf.d/01proxy
  PROF_FILE=/etc/profile.d/proxy.sh
  ENV_FILE="$HOME/.config/environment.d/proxy.conf"
}

# 选项解析与校验通过后再渲染三段配置，保证模板中的 $PROXY_URL 是最终值
lv1_render_proxy_content() {
  APT_CONTENT="Acquire::http::Proxy \"$PROXY_URL/\";
Acquire::https::Proxy \"$PROXY_URL/\";
"

  PROF_CONTENT="# 统一指向本机 mihomo，禁止写 LAN IP（DHCP 会变，历史上 .68/.69/.164 均已烂掉）
export http_proxy=\"$PROXY_URL\"
export https_proxy=\"$PROXY_URL\"
export all_proxy=\"$PROXY_URL\"
export HTTP_PROXY=\"$PROXY_URL\"
export HTTPS_PROXY=\"$PROXY_URL\"
export ALL_PROXY=\"$PROXY_URL\"
export no_proxy=\"$NO_PROXY\"
export NO_PROXY=\"$NO_PROXY\"
"

  ENV_CONTENT="http_proxy=$PROXY_URL
https_proxy=$PROXY_URL
all_proxy=$PROXY_URL
HTTP_PROXY=$PROXY_URL
HTTPS_PROXY=$PROXY_URL
ALL_PROXY=$PROXY_URL
no_proxy=$NO_PROXY
NO_PROXY=$NO_PROXY
"
}

# lv2_root_write <路径> <新内容>：dry-run 打印 diff，apply 先备份再写入
lv2_root_write() {
  local path="$1" content="$2"
  if lv1_is_dry; then
    echo "[DRY-RUN] 将写入 $path（需要 sudo），变更预览："
    if [ -f "$path" ]; then
      diff -u "$path" <(printf '%s' "$content") || true
    else
      echo "  （文件当前不存在，将新建）"
      printf '%s' "$content" | sed 's/^/  + /'
    fi
    return
  fi
  [ -f "$path" ] && sudo cp -a "$path" "${path}.bak.${STAMP}"
  printf '%s' "$content" | sudo tee "$path" >/dev/null
  echo "已写入 $path（备份：${path}.bak.${STAMP}，如原文件不存在则无备份）"
}

# lv2_user_write <路径> <新内容>：同上，但属主是当前用户、无需 sudo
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
  [ -f "$path" ] && cp -a "$path" "${path}.bak.${STAMP}"
  printf '%s' "$content" > "$path"
  echo "已写入 $path"
}

# lv2_root_restore <路径>：用最早的备份回滚（= 脚本首次修改前的状态）
lv2_root_restore() {
  local path="$1" earliest all
  all=$(ls -1 "${path}".bak.* 2>/dev/null || true)
  if [ -z "$all" ]; then
    echo "  $path 没有备份，跳过"
    return
  fi
  earliest=$(printf '%s\n' "$all" | sort | head -1)
  echo "  $path 的全部备份："
  printf '%s\n' "$all" | sed 's/^/    /'
  if lv1_is_dry; then
    echo "[DRY-RUN] 将用最早备份 $earliest 恢复 $path"
    return
  fi
  sudo cp -a "$earliest" "$path"
  echo "  已恢复 $path <- $earliest"
  echo "  （如需恢复到其他时间点，可手工 sudo cp 对应备份；确认无误后可自行删除 .bak 文件）"
}

lv2_preparation_verification(){
  echo "模式：$MODE    代理：$PROXY_URL    时间戳：$STAMP"

  lv1_echo_step "0. 前置检查：代理端口 ${PROXY_HOST}:${PROXY_PORT} 是否在监听（只读）"
  if ! timeout 2 bash -c "echo > /dev/tcp/${PROXY_HOST}/${PROXY_PORT}"; then
    echo "错误：${PROXY_HOST}:${PROXY_PORT} 连不上，请先启动 Clash Verge 再跑本脚本"
    exit 1
  fi
  echo "OK：${PROXY_HOST}:${PROXY_PORT} 正在监听"
}

lv3_restore_working(){
  lv1_echo_step "回滚系统文件"
  lv2_root_restore "$APT_FILE"
  lv2_root_restore "$PROF_FILE"
  ENV_BAKS=$(ls -1 "${ENV_FILE}".bak.* 2>/dev/null || true)
  if [ -n "$ENV_BAKS" ]; then
    ENV_EARLIEST=$(printf '%s\n' "$ENV_BAKS" | sort | head -1)
    if lv1_is_dry; then
      echo "[DRY-RUN] 将用最早备份 $ENV_EARLIEST 恢复 $ENV_FILE"
    else
      cp -a "$ENV_EARLIEST" "$ENV_FILE"
      echo "已恢复 $ENV_FILE <- $ENV_EARLIEST"
    fi
  elif [ -f "$ENV_FILE" ]; then
    if lv1_is_dry; then
      echo "[DRY-RUN] 将删除 $ENV_FILE（无备份，说明它由本脚本新建，回滚即删除）"
    else
      rm -f "$ENV_FILE"
      echo "已删除 $ENV_FILE"
    fi
  else
    echo "  $ENV_FILE 不存在，跳过"
  fi
  echo
  echo "回滚完成。重新登录或执行 source /etc/profile.d/proxy.sh 让旧变量生效。"
  exit 0
}


lv3_write_all(){
  lv1_echo_step "1/4 apt 代理（$APT_FILE）"
  lv2_root_write "$APT_FILE" "$APT_CONTENT"

  lv1_echo_step "2/4 登录 shell / SSH 代理（$PROF_FILE）"
  lv2_root_write "$PROF_FILE" "$PROF_CONTENT"

  lv1_echo_step "3/4 systemd 用户会话持久化（$ENV_FILE）"
  lv2_user_write "$ENV_FILE" "$ENV_CONTENT"
  if lv1_is_dry; then
    echo "[DRY-RUN] 将执行 systemctl --user set-environment ...（向当前用户会话注入同样的变量）"
  else
    # shellcheck disable=SC2086
    systemctl --user set-environment \
      http_proxy="$PROXY_URL" https_proxy="$PROXY_URL" all_proxy="$PROXY_URL" \
      HTTP_PROXY="$PROXY_URL" HTTPS_PROXY="$PROXY_URL" ALL_PROXY="$PROXY_URL" \
      no_proxy="$NO_PROXY" NO_PROXY="$NO_PROXY"
    echo "已注入当前 systemd 用户会话"
  fi

  lv1_echo_step "4/4 只读验证（两种模式都实际执行，不修改系统）"
  curl -x "$PROXY_URL" -s -o /dev/null -w 'Google 204 隧道 -> %{http_code}（%{time_total}s）\n' \
    --max-time 10 http://www.google.com/generate_204
  curl -x "$PROXY_URL" -s --max-time 10 ipinfo.io/json | python3 -I -c \
    "import json,sys;d=json.load(sys.stdin);print('代理出口:',d.get('ip'),d.get('country'),'（白名单模式显示 CN 属正常）')"

  if lv1_is_dry; then
    echo
    echo "================ DRY-RUN 结束，未做任何修改 ================"
    echo "确认预览无误后执行： bash $0 --apply"
    exit 0
  fi

  lv1_echo_step "实测 sudo apt-get update"
  if sudo apt-get update -qq; then
    echo "apt update 成功，代理修复完成"
  else
    echo "警告：apt update 仍有报错，请把上方输出贴出来排查（系统文件已备份，可用 --restore 回滚）"
  fi

  cat <<TIP

------------------------------------------------------------------
收尾：
1. 已打开的终端继承旧环境：当前窗口执行 source /etc/profile.d/proxy.sh，
  或注销重新登录（推荐）。
2. 测代理用：curl -I --max-time 10 https://www.google.com/generate_204
  返回 204 即正常；别用 ipinfo 判断（白名单规则下它本来就直连）。
3. 回滚命令：bash "$SCRIPT_NAME" --restore
4. 可选：禁用弃坑软件 CFW 的开机自启——
  mv ~/.config/autostart/cfw.desktop ~/.config/autostart/cfw.desktop.disabled
5. SSH 协议不读 http_proxy：git@github.com 形式的 remote 靠 ~/.ssh/config 的
  ProxyCommand 走代理，检查：grep -n ProxyCommand ~/.ssh/config
  （须指向 ${PROXY_HOST}:${PROXY_PORT}；硬编码 LAN IP 会在换 IP 后失效，2026-12 已踩过）
------------------------------------------------------------------
TIP

}

main(){

  lv1_setup_env

  lv1_mode_determination "$@"

  lv1_validate_proxy_target

  lv1_render_proxy_content

  lv2_preparation_verification

  if [ "$MODE" = "restore" ]; then
    lv3_restore_working
  fi

  lv3_write_all

}

main "$@"