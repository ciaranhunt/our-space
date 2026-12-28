const app = getApp();
Page({
  data: { loading: true, busy: false, paired: false, invite: null, code: '', error: '', expiresText: '' },
  onLoad(options) {
    if (options && options.code) this.setData({ code: options.code.trim().toLowerCase() });
  },
  onShow() { this.refresh(); },
  async refresh() {
    if (this.data.busy) return;
    this.setData({ loading: true, error: '' });
    try { this.apply(await app.callSpace('login')); }
    catch (error) { this.setData({ error: error.message }); }
    finally { this.setData({ loading: false }); }
  },
  apply(result) {
    const invite = result.invite;
    this.setData({
      paired: result.user.couple.isPaired,
      invite,
      expiresText: invite ? new Date(invite.expiresAt).toLocaleString() : ''
    });
  },
  onInput(event) { this.setData({ code: event.detail.value }); },
  async run(action, data) {
    if (this.data.busy || this.data.loading) return;
    this.setData({ busy: true, error: '' });
    try {
      this.apply(await app.callSpace(action, data));
      if (action === 'acceptInvite') {
        this.setData({ code: '' });
        wx.showToast({ title: '情侣空间已连接', icon: 'success' });
      }
    } catch (error) { this.setData({ error: error.message }); }
    finally { this.setData({ busy: false }); }
  },
  onCreate() { this.run('createInvite'); },
  onCancel() { this.run('cancelInvite'); },
  onAccept() {
    const code = this.data.code.trim().toLowerCase();
    if (!/^[a-f0-9]{32}$/.test(code)) {
      this.setData({ error: '请粘贴完整的 32 位邀请码' });
      return;
    }
    wx.showModal({
      title: '加入情侣空间',
      content: '确认接受这份邀请，与邀请方建立双人空间？',
      success: (response) => { if (response.confirm) this.run('acceptInvite', { code }); }
    });
  },
  onCopy() {
    if (!this.data.invite) return;
    wx.setClipboardData({
      data: this.data.invite.code,
      fail: () => this.setData({ error: '复制失败，请长按邀请码手动复制' })
    });
  },
  onBack() { wx.switchTab({ url: '/pages/couple/index' }); },
  onShareAppMessage() {
    if (!this.data.invite) return { title: '来加入我们的情侣空间吧' };
    return {
      title: '邀请你加入我们的情侣空间',
      path: '/pages/invite/index?code=' + this.data.invite.code
    };
  }
});
