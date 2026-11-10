import { createRouter, createWebHistory } from "vue-router";

import { useSessionStore } from "../stores/session";
import AssetsView from "../views/AssetsView.vue";
import AudioView from "../views/AudioView.vue";
import AssignmentsView from "../views/AssignmentsView.vue";
import FavoritesView from "../views/FavoritesView.vue";
import BillingView from "../views/BillingView.vue";
import BookCreateView from "../views/BookCreateView.vue";
import CardWorkshopView from "../views/CardWorkshopView.vue";
import EditorView from "../views/EditorView.vue";
import HomeView from "../views/HomeView.vue";
import JobsView from "../views/JobsView.vue";
import LearningView from "../views/LearningView.vue";
import LoginView from "../views/LoginView.vue";
import ProfileView from "../views/ProfileView.vue";
import RegisterView from "../views/RegisterView.vue";
import RolesView from "../views/RolesView.vue";
import ToolView from "../views/ToolView.vue";
import ToolsView from "../views/ToolsView.vue";
import VideoCreateView from "../views/VideoCreateView.vue";
import WorksView from "../views/WorksView.vue";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView, meta: { publicLayout: true, publicOnly: true, title: "登录" } },
    { path: "/register", name: "register", component: RegisterView, meta: { publicLayout: true, publicOnly: true, title: "注册" } },
    { path: "/", name: "home", component: HomeView, meta: { requiresAuth: true, title: "工作台" } },
    { path: "/works", name: "works", component: WorksView, meta: { requiresAuth: true, title: "我的作品" } },
    { path: "/create/book/:id?", name: "book-create", component: BookCreateView, meta: { requiresAuth: true, title: "绘本创作" } },
    { path: "/create/video/:id?", name: "video-create", component: VideoCreateView, meta: { requiresAuth: true, title: "视频创作" } },
    { path: "/cards/:id?", name: "card-workshop", component: CardWorkshopView, meta: { requiresAuth: true, title: "卡牌工坊" } },
    { path: "/editor/:id", name: "editor", component: EditorView, meta: { requiresAuth: true, title: "绘本编辑器" } },
    { path: "/tools", name: "tools", component: ToolsView, meta: { requiresAuth: true, title: "AI 工具" } },
    { path: "/tools/:key", name: "tool", component: ToolView, meta: { requiresAuth: true, title: "AI 工具" } },
    { path: "/roles", name: "roles", component: RolesView, meta: { requiresAuth: true, title: "角色库" } },
    { path: "/learning", name: "learning", component: LearningView, meta: { requiresAuth: true, title: "学习空间" } },
    { path: "/assignments", name: "assignments", component: AssignmentsView, meta: { requiresAuth: true, title: "我的作业" } },
    { path: "/favorites", name: "favorites", component: FavoritesView, meta: { requiresAuth: true, title: "我的收藏" } },
    { path: "/assets", name: "assets", component: AssetsView, meta: { requiresAuth: true, title: "素材库" } },
    { path: "/audio", name: "audio", component: AudioView, meta: { requiresAuth: true, title: "我的音频" } },
    { path: "/jobs", name: "jobs", component: JobsView, meta: { requiresAuth: true, title: "任务中心" } },
    { path: "/billing", name: "billing", component: BillingView, meta: { requiresAuth: true, title: "积分与会员" } },
    { path: "/profile", name: "profile", component: ProfileView, meta: { requiresAuth: true, title: "个人中心" } },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
  scrollBehavior(to, from, saved) {
    if (saved) return saved;
    if (to.hash) return { el: to.hash, behavior: "smooth" };
    if (to.path !== from.path) return { top: 0 };
    return undefined;
  },
});

router.beforeEach(async (to) => {
  const session = useSessionStore();
  if (!session.signedIn && session.loading) {
    await session.hydrate();
  }
  if (to.meta.requiresAuth && !session.signedIn) {
    return { path: "/login", query: { redirect: to.fullPath } };
  }
  if (to.meta.publicOnly && session.signedIn) {
    return "/";
  }
  return true;
});

export default router;
