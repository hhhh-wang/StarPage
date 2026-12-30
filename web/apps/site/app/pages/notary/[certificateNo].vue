<script setup lang="ts">
import { computed, ref, watch } from "vue";
import SiteIcon from "~/components/SiteIcon.vue";
import { useSiteApi } from "~/composables/useSiteApi";
import type { NotaryVerification } from "~/types";

const route = useRoute();
const router = useRouter();
const api = useSiteApi();
const certificateNo = computed(() => String(route.params.certificateNo || "").trim());
const input = ref(certificateNo.value);
const inputField = ref<HTMLInputElement | null>(null);
const inputClipped = ref(false);
const inputError = ref("");
const copied = ref("");
let copyRequest = 0;

const { data, error, pending, refresh } = await useAsyncData(
  () => `notary:${certificateNo.value}`,
  () => api.get<NotaryVerification>(`/api/public/v1/notary/${encodeURIComponent(certificateNo.value)}`),
);

const notFound = computed(() => error.value?.status === 404);
const certificate = computed(() => {
  const record = data.value?.certificate;
  return record?.certificateNo === certificateNo.value ? record : undefined;
});

// 保留签发记录的原始精度和时区，避免浏览器和服务端按各自的本地时间转换。
const issuedAt = computed(() => certificate.value?.issuedAt?.replace("T", " ").replace(/Z$/, " UTC"));

const certificateStatus = computed(() => {
  const status = certificate.value?.status;
  if (status === "active") return "有效";
  if (status === "revoked") return "已撤销";
  return status || "未提供";
});

const checks = computed(() => {
  const result = data.value;
  if (!result) return [];
  return [
    { name: "证书有效状态", passed: result.statusValid },
    { name: "签名与算法", passed: result.signatureValid },
    { name: "存证快照可读取", passed: result.snapshotAvailable },
    { name: "快照哈希一致", passed: result.snapshotAvailable ? result.contentHashMatches : null },
    { name: "作品与作者标识一致", passed: result.snapshotAvailable ? result.metadataMatches : null },
  ];
});

async function search() {
  if (pending.value) return;
  const value = input.value.trim();
  if (!/^[A-Za-z0-9_-]{1,120}$/.test(value)) {
    inputError.value = "请输入完整证书编号，仅包含字母、数字、横线或下划线。";
    inputField.value?.focus();
    return;
  }
  inputError.value = "";
  input.value = value;
  if (value === certificateNo.value) {
    await refresh();
  } else {
    await router.push(`/notary/${encodeURIComponent(value)}`);
  }
}

async function copy(value: string, label = "编号或哈希") {
  const request = ++copyRequest;
  copied.value = "";
  let message: string;
  try {
    await navigator.clipboard.writeText(value);
    message = `${label}已复制。`;
  } catch {
    message = `浏览器未允许复制，请选中${label}手动复制。`;
  }
  if (request === copyRequest) copied.value = message;
}

function checkInputWidth() {
  const field = inputField.value;
  inputClipped.value = !!field?.value && field.scrollWidth > field.clientWidth;
}

watch(input, checkInputWidth, { flush: "post" });
watch(inputField, (field, _, onCleanup) => {
  if (!field) return;
  const observer = new ResizeObserver(checkInputWidth);
  observer.observe(field);
  onCleanup(() => observer.disconnect());
});

watch(certificateNo, value => {
  input.value = value;
  inputError.value = "";
});

watch([certificateNo, pending], () => {
  copyRequest++;
  copied.value = "";
});

useSeoMeta({
  title: computed(() => `${certificate.value?.certificateNo || "数字存证"} · 星页验真`),
  description: "查询星页数字作品存证的签名、快照哈希与证书状态。",
});
</script>

<template>
  <div class="verification-page">
    <header class="verification-header">
      <div>
        <h1>数字作品存证验真</h1>
        <p>输入证书编号，核对签名、快照哈希与当前有效状态。</p>
      </div>
      <form class="verification-search" :aria-busy="pending" @submit.prevent="search">
        <label for="certificate-input">证书编号</label>
        <div class="verification-entry">
          <input
            id="certificate-input"
            ref="inputField"
            v-model="input"
            maxlength="120"
            placeholder="输入完整证书编号"
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
            enterkeyhint="search"
            :aria-invalid="!!inputError"
            :aria-describedby="inputError ? 'certificate-input-error' : undefined"
            @input="inputError = ''"
          />
          <code v-if="inputClipped" class="verification-preview" aria-hidden="true">{{ input }}</code>
          <button class="public-primary-cta" type="submit" :disabled="pending">
            <SiteIcon name="search" :size="18" />
            {{ pending ? "核验中…" : "查询证书" }}
          </button>
        </div>
        <span v-if="inputError" id="certificate-input-error" class="verification-input-error" role="alert">
          {{ inputError }}
        </span>
      </form>
    </header>

    <div v-if="pending" class="site-empty" role="status">
      <SiteIcon name="clock" :size="30" />
      正在核验存证记录…
    </div>
    <div
      v-else-if="error || !data || !certificate"
      class="verification-failure"
      :class="notFound ? 'site-empty' : 'site-error'"
      role="alert"
    >
      <h2>{{ notFound ? error?.message || "未找到对应证书" : "证书查询未完成" }}</h2>
      <p v-if="notFound">请核对证书编号中的字母大小写、数字和连接符，再次查询。</p>
      <p v-else-if="error">{{ error.message }}</p>
      <p v-else-if="data?.certificate">返回的证书编号与查询编号不一致。</p>
      <p v-else>暂未收到完整的证书记录。</p>
      <button type="button" class="public-secondary-cta" @click="search">重新查询</button>
    </div>

    <section v-else class="verification-result" :class="{ valid: data.valid }" aria-labelledby="verification-title">
      <div class="verification-status">
        <SiteIcon :name="data.valid ? 'shield' : 'close'" :size="30" />
        <div role="status">
          <h2 id="verification-title">{{ data.valid ? "存证验真通过" : "存证验真未通过" }}</h2>
          <p>{{ data.message }}</p>
        </div>
        <div v-if="data.valid" class="verification-actions">
          <NuxtLink v-if="data.publicationReadable && certificate.publicationId" :to="`/read/${encodeURIComponent(certificate.publicationId)}`">
            阅读对应作品 <SiteIcon name="arrow-right" :size="18" />
          </NuxtLink>
          <p v-else-if="!data.publicationReadable" class="site-help">证书记录通过核验，但作品当前未公开，无法进入阅读。</p>
        </div>
      </div>

      <div class="verification-body">
        <section class="verification-record">
          <h3>证书信息</h3>
          <dl class="verification-details">
            <div>
              <dt>作品名称</dt>
              <dd><strong>{{ certificate.title }}</strong></dd>
            </div>
            <div>
              <dt>记录作者</dt>
              <dd>{{ certificate.ownerName || "未记录显示名称" }}</dd>
            </div>
            <div>
              <dt>证书状态</dt>
              <dd>{{ certificateStatus }}</dd>
            </div>
            <div>
              <dt>签发机构</dt>
              <dd>{{ certificate.issuer }}</dd>
            </div>
            <div>
              <dt>签发时间</dt>
              <dd>
                <time v-if="issuedAt" :datetime="certificate.issuedAt">{{ issuedAt }}</time>
                <span v-else>未提供</span>
              </dd>
            </div>
            <div>
              <dt>哈希 / 签名算法</dt>
              <dd>{{ certificate.hashAlgorithm }} / {{ certificate.signatureMethod }}</dd>
            </div>
            <div>
              <dt>证书编号</dt>
              <dd>
                <code>{{ certificate.certificateNo }}</code>
                <button type="button" @click="copy(certificate.certificateNo, '证书编号')">复制编号</button>
              </dd>
            </div>
            <div>
              <dt>内容哈希</dt>
              <dd v-if="certificate.contentHash">
                <code>{{ certificate.contentHash }}</code>
                <button type="button" @click="copy(certificate.contentHash, '内容哈希')">复制哈希</button>
              </dd>
              <dd v-else>未提供</dd>
            </div>
          </dl>
          <p v-if="copied" class="site-help" role="status">{{ copied }}</p>
        </section>

        <section class="verification-review">
          <h3>核验明细</h3>
          <ul class="verification-checks">
            <li v-for="check in checks" :key="check.name">
              <span>{{ check.name }}</span>
              <strong v-if="check.passed === null" class="unavailable">无法核对</strong>
              <strong v-else :class="{ passed: check.passed }">
                <SiteIcon :name="check.passed ? 'check' : 'close'" :size="17" />
                {{ check.passed ? "通过" : "未通过" }}
              </strong>
            </li>
          </ul>
        </section>
      </div>
    </section>

    <footer class="verification-footer">
      <p class="verification-note">该证书是星页对发布快照生成的哈希与服务端签名记录，不等同于区块链公链存证或法律意义上的公证。核验不代表独立确认作品著作权归属。</p>
      <NuxtLink to="/square"><SiteIcon name="arrow-left" :size="17" />返回作品广场</NuxtLink>
    </footer>
  </div>
</template>

<style scoped>
.verification-page > header { margin-bottom: 32px; }
.verification-page h1 { font-size: clamp(28px,3vw,40px); margin: 16px 0; }
.verification-page header p:not(.public-eyebrow) { font-size: 16px; color: var(--public-muted); }
.verification-search { margin-top: 24px; }
.verification-search input {
  flex: 1;
  min-width: 0;
  min-height: 46px;
  padding: 12px;
  border: 1px solid var(--public-line-strong);
  border-radius: 8px;
  background: #fff;
  font-size: 16px;
}
.verification-page button {
  min-height: 40px;
  padding: 9px 16px;
  border: 1px solid var(--public-line-strong);
  border-radius: 8px;
  background: #fff;
  font-size: 14px;
  cursor: pointer;
}
.verification-page button:disabled { opacity: .5; cursor: not-allowed; }
.verification-result.valid { border-color: #b7d5bf; }
.verification-status > svg { flex-shrink: 0; }
.verification-status p { line-height: 1.8; }
.verification-checks { border-radius: 12px; }
.verification-checks li span { flex: 1; }
.verification-checks li strong { font-size: 13px; }
.verification-details > div { padding-bottom: 18px; }
.verification-details dd { line-height: 1.8; }
.verification-details code { font-family: var(--font-ui); overflow-wrap: anywhere; }
.verification-actions { display: flex; align-items: center; gap: 18px; flex-wrap: wrap; font-size: 15px; }
.verification-actions a { padding: 10px 0; }

@media (max-width: 760px) {
  .verification-page { margin-top: 32px; }
}

.verification-page {
  --record-gap: clamp(18px, 2.5vw, 32px);
  width: min(1080px, calc(100% - var(--public-gutter) * 2));
  margin: clamp(30px, 4vw, 56px) auto clamp(44px, 5vw, 76px);
  overflow-wrap: anywhere;
}

.verification-page > .verification-header {
  display: grid;
  grid-template-columns: minmax(0, .9fr) minmax(0, 1fr);
  align-items: start;
  gap: 20px var(--record-gap);
  margin-bottom: 28px;
}

.verification-header h1 { margin: 0; font-size: clamp(26px, 3vw, 36px); line-height: 1.35; }
.verification-header p { margin: 8px 0 0; color: var(--public-muted); }
.verification-search {
  container: verification-search / inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  margin: 0;
}
.verification-search label { font-size: 14px; font-weight: 600; }
.verification-entry { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 8px 10px; }
.verification-entry input {
  width: 100%;
  min-width: 0;
  min-height: 46px;
  padding: 9px 12px;
  border: 1px solid var(--public-line-strong);
  border-radius: var(--sp-field-radius);
  color: var(--public-ink);
  background: var(--public-surface);
  font-size: 16px;
}

.verification-entry input[aria-invalid="true"] { border-color: var(--public-rose); }
.verification-preview {
  grid-row: 2;
  grid-column: 1 / -1;
  color: var(--public-ink-soft);
  font-size: 14px;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  user-select: all;
}
.verification-input-error { color: var(--public-rose); font-size: 14px; }
.verification-entry button {
  min-height: 46px;
  border-color: transparent;
  border-radius: var(--sp-field-radius);
  background: var(--public-violet);
  color: white;
}

.verification-entry button:enabled:hover { background: var(--sp-accent-active); }
.verification-entry button:disabled { cursor: wait; opacity: .65; }

@container verification-search (max-width: 490px) {
  .verification-entry { grid-template-columns: minmax(0, 1fr); }
}

.verification-failure h2 { margin: 0; font-size: 20px; }
.verification-failure button { border-radius: var(--sp-field-radius); }

.verification-result {
  padding: 0;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-panel-radius);
  background: var(--public-surface);
  box-shadow: var(--sp-shadow);
}

.verification-status {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 12px;
  padding: 22px var(--record-gap);
  border-radius: var(--sp-panel-radius) var(--sp-panel-radius) 0 0;
  color: var(--public-rose);
  background: var(--public-coral-soft);
}

.verification-result.valid .verification-status { color: var(--public-forest); background: var(--public-forest-soft); }
.verification-status > svg { align-self: start; margin-top: 2px; }
.verification-status h2 { margin: 0; font-size: clamp(21px, 2vw, 26px); line-height: 1.4; }
.verification-status p { margin: 4px 0 0; color: var(--public-ink-soft); font-size: 14px; }
.verification-actions { max-width: 18em; }
.verification-actions a,
.verification-footer a {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 44px;
  color: var(--sp-accent-active);
  font-size: 14px;
  font-weight: 600;
}

.verification-page a:hover { text-decoration: underline; text-underline-offset: 4px; }

.verification-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(260px, 32%);
  gap: var(--record-gap);
  padding: var(--record-gap);
}

.verification-body h3 { margin: 0; font-size: 18px; }
.verification-review { padding-left: var(--record-gap); border-left: 1px solid var(--public-line); }

.verification-checks,
.verification-details {
  display: grid;
  gap: 0;
  margin: 10px 0 0;
  padding: 0;
  list-style: none;
  background: transparent;
}

.verification-details > div,
.verification-checks li {
  display: grid;
  grid-template-columns: 7.5em minmax(0, 1fr);
  align-items: baseline;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--public-line);
  font-size: 15px;
}

.verification-details > div:last-child,
.verification-checks li:last-child { border: 0; padding-bottom: 0; }
.verification-details dt { color: var(--public-muted); font-size: 14px; }
.verification-details dd {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
  margin: 0;
  overflow-wrap: anywhere;
}

.verification-details code { flex: 1 1 12em; min-width: 0; font-size: 14px; user-select: all; }
.verification-details button {
  min-height: 40px;
  padding: 7px 12px;
  border: 1px solid var(--public-line);
  border-radius: var(--sp-field-radius);
  color: var(--sp-accent-active);
  background: var(--public-surface);
  font-size: 13px;
}

.verification-details button:hover { background: var(--public-violet-soft); border-color: currentColor; }
.verification-record .site-help { margin: 12px 0 0; color: var(--public-ink-soft); }
.verification-checks li { grid-template-columns: minmax(0, 1fr) auto; gap: 8px; font-size: 14px; }
.verification-checks strong {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--public-rose);
  font-size: 13px;
}

.verification-checks .passed { color: var(--public-forest); }
.verification-checks .unavailable { color: var(--public-muted); }
.verification-footer { display: flex; align-items: start; gap: 8px 30px; margin-top: 20px; }
.verification-note { flex: 1; margin: 0; color: var(--public-muted); font-size: 13px; line-height: 1.9; }

@media (max-width: 900px) {
  .verification-page > .verification-header,
  .verification-body { grid-template-columns: minmax(0, 1fr); }
  .verification-review {
    order: -1;
    padding: 0 0 var(--record-gap);
    border: 0;
    border-bottom: 1px solid var(--public-line-strong);
  }
}

@media (max-width: 640px) {
  .verification-page > .verification-header { margin-bottom: 20px; }
  .verification-status { grid-template-columns: auto minmax(0, 1fr); gap: 6px 10px; }
  .verification-actions { grid-column: 2; max-width: none; }
  .verification-details > div { grid-template-columns: minmax(0, 1fr); gap: 4px; }
  .verification-footer { flex-direction: column; }
}
</style>
