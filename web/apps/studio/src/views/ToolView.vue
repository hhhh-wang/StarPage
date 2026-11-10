<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobEstimate, JobList, PromptPreset, Style, Tool, Voice } from "../types";

type ChatMessage = { role: "user" | "assistant"; content: string; pending?: boolean };

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const tool = ref<Tool | null>(null);
const styles = ref<Style[]>([]);
const voices = ref<Voice[]>([]);
const loading = ref(true);
const prompt = ref("");
const ratio = ref("4:3");
const count = ref(1);
const style = ref("柔光水彩");
const voice = ref("star-gentle");
const speed = ref(0.92);
const duration = ref(5);
const resolution = ref("1080p");
const referenceURL = ref("");
const referenceName = ref("");
const uploading = ref(false);
const generating = ref(false);
const activeJob = ref<Job | null>(null);
const estimate = ref<JobEstimate | null>(null);
const estimating = ref(false);
const results = ref<string[]>([]);
const textResult = ref("");
const audioUrl = ref("");
const chatMessages = ref<ChatMessage[]>([
  {
    role: "assistant",
    content: "你好，我是星页的创作助手。可以和我一起构思故事、拆解分镜、润色旁白，或者把一句模糊的灵感变清楚。",
  },
]);
const chatInput = ref("");
const chatSending = ref(false);
const presets = ref<PromptPreset[]>([]);
const history = ref<Job[]>([]);
const historyLoading = ref(false);
const presetOpen = ref(false);
const presetName = ref("");
const presetShared = ref(false);
const savingPreset = ref(false);
let watcher: JobWatcher | null = null;
let estimateTimer: number | undefined;

const isChat = computed(() => tool.value?.key === "chat");
const isAudio = computed(() => tool.value?.capability === "tts");
const isTextOnly = computed(() => tool.value?.capability === "text" && !isChat.value);
const isVideo = computed(() => tool.value?.capability === "video");
const isImageTool = computed(() => tool.value?.capability === "image" || tool.value?.capability === "image_edit");
const cost = computed(() => estimate.value?.cost ?? ((session.plan?.level ? tool.value?.memberPoints : tool.value?.points) ?? 0));
const canGenerate = computed(() => {
  if (generating.value) return false;
  if (isChat.value) return Boolean(chatInput.value.trim());
  if (isAudio.value) return Boolean(prompt.value.trim());
  return Boolean(prompt.value.trim());
});
const examples = computed(() => {
  switch (tool.value?.key) {
    case "text-to-image":
      return ["月光下的云朵邮局，纸鹤停在窗口", "会发光的森林，一个孩子提着旧提灯", "城市屋顶上的秘密花园"];
    case "ai-video":
      return ["一颗种子乘着风穿过城市，最终落在屋顶花园", "小狐狸在雨天的商店里整理发光的瓶子"];
    case "chat":
      return ["帮我构思一个关于“最后一颗星星”的绘本故事", "这个结尾太平了，可以怎样改得更有余味？"];
    case "tts":
      return ["月亮升起来的时候，云朵邮局才真正开始营业。"];
    default:
      return ["一个孩子在云朵上写信，温柔治愈的儿童绘本插画"];
  }
});
const ratios = ["1:1", "4:3", "3:4", "16:9", "9:16"];
const relevantPresets = computed(() => {
  const key = tool.value?.key || "";
  return presets.value.filter((preset) => !preset.toolKey || preset.toolKey === key);
});
const recentPresets = computed(() => relevantPresets.value.filter((preset) => preset.lastUsedAt).slice(0, 3));
const officialPresets = computed(() => relevantPresets.value.filter((preset) => preset.official && !preset.lastUsedAt));
const myPresets = computed(() => relevantPresets.value.filter((preset) => !preset.official));

async function load() {
  loading.value = true;
  try {
    const [toolData, styleData, voiceData, presetData] = await Promise.all([
      api.get<Tool>(`/api/v1/tools/${String(route.params.key)}`),
      api.get<Style[]>("/api/v1/catalog/styles"),
      api.get<Voice[]>("/api/v1/catalog/voices"),
      api.get<PromptPreset[]>("/api/v1/presets"),
    ]);
    tool.value = toolData;
    styles.value = styleData;
    voices.value = voiceData;
    presets.value = presetData;
    ratio.value = toolData.ratio || "4:3";
    if (styleData[0]) style.value = styleData[0].name;
    textResult.value = "";
    results.value = [];
    await refreshEstimate();
    await loadHistory();
  } catch (error) {
    toast.error(formatApiError(error));
    await router.replace("/tools");
  } finally {
    loading.value = false;
  }
}

async function loadHistory() {
  if (!tool.value) return;
  historyLoading.value = true;
  try {
    const response = await api.get<JobList>("/api/v1/jobs", { tool: tool.value.key, pageSize: 6 });
    history.value = response.items.filter((job) => job.status === "succeeded" || job.status === "failed" || job.status === "canceled");
  } catch {
    history.value = [];
  } finally {
    historyLoading.value = false;
  }
}

function historyImages(job: Job): string[] {
  const images = job.output?.images;
  return Array.isArray(images) ? images.filter((item): item is string => typeof item === "string") : [];
}

function historyText(job: Job): string {
  const text = job.output?.text ?? job.output?.reply;
  return typeof text === "string" ? text : "";
}

function historyPrompt(job: Job): string {
  const value = job.input?.prompt;
  return typeof value === "string" ? value : "";
}

function reuseHistory(job: Job) {
  const savedPrompt = historyPrompt(job);
  if (savedPrompt) {
    if (isChat.value) chatInput.value = savedPrompt;
    else prompt.value = savedPrompt;
  }
  const images = historyImages(job);
  if (images.length) results.value = images;
  const text = historyText(job);
  if (text) textResult.value = text;
  toast.success("已载入这次历史结果");
}

async function removeHistory(job: Job) {
  if (!window.confirm("删除这条生成历史？已下载的文件不会受影响。")) return;
  try {
    await api.delete(`/api/v1/jobs/${job.id}`);
    history.value = history.value.filter((item) => item.id !== job.id);
    toast.success("历史记录已删除");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function historyDate(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}

async function applyPreset(preset: PromptPreset) {
  prompt.value = preset.prompt;
  try {
    await api.post(`/api/v1/presets/${preset.id}/use`);
    presets.value = await api.get<PromptPreset[]>("/api/v1/presets");
  } catch (error) {
    toast.error(formatApiError(error));
  }
  if (isChat.value) chatInput.value = preset.prompt;
}

function openPresetDialog() {
  presetName.value = prompt.value.trim().slice(0, 24) || "我的预设";
  presetShared.value = false;
  presetOpen.value = true;
}

async function savePreset() {
  if (!presetName.value.trim() || !prompt.value.trim()) {
    toast.error("请先填写提示词和预设名称");
    return;
  }
  savingPreset.value = true;
  try {
    await api.post("/api/v1/presets", {
      name: presetName.value.trim(),
      prompt: prompt.value.trim(),
      toolKey: presetShared.value ? "" : tool.value?.key || "",
    });
    presets.value = await api.get<PromptPreset[]>("/api/v1/presets");
    presetOpen.value = false;
    toast.success("提示词预设已保存");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    savingPreset.value = false;
  }
}

function toolIcon() {
  if (isChat.value) return "type";
  if (isVideo.value) return "video";
  if (isAudio.value) return "mic";
  return "image";
}

function applyExample(example: string) {
  if (isChat.value) chatInput.value = example;
  else prompt.value = example;
}

function scheduleEstimate() {
  if (!tool.value) return;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimateTimer = window.setTimeout(() => void refreshEstimate(), 350);
}

async function refreshEstimate() {
  if (!tool.value) return;
  estimating.value = true;
  try {
    estimate.value = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      tool: tool.value.key,
      prompt: isChat.value ? chatInput.value : prompt.value,
      parameters: {
        ratio: ratio.value,
        count: count.value,
        style: style.value,
        voice: voice.value,
        speed: speed.value,
        duration: duration.value,
        resolution: resolution.value,
        referenceUrl: referenceURL.value,
      },
    });
  } catch {
    estimate.value = null;
  } finally {
    estimating.value = false;
  }
}

async function uploadReference(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file) return;
  uploading.value = true;
  try {
    const asset = await api.upload<{ url: string; name: string }>("/api/v1/media/uploads", file);
    referenceURL.value = asset.url;
    referenceName.value = asset.name;
    toast.success("参考图已上传");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    uploading.value = false;
    (event.target as HTMLInputElement).value = "";
  }
}

async function runJob(inputPrompt: string) {
  if (!tool.value || generating.value) return;
  generating.value = true;
  results.value = [];
  textResult.value = "";
  try {
    audioUrl.value = "";
    const job = await api.post<Job>(`/api/v1/tools/${tool.value.key}/runs`, {
      prompt: inputPrompt,
      parameters: {
        ratio: ratio.value,
        count: count.value,
        style: style.value,
        voice: voice.value,
        speed: speed.value,
        duration: duration.value,
        resolution: resolution.value,
        referenceUrl: referenceURL.value,
      },
    });
    activeJob.value = job;
    watcher?.cancel();
    watcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
    });
    const finished = await watcher.promise;
    const images = finished.output?.images;
    if (Array.isArray(images)) {
      results.value = images.filter((item): item is string => typeof item === "string");
    }
    const outputText = finished.output?.text ?? finished.output?.reply;
    if (typeof outputText === "string") textResult.value = outputText;
    const outputAudio = finished.output?.audioUrl;
    if (typeof outputAudio === "string") audioUrl.value = outputAudio;
    if (isAudio.value) textResult.value = `旁白已生成，共 ${inputPrompt.replace(/\s/g, "").length} 字。可以试听或下载音频文件。`;
    await session.refreshProfile();
    toast.success("生成完成");
    await loadHistory();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generating.value = false;
    activeJob.value = null;
    watcher = null;
  }
}

async function generate() {
  if (!tool.value || !canGenerate.value) return;
  await runJob(prompt.value.trim());
}

async function sendChat(message?: string) {
  const content = (message ?? chatInput.value).trim();
  if (!content || !tool.value || chatSending.value) return;
  chatInput.value = "";
  chatMessages.value.push({ role: "user", content });
  const pendingMessage: ChatMessage = { role: "assistant", content: "", pending: true };
  chatMessages.value.push(pendingMessage);
  chatSending.value = true;
  generating.value = true;
  try {
    const job = await api.post<Job>(`/api/v1/tools/${tool.value.key}/runs`, { prompt: content });
    activeJob.value = job;
    watcher?.cancel();
    watcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
    });
    const finished = await watcher.promise;
    const reply = finished.output?.text ?? finished.output?.reply;
    pendingMessage.content = typeof reply === "string" ? reply : "生成完成。";
    pendingMessage.pending = false;
    await session.refreshProfile();
  } catch (error) {
    pendingMessage.content = formatApiError(error);
    pendingMessage.pending = false;
    toast.error(formatApiError(error));
  } finally {
    chatSending.value = false;
    generating.value = false;
    activeJob.value = null;
    watcher = null;
  }
}

function speakText(text: string) {
  if (!text) return;
  window.speechSynthesis?.cancel();
  const utterance = new SpeechSynthesisUtterance(text);
  utterance.lang = "zh-CN";
  utterance.rate = speed.value;
  window.speechSynthesis?.speak(utterance);
}

function download(url: string, index: number) {
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `${tool.value?.name || "starpage"}-${index + 1}.png`;
  anchor.target = "_blank";
  anchor.click();
}

function copyText(value: string) {
  void navigator.clipboard.writeText(value);
  toast.success("已复制");
}

function downloadAudio() {
  if (!audioUrl.value) return;
  const anchor = document.createElement("a");
  anchor.href = audioUrl.value;
  anchor.download = `${tool.value?.name || "星页旁白"}.wav`;
  anchor.target = "_blank";
  anchor.click();
}

watch(() => route.params.key, load);
watch([prompt, chatInput, ratio, count, style, voice, speed, duration, resolution, referenceURL], scheduleEstimate);
onMounted(load);
onBeforeUnmount(() => {
  watcher?.cancel();
  if (estimateTimer) window.clearTimeout(estimateTimer);
});
</script>

<template>
  <div v-if="loading" class="tool-workspace-loading"><div class="skeleton tool-workspace-loading-head" /><div class="tool-workspace-loading-grid"><div class="skeleton" /><div class="skeleton" /></div></div>

  <div v-else-if="tool" class="tool-workspace" :class="{ 'chat-mode': isChat }">
    <header class="tool-workspace-head">
      <button class="wizard-back" @click="router.push('/tools')"><AppIcon name="chevron-left" :size="18" /> 全部工具</button>
      <div class="tool-title">
        <span class="tool-title-icon"><AppIcon :name="toolIcon()" :size="20" /></span>
        <div><h2>{{ tool.name }}</h2><p>{{ tool.description }}</p></div>
      </div>
      <div class="tool-head-actions"><span class="balance-note"><span class="points-gem">✦</span>{{ session.balance }} 积分</span><span class="tool-cost">{{ estimating ? "正在预估…" : `${cost} 积分 / 次` }}<small v-if="estimate?.discountPercent"> 已省 {{ estimate.discountPercent }}%</small></span></div>
    </header>

    <section v-if="isChat" class="chat-workspace">
      <div class="chat-main">
        <div class="chat-scroll">
          <div v-for="(message, index) in chatMessages" :key="index" class="chat-message" :class="message.role">
            <span class="chat-avatar"><template v-if="message.role === 'assistant'">✦</template><template v-else>{{ session.initial }}</template></span>
            <div class="chat-bubble">
              <p v-if="!message.pending">{{ message.content }}</p>
              <div v-else class="chat-typing"><i /><i /><i /><span>{{ activeJob?.stage || "正在思考" }}</span></div>
            </div>
          </div>
        </div>
        <div class="chat-composer">
          <textarea v-model="chatInput" rows="2" placeholder="和创作助手聊聊你的故事……" @keydown.enter.exact.prevent="sendChat()" />
          <div class="chat-composer-foot">
            <span><AppIcon name="sparkles" :size="14" /> {{ cost }} 积分 / 轮 · Enter 发送</span>
            <button class="chat-send" :disabled="!chatInput.trim() || chatSending" @click="sendChat()"><AppIcon :name="chatSending ? 'refresh' : 'chevron-right'" :size="18" :class="{ spin: chatSending }" /></button>
          </div>
        </div>
      </div>
      <aside class="chat-side">
        <div class="chat-prompt-card"><span>试试这样问</span><button v-for="example in examples" :key="example" @click="sendChat(example)">{{ example }}</button></div>
        <div class="chat-tip-card"><AppIcon name="sparkles" :size="17" /><strong>创作助手擅长</strong><ul><li>把一句话扩成故事骨架</li><li>检查分镜的节奏与留白</li><li>为角色写更具体的外观</li><li>把长段文字改得更适合朗读</li></ul></div>
        <div class="chat-history-note"><AppIcon name="shield" :size="14" /><span>对话会经过内容安全审核；生成结果可继续编辑与用于作品。</span></div>
      </aside>
    </section>

    <section v-else class="generator-workspace">
      <div class="generator-panel">
        <div class="generator-panel-head"><span>01</span><div><p class="eyebrow">YOUR IDEA</p><h3>{{ isVideo ? "描述你的视频镜头" : isAudio ? "写下要朗读的文字" : "描述你想要的画面" }}</h3></div></div>
        <label class="generator-prompt">
          <textarea v-model="prompt" rows="6" :placeholder="isVideo ? '例如：清晨的云朵邮局，纸鹤从窗口飞向金色的天空，镜头缓慢向前……' : isAudio ? '输入旁白文本，或者从绘本页面复制一段文字。' : '例如：月光下，一个孩子和纸鹤站在云朵做成的小屋前，远处有一盏温暖的灯……'" />
          <span>{{ prompt.length }}/2000</span>
        </label>
        <div class="generator-example-row"><span>灵感</span><button v-for="example in examples.slice(0, 3)" :key="example" @click="applyExample(example)">{{ example }}</button></div>
        <div v-if="relevantPresets.length" class="preset-strip">
          <div class="preset-strip-head"><span>提示词预设</span><button class="ghost-button small" @click="openPresetDialog"><AppIcon name="save" :size="13" /> 保存当前提示词</button></div>
          <div v-if="recentPresets.length" class="preset-row"><small>最近使用</small><button v-for="preset in recentPresets" :key="preset.id" @click="applyPreset(preset)">{{ preset.name }}</button></div>
          <div v-if="officialPresets.length" class="preset-row"><small>官方模板</small><button v-for="preset in officialPresets.slice(0, 4)" :key="preset.id" @click="applyPreset(preset)">{{ preset.name }}</button></div>
          <div v-if="myPresets.length" class="preset-row"><small>我的预设</small><button v-for="preset in myPresets.slice(0, 4)" :key="preset.id" @click="applyPreset(preset)">{{ preset.name }}</button></div>
        </div>

        <div v-if="isImageTool || isVideo" class="generator-section">
          <div class="generator-section-head"><span>02</span><h3>画面设置</h3></div>
          <div class="field compact"><span>画面比例</span><div class="ratio-grid compact-ratios"><button v-for="item in ratios" :key="item" :class="{ active: ratio === item }" @click="ratio = item">{{ item }}</button></div></div>
          <div class="field-row">
            <label class="field compact"><span>风格</span><select v-model="style"><option v-for="item in styles" :key="item.id">{{ item.name }}</option></select></label>
            <label v-if="!isVideo" class="field compact"><span>生成数量</span><select v-model.number="count"><option :value="1">1 张</option><option :value="2">2 张</option><option :value="4">4 张</option></select></label>
          </div>
          <div v-if="isVideo" class="field-row"><label class="field compact"><span>时长</span><select v-model.number="duration"><option :value="3">3 秒</option><option :value="5">5 秒</option><option :value="10">10 秒</option></select></label><label class="field compact"><span>分辨率</span><select v-model="resolution"><option>720p</option><option>1080p</option><option>4k</option></select></label></div>
          <label class="reference-upload">
            <template v-if="referenceURL"><img :src="referenceURL" alt="参考图" /><span>{{ referenceName || "参考图已上传" }}</span></template>
            <template v-else><AppIcon name="upload" :size="17" /><span>{{ uploading ? "正在上传…" : "添加参考图（可选）" }}</span><small>上传照片或线稿，帮助 AI 理解角色与构图</small></template>
            <input type="file" accept="image/*" :disabled="uploading" @change="uploadReference" />
          </label>
          <div v-if="styles.length" class="style-thumb-row">
            <button v-for="item in styles.slice(0, 4)" :key="item.id" :class="{ active: style === item.name }" @click="style = item.name"><img :src="item.previewUrl" :alt="item.name" /><span>{{ item.name }}</span></button>
          </div>
        </div>

        <div v-if="isAudio" class="generator-section">
          <div class="generator-section-head"><span>02</span><h3>声音设置</h3></div>
          <label class="field compact"><span>音色</span><select v-model="voice"><option v-for="item in voices" :key="item.id" :value="item.id">{{ item.name }} · {{ item.style }}</option></select></label>
          <label class="field compact"><span>语速 <b>{{ speed.toFixed(2) }}×</b></span><input v-model.number="speed" type="range" min="0.6" max="1.5" step="0.02" /></label>
          <button class="voice-preview-button soft" :disabled="!prompt" @click="speakText(prompt)"><AppIcon name="play" :size="15" /> 使用浏览器音色试听</button>
        </div>

        <div v-if="activeJob" class="tool-generation-status">
          <div class="tool-generation-head"><span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span><div><strong>{{ activeJob.stage || "正在生成" }}</strong><small>{{ activeJob.progress }}% · 通常需要几秒</small></div></div>
          <div class="job-progress-track"><i :style="{ width: `${activeJob.progress}%` }" /></div>
        </div>
        <div v-if="estimate?.blockedReason" class="job-error-box estimate-block-note"><AppIcon name="shield" :size="16" /><div><strong>当前不可提交</strong><p>{{ estimate.blockedReason }}</p></div></div>
        <div v-else-if="estimate && !estimate.sufficient" class="job-error-box estimate-block-note"><AppIcon name="credit" :size="16" /><div><strong>积分不足</strong><p>本次预计需要 {{ estimate.cost }} 积分，当前余额 {{ estimate.balance }}。还可预扣后保留 {{ estimate.held }} 积分。</p></div></div>
        <button class="generator-submit" :disabled="!canGenerate" @click="generate">
          <AppIcon :name="generating ? 'refresh' : 'sparkles'" :size="18" :class="{ spin: generating }" />
          {{ generating ? "正在生成…" : isVideo ? "生成视频" : isAudio ? "生成旁白" : isTextOnly ? "开始生成" : "开始绘图" }}
          <span>{{ cost }} 积分</span>
        </button>
      </div>

      <div class="result-panel">
        <div class="result-panel-head"><div><p class="eyebrow">RESULT</p><h3>{{ isVideo ? "视频预览" : isAudio ? "旁白结果" : "生成结果" }}</h3></div><span class="badge draft">{{ results.length || textResult ? "已生成" : "等待创作" }}</span></div>
        <div v-if="generating" class="result-loading">
          <span class="result-orb"><AppIcon name="sparkles" :size="25" /></span>
          <strong>{{ activeJob?.stage || "正在准备画面" }}</strong>
          <p>AI 正在读你的描述。精彩的东西值得多等几秒。</p>
          <div class="result-skeleton-page"><span /><span /><span /></div>
        </div>
        <template v-else-if="results.length">
          <div class="result-image-grid" :class="{ single: results.length === 1 }">
            <figure v-for="(image, index) in results" :key="image">
              <img :src="image" :alt="`生成结果 ${index + 1}`" />
              <figcaption><span>方案 {{ index + 1 }}</span><button @click="download(image, index)"><AppIcon name="download" :size="14" /> 下载</button></figcaption>
            </figure>
          </div>
        </template>
        <div v-else-if="textResult" class="text-result">
          <AppIcon name="sparkles" :size="20" />
          <p>{{ textResult }}</p>
          <audio v-if="isAudio && audioUrl" class="tts-result-audio" :src="audioUrl" controls preload="metadata" />
          <div class="text-result-actions"><button class="secondary-button" @click="copyText(textResult)"><AppIcon name="copy" :size="14" /> 复制</button><button v-if="isAudio" class="secondary-button" @click="speakText(prompt)"><AppIcon name="play" :size="14" /> 浏览器试听</button><button v-if="isAudio && audioUrl" class="primary-button" @click="downloadAudio"><AppIcon name="download" :size="14" /> 下载音频</button></div>
        </div>
        <div v-else class="result-empty">
          <div class="result-empty-art">
            <span class="result-grid-line line-a" /><span class="result-grid-line line-b" /><span class="result-sun" />
            <span class="result-hill" /><span class="result-note">✦</span>
          </div>
          <strong>这里会出现你的创作</strong>
          <p>填写描述并点击生成，结果会保留在任务中心，随时可以重新查看。</p>
          <div class="result-tips"><span><AppIcon name="shield" :size="13" /> 内容审核</span><span><AppIcon name="clock" :size="13" /> 历史可追溯</span><span><AppIcon name="download" :size="13" /> 高清下载</span></div>
        </div>
        <section class="tool-history-panel">
          <div class="tool-history-head"><div><p class="eyebrow">RECENT OUTPUTS</p><h4>本工具历史结果</h4></div><button class="ghost-button small" :disabled="historyLoading" @click="loadHistory"><AppIcon name="refresh" :size="13" /> 刷新</button></div>
          <div v-if="historyLoading" class="tool-history-loading"><div v-for="index in 3" :key="index" class="skeleton" /></div>
          <div v-else-if="history.length" class="tool-history-list">
            <article v-for="job in history" :key="job.id" class="tool-history-item">
              <div class="tool-history-preview">
                <img v-if="historyImages(job)[0]" :src="historyImages(job)[0]" alt="历史生成结果" />
                <span v-else><AppIcon :name="job.status === 'failed' ? 'close' : 'type'" :size="16" /></span>
              </div>
              <div class="tool-history-copy">
                <strong>{{ historyPrompt(job).slice(0, 50) || tool.name }}</strong>
                <small>{{ historyDate(job.createdAt) }} · {{ job.cost }} 积分 · {{ job.status === "succeeded" ? "已完成" : job.status === "failed" ? "失败" : "已取消" }}</small>
                <p v-if="historyText(job)">{{ historyText(job).slice(0, 90) }}</p>
                <p v-else-if="job.status === 'failed'">{{ job.error || "生成失败" }}</p>
              </div>
              <div class="tool-history-actions">
                <button v-if="job.status === 'succeeded'" class="ghost-button small" @click="reuseHistory(job)"><AppIcon name="refresh" :size="12" /> 复用</button>
                <button v-if="historyImages(job)[0]" class="ghost-button small" @click="download(historyImages(job)[0], 0)"><AppIcon name="download" :size="12" /> 下载</button>
                <button class="ghost-button small danger" @click="removeHistory(job)"><AppIcon name="trash" :size="12" /></button>
              </div>
            </article>
          </div>
          <div v-else class="tool-history-empty">生成结果会保留在这里，方便复用提示词、下载或删除。</div>
        </section>
        <div class="result-panel-foot"><span>生成内容会自动记录到任务中心</span><RouterLink to="/jobs">查看历史</RouterLink></div>
      </div>
    </section>

    <AppModal :open="presetOpen" title="保存提示词预设" subtitle="PROMPT PRESET" width="480px" @close="presetOpen = false">
      <label class="field"><span>预设名称</span><input v-model="presetName" maxlength="24" /></label>
      <label class="setting-check preset-shared-toggle"><input v-model="presetShared" type="checkbox" /><span><strong>适用于所有工具</strong><small>开启后，这条预设会出现在所有 AI 工具的预设条中。</small></span></label>
      <div class="preset-preview">{{ prompt.slice(0, 160) || "请先在工具表单中填写提示词。" }}</div>
      <template #footer><button class="secondary-button" @click="presetOpen = false">取消</button><button class="primary-button" :disabled="savingPreset || !prompt.trim()" @click="savePreset">{{ savingPreset ? "保存中…" : "保存预设" }}</button></template>
    </AppModal>
  </div>
</template>
