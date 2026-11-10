import { defineStore } from "pinia";

type Kind = "success" | "error" | "info";
let nextID = 1;

export const useOrgToast = defineStore("org-toast", {
  state: () => ({ items: [] as Array<{ id: number; message: string; kind: Kind }> }),
  actions: {
    push(message: string, kind: Kind = "info", duration = 3200) {
      const id = nextID++;
      this.items.push({ id, message, kind });
      window.setTimeout(() => {
        this.items = this.items.filter((item) => item.id !== id);
      }, duration);
    },
    success(message: string) {
      this.push(message, "success");
    },
    error(message: string) {
      this.push(message, "error", 4500);
    },
  },
});
