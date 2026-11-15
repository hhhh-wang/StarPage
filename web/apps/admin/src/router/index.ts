import { createRouter, createWebHistory } from "vue-router";

import AdminLayout from "../layouts/AdminLayout.vue";
import { useAdminSession } from "../stores/session";
import { adminLanding, adminRedirect } from '../lib/navigation';
const AiView = () => import('../views/AiView.vue');
const AdminsView = () => import('../views/AdminsView.vue');
const BillingView = () => import('../views/BillingView.vue');
const CmsView = () => import('../views/CmsView.vue');
const CoursesView = () => import('../views/CoursesView.vue');
const DashboardView = () => import('../views/DashboardView.vue');
const JobsView = () => import('../views/JobsView.vue');
const LoginView = () => import('../views/LoginView.vue');
const ReviewsView = () => import('../views/ReviewsView.vue');
const SystemView = () => import('../views/SystemView.vue');
const UsersView = () => import('../views/UsersView.vue');
const WorksView = () => import('../views/WorksView.vue');

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView, meta: { title: "管理员登录", publicLayout: true } },
    {
      path: "/",
      component: AdminLayout,
      redirect: "/dashboard",
      children: [
        { path: 'access', name: 'access', component: () => import('../views/AccessView.vue'), meta: { title: '访问权限' } },
        { path: 'security', name: 'security', component: () => import('../views/SecurityView.vue'), meta: { title: '本人账号安全' } },
        { path: "dashboard", name: "dashboard", component: DashboardView, meta: { title: "运营概览", permission: "dashboard.view" } },
        { path: "users", name: "users", component: UsersView, meta: { title: "用户管理", permission: "users.read" } },
        { path: "admins", name: "admins", component: AdminsView, meta: { title: "管理员账号", permission: "admins.read" } },
        { path: "works", name: "works", component: WorksView, meta: { title: "作品管理", permission: "works.read" } },
        { path: "reviews", name: "reviews", component: ReviewsView, meta: { title: "审核与举报", permission: "reviews.read" } },
        { path: "billing", name: "billing", component: BillingView, meta: { title: "计费与订单", permission: "billing.read" } },
        { path: "ai", name: "ai", component: AiView, meta: { title: "AI 与模型", permission: "ai.read" } },
        { path: "jobs", name: "jobs", component: JobsView, meta: { title: "生成任务", permission: "jobs.read" } },
        { path: "cms", name: "cms", component: CmsView, meta: { title: "内容运营", permission: "cms.read" } },
        { path: "courses", name: "courses", component: CoursesView, meta: { title: "课程管理", permission: "courses.read" } },
        { path: "system", name: "system", component: SystemView, meta: { title: "系统与审计", permission: "audit.read" } },
      ],
    },
    { path: "/:pathMatch(.*)*", redirect: "/" },
  ],
});

router.beforeEach(async (to) => {
  const session = useAdminSession();
  if (!session.signedIn && session.loading) await session.hydrate();
  if (to.meta.publicLayout) {
    if (session.signedIn && to.path === "/login") return adminRedirect(to.query.redirect, permission => session.can(permission));
    return true;
  }
  if (!session.signedIn) return { path: "/login", query: { redirect: to.fullPath } };
  const permission = String(to.meta.permission || "");
  if (permission && !session.can(permission)) {
    const fallback = adminLanding(permission => session.can(permission));
    return fallback;
  }
  return true;
});

export default router;
