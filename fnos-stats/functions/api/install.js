// POST /api/install
// 请求体：{ "id": "<64位十六进制匿名ID>", "version": "4.0.6", "platform": "fnos" }
// 响应成功：{ "ok": true, "rank": 123 }
//
// 去重口径：uid 由客户端根据 /etc/machine-id（或兜底 install_id）加盐哈希得到。
// 同一台飞牛 NAS 无论卸载重装、升级多少次，uid 不变；数据库 uid UNIQUE 约束保证只计一次。
import { jsonResponse, isValidUid, sanitizeVersion, readJsonBody } from '../_lib.js';

export async function onRequestPost(context) {
  const { request, env } = context;
  if (!env || !env.DB) return jsonResponse({ ok: false, error: 'unavailable' }, 503);

  const ct = (request.headers.get('Content-Type') || '').toLowerCase();
  if (!ct.includes('application/json')) return jsonResponse({ ok: false, error: 'bad_request' }, 400);
  if ((request.headers.get('X-Yunxia-Install') || '') !== '1') return jsonResponse({ ok: false, error: 'bad_request' }, 400);

  let body;
  try {
    body = await readJsonBody(request, 1024);
  } catch (_) {
    return jsonResponse({ ok: false, error: 'bad_request' }, 400);
  }

  const uid = typeof body.id === 'string' ? body.id.trim().toLowerCase() : '';
  if (!isValidUid(uid)) return jsonResponse({ ok: false, error: 'bad_request' }, 400);
  const version = sanitizeVersion(body.version);
  const now = Date.now();

  try {
    // 兼容尚未执行 schema 升级的 D1：首次请求时懒建当前版本表。
    await env.DB.prepare(
      'CREATE TABLE IF NOT EXISTS user_versions (uid TEXT PRIMARY KEY, version TEXT NOT NULL DEFAULT \'unknown\', updated_at INTEGER NOT NULL)'
    ).run();
    const saveVersion = async () => {
      await env.DB.prepare(
        'INSERT INTO user_versions (uid, version, updated_at) VALUES (?, ?, ?) ' +
        'ON CONFLICT(uid) DO UPDATE SET version = excluded.version, updated_at = excluded.updated_at'
      ).bind(uid, version, now).run();
    };
    const existing = await env.DB.prepare('SELECT rank FROM users WHERE uid = ?').bind(uid).first();
    if (existing && existing.rank > 0) {
      await saveVersion();
      return jsonResponse({ ok: true, rank: existing.rank, existing: true });
    }
    try {
      await env.DB.prepare(
        'INSERT INTO users (uid, created_at, first_version) VALUES (?, ?, ?)'
      ).bind(uid, now, version).run();
      await saveVersion();
    } catch (err) {
      // 并发重复上报：另一个请求已经插入，回读同一个序号即可。
      const again = await env.DB.prepare('SELECT rank FROM users WHERE uid = ?').bind(uid).first();
      if (again && again.rank > 0) {
        await saveVersion();
        return jsonResponse({ ok: true, rank: again.rank, existing: true });
      }
      throw err;
    }
    const row = await env.DB.prepare('SELECT rank FROM users WHERE uid = ?').bind(uid).first();
    if (!row || !(row.rank > 0)) return jsonResponse({ ok: false, error: 'unavailable' }, 500);
    return jsonResponse({ ok: true, rank: row.rank });
  } catch (err) {
    console.error('install handler error', err && err.message ? err.message : err);
    return jsonResponse({ ok: false, error: 'unavailable' }, 500);
  }
}

export async function onRequest(context) {
  if (context.request.method === 'POST') return onRequestPost(context);
  return jsonResponse({ ok: false, error: 'method_not_allowed' }, 405, { Allow: 'POST' });
}