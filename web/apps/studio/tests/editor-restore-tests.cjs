module.exports = ({ test, assert, mountPage, settle, deferred, TestApiError, editorFixture, editorRoute, editorAPI, vue }) => {
  const clone = value => JSON.parse(JSON.stringify(value));
  const storage = () => {
    const values = new Map();
    return { values, getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) };
  };
  const fixture = () => {
    const data = editorFixture();
    data.work.ownerId = 'restore-owner';
    return data;
  };

  test('编辑器恢复：先提交当前编辑，再以新版本恢复，成功后读取实际当前草稿', async (t) => {
    const data = fixture(); let document = clone(data.document); const writes = []; const posts = []; const memory = storage();
    const page = mountPage('EditorView.vue', editorAPI({
      get: async url => url.includes('catalog') ? [] : url.endsWith('/editor') ? clone(document) : clone(data),
      put: async (_url, body) => { writes.push(clone(body)); document = { ...clone(body), revision: body.revision + 1, updatedAt: '2026-01-02T00:00:00Z' }; return { revision: document.revision, updatedAt: document.updatedAt }; },
      post: async (url, body) => { posts.push({ url, body: clone(body) }); document = { ...clone(data.document), revision: body.expectedRevision + 1, updatedAt: '2026-01-03T00:00:00Z' }; return clone(document); },
    }), { route: editorRoute(), session: { user: { id: 'restore-owner' } }, sessionStorage: memory });
    t.after(page.unmount); await settle();
    page.state.doc.value.meta.title = '恢复前需要保存的作者修改';
    await page.state.restoreVersion('original-version'); await settle();
    assert.equal(writes.length, 1); assert.equal(writes[0].meta.title, '恢复前需要保存的作者修改');
    assert.equal(posts.length, 1); assert.equal(posts[0].body.expectedRevision, 2); assert.ok(posts[0].body.requestKey);
    assert.equal(page.state.doc.value.revision, 3); assert.equal(page.state.doc.value.meta.title, data.document.meta.title);
    assert.equal(page.state.restoreNeedsCheck.value, false); assert.equal(memory.values.size, 0);
    assert.equal(page.state.lastSavedAt.value.toISOString(), '2026-01-03T00:00:00.000Z');
  });

  test('编辑器恢复：未知结果保留画布并阻断新恢复，查询空结果后只显式重试同一请求', async (t) => {
    const data = fixture(); let document = clone(data.document); const posts = []; const memory = storage(); let queries = 0;
    const page = mountPage('EditorView.vue', editorAPI({
      get: async url => { if (url.includes('/editor/commands/')) { queries++; return null; } return url.includes('catalog') ? [] : url.endsWith('/editor') ? clone(document) : clone(data); },
      post: async (url, body) => { posts.push({ url, body: clone(body) }); if (posts.length === 1) throw new TestApiError('恢复提交结果未确认', 503, 1504); document = { ...clone(data.document), revision: body.expectedRevision + 1, updatedAt: '2026-01-03T00:00:00Z' }; return clone(document); },
    }), { route: editorRoute(), session: { user: { id: 'restore-owner' } }, sessionStorage: memory });
    t.after(page.unmount); await settle();
    const original = clone(page.state.doc.value);
    await page.state.restoreVersion('original-version');
    assert.equal(page.state.restoreNeedsCheck.value, true); assert.equal(posts.length, 1);
    assert.deepEqual(clone(page.state.doc.value), original); assert.equal(await page.guards.leave(), false);
    page.state.addPage(); page.state.deletePage(); await page.state.restoreVersion('other-version');
    assert.deepEqual(clone(page.state.doc.value), original); assert.equal(posts.length, 1);
    await page.state.inspectVersionRestore();
    assert.equal(queries, 1); assert.equal(posts.length, 1); assert.equal(page.state.restoreCanRetry.value, true);
    const stored = JSON.parse([...memory.values.values()][0]);
    assert.deepEqual(Object.keys(stored).sort(), ['expectedRevision', 'requestKey', 'versionId']);
    await page.state.retryVersionRestore(); await settle();
    assert.equal(posts.length, 2); assert.deepEqual(posts[1], posts[0]);
    assert.equal(page.state.restoreNeedsCheck.value, false); assert.equal(page.state.doc.value.revision, 2);
  });

  test('编辑器恢复：成功回复后读取失败仍保留原请求，查询确认不重复执行', async (t) => {
    const data = fixture(); const memory = storage(); let posts = 0; let failRead = true; let originalKey;
    const document = { ...clone(data.document), revision: 2, updatedAt: '2026-01-03T00:00:00Z' };
    const page = mountPage('EditorView.vue', editorAPI({
      get: async url => { if (url.includes('catalog')) return []; if (url.includes('/editor/commands/')) return { requestKey: originalKey, workId: 'editor-work', operation: 'restore_version', revision: 2 }; if (url.endsWith('/editor')) { if (failRead) throw new TestApiError('文档查询离线', 503, 1507); return clone(document); } return clone(data); },
      post: async (_url, body) => { posts++; originalKey = body.requestKey; return clone(document); },
    }), { route: editorRoute(), session: { user: { id: 'restore-owner' } }, sessionStorage: memory });
    t.after(page.unmount); await settle(); await page.state.restoreVersion('original-version');
    assert.equal(page.state.restoreNeedsCheck.value, true); assert.equal(page.state.doc.value.revision, 1);
    await page.state.inspectVersionRestore(); assert.equal(page.state.restoreNeedsCheck.value, true); assert.equal(posts, 1);
    failRead = false; await page.state.inspectVersionRestore(); await settle();
    assert.equal(page.state.restoreNeedsCheck.value, false); assert.equal(page.state.doc.value.revision, 2); assert.equal(posts, 1); assert.equal(memory.values.size, 0);
  });

  test('编辑器恢复：刷新只读取原恢复，账号变化隔离迟到响应和原请求记录', async (t) => {
    const data = fixture(); const memory = storage(); const request = deferred(); const user = vue.reactive({ id: 'restore-owner' }); let posts = 0;
    const page = mountPage('EditorView.vue', editorAPI({ get: async url => url.includes('catalog') ? [] : clone(data), post: () => { posts++; return request.promise; } }), { route: editorRoute(), session: { user }, sessionStorage: memory });
    t.after(page.unmount); await settle(); const restore = page.state.restoreVersion('original-version'); await settle();
    assert.equal(page.state.restoreNeedsCheck.value, true); assert.equal(memory.values.size, 1);
    user.id = 'another-owner'; await settle();
    request.resolve({ ...clone(data.document), revision: 2, meta: { ...data.document.meta, title: '旧账号迟到恢复' } }); await restore; await settle();
    assert.equal(posts, 1); assert.equal(page.state.doc.value.meta.title, data.document.meta.title); assert.equal(page.state.restoreNeedsCheck.value, false);
    assert.equal([...memory.values.keys()][0], 'starpage.editor.restore.restore-owner:editor-work');
    page.unmount();
    const pending = JSON.parse([...memory.values.values()][0]); let queries = 0;
    const restored = mountPage('EditorView.vue', editorAPI({ get: async url => { if (url.includes('/editor/commands/')) { queries++; return null; } return url.includes('catalog') ? [] : clone(data); }, post: async () => { throw new Error('刷新不能自动恢复'); } }), { route: editorRoute(), session: { user: { id: 'restore-owner' } }, sessionStorage: memory });
    t.after(restored.unmount); await settle();
    assert.equal(restored.state.restoreRequest.value.requestKey, pending.requestKey); assert.equal(restored.state.restoreNeedsCheck.value, true); assert.equal(queries, 0);
    await restored.state.inspectVersionRestore(); assert.equal(queries, 1); assert.equal(restored.state.restoreCanRetry.value, true);
  });

  test('编辑器恢复：版本冲突先读取当前草稿，新恢复使用新版本和独立请求', async (t) => {
    const data = fixture(); let current = { ...clone(data.document), revision: 10, meta: { ...data.document.meta, title: '另一个窗口已保存' } }; const posts = [];
    const page = mountPage('EditorView.vue', editorAPI({
      get: async url => url.includes('catalog') ? [] : url.endsWith('/editor') ? clone(current) : clone(data),
      post: async (_url, body) => { posts.push(clone(body)); if (posts.length === 1) throw new TestApiError('文档版本冲突', 409, 1005); current = { ...clone(data.document), revision: body.expectedRevision + 1 }; return clone(current); },
    }), { route: editorRoute(), session: { user: { id: 'restore-owner' } } });
    t.after(page.unmount); await settle(); await page.state.restoreVersion('original-version');
    assert.equal(page.state.restoreCanRefresh.value, true); assert.equal(page.state.doc.value.revision, 1); assert.equal(page.state.restoreNeedsCheck.value, false);
    await page.state.refreshVersionDraft(); await settle();
    assert.equal(page.state.doc.value.revision, 10); assert.equal(page.state.doc.value.meta.title, '另一个窗口已保存');
    await page.state.restoreVersion('original-version'); await settle();
    assert.equal(posts[1].expectedRevision, 10); assert.notEqual(posts[0].requestKey, posts[1].requestKey); assert.equal(page.state.doc.value.revision, 11);
  });

  test('编辑器恢复：切换账号后重新登录原账号仍拒绝旧会话迟到回复', async (t) => {
    const data = fixture(); const memory = storage(); const held = deferred(); const user = vue.reactive({ id: 'restore-owner' });
    const page = mountPage('EditorView.vue', editorAPI({ get: async url => url.includes('catalog') ? [] : clone(data), post: () => held.promise }), { route: editorRoute(), session: { user }, sessionStorage: memory });
    t.after(page.unmount); await settle();
    const restore = page.state.restoreVersion('original-version'); await settle();
    user.id = 'another-owner'; await settle(); user.id = 'restore-owner'; await settle();
    held.resolve({ ...clone(data.document), revision: 2, meta: { ...data.document.meta, title: '旧会话迟到结果' } });
    await restore; await settle();
    assert.equal(page.state.doc.value.meta.title, data.document.meta.title);
    assert.equal(page.state.restoreNeedsCheck.value, true); assert.equal(page.state.versionRestoring.value, false);
    assert.equal(page.state.versionsOpen.value, true); assert.equal(memory.values.size, 1);
  });
};
