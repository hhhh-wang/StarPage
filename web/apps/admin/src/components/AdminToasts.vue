<script setup lang="ts">
import { storeToRefs } from "pinia";

import { useToast } from "../stores/toast";

const store = useToast();
const { items } = storeToRefs(store);
</script>

<template>
  <Teleport to="body">
    <div class="admin-toasts">
      <TransitionGroup name="admin-toast">
        <div v-for="item in items" :key="item.id" class="admin-toast" :class="item.kind" @click="store.items = store.items.filter((toast) => toast.id !== item.id)">{{ item.message }}</div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>
