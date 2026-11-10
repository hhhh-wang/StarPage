<script setup lang="ts">
const toast = useSiteToast();
</script>

<template>
  <Teleport to="body">
    <div class="site-toast-host">
      <TransitionGroup name="site-toast">
        <button v-for="item in toast.items.value" :key="item.id" class="site-toast" :class="item.kind" @click="toast.items.value = toast.items.value.filter((toastItem) => toastItem.id !== item.id)">
          {{ item.message }}
        </button>
      </TransitionGroup>
    </div>
  </Teleport>
</template>
