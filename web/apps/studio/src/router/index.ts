import { createRouter, createWebHistory } from "vue-router";

import BookCreateView from "../views/BookCreateView.vue";
import EditorView from "../views/EditorView.vue";
import HomeView from "../views/HomeView.vue";
import ToolsView from "../views/ToolsView.vue";
import WorksView from "../views/WorksView.vue";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/", name: "home", component: HomeView },
    { path: "/works", name: "works", component: WorksView },
    { path: "/create/book", name: "book-create", component: BookCreateView },
    { path: "/editor/:id", name: "editor", component: EditorView },
    { path: "/tools", name: "tools", component: ToolsView },
  ],
});

export default router;
