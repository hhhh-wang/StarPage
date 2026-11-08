export default defineNuxtConfig({
  compatibilityDate: "2026-11-08",
  devtools: { enabled: true },
  css: ["~/assets/css/main.css"],
  runtimeConfig: {
    apiBase: "http://localhost:8080",
  },
  app: {
    head: {
      htmlAttrs: { lang: "zh-CN" },
      title: "星页 StarPage",
      meta: [
        {
          name: "description",
          content: "AI 绘本创作、阅读社区与 AIGC 教育平台。",
        },
      ],
    },
  },
});
