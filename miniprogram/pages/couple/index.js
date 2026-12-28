const app = getApp();

Page({
  data: { loginState: 'loading', isPaired: false, memberCount: 1, errorMessage: '' },

  onShow() {
    this.setData({ loginState: 'loading', errorMessage: '' });
    app.ensureLogin()
      .then((user) => this.setData({
        loginState: 'ready',
        isPaired: user.couple.isPaired,
        memberCount: user.couple.memberCount,
        errorMessage: ''
      }))
      .catch((error) => this.setData({ loginState: 'error', errorMessage: error.message }));
  },

  onRetryLogin() { this.onShow(); },

  onAddRecord() {
    if (!this.data.isPaired) { this.onInvitePartner(); return; }
    wx.navigateTo({ url: '/pages/content/index?kind=records' });
  },
  onInvitePartner() {
    wx.navigateTo({ url: '/pages/invite/index' });
  }
});
