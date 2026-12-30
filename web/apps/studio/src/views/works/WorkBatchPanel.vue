<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from "vue";
import AppIcon from "../../components/AppIcon.vue";
import AppModal from "../../components/AppModal.vue";
import { useSessionStore } from "../../stores/session";
import type { Series, Work } from "../../types";
import {
  exportFormats, exportLimit, jobLabels, resolutions, selectionTitle, validId, type BatchItem, type BatchPlan,
} from "./batch-commands";
import { useBatchExport } from "./useBatchExport";
import { canInspectItem, canSubmitItem, itemMessage, needsInspection, useWorkBatch } from "./useWorkBatch";

const props = defineProps<{
  selecting: boolean;
  selected: Work[];
  selectableCount: number;
  works: Work[];
  series: Series[];
  blocked: boolean;
  workType: string;
}>();
const emit = defineEmits<{
  "toggle-all": [];
  cancel: [];
  started: [];
  refresh: [];
  finished: [];
}>();

const titles = {
  move: "移动系列", trash: "移入回收站", export: "批量导出", guide: "单项导出方式",
  details: "批量操作详情", retry: "确认按原请求继续", discard: "清除本批记录？",
};
const session = useSessionStore();
const dialog = ref<keyof typeof titles | null>(null);
const checkAll = ref<HTMLInputElement | null>(null);
const detailsButton = ref<HTMLButtonElement | null>(null);
const dialogBody = ref<HTMLElement | null>(null);
const target = ref<string | null>(null);
const retryItems = ref<BatchItem[]>([]);
const batch = reactive(useWorkBatch(() => emit("refresh"), () => props.blocked));
const current = computed(() => batch.current);
const member = computed(() => session.plan?.level ?? 0);
const booksOnly = computed(() => props.workType === "book" && props.selected.every(work => work.type === "book"));
const quote = reactive(useBatchExport(
  () => dialog.value === "export" && booksOnly.value ? props.selected : null,
  () => member.value,
));
const seriesOptions = computed(() => props.series.filter(item => item.ownerId === session.user?.id && validId(item.id)));
const canRemove = computed(() => props.selected.some(work => work.seriesId));
const moving = computed(() => {
  if (target.value === null || (target.value && !seriesOptions.value.some(item => item.id === target.value))) return [];
  return props.selected.filter(work => (work.seriesId || "") !== target.value);
});
const selectable = computed(() => props.selected.length > 0 && batch.writable);
const overLimit = computed(() => booksOnly.value && props.selected.length > exportLimit);
const pending = computed(() => current.value?.items.filter(canSubmitItem) ?? []);
const canInspect = computed(() => current.value?.items.some(canInspectItem));
const retryCost = computed(() => retryItems.value.reduce((sum, item) => sum + (item.cost ?? 0), 0));
const summary = computed(() => {
  const counts = { 已完成: 0, 已提交: 0, 失败: 0, 已取消: 0, 待核对: 0, 待提交: 0, 提交中: 0, 核对中: 0 };
  for (const item of current.value?.items ?? []) {
    if (item.workId === batch.workingId) counts[batch.checking ? "核对中" : "提交中"]++;
    else if (item.jobStatus === "queued" || item.jobStatus === "running") counts["已提交"]++;
    else if (item.jobStatus === "canceled") counts["已取消"]++;
    else if (item.state === "done") counts["已完成"]++;
    else if (item.state === "failed") counts["失败"]++;
    else if (item.state === "waiting") counts["待提交"]++;
    else counts["待核对"]++;
  }
  return Object.entries(counts).filter(([, count]) => count).map(([label, count]) => `${label} ${count}`).join(" · ");
});
const operation = computed(() => {
  const plan = current.value?.plan;
  if (!plan) return "";
  if (plan.kind === "move") {
    if (!plan.seriesId) return "移出系列";
    const series = seriesOptions.value.find(item => item.id === plan.seriesId);
    return `移至「${series?.title || plan.seriesId}」`;
  }
  if (plan.kind === "trash") return titles.trash;
  const format = exportFormats.find(option => option.value === plan.format);
  return `${format?.label} · ${plan.resolution} · ${plan.watermark ? "带水印" : "无水印"}`;
});

function workTitle(item: BatchItem) {
  const work = props.works.find(work => work.id === item.workId && work.ownerId === current.value?.ownerId);
  return item.title || (work ? selectionTitle(work, props.works) : `作品编号 ${item.workId}`);
}

function stateLabel(item: BatchItem) {
  if (item.workId === batch.workingId) return batch.checking ? "核对中" : "提交中";
  if (item.jobStatus) return jobLabels[item.jobStatus];
  return { waiting: "待提交", unknown: "待核对", missing: "暂无回执", failed: "提交失败", done: "已完成" }[item.state];
}

function itemCost(item: BatchItem) {
  if (item.actualCost === undefined) return `报价 ${item.cost} 积分`;
  if (item.jobStatus === "queued" || item.jobStatus === "running") return `预扣 ${item.actualCost} 积分`;
  if (item.jobStatus === "succeeded") return `已扣 ${item.actualCost} 积分`;
  return `原费用 ${item.actualCost} 积分`;
}

function start() {
  if (!selectable.value || !props.selecting || current.value) return;
  const works = dialog.value === "move" ? moving.value : props.selected;
  let plan: BatchPlan;
  if (dialog.value === "move" && target.value !== null) plan = { kind: "move", seriesId: target.value };
  else if (dialog.value === "trash") plan = { kind: "trash" };
  else if (dialog.value === "export" && booksOnly.value && quote.ready) {
    plan = { kind: "export", format: quote.format, resolution: quote.resolution, watermark: member.value < 2 || quote.watermark };
  } else return;

  const items = works.map(work => {
    const identity = { workId: work.id, title: work.title };
    if (plan.kind !== "export") return { ...identity, updatedAt: work.updatedAt };
    const estimate = quote.quotes.get(work.id);
    return { ...identity, cost: estimate?.cost, revision: estimate?.revision };
  });
  if (batch.start(plan, items)) {
    dialog.value = "details";
    emit("started");
  }
}

function confirmRetry(items: BatchItem[]) {
  retryItems.value = items;
  dialog.value = "retry";
}

function retry() {
  batch.retry(retryItems.value);
  dialog.value = "details";
}

function finish() {
  if (dialog.value === "details" && current.value?.items.some(item => needsInspection(item) || canSubmitItem(item))) {
    dialog.value = "discard";
    return;
  }
  if (batch.finish()) {
    dialog.value = null;
    emit("finished");
  } else dialog.value = "details";
}

async function close() {
  if (dialog.value === "retry" || dialog.value === "discard") {
    dialog.value = "details";
    return;
  }
  dialog.value = null;
  await nextTick();
  detailsButton.value?.focus();
}

watch(() => props.selecting, selecting => {
  if (selecting) checkAll.value?.focus();
  else if (!current.value) dialog.value = null;
}, { flush: "post" });
watch([() => session.user?.id, () => session.generation], () => {
  dialog.value = null;
  target.value = null;
  retryItems.value = [];
  quote.format = "pdf";
  quote.resolution = "1080p";
  quote.watermark = false;
});
watch(dialog, (next, previous) => {
  if (next !== "retry") retryItems.value = [];
  if (next && previous) {
    dialogBody.value?.focus({ preventScroll: true });
    dialogBody.value?.scrollIntoView({ block: "start" });
  }
}, { flush: "post" });

defineExpose({
  active: computed(() => !!current.value),
  busy: computed(() => batch.busy),
  dialogOpen: computed(() => !!dialog.value),
});
</script>

<template>
  <section v-if="selecting && !current" class="batch-bar selection-bar" aria-label="批量操作">
    <label class="batch-check">
      <input
        ref="checkAll" type="checkbox" :checked="!!selectableCount && selected.length === selectableCount"
        :indeterminate="selected.length > 0 && selected.length < selectableCount" :disabled="!selectableCount"
        @change="emit('toggle-all')" @keydown.enter.prevent="emit('toggle-all')"
      />全选本页
    </label>
    <span class="batch-count" role="status">已选 {{ selected.length }} 项</span>
    <div class="batch-actions">
      <button class="ghost-button" :disabled="!selectable" @click="target = null; dialog = 'move'">
        <AppIcon name="layers" :size="17" />移动系列
      </button>
      <button class="ghost-button" :disabled="!selectable || overLimit" @click="dialog = booksOnly ? 'export' : 'guide'">
        <AppIcon name="download" :size="17" />{{ booksOnly ? "批量导出" : "导出方式" }}
      </button>
      <button class="ghost-button danger" :disabled="!selectable" @click="dialog = 'trash'">
        <AppIcon name="trash" :size="17" />移入回收站
      </button>
    </div>
    <button class="ghost-button cancel-select" @click="emit('cancel')">取消选择</button>
    <span v-if="overLimit" class="limit" role="status">每分钟最多导出 {{ exportLimit }} 项，请减少选择后再导出。</span>
  </section>
  <section v-else-if="current" class="batch-bar progress-bar" aria-label="批量操作进度">
    <span class="batch-icon"><AppIcon :name="batch.busy ? 'refresh' : 'layers'" :size="18" :class="{ spin: batch.busy }" /></span>
    <div class="batch-progress" :role="dialog ? undefined : 'status'">
      <strong>{{ titles[current.plan.kind] }} · {{ current.items.length }} 项</strong>
      <span>{{ summary }}</span>
    </div>
    <button ref="detailsButton" class="ghost-button" @click="dialog = 'details'">
      查看详情<AppIcon name="chevron-right" :size="16" />
    </button>
  </section>

  <AppModal :open="!!dialog" :title="dialog ? titles[dialog] : ''" width="560px" @close="close">
    <div ref="dialogBody" tabindex="-1" class="batch-body">
      <template v-if="current">
        <div class="batch-total" role="status">
          <strong>{{ operation }} <span class="item-count">· {{ dialog === "retry" ? retryItems.length : current.items.length }} 项</span></strong>
          <span v-if="dialog !== 'retry'">{{ summary }}</span>
          <span v-else-if="current.plan.kind === 'export'">按原报价合计 {{ retryCost }} 积分</span>
        </div>
        <p v-if="dialog === 'discard'" class="batch-warning">
          仍有作品待核对或可继续提交。清除记录后将失去本批的核对与重试入口，已提交的请求仍可能完成。
        </p>
        <p v-else-if="dialog === 'retry'">沿用首次确认的目标、版本和请求键。若原操作已生效，将返回原结果。</p>
        <template v-else>
          <p v-if="batch.notice" class="batch-warning" role="alert">{{ batch.notice }}</p>
          <p v-if="current.plan.kind === 'export'">在任务中心查看生成进度和下载文件。任务失败或取消后释放预扣积分。</p>
          <div v-if="canInspect || pending.length" class="result-actions">
            <button v-if="canInspect" class="secondary-button" :disabled="batch.busy" @click="batch.inspect">
              <AppIcon name="refresh" :size="16" />核对原结果
            </button>
            <button v-if="pending.length" class="secondary-button" :disabled="batch.busy || !batch.writable" @click="confirmRetry(pending)">
              {{ pending.some(item => item.state !== "waiting") ? "按原请求继续" : "继续提交" }} {{ pending.length }} 项
            </button>
          </div>
        </template>
        <ul v-if="dialog !== 'discard'" class="batch-list" aria-label="逐项结果">
          <li v-for="item in dialog === 'retry' ? retryItems : current.items" :key="item.workId">
            <div class="batch-work">
              <strong>{{ workTitle(item) }}</strong>
              <span v-if="item.revision">版本 {{ item.revision }} · {{ itemCost(item) }}</span>
              <span v-if="itemMessage(item)" :class="{ 'batch-warning': item.state === 'failed' || item.actualCost !== item.cost && item.jobId }">{{ itemMessage(item) }}</span>
            </div>
            <div class="batch-result">
              <span :class="item.jobStatus ?? item.state">{{ stateLabel(item) }}</span>
              <RouterLink v-if="item.jobId" class="text-button" :to="{ path: '/jobs', query: { job: item.jobId } }" :aria-label="`查看任务：${workTitle(item)}`">查看任务</RouterLink>
              <button
                v-else-if="dialog === 'details' && canSubmitItem(item) && pending.length > 1" class="text-button"
                :disabled="batch.busy || !batch.writable" :aria-label="`按原请求继续：${workTitle(item)}`" @click="confirmRetry([item])"
              >{{ item.state === "waiting" ? "继续提交" : "原键重试" }}</button>
            </div>
          </li>
        </ul>
      </template>
      <template v-else-if="dialog === 'guide'">
        <p v-if="workType === 'video'">请逐个进入视频的「预览与导出」，确认画面、音轨与导出设置。</p>
        <p v-else-if="workType === 'card'">请逐个进入卡牌工坊，使用「导出」保存卡组。</p>
        <p v-else>打开单张图片后，可通过浏览器保存。</p>
        <ul class="batch-list">
          <li v-for="work in selected" :key="work.id">
            <strong>{{ work.title }}</strong>
            <RouterLink v-if="work.type === 'video'" class="text-button" :to="`/create/video/${work.id}`" :aria-label="`打开视频：${work.title}`">打开视频</RouterLink>
            <RouterLink v-else-if="work.type === 'card'" class="text-button" :to="`/cards/${work.id}`" :aria-label="`打开卡组：${work.title}`">打开卡组</RouterLink>
            <a v-else-if="work.coverUrl" v-media-href="work.coverUrl" class="text-button" target="_blank" rel="noreferrer" :aria-label="`查看图片：${work.title}`">查看图片</a>
            <span v-else>暂无图片</span>
          </li>
        </ul>
      </template>
      <template v-else>
        <template v-if="dialog === 'move'">
          <label class="field">
            <span>目标系列</span>
            <select v-model="target" :disabled="!seriesOptions.length && !canRemove">
              <option :value="null" disabled>请选择目标</option>
              <option v-if="canRemove" value="">移出当前系列</option>
              <option v-for="entry in seriesOptions" :key="entry.id" :value="entry.id">{{ entry.title }}</option>
            </select>
          </label>
          <p v-if="!seriesOptions.length">暂无可加入的系列，可返回作品页「新建系列」。</p>
          <p role="status">
            已选 {{ selected.length }} 项<template v-if="target !== null">，将{{ target ? "移动" : "移出" }} {{ moving.length }} 项，跳过 {{ selected.length - moving.length }} 项</template>。
          </p>
        </template>
        <p v-if="dialog === 'trash'">确认将这 {{ selected.length }} 项作品移入回收站？已发布的作品将停止公开，可从回收站恢复为草稿。</p>
        <template v-if="dialog === 'export'">
          <div class="export-fields">
            <label class="field">
              <span>导出格式</span>
              <select v-model="quote.format">
                <option v-for="option in exportFormats" :key="option.value" :value="option.value" :disabled="option.level > member">
                  {{ option.label }}{{ option.level > member ? (option.level === 2 ? " · 畅享版" : " · 全能版") : "" }}
                </option>
              </select>
            </label>
            <label class="field">
              <span>清晰度</span>
              <select v-model="quote.resolution">
                <option v-for="size in resolutions" :key="size" :value="size" :disabled="size === '4k' && member < 3">
                  {{ size.replace("k", "K") }}{{ size === "4k" && member < 3 ? " · 全能版" : "" }}
                </option>
              </select>
            </label>
          </div>
          <label class="batch-check">
            <input type="checkbox" :checked="member < 2 || quote.watermark" :disabled="member < 2" @change="quote.watermark = ($event.target as HTMLInputElement).checked" />
            添加水印{{ member < 2 ? "（畅享版起可关闭）" : "" }}
          </label>
          <div class="batch-total" role="status">
            <strong v-if="quote.estimating">正在估算 {{ selected.length }} 项费用…</strong>
            <template v-else-if="quote.total">
              <strong>{{ selected.length }} 项 · 合计 {{ quote.total.cost }} 积分</strong>
              <span>可用 {{ quote.total.balance }} 积分</span>
            </template>
            <strong v-else>暂未取得完整报价</strong>
            <p v-if="quote.problem" class="batch-warning">{{ quote.problem }}</p>
            <button v-if="!quote.estimating" class="text-button" @click="quote.reestimate">重新估算</button>
          </div>
          <p>每分钟最多提交 {{ exportLimit }} 次，含单项导出。逐项按确认的版本和积分预扣，任务失败或取消后释放积分。</p>
        </template>
        <ul class="batch-list" aria-label="已选作品">
          <li v-for="work in selected" :key="work.id">
            <div class="batch-work">
              <strong>{{ work.title }}</strong>
              <span v-if="dialog === 'export' && quote.quotes.get(work.id)?.error" class="batch-warning">{{ quote.quotes.get(work.id)?.error }}</span>
            </div>
            <span v-if="dialog === 'move' && (work.seriesId || '') === target">跳过</span>
            <span v-if="dialog === 'export' && quote.quotes.get(work.id)?.revision && !quote.quotes.get(work.id)?.error" class="quote-cost">
              版本 {{ quote.quotes.get(work.id)?.revision }} · {{ quote.quotes.get(work.id)?.cost }} 积分
            </span>
          </li>
        </ul>
      </template>
    </div>
    <template #footer>
      <template v-if="dialog === 'details'">
        <button class="ghost-button" :disabled="batch.busy" title="清除本批的浏览器恢复记录" @click="finish">结束本批</button>
        <button class="primary-button" @click="close">收起详情</button>
      </template>
      <template v-else>
        <button class="secondary-button" @click="close">{{ dialog === "guide" ? "返回" : "取消" }}</button>
        <button v-if="dialog === 'discard'" class="primary-button destructive" @click="finish">确认清除</button>
        <button v-else-if="dialog === 'retry'" class="primary-button" :disabled="!batch.writable || batch.busy" @click="retry">
          确认继续{{ current?.plan.kind === "export" ? ` · ${retryCost} 积分` : "" }}
        </button>
        <button v-else-if="dialog === 'move'" class="primary-button" :disabled="!moving.length || !selectable" @click="start">
          确认{{ target === "" ? "移出" : "移动" }} {{ moving.length }} 项
        </button>
        <button v-else-if="dialog === 'trash'" class="primary-button destructive" :disabled="!selectable" @click="start">确认移入回收站</button>
        <button v-else-if="dialog === 'export'" class="primary-button" :disabled="!quote.ready || !selectable" @click="start">
          确认导出{{ quote.ready ? ` · ${quote.total?.cost} 积分` : "" }}
        </button>
      </template>
    </template>
  </AppModal>
</template>

<style scoped src="./batch.css"></style>
