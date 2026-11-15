module.exports = ({ test, assert, vue, deferred, settle, ApiError, mountFile }) => {
  const plan = { id: 'enjoy', name: '测试套餐', priceCents: 3900, period: '月', enabled: true, benefits: [] };
  const order = (extra = {}) => ({ id: 'order-test', userId: 'user-test', kind: 'plan', productId: 'enjoy', productName: '测试套餐', amountCents: 3800, originalAmountCents: 3900, discountCents: 100, status: 'pending', paymentMethod: 'wechat', createdAt: '2026-01-01T00:00:00Z', ...extra });
  const apiMembership = (extra = {}) => ({ get: async url => {
    if (url.endsWith('/plans')) return [plan];
    if (url.endsWith('/faqs')) return [];
    if (url.endsWith('/config')) return { features: { mockPayments: true, wechatPay: false }, site: { paymentMethods: ['wechat'] } };
    if (url.endsWith('/orders')) return [];
    if (url.includes('/orders/')) return order();
    if (url === '/api/v1/billing') return { account: { balance: 20 }, subscription: null };
    return {};
  }, ...extra });
  const course = (id = 'course-test') => ({ id, title: '课程', summary: '真实课程介绍', category: '表达', grade: '三年级', teacherName: '讲师', lessonCount: 2, durationMinutes: 30, studentCount: 0, rating: 0, lessons: [{ id: 'one', title: '第一课', content: '正文', durationMinutes: 10 }, { id: 'two', title: '第二课', content: '正文二', durationMinutes: 20 }] });
  const progress = (done = false, id = 'course-test') => ({ courseId: id, completedLessonIds: done ? ['one'] : [], completedLessons: done ? 1 : 0, totalLessons: 2, progressPercent: done ? 50 : 0 });
  const courseRoute = () => vue.reactive({ params: { id: 'course-test' }, query: {}, fullPath: '/edu/courses/course-test' });

  test('会员：配置失败不默认模拟支付，权益读取失败不伪装免费账户', async t => {
    const defaults = apiMembership(); let writes = 0;
    const page = await mountFile('pages/membership.vue', apiMembership({ get: async url => { if (url.endsWith('/config') || url === '/api/v1/billing') throw new Error('不可用'); return defaults.get(url); }, post: async () => { writes++; } })); t.after(page.unmount); await settle();
    assert.equal(page.state.payment.value.available, false); assert.equal(page.state.subscriptionLoaded.value, false); assert.equal(page.state.accountError.value, '不可用'); await page.state.selectPlan(plan); await page.state.purchase.prepare(); assert.equal(writes, 0);
  });

  test('会员：生成订单后先展示实际金额，再显式付款', async t => {
    let creates = 0, payments = 0;
    const page = await mountFile('pages/membership.vue', apiMembership({ post: async url => { if (url.endsWith('/pay')) { payments++; return order({ status: 'paid' }); } creates++; return order(); } })); t.after(page.unmount); await settle();
    await page.state.selectPlan(plan); await page.state.purchase.prepare(); assert.equal(creates, 1); assert.equal(payments, 0); assert.equal(page.state.purchase.order.amountCents, 3800); await page.state.purchase.pay(); assert.equal(payments, 1); assert.equal(page.state.purchase.order.status, 'paid');
  });

  test('会员：未知下单先查询，重试沿用同一请求标识', async t => {
    const bodies = [];
    const page = await mountFile('pages/membership.vue', apiMembership({ post: async (_url, body) => { bodies.push(body); if (bodies.length === 1) throw new Error('断网'); return order(); } })); t.after(page.unmount); await settle();
    await page.state.selectPlan(plan); await page.state.purchase.prepare(); await page.state.purchase.prepare(); assert.equal(bodies.length, 1); await page.state.purchase.inspect(); await page.state.purchase.prepare(); assert.equal(bodies.length, 2); assert.equal(bodies[0].idempotencyKey, bodies[1].idempotencyKey);
  });

  test('会员：付款未知先查原订单，权益刷新失败保留已付款事实', async t => {
    const defaults = apiMembership(); let paid = false, payments = 0;
    const page = await mountFile('pages/membership.vue', apiMembership({ get: async url => { if (url === '/api/v1/billing' && paid) throw new Error('权益刷新失败'); if (url.includes('/orders/')) return order({ status: paid ? 'paid' : 'pending' }); return defaults.get(url); }, post: async url => { if (url.endsWith('/pay')) { paid = true; payments++; throw new ApiError('未确认', 503, 1504); } return order(); } })); t.after(page.unmount); await settle();
    await page.state.selectPlan(plan); await page.state.purchase.prepare(); await page.state.purchase.pay(); await page.state.purchase.pay(); assert.equal(payments, 1); await page.state.purchase.inspect(); assert.equal(page.state.purchase.order.status, 'paid'); assert.match(page.state.purchase.message, /已支付/); assert.equal(page.state.accountError.value, '权益刷新失败');
  });

  test('会员：二维码查询卸载取消计时和在途请求，账号变化忽略旧订单', async () => {
    const defaults = apiMembership(), pending = deferred(); let tick, signal, cleared = 0;
    const page = await mountFile('pages/membership.vue', apiMembership({ get: async (url, _q, init) => { if (url.endsWith('/config')) return { features: { wechatPay: true }, site: { paymentMethods: ['wechat'] } }; if (url.includes('/orders/')) { signal = init.signal; return pending.promise; } return defaults.get(url); }, post: async url => url.endsWith('/wechat-native') ? { orderId: 'order-test', qrDataUrl: 'data:image/png;base64,TEST', expiresAt: '2099-01-01T00:00:00Z' } : order() }), { window: { setTimeout: (fn, delay) => { if (delay === 2000) tick = fn; return delay; }, clearTimeout: () => { cleared++; } } });
    await settle(); await page.state.selectPlan(plan); await page.state.purchase.prepare(); await page.state.purchase.pay(); const observing = tick(); await settle(); page.unmount(); assert.equal(signal.aborted, true); pending.resolve(order({ status: 'paid' })); await observing; assert.equal(page.state.purchase.order.status, 'pending'); assert.ok(cleared > 0);
  });

  test('会员：从当前用户保存的请求恢复原单，不重新下单', async t => {
    let writes = 0; const defaults = apiMembership();
    const request = { kind: 'plan', productId: 'enjoy', paymentMethod: 'wechat', couponCode: '', idempotencyKey: 'saved-request' };
    const page = await mountFile('pages/membership.vue', apiMembership({ get: async url => url.endsWith('/orders') ? [order({ idempotencyKey: 'saved-request' })] : defaults.get(url), post: async () => { writes++; } }), { storage: { getItem: key => key === 'starpage.site.purchase.user-test' ? JSON.stringify({ request }) : null, setItem() {}, removeItem() {} } }); t.after(page.unmount); await settle(); assert.equal(page.state.purchase.order.id, 'order-test'); assert.equal(writes, 0);
  });

  test('咨询：字段与同意校验，未知结果保留同一请求不重复变更内容', async t => {
    const bodies = [];
    const page = await mountFile('pages/edu/index.vue', { get: async () => [], post: async (_url, input) => { bodies.push(input); if (bodies.length === 1) throw new ApiError('未确认', 503, 1504); return { id: 'receipt', school: input.school }; } }); t.after(page.unmount);
    Object.assign(page.state.form, { school: '测试学校', contact: '测试联系人', phone: '1' + '0'.repeat(10), needs: '课堂需求' }); await page.state.submitConsultation(); assert.equal(bodies.length, 0); page.state.agreed.value = true; await page.state.submitConsultation(); assert.equal(page.state.uncertain.value, true); assert.equal(page.state.form.needs, '课堂需求'); await page.state.submitConsultation(); assert.equal(bodies[0].requestKey, bodies[1].requestKey); assert.equal(page.state.receipt.value.id, 'receipt'); await page.state.submitConsultation(); assert.equal(bodies.length, 2);
  });

  test('课程列表：URL 筛选和分页恢复，空结果和失败分开', async t => {
    const route = vue.reactive({ query: { page: '2' }, params: {}, fullPath: '/edu/courses' });
    const page = await mountFile('pages/edu/courses/index.vue', { get: async () => Array.from({ length: 14 }, (_, i) => ({ ...course('course-' + i), title: '课程' + i })) }, { route }); t.after(page.unmount);
    assert.equal(page.state.visible.value.length, 5); await page.state.change({ q: '课程13' }); await settle(); assert.equal(page.state.filter.value.page, 1); assert.equal(page.state.visible.value[0].id, 'course-13'); route.query = { grade: '不存在' }; await settle(); assert.equal(page.state.filtered.value.length, 0);
  });

  test('课程进度：读取失败不能标记，未知写入需查询后再操作', async t => {
    let readFail = true, writes = 0, done = false;
    const page = await mountFile('pages/edu/courses/[id].vue', { get: async url => { if (url.includes('/course-progress/')) { if (readFail) throw new Error('进度不可用'); return progress(done); } return course(); }, post: async () => { writes++; done = true; throw new ApiError('未确认', 503, 1504); } }, { route: courseRoute() }); t.after(page.unmount); await settle();
    await page.state.study.toggle('one'); assert.equal(writes, 0); readFail = false; await page.state.study.load(); await page.state.study.toggle('one'); await page.state.study.toggle('one'); assert.equal(writes, 1); assert.equal(page.state.study.needsCheck, true); await page.state.study.load(); assert.equal(page.state.study.needsCheck, false); assert.equal(page.state.study.progress.completedLessons, 1);
  });

  test('课程进度：并发切换拦截，账号更换后旧响应不污染进度', async t => {
    const pending = deferred(); let writes = 0;
    const page = await mountFile('pages/edu/courses/[id].vue', { get: async url => url.includes('/course-progress/') ? progress() : course(), post: () => { writes++; return pending.promise; } }, { route: courseRoute() }); t.after(page.unmount); await settle(); const save = page.state.study.toggle('one'); await settle(); await page.state.study.toggle('two'); assert.equal(writes, 1); page.auth.user.value = { id: 'other-user' }; await settle(); pending.resolve(progress(true)); await save; assert.equal(page.state.study.progress.completedLessons, 0);
  });
};
