<script setup lang="ts">
import { storeToRefs } from "pinia";

import { useOrgToast } from "../stores/toast";

const toast = useOrgToast();
const { items } = storeToRefs(toast);
</script>

<template>
  <Teleport to="body">
    <div class="org-toasts"><TransitionGroup name="org-toast"><button v-for="item in items" :key="item.id" :class="item.kind" @click="toast.items = toast.items.filter((toastItem) => toastItem.id !== item.id)">{{ item.message }}</button></TransitionGroup></div>
  </Teleport>
</template>
