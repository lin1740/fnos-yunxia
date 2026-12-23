-- 云匣匿名安装统计 —— Cloudflare D1（SQLite）数据库结构
-- 部署前/后执行：
--   npx wrangler d1 execute yunxia-stats --file=./schema.sql --remote

CREATE TABLE IF NOT EXISTS users (
  rank INTEGER PRIMARY KEY AUTOINCREMENT,
  uid TEXT NOT NULL UNIQUE,
  created_at INTEGER NOT NULL,
  first_version TEXT NOT NULL DEFAULT 'unknown'
);

CREATE INDEX IF NOT EXISTS idx_users_created_at ON users(created_at);

-- 当前版本记录：每台 NAS 一行，升级后由新版客户端更新，用于后台查看当前版本分布。
CREATE TABLE IF NOT EXISTS user_versions (
  uid TEXT PRIMARY KEY,
  version TEXT NOT NULL DEFAULT 'unknown',
  updated_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_user_versions_updated_at ON user_versions(updated_at);

-- 仅保存加盐哈希后的 IP，用于管理端登录限速；不保存原始 IP。
CREATE TABLE IF NOT EXISTS login_attempts (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ip_hash TEXT NOT NULL,
  ts INTEGER NOT NULL,
  ok INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_login_attempts_ip_ts ON login_attempts(ip_hash, ts);