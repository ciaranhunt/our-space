function civilDay(value) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) throw new Error('请选择有效日期');
  const [y, m, d] = value.split('-').map(Number);
  const date = new Date(0); date.setUTCFullYear(y, m - 1, d); date.setUTCHours(0, 0, 0, 0);
  if (date.getUTCFullYear() !== y || date.getUTCMonth() !== m - 1 || date.getUTCDate() !== d) throw new Error('日期无效');
  return date.getTime() / 86400000;
}
const definition = {
  data: { kind: '', items: [], next: null, busy: false, loaded: false, error: '', editing: false, text: '', selected: null, limit: 5000, start: '2026-01-01', end: '2026-01-01', days: 0 },
  onLoad(options) {
    const titles = { records: '我们的日常', todos: '待办清单', notes: '随手记', date: '日期计算' };
    if (!titles[options.kind]) { this.setData({ error: '内容类型无效' }); return; }
    const now = new Date(); const today = [now.getFullYear(), String(now.getMonth() + 1).padStart(2, '0'), String(now.getDate()).padStart(2, '0')].join('-');
    this.setData({ kind: options.kind, limit: options.kind === 'todos' ? 200 : 5000, start: today, end: today });
    wx.setNavigationBarTitle({ title: titles[options.kind] });
  },
  onShow() { if (this.data.kind && this.data.kind !== 'date') this.load(); },
  async onPullDownRefresh() { try { await this.load(); } finally { wx.stopPullDownRefresh(); } },
  async load(more = false) {
    if (this.data.busy || !this.data.kind || this.data.kind === 'date') return;
    this.setData({ busy: true, error: '' });
    try {
      const user = await getApp().ensureLogin();
      const result = await getApp().api.authorized('GET', '/api/content/' + this.data.kind + (more ? '?before=' + this.data.next : ''));
      const items = result.items.map(item => ({ ...item, mine: item.authorId === user.id, date: new Date(item.updatedAt).toLocaleString() }));
      this.setData({ items: more ? this.data.items.concat(items.filter(i => !this.data.items.some(old => old.id === i.id))) : items, next: result.nextBefore, loaded: true });
    } catch (error) { this.setData({ error: error.message || '加载失败，请重试' }); }
    finally { this.setData({ busy: false }); }
  },
  onRefresh() { this.load(); },
  onMore() { if (this.data.next) this.load(true); },
  onNew() { this.setData({ editing: true, selected: null, text: '', error: '' }); },
  onEdit(event) { const item = this.data.items.find(i => i.id === Number(event.currentTarget.dataset.id)); if (item && item.mine) this.setData({ editing: true, selected: item, text: item.text }); },
  onInput(event) { this.setData({ text: event.detail.value }); },
  onCancel() { this.setData({ editing: false }); },
  async mutate(method, item, body) {
    if (this.data.busy) return false;
    this.setData({ busy: true, error: '' });
    try {
      await getApp().api.authorized(method, '/api/content/' + this.data.kind + (item ? '/' + item.id : ''), body);
      return true;
    } catch (error) { this.setData({ error: error.message || '操作失败，请重试' }); return false; }
    finally { this.setData({ busy: false }); }
  },
  async onSave() {
    const text = this.data.text.trim();
    if (!text || Array.from(text).length > this.data.limit) { this.setData({ error: '文字不能为空或超过长度限制' }); return; }
    const item = this.data.selected;
    if (await this.mutate(item ? 'PUT' : 'POST', item, { text, done: item ? item.done : false, version: item ? item.version : 0 })) {
      this.setData({ editing: false }); await this.load();
    }
  },
  async onToggle(event) {
    const item = this.data.items.find(i => i.id === Number(event.currentTarget.dataset.id));
    if (item && await this.mutate('PUT', item, { text: item.text, done: !item.done, version: item.version })) await this.load();
  },
  onDelete(event) {
    const item = this.data.items.find(i => i.id === Number(event.currentTarget.dataset.id)); if (!item) return;
    wx.showModal({ title: '删除内容', content: '删除后无法恢复，确定继续？', success: async result => {
      if (result.confirm && await this.mutate('DELETE', item, { version: item.version })) await this.load();
    } });
  },
  onDate(event) {
    this.setData({ [event.currentTarget.dataset.field]: event.detail.value });
    try { this.setData({ days: civilDay(this.data.end) - civilDay(this.data.start), error: '' }); }
    catch (error) { this.setData({ error: error.message }); }
  }
};
if (typeof Page !== 'undefined') Page(definition);
module.exports = { civilDay, definition };
