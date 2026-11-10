<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from "vue";
import { useRouter } from "vue-router";
import { formatApiError } from "@starpage/api-client";

import AppIcon from "../components/AppIcon.vue";
import AppModal from "../components/AppModal.vue";
import { api } from "../lib/api";
import { watchJob, type JobWatcher } from "../lib/jobs";
import { useSessionStore } from "../stores/session";
import { useToastStore } from "../stores/toast";
import type { CharacterVersion, Job, LibraryCharacter, Work, WorkList } from "../types";
import type { Character } from "@starpage/document-schema";

const router = useRouter();
const session = useSessionStore();
const toast = useToastStore();
const characters = ref<LibraryCharacter[]>([]);
const works = ref<Work[]>([]);
const motionCatalog = ref<{ actions: string[]; expressions: string[] }>({ actions: [], expressions: [] });
const loading = ref(true);
const search = ref("");
const activeCategory = ref("全部");
const editorOpen = ref(false);
const editingID = ref("");
const generatingID = ref("");
const useOpen = ref(false);
const selectedCharacter = ref<LibraryCharacter | null>(null);
const selectedWorkID = ref("");
const historyOpen = ref(false);
const historyLoading = ref(false);
const historyCharacter = ref<LibraryCharacter | null>(null);
const historyVersions = ref<CharacterVersion[]>([]);
const restoringVersionID = ref("");
const duplicatingID = ref("");
const saving = ref(false);
const form = reactive({
  name: "",
  category: "原创角色",
  role: "",
  age: "",
  gender: "",
  appearance: "",
  style: "柔光水彩",
  prompt: "",
  refImageUrl: "",
  actions: [] as string[],
  expressions: [] as string[],
});
let watcher: JobWatcher | null = null;

const categories = computed(() => ["全部", ...Array.from(new Set(characters.value.map((character) => character.category)))]);
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase();
  return characters.value.filter((character) => {
    if (activeCategory.value !== "全部" && character.category !== activeCategory.value) return false;
    if (query && !`${character.name} ${character.role} ${character.appearance}`.toLowerCase().includes(query)) return false;
    return true;
  });
});
const categoryCount = computed(() => new Set(characters.value.map((character) => character.category)).size);

async function load() {
  loading.value = true;
  try {
    const [characterList, workList, motionData] = await Promise.all([
      api.get<LibraryCharacter[]>("/api/v1/characters"),
      api.get<WorkList>("/api/v1/works", { pageSize: 50 }),
      api.get<{ actions: string[]; expressions: string[] }>("/api/v1/catalog/character-motion"),
    ]);
    characters.value = characterList;
    works.value = workList.items;
    motionCatalog.value = motionData;
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    loading.value = false;
  }
}

function openCreate() {
  editingID.value = "";
  Object.assign(form, {
    name: "",
    category: "原创角色",
    role: "",
    age: "",
    gender: "",
    appearance: "",
    style: "柔光水彩",
    prompt: "",
    refImageUrl: "",
    actions: [],
    expressions: [],
  });
  editorOpen.value = true;
}

function openEdit(character: LibraryCharacter) {
  editingID.value = character.id;
  Object.assign(form, {
    name: character.name,
    category: character.category,
    role: character.role,
    age: character.age,
    gender: character.gender,
    appearance: character.appearance,
    style: character.style,
    prompt: character.prompt,
    refImageUrl: character.refImageUrl || "",
    actions: [...(character.actions || [])],
    expressions: [...(character.expressions || [])],
  });
  editorOpen.value = true;
}

async function saveCharacter() {
  if (!form.name.trim() || saving.value) {
    toast.info("角色需要一个名字");
    return;
  }
  saving.value = true;
  try {
    if (editingID.value) {
      await api.patch(`/api/v1/characters/${editingID.value}`, form);
      toast.success("角色设定已保存");
    } else {
      await api.post("/api/v1/characters", form);
      toast.success("角色已创建");
    }
    editorOpen.value = false;
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    saving.value = false;
  }
}

async function openHistory(character: LibraryCharacter) {
  historyCharacter.value = character;
  historyVersions.value = [];
  historyOpen.value = true;
  historyLoading.value = true;
  try {
    historyVersions.value = await api.get<CharacterVersion[]>(`/api/v1/characters/${character.id}/versions`);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    historyLoading.value = false;
  }
}

async function restoreVersion(version: CharacterVersion) {
  if (!historyCharacter.value) return;
  if (!window.confirm(`恢复「${historyCharacter.value.name}」到版本 ${version.version}？当前设定会先保留为历史版本。`)) return;
  restoringVersionID.value = version.id;
  try {
    const restored = await api.post<LibraryCharacter>(`/api/v1/characters/${historyCharacter.value.id}/versions/${version.id}/restore`);
    historyCharacter.value = restored;
    toast.success(`已恢复到版本 ${version.version}`);
    await load();
    await openHistory(restored);
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    restoringVersionID.value = "";
  }
}

async function duplicateCharacter(character: LibraryCharacter) {
  if (duplicatingID.value) return;
  duplicatingID.value = character.id;
  try {
    const duplicate = await api.post<LibraryCharacter>(`/api/v1/characters/${character.id}/duplicate`);
    toast.success(`已复制为「${duplicate.name}」`);
    await load();
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    duplicatingID.value = "";
  }
}

async function generatePortrait(character: LibraryCharacter) {
  if (generatingID.value) return;
  generatingID.value = character.id;
  try {
    const job = await api.post<Job>(`/api/v1/characters/${character.id}/generate`, {
      prompt: `${character.name}。${character.appearance}。${(character.actions || []).join("、")}。${(character.expressions || []).join("、")}。${character.prompt}`,
      style: character.style,
    });
    watcher?.cancel();
    watcher = watchJob(job.id);
    await watcher.promise;
    await load();
    await session.refreshProfile();
    toast.success("角色形象已更新");
  } catch (error) {
    toast.error(formatApiError(error));
  } finally {
    generatingID.value = "";
    watcher = null;
  }
}

function confirmDelete(character: LibraryCharacter) {
  if (!window.confirm(`删除角色「${character.name}」？`)) return;
  void api.delete(`/api/v1/characters/${character.id}`)
    .then(() => {
      toast.success("角色已删除");
      return load();
    })
    .catch((error) => toast.error(formatApiError(error)));
}

function openUse(character: LibraryCharacter) {
  selectedCharacter.value = character;
  selectedWorkID.value = works.value[0]?.id || "";
  useOpen.value = true;
}

async function addToWork() {
  if (!selectedCharacter.value || !selectedWorkID.value) return;
  try {
    await api.post<Character>(`/api/v1/works/${selectedWorkID.value}/characters`, {
      name: selectedCharacter.value.name,
      category: selectedCharacter.value.category,
      role: selectedCharacter.value.role,
      age: selectedCharacter.value.age,
      gender: selectedCharacter.value.gender,
      appearance: selectedCharacter.value.appearance,
      style: selectedCharacter.value.style,
      prompt: selectedCharacter.value.prompt,
      refImageUrl: selectedCharacter.value.imageUrl,
      actions: selectedCharacter.value.actions || [],
      expressions: selectedCharacter.value.expressions || [],
    });
    useOpen.value = false;
    toast.success("角色已加入作品");
  } catch (error) {
    toast.error(formatApiError(error));
  }
}

function dateLabel(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { month: "short", day: "numeric" }).format(new Date(value));
}

onMounted(load);
onBeforeUnmount(() => watcher?.cancel());
</script>

<template>
  <div class="roles-view">
    <section class="roles-hero">
      <div class="roles-hero-copy">
        <p class="eyebrow">CHARACTER LIBRARY</p>
        <h2>让角色先<br /><em>被记住</em></h2>
        <p>一个发型、一件旧外套、一个只有他会做的小动作。角色不是装饰，他们是故事的另一种入口。</p>
        <div class="roles-hero-actions"><button class="primary-button" @click="openCreate"><AppIcon name="plus" :size="16" /> 创建角色</button><button class="secondary-button" @click="router.push('/create/book')">在绘本中创建</button></div>
      </div>
      <div class="roles-hero-card">
        <div class="character-sketch">
          <span class="sketch-halo" />
          <span class="sketch-head" />
          <span class="sketch-body" />
          <span class="sketch-star star-one">✦</span>
          <span class="sketch-star star-two">✦</span>
          <span class="sketch-book">BOOK OF<br />FRIENDS</span>
        </div>
        <div class="roles-hero-stats"><div><strong>{{ characters.length }}</strong><span>位角色</span></div><div><strong>{{ categoryCount }}</strong><span>个类别</span></div><div><strong>{{ characters.reduce((sum, item) => sum + item.useCount, 0) }}</strong><span>次被使用</span></div></div>
      </div>
    </section>

    <div class="roles-toolbar">
      <div class="category-tabs"><button v-for="category in categories" :key="category" :class="{ active: activeCategory === category }" @click="activeCategory = category">{{ category }}</button></div>
      <label class="search-field"><AppIcon name="search" :size="16" /><input v-model="search" placeholder="搜索角色" /></label>
    </div>

    <div v-if="loading" class="character-library-grid">
      <div v-for="i in 6" :key="i" class="library-character-card skeleton-card"><div class="skeleton library-character-art" /><div class="skeleton line" /></div>
    </div>
    <div v-else-if="filtered.length" class="character-library-grid">
      <article v-for="character in filtered" :key="character.id" class="library-character-card">
        <div class="library-character-art" :style="{ backgroundImage: `url(${character.imageUrl})` }">
          <span class="character-category-pill">{{ character.category }}</span>
          <div class="character-art-actions"><button @click="openEdit(character)"><AppIcon name="edit" :size="15" /></button><button @click="openUse(character)"><AppIcon name="plus" :size="16" /></button></div>
          <span v-if="generatingID === character.id" class="character-generating"><AppIcon name="refresh" class="spin" :size="18" /> 正在生成</span>
        </div>
        <div class="library-character-copy">
          <div class="library-character-name"><div><h3>{{ character.name }}</h3><p>{{ character.role || character.appearance || "这位角色还没有写下故事。" }}</p></div><button class="icon-button mini" @click="openEdit(character)"><AppIcon name="more" :size="15" /></button></div>
          <div class="library-character-meta"><span>{{ character.age || "年龄未定" }}</span><span>{{ character.style }}</span><span v-if="character.expressions?.length">{{ character.expressions.slice(0, 2).join(" / ") }}</span><time>{{ dateLabel(character.createdAt) }}</time></div>
          <div class="library-character-actions"><button @click="generatePortrait(character)" :disabled="generatingID === character.id"><AppIcon :name="generatingID === character.id ? 'refresh' : 'wand'" :size="14" :class="{ spin: generatingID === character.id }" /> 生成新形象</button><button @click="openUse(character)">加入作品</button><button @click="openHistory(character)"><AppIcon name="clock" :size="13" /> 版本 {{ character.version || 1 }}</button><button class="danger" @click="confirmDelete(character)"><AppIcon name="trash" :size="14" /></button></div>
        </div>
      </article>
    </div>
    <div v-else class="empty-state roles-empty"><span class="empty-orb"><AppIcon name="users" :size="23" /></span><strong>{{ search ? "没有找到匹配的角色" : "角色库还没有朋友" }}</strong><p>创建角色后，可以在绘本、场景和卡牌中反复使用他们。</p><button class="primary-button" @click="openCreate">创建第一个角色</button></div>

    <AppModal :open="editorOpen" :title="editingID ? '编辑角色设定' : '创建一个新角色'" subtitle="CHARACTER SHEET" width="660px" @close="editorOpen = false">
      <div class="character-editor-layout">
        <div class="character-editor-preview">
          <div><span>{{ form.name.slice(0, 1) || "?" }}</span><small>角色形象将在保存后生成</small></div>
          <p>稳定的外观锚点，会让角色在每一页都像同一个人。</p>
        </div>
        <div class="character-editor-form">
          <div class="field-row"><label class="field"><span>角色名称</span><input v-model="form.name" placeholder="例如：小满" /></label><label class="field"><span>类别</span><select v-model="form.category"><option>原创角色</option><option>主角</option><option>伙伴</option><option>配角</option><option>幻想生物</option></select></label></div>
          <label class="field"><span>故事中的身份</span><input v-model="form.role" placeholder="例如：云朵邮局的小邮递员" /></label>
          <div class="field-row"><label class="field"><span>年龄</span><input v-model="form.age" placeholder="8 岁" /></label><label class="field"><span>性别</span><input v-model="form.gender" placeholder="不限定" /></label></div>
          <label class="field"><span>外观描述</span><textarea v-model="form.appearance" rows="3" placeholder="脸型、发型、服装、标志性小物件……" /></label>
          <label class="field"><span>风格</span><select v-model="form.style"><option>柔光水彩</option><option>东方绘本</option><option>暖色手绘</option><option>剪纸拼贴</option><option>电影感插画</option></select></label>
          <label class="field"><span>生成提示词</span><textarea v-model="form.prompt" rows="3" placeholder="补充气质、光线、构图、画面细节" /></label>
          <div class="character-motion-picker"><span>常用动作</span><div><button v-for="action in motionCatalog.actions" :key="action" type="button" :class="{ active: form.actions.includes(action) }" @click="form.actions = form.actions.includes(action) ? form.actions.filter((item) => item !== action) : [...form.actions, action].slice(0, 4)">{{ action }}</button></div></div>
          <div class="character-motion-picker"><span>表情库</span><div><button v-for="expression in motionCatalog.expressions" :key="expression" type="button" :class="{ active: form.expressions.includes(expression) }" @click="form.expressions = form.expressions.includes(expression) ? form.expressions.filter((item) => item !== expression) : [...form.expressions, expression].slice(0, 4)">{{ expression }}</button></div></div>
        </div>
      </div>
      <template #footer><button class="secondary-button" @click="editorOpen = false">取消</button><button class="primary-button" :disabled="saving" @click="saveCharacter">{{ saving ? "保存中…" : "保存角色" }}</button></template>
    </AppModal>

    <AppModal :open="useOpen" title="把角色加入作品" subtitle="USE IN A STORY" width="480px" @close="useOpen = false">
      <div v-if="selectedCharacter" class="use-character-summary"><img :src="selectedCharacter.imageUrl" :alt="selectedCharacter.name" /><div><strong>{{ selectedCharacter.name }}</strong><p>{{ selectedCharacter.role || selectedCharacter.appearance }}</p></div></div>
      <label class="field"><span>选择作品</span><select v-model="selectedWorkID"><option v-for="work in works" :key="work.id" :value="work.id">{{ work.title }}</option></select></label>
      <template #footer><button class="secondary-button" @click="useOpen = false">取消</button><button class="primary-button" :disabled="!selectedWorkID" @click="addToWork">加入作品</button></template>
    </AppModal>

    <AppModal :open="historyOpen" title="角色版本历史" :subtitle="historyCharacter?.name || 'CHARACTER VERSIONS'" width="680px" @close="historyOpen = false">
      <div v-if="historyLoading" class="character-version-list"><div v-for="index in 3" :key="index" class="character-version-skeleton skeleton" /></div>
      <div v-else-if="historyVersions.length" class="character-version-list">
        <article v-for="version in historyVersions" :key="version.id" class="character-version-row">
          <span class="character-version-badge">v{{ version.version }}</span>
          <div>
            <strong>{{ version.label }}</strong>
            <p>{{ version.snapshot.name }} · {{ version.snapshot.role || version.snapshot.appearance || "未填写身份" }}</p>
            <small>{{ version.snapshot.appearance || "未填写外观描述" }}</small>
          </div>
          <time>{{ dateLabel(version.createdAt) }}</time>
          <button class="secondary-button small" :disabled="restoringVersionID === version.id" @click="restoreVersion(version)">
            <AppIcon name="refresh" :size="13" /> {{ restoringVersionID === version.id ? "恢复中" : "恢复" }}
          </button>
        </article>
      </div>
      <div v-else class="small-empty">该角色还没有历史版本。</div>
      <div class="character-version-note"><AppIcon name="shield" :size="15" /><p>恢复不会删除当前设定，而是追加一个新版本；每个角色最多保留 20 个历史版本。</p></div>
      <template #footer>
        <button class="secondary-button" :disabled="Boolean(duplicatingID)" @click="historyCharacter && duplicateCharacter(historyCharacter)">
          <AppIcon name="copy" :size="14" /> {{ duplicatingID ? "复制中…" : "复制当前角色" }}
        </button>
        <button class="primary-button" @click="historyOpen = false">完成</button>
      </template>
    </AppModal>
  </div>
</template>
