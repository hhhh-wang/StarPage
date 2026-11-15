import { createRouter, createWebHistory } from "vue-router";

import { useSessionStore } from "../stores/session";
const AssetsView = () => import("../views/AssetsView.vue");
const AudioView = () => import("../views/AudioView.vue");
const AssignmentsView = () => import("../views/AssignmentsView.vue");
const FavoritesView = () => import("../views/FavoritesView.vue");
const BillingView = () => import("../views/BillingView.vue");
const BookCreateView = () => import("../views/BookCreateView.vue");
const CardWorkshopView = () => import("../views/CardWorkshopView.vue");
const EditorView = () => import("../views/EditorView.vue");
const HomeView = () => import("../views/HomeView.vue");
const JobsView = () => import("../views/JobsView.vue");
const LearningView = () => import("../views/LearningView.vue");
const LoginView = () => import("../views/LoginView.vue");
const ProfileView = () => import("../views/ProfileView.vue");
const RegisterView = () => import("../views/RegisterView.vue");
const RolesView = () => import("../views/RolesView.vue");
const ToolView = () => import("../views/ToolView.vue");
const ToolsView = () => import("../views/ToolsView.vue");
const VideoCreateView = () => import("../views/VideoCreateView.vue");
const WorksView = () => import("../views/WorksView.vue");

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView, meta: { publicLayout: true, publicOnly: true, title: "登录" } },
    { path: "/register", name: "register", component: RegisterView, meta: { publicLayout: true, publicOnly: true, title: "注册" } },
    { path: "/", name: "home", component: HomeView, meta: { requiresAuth: true, title: "工作台" } },
    { path: "/works", name: "works", component: WorksView, meta: { requiresAuth: true, title: "我的作品" } },
    { path: "/create/book/:id?", name: "book-create", component: BookCreateView, meta: { requiresAuth: true, title: "星页创作" } },
    { path: "/create/video/:id?", name: "video-create", component: VideoCreateView, meta: { requiresAuth: true, title: "视频创作" } },
    { path: "/cards/:id?", name: "card-workshop", component: CardWorkshopView, meta: { requiresAuth: true, title: "卡牌工坊" } },
    { path: "/editor/:id", name: "editor", component: EditorView, meta: { requiresAuth: true, title: "星页编辑器" } },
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
