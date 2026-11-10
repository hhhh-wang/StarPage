type ToastKind = "success" | "error" | "info";
type SiteToastItem = { id: number; message: string; kind: ToastKind };

let sequence = 1;

export function useSiteToast() {
  const items = useState<SiteToastItem[]>("site-toasts", () => []);

  function push(message: string, kind: ToastKind = "info", duration = 3200) {
    const id = sequence++;
    items.value = [...items.value, { id, message, kind }];
    if (import.meta.client) {
      window.setTimeout(() => {
        items.value = items.value.filter((item) => item.id !== id);
      }, duration);
    }
  }

  return {
    items,
    push,
    success: (message: string) => push(message, "success"),
    error: (message: string) => push(message, "error", 4600),
    info: (message: string) => push(message, "info"),
  };
}
