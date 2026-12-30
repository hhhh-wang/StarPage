export default defineNuxtConfig({
  compatibilityDate: "2026-11-08",
  devtools: { enabled: true },
  css: ["~/assets/css/main.css", "~/assets/css/public-refresh.css"],
  hooks: {
    "build:manifest"(manifest) {
      // 图片由实际出现的组件和媒体查询按需加载，避免预取未展示的空态插画。
      for (const chunk of Object.values(manifest)) {
        if (chunk.file.endsWith(".webp")) chunk.prefetch = false;
      }
    },
  },
  runtimeConfig: {
    public: {
      apiBase: process.env.NUXT_PUBLIC_API_BASE || "http://localhost:8080",
      siteBase: process.env.NUXT_PUBLIC_SITE_BASE || "http://localhost:3000",
      studioBase: process.env.NUXT_PUBLIC_STUDIO_BASE || "http://localhost:5180",
    },
  },
  app: {
    head: {
      htmlAttrs: { lang: "zh-CN" },
      title: "星页 StarPage",
      meta: [
        {
          name: "description",
          content: "AI 故事创作、阅读社区与 AIGC 教育平台。",
        },
      ],
    },
  },
});
