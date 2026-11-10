type SquareSnapshot = {
  query: Record<string, string | number | undefined>;
  scrollY: number;
};

const snapshots = new Map<string, SquareSnapshot>();

export function useSquareState() {
  function save(key: string, query: Record<string, string | number | undefined>, scrollY: number) {
    snapshots.set(key, { query, scrollY });
  }

  function restore(key: string) {
    return snapshots.get(key);
  }

  return { save, restore };
}
