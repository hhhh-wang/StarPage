module.exports = ({ test, assert, mountPage, settle, deferred, TestApiError }) => {
  const user = { id: 'delivery-user' };
  const work = { id: 'delivery-work', title: '原发布版作品', type: 'book', status: 'published', pageCount: 6 };
  const product = { id: 'print-original', name: '原印刷规格', enabled: true, basePriceCents: 6800, perPageCents: 180, minPages: 6, maxPages: 80, productionDays: 5 };
  const address = { id: 'address-original', userId: user.id, recipient: '原收货人', phone: '1'+'0'.repeat(10), province: '隔离省', city: '隔离市', district: '隔离区', detail: '隔离测试地址', isDefault: true };
  const order = (extra = {}) => ({ id: 'physical-original', billingOrderId: 'payment-original', workId: work.id, productId: product.id, productName: product.name, addressId: address.id, copies: 1, pageCount: 6, amountCents: 8600, status: 'pending_payment', ...extra });
  const quote = (target = work.id, selection = product.id, copies = 1) => ({ workId: target, productId: selection, copies, pageCount: 6, subtotalCents: 7880 * copies, shippingCents: 800, totalCents: 7880 * copies + 800, product });
  const baseAPI = (extra = {}) => ({
    get: async path => path === '/api/v1/print/products' ? [product] : path === '/api/v1/me/addresses' ? [address] : path === '/api/v1/print/orders' ? [] : { items: [], total: 0, series: [] },
    post: async (path, body) => path.endsWith('/print/quote') ? quote(path.includes('other-work') ? 'other-work' : work.id, body.productId, body.copies) : order({ requestKey: body.requestKey }),
    ...extra,
  });
  const storage = () => { const values = new Map(); return { values, getItem: key => values.get(key) || null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) }; };

  test('实体书：下单锁定原请求与实际金额，付款只进入原订单中心', async t => {
    const pending = deferred(), writes = [], destinations = [];
    const defaults = baseAPI();
    const page = mountPage('WorksView.vue', baseAPI({ post: (path, body) => { if (path.endsWith('/print/quote')) return defaults.post(path, body); writes.push({ path, body }); return pending.promise; } }), { session: { user }, router: { push: async value => destinations.push(value) } }); t.after(page.unmount);
    await settle(); await page.state.openPrint(work);
    const request = page.state.printing.prepare(); await page.state.printing.prepare();
    assert.equal(writes.length, 1); assert.match(writes[0].body.requestKey, /^[A-Za-z0-9_-]{8,80}$/);
    page.state.printing.copies = 3;
    assert.equal(writes[0].body.copies, 1);
    pending.resolve(order({ amountCents: 8700, requestKey: writes[0].body.requestKey })); await request;
    assert.equal(page.state.printing.order.status, 'pending_payment'); assert.equal(page.state.printing.order.amountCents, 8700); assert.equal(writes.length, 1);
    await page.state.printing.pay();
    assert.equal(destinations[0].path, '/billing'); assert.equal(destinations[0].query.order, 'payment-original'); assert.equal(writes.length, 1);
  });

  test('实体书：未确认和刷新恢复只查询原请求，查不到不能重复下单', async t => {
    const memory = storage(); let writes = 0, found = false; const queries = [];
    const defaults = baseAPI();
    const api = baseAPI({ get: async (path, query) => { if (path === '/api/v1/print/orders') { queries.push(query); return found ? [order({ requestKey: query?.requestKey })] : []; } return defaults.get(path); }, post: (path, body) => { if (path.endsWith('/print/quote')) return defaults.post(path, body); writes++; return Promise.reject(new TestApiError('提交未确认', 503, 1504)); } });
    const page = mountPage('WorksView.vue', api, { session: { user }, sessionStorage: memory });
    await settle(); await page.state.openPrint(work); await page.state.printing.prepare();
    assert.equal(page.state.printing.needsCheck, true);
    await page.state.printing.inspect(); await page.state.printing.prepare(); assert.equal(writes, 1);
    const saved = JSON.parse([...memory.values.values()][0]); assert.ok(saved.requestKey); assert.equal(saved.orderId, ''); assert.equal(Object.keys(saved).length, 2);
    page.unmount();
    const restored = mountPage('WorksView.vue', api, { session: { user }, sessionStorage: memory }); t.after(restored.unmount);
    await settle(); await restored.state.openPrint(work);
    assert.equal(restored.state.printing.needsCheck, true); assert.equal(queries.at(-1).requestKey, saved.requestKey);
    found = true; await restored.state.printing.inspect();
    assert.equal(restored.state.printing.order.id, 'physical-original'); assert.equal(restored.state.printing.needsCheck, false); assert.equal(writes, 1);
  });

  test('实体书：旧报价和跨账号迟到下单不能回填新页面', async t => {
    const vue = require('vue'), currentUser = vue.reactive({ id: user.id });
    const oldQuote = deferred(), oldCreate = deferred(), memory = storage(); const defaults = baseAPI();
    let holdQuote = true;
    const page = mountPage('WorksView.vue', baseAPI({ post: (path, body) => {
      if (path.endsWith('/print/quote')) return holdQuote && path.includes(work.id) ? oldQuote.promise : defaults.post(path, body);
      return oldCreate.promise;
    } }), { session: { user: currentUser }, sessionStorage: memory }); t.after(page.unmount);
    await settle(); const first = page.state.openPrint(work); await settle();
    await page.state.openPrint({ ...work, id: 'other-work' });
    oldQuote.resolve(quote()); await first;
    assert.equal(page.state.printing.quote.workId, 'other-work');
    holdQuote = false;
    const creating = page.state.printing.prepare(); await settle();
    currentUser.id = 'other-user'; await settle();
    oldCreate.resolve(order({ workId: 'other-work' })); await creating;
    assert.equal(page.state.printing.order, null); assert.equal(page.state.printing.work, null);
    assert.ok([...memory.values.keys()].every(key => key.includes('delivery-user')));
  });

  test('实体书：地址保存未确认保留输入，重新查询后选用已有地址', async t => {
    let addressWrites = 0, addresses = []; const defaults = baseAPI();
    const page = mountPage('WorksView.vue', baseAPI({ get: path => path === '/api/v1/me/addresses' ? Promise.resolve(addresses) : defaults.get(path), post: (path, body) => { if (path.endsWith('/print/quote')) return defaults.post(path, body); addressWrites++; return Promise.reject(new TestApiError('保存未确认', 503, 1504)); } }), { session: { user } }); t.after(page.unmount);
    await settle(); await page.state.openPrint(work);
    Object.assign(page.state.printing.addressForm, { recipient: '原收货人', phone: '1' + '0'.repeat(10), province: '隔离省', city: '隔离市', district: '隔离区', detail: '隔离测试地址' });
    await page.state.printing.createAddress(); await page.state.printing.createAddress();
    assert.equal(addressWrites, 1); assert.equal(page.state.printing.addressForm.detail, '隔离测试地址');
    addresses = [address]; await page.state.printing.load();
    assert.equal(page.state.printing.addressID, address.id); assert.equal(page.state.printing.showAddressForm, false); assert.equal(addressWrites, 1);
  });

  test('存证：查询失败不冒充无记录，未确认签发只查询并显示真实验真', async t => {
    let readable = false, existing = false, writes = 0;
    const certificate = { id: 'certificate-original', certificateNo: 'SP-original', workId: work.id, title: work.title, verificationUrl: 'https://notary.invalid/SP-original' };
    const defaults = baseAPI();
    const page = mountPage('WorksView.vue', baseAPI({ get: async path => {
      if (path.endsWith('/notary')) { if (!readable) throw new Error('存证读取失败'); return existing ? certificate : null; }
      if (path.startsWith('/api/public/v1/notary/')) return { valid: false, message: '证书已撤销', certificate };
      return defaults.get(path);
    }, post: async () => { writes++; throw new TestApiError('签发未确认', 503, 1504); } }), { session: { user } }); t.after(page.unmount);
    await settle(); await page.state.openNotary(work); await page.state.createNotary(); assert.equal(writes, 0); assert.equal(page.state.notaryNeedsCheck.value, true);
    readable = true; await page.state.inspectNotary(); await page.state.createNotary(); await page.state.createNotary(); assert.equal(writes, 1);
    existing = true; await page.state.inspectNotary();
    assert.equal(page.state.notaryRecord.value.certificateNo, certificate.certificateNo); assert.equal(page.state.notaryVerification.value.valid, false); assert.equal(writes, 1);
  });

  test('实体书付款链接：只读取本人原订单，展示金额和实际支付配置', async t => {
    let writes = 0;
    const payment = { id: 'payment-original', kind: 'physical_book', productId: product.id, productName: product.name, amountCents: 8700, paymentMethod: 'wechat', status: 'pending', createdAt: '2026-03-01T00:00:00Z' };
    const api = { get: async path => {
      if (path === '/api/v1/billing') return { account: { balance: 0 }, plan: { id: 'free', level: 0 }, recentLedger: [] };
      if (path.endsWith('/config')) return { features: { mockPayments: false, wechatPay: false }, site: { paymentMethods: [] } };
      if (path.endsWith('/invites')) return { invitees: [], total: 0, earned: 0 };
      if (path.includes('/orders/')) return payment;
      return [];
    }, post: async () => { writes++; } };
    const page = mountPage('BillingView.vue', api, { session: { user }, route: { params: {}, query: { tab: 'orders', order: payment.id } } }); t.after(page.unmount);
    await settle(); await settle();
    assert.equal(page.state.checkout.order.id, payment.id); assert.equal(page.state.checkout.purchase.kind, 'physical_book'); assert.equal(page.state.checkout.order.amountCents, 8700);
    assert.equal(page.state.payment.value.available, false); await page.state.checkout.pay(); assert.equal(writes, 0);
  });
};
