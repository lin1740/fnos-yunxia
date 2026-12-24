#!/bin/bash
### fncast_daemon.sh — 内置投屏服务（Go/WebRTC）的宿主守护
###
### 角色：替代原 webrtc 容器的位置，同时**保持 boot_guard 既有状态语义**
### （running / started / stopped / exit）。boot_guard 用同名字段的状态文件判断
### 停用→启用时序、143 退出码，因此这里必须写同样的字段。
###
### 安全：由内置登录页把关；进程以包用户身份运行，不需要 root。
set +e
### FNCAST_PATH_FIX：飞牛应用回调 PATH 不含 /usr/bin，docker 会找不到
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

VAR_DIR="${TRIM_PKGVAR:-/vol1/@appdata/yunxia}"
APP_DIR="${TRIM_APPDEST:-${TRIM_PKGAPPDIR:-/vol1/@appcenter/yunxia}}"
### 应用自带 adb 必须优先；审核机可能完全没有 /usr/bin/adb。
export PATH="$APP_DIR/server:$PATH"
LOG="$VAR_DIR/fncast.log"
PIDF="$VAR_DIR/fncast.pid"
STATE="$VAR_DIR/fncast.state"
CONTAINER="${FNCAST_CONTAINER:-yunxia-redroid}"

PORT="${FNCAST_PORT:-}"
if [ -z "$PORT" ] && [ -f "$VAR_DIR/ports.conf" ]; then
    PORT="$(sed -n 's/^WEB_PORT=//p' "$VAR_DIR/ports.conf" 2>/dev/null | head -n1)"
fi
case "$PORT" in ''|*[!0-9]*) PORT=18445 ;; esac

### 4.1.2：HTTP/HTTPS 是否对外开放由 ports.conf 的 OPEN_WEB / OPEN_HTTPS 决定
### （安装向导选择，默认不开放）。未写这两个字段的旧配置按“开放”处理，避免升级把老用户挡在门外。
### 不开放时 HTTP 只监听 127.0.0.1（飞牛统一网关/应用中心入口仍能通过本机反代访问），
### HTTPS 则完全不监听；开放时才绑定 0.0.0.0。
OPEN_WEB="$(sed -n 's/^OPEN_WEB=//p' "$VAR_DIR/ports.conf" 2>/dev/null | head -n1)"
case "$OPEN_WEB" in
    0) BIND_HOST="127.0.0.1" ;;
    *) BIND_HOST="0.0.0.0" ;;
esac
OPEN_HTTPS="$(sed -n 's/^OPEN_HTTPS=//p' "$VAR_DIR/ports.conf" 2>/dev/null | head -n1)"
case "$OPEN_HTTPS" in
    0) HTTPS_ADDR="-" ;;
    *) HTTPS_ADDR="0.0.0.0:18446" ;;
esac

case "$(uname -m)" in
    x86_64|amd64) BIN="$APP_DIR/server/fncast_amd64" ;;
    aarch64|arm64) BIN="$APP_DIR/server/fncast_arm64" ;;
    *) BIN="$APP_DIR/server/fncast_amd64" ;;
esac

mkdir -p "$VAR_DIR" 2>/dev/null

state_get(){ sed -n "s/^$1=//p" "$STATE" 2>/dev/null | head -n1; }
# 【2026-12-10 修】pid 文件里的 pid 光「kill -0 活着」不够：pid 会被系统复用，
# 复用后的进程随便是谁都会被当成守护。必须确认它真是 __run 本体。
_pid_is_run(){ tr '\0' ' ' < "/proc/$1/cmdline" 2>/dev/null | grep -q 'fncast_daemon.sh __run'; }
pid_alive(){ p=$(cat "$PIDF" 2>/dev/null); case "$p" in ''|*[!0-9]*) return 1;; esac; kill -0 "$p" 2>/dev/null || return 1; _pid_is_run "$p"; }
# 【2026-11-28 关键修复】pid 文件可能因升级、手工清理或容器重建而丢失，
# 只认 pid 文件会让 boot_guard 每 60 秒误判“画面服务不在”并拉起第二份 fncast，
# 第二份启动时的 adb/端口操作会打断 scrcpy 连接 —— 表现就是视频流每分钟 EOF 一次。
# 这里按进程名兜底判定，并在需要时补写 pid，保证 status/start 幂等。
# 【2026-12-10 修】兜底判定原来用 `pgrep -f fncast_amd64`，会把**网关本体**
# （server/fncast_amd64，本来就是常驻的）当成守护进程 —— start 于是永远认为
# “已在运行”直接返回，真正的守护 __run 从来没被拉起过，采集/投屏全线停摆
# （boot_guard 看到 running=1 也不补）。只认 __run 这一条命令行。
svc_pid(){ pgrep -f 'fncast_daemon.sh __run' 2>/dev/null | head -n1; }
svc_alive(){
    pid_alive && return 0
    _sp=$(svc_pid)
    case "$_sp" in ''|*[!0-9]*) return 1 ;; esac
    echo "$_sp" > "$PIDF" 2>/dev/null
    return 0
}

# 【2026-12-10 修】网关端口哨兵。
# 背景：boot_guard 每 60 秒 respawn 一次 __run。若上一轮的网关成了孤儿
# （PIDF 被覆盖/删除，或写 pid 时目录被 root 持有 —— 实测 line 350 报
# Permission denied），新实例 bind $PORT 必然失败、进程立刻退出，被 respawn
# 后又失败，fncast.log 里滚成「监听失败: bind: address already in use /
# fncast 异常退出 rc=1（第 919 次）」，而真正在对外服务的还是那个孤儿。
# 现在起网关前先判定端口占用者：是本产品网关且健康就接管复用，否则清理。
_port_holder(){
    if command -v ss >/dev/null 2>&1; then
        ss -lntp 2>/dev/null | grep -E "[:.]$PORT[[:space:]]" \
            | grep -o 'pid=[0-9]*' | cut -d= -f2 | head -n1
    elif command -v lsof >/dev/null 2>&1; then
        lsof -t -iTCP:"$PORT" -sTCP:LISTEN 2>/dev/null | head -n1
    fi
}
_is_our_gw(){ tr '\0' ' ' < "/proc/$1/cmdline" 2>/dev/null | grep -q 'server/fncast_'; }
_gw_healthy(){
    if command -v curl >/dev/null 2>&1; then
        curl -fsS -m 2 "http://127.0.0.1:$PORT/health" >/dev/null 2>&1
    else
        return 0
    fi
}
# 容器是否已完成 boot（端口自愈只在 boot 完成后动手，避免把正常的启动过程当成故障）
_boot_ok(){
    [ "$(timeout 6 docker exec "$CONTAINER" getprop sys.boot_completed 2>/dev/null | tr -d '\r\n ')" = "1" ]
}

write_state(){
    { echo "running=$1"; echo "started=$2"; echo "stopped=$3"; echo "exit=$4"; } > "$STATE" 2>/dev/null
    chmod 644 "$STATE" 2>/dev/null
}

ADB_PORT_DEDICATED="${FNCAST_ADB_PORT:-5038}"
_adb_to(){ _adb_timeout="$1"; shift; timeout "$_adb_timeout" adb "$@"; }
_adb_server_pids(){
    {
        if command -v ss >/dev/null 2>&1; then
            ss -ltnp 2>/dev/null | grep -E "[:.]${ADB_PORT_DEDICATED}[[:space:]]" \
                | grep -o 'pid=[0-9]*' | cut -d= -f2
        fi
        if command -v lsof >/dev/null 2>&1; then
            lsof -t -iTCP:"$ADB_PORT_DEDICATED" -sTCP:LISTEN 2>/dev/null
        fi
        # 4.1.1：ss/lsof 在非 root 或进程属于其他包用户时会看不到 pid，导致更新后旧 server
        # 永远清了。直接扫 /proc，把命令行里带 tcp:<专用端口> 的 adb 进程都找出来。
        for _d in /proc/[0-9]*; do
            _p="${_d#/proc/}"
            [ "$(cat "$_d/comm" 2>/dev/null)" = "adb" ] || continue
            case "$(tr '\0' ' ' < "$_d/cmdline" 2>/dev/null)" in
                *"tcp:${ADB_PORT_DEDICATED}"*) echo "$_p" ;;
            esac
        done
    } | grep -E '^[0-9]+$' | sort -u
}
_adb_port_listening(){
    if command -v ss >/dev/null 2>&1; then
        ss -ltn 2>/dev/null | grep -qE "[:.]${ADB_PORT_DEDICATED}[[:space:]]"
        return $?
    fi
    return 1
}
# 只清理本产品专用端口上的 adb server：卸载/重装后旧 server 的可执行文件已被删除（exe -> (deleted)），
# 新 adb 客户端连过去会一直等回应。直接按端口找到并结束，并用带超时的 adb kill-server 兜底。
_adb_kill_dedicated_server(){
    _adb_killed=0
    for _adb_round in 1 2 3; do
        _adb_any=0
        for _adb_p in $(_adb_server_pids); do
            case "$_adb_p" in ''|*[!0-9]*) continue ;; esac
            [ "$(cat "/proc/$_adb_p/comm" 2>/dev/null)" = "adb" ] || continue
            _adb_cl="$(tr '\0' ' ' < "/proc/$_adb_p/cmdline" 2>/dev/null)"
            case "$_adb_cl" in *"tcp:${ADB_PORT_DEDICATED}"*) ;; *) continue ;; esac
            _adb_any=1
            kill -TERM "$_adb_p" 2>/dev/null || true
            for _adb_w in 1 2 3 4 5; do kill -0 "$_adb_p" 2>/dev/null || break; sleep 0.2; done
            kill -0 "$_adb_p" 2>/dev/null && kill -KILL "$_adb_p" 2>/dev/null
            _adb_killed=$((_adb_killed+1))
        done
        if ! _adb_port_listening; then break; fi
        # 端口仍被占用：让运行在该端口上的 adb server 自己退出（不依赖是否能看到 pid）。
        ANDROID_ADB_SERVER_PORT="$ADB_PORT_DEDICATED" timeout 6 adb kill-server >/dev/null 2>&1 || true
        sleep 0.4
        [ "$_adb_any" = "1" ] || break
    done
    if [ "$_adb_killed" -gt 0 ]; then
        echo "[daemon $(date +%H:%M:%S)] 已清理 ${ADB_PORT_DEDICATED} 上的旧 adb server（${_adb_killed} 个）" >> "$VAR_DIR/avd.log" 2>/dev/null
    elif _adb_port_listening; then
        echo "[daemon $(date +%H:%M:%S)] 警告：${ADB_PORT_DEDICATED} 端口仍被占用，旧 adb server 可能未清理" >> "$VAR_DIR/avd.log" 2>/dev/null
    fi
    return 0
}
# 【2026-12-19 新增·根治「更新/重装后 adb 永久 unauthorized」】
# adb server 只在启动那一刻读一次密钥文件并缓存在内存里。只要 5038 上的 server
# 进程启动时间早于当前密钥文件（fncast_adbkey 的 mtime），就说明它内存里拿的是旧钥。
_adb_pid_start_epoch(){
    [ -r "/proc/$1/stat" ] || return 1
    _btime="$(awk '/^btime /{print $2; exit}' /proc/stat 2>/dev/null)"
    case "$_btime" in ''|*[!0-9]*) return 1 ;; esac
    _hz="$(getconf CLK_TCK 2>/dev/null || echo 100)"
    case "$_hz" in ''|*[!0-9]*) _hz=100 ;; esac
    # /proc/pid/stat 第 22 字段 starttime（comm 可能含空格/括号，先剥掉 "pid (comm) "）
    _ticks="$(sed 's/^[0-9]* (.*) //' "/proc/$1/stat" 2>/dev/null | awk '{print $20}')"
    case "$_ticks" in ''|*[!0-9]*) return 1 ;; esac
    echo $(( _btime + _ticks / _hz ))
}
_adb_server_stale(){
    [ -f "$ADB_VENDOR_KEYS" ] || return 1
    _kmt="$(stat -c %Y "$ADB_VENDOR_KEYS" 2>/dev/null)"
    case "$_kmt" in ''|*[!0-9]*) return 1 ;; esac
    for _p in $(_adb_server_pids); do
        _se="$(_adb_pid_start_epoch "$_p" 2>/dev/null)" || continue
        case "$_se" in ''|*[!0-9]*) continue ;; esac
        # 留 1 秒容差：同一秒内先后创建不算旧
        [ $(( _se + 1 )) -lt "$_kmt" ] && return 0
    done
    return 1
}
_adb_server_ensure(){
    # 【2026-12-19】密钥换新后旧 server 还活着且能响应 devices，原来只测「有响应」就复用，
    # 结果旧钥签名的设备永远 unauthorized。先按「server 早于密钥文件」判旧并换掉。
    if _adb_server_stale; then
        echo "[daemon $(date +%H:%M:%S)] 5038 上的 adb server 启动早于密钥文件（内存里是旧钥），重建" >> "$VAR_DIR/avd.log" 2>/dev/null
        _adb_kill_dedicated_server
        _adb_to 12 start-server >/dev/null 2>&1
        return 0
    fi
    # 正常 server 的 devices 会立刻返回；超时说明 server 无响应或不存在，清掉后重新拉起。
    if _adb_to 5 devices >/dev/null 2>&1; then return 0; fi
    _adb_kill_dedicated_server
    _adb_to 12 start-server >/dev/null 2>&1
    return 0
}

# 【2026-12-13 新增·「帧率显示几十但画面像 PPT」的根因修复】
# 现场实测：容器内 adbd 会自己死掉（容器里 0 个 adbd 进程，172.19.0.2:5555 直接 refused），
# 之后 avd 探测编码器必然失败 → 误判「容器内没有任何 H.264 编码器」→ 不启动 scrcpy
# → 整场退回 screenrecord（实测 3 fps，画面像 PPT、滑动不跟手）。
# 旧巡检只比对 /data/misc/adb/adb_keys，adbd 死了它永远补不回来，这个状态能一直持续到
# 重启应用。这里补上「adbd 死了就重新拉起」的一步，判据只看容器内进程表，不依赖 adb 是否可用。
_adbd_ensure(){
    command -v docker >/dev/null 2>&1 || return 0
    local n
    n="$(docker exec "$CONTAINER" sh -c 'ps -A 2>/dev/null' 2>/dev/null | grep -c '[a]dbd' | tr -d '\r\n')"
    case "$n" in ''|*[!0-9]*) return 0 ;; esac
    [ "$n" = "0" ] || return 0
    docker exec -u 0 "$CONTAINER" sh -c 'setprop service.adb.tcp.port 5555; stop adbd 2>/dev/null; sleep 0.5; start adbd 2>/dev/null' >/dev/null 2>&1
    echo "[$(date '+%F %T')] 容器内 adbd 已停止，已重新拉起（恢复 adb 链路）" >> "$VAR_DIR/avd.log" 2>/dev/null
    sleep 3
}

# 【2026-12-13 新增】采集进程（avd）掉线自愈。
# 守护 __run 只在启动那一刻拉一次 avd；之后无论是它自己退了、被 OOM 杀掉，
# 还是上一轮启动失败，都没有人再拉回来 —— 主服务就永远停在 screenrecord 兜底
# （实测 3 fps、画面像 PPT、滑动不跟手，用户看到的「帧率几十却是 PPT」有一半来自这里）。
# 巡检每 15 秒看一次：adb 正常但 avd 不在，就按与 __run 完全一致的参数补拉。
_avd_ensure(){
    local arch avd
    arch="$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')"
    avd="$APP_DIR/server/fncastavd_$arch"
    [ -x "$avd" ] || return 0
    pgrep -x "fncastavd_$arch" >/dev/null 2>&1 && return 0
    # 网关都没在跑（应用已停用）时不拉采集，避免停用后还占着容器屏幕
    pgrep -f "$BIN" >/dev/null 2>&1 || return 0
    mkdir "$VAR_DIR/avd_spawn.lock" 2>/dev/null || return 0
    if ! pgrep -x "fncastavd_$arch" >/dev/null 2>&1; then
        echo "[$(date '+%F %T')] avd 不在运行，巡检重新拉起（scrcpy 通道）" >> "$LOG" 2>/dev/null
        setsid env ANDROID_ADB_SERVER_PORT="${ANDROID_ADB_SERVER_PORT:-5038}" \
            ADB_VENDOR_KEYS="${ADB_VENDOR_KEYS:-$VAR_DIR/fncast_adbkey}" \
            FNCAST_SCRCPY_CONTROL="${FNCAST_SCRCPY_CONTROL:-1}" \
            FNCAST_MAX_SIZE="${FNCAST_MAX_SIZE:-}" \
            FNCAST_VIDEO_ENCODER="${FNCAST_VIDEO_ENCODER:-}" \
            FNCAST_VIDEO_BITRATE="${FNCAST_VIDEO_BITRATE:-}" "$avd" \
            -var "$VAR_DIR" -app "$APP_DIR" -udp 127.0.0.1:18450 \
            -tcp 127.0.0.1:18451 -container "$CONTAINER" \
            >> "$VAR_DIR/avd.log" 2>&1 < /dev/null &
    fi
    sleep 20
    rmdir "$VAR_DIR/avd_spawn.lock" 2>/dev/null
}

do_stop(){
    # 2026-12-08：巡检是独立常驻进程，停服务时显式收掉，避免「应用已停但还在补授权」。
    _hp="$(cat "$VAR_DIR/fncast_heal.lock/pid" 2>/dev/null)"
    if [ -n "$_hp" ]; then kill -TERM "$_hp" 2>/dev/null; rm -rf "$VAR_DIR/fncast_heal.lock" 2>/dev/null; fi
    if svc_alive; then
        kill -TERM "$(cat "$PIDF")" 2>/dev/null
        for _i in 1 2 3 4 5 6 7 8 9 10; do pid_alive || break; sleep 0.3; done
        pid_alive && kill -9 "$(cat "$PIDF")" 2>/dev/null
    fi
    rm -f "$PIDF" 2>/dev/null
    # 【2026-12-10】pid 文件丢失或不可写时上面的 kill 什么也杀不到，网关会变成
    # 孤儿一直占着 $PORT，下次 start 必然 bind 失败。这里按命令行兜底收掉。
    for _p in $(pgrep -f "$BIN" 2>/dev/null); do
        tr '\0' ' ' < "/proc/$_p/cmdline" 2>/dev/null | grep -q 'server/fncast_' || continue
        kill -TERM "$_p" 2>/dev/null
    done
    # 停止应用时一并收掉本应用 adb 客户端与专用 5038 server，避免留下旧进程拖住下次启动。
    for _ap in $(ps -eo pid,args 2>/dev/null | grep -F "$APP_DIR/server/adb-runtime" | grep -v grep | awk '{print $1}'); do
        [ "$_ap" = "$$" ] && continue
        kill -TERM "$_ap" 2>/dev/null || true
    done
    _adb_kill_dedicated_server
}

do_run(){
    # 日志路径先定义：下面的降权/引导段就要往它写，不能等文件后半段再赋值
    # （历史 bug：$_avdlog 为空 → "line 65: : No such file or directory"）
    _avdlog="$VAR_DIR/avd.log"
    # ---- 运行期强制降权（2026-11-28）----
    # 安装/回调可能以 root 触发 start，若就这样常驻，宿主里会多出一个 root 进程，
    # 而且 $VAR_DIR、.avd_run.sh、adb key 全被 root 持有 → 包用户写不了、
    # avd 报 "写启动脚本失败: permission denied" → 采集 Aborted → 黑屏。
    # 规则：root 只做一次性文件写入/授权，然后立刻 exec 成包用户，不留 root 常驻。
    if [ "$(id -u)" = "0" ]; then
        _pu="${TRIM_PKGUSER:-docker-yunxia}"
        if id "$_pu" >/dev/null 2>&1; then
            _pg=$(id -gn "$_pu" 2>/dev/null)
            chown -R "$_pu:$_pg" "$VAR_DIR" 2>/dev/null
            [ -f "$VAR_DIR/fncast_adbkey" ] && chmod 600 "$VAR_DIR/fncast_adbkey" 2>/dev/null
            chown root:root "$APP_DIR"/server/* 2>/dev/null
            chmod 755 "$APP_DIR"/server/* 2>/dev/null
            echo "[daemon $(date +%H:%M:%S)] 以 root 触发，降权到 $_pu 运行" >> "$_avdlog" 2>/dev/null
            # 【2026-12-10】AOSP 14+ 的控制通道要有内置键盘才建得起来，键盘由
            # server/virtkbd 通过容器 /dev/uinput 造出；而 /dev/uinput 依赖宿主内核
            # uinput 模块（fnOS 默认不加载，只留一个无效节点）。在 root 阶段补上；
            # 加载失败不影响投屏（会退化成走 input 注入，手感略差），只记一行日志。
            if ! grep -qw uinput /proc/modules 2>/dev/null; then
                modprobe uinput 2>/dev/null \
                    && echo "[daemon $(date +%H:%M:%S)] 已加载宿主 uinput 模块（容器内置键盘用）" >> "$_avdlog" 2>/dev/null
            fi
            # 【2026-12-13】/dev/uinput 默认是 root:root 0600，容器里以 docker-yunxia 身份跑的
            # 注入进程打不开它 —— 表现就是「内置键盘没反应、滑动注入失效」。只放开这一个节点。
            chmod 666 /dev/uinput 2>/dev/null \
                && echo "[daemon $(date +%H:%M:%S)] 已放开 /dev/uinput 读写权限（0666）" >> "$_avdlog" 2>/dev/null
            # 以 root 启动时先清掉专用端口上任何身份残留的旧 adb server（例如上一次安装以其他用户拉起）。
            _adb_kill_dedicated_server
            # adb 已随 FPK 提供；禁止在安装/启动时改动宿主软件包。
            command -v adb >/dev/null 2>&1 \
                && echo "[daemon $(date +%H:%M:%S)] 使用应用内 adb：$(command -v adb)" >> "$_avdlog" 2>/dev/null \
                || echo "[daemon $(date +%H:%M:%S)] 应用内 adb 缺失或架构不支持" >> "$_avdlog" 2>/dev/null
            # 优先 setpriv：它是 exec 替换自身，宿主不会残留 root 进程；
            # 没有 setpriv 才退回 su（su 会留一个 root 等待进程）。
            if command -v setpriv >/dev/null 2>&1; then
                exec setpriv --reuid="$_pu" --regid="$_pg" --init-groups \
                    env TRIM_PKGVAR="$VAR_DIR" TRIM_APPDEST="$APP_DIR" HOME="$VAR_DIR" \
                    bash "$0" __run
            fi
            exec su -s /bin/bash "$_pu" -c \
                "TRIM_PKGVAR='$VAR_DIR' TRIM_APPDEST='$APP_DIR' HOME='$VAR_DIR' bash '$0' __run"
        fi
        echo "[daemon $(date +%H:%M:%S)] 警告：找不到包用户 $_pu，仍以 root 运行" >> "$_avdlog" 2>/dev/null
    fi
    # HOME 不可写时（app 回调启动常见），adb server 起不来，统一指到数据目录
    [ -w "${HOME:-/nonexistent}" ] || { HOME="$VAR_DIR"; export HOME; }
    _st=$(date +%s)
    write_state 1 "$_st" 0 0
    # ---- adb 环境固定（2026-11-28 新增）----
    # adb server 全宿主默认共用 5037，谁先启动用谁的钥匙——包用户的 scrcpy
    # 会搭别人的 server 拿别人的钥匙，授权必挂（反复黑屏的根因）。
    # 这里给产品用独立端口 5038 + 专用钥匙文件，与任何其他 adb server 物理隔离。
    export FNCAST_ADB_PORT="${FNCAST_ADB_PORT:-5038}"
    export ANDROID_ADB_SERVER_PORT="$FNCAST_ADB_PORT"
    export ADB_VENDOR_KEYS="$VAR_DIR/fncast_adbkey"
    # 【2026-11-28 修】scrcpy 原生控制通道默认开启：宿主机触控指令 <1ms/条。
    # 以前走 docker exec input（35ms/条），拖动时占满一个核、编码器被挤到 16fps。
    export FNCAST_SCRCPY_CONTROL="${FNCAST_SCRCPY_CONTROL:-1}"
    # 2026-12-07：把容器虚拟屏刷新率（redroid_fps）传给采集端。
    # 屏 45Hz 时 max_fps 设 60 会让编码器追不上合成直接 Aborted，
    # 所以档位必须以设备真实刷新率为天花板，不能用 CPU 核数猜。
    if [ -z "$FNCAST_DEVICE_FPS" ]; then
        FNCAST_DEVICE_FPS="$(docker exec "$CONTAINER" getprop ro.boot.redroid_fps 2>/dev/null | tr -d '\r\n')"
        case "$FNCAST_DEVICE_FPS" in ''|*[!0-9]*) FNCAST_DEVICE_FPS="" ;; esac
        export FNCAST_DEVICE_FPS
    fi
    # 【2026-11-28 定稿】不再用降分辨率换帧率：默认 max_size=1280（576x1280 原生竖屏）。
    # 硬件跟不上就接受较低帧率，画质优先；确需压低可显式设 FNCAST_MAX_SIZE（如 960）。
    export FNCAST_MAX_SIZE="${FNCAST_MAX_SIZE:-}"
    # 【2026-11-28】可选指定 H.264 编码器（如 c2.hardware.encoder.h264）。
    # 默认留空 = 按 MediaCodecList 顺序；avd 在连续失败时会自动清空并回退软编。
    export FNCAST_VIDEO_ENCODER="${FNCAST_VIDEO_ENCODER:-}"
    command -v adb >/dev/null 2>&1 && {
        if [ ! -f "$ADB_VENDOR_KEYS" ] || [ ! -f "$ADB_VENDOR_KEYS.pub" ]; then
            # HOME 可能是空的（app 回调启动场景），按候选路径找包用户的钥匙；
            # 都没有就用 adb keygen 现生成一把 —— 必须用 adb 自己的 PEM 格式，
            # 用 ssh-keygen 的 OpenSSH 私钥 adb 不认，握手会一直 unauthorized。
            _akhome=""
            for _cand in "$HOME" "/home/$(id -un 2>/dev/null)" "/vol1/@appdata/yunxia"; do
                [ -n "$_cand" ] && [ -f "$_cand/.android/adbkey" ] && { _akhome="$_cand"; break; }
            done
            if [ -n "$_akhome" ]; then
                cp "$_akhome/.android/adbkey" "$ADB_VENDOR_KEYS"
            else
                rm -f "$ADB_VENDOR_KEYS" "$ADB_VENDOR_KEYS.pub"
                timeout 8 adb keygen "$ADB_VENDOR_KEYS" >/dev/null 2>&1
            fi
            chmod 600 "$ADB_VENDOR_KEYS" 2>/dev/null
            # pub 必须用 adb pubkey 导出（adbd 只认这个格式）
            if [ -f "$ADB_VENDOR_KEYS" ]; then
                timeout 8 adb pubkey "$ADB_VENDOR_KEYS" > "$ADB_VENDOR_KEYS.pub" 2>/dev/null
                chmod 644 "$ADB_VENDOR_KEYS.pub" 2>/dev/null
            fi
        fi
        # 【2026-12-18 修】卸载/重装后旧 adb server 仍占着 5038（其 exe 已随旧包删除），
        # 新客户端连它无响应；这里带超时探测，无响应就按端口清掉旧 server 再重新拉起。
        _adb_server_ensure
    }
    # ---- adb_keys 自愈（2026-11-28 新增）----
    # 重装/升级重建容器数据卷会清空 /data/misc/adb/adb_keys，
    # adbd 变 unauthorized → scrcpy 起不来 → 画面黑屏。
    # 这里定期确保专用公钥在容器授权名单里；包用户在 docker 组，直接
    # docker exec 写，不需要 root。
    _adb_keys_selfheal(){
        command -v adb >/dev/null 2>&1 || return 0
        command -v docker >/dev/null 2>&1 || return 0
        # 【2026-12-13】先保容器内 adbd 活着：它死了之后下面所有 adb 操作都是空转。
        _adbd_ensure || true
        # 【2026-12-10 修·投屏每 30 秒断一次的根因】
        # 以前用 pgrep 匹配 "adb -L tcp:$PORT fork-server" 判断专用 server 是否活着。
        # 不同 adb 版本这条命令行写法不同（34+ 是 "... fork-server server"），匹配不到
        # 就执行 `adb start-server` —— 而 start-server 会**先杀掉现有 server 再起新的**，
        # 挂在它上面的 forward（scrcpy 视频 18452 / 音频 18449 / 控制）瞬间全部断开，
        # 采集日志立即出现「视频流结束 / 控制通道已断开」，随后整轮重建。
        # _adb_keys_selfheal 每 30 秒巡检一次，于是投屏稳定「每 30 秒黑一下再恢复」。
        # 改成直接问 server：adb 自己会在必要时拉起 server，已活着就复用，绝不误杀。
        if ! _adb_to 5 devices >/dev/null 2>&1; then
            _adb_kill_dedicated_server
            _adb_to 10 start-server >/dev/null 2>&1
            echo "[daemon $(date +%H:%M:%S)] adb server($FNCAST_ADB_PORT) 已重建" >> "$_avdlog"
        fi
        # 【2026-12-10 修】adbd 已经是 device 就别再往下折腾：下面那套
        # 「比对 adb_keys → 不一致就重写 → 重启 adbd」本来是给全新容器补授权的，
        # 但巡检每隔几十秒跑一次，只要比对有一点差异就会重启 adbd，
        # 每重启一次 adb 传输重建、forward 全断，scrcpy 立刻 EOF。
        # 连通就是授权正常，直接返回。
        _quick="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$CONTAINER" 2>/dev/null):5555"
        case "$_quick" in
            :5555) ;;
            *) [ "$(timeout 8 adb -s "$_quick" get-state 2>/dev/null)" = "device" ] && return 0 ;;
        esac
        docker exec "$CONTAINER" getprop sys.boot_completed >/dev/null 2>&1 || return 0
        [ -f "$ADB_VENDOR_KEYS.pub" ] || return 0
        # 公钥内容整体比对（adbd 只认 adb pubkey 导出的这一种格式）
        _mykey="$(head -c 80 "$ADB_VENDOR_KEYS.pub" 2>/dev/null)"
        [ -n "$_mykey" ] || return 0
        _hk="$(docker exec "$CONTAINER" head -c 80 /data/misc/adb/adb_keys 2>/dev/null)"
        _adb_key_changed=0
        if [ "$_hk" != "$_mykey" ]; then
            # 【2026-11-28 修】以前用 awk '{print $1}' 只写了 "ssh-rsa" 三个字母，
            # adbd 日志报 Invalid base64 key ssh-rsa，连接永远 unauthorized。
            cat "$ADB_VENDOR_KEYS.pub" \
                | docker exec -i -u 0 "$CONTAINER" sh -c 'cat > /data/misc/adb/adb_keys; chown system:shell /data/misc/adb/adb_keys 2>/dev/null; chmod 640 /data/misc/adb/adb_keys; setprop ctl.restart adbd' >/dev/null 2>&1
            echo "[daemon $(date +%H:%M:%S)] adb_keys 已自愈（adb pubkey 格式整条写入）" >> "$_avdlog"
            _adb_key_changed=1
        fi
        # 写入后必须重新连接并确认状态为 device。仅重启 adbd 后马上启动
        # scrcpy，在 ARM 慢机上会撞上 unauthorized/离线窗口，导致控制转发永久缺失。
        _adb_addr="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$CONTAINER" 2>/dev/null):5555"
        case "$_adb_addr" in :5555) return 0;; esac
        # 周期巡检绝不能无条件 disconnect：scrcpy 的视频和控制都依赖该 ADB
        # 连接，断一次就会造成停帧、触控失效，直到采集进程完成下一轮重建。
        # 【2026-12-10 修】以前只要「公钥字节比对不一致」就重写 adb_keys + 重启 adbd，
        # 而比对用的是 head -c 80 截断内容，容器里那行末尾若多了 \r/换行就永远不相等，
        # 于是每 30 秒重启一次 adbd → adb 传输重建 → forward 全断 → scrcpy 立刻 EOF。
        # 这是「投屏每隔几十秒黑一下、然后自己重建」的第二个来源。
        # 现在：只要 adb 已经是 device 状态就直接放过（连通即说明授权没问题），
        # 真正 unauthorized 时才去重写钥匙。
        _st="$(timeout 8 adb -s "$_adb_addr" get-state 2>/dev/null)"
        if [ "$_st" = "device" ]; then
            return 0
        fi
        # 【2026-12-19 修·更新/重装后永远 unauthorized → 18445 起不来的根因】
        # adb server 只在启动那一刻读一次密钥（fncast_adbkey）并缓存在内存里。
        # 应用更新/重装后数据目录里的密钥会重新生成（容器内 adb_keys 也随之更新），
        # 但上一轮遗留在 5038 端口的旧 server 还拿着旧钥签名 → adbd 验签失败 →
        # 设备永远 unauthorized（logcat 里 adbd 反复 send_auth_request）。
        # 判据：server 启动早于密钥文件（内存里必是旧钥），或 adb devices 明确报 unauthorized。
        # 重建节流 120 秒：刚重建的 server 仍 unauthorized 时可能是 adbd 在握手，别每轮巡检都掐。
        _rb_at="$(cat "$VAR_DIR/.adb_server_rebuilt_at" 2>/dev/null)"
        case "$_rb_at" in ''|*[!0-9]*) _rb_at=0 ;; esac
        _need_rb=0
        _adb_server_stale && _need_rb=1
        if [ "$_need_rb" = "0" ] && [ $(( $(date +%s) - _rb_at )) -ge 120 ]; then
            [ "$(timeout 6 adb devices 2>/dev/null | awk -v a="$_adb_addr" '$1==a{print $2}')" = "unauthorized" ] && _need_rb=1
        fi
        if [ "$_need_rb" = "1" ]; then
            date +%s > "$VAR_DIR/.adb_server_rebuilt_at" 2>/dev/null
            _adb_kill_dedicated_server
            _adb_to 12 start-server >/dev/null 2>&1 || true
            _adb_to 8 connect "$_adb_addr" >/dev/null 2>&1 || true
            _st="$(timeout 8 adb -s "$_adb_addr" get-state 2>/dev/null)"
            if [ "$_st" = "device" ]; then
                echo "[daemon $(date +%H:%M:%S)] adb server 已按新密钥重建，授权恢复（$_adb_addr）" >> "$_avdlog"
                return 0
            fi
        fi
        _adb_to 6 disconnect "$_adb_addr" >/dev/null 2>&1 || true
        # 已按新密钥重建 server 仍不是 device（多半是 adbd 刚重启还没握手完）：重试收紧到 8 次；
        # 其它情况（刚重写 adb_keys / adbd 重启）保持原来的 20 次，给慢机足够握手时间。
        _adb_tries=20
        [ "$_need_rb" = "1" ] && _adb_tries=8
        _adb_try=0
        while [ "$_adb_try" -lt "$_adb_tries" ]; do
            _adb_to 6 connect "$_adb_addr" >/dev/null 2>&1 || true
            [ "$(_adb_to 6 -s "$_adb_addr" get-state 2>/dev/null)" = device ] && {
                echo "[daemon $(date +%H:%M:%S)] adb 授权确认：device ($_adb_addr)" >> "$_avdlog"
                return 0
            }
            _adb_try=$((_adb_try + 1))
            sleep 1
        done
        echo "[daemon $(date +%H:%M:%S)] adb 授权仍未就绪：$_adb_addr" >> "$_avdlog"
        return 1
    }
    _adb_keys_selfheal || true
    # ARM/x86 均不能按芯片品牌猜硬编能力。先枚举 AOSP 实际暴露的编码器，再用
    # screenrecord 对候选编码器做短时 H.264 出帧测试；只有验证成功才交给采集端。
    # 小众 SoC 只要实现标准 MediaCodec 同样能命中，失败则保持空值走稳定软编。
    # 2026-12-06（D27）：探测结论除环境变量外还会写进 $VAR_DIR/media_hw_probe.state，
    # avd 的 auto 档直接读那份状态文件（stream_settings.json 存在时环境变量进不到 avd）。
    # 探测为空时必须显式清空，绝不能留着上一轮的硬编残留值继续用。
    # 【2026-12-10 修】探测必须等 AOSP 真正启动完成：boot 未完成时 screenrecord 起不来，
    # 探测必然返回空，这里就会当「硬编不可用」清空编码器；30 秒巡检一次就清一次，
    # 采集端在 auto / 显式之间来回跳，画面反复重建（日志里满屏「硬编不可用…尚未完成」）。
    if [ -z "$FNCAST_VIDEO_ENCODER" ] \
       && [ "$(docker exec "$CONTAINER" getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = "1" ]; then
        case "$(uname -m)" in
            aarch64|arm64|x86_64|amd64)
                _media_encoder="$(TRIM_PKGVAR="$VAR_DIR" TRIM_APPDEST="$APP_DIR" \
                    FNCAST_CONTAINER="$CONTAINER" bash "$APP_DIR/scripts/arm_hw_probe.sh" 2>>"$_avdlog")"
                case "$_media_encoder" in
                    c2.*|OMX.*)
                        FNCAST_VIDEO_ENCODER="$_media_encoder"
                        export FNCAST_VIDEO_ENCODER
                        echo "[daemon $(date +%H:%M:%S)] 硬编实测通过：$_media_encoder" >> "$_avdlog"
                        ;;
                    *)
                        FNCAST_VIDEO_ENCODER=""
                        export FNCAST_VIDEO_ENCODER
                        _probe_reason="$(sed -n 's/^reason=//p' "$VAR_DIR/media_hw_probe.state" 2>/dev/null | head -n1)"
                        echo "[daemon $(date +%H:%M:%S)] 硬编不可用，已清空编码器指定值并保持软件编码（${_probe_reason:-探测未给出结论}）" >> "$_avdlog"
                        ;;
                esac
                ;;
        esac
    fi
    # ---- 采集进程 ----
    # 2026-12-07：全量迁移到 scrcpy 5.1。旧版 fncastaudiod（预编译、硬编码 2.4）
    # 已从包内下线，这里只剩「确保它不复活」的清理，不再有任何启动分支。
    ARCH="$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')"
    AVD="$APP_DIR/server/fncastavd_$ARCH"
    _avdlog="$VAR_DIR/avd.log"
    # 默认启用 scrcpy 通道（27~30fps）；scrcpy 起不来时主服务会在 15 秒后
    # 自动回退到 screenrecord（详见 main.go 的 everScrcpy 逻辑）。
    # 2026-11-27 热改回写：默认值 0→1（声音+双流成为默认，与 NAS 在线版一致）
    if [ "${FNCAST_SCRCPY_VIDEO:-1}" = "1" ] && [ -x "$AVD" ]; then
        # 4.0.0：旧版 audiod 只做清理。它会连主会话的 localabstract:scrcpy 抢视频连接，
        # 实测表现为主投屏每 15 秒被掐断一次、画面反复重连、单应用标签页跟着掉线。
        if pgrep -f "fncastaudiod" >/dev/null 2>&1; then
            echo "[daemon $(date +%H:%M:%S)] 停用残留 audiod（与 scrcpy 通道互斥）" >> "$_avdlog"
            pkill -f "fncastaudiod" >/dev/null 2>&1 || true
            sleep 1
            pkill -9 -f "fncastaudiod" >/dev/null 2>&1 || true
        fi
        # 2026-12-07：判据从 `pgrep -f fncastavd` 改成按进程名精确匹配。
        # -f 会把「命令行里提到 fncastavd 的任何进程」都算作在运行：运维手工执行
        # `ps | grep fncastavd_amd64`、ssh 里带路径的命令，都会让这里误判成
        # 「avd 已在运行」而跳过启动 —— 实测一路跳到画面靠 screenrecord 兜底、
        # 音频整条链路不上线。comm 名（fncastavd_amd64，15 字符内）才是准确身份。
        if pgrep -x "fncastavd_$ARCH" >/dev/null 2>&1; then
            echo "[daemon $(date +%H:%M:%S)] avd 已在运行" >> "$_avdlog"
        else
            echo "[daemon $(date +%H:%M:%S)] 启动 avd（scrcpy 通道）" >> "$_avdlog"
            setsid env ANDROID_ADB_SERVER_PORT="$ANDROID_ADB_SERVER_PORT" \
                ADB_VENDOR_KEYS="$ADB_VENDOR_KEYS" \
                FNCAST_SCRCPY_CONTROL="${FNCAST_SCRCPY_CONTROL:-1}" \
                FNCAST_MAX_SIZE="${FNCAST_MAX_SIZE:-}" \
                FNCAST_VIDEO_ENCODER="${FNCAST_VIDEO_ENCODER:-}" \
                FNCAST_VIDEO_BITRATE="${FNCAST_VIDEO_BITRATE:-}" "$AVD" \
                -var "$VAR_DIR" -app "$APP_DIR" -udp 127.0.0.1:18450 \
                -tcp 127.0.0.1:18451 -container "$CONTAINER" \
                >> "$_avdlog" 2>&1 < /dev/null &
        fi
        # 预编译采集器偶发只反复推送 sc.jar、却未真正拉起 scrcpy Server。
        # 2026-12-06：等待上限 15 秒 → 40 秒。ARM / 纯软件编码机器上 avd 要先推 sc.jar、
        # 再探测编码器，15 秒经常不够 —— 一旦超时就把 avd 杀掉、整场退回 screenrecord
        # （约 16fps、滑动不跟手），这正是「帧率不高」的来源之一。
        # 代价只是 scrcpy 确实起不来时首屏多等 25 秒，且只发生在启动时。
        _scrcpy_ready=0
        _un_rounds=0
        for _wait in $(seq 1 40); do
            # 【2026-12-19 修】adb 明确 unauthorized 时 scrcpy Server 不可能就绪。
            # 上面授权自愈没救回来（或 adbd 正在重启）时别硬等满 40 秒把首屏和 18445
            # 一起拖死：每 3 次连续确认 unauthorized 两次就提前走降级分支，让主服务先起来。
            if [ "$_wait" -ge 3 ] && [ $(( _wait % 3 )) -eq 0 ]; then
                _cidr="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$CONTAINER" 2>/dev/null):5555"
                _ast="$(timeout 5 adb devices 2>/dev/null | awk -v a="$_cidr" '$1==a{print $2}')"
                if [ "$_ast" = "unauthorized" ]; then
                    _un_rounds=$((_un_rounds+1))
                    if [ "$_un_rounds" -ge 2 ]; then
                        echo "[daemon $(date +%H:%M:%S)] adb 处于 unauthorized，跳过 scrcpy 等待，先起主服务（巡检/自愈后台继续修授权）" >> "$_avdlog"
                        break
                    fi
                else
                    _un_rounds=0
                fi
            fi
            # 2026-12-08：判据从「看到进程」扩到「进程在 或 @scrcpy 套接字在」。
            # AOSP 13 上 `ps -A -o ARGS` 偶发截断命令行，进程明明活着却匹配不到，
            # 于是 40 秒后被判失败、整场退回 screenrecord（滑动就只能走 1.3 秒一条的 input）。
            if { docker exec -u 0 "$CONTAINER" sh -c 'ps -A -o ARGS 2>/dev/null' 2>/dev/null; docker exec -u 0 "$CONTAINER" sh -c 'cat /proc/net/unix 2>/dev/null' 2>/dev/null; } | grep -Eq '[c]om\.genymobile\.scrcpy\.Server|@scrcpy$'; then
                _scrcpy_ready=1
                break
            fi
            sleep 1
        done
        if [ "$_scrcpy_ready" = "1" ]; then
            export FNCAST_SCRCPY_VIDEO=1
        else
            echo "[daemon $(date +%H:%M:%S)] scrcpy Server 未就绪，回退 screenrecord" >> "$_avdlog"
            pkill -f "$AVD" >/dev/null 2>&1 || true
            unset FNCAST_SCRCPY_VIDEO
            ### 2026-12-07：4.0.0 起彻底不再使用 fncastaudiod（预编译、硬编码 scrcpy 2.4，
            ### 与包内 5.1 的 jar/协议不一致，拉起必崩还会抢主会话）。回退到 screenrecord
            ### 时按 ScrcpyOverWebRTC v0.4.4 的口径「平滑降级为纯视频」：没有声音，但链路稳定。
            echo "[daemon $(date +%H:%M:%S)] 回退 screenrecord：仅视频，不启用旧版音频守护" >> "$_avdlog"
        fi
    else
        # 走 screenrecord：仅视频。旧版 audiod 已下线（见上），不再拉起。
        unset FNCAST_SCRCPY_VIDEO
    fi
    # ADB 授权和采集通道就绪后再启动 WebRTC 主服务。主服务过早启动会先进入
    # 无采集源状态，随后即使 avd 接上也可能保留旧帧并长期显示 0 fps。
    # 【2026-12-10 修】起之前先做端口哨兵，避免孤儿网关占着 $PORT 时无限重启。
    _adopted=0
    _proc=""
    _keep="$(cat "$PIDF" 2>/dev/null)"
    case "$_keep" in ''|*[!0-9]*) _keep="" ;; esac
    _holder="$(_port_holder)"
    if [ -n "$_holder" ] && [ "$_holder" != "$$" ] && _is_our_gw "$_holder" && _gw_healthy; then
        _proc="$_holder"
        _adopted=1
        echo "[daemon $(date +%H:%M:%S)] 端口 $PORT 已由本产品网关(pid=$_holder) 提供，接管复用（不重启）" >> "$_avdlog"
    elif [ -n "$_holder" ] && [ "$_holder" != "$$" ] && _is_our_gw "$_holder"; then
        echo "[daemon $(date +%H:%M:%S)] 网关 pid=$_holder 占着 $PORT 但不响应 /health，终止后重起" >> "$_avdlog"
        kill -TERM "$_holder" 2>/dev/null
        for _w in 1 2 3 4 5; do kill -0 "$_holder" 2>/dev/null || break; sleep 0.4; done
        kill -9 "$_holder" 2>/dev/null
    fi
    # 顺手清掉其它不在 PIDF 里的本产品网关孤儿（多份孤儿会互相抢端口）
    for _p in $(pgrep -f "$BIN" 2>/dev/null); do
        [ -n "$_proc" ] && [ "$_p" = "$_proc" ] && continue
        [ "$_p" = "$_keep" ] && continue
        _is_our_gw "$_p" || continue
        echo "[daemon $(date +%H:%M:%S)] 清理孤儿网关 pid=$_p" >> "$_avdlog"
        kill -TERM "$_p" 2>/dev/null || true
    done
    if [ -z "$_proc" ]; then
        env FNCAST_ADDR="${BIND_HOST:-0.0.0.0}:$PORT" FNCAST_TLS_ADDR="${HTTPS_ADDR:-0.0.0.0:18446}" FNCAST_WT_ADDR="${HTTPS_ADDR:-0.0.0.0:18446}" FNCAST_VAR="$VAR_DIR" FNCAST_CONTAINER="$CONTAINER" \
            "$BIN" >> "$LOG" 2>&1 &
        _proc=$!
    fi
    if ! echo "$_proc" > "$PIDF" 2>/dev/null; then
        rm -f "$PIDF" 2>/dev/null
        echo "$_proc" > "$PIDF" 2>/dev/null \
            || echo "[daemon $(date +%H:%M:%S)] 警告：$PIDF 不可写（目录被 root 持有？），pid 只能靠 pgrep 兜底" >> "$_avdlog"
    fi
    _term=0
    _tick=0
    _anim_done=0
    trap '_term=1; kill -TERM "$_proc" 2>/dev/null' TERM INT
    while :; do
        kill -0 "$_proc" 2>/dev/null || break
        sleep 1
        _tick=$((_tick+1))
        [ "$_tick" -ge 30 ] && { _tick=0; _adb_keys_selfheal;
            if [ "$_anim_done" = "0" ]; then
                if export ANDROID_ADB_SERVER_PORT="$ANDROID_ADB_SERVER_PORT" ADB_VENDOR_KEYS="$ADB_VENDOR_KEYS" HOME="${HOME:-/home/docker-yunxia}"; timeout 8 adb shell getprop sys.boot_completed 2>/dev/null | grep -q 1; then
                    # 【2026-11-28 修】保持常亮：AOSP 息屏后 scrcpy 不再出帧，
                    # 面板表现就是「已连接 + fps 0 + 全黑」，必须唤醒并关掉自动息屏。
                    # 2026-12-09：AOSP 14 的 svc / settings 也是 app_process 起的，
                    # 缺 BOOTCLASSPATH / DEX2OATBOOTCLASSPATH 会被 ART 直接 SIGABRT
                    #（容器 crash 日志实测每轮「Svc power stayon true」都 abort），
                    # 结果常亮和息屏超时都没设上 —— 屏幕一黑就是「有帧率、划不动」。
                    if [ -z "${_APP_BP:-}" ]; then
                        ### 2026-12-17：容器内不再跑 grep（Android 15 toybox grep 遇到长行会 SIGSEGV），
                        ### 改为取回 zygote environ 后在宿主侧筛选。
                        _APP_BP=$(docker exec -u 0 "$CONTAINER" sh -c 'p=$(pidof zygote64); [ -n "$p" ] || p=$(pidof zygote); [ -n "$p" ] && strings /proc/$p/environ 2>/dev/null' 2>/dev/null | tr -d '\r' | grep '^BOOTCLASSPATH=' | head -n1 | cut -d= -f2-)
                        _APP_DP=$(docker exec -u 0 "$CONTAINER" sh -c 'p=$(pidof zygote64); [ -n "$p" ] || p=$(pidof zygote); [ -n "$p" ] && strings /proc/$p/environ 2>/dev/null' 2>/dev/null | tr -d '\r' | grep '^DEX2OATBOOTCLASSPATH=' | head -n1 | cut -d= -f2-)
                    fi
                    timeout 8 adb shell input keyevent 224 >/dev/null 2>&1
                    timeout 8 adb shell "BOOTCLASSPATH=$_APP_BP DEX2OATBOOTCLASSPATH=$_APP_DP svc power stayon true" >/dev/null 2>&1
                    timeout 8 adb shell "BOOTCLASSPATH=$_APP_BP DEX2OATBOOTCLASSPATH=$_APP_DP settings put system screen_off_timeout 2147483647" >/dev/null 2>&1
                    # Restore scales set to zero by the previous package once.
                    if [ ! -f "$VAR_DIR/animation_restored_v1" ]; then
                        _restore_ok=1
                        for _scale in window_animation_scale transition_animation_scale animator_duration_scale; do
                            if _value="$(timeout 8 adb shell "BOOTCLASSPATH=$_APP_BP DEX2OATBOOTCLASSPATH=$_APP_DP settings get global $_scale" 2>/dev/null | tr -d "\r")"; then
                                case "$_value" in
                                    0|0.0) timeout 8 adb shell "BOOTCLASSPATH=$_APP_BP DEX2OATBOOTCLASSPATH=$_APP_DP settings put global $_scale 1.0" >/dev/null 2>&1 || _restore_ok=0 ;;
                                    "") _restore_ok=0 ;;
                                esac
                            else
                                _restore_ok=0
                            fi
                        done
                        if [ "$_restore_ok" = "1" ]; then
                            : > "$VAR_DIR/animation_restored_v1"
                        else
                            continue
                        fi
                    fi
                    _anim_done=1
                fi
            fi
        }
    done
    # 接管来的网关不是本 shell 的子进程，wait 会立刻返回 nosuchchild，
    # 于是 __run 秒退、boot_guard 再拉起、又去抢端口 —— 这正是「920 次」的形态。
    # 接管时改成轮询存活，语义与 wait 一致（进程结束才继续收尾）。
    if [ "$_adopted" = "1" ]; then
        # 不能用 kill -0：接管的网关可能由别的用户（root）持有，降权后的本进程
        # 对它 kill -0 会 EPERM，条件立刻为假 → __run 秒退 → 又被 respawn。
        # /proc/<pid> 只要求可读，任何用户都能判定存活。
        while [ -d "/proc/$_proc" ]; do sleep 2; done
        # 接管的网关退出后要就地重起（此时端口已空，do_run 会拉起一个属于本用户、
        # 重启/停止都管得动的网关），不能按正常停止 exit 0 让 boot_guard 空等 60 秒。
        _rc=1
    else
        wait "$_proc" 2>/dev/null
        _rc=$?
    fi
    rm -f "$PIDF" 2>/dev/null
    [ "$_term" = "1" ] && _rc=143
    case "$_rc" in ''|*[!0-9]*) _rc=1 ;; esac
    write_state 0 "$_st" "$(date +%s)" "$_rc"
}

case "${1:-start}" in
    __heal)
        # 独立 adb 授权巡检（2026-12-08）。与守护进程解耦：守护挂了它继续跑。
        HLOCK="$VAR_DIR/fncast_heal.lock"
        if ! mkdir "$HLOCK" 2>/dev/null; then
            _h="$(cat "$HLOCK/pid" 2>/dev/null)"
            if [ -n "$_h" ] && kill -0 "$_h" 2>/dev/null; then exit 0; fi
            rm -rf "$HLOCK" 2>/dev/null; mkdir "$HLOCK" 2>/dev/null || exit 0
        fi
        echo $$ > "$HLOCK/pid" 2>/dev/null
        trap 'rm -rf "$HLOCK"' EXIT
        export FNCAST_ADB_PORT="${FNCAST_ADB_PORT:-5038}"
        export ANDROID_ADB_SERVER_PORT="$FNCAST_ADB_PORT"
        export ADB_VENDOR_KEYS="${ADB_VENDOR_KEYS:-$VAR_DIR/fncast_adbkey}"
        _port_bad=0
        _port_fix_at=0
        while :; do
            sleep 15
            command -v adb >/dev/null 2>&1 || continue
            # 旧包遗留的 adb server 可能已无响应：用带超时的探测发现并重建，避免巡检卡死。
            if ! _adb_to 5 devices >/dev/null 2>&1; then
                _adb_kill_dedicated_server
                _adb_to 10 start-server >/dev/null 2>&1
            fi
            # 【2026-12-19】server 启动早于当前密钥文件（内存里是旧钥）就换掉，与 do_run 同一判据。
            if _adb_server_stale; then
                _adb_kill_dedicated_server
                _adb_to 12 start-server >/dev/null 2>&1 || true
                echo "[$(date '+%F %T')] 5038 上的 adb server 早于密钥文件，已按新钥重建" >>"$LOG" 2>/dev/null
            fi
            # 【2026-12-13】adbd 死了先拉起来，否则下面全是空转。
            _adbd_ensure || true
            [ -f "$ADB_VENDOR_KEYS.pub" ] || continue
            _k="$(head -c 80 "$ADB_VENDOR_KEYS.pub" 2>/dev/null)"
            [ -n "$_k" ] || continue
            _c="$(docker exec "$CONTAINER" head -c 80 /data/misc/adb/adb_keys 2>/dev/null)"
            if [ "$_k" != "$_c" ]; then
                cat "$ADB_VENDOR_KEYS.pub" \
                    | docker exec -i -u 0 "$CONTAINER" sh -c 'cat > /data/misc/adb/adb_keys; chown system:shell /data/misc/adb/adb_keys 2>/dev/null; chmod 640 /data/misc/adb/adb_keys; setprop ctl.restart adbd' >/dev/null 2>&1
                echo "[$(date '+%F %T')] adb_keys 已自愈（巡检）" >>"$LOG" 2>/dev/null
            fi
            _ip="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$CONTAINER" 2>/dev/null)"
            [ -n "$_ip" ] || continue
            if [ "$(_adb_to 6 -s "$_ip:5555" get-state 2>/dev/null)" != device ]; then
                # 【2026-12-19 修】与 do_run 同一根因：更新/重装后密钥换了，但 5038 上的
                # 旧 adb server 内存里还是旧钥 → 设备永远 unauthorized，怎么 connect 都没用。
                # 只在 adb devices 明确报 unauthorized 时才掐掉 server 重建（逼它重读新钥）；
                # 其它瞬时状态（offline/超时）不动 server，避免打断正在跑的 scrcpy 流。
                _st_h="$(timeout 6 adb devices 2>/dev/null | awk -v a="$_ip:5555" '$1==a{print $2}')"
                case "$_st_h" in
                    unauthorized)
                        _adb_kill_dedicated_server
                        _adb_to 12 start-server >/dev/null 2>&1 || true ;;
                esac
                _adb_to 6 connect "$_ip:5555" >/dev/null 2>&1 || true
                if [ "$(_adb_to 6 -s "$_ip:5555" get-state 2>/dev/null)" = device ]; then
                    echo "[$(date '+%F %T')] adb 已恢复 device $_ip:5555（原状态 ${_st_h:-未知}）" >>"$LOG" 2>/dev/null
                fi
            fi
            # 【2026-12-13】adb 通了才谈得上采集：avd 掉了就补拉回来（否则永远 3 fps）。
            [ "$(_adb_to 6 -s "$_ip:5555" get-state 2>/dev/null)" = device ] && _avd_ensure
            # 【2026-12-18】画面服务自愈：端口没人应答就自己补，不再干等用户点页面。
            # 群友现场：容器 Up、boot 完成，18445 一直 refused，页面红着脸「画面服务未响应」。
            # 判定口径：连续 3 轮（≈45 秒）探活失败 + 容器 boot 完成 → 先 start，
            # 8 秒后仍不通再整组 restart；同一动作 3 分钟内不重复，避免重启风暴。
            if _gw_healthy; then
                _port_bad=0
            elif _boot_ok; then
                _port_bad=$((_port_bad+1))
                if [ "$_port_bad" -ge 3 ]; then
                    _pnow="$(date +%s)"
                    case "$_port_fix_at" in ''|*[!0-9]*) _port_fix_at=0 ;; esac
                    if [ $(( _pnow - _port_fix_at )) -ge 180 ]; then
                        _port_fix_at="$_pnow"
                        echo "[$(date '+%F %T')] 投屏端口 $PORT 连续 $_port_bad 轮无应答 → 拉起投屏守护" >>"$LOG" 2>/dev/null
                        bash "$0" start >>"$LOG" 2>&1
                        sleep 8
                        if ! _gw_healthy; then
                            # 【2026-12-19 修】do_run 启动阶段要先做 adb 授权自愈、硬件编码探测、
                            # scrcpy 就绪等待（最长约 90 秒），这期间 18445 必然没人监听。
                            # 以前 8 秒不通就 restart，会把刚拉起的守护连同启动过程一起掐断，
                            # 下一轮再拉起再被掐断 → 永远停在「投屏服务正在启动 / 无响应」。
                            # 守护还在初始化（<120 秒）就只等不重启。
                            _rpid="$(cat "$VAR_DIR/fncast_daemon.lock/pid" 2>/dev/null)"
                            _re=""
                            case "$_rpid" in ''|*[!0-9]*) ;; *) _re="$(ps -o etimes= -p "$_rpid" 2>/dev/null | tr -d ' ')";; esac
                            case "$_re" in ''|*[!0-9]*) _re="" ;; esac
                            if [ -n "$_re" ] && [ "$_re" -lt 120 ]; then
                                echo "[$(date '+%F %T')] 投屏守护刚启动 ${_re}s（初始化中），本轮不重启" >>"$LOG" 2>/dev/null
                            else
                                echo "[$(date '+%F %T')] 仍未恢复 → 重启投屏守护" >>"$LOG" 2>/dev/null
                                bash "$0" restart >>"$LOG" 2>&1
                            fi
                        fi
                    fi
                    _port_bad=0
                fi
            else
                # 容器还没 boot 完成属于正常启动过程，不计数、不动手
                _port_bad=0
            fi
        done ;;
    __run)
        # 2026-12-07：单实例用「mkdir 原子锁 + pid 存活校验」。
        # 不用 flock（SSH/su 会话退出会留下幽灵锁，把服务永久挡在门外），
        # 也不用 pgrep -f（`su -c "... bash ... __run"` 这类包装进程会被误算成另一个实例，
        # 实测导致「已有 1 个 → 自己退出」）。
        # 锁目录里存 pid：进程不在了就判定为残留，直接清掉重来。
        LOCK="$VAR_DIR/fncast_daemon.lock"
        if ! mkdir "$LOCK" 2>/dev/null; then
            _old="$(cat "$LOCK/pid" 2>/dev/null)"
            if [ -n "$_old" ] && kill -0 "$_old" 2>/dev/null; then
                echo "[$(date '+%F %T')] 已有守护实例（pid $_old），本实例退出" >>"$LOG" 2>/dev/null
                exit 0
            fi
            rm -rf "$LOCK" 2>/dev/null
            mkdir "$LOCK" 2>/dev/null || exit 0
        fi
        echo $$ > "$LOCK/pid" 2>/dev/null
        trap 'rm -rf "$LOCK"' EXIT
        # 2026-12-07：容器重启/重建后 adbd 有几十秒不可用，而 _adb_keys_selfheal 只定义在
        # do_run 内部、启动时跑一次；错过那个窗口就永久 unauthorized。现场表现是
        # 「状态已连接、帧率 0、黑屏」——22:03 用户截到的黑屏就是 adb 认证失败后
        # scrcpy 反复 Aborted。这里在 __run 里做独立巡检，不依赖 do_run 的内部状态。
        # 2026-12-08：巡检改成 **独立常驻进程**（__heal 子命令，setsid 脱离本会话）。
        # 以前它只是 __run 的子 shell：守护进程自己挂掉（OOM、被误杀、升级替换）时
        # 巡检一起消失，只能等 boot_guard 的 60 秒兜底 —— 那段时间里容器若正好重启，
        # adb 授权就没人补，用户看到的就是「已连接、帧率 0、黑屏」。
        # 现在巡检与守护解耦：守护死了它继续补授权；守护被 boot_guard 拉回来后
        # 新实例看到旧巡检还活着（锁里 pid 有效）就直接复用，不会起第二份。
        setsid nohup bash "$0" __heal >>"$LOG" 2>&1 < /dev/null &
        trap 'rm -rf "$LOCK"' EXIT
        # 2026-12-07：主服务异常退出时由本进程就地重启（不再 exec 自身、不另起进程），
        # 实测原来要等 boot_guard 的 60 秒检查，用户这段时间打开就是
        # 「dial tcp 127.0.0.1:18445: connection refused」。
        # 连续崩溃退避到 30 秒一次；正常停止（0/143）直接退出。
        _fails=0
        while :; do
            do_run
            _rc_last="$(state_get exit)"
            case "$_rc_last" in 0|143) exit 0 ;; esac
            _fails=$((_fails+1))
            if [ "$_fails" -le 5 ]; then _delay=2; else _delay=30; fi
            echo "[$(date '+%F %T')] fncast 异常退出 rc=$_rc_last（第 $_fails 次），${_delay} 秒后自动重启" >>"$LOG" 2>/dev/null
            sleep "$_delay"
        done ;;
    start|restart)
        if [ "$1" = "restart" ]; then
            do_stop; sleep 1
            # 【2026-12-10 修】restart 以前只停网关、不停守护进程。
            # 下面的新 __run 起来后撞上旧守护的 mkdir 锁 → 判定「已有守护实例」直接退出，
            # 而网关刚被 do_stop 停掉、没人再拉 → 用户点「重启」得到的是「停机」，
            # 页面直接 connection refused，必须手工 start 才能回来（本机踩过两次）。
            # restart 的语义是重启，所以这里把旧守护连同巡检一起收掉并清锁，
            # 后面统一由新的 __run 接管拉起。
            for _p in $(pgrep -f "^bash $0 __run" 2>/dev/null) $(pgrep -f "^bash $0 __heal" 2>/dev/null); do
                [ "$_p" = "$$" ] && continue
                kill -TERM "$_p" 2>/dev/null
            done
            sleep 2
            rm -rf "$VAR_DIR/fncast_daemon.lock" 2>/dev/null
            echo "[$(date '+%F %T')] restart：已停旧守护并清锁" >>"$LOG" 2>/dev/null
        else
            # 已在运行（含 pid 文件丢失、按进程名识别到的情况）就直接返回，
            # 绝不再起第二份：重复启动会打断 scrcpy，导致每分钟断流。
            if svc_alive; then
                # 失败的重复启动可能把共享状态覆盖成 running=0；进程仍存活时
                # 必须同步纠正，否则 boot_guard 会一直误判并反复重启服务。
                _alive_started="$(state_get started)"
                case "$_alive_started" in ''|*[!0-9]*) _alive_started="$(date +%s)" ;; esac
                write_state 1 "$_alive_started" 0 0
                exit 0
            fi
        fi
        [ -x "$BIN" ] || { echo "[$(date '+%F %T')] 投屏二进制缺失：$BIN" >>"$LOG" 2>/dev/null; exit 0; }
        setsid nohup bash "$0" __run >>"$LOG" 2>&1 < /dev/null &
        echo "[$(date '+%F %T')] fncast $1 (port=$PORT bin=$BIN)" >>"$LOG" 2>/dev/null
        exit 0 ;;
    stop)
        do_stop
        write_state 0 "$(state_get started)" "$(date +%s)" 143
        exit 0 ;;
    status)
        if svc_alive; then echo "running pid=$(cat "$PIDF")"; else echo "stopped"; fi
        _hp="$(cat "$VAR_DIR/fncast_heal.lock/pid" 2>/dev/null)"
        if [ -n "$_hp" ] && kill -0 "$_hp" 2>/dev/null; then echo "healer running pid=$_hp"; else echo "healer stopped"; fi
        exit 0 ;;
    *) exit 0 ;;
esac
