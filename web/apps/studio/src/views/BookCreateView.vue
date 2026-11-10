<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { Job, JobEstimate, WorkDetail } from "../types";
import type { Character, Shot } from "@starpage/document-schema";

const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();

const loading = ref(true);
const saving = ref(false);
const creating = ref(false);
const detail = ref<WorkDetail | null>(null);
const step = ref(1);
const storyDraft = ref("");
const synopsisDraft = ref("");
const moralDraft = ref("");
const characters = ref<Character[]>([]);
const shots = ref<Shot[]>([]);
const activeJob = ref<Job | null>(null);
const generating = ref(false);
const dirty = ref(false);
const autoSaveReady = ref(false);
const storyEstimate = ref<JobEstimate | null>(null);
const generateStage = ref("");
const characterModalOpen = ref(false);
const editingCharacterIndex = ref(-1);
const characterDraft = reactive({
  name: "",
  category: "主角",
  role: "",
  age: "",
  gender: "",
  appearance: "",
  style: "",
  prompt: "",
  refImageUrl: "",
});
const startForm = reactive({
  title: "",
  theme: "",
  genre: "童话",
  ageRange: "3-6岁",
  language: "zh-CN",
  ratio: "4:3",
  style: "柔光水彩",
});
const params = reactive({
  theme: "",
  genre: "童话",
  ageRange: "3-6岁",
  language: "zh-CN",
  perspective: "第三人称",
  wordTarget: 600,
  deepThink: true,
  webSearch: false,
  personification: false,
});
let activeWatcher: JobWatcher | null = null;
let autosaveTimer: number | undefined;
let estimateTimer: number | undefined;

const work = computed(() => detail.value?.work);
const book = computed(() => detail.value?.book);
const workId = computed(() => String(route.params.id || ""));
const wordCount = computed(() => storyDraft.value.replace(/\s/g, "").length);
const stepDefs = [
  { index: 1, label: "故事", icon: "book", hint: "找到故事的心跳" },
  { index: 2, label: "角色", icon: "users", hint: "让角色被记住" },
  { index: 3, label: "分镜", icon: "layers", hint: "安排每一次翻页" },
  { index: 4, label: "场景", icon: "image", hint: "把故事画出来" },
];
const promptExamples = [
  "一个害怕黑暗的孩子，和一盏会讲故事的灯",
  "如果云朵会写信，它想对城市说什么？",
  "外婆的旧缝纫机里住着一只会做衣服的猫",
  "最后一颗星星从天空掉进了学校操场",
  "一只小鲸鱼在图书馆的鱼缸里长大",
  "夏天结束前，我们要把风装进瓶子里",
];
const writingGenres = ["童话", "成长故事", "科普故事", "亲情故事", "冒险", "幽默故事", "无字绘本", "诗歌绘本"];
const ratios = [
  { value: "4:3", label: "经典横版", hint: "4:3" },
  { value: "1:1", label: "方形绘本", hint: "1:1" },
  { value: "3:4", label: "竖向绘本", hint: "3:4" },
  { value: "16:9", label: "宽屏跨页", hint: "16:9" },
  { value: "9:16", label: "手机竖屏", hint: "9:16" },
];

async function load() {
  if (!workId.value) {
    loading.value = false;
    return;
  }
  loading.value = true;
  autoSaveReady.value = false;
  dirty.value = false;
  try {
    const response = await api.get<WorkDetail>(`/api/v1/works/${workId.value}`);
    detail.value = response;
    if (response.book) {
      step.value = Math.min(4, Math.max(1, response.book.step || 1));
      storyDraft.value = response.book.story || "";
      synopsisDraft.value = response.book.synopsis || "";
      moralDraft.value = response.book.moral || "";
      characters.value = response.book.characters || [];
      shots.value = response.book.shots || [];
      Object.assign(params, {
        theme: response.book.theme || "",
        genre: response.book.genre || "童话",
        ageRange: response.book.ageRange || "3-6岁",
        language: response.book.language || "zh-CN",
        perspective: response.book.perspective || "第三人称",
        wordTarget: response.book.wordTarget || 600,
        deepThink: response.book.deepThink ?? true,
        webSearch: response.book.webSearch ?? false,
        personification: response.book.personification ?? false,
      });
    }
    if (step.value === 4) {
      await router.replace(`/editor/${workId.value}`);
    }
    await refreshStoryEstimate();
  } catch (error) {
    toast.error(formatApiError(error));
    await router.replace("/works");
  } finally {
    loading.value = false;
    window.setTimeout(() => {
      autoSaveReady.value = true;
    }, 0);
  }
}

async function startCreate() {
  if (creating.value) return;
  if (!startForm.theme.trim()) {
    toast.info("先写下一个想讲的主题吧");
    return;
  }
  creating.value = true;
  try {
    const response = await api.post<WorkDetail>("/api/v1/works", {
      type: "book",
      title: startForm.title.trim() || "未命名绘本",
      theme: startForm.theme,
      genre: startForm.genre,
      ageRange: startForm.ageRange,
      language: startForm.language,
      ratio: startForm.ratio,
      style: startForm.style,
    });
    await router.replace(`/create/book/${response.work.id}`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    creating.value = false;
  }
}

function currentBookPatch() {
  return {
    step: step.value,
    theme: params.theme,
    genre: params.genre,
    ageRange: params.ageRange,
    language: params.language,
    perspective: params.perspective,
    wordTarget: params.wordTarget,
    deepThink: params.deepThink,
    webSearch: params.webSearch,
    personification: params.personification,
    story: storyDraft.value,
    synopsis: synopsisDraft.value,
    moral: moralDraft.value,
    characters: characters.value,
    shots: shots.value,
  };
}

async function saveBook(silent = false) {
  if (!workId.value) return;
  if (saving.value) {
    if (silent) {
      if (autosaveTimer) window.clearTimeout(autosaveTimer);
      autosaveTimer = window.setTimeout(() => void autoSaveBook(), 500);
    }
    return;
  }
  saving.value = true;
  try {
    await api.patch(`/api/v1/works/${workId.value}/book`, currentBookPatch());
    if (detail.value?.book) {
      detail.value.book.story = storyDraft.value;
      detail.value.book.synopsis = synopsisDraft.value;
      detail.value.book.moral = moralDraft.value;
      detail.value.book.characters = characters.value;
      detail.value.book.shots = shots.value;
    }
    dirty.value = false;
    if (!silent) toast.success("创作进度已保存");
  } catch (error) {
    if (!silent) toast.error(formatApiError(error));
    throw error;
  } finally {
    saving.value = false;
  }
}

function scheduleAutosave() {
  if (!autoSaveReady.value || loading.value || !workId.value) return;
  dirty.value = true;
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  autosaveTimer = window.setTimeout(() => void autoSaveBook(), 1200);
}

async function autoSaveBook() {
  if (!autoSaveReady.value || saving.value) {
    if (autoSaveReady.value) scheduleAutosave();
    return;
  }
  try {
    await saveBook(true);
  } catch {
    dirty.value = true;
  }
}

function scheduleStoryEstimate() {
  if (!workId.value) return;
  if (estimateTimer) window.clearTimeout(estimateTimer);
  estimateTimer = window.setTimeout(() => void refreshStoryEstimate(), 400);
}

async function refreshStoryEstimate() {
  if (!workId.value) return;
  try {
    storyEstimate.value = await api.post<JobEstimate>("/api/v1/jobs/estimate", {
      workId: workId.value,
      capability: "story",
      prompt: params.theme,
      parameters: {
        genre: params.genre,
        ageRange: params.ageRange,
        wordTarget: params.wordTarget,
        deepThink: params.deepThink,
        webSearch: params.webSearch,
        personification: params.personification,
      },
    });
  } catch {
    storyEstimate.value = null;
  }
}

async function changeStep(nextStep: number) {
  if (nextStep === 4) {
    await saveBook(true);
    await router.push(`/editor/${workId.value}`);
    return;
  }
  if (nextStep > step.value) await saveBook(true);
  step.value = Math.max(1, Math.min(4, nextStep));
  await api.patch(`/api/v1/works/${workId.value}/book`, { step: step.value }).catch(() => undefined);
  window.scrollTo({ top: 0, behavior: "smooth" });
}

async function generateStory() {
  if (generating.value || !workId.value) return;
  if (!params.theme.trim()) {
    toast.info("先给故事一个主题吧");
    return;
  }
  if (storyEstimate.value && !storyEstimate.value.canRun) {
    toast.info(storyEstimate.value.blockedReason || "积分不足，请先补充积分后再生成");
    return;
  }
  generating.value = true;
  generateStage.value = "正在理解你的故事主题…";
  try {
    await saveBook(true);
    const job = await api.post<Job>(`/api/v1/works/${workId.value}/story/generate`, {
      prompt: params.theme,
      deepThink: params.deepThink,
      webSearch: params.webSearch,
      personification: params.personification,
    });
    activeJob.value = job;
    generateStage.value = "正在寻找故事的情绪核心…";
    activeWatcher?.cancel();
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
      if (progress.progress > 30) generateStage.value = "正在安排起承转合与角色关系…";
      if (progress.progress > 65) generateStage.value = "正在把文字折成适合翻页的节奏…";
    });
    await activeWatcher.promise;
    await load();
    toast.success("故事已经写好了，可以读一遍再调整。");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generating.value = false;
    activeJob.value = null;
    activeWatcher = null;
  }
}

async function generateStoryboard() {
  if (generating.value || !workId.value) return;
  generating.value = true;
  generateStage.value = "正在把故事拆成翻页节奏…";
  try {
    await saveBook(true);
    const job = await api.post<Job>(`/api/v1/works/${workId.value}/storyboard/generate`, {
      prompt: storyDraft.value.slice(0, 160),
    });
    activeJob.value = job;
    activeWatcher?.cancel();
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
      if (progress.progress > 40) generateStage.value = "正在分配镜头与画面锚点…";
      if (progress.progress > 75) generateStage.value = "正在检查每页的悬念和留白…";
    });
    await activeWatcher.promise;
    await load();
    toast.success("智能分镜已生成");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generating.value = false;
    activeJob.value = null;
    activeWatcher = null;
  }
}

function openAddCharacter() {
  editingCharacterIndex.value = -1;
  Object.assign(characterDraft, {
    name: "",
    category: "主角",
    role: "",
    age: "",
    gender: "",
    appearance: "",
    style: work.value?.style || "柔光水彩",
    prompt: "",
    refImageUrl: "",
  });
  characterModalOpen.value = true;
}

function openEditCharacter(character: Character, index: number) {
  editingCharacterIndex.value = index;
  Object.assign(characterDraft, {
    name: character.name,
    category: character.category,
    role: character.role,
    age: character.age,
    gender: character.gender,
    appearance: character.appearance,
    style: character.style,
    prompt: character.prompt,
    refImageUrl: character.refImageUrl || "",
  });
  characterModalOpen.value = true;
}

async function saveCharacter() {
  if (!characterDraft.name.trim()) {
    toast.info("角色需要一个名字");
    return;
  }
  try {
    if (editingCharacterIndex.value < 0) {
      const character = await api.post<Character>(`/api/v1/works/${workId.value}/characters`, characterDraft);
      characters.value.push(character);
      toast.success("角色已加入故事");
    } else {
      const current = characters.value[editingCharacterIndex.value];
      characters.value[editingCharacterIndex.value] = { ...current, ...characterDraft };
      await saveBook(true);
      toast.success("角色设定已更新");
    }
    characterModalOpen.value = false;
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

async function generateCharacter(character: Character) {
  if (generating.value) return;
  generating.value = true;
  generateStage.value = `正在为「${character.name}」建立角色设定…`;
  try {
    await saveBook(true);
    const job = await api.post<Job>(`/api/v1/works/${workId.value}/characters/generate`, {
      characterId: character.id,
      prompt: `${character.name}。${character.appearance}。${character.prompt}`,
      style: character.style || work.value?.style,
    });
    activeWatcher = watchJob(job.id, (progress) => {
      activeJob.value = progress;
      if (progress.progress > 50) generateStage.value = "正在统一服装、表情和光线…";
    });
    await activeWatcher.promise;
    await load();
    toast.success("角色形象已生成");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generating.value = false;
    activeJob.value = null;
    activeWatcher = null;
  }
}

async function importStory(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  if (!/\.(txt|md)$/i.test(file.name)) {
    toast.info("当前浏览器导入支持 TXT / Markdown；Word 与 PDF 导入将在服务端解析队列中完成。");
    input.value = "";
    return;
  }
  storyDraft.value = await file.text();
  toast.success("故事已导入，可以直接编辑");
  input.value = "";
}

async function saveAndExit() {
  try {
    await saveBook(true);
    toast.success("已保存创作进度");
    await router.push("/works");
  } catch {
    // saveBook surfaces the error.
  }
}

function useExample(example: string) {
  params.theme = example;
  if (!startForm.theme) startForm.theme = example;
}

function addShot() {
  const index = shots.value.length + 1;
  shots.value.push({
    id: `sht_local_${Date.now()}`,
    index,
    act: "承",
    title: `分镜 ${String(index).padStart(2, "0")}`,
    description: "",
    narration: "",
    visual: "",
    status: "draft",
  });
}

function removeCharacter(index: number) {
  if (!window.confirm("从这本书中移除这个角色？")) return;
  characters.value.splice(index, 1);
  void saveBook(true);
}

watch([storyDraft, synopsisDraft, moralDraft, characters, shots, () => JSON.stringify(params)], scheduleAutosave, { deep: true });
watch(() => params.theme, scheduleStoryEstimate);
watch(() => route.params.id, () => void load());
onMounted(load);
onBeforeUnmount(() => {
  activeWatcher?.cancel();
  if (autosaveTimer) window.clearTimeout(autosaveTimer);
  if (estimateTimer) window.clearTimeout(estimateTimer);
});
</script>

<template>
  <div v-if="!workId" class="wizard-start">
    <div class="wizard-start-copy">
      <p class="eyebrow">NEW PICTURE BOOK</p>
      <h2>先给故事<br />一个<em>小小的起点</em></h2>
      <p>不用准备完整的情节。写下一个念头、一个画面，或者一个你很好奇的问题，剩下的交给我们一起完成。</p>
      <div class="start-notes">
        <div><span>01</span><strong>主题</strong><small>一句话也可以</small></div>
        <div><span>02</span><strong>故事</strong><small>AI 初稿，你来决定</small></div>
        <div><span>03</span><strong>画面</strong><small>角色与页面的统一风格</small></div>
      </div>
    </div>
    <div class="start-form-card">
      <div class="start-form-head"><span class="start-step">01 / 04</span><span>故事起点</span></div>
      <label class="field"><span>书名 <small class="field-hint">可以之后再改</small></span><input v-model="startForm.title" placeholder="给这本书一个名字" maxlength="40" /></label>
      <label class="field"><span>想讲什么？</span><textarea v-model="startForm.theme" rows="4" placeholder="例如：一个害怕黑暗的孩子，遇见了一盏会讲故事的灯……" /></label>
      <div class="example-prompt-row"><button v-for="example in promptExamples.slice(0, 3)" :key="example" @click="startForm.theme = example">{{ example }}</button></div>
      <div class="start-form-grid">
        <label class="field"><span>故事类型</span><select v-model="startForm.genre"><option v-for="genre in writingGenres" :key="genre">{{ genre }}</option></select></label>
        <label class="field"><span>适合年龄</span><select v-model="startForm.ageRange"><option>0-3岁</option><option>3-6岁</option><option>5-8岁</option><option>6-10岁</option></select></label>
      </div>
      <div class="ratio-picker">
        <span>画面比例</span>
        <div>
          <button v-for="ratio in ratios" :key="ratio.value" :class="{ active: startForm.ratio === ratio.value }" @click="startForm.ratio = ratio.value">
            <i :class="`ratio-${ratio.value.replace(':', '-')}`" /><strong>{{ ratio.label }}</strong><small>{{ ratio.hint }}</small>
          </button>
        </div>
      </div>
      <button class="start-button" :disabled="creating" @click="startCreate"><AppIcon name="sparkles" :size="18" />{{ creating ? "正在创建…" : "开始创作" }}</button>
      <p class="start-cost">创建绘本免费 · 生成故事时再按积分计费</p>
    </div>
  </div>

  <div v-else-if="loading" class="wizard-loading">
    <div class="skeleton wizard-loading-head" />
    <div class="wizard-loading-grid"><div class="skeleton" /><div class="skeleton" /></div>
  </div>

  <div v-else-if="work" class="wizard-shell">
    <header class="wizard-topbar">
      <button class="wizard-back" @click="router.push('/works')"><AppIcon name="chevron-left" :size="18" /> 我的作品</button>
      <div class="wizard-title-block"><h2>{{ work.title }}</h2><span>{{ saving ? "保存中…" : dirty ? "等待自动保存…" : "进度已保存" }}</span></div>
      <div class="wizard-top-actions">
        <span class="balance-note"><span class="points-gem">✦</span>{{ session.balance }} 积分</span>
        <button class="secondary-button" :disabled="saving" @click="saveBook(false)"><AppIcon name="save" :size="15" /> 保存</button>
        <button class="primary-button" @click="saveAndExit">完成并退出</button>
      </div>
    </header>

    <div class="wizard-progress">
      <button v-for="item in stepDefs" :key="item.index" :class="{ active: step === item.index, done: step > item.index }" :disabled="item.index === 4" @click="changeStep(item.index)">
        <span class="step-node"><AppIcon v-if="step > item.index" name="check" :size="14" /><template v-else>{{ item.index }}</template></span>
        <span><strong>{{ item.label }}</strong><small>{{ item.hint }}</small></span>
        <i v-if="item.index < 4" />
      </button>
    </div>

    <div v-if="activeJob" class="wizard-job-banner">
      <span class="job-orbit"><AppIcon name="sparkles" :size="17" /></span>
      <div><strong>{{ generateStage }}</strong><span>{{ activeJob.stage || "正在排队" }}</span></div>
      <div class="job-progress-track"><i :style="{ width: `${activeJob.progress}%` }" /></div>
      <b>{{ activeJob.progress }}%</b>
    </div>

    <div class="wizard-body">
      <main class="wizard-canvas">
        <section v-if="step === 1" class="wizard-panel story-step">
          <div class="wizard-panel-head">
            <div><p class="eyebrow">STEP 01 · STORY</p><h3>故事从哪里开始？</h3><p>给 AI 一个方向，或者上传已经写好的故事。生成后每一句都可以继续修改。</p></div>
            <label class="import-button"><AppIcon name="upload" :size="15" /> 导入故事<input type="file" accept=".txt,.md,.docx,.pdf" @change="importStory" /></label>
          </div>
          <div class="story-prompt-card">
            <textarea v-model="params.theme" rows="4" placeholder="写下故事的主题、角色或一个你想看见的画面……" />
            <div class="story-prompt-foot"><span>{{ params.theme.length }}/1500</span><button class="prompt-generate" :disabled="generating" @click="generateStory"><AppIcon :name="generating ? 'refresh' : 'sparkles'" :size="17" :class="{ spin: generating }" />{{ generating ? "正在写故事…" : storyDraft ? "重新生成故事" : "AI 帮我写故事" }}</button></div>
          </div>
          <div class="prompt-examples"><span>没有头绪？试试：</span><button v-for="example in promptExamples.slice(0, 4)" :key="example" @click="useExample(example)">{{ example }}</button></div>

          <div v-if="storyDraft" class="story-draft-card">
            <div class="story-draft-head">
              <div><span class="generated-dot" /><strong>故事初稿</strong><span>{{ wordCount }} 字</span></div>
              <div class="story-draft-actions"><button class="ghost-button" @click="generateStory"><AppIcon name="refresh" :size="14" /> 再写一版</button><button class="ghost-button" @click="saveBook(false)"><AppIcon name="save" :size="14" /> 保存</button></div>
            </div>
            <textarea v-model="storyDraft" class="story-editor" rows="18" />
            <div class="story-summary-grid">
              <label class="field"><span>故事梗概</span><textarea v-model="synopsisDraft" rows="4" placeholder="一句话描述这本书" /></label>
              <label class="field"><span>想留下的余味</span><textarea v-model="moralDraft" rows="4" placeholder="读完以后，希望孩子带走什么？" /></label>
            </div>
          </div>
          <div v-else class="story-empty-placeholder"><span class="empty-illustration"><AppIcon name="book" :size="28" /></span><strong>故事会在这里慢慢长出来</strong><p>输入主题后，AI 会先写一版故事与梗概。你可以重写、删减，也可以只保留其中一句。</p></div>
          <div class="wizard-foot-actions"><span>下一步：确认角色与他们的样子</span><button class="primary-button" @click="changeStep(2)">下一步：角色 <AppIcon name="chevron-right" :size="16" /></button></div>
        </section>

        <section v-else-if="step === 2" class="wizard-panel characters-step">
          <div class="wizard-panel-head">
            <div><p class="eyebrow">STEP 02 · CHARACTERS</p><h3>谁住在这个故事里？</h3><p>角色的一致性，来自清晰的外观锚点。给每个角色一个让人记住的小细节。</p></div>
            <button class="secondary-button" @click="openAddCharacter"><AppIcon name="plus" :size="15" /> 添加角色</button>
          </div>
          <div class="character-summary"><div><strong>{{ characters.length }}</strong><span>个角色</span></div><p>建议 2-4 个主要角色。生成场景时，星页会参考这里的描述保持形象一致。</p><span class="style-tag">{{ work.style }}</span></div>
          <div v-if="characters.length" class="character-grid">
            <article v-for="(character, index) in characters" :key="character.id" class="character-card">
              <div class="character-art" :style="{ backgroundImage: character.imageUrl ? `url(${character.imageUrl})` : undefined }">
                <span v-if="!character.imageUrl" class="character-initial">{{ character.name.slice(0, 1) }}</span>
                <span class="badge">{{ character.category }}</span>
                <button class="character-generate" :disabled="generating" @click="generateCharacter(character)"><AppIcon name="wand" :size="14" /> {{ character.imageUrl ? "重新生成形象" : "生成形象" }}</button>
              </div>
              <div class="character-copy">
                <div class="character-name-row"><h4>{{ character.name }}</h4><button class="icon-button mini" @click="openEditCharacter(character, index)"><AppIcon name="edit" :size="14" /></button></div>
                <p>{{ character.role || character.appearance || "还没有写下角色描述" }}</p>
                <div class="character-traits"><span>{{ character.age || "年龄未定" }}</span><span>{{ character.gender || "性别未定" }}</span><span>{{ character.style }}</span></div>
                <button class="remove-character" @click="removeCharacter(index)">移除角色</button>
              </div>
            </article>
          </div>
          <div v-else class="empty-state character-empty"><span class="empty-orb"><AppIcon name="users" :size="23" /></span><strong>还没有角色</strong><p>重新生成故事会自动抽取角色，也可以手动添加一个你喜欢的角色。</p><button class="primary-button" @click="openAddCharacter">添加第一个角色</button></div>
          <div class="wizard-foot-actions"><button class="ghost-button" @click="changeStep(1)"><AppIcon name="chevron-left" :size="15" /> 返回故事</button><button class="primary-button" @click="changeStep(3)">下一步：分镜 <AppIcon name="chevron-right" :size="16" /></button></div>
        </section>

        <section v-else-if="step === 3" class="wizard-panel storyboard-step">
          <div class="wizard-panel-head">
            <div><p class="eyebrow">STEP 03 · STORYBOARD</p><h3>翻页的节奏</h3><p>每一页只承担一个动作或一个情绪转折。让读者在翻页前，想知道下一页。</p></div>
            <button class="secondary-button" :disabled="generating" @click="generateStoryboard"><AppIcon name="sparkles" :size="15" /> {{ shots.length ? "重新智能分镜" : "智能生成分镜" }}</button>
          </div>
          <div v-if="shots.length" class="storyboard-list">
            <article v-for="(shot, index) in shots" :key="shot.id" class="storyboard-card">
              <div class="storyboard-index"><span>{{ String(index + 1).padStart(2, "0") }}</span><small>{{ shot.act }}</small></div>
              <div class="storyboard-content">
                <div class="storyboard-title-row"><input v-model="shot.title" class="inline-title-input" /><span class="badge draft">{{ shot.status }}</span></div>
                <label class="field compact"><span>画面描述</span><textarea v-model="shot.description" rows="2" placeholder="这一页发生了什么？" /></label>
                <label class="field compact"><span>旁白</span><textarea v-model="shot.narration" rows="2" placeholder="这一页要读出的话……" /></label>
                <label class="field compact"><span>视觉提示</span><input v-model="shot.visual" placeholder="镜头、构图、光线和角色动作" /></label>
              </div>
            </article>
            <button class="add-shot-button" @click="addShot"><AppIcon name="plus" :size="15" /> 添加一个镜头</button>
          </div>
          <div v-else class="empty-state"><span class="empty-orb"><AppIcon name="layers" :size="23" /></span><strong>故事还在等待被分镜</strong><p>智能分镜会把故事拆成适合翻页的镜头，并自动生成画面提示。</p><button class="primary-button" :disabled="generating" @click="generateStoryboard">生成分镜</button></div>
          <div class="wizard-foot-actions"><button class="ghost-button" @click="changeStep(2)"><AppIcon name="chevron-left" :size="15" /> 返回角色</button><button class="primary-button" @click="changeStep(4)">进入场景编辑器 <AppIcon name="chevron-right" :size="16" /></button></div>
        </section>
      </main>

      <aside class="wizard-assistant">
        <div class="assistant-head"><span class="assistant-orb"><AppIcon name="sparkles" :size="17" /></span><div><strong>创作助手</strong><small>根据你的设定实时建议</small></div></div>
        <template v-if="step === 1">
          <div class="assistant-section">
            <h4>故事参数</h4>
            <label class="field compact"><span>故事类型</span><select v-model="params.genre"><option v-for="genre in writingGenres" :key="genre">{{ genre }}</option></select></label>
            <div class="assistant-two"><label class="field compact"><span>受众年龄</span><select v-model="params.ageRange"><option>0-3岁</option><option>3-6岁</option><option>5-8岁</option><option>6-10岁</option></select></label><label class="field compact"><span>叙事人称</span><select v-model="params.perspective"><option>第三人称</option><option>第一人称</option></select></label></div>
            <label class="field compact"><span>目标字数 <b>{{ params.wordTarget }}</b></span><input v-model.number="params.wordTarget" type="range" min="200" max="2000" step="100" /></label>
            <div class="toggle-list">
              <label><span><strong>深度思考</strong><small>让故事结构更完整</small></span><input v-model="params.deepThink" type="checkbox" /><i /></label>
              <label><span><strong>联网搜索</strong><small>补充真实背景知识</small></span><input v-model="params.webSearch" type="checkbox" /><i /></label>
              <label><span><strong>拟人化</strong><small>让万物拥有性格</small></span><input v-model="params.personification" type="checkbox" /><i /></label>
            </div>
          </div>
          <div class="assistant-tip"><AppIcon name="sparkles" :size="15" /><p>一个好故事往往只需要一个具体的小愿望，和一个意想不到的阻碍。</p></div>
          <div class="assistant-cost"><span>生成故事 · 服务端预估</span><strong>{{ storyEstimate?.cost ?? (session.plan?.level ? 1 : 2) }} 积分</strong></div>
        </template>
        <template v-else-if="step === 2">
          <div class="assistant-section"><h4>角色一致性小贴士</h4><ul class="assistant-list"><li>固定 2-3 个外观特征，比如围巾、发型或一小块光斑。</li><li>为角色写一个会反复出现的小动作，读者会更快记住他们。</li><li>生成场景时，系统会自动读取角色的外观描述。</li></ul></div>
          <div class="assistant-tip"><AppIcon name="users" :size="15" /><p>试着问自己：如果这个角色走进现实，你最想第一眼看到他身上的什么？</p></div>
        </template>
        <template v-else>
          <div class="assistant-section"><h4>分镜检查清单</h4><ul class="assistant-list"><li>每一页是否只讲一件事？</li><li>翻页前是否留下了一个小悬念？</li><li>画面里有没有可以让孩子发现的细节？</li></ul></div>
          <div class="assistant-tip"><AppIcon name="layers" :size="15" /><p>好的分镜不是文字的插图，而是用画面继续讲故事。</p></div>
        </template>
        <div class="assistant-footer"><button class="ghost-button" @click="router.push(`/editor/${workId}`)">直接进入编辑器 <AppIcon name="external" :size="14" /></button></div>
      </aside>
    </div>
  </div>

  <AppModal :open="characterModalOpen" :title="editingCharacterIndex < 0 ? '添加一个角色' : '编辑角色设定'" subtitle="CHARACTER SHEET" width="600px" @close="characterModalOpen = false">
    <div class="character-form-grid">
      <label class="field"><span>角色名称</span><input v-model="characterDraft.name" maxlength="20" placeholder="例如：小满" /></label>
      <label class="field"><span>角色类型</span><select v-model="characterDraft.category"><option>主角</option><option>伙伴</option><option>配角</option><option>反派</option><option>场景角色</option></select></label>
      <label class="field"><span>年龄</span><input v-model="characterDraft.age" placeholder="例如：8 岁" /></label>
      <label class="field"><span>性别</span><input v-model="characterDraft.gender" placeholder="不限定也可以" /></label>
      <label class="field full"><span>故事中的身份</span><input v-model="characterDraft.role" placeholder="例如：云朵邮局的小邮递员" /></label>
      <label class="field full"><span>外观描述</span><textarea v-model="characterDraft.appearance" rows="3" placeholder="脸型、发型、服装、标志性物件……" /></label>
      <label class="field full"><span>生成提示词</span><textarea v-model="characterDraft.prompt" rows="3" placeholder="补充风格、光线、构图和角色气质" /></label>
    </div>
    <template #footer><button class="secondary-button" @click="characterModalOpen = false">取消</button><button class="primary-button" @click="saveCharacter">保存角色</button></template>
  </AppModal>
</template>
