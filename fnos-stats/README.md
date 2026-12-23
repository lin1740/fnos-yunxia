# 云匣匿名安装统计后台（fnos-stats）

用于「关于与反馈 → 你是第几位用户」的匿名统计后台。

- **架构**：Cloudflare Pages（静态管理页 + Functions API）+ **Cloudflare D1（SQLite 持久化数据库）**
- **建议域名**：`fnos.lin1740.com`（独立 Pages 项目，**不要**复用 `www.lin1740.com` 的 Pages 项目）
- **客户端**：云匣 4.0.6 起在后台静默上报匿名 ID，关于页只显示序号
- **持久化**：数据写入 D1，刷新页面、重新部署、重建 Pages 都不会归零
- **隐私**：只上报匿名 ID 与版本号；不收集账号、手机号、投屏内容、原始 `machine-id` 或原始 IP

---

## 一、目录结构

```
fnos-stats/
├─ functions/
│  ├─ _lib.js                    # 公共工具：PBKDF2 校验、签名会话、Cookie、响应头
│  └─ api/
│     ├─ install.js              # POST /api/install            客户端上报/去重/分配序号
│     ├─ admin-login.js          # POST /api/admin-login        管理员登录（限速）
│     ├─ admin-logout.js         # POST /api/admin-logout       退出登录
│     └─ admin-stats.js          # GET  /api/admin-stats        总览数据（需登录）
├─ public/
│  ├─ index.html                 # 公开占位页（不暴露任何管理入口）
│  ├─ style.css
│  ├─ robots.txt                 # 禁止搜索引擎抓取
│  ├─ _headers                   # 安全响应头 / CSP / 禁止缓存
│  ├─ _routes.json               # 仅 /api/* 走 Functions，其余走静态资源
│  └─ admin/                     # 管理总览页（/admin/，不在公开页放链接）
│     ├─ index.html
│     ├─ style.css
│     └─ app.js
├─ scripts/hash-password.mjs     # 生成密码哈希 / 会话密钥
├─ schema.sql                    # D1 建表语句
└─ package.json
```

---

## 二、部署步骤（Cloudflare Dashboard，推荐）

### 1. 创建 D1 数据库并建表

在 Cloudflare Dashboard → **Storage & Databases → D1** 新建数据库，名称建议 `yunxia-stats`。

然后在本目录执行（本机需已登录 Cloudflare，`npx wrangler login`）：

```powershell
cd fnos-stats
npx wrangler d1 execute yunxia-stats --file=./schema.sql --remote
```

建出两张表：`users`（序号、匿名 uid、首次安装时间、首次安装版本）和 `login_attempts`（登录限速审计，只有加盐 IP 哈希）。

### 2. 创建独立的 Pages 项目

Cloudflare Dashboard → **Workers & Pages → Create → Pages → Connect to Git**：

- 选择本仓库（`lin1740/fnos-yunxia`）
- **Root directory（根目录）**：`fnos-stats`
- **Build command（构建命令）**：留空（或 `exit 0`）
- **Build output directory（输出目录）**：`public`
- 部署后会同时发布 `functions/` 里的 Pages Functions

> 注意：不要把这个项目和 `www.lin1740.com` 使用的 Pages 项目混在一起。
> 如果直接拖拽上传纯静态文件，`functions/` 不会生效，必须使用 Git 连接或 Wrangler 部署 Functions。

### 3. 绑定 D1 数据库

Pages 项目 → **Settings → Bindings → Add → D1 database**：

- **Variable name**：`DB`（必须与代码一致，大小写敏感）
- **D1 database**：`yunxia-stats`
- 环境：Production（建议 Preview 也加）

### 4. 配置管理员账号与密钥（全部通过环境变量注入，仓库里不要写死）

先生成：

```powershell
cd fnos-stats
node scripts/hash-password.mjs "你的强密码（至少 12 位）"
node scripts/hash-password.mjs --secret
```

在 Pages 项目 → **Settings → Variables and Secrets** 添加：

| 变量名 | 类型 | 值 |
| --- | --- | --- |
| `ADMIN_USER` | 文本 / 加密 | 管理员用户名（不要用 `admin` 这类常见名更稳妥） |
| `ADMIN_PASSWORD_HASH` | **加密 Secret** | 上一步生成的 `pbkdf2_sha256$100000$...` |
| `SESSION_SECRET` | **加密 Secret** | 上一步生成的 64 位十六进制随机串 |

保存后**重新部署一次**，绑定和环境变量才会生效。

### 5. 绑定自定义域名

Pages 项目 → **Custom domains → Set up a custom domain**，输入：

```
fnos.lin1740.com
```

Cloudflare 会自动加 DNS 记录（CNAME 指向该 Pages 项目）。保持 `www.lin1740.com` 指向原来的 Pages 项目不变。

> 云匣 4.0.6 内置的上报地址是 `https://fnos.lin1740.com/api/install`。
> 如果最终使用其他子域名，需要修改 `yunxia-4.0.6/yunxia_all_4.0.6/app/server/user_rank.go` 里的 `userRankDefaultURL` 后重新编译打包；需要临时改地址时也可在 NAS 上设置环境变量 `YUNXIA_STATS_URL`，但不建议长期依赖。

### 6. 上线后自测

```powershell
# 第一次上报：应返回 {"ok":true,"rank":1}（数字以实际库为准）
$body = '{"id":"' + ('a' * 64) + '","version":"4.0.6","platform":"fnos"}'
curl.exe -sS -X POST https://fnos.lin1740.com/api/install `
  -H "Content-Type: application/json" -H "X-Yunxia-Install: 1" -d $body

# 同一个 ID 再报一次：应返回相同 rank，不会 +1
curl.exe -sS -X POST https://fnos.lin1740.com/api/install `
  -H "Content-Type: application/json" -H "X-Yunxia-Install: 1" -d $body
```

管理总览页：浏览器打开 `https://fnos.lin1740.com/admin/`，用上面设置的用户名密码登录。
刷新页面后数据仍在；如果显示 0 或报错，依次检查：D1 绑定变量名是否为 `DB`、`schema.sql` 是否已在 `--remote` 执行、三个环境变量是否已保存并重新部署。

> 测试产生的假记录可在 D1 控制台手动删除（例如 `DELETE FROM users WHERE uid = 'aaaa...';`），生产环境不要随意清表。

---

## 三、统计口径与去重

- **一台飞牛 NAS = 一位用户**。
- 匿名 ID：优先读取 `/etc/machine-id`，加固定盐做 SHA-256；读取不到时使用应用数据目录中随机生成并持久化的 `install_id` 兜底。原始标识永不上报。
- 客户端把匿名 ID 和当前版本 POST 到 `/api/install`；后端：
  - 先按 `uid` 查 `users`，已存在返回原有序号，并把当前版本写入 `user_versions`（升级后版本变化时由客户端再报一次）；
  - 不存在则插入 `users`，`rank` 由数据库自增分配，`uid UNIQUE` 约束保证并发也不会重复计数；
  - 返回 `{ok:true, rank:N}`。
- 4.1.5 起，旧版本升级上来的设备没有 `.stats_eligible` 也会补报一次；客户端拿到序号后缓存到 `user_rank.json`，只有版本变化时才再次上报当前版本。
- 管理后台包含「当前版本分布」「最近版本更新」「首次安装版本分布」「最近登记」；当前版本表缺失时 Functions 会在首次请求时自动 `CREATE TABLE IF NOT EXISTS`，无需中断服务。
- 断网或后端异常：上报失败只写日志提示（限频），**不影响投屏与任何其他功能**；后台协程每 5 分钟重试，打开「关于与反馈」页也会主动唤醒重试。成功即缓存序号并停止重试；重试请求由后端按 `uid` 去重。
- 从未成功上报时，关于页显示「暂未统计（联网后自动补报）」。

---

## 四、安全设计（重要）

### 已有保护

1. **管理端登录**：用户名 + 密码；密码只存 PBKDF2-HMAC-SHA256（100000 次迭代，Cloudflare Workers Web Crypto 上限，随机盐）；仓库不含明文密码。
2. **会话 Cookie**：`HttpOnly + Secure + SameSite=Strict`，HMAC-SHA256 签名并带 12 小时过期时间，不能伪造、JS 读不到。
3. **防爆破**：同一 IP 15 分钟内失败 8 次锁定 15 分钟；失败记录只保存 `HMAC(IP)`，不保存原始 IP。
4. **接口最小化**：管理接口全部返回 `Cache-Control: no-store`、`X-Robots-Tag: noindex`、CSP、`X-Frame-Options: DENY`；统计接口不返回匿名 ID 或 IP。
5. **上报校验**：只接受 `POST`、JSON、`X-Yunxia-Install: 1`、64 位十六进制 ID 和合法版本号；数据库层 `uid UNIQUE` 去重。
6. **页面加固**：`robots.txt` 禁止抓取、公开页不出现管理入口链接、静态页 CSP 禁止外部脚本与内联脚本。

### 必须由你在 Cloudflare 侧开启的保护（代码无法代替）

URL 隐藏不是安全边界。即使仓库公开、别人猜到 `/admin/`，也应让他过不了下面两层：

1. **Cloudflare Access（Zero Trust，强烈建议）**
   - Cloudflare Dashboard → Zero Trust → Access → Applications → Add self-hosted application；
   - 应用域名：`fnos.lin1740.com`；
   - 路径保护：`/admin/*` 和 `/api/admin*`（覆盖登录、退出、统计接口）；
   - 策略：只允许你本人的邮箱（One-time PIN 或邮箱验证码），其他人一律拒绝。
   - 访问时先打开 `https://fnos.lin1740.com/admin/` 完成 Access 验证，再输入后台用户名密码。
2. **WAF 限速与机器人防护**
   - Security → WAF → Rate limiting rules：
     - `/api/install`：例如每 IP 每分钟 30 次（套餐不支持时改用 Bot Fight Mode / 自定义规则）；
     - `/api/admin-login`：例如每 IP 每分钟 10 次，超过则 Block 或 Managed Challenge；
   - Security → Bots：开启 **Bot Fight Mode**（免费套餐可用）；
   - 如遇明显恶意刷量，可在 Cloudflare 临时开启 Under Attack Mode，或在 Dashboard 删除被刷出来的异常序号记录。
3. **账号口令**
   - 管理密码 12 位以上，不要和 NAS/邮箱/其他站点复用；
   - 怀疑泄露时立即更换 `ADMIN_PASSWORD_HASH` 并更换 `SESSION_SECRET`（后者会让所有已登录会话立即失效）。

> 说明：公共上报接口必须让云匣客户端在无登录态下访问，因此无法做到「绝对不被刷」。现有方案用去重保证正常用户不重复计数，用 Cloudflare WAF/限速/Bot 防护压低恶意刷量，统计数字请结合异常时的人工核查。

---

## 五、本地语法检查

```powershell
cd fnos-stats
node --check functions/_lib.js
node --check functions/api/install.js
node --check functions/api/admin-login.js
node --check functions/api/admin-logout.js
node --check functions/api/admin-stats.js
node --check public/admin/app.js
node --check scripts/hash-password.mjs
```