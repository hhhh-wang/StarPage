import { nextTick, ref, watch, type Ref } from 'vue';

export function useSelectionTable(page: Ref<number>, pages: Readonly<Ref<number>>) {
  const tableRegion = ref<HTMLElement | null>(null);
  const selectionBar = ref<HTMLElement | null>(null);
  const selectionHeight = ref(0);

  // 窄屏批量操作会换行，翻页定位应避开实际的操作栏高度。
  watch(selectionBar, (bar, _, onCleanup) => {
    selectionHeight.value = bar?.offsetHeight ?? 0;
    if (!bar) return;
    const observer = new ResizeObserver(() => { selectionHeight.value = bar.offsetHeight; });
    observer.observe(bar, { box: 'border-box' });
    onCleanup(() => observer.disconnect());
  }, { flush: 'post' });

  async function changePage(nextPage: number) {
    page.value = Math.max(1, Math.min(nextPage, pages.value));
    await nextTick();
    tableRegion.value?.focus({ preventScroll: true });
    tableRegion.value?.scrollIntoView({ block: 'start' });
  }

  return { tableRegion, selectionBar, selectionHeight, changePage };
}
