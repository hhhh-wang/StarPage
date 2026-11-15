<script setup lang="ts">
import {ref} from 'vue';
import {useRoute,useRouter} from 'vue-router';
import {useOrgSession} from '../stores/session';
import {orgRedirect} from '../lib/navigation';
const session=useOrgSession(),route=useRoute(),router=useRouter(),retrying=ref(false);
async function retry(){if(retrying.value)return;retrying.value=true;try{if(await session.hydrate())await router.replace(orgRedirect(route.query.redirect,permission=>session.can(permission)));else if(!session.loadError)await router.replace({path:'/login',query:{redirect:route.query.redirect}});}finally{retrying.value=false;}}
function signIn(){session.clear();void router.replace('/login');}
</script>
<template><main class="org-session-page"><section class="org-session-card"><p class="org-eyebrow">SCHOOL SESSION</p><h1>机构登录暂未恢复</h1><p role="alert">{{ session.loadError||'请重新读取当前机构资料。' }}</p><p>资料读取成功前不开放机构权限。暂时故障时可重试当前登录。</p><div><button class="org-primary" :disabled="retrying" @click="retry">{{ retrying?'恢复中…':'重试机构资料' }}</button><button class="org-secondary" :disabled="retrying" @click="signIn">重新登录</button></div></section></main></template>
