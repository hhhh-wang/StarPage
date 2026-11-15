module.exports = ({ test, assert, vue, deferred, settle, ApiError, mountFile }) => {
  const authRoute = (query = {}) => vue.reactive({ path: '/login', fullPath: '/login', params: {}, query });
  const fill = state => { state.account.value = '1' + '0'.repeat(10); state.password.value = 'x'.repeat(12); };
  const anon = { user: vue.ref(null) };

  test('公共登录：默认无凭据且未同意协议，安全站内返回路径', async t => {
    let calls = 0, redirect;
    const page = await mountFile('pages/login.vue', {}, { route: authRoute({ redirect: '//outside.example.invalid' }), auth: { ...anon, login: async () => { calls++; } }, router: { replace: async value => { redirect = value; } } }); t.after(page.unmount);
    assert.equal(page.state.account.value, ''); assert.equal(page.state.password.value, ''); assert.equal(page.state.agree.value, false);
    fill(page.state); await page.state.submitLogin(); assert.equal(calls, 0); page.state.agree.value = true; await page.state.submitLogin(); assert.equal(calls, 1); assert.equal(redirect, '/');
  });

  test('公共登录：验证码只接受六位数字，提交期间禁止模式切换', async t => {
    let calls = 0; const pending = deferred();
    const page = await mountFile('pages/login.vue', {}, { route: authRoute({ redirect: '/square?type=card' }), auth: { ...anon, loginWithSMS: () => { calls++; return pending.promise; } } }); t.after(page.unmount);
    fill(page.state); page.state.agree.value = true; page.state.loginType.value = 'sms'; page.state.smsCode.value = 'abcdef'; await page.state.submitLogin(); assert.equal(calls, 0);
    page.state.smsCode.value = '1'.repeat(6); const send = page.state.submitLogin(); page.state.switchMode('register'); await page.state.submitLogin(); assert.equal(page.state.mode.value, 'login'); assert.equal(calls, 1); pending.reject(new ApiError('验证码失效', 401, 1001)); await send; assert.equal(page.state.errorMessage.value, '验证码失效');
  });

  test('公共注册：邀请码预填、重复提交保护、未确认后先尝试登录', async t => {
    let calls = 0, input;
    const page = await mountFile('pages/login.vue', {}, { route: authRoute({ mode: 'register', invite: 'invite-test', channel: 'channel-test' }), auth: { ...anon, register: async value => { calls++; input = value; throw new ApiError('未确认', 503, 1504); } } }); t.after(page.unmount);
    fill(page.state); page.state.agree.value = true; await page.state.submitRegister(); await page.state.submitRegister(); assert.equal(calls, 1); assert.equal(input.inviteCode, 'invite-test'); assert.equal(input.channelCode, 'channel-test'); assert.equal(page.state.uncertain.register, true);
    page.state.switchMode('login'); assert.equal(page.state.password.value, ''); assert.equal(page.state.blocked.value, false); page.state.switchMode('register'); assert.equal(page.state.blocked.value, true);
  });

  test('公共密码恢复：失败保留输入，未确认不重复重置，成功清理密码', async t => {
    let calls = 0;
    const page = await mountFile('pages/login.vue', { post: async () => { calls++; throw new ApiError('未确认', 503, 1504); } }, { route: authRoute({ mode: 'reset' }), auth: anon }); t.after(page.unmount);
    fill(page.state); page.state.smsCode.value = '1'.repeat(6); await page.state.submitReset(); await page.state.submitReset(); assert.equal(calls, 1); assert.equal(page.state.uncertain.reset, true); assert.ok(page.state.password.value);
    const success = await mountFile('pages/login.vue', { post: async () => ({}) }, { route: authRoute({ mode: 'reset' }), auth: anon }); t.after(success.unmount); fill(success.state); success.state.smsCode.value = '1'.repeat(6); await success.state.submitReset(); assert.equal(success.state.mode.value, 'login'); assert.equal(success.state.password.value, ''); assert.equal(success.state.smsCode.value, ''); assert.match(success.state.message.value, /旧设备/);
  });

  test('公共验证码：不同用途倒计时隔离，卸载后的响应不创建计时器', async () => {
    const pending = deferred(); let timers = 0, clear = 0;
    const page = await mountFile('pages/login.vue', { post: () => pending.promise }, { route: authRoute(), auth: anon, window: { setInterval: () => { timers++; return 1; }, clearInterval: () => { clear++; } } });
    fill(page.state); page.state.loginType.value = 'sms'; const send = page.state.sendCode(); page.unmount(); pending.resolve({}); await send; assert.equal(timers, 0);
    const purposes = [];
    const active = await mountFile('pages/login.vue', { post: async (_url, body) => { purposes.push(body.purpose); return {}; } }, { route: authRoute(), auth: anon, window: { setInterval: () => { timers++; return 1; }, clearInterval: () => { clear++; } } });
    try { fill(active.state); await active.state.sendCode(); active.state.switchMode('reset'); await active.state.sendCode(); assert.deepEqual(purposes, ['login','reset']); assert.equal(active.state.countdowns.login, 60); assert.equal(active.state.countdowns.reset, 60); assert.equal(timers, 1); } finally { active.unmount(); }
    assert.equal(clear, 1);
  });

  test('儿童首页：读取失败可重试，不自动开启儿童模式或调用私有目录', async t => {
    let failed = true; const paths = [];
    const page = await mountFile('pages/kids/index.vue', { get: async url => { paths.push(url); if (failed) throw new Error('暂不可用'); return { greeting: '今天想创造什么？', works: [{ id: 'work', title: '小星星', authorName: '作者', tags: ['成长'] }], courses: [], tools: [{ key: 'chat', name: '故事助手' }], policy: {} }; } }, { auth: { user: vue.ref({ id: 'user-test', kidMode: false }) } }); t.after(page.unmount);
    assert.equal(page.state.error.value.message, '暂不可用'); assert.equal(page.auth.user.value.kidMode, false); failed = false; await page.state.refresh(); assert.equal(page.state.visibleTools.value[0].key, 'chat'); page.state.query.value = '不存在'; assert.equal(page.state.works.value.length, 0); assert.ok(paths.every(value => value === '/api/public/v1/kids/home'));
  });

  test('存证：查询响应区分状态校验与作品可读性，切换编号后更新', async t => {
    const route = vue.reactive({ params: { certificateNo: 'certificate-one' }, query: {} });
    const requests = [];
    const page = await mountFile('pages/notary/[certificateNo].vue', { get: async url => { requests.push(url); return { valid: false, statusValid: false, signatureValid: true, snapshotAvailable: true, metadataMatches: true, contentHashMatches: true, publicationReadable: false, certificate: { certificateNo: url.split('/').at(-1), status: 'revoked' } }; } }, { route }); t.after(page.unmount);
    assert.equal(page.state.checks.value[0].passed, false); assert.equal(page.state.data.value.signatureValid, true); route.params.certificateNo = 'certificate-two'; await settle(); assert.equal(page.state.input.value, 'certificate-two'); assert.match(requests.at(-1), /certificate-two$/);
  });

  test('存证：输入校验与网络失败保留真实错误，复制失败可恢复', async t => {
    let navigated = '';
    const page = await mountFile('pages/notary/[certificateNo].vue', { get: async () => { throw new Error('网络不可用'); } }, { route: vue.reactive({ params: { certificateNo: 'certificate-test' }, query: {} }), router: { push: async path => { navigated = path; } }, navigator: { clipboard: { writeText: async () => { throw new Error('denied'); } } } }); t.after(page.unmount);
    assert.equal(page.state.error.value.message, '网络不可用'); page.state.input.value = 'invalid / path'; await page.state.search(); assert.equal(navigated, ''); page.state.input.value = 'SP-valid-test'; await page.state.search(); assert.equal(navigated, '/notary/SP-valid-test'); await page.state.copy('hash'); assert.match(page.state.copied.value, /手动复制/);
  });
};
