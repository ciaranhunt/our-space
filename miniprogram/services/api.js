// wx is injected so the transport/session behavior can be verified without DevTools.
function createApiClient(wxApi, baseUrl) {
  const root = (baseUrl || '').replace(/[/]$/, '');
  const storageKey = 'our-space:session:' + root;
  let session = null;
  let loginPromise = null;
  try { session = wxApi.getStorageSync(storageKey) || null; } catch (error) { /* Memory session still works. */ }

  function clearSession() {
    session = null;
    try { wxApi.removeStorageSync(storageKey); } catch (error) { /* Ignore local storage failures. */ }
  }

  function request(method, path, data, token) {
    return new Promise((resolve, reject) => {
      if (!root) { reject(new Error('尚未配置服务地址')); return; }
      wxApi.request({
        url: root + path, method, data, timeout: 12000,
        header: { 'content-type': 'application/json', ...(token ? { Authorization: 'Bearer ' + token } : {}) },
        success(response) {
          const body = response.data || {};
          if (response.statusCode >= 200 && response.statusCode < 300 && body.ok) {
            resolve(body);
          } else {
            const error = new Error(body.message || '服务暂时不可用，请稍后重试');
            error.code = body.code;
            error.statusCode = response.statusCode;
            reject(error);
          }
        },
        fail() { reject(new Error('连接失败，请检查网络后重试')); }
      });
    });
  }

  async function ensureSession() {
    if (session && session.token && session.expiresAt > Date.now() + 30000) return session.token;
    if (loginPromise) return loginPromise;
    loginPromise = (async () => {
      clearSession();
      const code = await new Promise((resolve, reject) => wxApi.login({
        timeout: 10000,
        success(result) {
          if (result.code) resolve(result.code);
          else reject(new Error('微信登录失败，请重试'));
        },
        fail() { reject(new Error('微信登录失败，请重试')); }
      }));
      const result = await request('POST', '/api/auth/wechat', { code });
      session = { token: result.token, expiresAt: result.expiresAt };
      try { wxApi.setStorageSync(storageKey, session); } catch (error) { /* Keep memory session. */ }
      return session.token;
    })().finally(() => { loginPromise = null; });
    return loginPromise;
  }

  async function authorized(method, path, data) {
    const token = await ensureSession();
    try { return await request(method, path, data, token); }
    catch (error) {
      // Only reauthenticate when the server rejected the session before any mutation.
      if (error.statusCode !== 401 || error.code !== 'UNAUTHENTICATED') throw error;
      // Another in-flight request may already have refreshed this token.
      if (session && session.token === token) clearSession();
      return request(method, path, data, await ensureSession());
    }
  }

  return {
    authorized,
    async logout() {
      try { if (session) await request('POST', '/api/auth/logout', undefined, session.token); }
      finally { clearSession(); }
    }
  };
}
module.exports = { createApiClient };
