const test = require('node:test');
const assert = require('node:assert/strict');
const { createApiClient } = require('../services/api');

function pageHarness(callSpace) {
  let definition;
  const storage = new Map();
  const old = { Page: global.Page, wx: global.wx, getApp: global.getApp };
  global.Page = (value) => { definition = value; };
  global.wx = { getStorageSync: (key) => storage.get(key), setStorageSync: (key, value) => storage.set(key, value) };
  global.getApp = () => ({ callSpace });
  delete require.cache[require.resolve('../pages/email/index')];
  require('../pages/email/index');
  const page = { ...definition, data: { ...definition.data }, setData(value) { Object.assign(this.data, value); } };
  return { page, cleanup() { Object.assign(global, old); } };
}

test('binding sends normalized email and preserves leading zero in verification code', async () => {
  const calls = [];
  const h = pageHarness(async (action, data) => {
    calls.push({ action, data });
    return action === 'bindEmail' ? { user: { email: data.email } } : { ok: true };
  });
  try {
    h.page.data.email = ' Name@Example.com ';
    await h.page.onSend();
    assert.equal(h.page.data.remaining, 60);
    await h.page.onSend();
    assert.equal(calls.length, 1);
    h.page.data.code = '012345';
    await h.page.onBind();
    assert.deepEqual(calls[1], { action: 'bindEmail', data: { email: 'name@example.com', code: '012345' } });
    assert.equal(h.page.data.boundEmail, 'name@example.com');
    assert.equal(h.page.data.code, '');
  } finally { h.cleanup(); }
});

test('rate limit starts cooldown and exposes the backend error', async () => {
  const h = pageHarness(async () => { throw Object.assign(new Error('请求过于频繁'), { statusCode: 429 }); });
  try {
    h.page.data.email = 'name@example.com';
    await h.page.onSend();
    assert.equal(h.page.data.remaining, 60);
    assert.equal(h.page.data.message, '请求过于频繁');
    assert.equal(h.page.data.busy, false);
  } finally { h.cleanup(); }
});

test('invalid inputs never call binding API', async () => {
  let calls = 0;
  const h = pageHarness(async () => { calls++; });
  try {
    h.page.data.email = 'invalid';
    await h.page.onSend();
    await h.page.onBind();
    assert.equal(calls, 0);
    assert.match(h.page.data.message, /有效邮箱/);
  } finally { h.cleanup(); }
});

test('WeChat session refresh remains compatible for authenticated email binding', async () => {
  const requests = [];
  let logins = 0;
  const wx = {
    getStorageSync: () => ({ token: 'old', expiresAt: Date.now() + 60000 }),
    setStorageSync() {}, removeStorageSync() {},
    login({ success }) { logins++; success({ code: 'wechat-code' }); },
    request(options) {
      requests.push(options);
      if (options.header.Authorization === 'Bearer old') {
        options.success({ statusCode: 401, data: { ok: false, code: 'UNAUTHENTICATED', message: 'expired' } });
      } else if (options.url.endsWith('/auth/wechat')) {
        options.success({ statusCode: 200, data: { ok: true, token: 'new', expiresAt: Date.now() + 60000 } });
      } else { options.success({ statusCode: 202, data: { ok: true } }); }
    }
  };
  const api = createApiClient(wx, 'https://example.com');
  await api.authorized('POST', '/api/auth/email/bind/request', { email: 'name@example.com' });
  assert.equal(logins, 1);
  assert.equal(requests.length, 3);
  assert.equal(requests[2].header.Authorization, 'Bearer new');
});

test('SMTP failures do not trigger WeChat reauthentication', async () => {
  let logins = 0;
  const api = createApiClient({
    getStorageSync: () => ({ token: 'current', expiresAt: Date.now() + 60000 }),
    login() { logins++; },
    request({ success }) { success({ statusCode: 503, data: { ok: false, message: '邮箱登录暂未启用' } }); }
  }, 'https://example.com');
  await assert.rejects(api.authorized('POST', '/api/auth/email/bind/request', { email: 'name@example.com' }), /邮箱登录暂未启用/);
  assert.equal(logins, 0);
});

test('requesting a code does not erase the current user snapshot', async () => {
  let app;
  const old = { App: global.App };
  global.App = (definition) => { app = definition; };
  try {
    delete require.cache[require.resolve('../app')];
    require('../app');
    app.globalData.user = { id: 'existing' };
    app.api = { authorized: async () => ({ ok: true }) };
    await app.callSpace('requestEmailBind', { email: 'name@example.com' });
    assert.equal(app.globalData.user.id, 'existing');
  } finally { Object.assign(global, old); }
});
