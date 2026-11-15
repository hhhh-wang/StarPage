<script setup lang="ts">
import { onBeforeUnmount, onMounted } from "vue";
import { useRoute, useRouter } from "vue-router";

import OrgToasts from "./components/OrgToasts.vue";
import { useOrgSession } from "./stores/session";

const route = useRoute();
const router = useRouter();
const session = useOrgSession();

function unauthorized() {
  session.clear();
  if (route.path !== "/login") void router.push({ path: "/login", query: { redirect: route.fullPath } });
}

onMounted(async () => {
  window.addEventListener("starpage:org-unauthorized", unauthorized);
  if (!session.signedIn&&session.loading) await session.hydrate();
});
onBeforeUnmount(() => window.removeEventListener("starpage:org-unauthorized", unauthorized));
</script>

<template><RouterView /><OrgToasts /></template>
