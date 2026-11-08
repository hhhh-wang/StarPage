import { createRouter, createWebHistory } from "vue-router";

import AdminLayout from "../layouts/AdminLayout.vue";
import AiView from "../views/AiView.vue";
import BillingView from "../views/BillingView.vue";
import DashboardView from "../views/DashboardView.vue";
import LoginView from "../views/LoginView.vue";
import ReviewsView from "../views/ReviewsView.vue";
import SystemView from "../views/SystemView.vue";
import UsersView from "../views/UsersView.vue";

const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: "/login", name: "login", component: LoginView },
    {
      path: "/",
      component: AdminLayout,
      redirect: "/dashboard",
      children: [
        { path: "dashboard", name: "dashboard", component: DashboardView },
        { path: "users", name: "users", component: UsersView },
        { path: "reviews", name: "reviews", component: ReviewsView },
        { path: "billing", name: "billing", component: BillingView },
        { path: "ai", name: "ai", component: AiView },
        { path: "system", name: "system", component: SystemView },
      ],
    },
  ],
});

export default router;
