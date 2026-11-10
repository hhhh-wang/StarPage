<script setup lang="ts">
import { storeToRefs } from "pinia";

import AppIcon from "./AppIcon.vue";
import { useToastStore } from "../stores/toast";

const toast = useToastStore();
const { items } = storeToRefs(toast);
</script>

<template>
  <Teleport to="body">
    <div class="toast-host" aria-live="polite">
      <TransitionGroup name="toast">
        <button
          v-for="item in items"
          :key="item.id"
          class="toast-item"
          :class="`is-${item.kind}`"
          @click="toast.remove(item.id)"
        >
          <AppIcon :name="item.kind === 'success' ? 'check' : item.kind === 'error' ? 'close' : 'sparkles'" :size="17" />
          <span>{{ item.message }}</span>
        </button>
      </TransitionGroup>
    </div>
  </Teleport>
</template>
