(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);
  let refreshTimer = null;

  const loginView = $('loginView');
  const dashView = $('dashView');
  const loginForm = $('loginForm');
  const loginBtn = $('loginBtn');
  const loginMsg = $('loginMsg');
  const dashMsg = $('dashMsg');

  const errText = {
    invalid_credentials: '用户名或密码错误',
    too_many_attempts: '尝试次数过多，请 15 分钟后再试',
    server_not_configured: '后台尚未配置管理员账号、密码哈希或会话密钥',
    unauthorized: '登录已过期，请重新登录',
    unavailable: '服务暂时不可用，请稍后重试',
    bad_request: '请求格式不正确',
  };

  function message(el, text) {
    el.textContent = text || '';
  }

  function showLogin(msg) {
    dashView.hidden = true;
    loginView.hidden = false;
    message(loginMsg, msg || '');
    $('password').value = '';
    if (refreshTimer) {
      clearInterval(refreshTimer);
      refreshTimer = null;
    }
  }

  function showDash() {
    loginView.hidden = true;
    dashView.hidden = false;
    message(loginMsg, '');
    if (!refreshTimer) refreshTimer = setInterval(loadStats, 60000);
  }

  function formatTime(ms) {
    if (!ms) return '—';
    try {
      return new Date(ms).toLocaleString('zh-CN', { timeZone: 'Asia/Shanghai', hour12: false });
    } catch (_) {
      return new Date(ms).toLocaleString();
    }
  }

  function cell(text) {
    const td = document.createElement('td');
    td.textContent = text;
    return td;
  }

  function renderWeek(days) {
    const box = $('weekList');
    box.replaceChildren();
    if (!days.length) {
      const p = document.createElement('p');
      p.className = 'empty';
      p.textContent = '暂无数据';
      box.appendChild(p);
      return;
    }
    const max = Math.max(1, ...days.map((d) => Number(d.count) || 0));
    for (const d of days) {
      const row = document.createElement('div');
      row.className = 'week-row';
      const day = document.createElement('span');
      day.className = 'day';
      day.textContent = d.day;
      const bar = document.createElement('progress');
      bar.max = max;
      bar.value = Number(d.count) || 0;
      const num = document.createElement('span');
      num.className = 'num';
      num.textContent = String(Number(d.count) || 0);
      row.append(day, bar, num);
      box.appendChild(row);
    }
  }

  function renderVersions(rows) {
    const body = $('versionList');
    body.replaceChildren();
    if (!rows.length) {
      const tr = document.createElement('tr');
      const td = cell('暂无数据');
      td.colSpan = 2;
      td.className = 'empty';
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }
    for (const r of rows) {
      const tr = document.createElement('tr');
      tr.append(cell(r.version || 'unknown'), cell(String(Number(r.count) || 0)));
      body.appendChild(tr);
    }
  }

  function renderCurrentVersions(rows) {
    const body = $('currentVersionList');
    body.replaceChildren();
    if (!rows.length) {
      const tr = document.createElement('tr');
      const td = cell('暂无数据');
      td.colSpan = 2;
      td.className = 'empty';
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }
    for (const r of rows) {
      const tr = document.createElement('tr');
      tr.append(cell(r.version || 'unknown'), cell(String(Number(r.count) || 0)));
      body.appendChild(tr);
    }
  }

  function renderUpdates(rows) {
    const body = $('recentUpdateList');
    body.replaceChildren();
    if (!rows.length) {
      const tr = document.createElement('tr');
      const td = cell('暂无更新记录');
      td.colSpan = 4;
      td.className = 'empty';
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }
    for (const r of rows) {
      const tr = document.createElement('tr');
      tr.append(cell('#' + r.rank), cell(r.firstVersion || 'unknown'), cell(r.version || 'unknown'), cell(formatTime(r.updatedAt)));
      body.appendChild(tr);
    }
  }

  function renderRecent(rows) {
    const body = $('recentList');
    body.replaceChildren();
    if (!rows.length) {
      const tr = document.createElement('tr');
      const td = cell('暂无数据');
      td.colSpan = 3;
      td.className = 'empty';
      tr.appendChild(td);
      body.appendChild(tr);
      return;
    }
    for (const r of rows) {
      const tr = document.createElement('tr');
      tr.append(cell('#' + r.rank), cell(formatTime(r.createdAt)), cell(r.firstVersion || 'unknown'));
      body.appendChild(tr);
    }
  }

  async function getJson(path, options) {
    const res = await fetch(path, {
      credentials: 'same-origin',
      cache: 'no-store',
      ...options,
    });
    let data = null;
    try { data = await res.json(); } catch (_) { data = null; }
    return { status: res.status, data };
  }

  async function loadStats() {
    message(dashMsg, '');
    try {
      const { status, data } = await getJson('/api/admin-stats');
      if (status === 401) {
        showLogin(errText.unauthorized);
        return;
      }
      if (status !== 200 || !data || !data.ok) {
        message(dashMsg, errText[data && data.error] || '加载失败，请稍后重试');
        return;
      }
      showDash();
      $('statTotal').textContent = String(data.total || 0);
      $('statTracked').textContent = String(data.trackedVersions || 0);
      $('statToday').textContent = String(data.today || 0);
      const weekSum = (data.week || []).reduce((sum, d) => sum + (Number(d.count) || 0), 0);
      $('statWeek').textContent = String(weekSum);
      $('updatedAt').textContent = '更新于 ' + formatTime(data.serverTime);
      renderWeek(data.week || []);
      renderVersions(data.versions || []);
      renderCurrentVersions(data.currentVersions || []);
      renderUpdates(data.recentUpdates || []);
      renderRecent(data.recent || []);
    } catch (_) {
      if (dashView.hidden) message(loginMsg, '网络异常，请检查网络后重试');
      else message(dashMsg, '网络异常，请检查网络后重试');
    }
  }

  loginForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    message(loginMsg, '');
    const username = $('username').value.trim();
    const password = $('password').value;
    if (!username || !password) {
      message(loginMsg, '请输入用户名和密码');
      return;
    }
    loginBtn.disabled = true;
    loginBtn.textContent = '登录中…';
    try {
      const { status, data } = await getJson('/api/admin-login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      });
      if (status === 200 && data && data.ok) {
        $('password').value = '';
        showDash();
        await loadStats();
      } else {
        message(loginMsg, errText[data && data.error] || '登录失败，请稍后重试');
      }
    } catch (_) {
      message(loginMsg, '网络异常，请检查网络后重试');
    } finally {
      loginBtn.disabled = false;
      loginBtn.textContent = '登录';
    }
  });

  $('refreshBtn').addEventListener('click', loadStats);
  $('logoutBtn').addEventListener('click', async () => {
    try {
      await getJson('/api/admin-logout', { method: 'POST' });
    } catch (_) {}
    showLogin('已退出登录');
  });

  // 首次进入先试读一次统计：已有有效会话则直接进入总览，否则显示登录框。
  loadStats();
})();