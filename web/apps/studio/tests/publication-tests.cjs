module.exports = ({ test, assert, mountPage, settle, TestApiError, editorFixture, editorRoute, editorAPI, list }) => {
  const memory = () => { const values = new Map(); return { values, getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) }; };
  const clone = value => JSON.parse(JSON.stringify(value));
  test('发布：未知结果保留原画布和标识，查询原结果后读取作品当前状态', async t => {
    const storage = memory(), detail = editorFixture(); detail.work.ownerId = 'publication-owner'; const writes = []; let key, canFind = false;
    const api = editorAPI({ get: async url => { if (url.includes('catalog')) return []; if (url.includes('/publication-commands/')) return canFind ? { requestKey: key, workId: detail.work.id, operation: 'publish', status: 'pending' } : null; return clone(detail); }, post: async (url, body) => { writes.push({ url, body: clone(body) }); key = body.requestKey; detail.work.status = 'pending'; throw new TestApiError('发布结果尚未确认', 503, 1504); } });
    const page = mountPage('EditorView.vue', api, { route: editorRoute(), session: { user: { id: 'publication-owner' } }, sessionStorage: storage }); t.after(page.unmount); await settle();
    const original = clone(page.state.doc.value); await page.state.publish();
    assert.equal(writes.length, 1); assert.equal(writes[0].body.expectedRevision, original.revision); assert.equal(page.state.publicationAction.needsCheck, true);
    assert.deepEqual(clone(page.state.doc.value), original); await page.state.publish(); assert.equal(writes.length, 1); assert.equal(await page.guards.leave(), false);
    await page.state.publicationAction.inspect(); assert.equal(writes.length, 1); assert.equal(page.state.publicationAction.canRetry, true);
    const record = JSON.parse([...storage.values.values()][0]); assert.deepEqual(Object.keys(record).sort(), ['expectedRevision', 'operation', 'requestKey', 'workId']);
    canFind = true; detail.work.status = 'published'; await page.state.publicationAction.inspect();
    assert.equal(page.state.publicationAction.needsCheck, false); assert.equal(page.state.work.value.status, 'published'); assert.equal(writes.length, 1); assert.equal(storage.values.size, 0);
  });
  test('发布：刷新只恢复原请求，查不到后显式重试保持同一版本和标识', async t => {
    const storage = memory(); storage.values.set('starpage.publication.publication-owner', JSON.stringify({ requestKey: 'original-publish-request', workId: 'editor-work', operation: 'publish', expectedRevision: 1 }));
    const detail = editorFixture(); detail.work.ownerId = 'publication-owner'; const writes = [];
    const page = mountPage('EditorView.vue', editorAPI({ get: async url => url.includes('catalog') ? [] : url.includes('/publication-commands/') ? null : clone(detail), post: async (url, body) => { writes.push({ url, body }); detail.work.status = 'pending'; return { publication: { id: 'original-publication', workId: detail.work.id } }; } }), { route: editorRoute(), session: { user: { id: 'publication-owner' } }, sessionStorage: storage }); t.after(page.unmount); await settle();
    assert.equal(page.state.publicationAction.needsCheck, true); assert.equal(writes.length, 0); await page.state.publicationAction.inspect(); assert.equal(writes.length, 0);
    await page.state.publicationAction.retry(); assert.equal(writes.length, 1); assert.equal(writes[0].body.requestKey, 'original-publish-request'); assert.equal(writes[0].body.expectedRevision, 1); assert.equal(page.state.publicationAction.needsCheck, false);
  });
  test('撤回：作品列表锁定原修改版本，未知结果不能反向触发发布', async t => {
    const work = { id: 'publication-work', ownerId: 'publication-owner', title: '原公开作品', type: 'book', status: 'published', updatedAt: '2026-01-01T00:00:00Z' }; let request; const writes = [];
    const page = mountPage('WorksView.vue', { get: async url => url.includes('/publication-commands/') ? { requestKey: request.requestKey, workId: work.id, operation: 'unpublish', status: 'draft' } : url.endsWith('/' + work.id) ? { work: { ...work, status: 'draft' } } : list([{ ...work }]), post: async (url, body) => { writes.push(url); request = body; throw new TestApiError('撤回结果未确认', 503, 1504); } }, { session: { user: { id: 'publication-owner' } } }); t.after(page.unmount); await settle();
    await page.state.togglePublish(work); await page.state.togglePublish({ ...work, status: 'draft' }); assert.equal(writes.length, 1); assert.equal(request.expectedUpdatedAt, work.updatedAt); assert.equal(page.guards.leave(), false);
    await page.state.publicationAction.inspect(); assert.equal(page.state.works.value[0].status, 'draft'); assert.equal(writes.length, 1);
  });
};
