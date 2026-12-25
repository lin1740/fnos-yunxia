# YunXia (云匣) — redroid container casting

[中文](README.md) | **English**

![version](https://img.shields.io/badge/version-v4.2.0-blue) ![arch](https://img.shields.io/badge/arch-x86__64%20%7C%20arm64-orange) ![image](https://img.shields.io/badge/image-~2GB-green) ![stars](https://img.shields.io/github/stars/lin1740/fnos-yunxia) ![last-commit](https://img.shields.io/github/last-commit/lin1740/fnos-yunxia) ![license](https://img.shields.io/github/license/lin1740/fnos-yunxia)

📚 **User Manual & FAQ**: See sections below

Run an AOSP 11-16 container on fnOS with one click (AOSP 12 by default, your choice is preserved on upgrade), remote control via browser, supporting three casting channels — WebSocket (default), WebTransport and WebRTC (H.264/H.265) — plus ADB connection, APK installation, file management, and more.

Based on an redroid container (redroid) + host-side fncast casting service, adapted for the fnOS unified gateway; no third-party casting image or licensed component is required.

> **Rename notice**: On December 12, 2026, **Android Emulator (China Edition)** was renamed to **YunXia**; on December 20, 2026, the repository was renamed to **fnos-yunxia**. You are in the right place — the app itself has not changed, only its name. Please remember the new name **YunXia** and the new repository name **fnos-yunxia**.

> **Where decoding happens and what affects smoothness**: casting video is **not decoded on the NAS**; it is decoded in the browser or app on the device you are using to access YunXia, using **that client device's GPU (hardware decoding) capability**. NAS load and client load are separate: the NAS renders AOSP, captures and encodes the screen, while the client receives and decodes it. Actual smoothness depends on the client device's GPU/CPU, the browser or app decoder, network bandwidth and latency between client and NAS, and the NAS capture/encoding capability. It cannot be judged from the NAS specs alone, and smooth playback on every device is not guaranteed.

<img width="1098" height="680" alt="局部截取_20261220_190601" src="https://github.com/user-attachments/assets/ad853b9f-3ce9-40bb-ace0-e9b7b5483513" />

---

## Table of Contents

- [Features](#features)
- [Installation Requirements](#installation-requirements)
- [Port Reference](#port-reference)
- [Installation Methods](#installation-methods)
- [GMS Service](#gms-service)
- [Access Methods](#access-methods)
- [LAN Direct Access & OVS](#lan-direct-access--ovs)
- [Login Account](#login-account)
- [Quick Start (Panel Guide)](#quick-start-panel-guide)
- [ADB Connection](#adb-connection)
- [APK Installation](#apk-installation)
- [Performance Optimization](#performance-optimization)
- [App Compatibility (honest tiers)](#app-compatibility-honest-tiers)
- [Hardware Passthrough & Acceleration](#hardware-passthrough--acceleration)
- [Serial Console (Developer Debugging)](#serial-console-developer-debugging)
- [Container Architecture](#container-architecture)
- [Tech Stack & Translation Layers](#tech-stack--translation-layers)
- [Root Self-Check (reviewer's view)](#root-self-check-reviewers-view)
- [Container Privilege Level (chosen in the install wizard)](#container-privilege-level-chosen-in-the-install-wizard)
- [Audit Compliance Notes](#audit-compliance-notes)
- [FAQ](#faq)
- [Known Limitations](#known-limitations)
- [Feedback Links & Channels](#feedback-links--channels)
- [Support the Publisher & Contributors](#support-the-publisher--contributors)
- [Open Source License & Disclaimer](#open-source-license--disclaimer)
- [Acknowledgements & Links](#acknowledgements--links)

---



## Features

**System & performance**
- AOSP 11-16 selectable in the install wizard (AOSP 12 by default, preserved on upgrade); the redroid image is matched to the NAS architecture (amd64/arm64)
- x86_64 ships Google libndk_translation (64-bit ARM); 32-bit ARM apps can fetch the translation bridge on demand with `scripts/fetch_nb32.sh`; automatic translation fallback switches only when the same crash report confirms a translation fault, and keeps the existing 32-bit ARM support when the backup layer is unavailable
- Native portrait 576x1280; the frame rate shown is the **actual picture fps** (the top-right Cast value matches "Devices & Features -> actual fps"); "Target fps" is only the capture target; adaptive stepping lowers bitrate/fps only, never resolution
- GPU passthrough is capability-based (Intel/AMD/ARM with complete drivers; virtual GPU or no GPU falls back to software rendering); if an app keeps crashing on Vulkan/OpenGL/EGL under GPU passthrough, it automatically falls back to software rendering and records diagnostics; manual software rendering persists across restart and upgrade
- Startup optimization: readiness check <=30s, dex precompile, dynamic CPU governor
- VAAPI HW codec auto-detection (enabled only when supported, software fallback otherwise; old AMD Kaveri VCE is an exception, see Known Limitations)
- Memory/background optimization (no global background ban, mainstream apps run normally)

**Access & control**
- Browser-based remote control (no client): WebSocket, WebTransport and WebRTC channels (H.264/H.265); "More -> Casting channel" cycles **WebSocket -> WebTransport -> WebRTC**; desktop/secure contexts start on WebSocket, while mobile or browsers without WebCodecs start on WebRTC; video prefers the low-latency scrcpy channel with screenrecord fallback, and an unavailable protocol is skipped or falls back automatically
- **Decoding happens on the client**: the browser or app uses the accessing device's GPU for hardware decoding (software fallback when unavailable), while the NAS captures and encodes; smoothness depends on client performance/decoder, network and NAS
- **Touch & rotation**: dedicated transparent touch layer plus legacy WebView touch-event fallback; control requests carry the login token; rotation rotates the Android picture only to the selected orientation (e.g. 90/270 degrees landscape), does not force fullscreen or lock landscape - tap Fullscreen manually when needed; failures are reported honestly
- fnOS unified gateway integration: one-click from App Center, login state injected; login page uses a fixed viewport and no stale cache, with a one-time token fallback when the cookie is not stored, avoiding embedded-window flicker or a stuck splash screen
- ADB debugging (5556, localhost only by default), file manager (single upload up to 1 GB, chunked streaming), terminal, serial console (off by default)
- fncast casting service: no third-party casting agent; supports multi-device management, device switching and automatic reconnect after disconnection
- Logs & diagnostics: app logs, redroid container logs, data self-check, third-party app crash/ANR package names, and diagnostic log export

**Install & operations**
- Pre-install checks: binder driver, memory (<1GB blocks), Docker, disk (<2GB blocks), GPU capability, with clear failure reasons
- Optional GMS install (wizard choice, separate carrier image, auto cleanup; auto retry on failure)
- Multi-source mirror speed test: fnOS CDN (docker.fnnas.com) first, then DaoCloud, 1ms, aityp, dockerproxy, xuanyuan, and official Docker Hub as the last resort
- Interruption-safe install/upgrade (temporary data cleaned on cancel)
- Container health checks (boot/uptime/OOM/key processes) + friendly status page; one-click rebuild of the redroid container in "Devices & Features" (apps and accounts preserved)
- Optional ports: the install wizard sets the console, TURN/STUN and ADB ports and lets you choose whether to open HTTP 18445 / HTTPS 18446 (both closed by default; upgrades keep the existing setting)
- Account & security: unified wide-card login page on desktop and mobile; a new password cannot equal the current one and a new username cannot equal the current one; after saving, other signed-in devices must sign in again with the new account
- APK install: each install uses an isolated temp file so parallel installs do not overwrite each other; failures include diagnostics for old-version incompatibility, missing splits and update conflicts
- Anonymous install stats: "About & Feedback -> which user are you" counts a NAS once, and upgrades also report anonymously and sync the current version; the client UI stays simple
- Connection stability: automatic reconnect; stale legacy ADB services are cleaned up; the casting process is tracked by both pid file and process name so a second process is never spawned to interrupt the picture; switching devices reconnects automatically

**Security**
- App itself runs non-root (Go gateway under a low-privilege user)
- redroid container does not use Docker privileged mode: it explicitly declares the 17 required AOSP capabilities, needed devices (`/dev/net/tun`, `/dev/uinput`, plus `/dev/dri/*` for GPU passthrough) and binderfs dynamic device rules; binderfs is mounted inside the container; `apparmor=unconfined`, `systempaths=unconfined` and `label=disable` work with the custom seccomp policy
- Container "fresh-phone profile": user build, release-keys, ro.debuggable=0, no su/magisk
- seccomp hardening: blocks module loading, kexec, reboot, clock changes affecting the whole NAS
- Least privilege: fncast runs as the package user with no extra capabilities; the restricted level is continuously re-verified by runtime_guard.sh and reported in runtime_guard.status; ADB listens on 127.0.0.1 by default

**Compatibility**
- ARM translation layer: x86_64 image ships libndk_translation (64-bit); 32-bit ARM apps can fetch the translation bridge on demand (`scripts/fetch_nb32.sh`); automatic translation fallback switches only when the same crash report confirms a translation fault, and keeps the existing 32-bit ARM support when the backup layer is unavailable
- Simplified Chinese + China timezone by default; domestic connectivity checking (no false "no network")
- Optional LAN direct access (container gets a LAN IP so fnOS App can auto-discover the NAS; WAN access unaffected). **It is automatically skipped when the host uses OVS (virtual-machine networking), leaving only the WAN path** - see "LAN Direct Access & OVS"

## Port Reference

YunXia uses the following ports. The fnOS App Center entry reaches 18445 through a loopback reverse proxy and **does not require opening 18445/18446 externally**. Whether direct `NAS_IP:port` access is available is decided by the “Ports” step in the install wizard (**closed by default since 4.1.2**; upgrades keep the previous state):

| Port | Protocol | Purpose | LAN Use | External Access |
|------|----------|---------|---------|-----------------|
| 18445 | TCP | HTTP console + WebSocket casting/signaling; **loopback only by default** for the fnOS gateway reverse proxy; listens on LAN/WAN only after opting in during install | Available after opting in | Opt in first, then map this port |
| 18446 | TCP + UDP | HTTPS console (self-signed server certificate) + UDP WebTransport (HTTP/3 QUIC); **closed by default**, enabled only when opted in during install | Available after opting in | Opt in first, then use TCP 18446; allow UDP 18446 for WebTransport |
| 3478 (configurable) | TCP + UDP | Built-in STUN/TURN external port; relay fallback for WebRTC when P2P fails | Usually unnecessary on LAN | Forward both TCP and UDP |
| 50000-50029 (auto-adjustable) | UDP | TURN relay media range | Usually unnecessary | Forward when using built-in TURN |
| 51000-51100 | UDP | WebRTC direct media (optional) | Used automatically | 1:1 port mapping plus `FNCAST_STUN` required for direct external media |
| 5556 | TCP | ADB debugging (external adb connect) | **Localhost only by default** (manual open required for LAN) | Not recommended for the Internet |

> **Notes:**
> - The fnOS App Center `service_port` declares 18445 for the unified gateway reverse proxy; when the HTTP/HTTPS ports are not opened, 18445 listens on `127.0.0.1` only and the App Center entry still works.
> - Casting uses WebSocket (TCP) by default and needs no STUN/TURN. Only when switching to WebRTC in "More → Casting channel" is LAN/public P2P tried first, then TURN. Changing port 3478 in the installer changes the built-in STUN/TURN **external port**; it does not disable P2P.
> - The STUN/TURN fields in Settings are client-facing server addresses. If the local port is changed to 3479, use `stun:host:3479` and `turn:host:3479?transport=udp`, then forward both `3479/TCP` and `3479/UDP`.
> - Public STUN services such as Cloudflare on 3478 and Google on 19302 are independent of the local custom port; multiple addresses may be configured as fallbacks.
> - ADB 5556 is forwarded by the host to the redroid container's port 5555 — not a Docker mapping; it listens on `127.0.0.1` by default.
> - Since 4.1.2, 18445 and 18446 are **not** exposed by default. To use `http://NAS_IP:18445` or `https://NAS_IP:18446` directly, enable the corresponding port in the install wizard (upgrades keep the existing setting). HTTPS 18446 uses a self-signed server certificate: choose “Advanced → Accept the Risk and Continue” on first visit. If the page reports NetworkError, click “Refresh page” and trust the certificate again.
> - Upgrades do not change configured HTTP/TURN/ADB ports or their open state; to change them manually, use `bash /vol1/@appcenter/yunxia/scripts/set_ports.sh` (it preserves `OPEN_WEB` / `OPEN_HTTPS`).
> - For external access the default WebSocket channel only needs console port 18445 or 18446; for WebRTC also map UDP 51000-51100 with STUN, or forward the built-in TURN TCP/UDP port and relay UDP range (or use an external TURN); for WebTransport allow UDP 18446.

## Installation Requirements

| Item | Minimum | Recommended |
|------|---------|-------------|
| System | fnOS 1.1.3100+ | Latest fnOS |
| Architecture | x86_64 / aarch64 | x86_64 |
| CPU | 2 cores | 4 cores+ |
| Memory | 2 GB | 4 GB+ |
| Storage | 4 GB free | 8 GB+ (including ~2GB image) |
| Network | LAN | — |

> **Dependency app (required on both architectures)**: this app declares a dependency on the App Center app "binder_linux" (`binder_linux_driver`), which provides the kernel binder support that containerized AOSP requires. Install and enable it first; if it is missing or disabled, the App Center blocks installing/enabling this app and tells you why. On x86 and on kernels without built-in binder, that dependency app loads the kernel module and mounts binderfs (fnOS 6.18.18 and later already build binder in; the dependency app then only pulls it up and verifies).
> **X86 devices**: GPU passthrough is capability-based (renderD node + matching Mesa/DRI driver, and not a virtual GPU); enabled only when all are present, otherwise software rendering.
> **ARM devices**: Mali/Adreno devices with working panfrost/lima/freedreno drivers also use GPU passthrough; software rendering only when drivers are missing. Most ARM kernels already have binder/binderfs built in, but the "binder_linux" dependency app still has to be installed and enabled.
>
> **Architecture Compatibility**: both x86_64 and ARM64 (aarch64) have been installed and tested on real fnOS devices; ARM devices also support GPU rendering and hardware encoding (no arm64 hardware-decode artifact, so decoding falls back to software). Feedback is welcome via the channels below.

### Resource Allocation (computed from host hardware at install time)

CPU and memory limits for the redroid container and the streaming container are not fixed values — they are recalculated on install, upgrade and every start:

**CPU (redroid)**
- 2 cores or fewer: `cpus = core count` (no extra cap, give AOSP everything available)
- 3 cores or more: `cpus = core count − 1` (reserve one core for fnOS and the streaming service)
- Streaming container: `cpus = cores ÷ 2` (minimum 1)

**Memory (redroid)**

| Step | Rule |
|---|---|
| Baseline | total RAM × 65% |
| Host reserve | 3GB when total RAM < 12GB; 4GB when ≥ 12GB |
| Take smaller | min(baseline, total − reserve) |
| Floor / ceiling | no less than 2048MB, no more than 12288MB |

Typical results:

| Host | redroid container | Streaming | Notes |
|---|---|---|---|
| 2C / 4GB | 2C / 2048MB | 1C / 768MB | boots, but heavy apps lag |
| 4C / 8GB | 3C / 4750MB | 2C / 768MB | fine for daily use |
| 8C / 16GB | 7C / 10316MB | 4C / 768MB | comfortable |
| 16C / 32GB | 15C / 12288MB (capped) | 8C / 768MB | AOSP can't use more |

**What happens below the minimum (measured, not guessed)**
- **Fewer than 2 cores / virtualization disabled**: Docker refuses to create the container. Typical error: `range of CPUs is from 0.01 to 2.00, as there are only 2 CPUs available` — meaning the resource tuner did not apply and compose still has the template fallback `cpus: "3.0"`. Fix: edit `/vol1/@appcenter/yunxia/docker/docker-compose.yaml`, change `cpus: "3.0"` to `"2.0"` (or delete the line), then retry from App Center.
- **2GB RAM**: AOSP is clamped to the 2048MB floor and the host has no headroom. Symptoms: boot takes over 5 minutes, apps freeze on switching, installed apps get killed by lmkd repeatedly, container gets OOM-killed and restarted (watch `RestartCount` in `docker inspect`).
- **4GB RAM**: boots and works, but with other fnOS services or GMS installed, long sessions may see app crashes.
- **Less than 4GB free disk**: image ~2GB plus redroid data 1.5~2GB; insufficient space causes pull failures or `no space left on device`.
- **ARM devices**: GPU passthrough when a usable DRI driver exists, otherwise software rendering; no longer fixed at 30fps/960 long edge — resolution and bitrate stay native, and low-end ARM boxes can only run light apps.

---

## Installation Methods

### Method 1: fnOS App Center (Recommended)

1. Open fnOS App Center
2. Search for "YunXia" (云匣)
3. Click install, follow the wizard:
   - **redroid version**: AOSP 11-16 (default 12)
   - **Runtime level**: No root / Required only (default, recommended) / Full
   - **Console account & password**: required, used to log in to the console
   - **Google Services (GMS)**: Choose whether to install Google Services Framework and Play Store (default: not installed, lightweight and stable)
   - **Resolution**: Optional, set PC / phone / tablet resolutions separately
   - **Hardware video encoding**: Enabled by default, active when supported
   - **Ports**: whether to expose HTTP 18445 / HTTPS 18446 (both closed by default — just click Next; enable them only if you need direct access or WebTransport), plus optional console / TURN / ADB ports
   - **LAN direct access**: Optional, gives the container a dedicated LAN IP
4. Wait for image pull to complete (~2GB, fnOS built-in mirror preferred)
5. Click "Open" after installation to enter the YunXia console

> **Note**: If GMS installation is selected, the container will automatically detect system architecture (x86_64/arm64) on first boot, pull the corresponding GMS image and extract files to install to system partitions, then restart automatically. The whole process takes about 3-5 minutes (depending on network speed). GMS requires a network environment to log in and use normally.

### Method 2: Manual fpk Installation

**Step 1: Get the package (pick any channel below)**

1. **Join the community beta-testing QQ group (latest beta package)**: enter the communication, feedback & beta-testing QQ group at https://qm.qq.com/q/DF7nsBatFu to get the latest internal test package and try new features and fixes first
2. **Official website (public beta)**: visit https://www.lin1740.com/ to download the public beta package
3. **GitHub Releases (release build)**: download the latest release fpk (filename like `yunxia_all_4.2.0.fpk`) from [GitHub Releases](https://github.com/lin1740/fnos-yunxia/releases/latest)

**Step 2: Install**

1. Select "Manual Install" in fnOS App Center and upload the downloaded fpk file
2. Wait for installation and image pull to complete

### Image Acceleration (multi-source fallback)

The redroid container image is **no longer tied to a single image name** (the fncast streaming service ships inside the package and no image is pulled for it). On install/upgrade the script first benchmarks the mirrors below, pulls from the fastest one, and falls back to the next on failure:

| Order | Mirror | Notes |
|---|---|---|
| 1 | `docker.fnnas.com` | fnOS official CDN, fastest in CN, occasional 401 |
| 2 | `docker.m.daocloud.io` | DaoCloud free mirror, stable but rate-limited |
| 3 | `docker.1ms.run` | third-party accelerator |
| 4 | `docker.aityp.com` | third-party accelerator |
| 5 | `dockerproxy.net` | third-party proxy |
| 6 | `docker.xuanyuan.me` | third-party proxy |
| 7 | `docker.io` | usually unreachable in CN, last resort |

**The same image exists locally under several names (tag aliases)** — intentional, and they share one image ID, so no extra disk usage:

| Purpose | redroid container image |
|---|---|
| Mirror-normalized name | `docker.fnnas.com/redroid/redroid:12.0.0-latest` |
| Upstream name | `redroid/redroid:12.0.0-latest` |
| Local cache name | `yunxia-cache/redroid:12` |

- fncast is shipped in the app package; no screen-service image is pulled.

- Why keep several names: each pull is tagged with the mirror that served it, so you can tell where an image came from when troubleshooting; upgrade/rollback/uninstall match names exactly so other apps' images are never touched; if one mirror dies you can start from another alias without re-downloading.
- To pin mirrors: export `YUNXIA_MIRRORS="docker.fnnas.com docker.1ms.run"` (space separated, tried in order) before installing.
- The installer also reads your own `registry-mirrors` from the fnOS Docker config (`/etc/docker/daemon.json`) and appends them after the built-in mirrors.
- If every mirror fails, configure a working accelerator in fnOS **Docker → Image Registry → Settings → Mirror Settings** and retry.

> **Download Speed Note**: First-time installation pulls ~2GB redroid container image. During peak evening hours (typically 20:00-24:00), international bandwidth is congested and slower download speeds are normal — please be patient or retry during daytime. It is recommended to configure an appropriate mirror accelerator in fnOS **Docker → Image Registry → Settings → Mirror Settings**.

---

## GMS Service

### Overview

GMS (Google Mobile Services) is a set of proprietary service components provided by Google, including Google Play Services, Google Play Store, Google Services Framework, Google Account Manager, etc. After installing GMS, you can use the Play Store to download apps, receive Google push notifications, and use apps that rely on Google services.

GMS in this app is **optional**: the installation wizard defaults to "Do not install", keeping a pure AOSP system that is lightweight and stable. Users must actively select "Install" and confirm the legal notice before installation is triggered. The app installation package itself **does not contain any GMS binary files**; GMS files are extracted from a separate file carrier image at installation time.

### Architecture Support

GMS service supports both x86_64 and arm64 architectures. The installation script automatically detects the system architecture (`uname -m`) and pulls the corresponding version:

| Item | Details |
|------|---------|
| Registry | `ghcr.io/lin1740/androidemu-gms` (GHCR, publicly pullable) |
| Tag scheme | `<AOSP version>-<arch>`, e.g. `11-x86_64`, `12-x86_64`, `15-arm64`; AOSP 12 also accepts the legacy tags `x86_64` / `arm64` |
| Version lock | The script verifies that the carrier version matches the container's AOSP version and refuses cross-version installs with an explicit reason |
| Carrier format | Always a ready-to-copy file tree (`system/{app,priv-app,framework,etc}` or `system/{product,system_ext}`); the Open GApps installer format is no longer used as of 4.0.0 |

- As of 4.0.0 the GMS carrier is strictly matched to the selected AOSP version and NAS architecture; AOSP 12 components are no longer installed for every version
- The AOSP 11 carrier was rebuilt as a ready-to-copy tree on 2026-12-05 (digest `sha256:27bcc8be...`, about 231MB); GMS now installs normally on AOSP 11
- AOSP 16 containers depend on host kernel ashmem; if the kernel lacks it the container cannot boot (unrelated to GMS)

### Installation

**Step 1: Select in Installation Wizard**

In the "Google Services (GMS)" step of the installation wizard, select "Install GMS Service and Play Store", read and confirm the legal notice, then continue.

**Step 2: Auto-detect Architecture and Pull Image**

After the container first starts, the installation script automatically detects the system architecture and pulls the corresponding GMS file carrier image (~230-700MB) from GHCR. Pulling supports multi-source fallback, fastest mirror first and the official registry last:
1. `ghcr.milu.moe`
2. `ghcr.1ms.run`
3. `ghcr.chenby.cn`
4. `ghcr.1panel.top` / `ghcr.amingg.com` (rate-limited backups)
5. GHCR official `ghcr.io`

> **Download Speed Note**: Slower download speeds during peak evening hours are normal. If pulling fails or times out, the script automatically tries the next mirror. The carrier image is kept after a successful install, so switching AOSP versions reuses it instead of downloading again.

**Step 3: Extract Files and Install to System Partition**

After the image is pulled, the script creates a temporary container via `docker create`, exports it to a temporary file with `docker export` (900s timeout, no longer the early-exiting pipe), then unpacks it by trying the `gms/`, `system/` and whole-archive top-level layouts, so `product` / `system_ext` layouts work too. Files are copied to `/system/priv-app/`, `/system/app/`, `/system/framework/`, `/system/etc/` and other directories with correct permissions (chmod 644/755). Verification now counts `.apk` files (fewer than 1 means failure) and prints the real reason plus the APK list instead of always reporting "image pull failed".

**Step 4: Wait for System Ready and Restart Container**

The script waits for `sys.boot_completed=1` and core services (surfaceflinger/mediaserver/adbd) to be ready, then restarts the redroid container for GMS to take effect.

**Step 5: Automatic Cleanup**

After successful GMS installation, the script automatically deletes the GMS file carrier image (~560-700MB) to free disk space — no manual cleanup required.

The entire installation process takes approximately 3-10 minutes (depending on network speed and NAS performance).

### Verification After Installation

After installation, you can verify whether GMS was installed successfully via:

**Method 1: Check App List**

Open the fncast panel; the "Play Store" (Google Play Store) icon should appear in the AOSP app list.

**Method 2: Command Line Check**

```bash
docker exec androidemu-android pm list packages | grep google
```

You should see these packages:
- `com.google.android.gsf` — Google Services Framework
- `com.google.android.gms` — Google Play Services
- `com.android.vending` — Google Play Store

**Method 3: Check Installation Log**

```bash
cat /var/apps/androidemu/var/gms_install.log
```

The log records each step's execution status and result.

### GMSFAQ

**Q: GMS image pull fails, what should I do?**

A: The script tries GHCR mirrors one by one in order: `ghcr.milu.moe` → `ghcr.1ms.run` → `ghcr.chenby.cn` → `ghcr.1panel.top` / `ghcr.amingg.com` (rate-limited backups) → official `ghcr.io`, each with a time limit and automatic fallback. If all fail:
1. Check NAS network connection and DNS configuration
2. Configure an available mirror accelerator in fnOS **Docker → Image Registry → Settings → Mirror Settings**
3. Configure a proxy in fnOS **Docker → Image Registry → Settings → Proxy Settings** (if network egress is restricted)
4. Manually pull the image then retry (tag format is `AOSP-version-arch`; AOSP 12 uses the plain arch tag): AOSP 12 x86_64: `docker pull ghcr.io/lin1740/androidemu-gms:x86_64`; AOSP 12 arm64: `docker pull ghcr.io/lin1740/androidemu-gms:arm64`; other versions, e.g. AOSP 13 x86_64: `docker pull ghcr.io/lin1740/androidemu-gms:13-x86_64`

**Q: After installing GMS, scrcpy keeps connecting/disconnecting, then stabilizes after a while — is this normal?**

A: This is normal. After GMS installation completes, the redroid container restarts. After restart, GMS core components (GmsCore, GoogleServicesFramework, Play Store, etc.) need to perform first-boot dex optimization, service registration, permission initialization, and network handshake. This process typically lasts 1-3 minutes. During this time, scrcpy may show "Connecting" or repeatedly disconnect/reconnect. Please be patient and do not frequently refresh or restart the container.

**Q: Black screen or boot failure after installing GMS?**

A: GMS installation failure may cause system issues. Solution:
1. Check installation log: `cat /var/apps/androidemu/var/gms_install.log`
2. If installation failed, uninstall the current app (select "Keep data"), reinstall and select "Do not install GMS"
3. After reinstallation, the system returns to normal and data is preserved

**Q: Already installed Standard Edition, want to add GMS?**

A: Currently GMS can only be selected during installation. Users who already installed Standard Edition need to:
1. Uninstall the current app (select "Keep data" — installed apps and data will not be lost)
2. Reinstall, select "Install GMS Service and Play Store" in the wizard
3. After installation, data is preserved and GMS is automatically installed

**Q: After GMS installation completes, can the GMS image be deleted?**

A: Yes. The GMS image is only used for file extraction during installation and is no longer needed afterward. In v3.8.7+, the installation script **automatically deletes** the GMS image after successful installation. To manually clean up:
```bash
docker rmi ghcr.io/lin1740/androidemu-gms:x86_64   # x86_64
docker rmi ghcr.io/lin1740/androidemu-gms:arm64    # arm64
```
After deletion, if you need to reinstall GMS in the future (e.g., after uninstalling and reinstalling), the image will be re-pulled from the registry.

**Q: What's the difference between this GMS and the old GMS edition image?**

A:
- **Old GMS edition (before 3.8.7)**: Directly used the third-party whojk/redroid image as the redroid container; GPU host mode was incompatible with some hardware causing black screen
- **New GMS (3.8.7+)**: Always uses the official redroid standard image as the redroid container; GPU mode works normally. During installation, architecture is auto-detected and files are extracted from a separate GMS file carrier image into the system partition — no black screen issues. The app package itself does not contain GMS binary files

### Uninstall & Reinstall

- **Uninstall app**: Click "Uninstall" in fnOS App Center, choose whether to keep data. When keeping data, apps and data inside the redroid container are not lost, but GMS service is removed along with the container
- **Reinstall**: During reinstallation, select "Install GMS" again in the wizard; the script will re-pull the GMS image and install
- **Remove GMS only without reinstalling**: Currently not supported. To remove GMS, you need to uninstall the app then reinstall and select "Do not install GMS"

### Legal Notice

GMS (Google Mobile Services) is proprietary software of Google LLC, protected by copyright law and relevant international treaties. The app installation package itself does not contain any GMS binary files; only after the user actively selects "Install GMS Service" are files extracted at runtime from a separate GMS file carrier image and installed into the redroid container.

- Use of GMS is subject to Google's relevant terms of service and privacy policy
- This project has not obtained official Google authorization or MADA certification; distribution and use of GMS may carry legal risks, and is limited to personal learning and research purposes
- For commercial use or large-scale distribution, you must obtain formal authorization from Google yourself
- Commercial users are recommended to prioritize open-source compliant alternatives such as microG

> For the complete GMS legal notice, license terms, and disclaimer, see the "Open Source License & Disclaimer" section of this document.

---

## Access Methods

### LAN (Recommended, Full Features)

Click "Open" in fnOS App Center, or directly access:
```
https://<NAS_IP>:<NAS_PORT>/app/yunxia/
```
To access the fncast ports directly, first enable the corresponding port in the install wizard (both are closed by default since 4.1.2; upgrades keep the existing setting):
```
http://<NAS_IP>:18445
https://<NAS_IP>:18446
```

Through the fnOS App Center entry or an HTTPS secure context, the default WebSocket casting works out of the box; WebTransport / WebRTC can also be switched in "More → Casting channel" (cycle order: WebSocket → WebTransport → WebRTC). On a plain HTTP port, browsers hide WebCodecs for security, so the page automatically starts with WebRTC (only part of the channels are available); use the App Center entry or `https://<NAS_IP>:18446` for all three protocols (WebTransport also requires UDP 18446 to be reachable). HTTPS uses a self-signed certificate; trust it once in the browser.

### fnOS Official Remote Domain (xxx.fnos.net)

When accessing via the fnOS official remote domain:
- ✅ Console, login, files and terminal work through the HTTPS reverse proxy
- ✅ Casting uses **WebSocket (TCP)** by default, which passes straight through the fnOS reverse proxy — no extra port or relay needed
- ⚠️ If you switch to WebRTC (UDP) in "More → Casting channel", the media stream cannot pass the TCP-only reverse proxy and needs a TURN relay (default external port 3478, relay range 50000-50029; you may also bring your own)
- ⚠️ Frame rate and latency depend on upstream bandwidth

### fnOS APP

When accessing via the fnOS mobile APP built-in browser:
- ✅ Recommended: open directly in a mobile browser (Chrome / Edge / system browser) for better compatibility

### Public IP / Intranet Penetration / Reverse Proxy

If you have a public IP or use intranet penetration (frp, ZeroTier, Tailscale, etc.):
- ✅ The default WebSocket channel runs over TCP: first enable 18445 (HTTP) or 18446 (HTTPS) in the install wizard (upgrades keep the previous open state), then map that port externally to open the console and cast
- ✅ For WebRTC direct connection: configure STUN/TURN in "Settings → Casting & Connection → Connection & Relay" and map WebRTC direct media UDP 51000-51100; when direct connectivity fails use TURN (default external port 3478, relay range 50000-50029) or your own TURN
- ✅ For WebTransport (HTTP/3 QUIC): opt in to HTTPS 18446 (TCP + UDP 18446) and use an HTTPS secure context; plain HTTP pages cannot use WebTransport/WebCodecs

#### External Network Access Guide (Important)

- The fnOS reverse proxy only passes TCP: the default WebSocket channel works directly; WebRTC (UDP) needs a TURN relay (built-in or your own); WebTransport needs UDP 18446 reachable
- Files, terminal and other features work through HTTPS APIs and the casting channel, so they also work externally via the reverse proxy

**Recommended external access solution:**

Use frp or another tunneling tool to expose TCP 18445/18446 (the default WebSocket channel then works directly); if you also want WebRTC, forward the relevant UDP/TURN ports as described above:

```ini
# frpc.ini example
[yunxia_web]
type = tcp
local_ip = 127.0.0.1
local_port = 18445
remote_port = 18445
```

Then access the console at `http://<your-domain>:18445`.

---

## LAN Direct Access & OVS

The install wizard's "Network access method" step offers "Enable LAN direct access". When enabled, the app gives the redroid container its own LAN IP via macvlan so LAN devices (including the fnOS App) can discover and reach the container directly; WAN access is unaffected.

**There is one case where it is silently skipped: the host uses OVS (Open vSwitch, used by the fnOS virtual-machine feature).**

- Skip conditions (either one is enough):
  - `ovs-vsctl list-br` lists at least one bridge;
  - the default-route interface name ends with `-ovs` or starts with `ovs` (the tested machine used `enp3s0-ovs`).
- What you see after the skip:
  - the container stays on the Docker bridge (NAT) network, e.g. `yunxia_default` / `172.19.0.2`;
  - no macvlan interface appears on the host and no `yunxia_lan` network is created;
  - the install log contains a single line: `lan_bridge: default route interface is an OVS virtual port (enp3s0-ovs) -> LAN direct access unsupported, skipped (NAT kept, no functional impact)`.
- Scope of impact: **only "LAN direct access" is affected.** The panel, casting, ADB, File Center, terminal and WAN access all keep working through host port mapping; what you lose is direct LAN access to the container IP and broadcast/mDNS discovery by the fnOS App.
- Why it is skipped: creating macvlan on an OVS virtual port succeeds but never carries traffic, which leaves the container attached to an unusable network and makes enable/upgrade fail outright, so the script skips explicitly instead of trying.
- How to check whether you were skipped:

```bash
grep lan_bridge /var/apps/yunxia/var/install.log
docker network ls | grep yunxia
ip -br addr | grep -i ovs
```

- How to actually get LAN direct access: disable OVS / virtual-machine networking in fnOS (so the default route goes back to the physical NIC) and reinstall or re-enable the app; or simply stay on NAT, which does not affect functionality.
- Current caveat: the wizard help text already says "automatically skipped when fnOS OVS is enabled", but **the panel and the post-install page do not warn you**; this is a known gap (see "Known Limitations").

---
## Login Account

The console account for the fncast casting service is set in the **installer wizard step "Console Account"**. Both fields are required — you cannot continue without filling them in. After installation you log in with exactly this account; there is **no default account** and no forced password change afterwards.

| Item | Description |
|------|-------------|
| Username | Console account from the wizard: 3–32 characters, letters, digits, underscore, dot or hyphen only |
| Password | Console password from the wizard: 8–64 characters, must contain both letters and digits; weak passwords such as admin or 12345678 and sequences such as 1234 or abcd are rejected |

> Login state is auto-injected when accessing via the fnOS unified gateway. After enabling the port, direct access at 18445/18446 also uses this account; to change it later, open "Settings → Account & Security".
>
> Upgrading or reinstalling while keeping data preserves the existing console account and does not overwrite it with the account entered in the installer wizard. The login page shows only the account field, password field and login button. If the old password is forgotten, run `cmd/reset_admin` on the NAS to reset it.

---
## Quick Start (Panel Guide)

### 1. Login

- Open from fnOS App Center — the login state is injected automatically
- After enabling the corresponding port, direct access at `http://<NAS_IP>:18445` or `https://<NAS_IP>:18446` uses the console account set in the installer wizard (there is no default account)

### 2. Main Interface

The console is a single-page app; the left sidebar (bottom navigation on narrow screens) has 7 pages, and the sidebar can be collapsed/expanded:

| Page | Function |
|------|----------|
| Cast | Connect the device, live picture, connection info (resolution/fps/bitrate/decoder) and on-screen toolbar |
| Devices & Features | View device and container state, pick the target device, set target fps and rebuild the redroid container (apps and accounts preserved) |
| Terminal | Run AOSP shell commands directly (argv passed as-is without a host shell, with timeout and output limit; no command whitelist — use with care) |
| Files | File center (browse, upload, download, mkdir, delete) plus drag-and-drop APK install (uploaded to Download, 1 GB per file, chunked streaming) |
| Logs | App logs, redroid container logs, data self-check, third-party app crash/ANR package names, and diagnostic log export |
| Settings | Grouped menu: Casting & Connection (Quality & Encoding / Connection & Relay / Connection Diagnostics), Personalization & Control (Appearance / Gamepad Mapping), Security & Sharing (Account & Security / Time-limited Share), Developer Tools (Open API / Agent key / CLI tool) |
| About & Feedback | Version info, website, anonymous install stats (which user are you), project links, donation, feedback, open-source licenses |

> Changes in Settings take effect only after clicking "Save" in the corresponding card; otherwise a refresh restores defaults.

### 3. Connect a Device

1. On the "Cast" page click "Connect device" (or confirm the target in "Devices & Features")
2. The page shows connecting; once ready the top bar shows "Connected" with live resolution/fps/bitrate
3. Through the App Center entry or an HTTPS secure context the page starts with the WebSocket channel; on a plain HTTP port browsers hide WebCodecs, so it starts with WebRTC. Cycle WebSocket → WebTransport → WebRTC in "More → Casting channel" (applies to the current page only; WebTransport needs HTTPS and UDP 18446); an unavailable protocol is skipped or falls back automatically
4. On failure the page shows the reason (HTTP status, SDP, ICE timeout, disconnect, etc.)

### 4. Screen Controls

- **Click**: left mouse click = AOSP touch
- **Swipe**: hold the left button and drag = AOSP swipe
- **Keyboard**: type directly into the focused field
- **Toolbar**: Connect / Back / Home / Menu / Fullscreen / Rotate / Screenshot / Paste; "More" adds casting channel, volume +/-, screen recording, copy to device and gamepad mapping
- **Rotate**: rotates the Android picture only to the selected orientation (90 or 270 degrees shows landscape); it does not enter fullscreen or lock landscape automatically — tap Fullscreen manually when needed. Failures are reported with a reason
- **Touch**: a dedicated transparent touch layer with legacy WebView touch-event fallback; control requests carry the login token, so clicks and swipes work on LAN and embedded pages
- On mobile the layout is responsive; narrow screens use bottom navigation

### 5. Install APK

1. Open "Files" and drop the APK onto the "Drop APK here" area (or click to choose); it uploads to the container Download and installs after confirmation
2. Alternatively run `pm install -r /data/local/tmp/<file>.apk` in "Terminal", or install over ADB
3. The icon appears in the app drawer or home screen after installation (a missing home icon is added automatically by the boot guard)

### 6. Terminal (ADB Debugging)

1. Open "Terminal" and enter an AOSP shell command (e.g. `pm list packages`, `getprop sys.boot_completed`), then click "Run"
2. Commands are passed as an argument array to adb inside the container without a host shell; you can also connect externally with `adb connect <NAS_IP>:5556`

### 7. File Management

- The "Files" page browses, uploads, downloads, and deletes files inside AOSP
- File operations are restricted to `/sdcard` and `/data/local/tmp`; after normalization the path must stay inside these roots, so directory traversal is blocked

### 8. Quick Reference

| Action | Method |
|--------|--------|
| Screenshot | Toolbar "Screenshot" |
| Rotate screen | Toolbar "Rotate"; rotates the picture only, no automatic fullscreen |
| Change account/password | "Settings → Account & Security" |
| View boot diagnostics | `/vol1/@appdata/yunxia/boot_diag.status` in the app data directory |

---

## ADB Connection

> **Important**: ADB is an AOSP debugging channel — **it only runs commands, installs APKs, and debugs; it does NOT stream the screen**. To view the AOSP screen, use the browser panel (`http://<NAS_IP>:18445` or `https://<NAS_IP>:18446`). fncast includes a scrcpy channel, but the panel uses its own controlled connection; third-party scrcpy clients are neither required nor recommended.

ADB 5556 **binds to 127.0.0.1 by default** (security: ADB has no password), accessible from the NAS itself only. To connect from another LAN device (e.g. your PC), first manually open the port:

> ⚠️ **Security note**: the container ships with a "fresh-phone profile" — user build, release-keys, `ro.debuggable=0`, no su/magisk; normal apps' root detection will not trigger. adb (port 5556) runs as shell (non-root) but is still a management entry from host into the container — only expose it on a trusted LAN and **switch back to `ADB_BIND=127.0.0.1`** after use; never map 5556 to the public internet.

### 1. Open ADB Port 5556

**Step 1: SSH into the NAS and edit the config file**

```bash
nano /var/apps/yunxia/var/ports.conf
```

Add or modify the following line:

```
ADB_BIND=0.0.0.0
```

> nano controls: press `Ctrl+O` to save, press `Enter` to confirm filename, press `Ctrl+X` to exit.

**Step 2: Restart the ADB forwarder**

```bash
sudo pkill -f redroid_adb_forward.sh && sudo bash /vol1/@appcenter/yunxia/scripts/redroid_adb_forward.sh install
```

**Step 3: Verify the port is open**

```bash
ss -tln | grep 5556
```

It should show `0.0.0.0:5556`, meaning it's listening on all network interfaces.

### 2. Connect to AOSP Container

**Step 4: Connect from your PC**

Replace `<NAS_IP>` with your NAS's actual LAN IP address:

```bash
adb connect <NAS_IP>:5556
```

A successful connection shows `connected to <NAS_IP>:5556`.

**Step 5: Enter AOSP shell**

```bash
adb shell
```

Once inside, you can run AOSP commands (e.g. `pm list packages` to list installed apps).

> You can also skip ADB and use AOSP shell directly in the "Terminal" page of the YunXia console.

> ⚠️ **Security note**: ADB has no password authentication. When done, change back to `ADB_BIND=127.0.0.1` and restart the forwarder to avoid leaving the port exposed.

---

## APK Installation

1. Open the "Files" page in the YunXia console
2. Drop the APK onto the upload area or click to choose; it uploads to the container Download and installs after confirmation
3. Alternatively, install manually in "Terminal": `pm install -r /data/local/tmp/<file>.apk`

> **Note**: the x86_64 redroid image ships an ARM translation layer (64-bit libndk_translation; 32-bit ARM apps need the on-demand translation bridge, see "Tech Stack & Translation Layers"), so most ARM apps run; hardened apps with anti-emulator detection or complex JIT may still crash on launch (translation-layer boundary). ARM devices run natively with no translation layer.

---

## Performance Optimization

This app has multiple built-in performance optimizations to reduce access and usage latency:

### 1. Process Priority Boost

fncast runs as a single host process and schedules capture/encode for low latency; the container is roughly 16% CPU and 691 MiB idle on the reference NAS, so no extra `SYS_NICE` capability is required.

### 2. Background Service Streamlining

After container startup, automatically disable unnecessary AOSP system services, releasing CPU and memory:
- Bluetooth services (`com.android.bluetooth`, `com.android.bluetoothmidiservice`) — container has no Bluetooth hardware
- NFC service (`com.android.nfc`) — container has no NFC hardware
- Print service (`com.android.printspooler`) — container doesn't need printing
- Backup services (`com.android.backupconfirm`, `com.android.sharedstoragebackup`) — container doesn't need backup

> **Note**: `com.android.location.fused` (location fused service) cannot be disabled, it's a dependency of LocationManagerService, disabling will cause system_server crash and AOSP won't boot.

### 3. CPU Dynamic Frequency Scaling

Installation auto-configures CPU governor to dynamic frequency mode (schedutil/ondemand), sets minimum frequency to 40% of maximum:
- Light load: CPU won't drop too low, ensuring operation response speed
- Heavy load: auto-rise to maximum frequency, full performance
- Only works on devices supporting cpufreq, silently skips if not supported
- Won't go below quad-core CPU limit (dynamic adjustment, won't over-restrict performance)

### 4. Serial Console Disabled by Default

AOSP serial console (`androidboot.console=0`) disabled by default, reducing performance overhead from kernel log output. Developers can manually enable if needed (see below).

### 5. GPU Hardware Acceleration

- **X86 devices**: Auto-detect `/dev/dri`, uses `gpu_mode=host` hardware acceleration when a usable GPU is present, software rendering otherwise
- **ARM devices**: Mali/Adreno/VideoCore with working panfrost/lima/freedreno drivers also use GPU passthrough, software rendering otherwise
- **Automatic fallback**: if an app keeps crashing on Vulkan/OpenGL/EGL under GPU passthrough, the watchdog falls back to software rendering once the evidence is confirmed and records diagnostics; Android 16 images keep GPU passthrough because software rendering crashes SurfaceFlinger
- **Persistent manual switch**: choosing software rendering in the panel persists across restart and upgrade; a failed switch reports the actual error instead of claiming success. Run `bash scripts/switch_render.sh gpu` to retry GPU passthrough

**GPU platform support matrix** (dual-machine tested + driver source-level conclusions):

| Platform | OpenGL | Vulkan | HW decode | HW encode |
|---|---|---|---|---|
| Intel (iHD) | ✅ | ✅ | ✅ | ✅ |
| AMD amdgpu cards (Polaris+) | ✅ | ✅ | ✅ | ✅ |
| AMD legacy (radeon KMD, GCN APU) | ✅ | ❌ | ❌ (driver-level; switching to amdgpu KMD resolves it, advanced option) | ✅ |
| ARM Mali (Panfrost) | ✅ | ✅ | ❌ (no arm64 decode artifact, software) | ✅ (arm64 encode shipped) |
| NVIDIA | ✅ | ✅ | ✅ NVDEC | ✅ NVENC (only if vainfo reports EncSlice; otherwise software) |

> Platforms without HW decode/encode automatically fall back to software; functionality is unaffected with higher CPU usage. Host VAAPI capability is auto-detected at install time (vainfo).

#### Client-Side (Browser/App) Decoding and Smoothness

During casting, **decoding happens on the device you are using to view the stream, not on the NAS**: the NAS-side fncast captures and encodes the screen, sends it over WebSocket/WebRTC/WebTransport, and the browser or app on the client device decodes it with that device's GPU (falling back to software decoding when unavailable). Therefore:

- A stronger client device (GPU hardware decode, CPU, memory) and a newer browser generally mean smoother video; old phones or low-end PCs may drop frames due to software decoding or limited decode capability.
- Network bandwidth, latency and Wi-Fi quality directly affect perceived smoothness; remote access is also limited by upstream bandwidth.
- The NAS still sets the ceiling: AOSP rendering, capture and software encoding consume NAS CPU/GPU; low-end NAS boxes should lower quality or use supported hardware encoding.
- “Will it be smooth?” must be judged from both the NAS and the client device plus the actual network conditions; no single NAS spec or configuration can guarantee it.

### 6. Domestic App Optimization

Domestic App Performance Optimization : System-level optimizations for high-resource domestic apps (Douyin/Kuaishou etc.):

| Optimization | Description |
|--------------|-------------|
| **Background process limit** | `background_process_limit=4`, system more aggressively reclaims excess processes |
| **Disable auto-sync** | `auto_sync=0`, reduces background sync overhead |
| **Disable background data** | `mobile_data_always_on=0`, prevents background data/CPU usage |
| **Disable scanning** | WiFi/BLE scan off, reduces location and background wakeups |
| **Disable network optimizers** | Turn off network recommendations, adaptive connectivity |
| **Animation half-speed** | Window/transition/animator scale set to 0.5, smooth yet CPU-efficient |
| **GPU forced rendering** | `debug.hwui.renderer=skiagl`, GPU renders UI |
| **Layer composition optimization** | `disable_backpressure=1`, `latch_unsignaled=1`, reduces composition latency |
| **Memory management optimization** | Adjusted lmkd thresholds, more aggressive background app memory reclamation |

### 7. Optional Resource Limits

If your NAS has limited performance, enable resource limits in `docker-compose.yaml` (commented by default, uncomment to enable):

```yaml
deploy:
  resources:
    limits:
      cpus: '4.0'      # Max 4 CPU cores
      memory: 4G       # Max 4GB memory
```

> Container resource limits are recalculated from host hardware on install and every start (see "Resource Allocation"); manual changes are rarely needed. Restart container after modification: `docker compose -f /vol1/@appcenter/yunxia/docker/docker-compose.yaml restart`

---


## App Compatibility (honest tiers)

This app runs AOSP apps on x86_64 (redroid container + ARM translation layer) and arm64 (native arm64 container). Compatibility has clear boundaries:

### ✅ Supported
Most utility, productivity, media and system apps (x86-native or regular ARM translation paths); **WeChat** and other common apps run normally. Pure 32-bit ARM apps (armeabi-v7a) on x86_64 need the on-demand 32-bit translation bridge: since 4.0.0 nb32 is not bundled (Google proprietary component) and only the 64-bit layer is in the image — fetch it with `bash /vol1/@appcenter/yunxia/scripts/fetch_nb32.sh <url-or-archive>` and 32-bit-only APKs install and run; ARM devices run natively. Automatic translation fallback switches only when the same crash report confirms a translation fault, and keeps the existing 32-bit ARM support when the backup layer is unavailable.

### ⚠️ Partially supported
- **Slow cold start for large apps**: ARM apps may take 20-40 s to launch on low-end CPUs (translation overhead), then run normally
- **Apps requiring GMS**: only work when Google services are installed during setup

### ❌ Not supported (known boundaries)
| Type | Example | Reason |
|---|---|---|
| Hardened/obfuscated apps | Coolapk (new builds) | Uses NetEase Yidun hardening; its native verification lib fails symbol resolution under translation |
| Pending verification | Huawei AppGallery | Works cross-device on regular phones (no HMS required); container failure cause TBD (suspected hardening/native incompatibility) |
| Anti-emulator apps | Coolapk | Detects the container/emulator and exits |
| Apps with their own unstable SDKs | Bilibili (some builds) | Its crash-reporting SDK misbehaves in containers |

> These are common boundaries of all x86 redroid container solutions (AOSP-x86 / BlissOS alike). This app targets idle/automation/tool scenarios; social apps are out of scope.

## Hardware Passthrough & Acceleration

This app passes the host GPU's **graphics** capabilities into the redroid container (GPU host mode: `/dev/dri` device passthrough + shared host mesa/driver stack), choosing the route per platform and falling back when unsupported — no user intervention needed.

> **Hardware video encoding and decoding are both available and enabled by default.** The package ships the host-GPU hardware encoder component (redroid-hwenc v0.4.0, with both x86_64 and arm64 artifacts) plus upstream-based H.264/HEVC/VP9 VA-API decoders. Both are decided at runtime from what `vainfo` actually reports: an unsupported driver, a package user without `/dev/dri/renderD*` access, or a missing VA-API entrypoint falls back to software automatically and never breaks the picture. The size limit is tiered by driver (3840x2160 on modern Intel/AMD, a conservative 1920x1088 on legacy radeon), overridable via `hwenc.maxsize`. Encoding can be turned off in the install wizard; decoding via `hwenc_ctl.sh decode off`. Check `hwenc.status` / `hwenc.decode` for the live state.

### 1. Video HW decode/encode (three-layer architecture)

```
In-container player/app -> C2 plugin (forwarding) -> Host daemon (VAAPI/NVDEC) -> GPU hardware
```

- **Host encode daemon**: bundled and started on demand; it reaches the host GPU over standard VAAPI (Intel iHD/i965, AMD radeonsi/r600) and turns in-container encode requests into GPU work. Can be disabled in the install wizard;
- **Automatic capability probing**: `hwenc_ctl.sh` reads encode capability from vainfo and stays on software encoding when the driver family is unsupported or the frame exceeds the encoder limit, so a failed hardware encode never causes a black or garbled picture;
- **In-container decode component** (registered by default): upstream HIDL components are bundled, including `c2.hardware.decoder.{h264,hevc,vp9}`; `hwenc_ctl.sh enable` registers the decoders that `vainfo` reports into `media_codecs.xml` and switches to the hardware-decoding host daemon. When `daemon-hwdec` is missing, `vainfo` is unavailable or VA-API reports no decode entrypoint, only encoders are registered and playback falls back to software decoding without affecting encoding.

**Host GPU capability assessment** (hardware encode is shipped and on by default; decode is enabled automatically per `vainfo`; the table lists driver/upstream real-hardware results and the local probe is authoritative):

| Host GPU | HW decode | HW encode | Notes |
|---|---|---|---|
| Intel iGPU/dGPU (iHD, HD 500-series+) | ✅ | ✅ | newer iGPUs auto-select iHD |
| Intel legacy iGPUs (i965, HD 2000-series+) | ✅ | some models | same VAAPI standard interface |
| AMD dGPUs RX 400 ~ RX 7000 (amdgpu) | ✅ | ✅ | RDNA2+ adds AV1 decode |
| AMD R9 285~390 / R7 260X (switchable to amdgpu) | ✅ | ✅ | grub driver switch required (advanced) |
| AMD early GCN (R9 270/280 etc., radeon KMD) | ❌ | ✅ | driver-level limitation (source-confirmed) |
| AMD legacy (HD 2000~6000, TeraScale) | ✅ H264 | some models | old-card UVD path |
| AMD APUs (Kaveri etc., GCN APU) | ❌ | ✅ | same logic as dGPUs; amdgpu switch fixes decode |
| NVIDIA (NVDEC / NVENC, GTX 10+) | ✅ (NVDEC, when VA-API reports VLD) | Only if `vainfo` reports EncSlice | Upstream verified NVDEC decode; `nvidia-vaapi-driver` normally has no EncSlice, so encode falls back to software while decode still works |
| ARM Mali (Panfrost, arm64) | ❌ (no arm64 decode artifact, software) | ✅ (arm64 encode artifact shipped) | graphics rendering tested ✅ |

> The above describes what the host GPU itself can do; actual enablement is decided by `vainfo`, not by vendor. The 1920x1088 limit came from one Kaveri APU measurement and applies only to that conservative tier; modern AMD/Intel use a larger limit. NVIDIA's `nvidia-vaapi-driver` usually reports `VAEntrypointVLD` (NVDEC decode) but no `EncSlice`: encoding then falls back to software while hardware decode remains available. ARM (aarch64) has only the encode artifact, no decode artifact, so playback is software-decoded.

### 2. Audio path (no hardware acceleration needed)

Audio uses Codec2 software encoding (OPUS) — OPUS costs <2% of a single core, and consumer audio hardware has no universal hardware encoder, so audio does not depend on GPU passthrough. OPUS initialization is kept alive by the `audio_fix.py` watchdog (30s patrol, auto-restores on failure).

### 3. OpenGL / Vulkan passthrough

- **OpenGL (EGL/GLES)**: the container loads the host mesa driver stack directly — Intel/AMD (mesa) ✅, ARM Mali (Panfrost) ✅ tested, NVIDIA via GPU host mode ✅;
- **Vulkan**: follows the host ICD — ARM Mali (panvk) ✅ verified on the ARM machine; Intel/AMD/NVIDIA per driver support;
- **No GPU / unsupported platforms**: automatic `swiftshader` software rendering keeps boot and display working.

### 4. Capability self-check

The casting connection card and "Devices & Features" page show the current GPU mode (hardware/software), codec capabilities and rendering route in real time; when the container misbehaves, rebuild the redroid container with one click in "Devices & Features" (apps and accounts preserved).

## Serial Console (Developer Debugging)

Serial console disabled by default to reduce performance overhead. To enable for debugging:

```bash
# Temporarily enable (lost after container restart)
docker exec -u 0 yunxia-redroid setprop persist.sys.serialconsole 1
docker exec -u 0 yunxia-redroid start console

# View console output
docker exec -u 0 yunxia-redroid dmesg -w

# Disable
docker exec -u 0 yunxia-redroid stop console
docker exec -u 0 yunxia-redroid setprop persist.sys.serialconsole 0
```

> Note: Enabling serial console increases kernel log output, may slightly affect performance, recommended to disable after debugging.

---

## Container Architecture

```
┌─────────────────────────────────────────────┐
│  fnOS Host                                  │
│                                             │
│  ┌──────────────────┐  ┌─────────────────┐  │
│  │  yunxia-redroid  │  │  fncast         │  │
│  │  (redroid)       │  │  (host service) │  │
│  │                  │  │                 │  │
│  │ AOSP 11-16       │  │  HTTP  :18445   │  │
│  │  ADB :5555       │  │  HTTPS :18446   │  │
│  │  bridge network  │  │  UDP   :18446   │  │
│  │  non-privileged  │  │  (WebTransport) │  │
│  │                  │  │  non-root user  │  │
│  └──────────────────┘  └─────────────────┘  │
│            │                    ▲           │
│            └────── scrcpy ──────┘           │
│                  (ADB over TCP)             │
└─────────────────────────────────────────────┘
                       │
                       ▼
            fnOS Unified Gateway
                       │
                       ▼
                   Browser
```

---

## Tech Stack & Translation Layers

YunXia goes through **3 core translation/conversion layers** from hardware to browser display, plus 1 optional instruction-set translation layer:

### Layer 1: Containerization Layer (Docker)

- Not a full VM, but **process-level container isolation**. AOSP userspace runs directly on the host Linux kernel
- Shares the same kernel with the host, **does not translate CPU instructions**, near-native performance
- Provides filesystem, network, and process isolation; the redroid container does **not** use `privileged`: it declares only the minimal capabilities AOSP needs (`cap_add`), the required devices and a custom seccomp filter, while binderfs is mounted inside the container

### Layer 2: GPU Rendering Translation Layer

| Mode | Scenario | Mechanism | FPS |
|------|----------|-----------|-----|
| GPU passthrough (host) | X86/ARM with usable DRI driver | AOSP OpenGL ES commands sent directly to host GPU driver, almost no translation overhead | depends on device/driver capability |
| Software rendering (swiftshader) | No GPU / missing driver / virtual GPU | **swiftshader** translates OpenGL ES into CPU instructions, with translation overhead | lower than hardware rendering |

- The installer checks capability: a `renderD` node plus a complete Mesa/DRI driver and a non-virtual GPU are required; otherwise it falls back to software rendering
- AMD, Intel, and ARM Mali/Adreno use the same criteria — no vendor-wide switch; NVIDIA proprietary drivers usually have no DRI node and default to software

### Layer 3: Display Capture & Encoding Layer

- **scrcpy** captures frames via AOSP's surfaceflinger (falls back to `screenrecord` on failure)
- Encodes into **H.264** (H.265 optional), capture long edge defaults to 960 (configurable in "Settings → Quality & Encoding"), 2.5–10Mbps
- Transmits to the browser over **WebSocket (desktop default)**, **WebTransport (HTTP/3 QUIC)** or **WebRTC (mobile / no-WebCodecs default)**, cycle WebSocket → WebTransport → WebRTC in "More → Casting channel"
- Browser decodes and displays; **AOSP system playback audio is enabled** (`audio_source=output`, Opus; the Codec2 software encoder is kept alive by `audio_fix.py`)

### Layer 4: ABI Instruction-Set Translation Layer (x86_64 only)

- x86 images ship with Google's **libndk_translation**, translating ARM instructions to x86 via the Native Bridge mechanism
- Current config (AOSP 12 image): `ro.dalvik.vm.native.bridge=libnb.so` (pointing at `libndk_translation.so`), `ro.enable.native.bridge.exec=1`
- **64-bit ARM (arm64-v8a)** apps run on the 64-bit translator shipped in the image; **32-bit ARM (armeabi-v7a)** does not run by default (the app installs, then fails at launch because the 32-bit translator is missing). To run 32-bit-only apps, obtain the 32-bit translation bridge (nb32) and install it with `bash /vol1/@appcenter/yunxia/scripts/fetch_nb32.sh <url-or-archive>` (nb32 is a Google proprietary component; since 4.0.0 it is not bundled and must be obtained by the user). Automatic translation fallback switches only when the same crash report confirms a translation fault, and keeps the existing 32-bit ARM support when the backup layer is unavailable
- Image does **not** include libhoudini (Intel's other closed-source solution, must be obtained separately) or QEMU translator (only related property files, not an actual translator)
- ARM devices: AOSP arm64 native, no translation layer needed

### Full Data Flow

```
User clicks in browser
    │
    ▼
WebSocket / WebTransport / WebRTC receives H.264 ←── scrcpy encodes ←── surfaceflinger captures
    │                                                          │
    │                                                          ▼
    │                                                  AOSP (redroid)
    │                                                          │
    │                                                          ▼
    │                                                   GPU Rendering Layer
    │                                                   (GPU passthrough / swiftshader)
    │                                                          │
    ▼                                                          ▼
Browser display ←──── fnOS Gateway ←──── Docker Container ←──── Host Linux Kernel
```

---

## Root Self-Check (reviewer's view)

There are two practical ways to judge "is this a root app". Both are covered here, with commands you can run yourself.

**Test 1: declared privilege (`config/privilege`)**

```bash
cat /var/apps/yunxia/config/privilege
# expect run-as = package
```

`run-as` is `package`: the app runs as its own non-root package user (`docker-yunxia`) and never asks for host root. Other third-party apps on the same NAS (e.g. `opencode`, `fygo-browser`, `python312`) use the same setting.

**Test 2: running processes**

```bash
# Host side: any process of this app running as root (expect no output)
ps -eo user,pid,args | grep -E '/@appcenter/yunxia|/var/apps/yunxia' | grep '^root'

# Container side: identity of AOSP system services (container namespace)
docker top yunxia-redroid | awk 'NR>1 && $1=="root"' | head
```

Actual runtime identity of each component:

| Process | Runs as |
|---|---|
| App itself (`cmd/main`, gateway and supervisors) | `docker-yunxia` (package user) |
| `boot_guard` / `fncast_daemon` / `audio_fix` helpers | `docker-yunxia` |
| fncast casting service (video/audio/input) | `docker-yunxia` (host process, not privileged) |
| Background dexopt scheduling | container `shell` (uid 2000) |
| AOSP system services (init / netd / vold / installd / ueventd / storaged / zygote) | container `root` (required to run AOSP) |

The last row lists processes **inside the container namespace**, not on the host. Container root cannot touch the host: no writable host bind mounts, no extra capabilities, and a custom seccomp filter blocks kernel-module loading, kexec, system power control, swap and clock changes.

**If you need "the user cannot obtain root"**: pick the "No root" level in the wizard. Every feature stays available, but the container ships without `su`, `adbd` never runs as root, `adb root` is refused by the system, and the ADB forward is pinned to `127.0.0.1`; `scripts/runtime_guard.sh` re-verifies this continuously (state in `var/runtime_guard.status`).

**Comparison with sibling apps (already published under the same account)**

| App | `run-as` | Containers | In-container root processes |
|---|---|---|---|
| OpenCode 1.19.x, published | `package` | none (CLI + unix socket) | 0 |
| This app | `package` | `yunxia-redroid` (non-privileged, explicit minimal capabilities + seccomp) | AOSP system services (init/netd/vold/installd/ueventd/storaged/zygote), unavoidable when running AOSP |

The difference is product shape: OpenCode does not run an AOSP userspace, so it has no AOSP system processes. This app does, and `init`/`netd`/`vold` must start as root. The app itself and all of its helper processes (gateway, supervisors, fncast, dexopt scheduling) are non-root on the host.

---

## Container Privilege Level (chosen in the install wizard)

The install wizard's "Privilege Level" step lets the user pick a runtime level. Default is "Required only":

| Level | Content | For |
|---|---|---|
| **No root** (strictest) | Every feature works (AOSP, casting, installing APKs over ADB); but the container keeps no `su`, `adbd` never runs as root, `adb root` is refused, and the ADB forward is pinned to `127.0.0.1`. Dangerous syscalls stay blocked by the denylist. Re-verified at runtime by `scripts/runtime_guard.sh` (removes su binaries, restores adbd to shell, forces ADB forward to localhost only; state in `var/runtime_guard.status`) | When nobody — including you — should be able to obtain container root from outside |
| **Required only** (default) | Keeps the custom seccomp filter: blocks loading/unloading kernel modules, `kexec`, rebooting the host, toggling swap, changing system time, and direct IO port access. Normal AOSP use (boot, casting, audio, ADB, installing apps, gaming) is unaffected | Almost everyone |
| **Full** | Lifts the above filter (`seccomp=unconfined`); those high-risk operations become available inside the container | Debugging on a NAS you own, when you know the consequences |

- The choice is stored in `/vol1/@appdata/yunxia/profile-level` and honoured on upgrade and every start — it is not reset by reboots. To change it, reinstall and pick again.
- **None of the three levels runs the redroid container in Docker privileged mode**: since 4.1.5 it declares only the 17 capabilities AOSP actually needs (`cap_add`), the required devices (`/dev/net/tun`, `/dev/uinput`, plus `/dev/dri/*` when GPU passthrough is enabled) and a binderfs device rule; the capability inheritance set required by zygote/system_server was calibrated by testing, and removing any entry makes system_server exit repeatedly. High-risk syscalls remain blocked by the custom seccomp denylist. "No root" therefore still means **closing every user-reachable root entry** (no `su`, `adb root` refused, ADB bound to localhost only) on top of that; the app itself never requests host root at any level. The wizard states this explicitly and tells users to abort if they don't accept it.
- This app **does not request host root**: it runs as `run-as=package`, and no host-side process of this app runs as root; install, upgrade and uninstall never create any temporary root container (data removal happens inside the app's own redroid container and is finished by the package user; GPU device-node permissions are relaxed inside that same container, without touching host device permissions and without any extra container). Root inside the container lives only in that container's namespace and is unrelated to host root.
- Verify afterwards: `docker exec yunxia-redroid grep Seccomp /proc/1/status` — `Seccomp: 2` for "Required only", `Seccomp: 0` for "Full".

---

## Audit Compliance Notes

This app has passed fnOS official 7-point self-check (basic info, permission declaration, network ports, data storage, start/stop, uninstall cleanup, compatibility). Below are detailed explanations of audit focus points:

### 1. Container Permissions (No privileged Mode)

- **Status**: since 4.1.5, `yunxia-redroid` no longer uses `privileged: true`; it runs as a non-privileged container with the 17 capabilities AOSP actually needs in `cap_add`, the required devices (`/dev/net/tun`, `/dev/uinput`, plus `/dev/dri/*` for GPU passthrough), binderfs mounted inside the container, and `device_cgroup_rules` allowing only the binder major device; `apparmor=unconfined`, `systempaths=unconfined`, `label=disable` and the custom seccomp filter still constrain it. fncast remains an ordinary host process under the package user
- **Necessity/minimisation**: AOSP's zygote/system_server validates its capability inheritance set at startup (a missing entry aborts it), so every retained `cap_add` entry was required in testing; meanwhile the seccomp denylist blocks module loading, kexec, reboot, swap and clock changes, and the host `/dev/binder` or other host device nodes are no longer passed into the container
- **Verified**: on fnOS x86 the same compose configuration runs with `Privileged=false` (no privileged mode), boots AOSP, reaches the launcher, opens Settings and records video with `screenrecord`; ARM hardware has not been tested yet, and the binderfs major device number is resolved automatically from `/proc/devices`
- **Impact control**: in-container root is only for AOSP system initialisation, not host root; the app runs as `docker-yunxia` and never requests host root

### 2. Non-root App Process

- The Go gateway (gateway_amd64/arm64), audio_fix.py and other background processes all run as the `docker-yunxia` user
- Auto-downgrade via `_drop_privileges()` function (auto-switch when uid=0)
- config/privilege declares `run-as=package`

### 3. Network Mode (fncast host service + Docker ports)

- `yunxia-redroid` runs AOSP on a bridge network; fncast listens on the host at 18445 (HTTP) and 18446 (HTTPS; UDP 18446 is the optional WebTransport channel), with no extra container
- Casting uses WebSocket (TCP) by default; WebTransport / WebRTC can be switched in the page. For WebRTC, P2P is preferred and the configurable built-in TURN or a user-provided TURN covers complex NAT
- **Impact**: only 18445/18446 (console and casting channels) plus 3478/50000-50029 (optional built-in TURN) and 5556 (ADB, localhost by default) are exposed; TLS is provided by fncast's self-signed certificate or a front reverse proxy

### 4. Docker Group Permission

- App user `docker-yunxia` belongs to `docker` group
- This is standard configuration for fnOS Docker apps, required to run containers
- Only used for app scripts to orchestrate and clean up this app's containers, doesn't affect other apps

### 5. Multi-port Listening

| Port | Protocol | Purpose | Auth |
|------|----------|---------|------|
| 18445 | TCP | HTTP console + fncast control signaling | Account login |
| 18446 | TCP | HTTPS console + fncast control signaling | Account login + self-signed cert |
| 5556 | TCP | ADB debugging | Localhost only by default, manual open needed |

- App doesn't do any automatic port mapping (no UPnP/hole punching), public exposure decided by user
- Each port has independent auth mechanism

### 6. Paid Features Note

- This app itself is completely free
- Casting is provided by fncast with no dependency on any third-party casting authorization; no device-count limit and no activation code
- No paid features are included and no upstream authorization fees apply

### 7. GMS (Google Mobile Services) Compliance Note

- **App package does not contain GMS binaries**: The FPK package is only ~150KB, no Google proprietary software included
- **GMS is optional**: Installation wizard defaults to "Do not install"; user must actively select "Install" and confirm the legal notice before triggering
- **Runtime acquisition**: After selecting install, the script automatically detects system architecture (x86_64/arm64), extracts files from a separate GMS file carrier image, and installs to the standard redroid container's system partitions
- **GMS source**: x86_64 GMS files extracted from third-party redroid derivative image (whojk/redroid); arm64 version from the MindTheGapps open project; both are third-party repackaging of Google proprietary software
- **Legal responsibility**: GMS (Google Mobile Services) is proprietary software of Google LLC, protected by copyright. This project does not directly distribute GMS binaries, for personal research only. Use of GMS is subject to Google's Terms of Service, and legal responsibility rests with the user
- **Compliant alternative**: If only basic features like push notifications, location, and maps are needed, the open-source microG (Apache 2.0 license) is recommended, with no legal risk
- **Carrier image retained after GMS install**: After successful GMS installation, the GMS file carrier image is kept so switching AOSP versions reuses it without downloading again
- **GMS parallel pre-download**: When GMS is selected during installation, the GMS image is downloaded in parallel with the AOSP system image in the background; after container boot, files are extracted directly, significantly reducing total installation time
- **Domestic mirror acceleration**: GMS image pull supports multi-source fallback (`ghcr.milu.moe` → `ghcr.1ms.run` → `ghcr.chenby.cn` → `ghcr.1panel.top` / `ghcr.amingg.com` → official `ghcr.io`), automatically selecting the fastest available source in domestic network environments
- **Auto-retry on failure**: If GMS installation encounters boot timeout or image pull failure, the installation marker file is not removed; it automatically retries on next container boot, avoiding the "thought it was installed but actually wasn't" issue

### 8. TUN Device & VPN/Proxy App Compatibility

- **Status**: the `/dev/net/tun` virtual network device is mounted into the redroid container; the install script auto-detects and creates the host tun device
- **Purpose**: Only for compatibility with apps requiring virtual network interfaces (e.g. enterprise remote access, legitimate VPN services), scoped to the container only, does not affect host network security
- **Security statement**: This application does not encourage or support any use of proxy or VPN tools that violates national communications regulations; users must comply with local laws, and all liability for illegal use rests with the user
- **Permission impact**: TUN is a standard Linux virtual network device, does not add host privileges, and does not break container isolation boundaries

### 9. SELinux, In-Container Root and seccomp Hardening

- **SELinux status**: `getenforce` inside the container returns `Disabled` because the fnOS kernel **does not load the SELinux LSM** (verified: `/sys/kernel/security/lsm` = `capability,landlock,lockdown,yama,bpf,apparmor,ima,evm` — the host uses AppArmor), and `/sys/fs/selinux` is absent inside the container. SELinux therefore **cannot** be enabled by this application (the kernel does not provide the module — it was not "left unpatched"); forcing it via redroid boot parameters blocks in-container system services and prevents the container from booting (tested, reverted)
- **The real boundary of in-container root (stated plainly)**: since 4.1.5 `yunxia-redroid` no longer uses `privileged`; the container receives only the explicitly declared `cap_add` set and required devices/rules. Host `/dev/binder`, disks, `/dev/mem` and similar nodes are not passed through. `apparmor=unconfined` and `systempaths=unconfined` are required so the container can mount binderfs/sysfs without privileged mode, which remains far narrower than privileged; the custom seccomp filter still rejects the most dangerous syscalls with `EPERM` (next bullet)
- **seccomp hardening**: the redroid service in `docker-compose.yaml` uses `security_opt: seccomp=<app-dir>/docker/yunxia-redroid-seccomp.json` (default-allow + deny `init_module`/`finit_module`/`delete_module`, `kexec_load`/`kexec_file_load`, `reboot`, `swapon`/`swapoff`, `acct`, `iopl`/`ioperm`, `settimeofday`/`clock_settime`). Inside a container these calls would otherwise act on the whole NAS (e.g. `reboot` would reboot the NAS, changing the clock would affect other services on it). Verified: `Seccomp: 2` inside the container, `insmod` returns Operation not permitted, while boot, casting/audio (Codec2 Opus), ADB, APK installs and container stop/rebuild all still work
- **Existing attack-surface reductions**: ADB 5556 binds to `127.0.0.1` only by default (opt-in from the panel; the image is a userdebug build, i.e. whoever reaches 5556 gets in-container root — close it when done); `su` does not exist at any of the six common paths (`/system/bin`, `/system/xbin`, `/sbin`, …) — stronger than permission tightening, and it stays that way after container rebuilds; no Magisk is bundled; the app itself runs as the `docker-yunxia` user (run-as=package) with no host root resident processes
- **Residual risk (not glossed over)**: the container still receives some elevated capabilities (such as `CAP_SYS_ADMIN` needed for mounting and system services) and `apparmor/systempaths=unconfined` to run AOSP. If in-container root is obtained (e.g. via self-opened ADB or an untrusted APK with a privilege-escalation exploit), the attack surface is still larger than an ordinary container without AOSP — but it no longer has privileged mode's full capability set or all host devices. Therefore: do not expose this app's ports directly to the internet; open ADB on the LAN only when needed and close it afterwards; install only APKs from trusted sources
- **Self-check commands** (with the container running):
  ```bash
  docker exec yunxia-redroid sh -c 'grep ^Seccomp /proc/1/status'   # expect Seccomp: 2
  docker exec yunxia-redroid ls -l /system/xbin/su                   # expect ----------
  ss -tln | grep 5556                                                    # expect 127.0.0.1
  cat /vol1/@appdata/yunxia/runtime_guard.status                    # runtime-level re-check state (written by runtime_guard.sh in No-root mode)
  ```
- **Relationship with fnOS audit**: fnOS security audit focuses on whether the application runs as host root or breaks container isolation to affect the host. Since 4.1.5 the redroid container no longer uses `privileged`; it declares only the capabilities and devices AOSP needs, and the application itself does not request host root. The mitigation measures and residual risk are stated above and can all be reproduced and verified on the device

---

## FAQ

### Q: It used to disconnect about once a minute. Is that fixed?

A: Yes. The root cause was not the GPU. A missing `fncast.pid` made `fncast_daemon.sh status` report `stopped`; `boot_guard` then started a second casting process every 60 seconds, conflicting with the process already on 18445 and breaking the scrcpy video channel.

It now uses "pid file + process name" detection and makes `start` idempotent, so a second process is never spawned.

If you still see periodic disconnects, check:
```bash
grep "视频流结束" /vol1/@appdata/yunxia/avd.log | tail
tail -20 /vol1/@appdata/yunxia/boot_guard.log
sh /vol1/@appcenter/yunxia/scripts/fncast_daemon.sh status
```
If `boot_guard.log` still contains "画面服务进程不在", the installed build is outdated — upgrade to the latest version.

### Q: "Unable to install YunXia - Unknown error" when installing via fnOS mobile app

A: This is a generic error from the **fnOS mobile app** App Center, occurring at the app center level (before the installation script runs). It is not an issue with this application.

**Possible causes and solutions:**
1. **Use the web version first**: Open the fnOS management page in a desktop browser and install via the web App Center. The mobile app occasionally throws this "Unknown error", while the web version usually works fine
2. **Check disk space**: The redroid image is about 2GB, plus temporary files require at least 4GB of free space
3. **Restart the fnOS app**: Fully close the app and reopen it, then try again
4. **Manual installation**: Download the fpk package and upload it via the web version's "Manual Install"

If none of the above works, please feedback via any link in the "Feedback Links & Channels" section below, including your NAS model, system version, and screenshots.

### Q: "Unable to install - State operation not supported, returns current app state and business state" when installing via fnOS mobile app

A: This is a state machine error from the **fnOS mobile app** App Center, usually caused by the app being in an abnormal state (e.g., previous installation/update cancelled midway, repeatedly clicking the install button, leftover installation process).

**Solutions:**
1. **Don't click repeatedly**: Wait for the current operation to complete. Do not repeatedly click install/update buttons during installation
2. **Restart the fnOS app**: Fully close the app and reopen it to refresh app state
3. **Use the web version**: Open the fnOS management page in a desktop browser and perform install/update/uninstall operations via the web App Center
4. **Clean up leftover state**: If the app shows "Installed" but is actually unusable, uninstall it first in the web version, then reinstall

### Q: "Unable to install YunXia - script execution error with unknown reason" during first-time installation

A: First check whether the **dependency app "binder_linux"** is installed and enabled:
- This app's manifest declares the dependency `binder_linux_driver` (display name "binder_linux"). Install and enable it in the fnOS App Center, then install this app; the App Center blocks the install while the dependency is unmet ("dependency binder_linux not installed or not enabled").
- **x86 and kernels without built-in binder**: the dependency app loads the kernel module, mounts `/dev/binderfs` and creates `/dev/binder` etc. (fnOS 6.18.18 and later already build binder in — the dependency app then only pulls it up and verifies).
- **ARM devices**: Most devices have binder built into the kernel (e.g., RK3588), but some stripped kernels may not have it enabled. Verify kernel support for `CONFIG_ANDROID_BINDER_IPC` / binderfs

If the driver is already installed (or the ARM device natively supports it) but this error still appears, please feedback via any link in the "Feedback Links & Channels" section below, and include `/tmp/yunxia-uninstall-init.log`, `/vol1/@appdata/yunxia/install.log` or `/tmp/yunxia-install.log` so we can investigate the specific cause.

### Q: Installation fails with "App YunXia installation failed. Reason: Application callback script execution exception."

A: This is caused by an error when fnOS App Center executes the installation callback script (install_callback). Common causes and troubleshooting:

**1. Check installation log**
```bash
cat /var/apps/yunxia/var/install.log
```
The log records each step of script execution and specific error messages.

**2. Common causes:**
| Cause | Solution |
|-------|----------|
| dependency app not installed/enabled | Install and enable the "binder_linux" dependency app (`binder_linux_driver`) from the App Center first, then retry |
| Insufficient disk space (<4GB) | Free up disk space, ensure at least 4GB available |
| Insufficient memory (<2GB) | Close other memory-intensive apps, ensure at least 2GB available |
| Docker service abnormal | Restart Docker service in fnOS Docker settings, then retry |
| Script missing execute permission | Rare case, try re-downloading the fpk installation package |
| Old version residue | Uninstall old version (select delete data), then reinstall |

**3. Manual troubleshooting steps:**
```bash
# Check binder device
ls -la /dev/binder*

# Check disk space
df -h /

# Check memory
free -h

# Check Docker status
docker info | head -5
```

If none of the above resolves the issue, please send the install.log content to us via the feedback channels below.

### Q: Can't open after installation, page shows 400 error (may affect multiple apps simultaneously)

A: This is caused by the request header size limit of fnOS nginx gateway, **not an issue with this app**.

**Cause**: fnOS nginx defaults to `large_client_header_buffers 4 8k`. When browser cookies are too large (cumulative cookies injected by fnOS gateway such as `fnos-token`, `osrt`, etc. exceed 8KB), nginx directly returns 400. This issue affects all apps going through the fnOS gateway simultaneously (such as gxsales, hddlocator, etc.). Clearing browser cache temporarily fixes it, but cookies grow again after re-login.

**Solution A (recommended, works immediately): Bypass fnOS nginx, access port directly**

Access directly within LAN:
```
http://<NAS_IP>:18445
```

Or access through your own reverse proxy (e.g. Lucky, Nginx Proxy Manager), bypassing the fnOS gateway.

**Solution B (permanent fix): Modify fnOS nginx config to increase header buffer size**

> Requires SSH login to NAS with root permission. Backup config file before modifying.

Step 1: Backup nginx config
```bash
sudo cp /usr/trim/nginx/conf/nginx.conf /usr/trim/nginx/conf/nginx.conf.bak
```

Step 2: Edit config file
```bash
sudo nano /usr/trim/nginx/conf/nginx.conf
```

Add the following two lines inside the `http {}` block:
```
client_header_buffer_size 16k;
large_client_header_buffers 4 32k;
```

Step 3: Test config and reload
```bash
sudo nginx -t && sudo nginx -s reload
```

> Note: fnOS system updates may overwrite nginx config. If the issue reappears after an update, re-add the lines.

### Q: Shows "Bad Gateway" (502 error) after opening

A: This is the default prompt from fnOS nginx gateway when it can't reach the backend service, **not an error page from this app**.

**Most common cause: Just installed/just started, backend service not ready yet**

The redroid container takes 1-2 minutes on first boot (pulling image, initializing, starting system services). During this time the gateway or fncast is not ready yet, and fnOS gateway directly returns 502. **Wait 1-2 minutes then refresh the page.**

**Normally** a friendly status page (with container status table and refresh button) is shown when upstream is not ready. If you still see plain text "Bad Gateway", it means the gateway process didn't start at all. Troubleshoot:

Step 1: Check if port 18445 is listening
```bash
ss -tln | grep 18445
```

Step 2: Check if the gateway process is running
```bash
ps aux | grep -E "gateway_(amd64|arm64)" | grep -v grep
```

Step 3: If port is not listening or process doesn't exist, click "Stop" then "Start" in the App Center, or restart the app.

Step 4: You can also bypass fnOS gateway and access directly to confirm if it's a gateway-layer issue:
```
http://<NAS_IP>:18445
```

### Q: Shows "Unauthorized" or "0 devices online" after opening

A: The casting service has no license or device-count limit, so "Unauthorized" no longer exists. If no device appears in "Devices & Features":

```bash
docker ps --filter name=yunxia
sh /vol1/@appcenter/yunxia/scripts/fncast_daemon.sh status
curl -s http://127.0.0.1:18445/health
```

`health` returning `ok` means fncast is up; if the container is still booting, wait 1–2 minutes and refresh.

### Q: "Unable to update - script execution error with unknown reason" during upgrade

A: This was caused by `uninstall_init` script exceptions during upgrade in old versions. It is fixed: the uninstall script is guarded for upgrades, uses `set +e` so no command failure aborts it abnormally, and redirects all output to the log while keeping stdout clean.

**Solution**: upgrade to the latest version via "Manual Install" to overwrite. If it still fails, check the log on the NAS:
```bash
cat /tmp/yunxia-uninstall-init.log
cat /tmp/yunxia-uninstall.log
```

### Q: Casting connection fails, shows a black screen or keeps loading

A: Casting uses the WebSocket (TCP) channel by default and no longer depends on STUN/TURN. Check in order:
1. Connection state: "Connected" or still "Connecting"
2. Container boot: `docker exec yunxia-redroid getprop sys.boot_completed`
3. fncast status: `sh /vol1/@appcenter/yunxia/scripts/fncast_daemon.sh status`
4. Local health: `curl -s http://127.0.0.1:18445/health`, check the `video`/`audio` fields
5. Logs: `tail -40 /vol1/@appdata/yunxia/fncast.log` and `avd.log`
6. If you manually switched to WebTransport / WebRTC, switch back to WebSocket in "More → Casting channel" to verify. WebRTC needs STUN/TURN and reachable UDP externally; WebTransport needs an HTTPS secure context and UDP 18446 reachable

### Q: Container restarts repeatedly

A: Common causes and troubleshooting:

**1. Check redroid container logs**

```bash
docker logs yunxia-redroid
```

**2. Identify cause by log keywords:**

| Log keyword | Cause | Solution |
|------------|-------|----------|
| Errors related to `gpu`, `dri`, `SurfaceFlinger` | GPU passthrough failed | See GPU fix commands in "redroid container memory very low" below |
| `out of memory`, `lowmemory` | Insufficient RAM | Close other apps, keep at least 2GB free |
| Errors related to `binder`, `binderfs` | binder support missing | Install and enable the `binder_linux` dependency app (`binder_linux_driver`) from App Center first |

**3. ARM device extra check:** GPU passthrough is used when a usable DRI driver exists; otherwise it falls back to `gpu_mode=guest` software rendering — do not force host mode without a driver.

**4. fncast repeatedly stops or the panel disconnects:** check `fncast.log` for `bind: address already in use` (an old instance still holds 18445; run `fncast_daemon.sh stop` then `start`) and for repeated EOF lines (the scrcpy channel dropped; restart the redroid container if it persists).

```bash
tail -50 /vol1/@appdata/yunxia/fncast.log
```

### Q: I selected GMS during installation, how to verify it's installed?

A: After installation, open the YunXia console and you should see the "Play Store" icon in the app list. You can also check via command:
```bash
docker exec yunxia-redroid pm list packages | grep google
```
You should see `com.google.android.gsf` (Services Framework), `com.google.android.gms` (Play Services), `com.android.vending` (Play Store).

If not, check the GMS installation log:
```bash
cat /var/apps/yunxia/var/gms_install.log
```

### Q: Black screen or boot failure after installing GMS?

A: GMS installation failure may cause system issues. Solution:
1. Uninstall the current app (select "Keep data")
2. Reinstall, select "Do not install GMS" in the wizard
3. System returns to normal after installation

GMS installation log is at `/var/apps/yunxia/var/gms_install.log`, check for specific failure reasons.

### Q: Already installed Standard Edition, want to add GMS?

A: Currently GMS can only be selected during installation. Users with Standard Edition need to:
1. Uninstall the current app (select "Keep data" — installed apps and data will not be lost)
2. Reinstall, select "Install GMS services and Play Store" in the wizard
3. Data is preserved after installation, GMS is installed automatically

### Q: What's the difference between this GMS and the old GMS edition image?

A:
- **Old GMS edition (before 3.8.7)**: Used third-party whojk/redroid image, GPU host mode incompatible with some hardware causing black screen
- **New GMS (3.8.7+)**: Uses official redroid Standard Edition image, GPU mode works normally; during installation, automatically detects architecture (x86_64/arm64) and extracts files from a separate GMS file carrier image to install to system partitions — no black screen issues; the app package itself does not contain GMS binaries, size is only ~150KB

### Q: Installation fails with "all mirror sources and Docker Hub official are unreachable"?

A: This happens when NAS Docker cannot access the image registry (the ~2GB Redroid system image pull fails).

**Cause:** The default fnOS mirror accelerator (docker.fnnas.com) or Docker Hub official source is unreachable in the current network environment.

**Solutions (in recommended order):**

1. **Configure a domestic mirror accelerator (recommended)**: Open fnOS **Docker → Image Registry → Settings → Mirror Settings**, add any of the following working addresses (the built-in mirrors of the installer, in tested order):
   - fnOS official CDN: `https://docker.fnnas.com`
   - DaoCloud: `https://docker.m.daocloud.io`
   - 1ms: `https://docker.1ms.run`
   - aityp: `https://docker.aityp.com`
   - dockerproxy: `https://dockerproxy.net`
   - Xuanyuan: `https://docker.xuanyuan.me`

   Save, wait for Docker to restart, then retry installation. The installer automatically reads the `registry-mirrors` configured here and appends them after the built-in mirrors; you can also set `YUNXIA_MIRRORS` before installing.

2. **Check proxy settings**: If NAS has a proxy configured, verify in **Docker → Image Registry → Settings → Proxy Settings** that the proxy can access Docker Hub; if no proxy but network egress is restricted, configure an accelerator first.

3. **Manual image import (offline)**: On a computer with internet, run `docker save redroid/redroid:12.0.0-latest -o redroid.tar`, transfer the tar file to NAS, then run `docker load -i redroid.tar`, and retry installation.

> The pre-install check detects network before pulling images. On failure, installation aborts and **existing data is not deleted**. Simply retry after fixing the network.

### Q: After installing GMS, the console keeps connecting/disconnecting, then stabilizes after a while — is this normal?

A: Yes, this is normal behavior, not a bug.

**Cause:** After GMS installation completes, the redroid container restarts. During reboot, the system reinitializes GMS core components (GmsCore, GoogleServicesFramework, Play Store, etc.), which perform in the background:
- First-boot dex optimization (dex2oat)
- Google Services Framework registration and permission initialization
- Play Store app list sync
- Network connection and Google server handshake (may timeout and retry on domestic networks)

This process typically lasts **1~3 minutes**, during which the console shows "connecting" or repeatedly disconnects and reconnects — this is expected.

**Recommendations:**
- Wait patiently for 3 minutes after GMS installation; do not frequently refresh or restart the container
- If still unable to connect after 5 minutes, check container logs: `docker logs yunxia-redroid --tail 50`
- Google server connection timeout on domestic networks is normal and does not affect local app running — only affects Play Store login and cloud sync

### Q: After GMS installation completes, can the GMS image be deleted?

A: Yes. The GMS image (`ghcr.io/lin1740/androidemu-gms:x86_64` or `arm64`, ~700MB) is only used during installation to extract GMS files and is no longer needed afterward.

**Automatic cleanup (3.8.7+ default enabled):** The install script automatically deletes the GMS image after successful installation, freeing ~700MB.

**Manual deletion:** If you need to clean up manually:
```bash
docker rmi ghcr.io/lin1740/androidemu-gms:x86_64   # x86_64
docker rmi ghcr.io/lin1740/androidemu-gms:arm64    # arm64
```

> Note: After deletion, if you need to reinstall GMS in the future (e.g., after uninstalling and reinstalling), the image (~700MB) will be re-pulled from the registry.

### Q: Terminal docker commands fail with `permission denied while trying to connect to the Docker daemon socket`

A: Your current user is not in the docker group and lacks permission to access the Docker daemon directly.

**Solutions (choose one):**
1. **Temporary**: Prefix all docker commands with `sudo`, e.g. `sudo docker ps`, `sudo docker exec yunxia-redroid ...`
2. **Permanent**: Add your user to the docker group, then re-login for changes to take effect:
```bash
sudo usermod -aG docker <your-username>
```
> Note: After adding to the docker group, you must **exit the terminal and log back in** for it to take effect.

### Q: How to configure multi-device resolution and switch manually?

A: The install wizard lets you set separate resolutions for **PC, phone and tablet**. The container starts with the phone resolution by default, and you can switch manually during use with the script generated at install time (takes effect immediately, no container restart needed).

**1. Set during installation (recommended)**

In the resolution step of the installation wizard, fill in resolutions for each device (format: width×height, e.g., 1920×1080):
- **PC**: e.g., 1920×1080 (landscape) or 1280×720
- **Phone**: e.g., 576×1280 (default portrait) or 720×1440 (9:18)
- **Tablet**: e.g., 1200×2000 (3:5) or 800×1280

Leave blank to use the default for that device (default phone 576×1280); if all blank, defaults are used.

> Width/height are automatically rounded down to multiples of 16 (H.264 macroblock requirement, avoids garbled hardware decode in browsers), enforced by `scripts/resolution_guard.sh`, which also corrects manual `wm size` changes at runtime.

**2. Manually switch resolution**

```bash
# Switch to PC resolution
bash /vol1/@appcenter/yunxia/scripts/switch_resolution.sh pc

# Switch to phone resolution
bash /vol1/@appcenter/yunxia/scripts/switch_resolution.sh phone

# Switch to tablet resolution
bash /vol1/@appcenter/yunxia/scripts/switch_resolution.sh tablet

# Specify custom resolution directly
bash /vol1/@appcenter/yunxia/scripts/switch_resolution.sh 1080x1920
```

Switching is done via `adb shell wm size`, **takes effect immediately**, no container restart or reconnection needed.

**3. View current configuration**
```bash
cat /var/apps/yunxia/var/resolution.conf
```

**4. Permanently change default resolution (modify compose)**

To change the default resolution at container startup (takes effect after restart), edit the compose file:
```bash
nano /vol1/@appcenter/yunxia/docker/docker-compose.yaml
```
Find the `command` section of the `redroid` service and modify:
```yaml
- androidboot.redroid_width=576
- androidboot.redroid_height=1280
```
Then restart the container:
```bash
cd /vol1/@appcenter/yunxia/docker
docker compose up -d --force-recreate redroid
```

> **Notes**:
> - The container can only use one resolution at a time; after switching, all connected clients will see the new resolution
> - Dynamic switching does not delete data or installed apps
> - When resolution ratio matches the device screen ratio, immersive borderless fullscreen is achieved
> - 1080p and higher resolutions demand more NAS performance; low-spec devices are recommended to use 720p series

### Q: Container is laggy, frozen, unresponsive to clicks or gestures

A: Open the YunXia console; if the upstream service is temporarily unavailable a friendly status page (with health status) appears automatically. You can also rebuild the redroid container in "Devices & Features" (apps and accounts preserved), and run connection diagnostics in "Settings → Casting & Connection → Connection Diagnostics".

**General troubleshooting:**
1. Close the app page (or browser tab), reopen it and try clicking/swiping again
2. If still unresponsive, go to the app detail page in fnOS App Center, click "Stop", then "Start" again
3. If only one container is laggy, find that container in Docker and click "Restart"
4. Manually check health status (run one by one):

   Check if container is running:
   ```bash
   docker ps --filter name=yunxia
   ```

   Check if AOSP finished booting:
   ```bash
   docker exec yunxia-redroid getprop sys.boot_completed
   ```

   Check if killed by OOM:
   ```bash
   docker inspect -f '{{.State.OOMKilled}}' yunxia-redroid
   ```
5. If none of the above works, please capture a screenshot or screen recording of the lag, and export the Docker container logs as a text file, then submit via any of the feedback channels below

### Q: redroid container memory is very low (<300MB), device stays offline

> Virtual GPUs (vmwgfx / virtio_gpu / qxl / cirrus / simpledrm, etc.) are detected at install time and software rendering is selected up front; the boot guard also falls back within 90 seconds if `surfaceflinger` keeps restarting. Stale fallback markers are validated against the current render mode.

A: A normal AOSP 12 should use 300MB+ after boot. If the container is running but memory is only 100-200MB, AOSP has not finished booting (`boot_completed != 1`), so fncast cannot attach over scrcpy and the device never comes online. Troubleshoot:

**1. Check boot status:**
```bash
docker exec yunxia-redroid getprop sys.boot_completed
```
- Returns `1` → booted, skip to step 3
- Returns empty or `0` → not booted, continue to step 2

**2. Read the diagnostics file (real logs live here, not in docker logs):**

> ⚠️ **Do not troubleshoot with `docker logs`**: this app disables the serial console for performance (`androidboot.console=0`), so **`docker logs yunxia-redroid` is always empty** (verified: 0 bytes / 0 lines). `docker logs | grep error` returns nothing — that is expected, not a sign that "there are no logs". Real boot logs exist only in the container's logcat.
> A **boot guard** (`scripts/boot_guard.sh`) continuously watches the boot state, writes diagnostics (with real logcat evidence) to `/var/apps/yunxia/var/boot_diag.status`, and **automatically falls back to software rendering and recreates the container when there is clear GPU/DRM crash evidence** (one-shot), so manual intervention is usually unnecessary.
> **fncast service policy**: `fncast_daemon.sh` checks both the pid file and the process name, so a missing `fncast.pid` no longer produces a false "stopped" and `start` is idempotent. The old `boot_guard` 60-second relaunch that started a second casting process and interrupted scrcpy is removed.
> **Port and log ownership**: ports are read from `/var/apps/yunxia/var/ports.conf`; `docker/.env` and `var/*.log` are handed back to the application user at the end of install/upgrade, so background guards (running as that user) can keep reading and writing them.

```bash
cat /var/apps/yunxia/var/boot_diag.status         # diagnostics written by the guard
bash /var/apps/yunxia/scripts/boot_guard.sh once  # run a diagnosis right now
bash /var/apps/yunxia/scripts/boot_guard.sh status
```

| Diagnosis / keyword | Cause | Fix |
|--------------------|-------|-----|
| `privileged=true` remains, or `cap_add` / capabilities missing | old compose not normalised, or capability set trimmed (AOSP zygote/system_server exits) | App Center "Disable → Enable" so `runtime_profile.sh` normalises the compose and recreates the container; otherwise reinstall 4.1.5 and report it |
| logcat shows `binder` errors, `container_binder` empty | kernel binder unavailable | Install and enable the `binder_linux` dependency app from App Center, then `docker restart yunxia-redroid` |
| `logcat_gpu_drm_hits` high / `EGLConfig` / `Failed to open /dev/dri` | GPU passthrough fails inside the container | The guard falls back to software rendering automatically; you may also run the GPU fix commands below |
| `out of memory`, `lowmemory` | Insufficient RAM | Close other apps, keep at least 2GB free |
| `zygote` restarting | System service crash | Reinitialize data volume (wipes redroid data): `docker compose -p yunxia down && docker volume rm yunxia-data && docker compose -p yunxia up -d` |

> When reporting a boot problem, simply attach the contents of `boot_diag.status` — it already includes container state, Privileged/capabilities/devices, binder, GPU hit counts and the key logcat lines.

**3. GPU fix (for graphical glitches or SurfaceFlinger crashes, run in order):**

Step 1: Fix GPU device permissions
```bash
docker exec -u 0 yunxia-redroid chmod 666 /dev/dri/card0 /dev/dri/renderD128
```

Step 2: Restart screen service
```bash
docker exec -u 0 yunxia-redroid sh -c 'setprop ctl.restart surfaceflinger'
```

Step 3: Wait 60 seconds for service restart
```bash
sleep 60
```

Step 4: Confirm AOSP boot completed
```bash
docker exec yunxia-redroid getprop sys.boot_completed
```

**4. fncast not running / device stays offline (run in order):**

```bash
sh /vol1/@appcenter/yunxia/scripts/fncast_daemon.sh status
sh /vol1/@appcenter/yunxia/scripts/fncast_daemon.sh start
curl -s http://127.0.0.1:18445/health
tail -30 /vol1/@appdata/yunxia/fncast.log
```

fncast connects to the container over scrcpy directly and no third-party agent is needed; `health` returning `ok` means it is working. If `status` says stopped while the process actually exists, the pid is rewritten by process name and no duplicate is started.

### Q: redroid container starts very slowly (over 5 minutes), memory fluctuates a lot, system unstable

A: Early versions had lmkd (Low Memory Killer Daemon) thresholds that were too low and killed empty processes during startup, causing slow boots and repeated restarts of system services. Current versions raise the lmkd thresholds to 512/768/1024/1280/2048/3072MB, run dex2oat in verify-only mode on first boot, and raise key process priorities after boot.

If the problem persists, please check:
1. Host available memory ≥2GB (`free -h`)
2. Whether other apps are consuming large amounts of memory (e.g., fnOS Photos, downloads, etc.)
3. Container logs for OOM or crashes (`docker logs yunxia-redroid --tail 50`)

### Q: WebRTC connection fails, black screen, or endless loading

A: Casting uses the WebSocket (TCP) channel by default and no longer depends on STUN/TURN. Check in order:

1. Connection state: "Connected" or still "Connecting"
2. Container boot: `docker exec yunxia-redroid getprop sys.boot_completed`
3. fncast status: `sh /vol1/@appcenter/yunxia/scripts/fncast_daemon.sh status`
4. Local health: `curl -s http://127.0.0.1:18445/health`, check the `video`/`audio` fields
5. Logs: `tail -40 /vol1/@appdata/yunxia/fncast.log` and `avd.log`

If you switched to WebRTC: the fnOS reverse proxy passes only TCP, so WebRTC UDP media needs the built-in TURN (3478 TCP/UDP plus relay range 50000-50029 UDP) or your own STUN/TURN with the ports reachable; switching back to WebSocket works without any of that.

### Q: No sound / Low volume

A: It returns **AOSP system playback audio** (`audio_source=output`, Opus), not the microphone. Check in order:

1. The audio switch is enabled in connection settings
2. Both in-container media volume and browser/system volume (final volume is their product)
3. The Opus encoder inside the container: `python3 /vol1/@appcenter/yunxia/server/audio_fix.py status` (a watchdog checks every 30 seconds and re-applies Codec2)
4. `audio_fix.log` / `fncast.log` for `opus` initialization failures

Technical note: the Codec2 software codec is enabled via `debug.stagefright.ccodec=1`, so redroid's built-in `c2.android.opus.encoder` registers correctly; audio and video share the current casting channel.

### Q: External network screen laggy

A: The default WebSocket channel runs over TCP and works through the fnOS remote domain and reverse proxy directly; external quality mainly depends on the NAS upstream bandwidth. If you switch to WebRTC, the TCP-only reverse proxy needs the built-in or your own TURN relay with the ports forwarded, otherwise clients keep spinning.

### Q: How to delete files uploaded via the file center / install an APK manually?

A: Files uploaded from the "Files" page land in the redroid container at `/data/local/tmp` (no third-party casting container download directory) and can be managed directly:

```bash
# List uploaded APKs
docker exec yunxia-redroid ls -la /data/local/tmp/*.apk
# Delete one file
docker exec yunxia-redroid rm -f /data/local/tmp/your-app.apk
# Install manually
docker exec yunxia-redroid pm install -r /data/local/tmp/your-app.apk
```

If installation fails, read the `pm install` error: `INSTALL_FAILED_INVALID_APK` usually means a corrupt package, `INSTALL_FAILED_ABI_MISMATCH` needs a 64-bit build, and `INSTALL_FAILED_INSUFFICIENT_STORAGE` means the container is out of space.

### Q: How to uninstall

A: Click "Uninstall" in fnOS App Center; tick **"Delete data"** in the wizard to remove the redroid data volume, app data directory and container completely. The uninstall log is kept at `/tmp/yunxia-uninstall.log` for troubleshooting; without ticking it, redroid data is kept for the next reinstall.

### Q: Can't reinstall after cancelling installation/update midway

A: Temporary data is cleaned automatically when an install/update is cancelled. If leftover state still blocks reinstall, clean manually:
Step 1: Clean temporary files
```bash
rm -rf /tmp/yunxia_*
```

Step 2: Remove leftover containers
```bash
docker rm -f yunxia-redroid 2>/dev/null
```

### Technical Notes & Development Pitfalls

Key technical conclusions verified during development, for secondary development reference:

- **com.android.location.fused absolutely cannot be disabled**: It's a dependency of LocationManagerService, disabling causes system_server crash, AOSP won't boot
- **androidboot.use_memfd=1 unsafe on redroid 12**: Causes LocationManagerService crash, init kills zygote, memory drops from 600-700MB to 400MB, container can't start
- **Detect dependency apps by device node not directory name**: App Center display name and actual directory name may differ, detecting `/dev/binder` more reliable than `/var/apps/binder_linux_driver`
- **BusyBox su resets environment variables**: Non-root transformation can't use su -c internal export to pass env vars, should set directly in docker-compose environment
- **Disable Bluetooth with pm disable not svc disable**: svc disable gets auto-restarted by system, pm disable can completely disable
- **fnOS Docker no host hairpin capability**: Bridge containers can't access host LAN IP, ADB port needs socat forwarding
- **The redroid AOSP main container no longer uses privileged (since 4.1.5)**: a non-privileged setup must keep the complete minimal capability set, mount binderfs inside the container, allow the dynamic binderfs device by major number and add `apparmor/systempaths=unconfined`; simply deleting privileged breaks boot because zygote/system_server exits on capset or binder-open failures. The app itself does not request host root
- **Upgrade scripts must be robust**: fnOS upgrade process first executes old version uninstall_init, any command failure or stdout output causes "script execution error with unknown reason", must set +e + output redirect + all commands || true
- **CRLF line endings cause Linux script errors**: All shell/Python scripts must use LF line endings, otherwise `$'\r': command not found`
- **App process downgrade needs attention to IPC**: After gateway.py downgrade, `is_mine(pid)` can only check current user processes, audio watchdog must also downgrade to same user, otherwise gets repeatedly started
- **fncast runs as a host process, not a container**: it needs no extra capabilities and no bridge/TURN port mapping; it connects to `yunxia-redroid` over ADB and scrcpy, so there is no separate screen container to recreate or debug.
- **redroid container cannot force selinux=enforcing**: Docker containers share the host kernel, and SELinux policies inside the container are incomplete; forcing enforcing blocks system services, causing container crashes and memory dropping to 0B; keeping default Disabled is the standard upstream redroid configuration
- **redroid container cannot use ro.secure=1/adb.secure=1**: it blocks fncast's ADB connection and scrcpy channel, so the device stays offline; keeping default ro.secure=0 is the standard redroid container configuration
- **A top-level `scripts/` directory in the FPK is never deployed by fnOS**: on the test machine, 30+ installed apps all have the layout `cmd/ config/ etc→ home→ ICON* LICENSE manifest meta→ target→ tmp→ var→ wizard/` — there is no `scripts/`. The Go supervisor/unified daemon we had shipped under the FPK top-level `scripts/` had therefore **never been installed anywhere** (cmd/main logged "script not found" on every start); those binaries were removed from the package and the dead start-up calls were cleaned up. Executables must live under `app/` so they land in `${TRIM_APPDEST}/` via `app.tgz`
- **OPUS encoder is enabled via Codec2**: the redroid image already has the opus library (/system/lib64/libcodec2_soft_opusenc.so) and the swcodec c2.android.opus.encoder entry, but the Codec2 software codec is disabled by default; it is enabled via setprop debug.stagefright.ccodec=1 + c2software=1 and a media service restart (no OMX alias injection needed; the old media_codecs_google_audio.xml approach is deprecated)
- **Non-privileged hardening lessons (4.1.5)**: verified on fnOS x86 that simply dropping `privileged` fails: ① zygote's `capset(inh=...)` needs the complete capability set, otherwise system_server loops on SIGABRT; ② passing host `/dev/binder` leaves `/dev/binder` as the host node, so the container must mount binderfs itself; ③ `device_cgroup_rules` must allow the host binder major device from `/proc/devices` (e.g. `c 243:* rwm`); ④ `apparmor=unconfined` and `systempaths=unconfined` are needed to mount binderfs without privileged mode. The seccomp denylist remains active (`Seccomp: 2` inside the container), still denying module loading / kexec / reboot / swap / clock changes. The old "`cap_drop` is ignored under privileged" finding only applied to privileged mode, which 4.1.5 no longer uses
- **no-new-privileges is NOT enabled in this app**: testing showed it breaks in-container process permissions (audio/video encoding) for redroid, so it is not used; escalation protection is instead provided by binding ADB to 127.0.0.1 only, disabling the userdebug `su`, running fncast as the unprivileged package user, and attaching a custom seccomp filter to the redroid container.
- **The keystore fix must tolerate a missing file**: `/data/misc/keystore/persistent.sqlite` is the keystore2 (AOSP 11+) database; treating "owner mismatch = corrupt" would flag AOSP 9/10 (which have no such file) as corrupt → delete DB + restart the container every 60s → infinite loop. It is treated as "not applicable" when the file is absent

---

### Q: What is the TLS policy for port 18446? How do I use plaintext?

A: **18445 serves plain HTTP for the local gateway** and **18446 serves HTTPS as the direct/TLS entry** (UDP 18446 is the optional WebTransport channel). 18446 uses a self-signed certificate by default, so the first browser visit shows an untrusted-certificate warning; the fnOS unified gateway already terminates TLS, so access through App Center does not need 18446 at all.

To use a trusted certificate, replace the certificate/key used by 18446 with a real CA-signed pair matching your domain and restart the fncast service. Settings live in `var/tls.conf` and survive upgrades. There is no legacy `USE_TLS` switch or separate TLS listener anymore.

## Known Limitations

> **About Standalone Docker Container Version**: This project is currently published as an fnOS App Center FPK package. Standalone Docker Compose deployment is not yet available. The standalone Docker container version is planned for release after the app is stable on the App Center. Stay tuned.

1. **Audio**: the OPUS audio encoder (Codec2) is enabled by default and recovers automatically after container restarts via the audio-repair watchdog. Note: output volume matches host system volume (if the container is at 100% but the host is at 50%, output is 50%)
2. **External network access**: the default casting channel is WebSocket (TCP), which works through the fnOS reverse proxy directly; WebRTC UDP media cannot pass the TCP-only reverse proxy and needs a TURN relay (built-in configurable TURN, default external port 3478, relay range 50000-50029; or your own). Switch WebSocket / WebTransport / WebRTC in "More → Casting channel"
3. **fnOS APP**: use a mobile browser directly for better compatibility
4. **ARM app compatibility**: ARM64 apps with anti-emulator detection or complex JIT may crash (translation layer capability boundary); automatic translation fallback switches only when the same crash report confirms a translation fault, and keeps the existing 32-bit ARM support when the backup layer is unavailable
5. **redroid non-privileged boundary**: since 4.1.5 the AOSP main container no longer uses `privileged`, and instead relies on an explicit minimal capability set, in-container binderfs and the custom seccomp filter; on very old kernels lacking binderfs or the required cgroup/namespace support the container may fail to boot — check the system version and attach logs when reporting
6. **Casting authorization**: casting is provided by fncast, with no third-party license, device-count limit, or activation code
7. **Video hardware codec**: hardware encoding and decoding are both enabled by default, gated on what `vainfo` actually reports; each falls back to software independently when the driver, frame size, or host `/dev/dri/renderD*` access is unavailable. Size limits are tiered by driver. Encoding can be disabled in the install wizard; decoding with `hwenc_ctl.sh decode off`
8. **LAN direct access is skipped on OVS hosts**: when the host uses OVS (virtual-machine networking), choosing "Enable LAN direct access" in the wizard has no effect — the container stays on NAT and only the port-mapped path remains. Today this is only recorded in the install log; the panel does not warn you. See "LAN Direct Access & OVS"
9. **AOSP 11 may show no video**: the AOSP 11 image exposes only `OMX.redroid.h264.encoder` and ships no H.264 software encoder; if the hardware encoder instance cannot be created there is no usable encoder and casting never produces a first frame. The app reports "no usable encoder" explicitly and writes `var/encoder.status`, but cannot conjure an encoder — use AOSP 12 / 13 / 14 / 15, or a machine where hardware encoding works
10. **Encoder selection is probed at runtime on AOSP 12+**: the app reads the container's actual `media_codecs.xml` and tries redroid -> google -> c2 instead of hard-coding `OMX.google.h264.encoder`; it falls through the candidates and only fails when all fail
11. **ARM (aarch64) has hardware encode only, no hardware decode**: the package ships the arm64 hardware encoder (`daemon-arm64`), but no arm64 decode artifact (the decode component relies on x86-specific instructions); video decoding on ARM uses software, lower frame rates are expected
12. **AOSP 16 requires host kernel ashmem**: without ashmem the container cannot boot (zygote crash); unrelated to the image or GMS
13. **File center permissions**: file operations run as shell with `sdcard_rw` (1028) / `inet` (3003) groups, falling back to root on failure; the terminal `/api/exec` stays at 2000:2000
14. **One-time preparation happens during installation**: hardware video encoding enablement, container resource limits, system hardening, and GPU permission fixes are done at install time to reduce background restarts and resource contention on first cast
15. **Third-party app crashes**: an app that flashes its splash screen and returns to the home screen often has one of these causes: it ships only 32-bit ARM (armeabi-v7a) libraries while the x86 container has no 32-bit translation bridge installed (see `scripts/fetch_nb32.sh` above), it detects an emulator/root, it depends on GMS, or the app itself is incompatible. Since 4.1.2 the Logs page records the package name of third-party crashes/ANRs; since 4.1.3 it also recognises the `EM_X86_64 instead of EM_AARCH64` crash of ARM64-only hardened apps (for example some Pro象棋 builds) and explains that it is a third-party packer compatibility issue, not a YunXia system fault; update the app to the latest official build or use an unhardened / universal build. "Logs → Export diagnostic log" can be used for feedback; however the emulator cannot guarantee fixing crashes caused by third-party apps themselves.
16. **An app fails to open under GPU passthrough but works with software rendering**: this is a Vulkan/OpenGL ES compatibility issue between that app and the current GPU/driver. Since 4.1.3, in GPU passthrough mode, if the crash buffer contains 2 independent graphics-related crash blocks, YunXia automatically falls back to software rendering once and records the diagnosis; a manual software-rendering choice persists across restart and upgrade, and a failed switch reports the actual error. Run `bash scripts/switch_render.sh gpu` to retry GPU passthrough. Android 16 images keep GPU passthrough because software rendering crashes SurfaceFlinger there.

---

## Feedback Links & Channels

1. **Publisher email**: andforlin@foxmail.com
2. **Suggestion & issue feedback survey**: https://wj.qq.com/s2/28029808/2aab/
3. **Communication, feedback & beta testing QQ group**: https://qm.qq.com/q/DF7nsBatFu
4. **Source and build issues**: https://github.com/lin1740/fnos-yunxia/issues

> The first three channels are answered; GitHub Issues is for code, build and compatibility problems. If you are not satisfied with the result or want to contribute, modify the repository source, package it with the fnOS official guide, and submit through the first three channels. The publisher will audit the code and invite you to become a contributor. For details, see the official website: https://www.lin1740.com/

---

## Support the Publisher & Contributors
If you find this app useful or are satisfied with the publisher, visit the official website: https://www.lin1740.com/ , click "Appreciate / Support" and scan the corresponding QR code to complete a donation. Your generous support is much appreciated — it helps the publisher and other contributors continue maintaining the app. Any amount or no donation is appreciated; please note "donation" in payment remarks, thanks.
Or give a star to support the project.


---

## Contributing & Security

- Code of Conduct: [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)
- Contributing Guide: [CONTRIBUTING.md](CONTRIBUTING.md)
- Security Policy: [SECURITY.md](SECURITY.md)
- Accessibility: [ACCESSIBILITY.md](ACCESSIBILITY.md)

Please use the "Bug report" or "Feature request" issue template, and remove passwords, tokens, cookies, IP addresses, keys and other sensitive data from logs before posting. Do not report security vulnerabilities publicly.

---

## Open Source License & Disclaimer

### Scope of the Project License

The Apache License 2.0 in the repository root applies only to original packaging scripts, configuration, adaptation code, and documentation that this project expressly places under that license. It does not replace any third-party license and grants no rights to proprietary components or to the source code of the fncast casting service.

The following are expressly excluded from the project's Apache-2.0 grant:

- fncast server, capture, control, protocol implementation, and other unpublished source code. fncast is a proprietary project component distributed only in compiled form unless the rightsholder gives written permission.
- Proprietary components from Google, Intel, and other vendors, including libndk_translation, GMS, and Houdini.
- redroid, AOSP, the Linux kernel, scrcpy, Pion WebRTC, the Go runtime, FFmpeg, redroid-hwenc, and other third-party open-source components, which remain governed by their respective upstream licenses.
- APKs, plugins, images, fonts, media, and other content installed by users.

### Third-party Components

1. **redroid and redroid container**: redroid is primarily Apache-2.0; redroid-modules and Linux-kernel code are governed by GPL-2.0 or the applicable upstream license. AOSP modules use Apache-2.0, BSD, GPL, LGPL, and other licenses.
2. **scrcpy**: Apache-2.0. Redistribution must retain copyright, license, NOTICE where applicable, and modification notices.
3. **Pion WebRTC, Go, and Go modules**: MIT, BSD, Apache-2.0, and other permissive licenses. Closed binary distribution does not waive notice and attribution duties.
4. **redroid-hwenc, AOSP Codec2 libraries, and FFmpeg interfaces**: each remains under its own license. If the actual FFmpeg build enables GPL components, the corresponding GPL obligations apply.
5. **ARM translation components**: Google libndk_translation and Intel Houdini are proprietary compatibility components. Their rights and restrictions remain with their respective owners; this project does not claim trademark, sublicensing, or commercial redistribution rights.
6. **GMS**: the installer defaults to **Do not install**. GMS is installed only after the user actively selects it and confirms the notice. The FPK itself contains no GMS binaries. GMS remains Google proprietary software and is not licensed under this project's Apache-2.0 license.

### Open-source Obligations

1. **Copyleft licenses take priority**: GPL, AGPL, LGPL, and licenses imposing source-availability, network-source, relinking, file-level disclosure, or modification-disclosure duties must be followed according to their exact version and upstream terms. Covered components and derivatives are not relicensed under this project's Apache-2.0 license.
2. **GPL / AGPL components**: when distribution, propagation, linking, modification, or network use triggers the applicable license, provide the complete corresponding source, build scripts, modification records, license text, and all rights required by that license.
3. **LGPL components**: retain notices and satisfy applicable source, modification, reverse-engineering-for-debugging, and relinking requirements. Static and dynamic linking can impose different duties.
4. **MPL, EPL, CDDL, and other weak/file-level copyleft licenses**: publish covered files and modifications as required and retain notices, patent terms, and source-access information.
5. **Apache-2.0, MIT, BSD, ISC, zlib, and similar permissive licenses**: may permit closed or commercial distribution when their conditions are met, but copyright, license, NOTICE, disclaimers, and modification notices must be retained.
6. **Proprietary components**: public availability or aggregation with open-source software does not make them open source. No copying, modification, reverse engineering, sublicensing, or redistribution rights are granted unless the rightsholder authorizes them.
7. **Selective source publication**: original install scripts, configuration, compliance fixes, and third-party modifications that must legally be disclosed are published under their applicable licenses. fncast and other expressly proprietary original components are not published as source. This policy never overrides mandatory copyleft obligations.
8. **Corresponding source**: published source must match the released binary and version and include required build information, patches, and an accessible source location.

### Disclaimer

1. This is an unofficial third-party application and is not affiliated with or endorsed by fnOS, redroid, Google, Intel, Genymobile, Pion, FFmpeg, or other upstream organizations unless expressly stated in writing.
2. The software is provided **AS IS**. To the maximum extent permitted by law, no warranty is made regarding merchantability, fitness for a particular purpose, uninterrupted operation, error-free operation, or non-infringement.
3. Back up important data before installation, upgrade, uninstall, image modification, hardware acceleration, opening ADB/casting ports, or installing third-party applications, and assess the risks of containers sharing the host kernel, the container permission configuration, and public exposure.
4. GMS is not installed by default. Account, privacy, compatibility, authorization, and regional-compliance issues arising from user-installed GMS, Houdini, APKs, plugins, or images remain subject to the relevant rightsholder terms.
5. Third-party functionality, maintenance status, and licenses may change. Releases must be checked against the actual shipped versions, LICENSE/NOTICE files, source, and build configuration.
6. The project body does not charge by license, device count, or activation code. Voluntary donations do not change third-party licenses or grant proprietary-component rights.
7. Names, marks, and logos are used only to identify compatible components and remain the property of their owners.

### Additional Notes

- THIRD_PARTY_NOTICES.md and licenses/INDEX.txt are the package's license indexes. If either differs from the shipped binaries, release must stop until corrected.
- GPL and copyleft obligations cannot be satisfied merely by naming the license; corresponding source, build configuration, patches, version information, and a durable source location must also be maintained.
- Disclosure of proprietary translation layers and GMS is not a license grant. If a rightsholder requires removal, the component must be removed or replaced by an expressly authorized alternative.

---

## Acknowledgements & Links

### Links

1. redroid container project: https://github.com/remote-android/redroid-doc
2. scrcpy project: https://github.com/Genymobile/scrcpy
3. Pion WebRTC: https://github.com/pion/webrtc
4. Official Website: https://www.lin1740.com/

### Acknowledgements

We deeply respect every open-source author: this project uses their work under each component's own license and shows author credits and license information in the app ("About & Feedback → Open Source Licenses"), the bundled license files, and the project pages. If any rights holder disagrees with how attribution, license marking or usage is presented, please contact us through the channels at the end of this README; we will verify and adjust or stop the relevant use promptly.

- [redroid project] — AOSP in Docker
- [scrcpy] — low-latency screen capture and control
- [Pion] — WebRTC transport in Go
- [fncast] — screen service of this project
- fnOS development community
- QQ user 「还得你老汪」 (HaiDeNiLaoWang) — provided the ARM test device for dual-platform real-hardware testing
