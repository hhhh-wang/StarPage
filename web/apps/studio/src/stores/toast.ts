import { defineStore } from "pinia";

export type ToastKind = "success" | "error" | "info";
export type ToastItem = {
  id: number;
  message: string;
  kind: ToastKind;
};

let nextID = 1;

export const useToastStore = defineStore("toast", {
  state: () => ({
    items: [] as ToastItem[],
  }),
  actions: {
    push(message: string, kind: ToastKind = "info", duration = 3200) {
      const id = nextID++;
      this.items.push({ id, message, kind });
      window.setTimeout(() => this.remove(id), duration);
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
    remove(id: number) {
      this.items = this.items.filter((item) => item.id !== id);
    },
  },
});
