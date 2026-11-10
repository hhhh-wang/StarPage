<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue";
import { useRoute, useRouter } from "vue-router";

import AdminToasts from "./components/AdminToasts.vue";
import { useAdminSession } from "./stores/session";

const route = useRoute();
const router = useRouter();
const session = useAdminSession();

function unauthorized() {
  session.clear();
  if (route.path !== "/login") {
    void router.push({ path: "/login", query: { redirect: route.fullPath } });
  }
}

onMounted(async () => {
  window.addEventListener("starpage:admin-unauthorized", unauthorized);
  if (!session.signedIn) await session.hydrate();
});
onBeforeUnmount(() => window.removeEventListener("starpage:admin-unauthorized", unauthorized));
</script>

<template>
  <RouterView />
  <AdminToasts />
</template>
