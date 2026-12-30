<script setup lang="ts">
defineProps<{ name: string; size?: number }>();
</script>

<template>
  <svg :width="size ?? 20" :height="size ?? 20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <template v-if="name === 'search'"><circle cx="10.5" cy="10.5" r="6.5"/><path d="m16 16 5 5"/></template>
    <template v-else-if="name === 'menu'"><path d="M4 6h16M4 12h16M4 18h16"/></template>
    <template v-else-if="name === 'bell'"><path d="M6 9a6 6 0 1 1 12 0c0 5 2 6 2 6H4s2-1 2-6"/><path d="M10 19a2 2 0 0 0 4 0"/></template>
    <template v-else-if="name === 'close'"><path d="m6 6 12 12M18 6 6 18"/></template>
    <template v-else-if="name === 'arrow-right'"><path d="M5 12h14M14 7l5 5-5 5"/></template>
    <template v-else-if="name === 'arrow-left'"><path d="M19 12H5M10 7l-5 5 5 5"/></template>
    <template v-else-if="name === 'chevron-left'"><path d="m15 18-6-6 6-6"/></template>
    <template v-else-if="name === 'chevron-right'"><path d="m9 18 6-6-6-6"/></template>
    <template v-else-if="name === 'heart'"><path d="M20.8 5.8a5.5 5.5 0 0 0-7.8 0L12 6.9l-1-1.1a5.5 5.5 0 0 0-7.8 7.8L12 22l8.8-8.4a5.5 5.5 0 0 0 0-7.8Z"/></template>
    <template v-else-if="name === 'book'">
      <path d="M12 6C9.5 4.2 5.5 4 2 5v14c3.5-1 7.5-.8 10 1 2.5-1.8 6.5-2 10-1V5c-3.5-1-7.5-.8-10 1Zm0 0v14" />
    </template>
    <template v-else-if="name === 'edit'">
      <path d="m15.5 5 3.5 3.5M4 20l4.5-1L21 6.5 17.5 3 5 15.5Zm8 0h9" />
    </template>
    <template v-else-if="name === 'phone'">
      <path d="M7 3H4a1 1 0 0 0-1 1c.5 9 8 16.5 17 17a1 1 0 0 0 1-1v-3l-4.8-2-1.8 1.8a14.7 14.7 0 0 1-7.2-7.2L9 7.8Z" />
    </template>
    <template v-else-if="name === 'bookmark'"><path d="M5 4a1 1 0 0 1 1-1h12a1 1 0 0 1 1 1v17l-7-4-7 4z"/></template>
    <template v-else-if="name === 'eye'"><path d="M2 12s3.5-6 10-6 10 6 10 6-3.5 6-10 6S2 12 2 12Z"/><circle cx="12" cy="12" r="2.5"/></template>
    <template v-else-if="name === 'play'"><path d="m9 6 9 6-9 6z"/></template>
    <template v-else-if="name === 'pause'"><path d="M8 5v14M16 5v14"/></template>
    <template v-else-if="name === 'share'"><circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.6 10.5 6.8-4M8.6 13.5l6.8 4"/></template>
    <template v-else-if="name === 'sparkles'"><path d="m12 3 1.3 4.2L17 9l-3.7 1.8L12 15l-1.3-4.2L7 9l3.7-1.8z"/><path d="m19 14 .8 2.2L22 17l-2.2.8L19 20l-.8-2.2L16 17l2.2-.8z"/></template>
    <template v-else-if="name === 'user'"><circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/></template>
    <template v-else-if="name === 'users'"><circle cx="9" cy="8" r="3.5"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 5.2a3.5 3.5 0 0 1 0 6.6M18 14.4a5.5 5.5 0 0 1 3.5 5.1"/></template>
    <template v-else-if="name === 'plus'"><path d="M12 5v14M5 12h14"/></template>
    <template v-else-if="name === 'download'"><path d="M12 3v12M7 10l5 5 5-5M4 20h16"/></template>
    <template v-else-if="name === 'clock'"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></template>
    <template v-else-if="name === 'calendar'"><rect x="3" y="5" width="18" height="16" rx="3"/><path d="M8 3v4M16 3v4M3 10h18"/></template>
    <template v-else-if="name === 'image'"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/></template>
    <template v-else-if="name === 'video'"><rect x="3" y="5" width="14" height="14" rx="3"/><path d="m17 10 4-2v8l-4-2"/></template>
    <template v-else-if="name === 'compass'"><circle cx="12" cy="12" r="9"/><path d="m16 8-2.5 5.5L8 16l2.5-5.5z"/></template>
    <template v-else-if="name === 'shield'"><path d="M12 3 4.5 6v5.5c0 4.7 3.2 8 7.5 9.5 4.3-1.5 7.5-4.8 7.5-9.5V6z"/><path d="m9 12 2 2 4-4"/></template>
    <template v-else-if="name === 'mail'"><rect x="3" y="5" width="18" height="14" rx="2"/><path d="m3 7 9 6 9-6"/></template>
    <template v-else-if="name === 'message'"><path d="M21 12a8 8 0 0 1-8 8H4l2.5-3A8 8 0 1 1 21 12Z"/></template>
    <template v-else-if="name === 'external'"><path d="M14 3h7v7M10 14 21 3"/><path d="M21 14v5a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5"/></template>
    <template v-else-if="name === 'grid'"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></template>
    <template v-else-if="name === 'check'"><path d="m5 12 4 4L19 6"/></template>
    <template v-else-if="name === 'music'"><path d="M9 18V5l10-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="16" cy="16" r="3"/></template>
    <template v-else-if="name === 'mic'"><rect x="9" y="3" width="6" height="12" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3M9 21h6"/></template>
    <template v-else-if="name === 'maximize'"><path d="M8 3H3v5M16 3h5v5M8 21H3v-5M16 21h5v-5"/></template>
    <template v-else-if="name === 'send'"><path d="m22 2-7 20-4-9-9-4zM22 2 11 13"/></template>
    <template v-else-if="name === 'graduation'"><path d="m2 9 10-5 10 5-10 5z"/><path d="M6 11v5c3 2 9 2 12 0v-5M22 9v6"/></template>
    <template v-else-if="name === 'flag'"><path d="M5 21V4M5 4c5-3 9 3 14 0v9c-5 3-9-3-14 0"/></template>
    <template v-else-if="name === 'star'"><path d="m12 3 2.7 5.5 6.1.9-4.4 4.3 1 6.1L12 16.9l-5.4 2.9 1-6.1-4.4-4.3 6.1-.9z"/></template>
    <template v-else><circle cx="12" cy="12" r="9"/></template>
  </svg>
</template>
