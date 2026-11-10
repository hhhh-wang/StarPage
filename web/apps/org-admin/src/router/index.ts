import { createRouter, createWebHistory } from "vue-router";

import OrgLayout from "../layouts/OrgLayout.vue";
import { useOrgSession } from "../stores/session";
import CoursesView from "../views/CoursesView.vue";
import DashboardView from "../views/DashboardView.vue";
import LoginView from "../views/LoginView.vue";
import MembersView from "../views/MembersView.vue";
import QuotaView from "../views/QuotaView.vue";
import SettingsView from "../views/SettingsView.vue";
import WorksView from "../views/WorksView.vue";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView, meta: { title: "机构登录", publicLayout: true } },
    {
      path: "/",
      component: OrgLayout,
      redirect: "/dashboard",
      children: [
        { path: "dashboard", name: "dashboard", component: DashboardView, meta: { title: "机构概览" } },
        { path: "members", name: "members", component: MembersView, meta: { title: "教师与学生" } },
        { path: "courses", name: "courses", component: CoursesView, meta: { title: "课程与班级" } },
        { path: "works", name: "works", component: WorksView, meta: { title: "校内作品" } },
        { path: "quota", name: "quota", component: QuotaView, meta: { title: "积分与配额" } },
        { path: "settings", name: "settings", component: SettingsView, meta: { title: "设置与审计" } },
      ],
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});

router.beforeEach(async (to) => {
  const session = useOrgSession();
  if (!session.signedIn && session.loading) await session.hydrate();
  if (to.meta.publicLayout) {
    if (session.signedIn && to.path === "/login") return "/";
    return true;
  }
  if (!session.signedIn) return { path: "/login", query: { redirect: to.fullPath } };
  return true;
});

export default router;
