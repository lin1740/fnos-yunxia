#!/bin/bash
### runtime_profile.sh — 按安装向导选择的级别，调整 redroid 容器的权限约束
###
### 三档（安装时由向导 wizard_profile_level 选择，落盘到 ${VAR_DIR}/profile-level，之后升级/启用沿用）：
###   minimal（默认）：保留自定义 seccomp denylist —— 容器内禁止加载/卸载内核模块、
###                   kexec、reboot、开关 swap、改系统时间、iopl/ioperm、acct。
###                  AOSP 本身的运行不受影响（开机、投屏、音频、ADB、装应用均正常）。
###   full           ：解除上述限制（seccomp=unconfined），容器内可执行这些高危操作。
###                   仅建议在受控环境、明确知道自己要做什么时选择。
###   none           ：功能全开，但关闭用户可达的 调试入口（无 su、adb 不能提权、
###                   ADB 只绑 127.0.0.1），并强制复核；seccomp 沿用 minimal 表。
###
### 用法：bash runtime_profile.sh [compose 路径]
### 幂等：重复执行只保证 compose 与 profile-level 一致，不改其他任何配置。
set +e
export PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin

APP_DIR="${TRIM_APPDEST:-/var/apps/yunxia/target}"
VAR_DIR="${TRIM_PKGVAR:-/var/apps/yunxia/var}"
COMPOSE="${1:-}"
[ -z "$COMPOSE" ] && COMPOSE="${APP_DIR}/docker/docker-compose.yaml"

LEVEL_FILE="${VAR_DIR}/profile-level"
LEVEL=$(cat "$LEVEL_FILE" 2>/dev/null | tr -d '\r\n ')
case "$LEVEL" in
    full|minimal|none) ;;
    *) LEVEL=minimal ;;   # 未选择/旧版本升级：默认 minimal
esac

[ -f "$COMPOSE" ] || { echo "runtime_profile: compose 不存在：$COMPOSE"; exit 0; }

# 已安装版本也移除容器伪终端，避免只更新模板而旧容器配置仍保留 TTY。
sed -i -E 's/^([[:space:]]*)tty:[[:space:]].*$/\1tty: false/; s/^([[:space:]]*)stdin_open:[[:space:]].*$/\1stdin_open: false/' "$COMPOSE"

### 3.9.9：启动前先让局域网直连自愈 —— 容器若挂着已不可用的 macvlan 网络，
### 启用/升级时会在 attach 阶段直接失败（operation not supported），整个应用起不来。
if [ -f "${APP_DIR}/scripts/lan_bridge.sh" ]; then
    TRIM_PKGVAR="$VAR_DIR" bash "${APP_DIR}/scripts/lan_bridge.sh" precheck >/dev/null 2>&1 || true
fi

SECCOMP_JSON="${APP_DIR}/docker/yunxia-redroid-seccomp.json"

### 3.9.9：受限档 = 功能全开 + 关闭用户可达的 调试入口。
###   说明：4.1.5 起容器不再使用 privileged，而是按 AOSP 需要声明最小能力集，
###   本档的含义是「应用侧不提供调试级权限」（无 su、ADB 只绑本机等）：
###     · 容器内不留 su（由 harden_system.sh 强制成 user/release-keys/非 debuggable）
###     · adbd 不以系统身份运行，`adb 调试提权` 被系统拒绝（ro.debuggable=0）
###     · ADB 转发只允许绑 127.0.0.1，不开放到局域网（本档不允许改成 0.0.0.0）
###     · 容器内高危系统调用继续按 denylist 拒绝（与 minimal 同表）
###   运行期由 scripts/runtime_guard.sh 幂等复核，结果写 runtime_guard.status。
###   与 minimal 的实际差别：ADB 是否允许对外开放 + 是否强制复核 调试入口。
if [ "$LEVEL" = "none" ]; then
    echo "on" > "${VAR_DIR}/guard-on" 2>/dev/null || true
    _pc="${VAR_DIR}/ports.conf"
    if [ -f "$_pc" ] && [ -w "$_pc" ]; then
        if grep -q '^ADB_BIND=' "$_pc" 2>/dev/null; then
            sed -i 's/^ADB_BIND=.*/ADB_BIND=127.0.0.1/' "$_pc" 2>/dev/null || true
        else
            echo 'ADB_BIND=127.0.0.1' >> "$_pc" 2>/dev/null || true
        fi
    fi
    echo "runtime_profile: 受限档 → ADB 锁定为本机、调试入口由 runtime_guard.sh 复核"
else
    ### 从受限档改到其它档（重装/手动改档）：解除锁定标记
    rm -f "${VAR_DIR}/guard-on" 2>/dev/null || true
fi

_SECCOMP_LEVEL="$LEVEL"
[ "$LEVEL" = "none" ] && _SECCOMP_LEVEL=minimal
python3 - "$COMPOSE" "$_SECCOMP_LEVEL" "$SECCOMP_JSON" <<'PY'
import sys, re
compose, level, seccomp_json = sys.argv[1], sys.argv[2], sys.argv[3]
try:
    s = open(compose, encoding='utf-8').read()
except Exception:
    sys.exit(0)

want_full = (level == 'full')

# 只在 redroid 服务的 security_opt 段内替换 seccomp 行
def fix(text):
    lines = text.split('\n')
    out, in_secopt, svc = [], False, None
    changed = False
    for ln in lines:
        m = re.match(r'^(\s{2})([A-Za-z0-9_\-]+):\s*$', ln)
        if m:
            svc = m.group(2)
        if re.match(r'^\s*security_opt:\s*$', ln):
            in_secopt = True
            out.append(ln)
            continue
        if in_secopt:
            m2 = re.match(r'^(\s*)- (.+)$', ln)
            if m2 and svc == 'redroid':
                item = m2.group(2).strip()
                if item.startswith('seccomp='):
                    newitem = 'seccomp=unconfined' if want_full else ('seccomp=' + seccomp_json)
                    if item != newitem:
                        out.append('%s- %s' % (m2.group(1), newitem)); changed = True
                    else:
                        out.append(ln)
                    continue
                out.append(ln)
                continue
            else:
                in_secopt = False
        out.append(ln)
    return '\n'.join(out), changed

new, changed = fix(s)
if changed:
    open(compose, 'w', encoding='utf-8', newline='').write(new)
    print('runtime_profile: 已按 %s 调整 seccomp 约束' % level)
else:
    print('runtime_profile: 当前已是 %s 对应配置，无需改动' % level)
PY

### 4.1.5 审核整改：移除 privileged 特权模式，按 AOSP 实际需要显式声明最小能力集。
### 旧版本 compose 可能残留特权字段；升级/启用时在这里统一归一化，保证不残留特权启动。
python3 - "$COMPOSE" "$SECCOMP_JSON" <<'PYEOF_AE'
import os, re, sys
compose, seccomp_json = sys.argv[1], sys.argv[2]
try:
    s = open(compose, encoding='utf-8').read()
except Exception:
    sys.exit(0)
lines = s.split('\n')

# binderfs 主设备号（内核动态分配，常见 243；按宿主 /proc/devices 校准）
major = '243'
try:
    for ln in open('/proc/devices', encoding='utf-8', errors='replace'):
        m = re.match(r'^\s*(\d+)\s+binder\s*$', ln)
        if m:
            major = m.group(1)
            break
except Exception:
    pass

caps = [
    'DAC_READ_SEARCH', 'NET_BROADCAST', 'NET_ADMIN', 'IPC_LOCK',
    'SYS_MODULE', 'SYS_RAWIO', 'SYS_PTRACE', 'SYS_PACCT', 'SYS_ADMIN',
    'SYS_BOOT', 'SYS_NICE', 'SYS_RESOURCE', 'SYS_TIME', 'SYS_TTY_CONFIG',
    'AUDIT_CONTROL', 'BLOCK_SUSPEND', 'WAKE_ALARM',
]

def key_index(key):
    pat = re.compile(r'^ {4}%s:\s*$' % re.escape(key))
    for i, ln in enumerate(lines):
        if pat.match(ln):
            return i
    return -1

def section_end(start):
    i = start + 1
    while i < len(lines):
        ln = lines[i]
        if ln.strip() == '' or re.match(r'^\s{6,}\S', ln) or re.match(r'^\s{6,}#', ln):
            i += 1
            continue
        break
    return i

def insert_block_before(block, anchors):
    for a in anchors:
        ai = key_index(a)
        if ai >= 0:
            lines[ai:ai] = block
            return True
    return False

# 1) 删除所有 privileged 行（含旧模板占位符、历史写入的 true）
lines = [ln for ln in lines if not re.match(r'^\s*privileged\s*:', ln)]
# 2) 不再直通宿主 /dev/binder，统一由容器内自建 binderfs
lines = [ln for ln in lines if not re.match(r'^\s*-\s*/dev/binder\s*$', ln)]

# 3) cap_add：缺失则插入；已存在则补齐缺项
idx = key_index('cap_add')
if idx < 0:
    block = ['    cap_add:'] + ['      - %s' % c for c in caps]
    insert_block_before(block, ('security_opt', 'devices', 'container_name'))
else:
    end = section_end(idx)
    exist = []
    last = idx
    for j in range(idx + 1, end):
        if re.match(r'^\s*-\s*', lines[j]):
            last = j
            exist.append(re.sub(r'^\s*-\s*', '', lines[j]).strip().strip('"\''))
    add = ['      - %s' % c for c in caps if c not in exist]
    if add:
        lines[last + 1:last + 1] = add

# 4) device_cgroup_rules：按宿主 binder 主设备号放行 binderfs 动态次设备号
rule = '      - "c %s:* rwm"' % major
idx = key_index('device_cgroup_rules')
if idx < 0:
    insert_block_before(['    device_cgroup_rules:', rule],
                        ('security_opt', 'devices', 'cap_add', 'container_name'))
else:
    end = section_end(idx)
    found = False
    for j in range(idx + 1, end):
        if re.match(r'^\s*-\s*["\']?c \d+:\*\s+rwm', lines[j]):
            lines[j] = rule
            found = True
    if not found:
        lines[idx + 1:idx + 1] = [rule]

# 5) security_opt：补齐非特权运行所需的约束参数
idx = key_index('security_opt')
need = ['apparmor=unconfined', 'systempaths=unconfined', 'label=disable']
if idx >= 0:
    end = section_end(idx)
    existing = 0
    last = idx
    seen = set()
    for j in range(idx + 1, end):
        if re.match(r'^\s*-\s*', lines[j]):
            last = j
            seen.add(re.sub(r'^\s*-\s*', '', lines[j]).strip().strip('"\''))
    add = ['      - %s' % x for x in need if x not in seen]
    if add:
        lines[last + 1:last + 1] = add
else:
    insert_block_before(['    security_opt:'] + ['      - %s' % x for x in need],
                        ('devices', 'stop_grace_period', 'container_name'))

out = '\n'.join(lines)
changed = (out != s)
if changed:
    open(compose, 'w', encoding='utf-8', newline='').write(out)
    print('runtime_profile: 已移除 privileged，写入最小能力集/设备规则/安全约束')

# .env 清理历史 AE_PRIVILEGED 残留项，避免旧配置误导
try:
    envp = os.path.join(os.path.dirname(compose), '.env')
    if os.path.exists(envp):
        old = open(envp, encoding='utf-8', errors='replace').read()
        new = '\n'.join([ln for ln in old.split('\n') if not ln.strip().startswith('AE_PRIVILEGED=')])
        if new != old:
            open(envp, 'w', encoding='utf-8', newline='').write(new)
            print('runtime_profile: 已清理 .env 中历史 AE_PRIVILEGED')
except Exception:
    pass
PYEOF_AE

### 2026-12-15：.env 是安装期以 root 身份写出来的（默认 600 root:root），
### 而 boot_guard / 面板都以包用户跑 compose —— 读不到这个文件，
### 每次 up 都报 "open .../docker/.env: permission denied"，容器永远建不起来。
### 全新安装实测踩到：装完面板能开，但容器不存在、没有任何画面。
if [ -f "$(dirname "$COMPOSE")/.env" ]; then
    chown "${TRIM_RUN_USERNAME:-docker-yunxia}" "$(dirname "$COMPOSE")/.env" 2>/dev/null || true
    chmod 640 "$(dirname "$COMPOSE")/.env" 2>/dev/null || true
fi

### 从受限档改回其它档时，安装后的 compose 已没有 AOSP 服务 —— 需要重新安装本应用
### （安装流程会重新铺设 compose），这里明确提示，不做半吊子修补。
if ! grep -qE '^  redroid:\s*$' "$COMPOSE" 2>/dev/null; then
    echo "runtime_profile: 当前 compose 不含 AOSP 服务（此前选过受限档），请重新安装本应用后再选其它级别" >&2
fi

### 结果核对（写入状态文件，供面板/排障查看）
if [ "$LEVEL" = "none" ]; then
    APPLIED="none"
elif grep -qE '^\s*- seccomp=unconfined' "$COMPOSE" 2>/dev/null; then
    APPLIED=full
else
    APPLIED=minimal
fi
{
    echo "LEVEL=${LEVEL}"
    echo "APPLIED=${APPLIED}"
    echo "SEccomp_expect=$([ "$APPLIED" = full ] && echo unconfined || basename "$SECCOMP_JSON")"
    echo "UPDATED=$(date '+%F %T')"
} > "${VAR_DIR}/profile-level.status" 2>/dev/null || true
echo "runtime_profile: level=${LEVEL} applied=${APPLIED}"
exit 0
