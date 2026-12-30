import { createApp } from "vue";
import { createPinia } from "pinia";
import { installAppHead } from "@starpage/ui/app-head";
import { createMediaPlugin } from "@starpage/ui/media";
import { api } from "./lib/api";

import App from "./App.vue";
import router from "./router";
import "./styles/main.css";
import "./styles/console.css";

installAppHead(router);
createApp(App).use(createMediaPlugin(api)).use(createPinia()).use(router).mount("#app");
