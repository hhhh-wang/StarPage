import { createMediaPlugin } from "@starpage/ui/media";

export default defineNuxtPlugin(nuxt => {
  const api = useSiteApi();
  const config = useRuntimeConfig();
  nuxt.vueApp.use(createMediaPlugin(api.client, String(config.public.siteBase)));
});
