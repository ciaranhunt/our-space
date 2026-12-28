const test = require('node:test');
const assert = require('node:assert/strict');
const { civilDay, definition } = require('../pages/content/index');
test('Gregorian calendar days handle leap years, DST boundaries and reversed dates', () => {
 assert.equal(civilDay('2024-03-01') - civilDay('2024-02-28'), 2);
 assert.equal(civilDay('2025-03-10') - civilDay('2025-03-09'), 1);
 assert.equal(civilDay('2026-01-01') - civilDay('2026-01-02'), -1);
 assert.throws(() => civilDay('2025-02-29'));
});
test('failed save retains draft and passes original revision, completed todo state', async () => {
 let sent;
 const old = global.getApp;
 global.getApp = () => ({ api: { authorized: async (...args) => { sent = args; throw new Error('冲突'); } } });
 try {
  const page = { ...definition, data: { ...definition.data, kind: 'todos', text: 'draft', selected: { id: 5, done: true, version: 2 }, editing: true }, setData(v) { Object.assign(this.data, v); } };
  await page.onSave();
  assert.equal(page.data.editing, true); assert.equal(page.data.text, 'draft');
  assert.deepEqual(sent, ['PUT', '/api/content/todos/5', { text: 'draft', done: true, version: 2 }]);
  assert.equal(page.data.error, '冲突'); assert.equal(page.data.busy, false);
 } finally { global.getApp = old; }
});
