<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { formatApiError } from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import { SITE_BASE_URL } from '../lib/api';
import { orgRedirect } from '../lib/navigation';
import { useOrgSession } from '../stores/session';

type LoginField = 'code' | 'account' | 'password';

const route = useRoute();
const router = useRouter();
const session = useOrgSession();
const organizationCode = ref('');
const username = ref('');
const password = ref('');
const loading = ref(false);
const showPassword = ref(false);
const invalidField = ref<LoginField>();
const error = ref('');
const educationLink = educationURL();
let disposed = false;

function educationURL() {
  try {
    const url = new URL('/edu', SITE_BASE_URL);
    return ['http:', 'https:'].includes(url.protocol) && !url.username && !url.password ? url.href : '';
  } catch {
    return '';
  }
}

function clearError(field?: LoginField) {
  if (field && invalidField.value && field !== invalidField.value) return;
  invalidField.value = undefined;
  error.value = '';
}

async function invalid(field: LoginField, message: string) {
  invalidField.value = field;
  error.value = message;
  await nextTick();
  if (!disposed) document.getElementById('org-login-' + field)?.focus();
}

async function submit() {
  if (loading.value) return;
  clearError();
  const code = organizationCode.value.trim();
  const name = username.value.trim();
  const secret = password.value;
  if (!/^[a-zA-Z0-9_-]{2,20}$/.test(code)) {
    return invalid('code', '学校编码需为 2–20 位字母、数字、下划线或短横线。');
  }
  if (!name || name.length > 32) {
    return invalid('account', '请填写管理员账号或教师手机号，最多 32 个字符。');
  }
  if (!secret || Array.from(secret).length > 128) {
    return invalid('password', '请填写密码，最多 128 个字符。');
  }

  loading.value = true;
  showPassword.value = false;
  try {
    const restored = await session.login(code, name, secret);
    if (disposed) return;
    password.value = '';
    if (restored) {
      await router.replace(orgRedirect(route.query.redirect, permission => session.can(permission)));
    } else if (session.loadError) {
      await router.replace({ path: '/session', query: { redirect: route.query.redirect } });
    } else {
      error.value = '登录未完成，请重新验证。';
    }
  } catch (failure) {
    if (!disposed) error.value = formatApiError(failure);
  } finally {
    loading.value = false;
  }
}

onBeforeUnmount(() => {
  disposed = true;
  password.value = '';
});
</script>

<template>
  <main class="org-login-page org-entry-login">
    <div class="org-login-spread org-panel">
      <div class="org-login-art" aria-hidden="true"></div>
      <section class="org-login-panel">
        <form class="org-login-form" aria-labelledby="org-login-title" novalidate @submit.prevent="submit">
          <header class="org-login-header">
            <div class="org-login-brand org-brand">
              <span class="starpage-mark" aria-hidden="true"></span>
              <strong>星页教育</strong>
            </div>
            <a v-if="educationLink" class="org-entry-back org-text-btn" :href="educationLink" target="_blank" rel="noopener">
              查看教育公开页<OrgIcon name="chevron-right" :size="16" />
            </a>
          </header>

          <h1 id="org-login-title">进入机构空间</h1>
          <p class="org-login-subtitle">管理员使用机构账号，教师使用登记的手机号。</p>

          <fieldset class="org-login-fields" :disabled="loading">
            <div class="org-field">
              <label for="org-login-code">学校编码</label>
              <div class="org-login-input">
                <OrgIcon name="building" />
                <input
                  id="org-login-code" v-model="organizationCode" name="organizationCode"
                  autocomplete="organization" autocapitalize="none" :spellcheck="false"
                  maxlength="20" required placeholder="请输入学校提供的编码"
                  :aria-invalid="invalidField === 'code'"
                  :aria-describedby="invalidField === 'code' ? 'org-code-error' : undefined"
                  @input="clearError('code')"
                />
              </div>
              <p v-if="invalidField === 'code'" id="org-code-error" role="alert">{{ error }}</p>
            </div>

            <div class="org-field">
              <label for="org-login-account">管理员账号 / 教师手机号</label>
              <div class="org-login-input">
                <OrgIcon name="users" />
                <input
                  id="org-login-account" v-model="username" name="username"
                  autocomplete="username" autocapitalize="none" :spellcheck="false"
                  maxlength="32" required placeholder="请输入机构账号或教师手机号"
                  :aria-invalid="invalidField === 'account'"
                  :aria-describedby="invalidField === 'account' ? 'org-account-error' : undefined"
                  @input="clearError('account')"
                />
              </div>
              <p v-if="invalidField === 'account'" id="org-account-error" role="alert">{{ error }}</p>
            </div>

            <div class="org-field">
              <label for="org-login-password">密码</label>
              <div class="org-login-input org-password">
                <OrgIcon name="shield" />
                <input
                  id="org-login-password" v-model="password" name="password"
                  :type="showPassword ? 'text' : 'password'" autocomplete="current-password"
                  autocapitalize="none" :spellcheck="false" maxlength="128" required placeholder="请输入密码"
                  :aria-invalid="invalidField === 'password'"
                  :aria-describedby="invalidField === 'password' ? 'org-password-error' : undefined"
                  @input="clearError('password')"
                />
                <button
                  type="button" :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                  :aria-pressed="showPassword" @click="showPassword = !showPassword"
                >
                  <OrgIcon name="eye" :size="20" />
                </button>
              </div>
              <p v-if="invalidField === 'password'" id="org-password-error" role="alert">{{ error }}</p>
            </div>
          </fieldset>

          <p v-if="error && !invalidField" class="org-form-error" role="alert">{{ error }}</p>
          <button class="org-login-submit org-primary" :disabled="loading" :aria-busy="loading" type="submit" aria-live="polite">
            {{ loading ? '正在验证机构…' : '进入学校工作台' }}
            <OrgIcon :name="loading ? 'clock' : 'chevron-right'" :size="20" />
          </button>
          <p class="org-login-legal">
            学校编码和账号由机构管理员分配。<br />
            学生请使用创作端账号进入学习空间。
          </p>
        </form>
      </section>
    </div>
  </main>
</template>

<style scoped>
.org-entry-login {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  min-height: 100svh;
  padding: clamp(20px, 4vw, 64px);
  overflow-wrap: anywhere;
}

.org-login-spread {
  display: grid;
  grid-template-columns: minmax(0, 46fr) minmax(0, 54fr);
  width: min(100%, 1040px);
  min-height: min(720px, 78svh);
  overflow: hidden;
  border-radius: 20px;
}

.org-login-art {
  background: var(--org-green-soft) url("@starpage/ui/art/campus.webp") center 52% / cover no-repeat;
}

.org-login-panel {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  place-items: center;
  padding: clamp(30px, 5vh, 56px) clamp(28px, 5vw, 72px);
}

.org-login-form {
  width: min(100%, 420px);
}

.org-login-header {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 32px;
}

.org-login-brand {
  color: var(--org-forest);
}

.org-entry-back {
  gap: 2px;
  min-height: 40px;
  font-size: 13px;
  font-weight: 500;
}

.org-login-form h1 {
  margin: 0;
  color: var(--org-forest);
  font-size: clamp(27px, 3.2vw, 34px);
  line-height: 1.35;
}

.org-login-subtitle {
  margin: 8px 0 0;
  color: var(--org-muted);
  line-height: 1.7;
}

.org-login-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 18px;
  min-width: 0;
  margin: 26px 0 24px;
  padding: 0;
  border: 0;
}

.org-login-input {
  position: relative;
}

.org-login-input > svg {
  position: absolute;
  top: 50%;
  left: 14px;
  transform: translateY(-50%);
  color: var(--org-muted);
  pointer-events: none;
}

.org-login-input input {
  min-height: 48px;
  padding-left: 43px;
  font-size: 16px;
}

.org-login-input input::placeholder {
  color: var(--org-muted);
  font-size: 14px;
}

.org-login-input input[aria-invalid="true"] {
  border-color: var(--org-rose);
  box-shadow: 0 0 0 3px var(--org-rose-soft);
}

.org-password input {
  padding-right: 50px;
}

.org-password button {
  position: absolute;
  top: 50%;
  right: 3px;
  transform: translateY(-50%);
  display: grid;
  place-items: center;
  width: 42px;
  height: 42px;
  border: 0;
  border-radius: var(--org-control-radius);
  color: var(--org-muted);
  background: transparent;
}

.org-password button:is(:enabled:hover, [aria-pressed="true"]) {
  color: var(--org-green);
  background: var(--org-green-soft);
}

.org-field [role="alert"] {
  margin: 0;
  color: var(--org-rose);
  font-size: 13px;
  font-weight: 400;
}

.org-login-submit {
  width: 100%;
  min-height: 50px;
  padding: 12px 16px;
  font-size: 16px;
}

.org-login-submit:disabled {
  cursor: wait;
}

.org-login-legal {
  margin: 24px 0 0;
  padding-top: 18px;
  border-top: 1px solid var(--org-line);
  color: var(--org-muted);
  font-size: 13px;
  line-height: 1.8;
}

@media (max-width: 900px) {
  .org-login-spread {
    grid-template-columns: minmax(0, 42fr) minmax(0, 58fr);
  }

  .org-login-panel {
    padding: 32px 26px;
  }
}

@media (max-width: 700px) {
  .org-entry-login {
    padding: 16px;
  }

  .org-login-spread {
    grid-template-columns: minmax(0, 1fr);
    width: min(100%, 480px);
    min-height: 0;
  }

  .org-login-art {
    grid-row: 2;
    min-height: clamp(108px, 36vw, 170px);
    background-image: url("@starpage/ui/art/campus-wide.webp");
    background-position: center;
  }

  .org-login-panel {
    padding: 24px clamp(16px, 5vw, 28px);
  }

  .org-login-header {
    margin-bottom: 22px;
  }

  .org-login-fields {
    gap: 16px;
    margin: 20px 0;
  }

  .org-login-legal {
    margin-top: 20px;
    padding-top: 14px;
  }
}
</style>
