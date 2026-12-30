import { createRouter, createWebHistory } from "vue-router";

import OrgLayout from "../layouts/OrgLayout.vue";
import { useOrgSession } from "../stores/session";
import {orgAllowed,orgLanding,orgRedirect} from '../lib/navigation';
const CoursesView=()=>import('../views/CoursesView.vue');
const DashboardView=()=>import('../views/DashboardView.vue');
const LoginView=()=>import('../views/LoginView.vue');
const MembersView=()=>import('../views/MembersView.vue');
const QuotaView=()=>import('../views/QuotaView.vue');
const SettingsView=()=>import('../views/SettingsView.vue');
const WorksView=()=>import('../views/WorksView.vue');

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView, meta: { title: "机构登录", publicLayout: true } },
    {path:'/session',name:'session',component:()=>import('../views/SessionView.vue'),meta:{title:'恢复机构登录',publicLayout:true}},
    {
      path: "/",
      component: OrgLayout,
      redirect: "/dashboard",
      children: [
        {path:'access',name:'access',component:()=>import('../views/AccessView.vue'),meta:{title:'机构访问权限'}},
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

router.beforeEach(async (to, from) => {
  const session = useOrgSession();
  // 页面离开守卫放行且导航仍有效时，才能撤销发起退出的会话。
  const logoutGeneration = from.meta.orgLogoutGeneration;
  if (to.fullPath === '/login' && session.signedIn && typeof logoutGeneration === 'number') {
    if (session.generation !== logoutGeneration) return false;
    return session.logout();
  }
  if (!session.signedIn && session.loading) await session.hydrate();
  if (to.meta.publicLayout) {
    if (session.signedIn && ['/login','/session'].includes(to.path)) return orgRedirect(to.query.redirect,permission=>session.can(permission));
    return true;
  }
  if(session.loadError)return {path:'/session',query:{redirect:to.fullPath}};
  if (!session.signedIn) return { path: "/login", query: { redirect: to.fullPath } };
  if(to.path!=='/access'&&to.path!=='/'&&!orgAllowed(to.path,permission=>session.can(permission)))return orgLanding(permission=>session.can(permission));
  return true;
});

export default router;
