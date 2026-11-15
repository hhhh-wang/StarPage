// 由 pages.test.cjs 载入，复用实际 SFC 与 checkout 状态实现的挂载器。
module.exports = ({ test, assert, mountPage, settle, deferred, TestApiError }) => {
  const orderFixture = (extra = {}) => ({ id: 'order-test', kind: 'points', productId: 'points_300', productName: '测试积分包', amountCents: 1800, originalAmountCents: 1900, discountCents: 100, paymentMethod: 'wechat', status: 'pending', createdAt: '2026-01-01T00:00:00Z', ...extra });
  const product = { id: 'points_300', name: '测试积分包', points: 300, priceCents: 1900 };
  const billAPI = (extra = {}) => ({
    get: async (url) => {
      if (url === '/api/v1/billing') return { account: { balance: 100 }, plan: { id: 'free', level: 0 }, recentLedger: [] };
      if (url.endsWith('/config')) return { features: { mockPayments: true, wechatPay: false }, site: { paymentMethods: ['wechat'] } };
      if (url.endsWith('/free-quota')) return { canClaim: true, dailyPoints: 20 };
      if (url.endsWith('/point-packages')) return [product];
      if (url.endsWith('/invites')) return { code: 'invite-test', invitees: [], total: 0, earned: 0 };
      if (url.includes('/orders/')) return orderFixture();
      return [];
    }, ...extra,
  });

  test('积分：支付配置失败时禁用下单，账户与订单仍独立显示', async (t) => {
    const defaults = billAPI(); let writes = 0;
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => { if (url.endsWith('/config')) throw new Error('配置读取失败'); return defaults.get(url); }, post: async () => { writes++; } })); t.after(page.unmount);
    await settle(); assert.equal(page.state.displayBalance.value, 100); assert.equal(page.state.state.orders.loaded, true); assert.equal(page.state.payment.value.available, false);
    page.state.openPoints(product); await page.state.checkout.prepare(); assert.equal(writes, 0); assert.match(page.state.checkout.error, /不可用/);
  });

  test('积分：订单返回实付金额后仍需显式确认，重复生成只发送一次', async (t) => {
    const pending = deferred(); const writes = [];
    const page = mountPage('BillingView.vue', billAPI({ post: (url, body) => { writes.push({ url, body }); return url.endsWith('/pay') ? Promise.resolve(orderFixture({ status: 'paid' })) : pending.promise; } })); t.after(page.unmount);
    await settle(); page.state.openPoints(product); page.state.checkout.coupon = 'save'; const prepare = page.state.checkout.prepare(); await page.state.checkout.prepare(); assert.equal(writes.length, 1);
    pending.resolve(orderFixture()); await prepare;
    assert.equal(page.state.checkout.order.amountCents, 1800); assert.equal(writes.length, 1); assert.match(writes[0].body.idempotencyKey, /^[a-f0-9-]+$/);
    await page.state.checkout.pay(); assert.equal(writes.length, 2); assert.equal(page.state.checkout.order.status, 'paid');
  });

  test('积分：断网下单先查询，再次提交沿用相同请求标识和商品', async (t) => {
    const inputs = [];
    const page = mountPage('BillingView.vue', billAPI({ post: async (_url, body) => { inputs.push(body); if (inputs.length === 1) throw new Error('连接中断'); return orderFixture(); } })); t.after(page.unmount);
    await settle(); page.state.openPoints(product); await page.state.checkout.prepare(); await page.state.checkout.prepare(); assert.equal(inputs.length, 1); assert.equal(page.state.checkout.needsCheck, true);
    page.state.openPoints({ ...product, id: 'points_800' }); assert.equal(page.state.checkout.purchase.productId, 'points_300');
    await page.state.checkout.inspect(); assert.equal(page.state.checkout.needsCheck, false); await page.state.checkout.prepare();
    assert.equal(inputs.length, 2); assert.equal(inputs[0].idempotencyKey, inputs[1].idempotencyKey); assert.equal(inputs[1].productId, 'points_300');
  });

  test('积分：付款响应未确认后先读取原订单，不能再次创建订单', async (t) => {
    let paid = false; let creates = 0; let payments = 0; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => url.includes('/orders/') ? orderFixture({ status: paid ? 'paid' : 'pending' }) : defaults.get(url), post: async (url) => { if (url.endsWith('/pay')) { payments++; paid = true; throw new TestApiError('未确认', 503, 1504); } creates++; return orderFixture(); } })); t.after(page.unmount);
    await settle(); page.state.openPoints(product); await page.state.checkout.prepare(); await page.state.checkout.pay(); await page.state.checkout.pay();
    assert.equal(creates, 1); assert.equal(payments, 1); assert.equal(page.state.checkout.needsCheck, true);
    await page.state.checkout.inspect(); assert.equal(page.state.checkout.order.status, 'paid'); assert.equal(page.state.checkout.needsCheck, false); assert.equal(payments, 1);
  });

  test('积分：刷新后按用户恢复购买，读取失败不重放下单', async (t) => {
    const saved = { request: { kind: 'points', productId: 'points_300', paymentMethod: 'wechat', couponCode: '', idempotencyKey: 'request-test' } };
    let writes = 0; let key; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => url.endsWith('/orders') ? [orderFixture({ idempotencyKey: 'request-test' })] : defaults.get(url), post: async () => { writes++; } }), { session: { user: { id: 'user-test' } }, sessionStorage: { getItem: (value) => { key = value; return JSON.stringify(saved); }, setItem() {}, removeItem() {} } }); t.after(page.unmount);
    await settle(); assert.equal(key, 'starpage.checkout.user-test'); assert.equal(page.state.checkout.order.id, 'order-test'); assert.equal(page.state.checkout.purchase.name, '测试积分包'); assert.equal(writes, 0);
  });

  test('积分：二维码关闭后取消计时和在途读取，迟到成功不影响后续购买', async () => {
    let timer; let canceled = 0; let signal; const pending = deferred(); const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url, _query, options) => { if (url.includes('/orders/')) { signal = options?.signal; return pending.promise; } if (url.endsWith('/config')) return { features: { mockPayments: false, wechatPay: true }, site: { paymentMethods: ['wechat'] } }; return defaults.get(url); }, post: async (url) => url.endsWith('/wechat-native') ? { orderId: 'order-test', qrDataUrl: 'data:image/png;base64,TEST', expiresAt: '2099-01-01T00:00:00Z' } : orderFixture() }), { window: { setTimeout: (callback) => { timer = callback; return 1; }, clearTimeout: () => { canceled++; } } });
    try {
      await settle(); page.state.openPoints(product); await page.state.checkout.prepare(); await page.state.checkout.pay(); assert.equal(page.state.checkout.polling, true);
      const poll = timer(); await settle(); assert.ok(signal); page.state.checkout.closeIntent(); assert.equal(signal.aborted, true); assert.equal(page.state.checkout.polling, false);
      pending.resolve(orderFixture({ status: 'paid' })); await poll; assert.equal(page.state.checkout.order.status, 'pending'); assert.equal(page.state.checkout.needsCheck, true); assert.ok(canceled > 0);
    } finally { page.unmount(); }
  });

  test('积分：页面卸载后迟到二维码不会开启轮询', async () => {
    const pending = deferred(); let timers = 0; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => url.endsWith('/config') ? { features: { wechatPay: true }, site: { paymentMethods: ['wechat'] } } : defaults.get(url), post: async (url) => url.endsWith('/wechat-native') ? pending.promise : orderFixture() }), { window: { setTimeout: () => { timers++; return 1; } } });
    await settle(); page.state.openPoints(product); await page.state.checkout.prepare(); const pay = page.state.checkout.pay(); page.unmount();
    pending.resolve({ orderId: 'order-test', qrDataUrl: 'data:image/png;base64,TEST', expiresAt: '2099-01-01T00:00:00Z' }); await pay; assert.equal(timers, 0);
  });

  test('积分：二维码查询连续四次失败停止并提供手动重试', async (t) => {
    let timer; let reads = 0; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => { if (url.includes('/orders/')) { reads++; throw new Error('网络失败'); } if (url.endsWith('/config')) return { features: { wechatPay: true }, site: { paymentMethods: ['wechat'] } }; return defaults.get(url); }, post: async (url) => url.endsWith('/wechat-native') ? { orderId: 'order-test', qrDataUrl: 'data:image/png;base64,TEST', expiresAt: '2099-01-01T00:00:00Z' } : orderFixture() }), { window: { setTimeout: (callback) => { timer = callback; return 1; }, clearTimeout() {} } }); t.after(page.unmount);
    await settle(); page.state.openPoints(product); await page.state.checkout.prepare(); await page.state.checkout.pay(); for (let i = 0; i < 4; i++) await timer();
    assert.equal(reads, 4); assert.equal(page.state.checkout.polling, false); assert.match(page.state.checkout.pollMessage, /手动重试/);
  });

  test('积分：发票申请校验邮箱，未确认时查询已有记录而不重复申请', async (t) => {
    let writes = 0; let saved = false; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => { if (url.endsWith('/orders')) return [orderFixture({ status: 'paid' })]; if (url.endsWith('/invoices')) return saved ? [{ id: 'invoice-test', orderId: 'order-test', status: 'processing' }] : []; return defaults.get(url); }, post: async () => { writes++; saved = true; throw new TestApiError('未确认', 503, 1504); } })); t.after(page.unmount);
    await settle(); page.state.openInvoice(); Object.assign(page.state.invoiceForm, { title: '测试抬头', taxNumber: 'TEST-NUMBER', email: 'invalid' }); await page.state.createInvoice(); assert.equal(writes, 0);
    page.state.invoiceForm.email = 'invoice@example.invalid'; await page.state.createInvoice(); await page.state.createInvoice(); assert.equal(writes, 1);
    await page.state.inspectInvoice(); assert.equal(page.state.invoiceOpen.value, false); assert.equal(page.state.paidOrders.value.length, 0);
  });

  test('积分：退款申请未确认时保留原因并先查询订单', async (t) => {
    let writes = 0; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => url.includes('/orders/') ? orderFixture({ status: 'refund_requested' }) : defaults.get(url), post: async () => { writes++; throw new TestApiError('未确认', 503, 1504); } })); t.after(page.unmount);
    await settle(); page.state.openRefund(orderFixture({ status: 'paid' })); page.state.refundReason.value = '测试订单需要退款'; await page.state.submitRefundRequest(); await page.state.submitRefundRequest(); assert.equal(writes, 1); assert.equal(page.state.refundReason.value, '测试订单需要退款');
    await page.state.inspectRefund(); assert.equal(page.state.refundOrder.value.status, 'refund_requested'); await page.state.submitRefundRequest(); assert.equal(writes, 1);
  });

  test('积分：会员刷新失败不把已支付订单误报为付款失败', async (t) => {
    let paid = false; const defaults = billAPI();
    const page = mountPage('BillingView.vue', billAPI({ get: async (url) => { if (paid && url === '/api/v1/billing') throw new Error('账户刷新失败'); return defaults.get(url); }, post: async (url) => { if (url.endsWith('/pay')) { paid = true; return orderFixture({ status: 'paid' }); } return orderFixture(); } })); t.after(page.unmount);
    await settle(); page.state.openPoints(product); await page.state.checkout.prepare(); await page.state.checkout.pay();
    assert.equal(page.state.checkout.order.status, 'paid'); assert.equal(page.state.checkout.error, ''); assert.equal(page.state.state.overview.error, '账户刷新失败');
  });

  test('积分：复制失败显示提示，邀请链接进入本应用注册页并预填邀请码', async (t) => {
    const page = mountPage('BillingView.vue', billAPI(), { navigator: { clipboard: { writeText: async () => { throw new Error('拒绝'); } } } }); t.after(page.unmount);
    await settle(); await page.state.copyInvite(); assert.match(page.state.actionError.value, /手动复制/); assert.equal(page.state.inviteLink.value, 'https://studio.example.invalid/register?invite=invite-test');
    const register = mountPage('RegisterView.vue', {}, { route: { query: { invite: 'invite-test' } } }); t.after(register.unmount); assert.equal(register.state.inviteCode.value, 'invite-test');
  });
};
