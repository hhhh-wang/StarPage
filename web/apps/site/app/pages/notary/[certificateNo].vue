<script setup lang="ts">
import type { NotaryVerification } from "~/types";

const route = useRoute();
const api = useSiteApi();
const certificateNo = String(route.params.certificateNo || "");
const { data, error } = await useAsyncData(`notary-${certificateNo}`, () =>
  api.get<NotaryVerification>(`/api/public/v1/notary/${encodeURIComponent(certificateNo)}`),
);
const certificate = computed(() => data.value?.certificate);

useSeoMeta({
  title: computed(() => `${certificate.value?.certificateNo || "数字存证"} · 星页验真`),
  description: computed(() => certificate.value ? `${certificate.value.title} 的数字作品存证验真结果。` : "星页数字作品存证验真。"),
});
</script>

<template>
  <div class="notary-verify-page">
    <header><NuxtLink to="/" class="notary-brand">星页 · 数字作品存证</NuxtLink><NuxtLink to="/square">返回作品广场</NuxtLink></header>
    <main v-if="error" class="notary-verify-result invalid">
      <span class="notary-verify-symbol">×</span><p class="public-eyebrow">CERTIFICATE NOT FOUND</p><h1>未找到这张存证证书</h1><p>请检查证书编号或验真链接是否完整。</p>
    </main>
    <main v-else-if="data && certificate" class="notary-verify-result" :class="{ valid: data.valid, invalid: !data.valid }">
      <span class="notary-verify-symbol">{{ data.valid ? "✓" : "!" }}</span>
      <p class="public-eyebrow">STARPAGE CERTIFICATE VERIFICATION</p>
      <h1>{{ data.valid ? "存证验真通过" : "存证验真未通过" }}</h1>
      <p class="notary-verify-message">{{ data.message }}</p>
      <div class="notary-verify-card">
        <div><span>作品</span><strong>{{ certificate.title }}</strong></div>
        <div><span>作者</span><strong>{{ certificate.ownerName }}</strong></div>
        <div><span>证书编号</span><code>{{ certificate.certificateNo }}</code></div>
        <div><span>签发机构</span><strong>{{ certificate.issuer }}</strong></div>
        <div><span>签发时间</span><strong>{{ new Date(certificate.issuedAt).toLocaleString("zh-CN") }}</strong></div>
        <div><span>哈希算法</span><strong>{{ certificate.hashAlgorithm }}</strong></div>
        <div class="full"><span>内容哈希</span><code>{{ certificate.contentHash }}</code></div>
        <div class="full"><span>签名方式</span><strong>{{ certificate.signatureMethod }}</strong></div>
      </div>
      <div class="notary-verify-checks"><span :class="{ ok: data.signatureValid }">签名校验</span><span :class="{ ok: data.contentHashMatches }">快照哈希比对</span><span :class="{ ok: data.valid }">证书完整性</span></div>
      <NuxtLink :to="`/read/${certificate.publicationId}`" class="public-primary-cta">阅读作品</NuxtLink>
      <p class="notary-verify-note">该证书是星页服务端对发布快照生成的哈希与签名记录，不等同于区块链公链存证或法律意义上的公证。</p>
    </main>
  </div>
</template>
