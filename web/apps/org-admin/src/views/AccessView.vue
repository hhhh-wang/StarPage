<script setup lang="ts">
import {useOrgSession} from '../stores/session';
const session=useOrgSession();
</script>
<template><section class="org-entry-message"><p class="org-eyebrow">ACCOUNT ACCESS</p><h2>当前账号没有可访问的机构页面</h2><p>{{ session.displayName }} 的权限以服务器返回为准，请联系本机构管理员调整。</p></section></template>
