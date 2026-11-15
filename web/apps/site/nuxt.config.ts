export default defineNuxtConfig({
  compatibilityDate: "2026-11-08",
  devtools: { enabled: true },
  css: [
    "~/assets/css/main.css",
    "~/assets/css/home.css",
    "~/assets/css/pages.css",
    "~/assets/css/reader.css",
    "~/assets/css/public-refresh.css",
    "~/assets/css/reading-refresh.css",
    "~/assets/css/editorial-refresh.css",
    "~/assets/css/academy-refresh.css",
    "~/assets/css/information-refresh.css",
  ],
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
