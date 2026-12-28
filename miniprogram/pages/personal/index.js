const tools = [
  { id: 'todo', icon: '✓', title: '待办清单', subtitle: '把想到的事一件件完成', tone: 'sage' },
  { id: 'notes', icon: '✎', title: '随手记', subtitle: '收好灵感与小小念头', tone: 'peach' },
  { id: 'date', icon: '◷', title: '日期计算', subtitle: '算算纪念日和重要日子', tone: 'lavender' }
];

Page({
  data: { tools, email: '', accountError: '' },
  async onShow() {
    try {
      const user = await getApp().ensureLogin();
      this.setData({ email: user.email || '', accountError: '' });
    } catch (error) { this.setData({ accountError: error.message || '账号加载失败' }); }
  },
  onBindEmail() { wx.navigateTo({ url: '/pages/email/index' }); },
  onOpenTool(event) {
    const title = event.currentTarget.dataset.title;
    const kind = { '待办清单': 'todos', '随手记': 'notes', '日期计算': 'date' }[title];
    wx.navigateTo({ url: '/pages/content/index?kind=' + kind });
  }
});
