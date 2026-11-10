import { defineStore } from "pinia";

type ToastKind = "success" | "error" | "info";
let seq = 1;

export const useToast = defineStore("admin-toast", {
  state: () => ({ items: [] as Array<{ id: number; message: string; kind: ToastKind }> }),
  actions: {
    push(message: string, kind: ToastKind = "info", duration = 3200) {
      const id = seq++;
      this.items.push({ id, message, kind });
      window.setTimeout(() => {
        this.items = this.items.filter((item) => item.id !== id);
      }, duration);
    },
    success(message: string) {
      this.push(message, "success");
    },
    error(message: string) {
      this.push(message, "error", 4600);
    },
    info(message: string) {
      this.push(message, "info");
    },
  },
});
