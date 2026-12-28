const normalizedEmail = (value) => value.trim().toLowerCase();
Page({
  data: { email: '', code: '', boundEmail: '', busy: false, remaining: 0, message: '' },
  async onShow() {
    this.updateCooldown();
    this.startTimer();
    this.setData({ busy: true });
    try {
      const user = await getApp().ensureLogin();
      this.setData({ boundEmail: user.email || '', email: user.email || this.data.email });
    } catch (error) { this.setData({ message: error.message || '账号加载失败，请重试' }); }
    finally { this.setData({ busy: false }); }
  },
  onHide() { clearInterval(this.timer); },
  onUnload() { clearInterval(this.timer); },
  startTimer() {
    clearInterval(this.timer);
    this.timer = setInterval(() => this.updateCooldown(), 1000);
  },
  updateCooldown() {
    let deadline = 0;
    try { deadline = Number(wx.getStorageSync('our-space:email-bind-cooldown')) || 0; } catch (error) { /* Use memory fallback. */ }
    this.setData({ remaining: Math.max(0, Math.ceil((Math.max(deadline, this.deadline || 0) - Date.now()) / 1000)) });
  },
  cooldown() {
    this.deadline = Date.now() + 60000;
    try { wx.setStorageSync('our-space:email-bind-cooldown', this.deadline); } catch (error) { /* Memory still enforces cooldown. */ }
    this.updateCooldown();
  },
  onEmail(event) { this.setData({ email: event.detail.value }); },
  onCode(event) { this.setData({ code: event.detail.value }); },
  validEmail() { return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(normalizedEmail(this.data.email)) && this.data.email.length <= 254; },
  async onSend() {
    if (this.data.busy || this.data.remaining) return;
    if (!this.validEmail()) { this.setData({ message: '请输入有效邮箱' }); return; }
    this.setData({ busy: true, message: '' });
    try {
      await getApp().callSpace('requestEmailBind', { email: normalizedEmail(this.data.email) });
      this.cooldown();
      this.setData({ message: '验证码已发送，有效期 10 分钟，请检查收件箱和垃圾邮件。' });
    } catch (error) {
      if (error.statusCode === 429) this.cooldown();
      this.setData({ message: error.message || '发送失败，请重试' });
    } finally { this.setData({ busy: false }); }
  },
  async onBind() {
    if (this.data.busy) return;
    if (!this.validEmail() || this.data.code.length !== 6 || !/^[0-9]{6}$/.test(this.data.code)) { this.setData({ message: '请输入有效邮箱和 6 位数字验证码' }); return; }
    this.setData({ busy: true, message: '' });
    try {
      const result = await getApp().callSpace('bindEmail', { email: normalizedEmail(this.data.email), code: this.data.code });
      this.setData({ boundEmail: result.user.email, code: '', message: '绑定成功，可在 iOS 客户端用此邮箱登录同一账号。' });
    } catch (error) { this.setData({ message: error.message || '绑定失败，请重试' }); }
    finally { this.setData({ busy: false }); }
  }
});
