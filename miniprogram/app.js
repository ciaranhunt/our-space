const config = require('./config/env');
const { createApiClient } = require('./services/api');
const routes = {
  login: ['GET', '/api/me'],
  createInvite: ['POST', '/api/invites'],
  cancelInvite: ['DELETE', '/api/invites/current'],
  acceptInvite: ['POST', '/api/invites/accept'],
  requestEmailBind: ['POST', '/api/auth/email/bind/request'],
  bindEmail: ['POST', '/api/auth/email/bind']
};
App({
  globalData: { loginPromise: null, user: null },
  onLaunch() { this.api = createApiClient(wx, config.apiBaseUrl); },
  async callSpace(action, data) {
    const route = routes[action];
    if (!route) throw new Error('不支持的操作');
    const result = await this.api.authorized(route[0], route[1], data);
    if (result.user) this.globalData.user = result.user;
    return result;
  },
  // Refresh state on page entry, while merging concurrent login requests.
  ensureLogin() {
    if (this.globalData.loginPromise) return this.globalData.loginPromise;
    this.globalData.loginPromise = this.callSpace('login').then((result) => result.user).finally(() => {
      this.globalData.loginPromise = null;
    });
    return this.globalData.loginPromise;
  }
});
