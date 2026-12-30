<script setup lang="ts">
import SiteToast from "~/components/SiteToast.vue";
</script>

<template>
  <div class="blank-layout"><slot /><SiteToast /></div>
</template>

<style scoped>
.blank-layout {
  min-height: 100vh;
  background: var(--public-paper);
}
</style>
