// GET /api/admin-stats —— 管理总览数据（必须已登录，否则 401）。
// 只返回聚合统计和最近记录（序号 / 首次安装时间 / 首次安装版本），不返回匿名 ID 或 IP。
import { jsonResponse, isAdmin } from '../_lib.js';

const CN_OFFSET_MS = 8 * 3600 * 1000;
const DAY_MS = 86400 * 1000;

export async function onRequestGet(context) {
  const { request, env } = context;
  if (!env || !env.DB) return jsonResponse({ ok: false, error: 'unavailable' }, 503);
  if (!(await isAdmin(request, env))) return jsonResponse({ ok: false, error: 'unauthorized' }, 401);

  try {
    const now = Date.now();
    const dayStart = Math.floor((now + CN_OFFSET_MS) / DAY_MS) * DAY_MS - CN_OFFSET_MS;
    await env.DB.prepare(
      'CREATE TABLE IF NOT EXISTS user_versions (uid TEXT PRIMARY KEY, version TEXT NOT NULL DEFAULT \'unknown\', updated_at INTEGER NOT NULL)'
    ).run();

    const totalRow = await env.DB.prepare(
      'SELECT COUNT(*) AS total, COALESCE(MAX(rank), 0) AS max_rank FROM users'
    ).first();
    const todayRow = await env.DB.prepare(
      'SELECT COUNT(*) AS c FROM users WHERE created_at >= ?'
    ).bind(dayStart).first();
    const weekRows = await env.DB.prepare(
      "SELECT date(CAST((created_at + 28800000) / 1000 AS INTEGER), 'unixepoch') AS day, COUNT(*) AS c " +
      'FROM users WHERE created_at >= ? GROUP BY day ORDER BY day'
    ).bind(dayStart - 6 * DAY_MS).all();
    const versionRows = await env.DB.prepare(
      'SELECT first_version AS version, COUNT(*) AS c FROM users GROUP BY first_version ORDER BY c DESC, version ASC LIMIT 12'
    ).all();
    const currentVersionRows = await env.DB.prepare(
      'SELECT COALESCE(v.version, u.first_version) AS version, COUNT(*) AS c ' +
      'FROM users u LEFT JOIN user_versions v ON v.uid = u.uid ' +
      'GROUP BY COALESCE(v.version, u.first_version) ORDER BY c DESC, version ASC LIMIT 12'
    ).all();
    const recentUpdateRows = await env.DB.prepare(
      'SELECT u.rank, u.first_version, v.version AS version, v.updated_at ' +
      'FROM user_versions v JOIN users u ON u.uid = v.uid ORDER BY v.updated_at DESC LIMIT 20'
    ).all();
    const trackedRow = await env.DB.prepare(
      'SELECT COUNT(*) AS c FROM user_versions'
    ).first();
    const recentRows = await env.DB.prepare(
      'SELECT rank, created_at, first_version FROM users ORDER BY rank DESC LIMIT 20'
    ).all();

    const weekMap = new Map();
    for (const r of (weekRows.results || [])) weekMap.set(r.day, Number(r.c) || 0);
    const week = [];
    for (let i = 6; i >= 0; i--) {
      const day = new Date(dayStart - i * DAY_MS + CN_OFFSET_MS).toISOString().slice(0, 10);
      week.push({ day, count: weekMap.get(day) || 0 });
    }
    const versions = (versionRows.results || []).map((r) => ({
      version: r.version || 'unknown',
      count: Number(r.c) || 0,
    }));
    const currentVersions = (currentVersionRows.results || []).map((r) => ({
      version: r.version || 'unknown',
      count: Number(r.c) || 0,
    }));
    const recentUpdates = (recentUpdateRows.results || []).map((r) => ({
      rank: Number(r.rank) || 0,
      firstVersion: r.first_version || 'unknown',
      version: r.version || 'unknown',
      updatedAt: Number(r.updated_at) || 0,
    }));
    const recent = (recentRows.results || []).map((r) => ({
      rank: Number(r.rank) || 0,
      createdAt: Number(r.created_at) || 0,
      firstVersion: r.first_version || 'unknown',
    }));

    return jsonResponse({
      ok: true,
      total: Number(totalRow && totalRow.total) || 0,
      maxRank: Number(totalRow && totalRow.max_rank) || 0,
      today: Number(todayRow && todayRow.c) || 0,
      week,
      versions,
      currentVersions,
      recentUpdates,
      trackedVersions: Number(trackedRow && trackedRow.c) || 0,
      recent,
      serverTime: now,
    });
  } catch (err) {
    console.error('stats handler error', err && err.message ? err.message : err);
    return jsonResponse({ ok: false, error: 'unavailable' }, 503);
  }
}

export async function onRequest(context) {
  if (context.request.method === 'GET') return onRequestGet(context);
  return jsonResponse({ ok: false, error: 'method_not_allowed' }, 405, { Allow: 'GET' });
}