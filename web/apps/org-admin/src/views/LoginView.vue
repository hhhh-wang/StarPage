<script setup lang="ts">
import {onBeforeUnmount,ref} from 'vue';
import {useRoute,useRouter} from 'vue-router';
import {formatApiError} from '@starpage/api-client';
import OrgIcon from '../components/OrgIcon.vue';
import {SITE_BASE_URL} from '../lib/api';
import {orgRedirect} from '../lib/navigation';
import {useOrgSession} from '../stores/session';
const route=useRoute(),router=useRouter(),session=useOrgSession();
const organizationCode=ref(''),username=ref(''),password=ref(''),loading=ref(false),error=ref(''),showPassword=ref(false);
let disposed=false;
async function submit(){
  if(loading.value)return;error.value='';
  if(!/^[a-zA-Z0-9_-]{2,20}$/.test(organizationCode.value.trim())){error.value='学校编码需为 2–20 位字母、数字、下划线或短横线。';return;}
  if(!username.value.trim()||username.value.trim().length>32||!password.value||Array.from(password.value).length>128){error.value='请填写有效的账号和密码。';return;}
  const code=organizationCode.value.trim(),name=username.value.trim(),secret=password.value;loading.value=true;
  try{const restored=await session.login(code,name,secret);if(disposed)return;password.value='';if(restored)await router.replace(orgRedirect(route.query.redirect,permission=>session.can(permission)));else if(session.loadError)await router.replace({path:'/session',query:{redirect:route.query.redirect}});else error.value='登录未完成，请重新验证。';}
  catch(failure){if(!disposed)error.value=formatApiError(failure);}finally{loading.value=false;}
}
function educationURL(){try{const url=new URL('/edu',SITE_BASE_URL);return ['http:','https:'].includes(url.protocol)&&!url.username&&!url.password?url.href:'';}catch{return '';}}
onBeforeUnmount(()=>{disposed=true;password.value='';});
</script>
<template><main class="org-login-page org-entry-login"><section class="org-login-art"><div class="org-login-brand"><span class="org-mark large"><i>星</i></span><div><strong>星页教育</strong><small>SCHOOL WORKSPACE</small></div></div><div class="org-entry-intro"><p class="org-eyebrow">课堂里的创作空间</p><h2>让观察、表达与学习<br />走进同一个课堂</h2><p>管理班级课程、学生作业、校内作品和创作配额，按机构与任课范围协作。</p><ol><li><span>01</span><div><strong>课程与班级</strong><p>编排课程、分配课时和创建作业。</p></div></li><li><span>02</span><div><strong>学生与作品</strong><p>查看创作成果和已记录的学习进度。</p></div></li><li><span>03</span><div><strong>账号与配额</strong><p>按当前机构角色开放管理操作。</p></div></li></ol></div><p class="org-login-foot">机构管理员与任课教师专用入口</p></section><section class="org-login-panel"><form class="org-login-form" @submit.prevent="submit"><p class="org-eyebrow">SCHOOL SIGN-IN</p><h1>进入机构空间</h1><p class="org-login-subtitle">管理员使用机构账号，任课教师使用学校编码与教师手机号登录。</p><fieldset class="org-login-fields" :disabled="loading"><label class="org-field"><span>学校编码</span><input v-model="organizationCode" maxlength="20" autocomplete="organization" placeholder="请输入学校提供的编码" /></label><label class="org-field"><span>管理员账号 / 教师手机号</span><input v-model="username" maxlength="32" autocomplete="username" placeholder="请输入机构账号或教师手机号" /></label><label class="org-field"><span>密码</span><div class="org-password"><input v-model="password" :type="showPassword?'text':'password'" maxlength="128" autocomplete="current-password" placeholder="请输入密码" /><button type="button" :aria-label="showPassword?'隐藏密码':'显示密码'" :aria-pressed="showPassword" @click="showPassword=!showPassword"><OrgIcon name="eye" :size="20" /></button></div></label></fieldset><p v-if="error" class="org-form-error" role="alert">{{ error }}</p><button class="org-login-submit" :disabled="loading" type="submit">{{ loading?'正在验证机构…':'进入学校工作台' }}<OrgIcon v-if="!loading" name="chevron-right" :size="20" /></button><p class="org-login-legal">学校编码和账号由机构管理员分配。学生使用创作端账号进入学习空间。</p><a v-if="educationURL()" class="org-entry-back" :href="educationURL()" target="_blank" rel="noopener">查看教育公开页</a></form></section></main></template>
