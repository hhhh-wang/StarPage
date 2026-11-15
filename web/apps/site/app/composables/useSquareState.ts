type SquareSnapshot = {
  query: Record<string, string | number | undefined>;
  scrollY: number;
};

export function useSquareState() {
  const snapshots = useState<Record<string, SquareSnapshot>>("square-navigation-snapshots", () => ({}));
  function save(key: string, query: Record<string, string | number | undefined>, scrollY: number) {
    snapshots.value[key] = { query: { ...query }, scrollY: Number.isFinite(scrollY) ? Math.max(0, scrollY) : 0 };
  }

  function restore(key: string) {
    const snapshot = snapshots.value[key];
    return snapshot ? { query: { ...snapshot.query }, scrollY: snapshot.scrollY } : undefined;
  }

  return { save, restore };
}
