<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,reactive,ref,watch} from 'vue';
import {onBeforeRouteLeave} from 'vue-router';
import {ApiError,formatApiError} from '@starpage/api-client';
import AdminModal from '../components/AdminModal.vue';
import {api,SITE_BASE_URL} from '../lib/api';
import {downloadFile} from '../lib/download';
import {useAdminSession} from '../stores/session';
import type {AdminCourse,AdminCourseRow,AdminCourseSchool,AdminLearningAnalytics} from '../types';
import './courses/catalog.css';

type Lesson=NonNullable<AdminCourse['lessons']>[number];
const session=useAdminSession();
const courses=ref<AdminCourseRow[]>([]),schools=ref<AdminCourseSchool[]>([]),learning=ref<AdminLearningAnalytics|null>(null);
const loading=ref(false),loaded=ref(false),error=ref(''),schoolLoading=ref(false),schoolError=ref(''),learningLoading=ref(false),learningError=ref('');
const query=ref(''),search=ref(''),status=ref('all'),school=ref(''),page=ref(1),message=ref('');
const courseOpen=ref(false),editing=ref<AdminCourse|null>(null),original=ref(''),discardOpen=ref(false),confirmed=ref(false);
const saving=ref(false),checking=ref(false),needsCheck=ref(false),checked=ref(false),actionError=ref(''),inspection=ref<AdminCourseRow|null>(null);
const actionOpen=ref(false),action=ref<'published'|'archived'|'delete'>('published'),target=ref<AdminCourse|null>(null),actionConfirmed=ref(false),titleConfirmation=ref('');
const previewOpen=ref(false),preview=ref<AdminCourseRow|null>(null),previewIndex=ref(0),mediaError=ref('');
const exporting=ref(false),exportError=ref('');
const form=reactive({schoolId:'',title:'',summary:'',coverUrl:'',grade:'',category:'',level:'',status:'draft',featured:false,teacherName:'',teacherTitle:'',lessons:[] as Lesson[]});
let disposed=false,listVersion=0,schoolVersion=0,learningVersion=0;
const pages=computed(()=>Math.max(1,Math.ceil(courses.value.length/20)));
const visible=computed(()=>courses.value.slice((page.value-1)*20,page.value*20));
const dirty=computed(()=>JSON.stringify(form)!==original.value);
const totalMinutes=computed(()=>form.lessons.reduce((sum,lesson)=>sum+(Number(lesson.durationMinutes)||0),0));
const previewLesson=computed(()=>preview.value?.course.lessons?.[previewIndex.value]);
const stats=computed(()=>({total:courses.value.length,public:courses.value.filter(row=>!row.course.schoolId&&row.course.status==='published').length,school:courses.value.filter(row=>!!row.course.schoolId&&row.course.status==='published').length}));
function label(value:string){return ({draft:'草稿',published:'已上架',archived:'已归档'} as Record<string,string>)[value]||value;}
function date(value?:string){return value&&!value.startsWith('0001-')&&Number.isFinite(Date.parse(value))?new Date(value).toLocaleString('zh-CN'):'—';}
function sourceName(row:AdminCourseRow){return row.course.schoolId?row.schoolName||`机构 ${row.course.schoolId}`:'公共课程';}
function mediaURL(value:string){if(!value.trim())return true;try{const u=new URL(value,'https://starpage.invalid');return !/[\\\r\n\t]/.test(value)&&!value.startsWith('//')&&['http:','https:'].includes(u.protocol)&&!u.username&&!u.password&&(value.startsWith('/')||/^https?:\/\//.test(value));}catch{return false;}}
async function load(){
  const version=++listVersion;loading.value=true;error.value='';
  try{const data=await api.get<AdminCourseRow[]>('/api/admin/v1/courses',{q:search.value,status:status.value,schoolId:school.value});if(disposed||version!==listVersion)return;courses.value=data;loaded.value=true;page.value=Math.min(page.value,pages.value);}
  catch(failure){if(!disposed&&version===listVersion)error.value=formatApiError(failure);}
  finally{if(version===listVersion)loading.value=false;}
}
async function loadSchools(){
  const version=++schoolVersion;schoolLoading.value=true;schoolError.value='';
  try{const data=await api.get<AdminCourseSchool[]>('/api/admin/v1/course-schools');if(!disposed&&version===schoolVersion)schools.value=data;}
  catch(failure){if(!disposed&&version===schoolVersion)schoolError.value=formatApiError(failure);}
  finally{if(version===schoolVersion)schoolLoading.value=false;}
}
async function loadLearning(){
  const version=++learningVersion;learningLoading.value=true;learningError.value='';
  try{const data=await api.get<AdminLearningAnalytics>('/api/admin/v1/learning-analytics');if(!disposed&&version===learningVersion)learning.value=data;}
  catch(failure){if(!disposed&&version===learningVersion)learningError.value=formatApiError(failure);}
  finally{if(version===learningVersion)learningLoading.value=false;}
}
function searchCourses(){search.value=query.value.trim();page.value=1;void load();}
function emptyLesson():Lesson{return {id:'',title:'',summary:'',content:'',durationMinutes:40,videoUrl:'',sort:form.lessons.length+1};}
function openCourse(row?:AdminCourseRow){
  if(saving.value||checking.value||!session.can('courses.write'))return;
  if(needsCheck.value){actionOpen.value=true;return;}
  editing.value=row?{...row.course,lessons:row.course.lessons?.map(lesson=>({...lesson}))}:null;
  const value=row?.course;
  Object.assign(form,{schoolId:value?.schoolId||'',title:value?.title||'',summary:value?.summary||'',coverUrl:value?.coverUrl||'',grade:value?.grade||'',category:value?.category||'',level:value?.level||'',status:value?.status||'draft',featured:value?.featured??false,teacherName:value?.teacherName||'',teacherTitle:value?.teacherTitle||'',lessons:value?(value.lessons||[]).map(lesson=>({...lesson})):[]});
  if(!value)form.lessons.push(emptyLesson());
  original.value=JSON.stringify(form);confirmed.value=false;actionError.value='';courseOpen.value=true;
}
function addLesson(){if(!saving.value&&form.lessons.length<100)form.lessons.push(emptyLesson());}
function moveLesson(index:number,offset:number){if(saving.value||index+offset<0||index+offset>=form.lessons.length)return;const [lesson]=form.lessons.splice(index,1);form.lessons.splice(index+offset,0,lesson);form.lessons.forEach((value,i)=>value.sort=i+1);}
function removeLesson(index:number){if(saving.value)return;form.lessons.splice(index,1);form.lessons.forEach((value,i)=>value.sort=i+1);}
function closeEditor(){if(saving.value||checking.value)return;if(dirty.value&&!needsCheck.value){discardOpen.value=true;return;}courseOpen.value=false;}
function discard(){discardOpen.value=false;courseOpen.value=false;original.value=JSON.stringify(form);}
function validate(){
  if(!form.title.trim()||[...form.title.trim()].length>80)return '课程标题需为 1–80 个字符。';
  if(schoolLoading.value||schoolError.value)return '请先成功读取机构来源后保存。';
  if(!mediaURL(form.coverUrl))return '封面地址格式无效。';
  if(form.status==='published'&&!form.lessons.length)return '上架课程至少需要一个完整课时。';
  for(const [index,lesson]of form.lessons.entries()){
    if(!lesson.title.trim())return `第 ${index+1} 课时标题尚未填写，保存不会自动删除该课时。`;
    if(!Number.isInteger(lesson.durationMinutes)||lesson.durationMinutes<0||lesson.durationMinutes>1440)return `第 ${index+1} 课时时长需为 0–1440 分钟整数。`;
    if(!mediaURL(lesson.videoUrl||''))return `第 ${index+1} 课时视频地址格式无效。`;
    if(form.status==='published'&&!lesson.content.trim()&&!lesson.videoUrl?.trim())return `第 ${index+1} 课时需提供教学正文或视频。`;
  }
  if(!confirmed.value)return '请确认课程来源、发布状态和课时变更。';
  return '';
}
async function saveCourse(){
  if(saving.value||checking.value||needsCheck.value||!session.can('courses.write'))return;
  actionError.value=validate();if(actionError.value)return;
  const current=editing.value,body={...form,lessons:form.lessons.map((lesson,index)=>({...lesson,sort:index+1})),...(current?{expectedUpdatedAt:current.updatedAt||'0001-01-01T00:00:00Z'}:{})};
  saving.value=true;listVersion++;loading.value=false;
  try{const saved=current?await api.patch<AdminCourse>(`/api/admin/v1/courses/${encodeURIComponent(current.id)}`,body):await api.post<AdminCourse>('/api/admin/v1/courses',body);if(disposed)return;original.value=JSON.stringify(form);courseOpen.value=false;message.value=`课程《${saved.title}》已保存，${label(saved.status)}。`;}
  catch(failure){if(disposed)return;needsCheck.value=!(failure instanceof ApiError)||failure.commitUnconfirmed||failure.status>=500||failure.status===409;actionError.value=needsCheck.value?'保存结果未确认或课程已变化，请查询最新课程核对，不要直接重建或覆盖。':formatApiError(failure);if(needsCheck.value){target.value=current?{...current}:{id:'',title:form.title} as AdminCourse;checked.value=false;inspection.value=null;actionOpen.value=true;}}
  finally{saving.value=false;}
  if(!disposed&&!needsCheck.value&&!actionError.value){await load();void loadLearning();}
}
function openAction(kind:'published'|'archived'|'delete',course:AdminCourse){
  if(saving.value||checking.value||!session.can('courses.write'))return;if(needsCheck.value){actionOpen.value=true;return;}
  target.value={...course};action.value=kind;actionError.value='';actionConfirmed.value=false;titleConfirmation.value='';actionOpen.value=true;
}
async function executeAction(){
  const current=target.value;if(saving.value||checking.value||needsCheck.value||!current||!session.can('courses.write'))return;
  if(!actionConfirmed.value||action.value==='delete'&&titleConfirmation.value!==current.title){actionError.value='请确认操作；删除需输入完整课程标题。';return;}
  saving.value=true;actionError.value='';
  try{const path=`/api/admin/v1/courses/${encodeURIComponent(current.id)}`;if(action.value==='delete')await api.delete(path);else await api.patch(path+'/status',{status:action.value,expectedUpdatedAt:current.updatedAt||'0001-01-01T00:00:00Z'});if(disposed)return;actionOpen.value=false;message.value=action.value==='delete'?'课程已删除。':`课程已${action.value==='published'?'上架':'归档'}。`;}
  catch(failure){if(disposed)return;needsCheck.value=!(failure instanceof ApiError)||failure.commitUnconfirmed||failure.status>=500||failure.status===409;checked.value=false;inspection.value=null;actionError.value=needsCheck.value?'结果未确认或记录状态发生变化，请先查询核对。':formatApiError(failure);}
  finally{saving.value=false;}
  if(!disposed&&!needsCheck.value&&!actionError.value){await load();void loadLearning();}
}
async function inspect(){
  if(saving.value||checking.value)return;checking.value=true;checked.value=false;actionError.value='';
  try{const values=await api.get<AdminCourseRow[]>('/api/admin/v1/courses',{q:target.value?.id||target.value?.title,status:'all'});if(disposed)return;inspection.value=values.find(row=>target.value?.id?row.course.id===target.value.id:row.course.title===target.value?.title)||null;checked.value=true;}
  catch(failure){if(!disposed)actionError.value=`查询失败：${formatApiError(failure)}`;}
  finally{checking.value=false;}
}
function accept(){if(!checked.value||checking.value)return;needsCheck.value=false;actionOpen.value=false;courseOpen.value=false;original.value=JSON.stringify(form);message.value='已完成查询。需要继续编辑时，请从最新列表重新打开课程。';void load();}
function openPreview(row:AdminCourseRow){preview.value={...row,course:{...row.course,lessons:row.course.lessons?.map(lesson=>({...lesson}))}};previewIndex.value=0;mediaError.value='';previewOpen.value=true;}
async function exportLearning(){if(exporting.value||!session.can('courses.export'))return;exporting.value=true;exportError.value='';try{await downloadFile('/api/admin/v1/learning-analytics/export','starpage-learning-analytics.csv');message.value='学情汇总已导出。导出时重新计算，数据时点可能晚于页面。';}catch(failure){if(!disposed)exportError.value=formatApiError(failure);}finally{exporting.value=false;}}
watch([status,school],()=>{page.value=1;void load();});watch(()=>JSON.stringify(form),()=>confirmed.value=false,{flush:'sync'});watch(previewIndex,()=>mediaError.value='');watch(previewOpen,open=>{if(!open)preview.value=null;});
onMounted(()=>{void load();void loadSchools();void loadLearning();});
onBeforeRouteLeave(()=>session.signedIn===false||!saving.value&&!checking.value&&!needsCheck.value&&!(courseOpen.value&&dirty.value));
onBeforeUnmount(()=>{disposed=true;listVersion++;schoolVersion++;learningVersion++;});
</script>

<template><div class="course-console">
  <header class="admin-page-head"><div><p class="admin-eyebrow">EDUCATION CATALOG</p><h2>课程管理</h2><p>维护课程来源、课时内容、教学资源与上架状态。</p></div><div class="admin-head-actions"><button class="admin-secondary" :disabled="loading||saving" @click="load">刷新课程</button><button v-if="session.can('courses.write')" class="admin-primary" :disabled="saving||checking" @click="openCourse()">新建课程</button></div></header>
  <div class="course-metrics"><article><span>当前筛选课程</span><strong>{{ loaded?stats.total:'—' }}</strong></article><article><span>公共课程已上架</span><strong>{{ loaded?stats.public:'—' }}</strong><small>可从公开教育页访问</small></article><article><span>机构课程已上架</span><strong>{{ loaded?stats.school:'—' }}</strong><small>仍需校内班级与学生权限</small></article></div>
  <form class="console-filters" @submit.prevent="searchCourses"><label>搜索课程<input v-model="query" type="search" placeholder="标题、教师、分类或 ID" /></label><label>课程状态<select v-model="status" :disabled="saving"><option value="all">全部状态</option><option v-for="value in ['draft','published','archived']" :key="value" :value="value">{{ label(value) }}</option></select></label><label>课程来源<select v-model="school" :disabled="schoolLoading||saving"><option value="">全部来源</option><option value="public">仅公共课程</option><option v-for="organization in schools" :key="organization.id" :value="organization.id">{{ organization.name }}</option></select></label><button class="admin-primary" :disabled="saving">搜索</button></form>
  <div v-if="schoolError" class="console-error" role="alert">机构来源读取失败：{{ schoolError }}<button @click="loadSchools">重试机构来源</button></div><div v-if="error" class="console-error" role="alert">{{ error }}<button @click="load">重试课程列表</button></div><div v-if="message" class="console-message" role="status">{{ message }}</div><div v-if="needsCheck" class="console-error" role="alert">课程操作结果待核对。<button @click="actionOpen=true">查询本次操作</button></div>
  <section class="admin-panel"><p v-if="loading&&!loaded" class="console-empty" role="status">读取课程列表…</p><div v-else-if="visible.length" class="console-table-wrap" tabindex="0" role="region" aria-label="课程列表"><table class="admin-table course-table"><thead><tr><th>课程</th><th>来源与访问范围</th><th>状态</th><th>课时 / 时长</th><th>教师</th><th>操作</th></tr></thead><tbody><tr v-for="row in visible" :key="row.course.id"><td><strong>{{ row.course.title }}</strong><small>{{ row.course.grade }} · {{ row.course.category }}</small><code>{{ row.course.id }}</code></td><td>{{ sourceName(row) }}<small>{{ row.course.schoolId?'机构课程，非公开内容':'公开目录中仅展示已上架课程' }}</small></td><td>{{ label(row.course.status) }}<small v-if="row.course.featured">推荐配置</small></td><td>{{ row.course.lessonCount }} 课时 / {{ row.course.durationMinutes }} 分钟</td><td>{{ row.course.teacherName||'未填写' }}</td><td><div class="course-actions"><button class="admin-text-btn" @click="openPreview(row)">预览课时</button><template v-if="session.can('courses.write')"><button class="admin-text-btn" :disabled="saving" @click="openCourse(row)">编辑课程</button><button class="admin-text-btn" :disabled="saving" @click="openAction(row.course.status==='published'?'archived':'published',row.course)">{{ row.course.status==='published'?'归档':'上架' }}</button><button class="admin-text-btn danger" :disabled="saving" @click="openAction('delete',row.course)">删除</button></template></div></td></tr></tbody></table></div><p v-else-if="!error" class="console-empty">没有匹配课程，请调整筛选条件。</p></section>
  <nav v-if="pages>1" class="console-pagination" aria-label="课程分页"><button class="admin-secondary" :disabled="page<=1" @click="page--">上一页</button><span>{{ page }} / {{ pages }}</span><button class="admin-secondary" :disabled="page>=pages" @click="page++">下一页</button></nav>
  <section class="admin-panel course-learning"><div class="admin-panel-head"><div><p class="admin-eyebrow">LEARNING ANALYTICS</p><h3>平台学情汇总</h3><p>统计有效机构及有效师生；完成率按有可学习课程的学生平均。{{ learning?'生成于 '+date(learning.generatedAt):'' }}</p></div><div class="admin-head-actions"><button class="admin-secondary" :disabled="learningLoading" @click="loadLearning">刷新学情</button><button v-if="session.can('courses.export')" class="admin-primary" :disabled="exporting" @click="exportLearning">{{ exporting?'导出中…':'导出学情' }}</button></div></div>
    <div v-if="learningError||exportError" class="console-error" role="alert">{{ learningError||exportError }}<button v-if="learningError" @click="loadLearning">重试学情</button></div><p v-if="learningLoading&&!learning" class="console-empty" role="status">正在计算学情…</p><template v-if="learning"><div class="course-learning-metrics"><span>{{ learning.students }} 学生 · {{ learning.teachers }} 教师</span><span>{{ learning.activeWeek }} 人近 7 日活跃 · {{ learning.activeMonth }} 人近 30 日活跃</span><span>{{ learning.submitted }} 份作业提交 · {{ learning.reviewed }} 份已点评</span><span>学生平均完成率 {{ learning.completionRate }}%</span></div><div v-if="learning.rows.length" class="console-table-wrap" tabindex="0" role="region" aria-label="机构学情"><table class="admin-table course-table"><thead><tr><th>机构</th><th>学生 / 教师</th><th>7 / 30 日活跃</th><th>作品 / 已发布</th><th>课程 / 作业</th><th>提交 / 点评</th><th>完成率</th></tr></thead><tbody><tr v-for="row in learning.rows" :key="row.organizationId"><td>{{ row.organization }}<small>{{ row.code }}</small></td><td>{{ row.students }} / {{ row.teachers }}</td><td>{{ row.activeWeek }} / {{ row.activeMonth }}</td><td>{{ row.works }} / {{ row.published }}</td><td>{{ row.courses }} / {{ row.assignments }}</td><td>{{ row.submitted }} / {{ row.reviewed }}</td><td>{{ row.completionRate }}%</td></tr></tbody></table></div><p v-else class="console-empty">暂无有效机构学情。</p></template>
  </section>
  <AdminModal :open="courseOpen" :title="editing?'编辑课程':'新建课程'" width="980px" :busy="saving||checking" @close="closeEditor"><div class="course-editor"><div v-if="actionError&&!needsCheck" class="console-error" role="alert">{{ actionError }}</div><p class="course-note">公共课程上架后匿名可见，机构课程受班级与学生权限限制。已有班级、作业或学习记录时不能改变来源。</p><fieldset class="course-fields" :disabled="saving||needsCheck"><label class="admin-field full"><span>课程标题</span><input v-model="form.title" maxlength="80" /></label><label class="admin-field full"><span>课程简介</span><textarea v-model="form.summary" maxlength="400" rows="3" /></label><label class="admin-field"><span>所属来源</span><select v-model="form.schoolId" :disabled="schoolLoading||!!schoolError"><option value="">公共课程</option><option v-for="organization in schools" :key="organization.id" :value="organization.id">{{ organization.name }} · {{ organization.code }}</option></select></label><label class="admin-field"><span>发布状态</span><select v-model="form.status"><option v-for="value in ['draft','published','archived']" :key="value" :value="value">{{ label(value) }}</option></select></label><label class="admin-field"><span>适用年级</span><input v-model="form.grade" maxlength="40" /></label><label class="admin-field"><span>分类</span><input v-model="form.category" maxlength="40" /></label><label class="admin-field"><span>难度 / 层级</span><input v-model="form.level" maxlength="40" /></label><label class="admin-field"><span>封面地址</span><input v-model="form.coverUrl" maxlength="2048" /></label><label class="admin-field"><span>授课教师</span><input v-model="form.teacherName" maxlength="30" /></label><label class="admin-field"><span>教师头衔</span><input v-model="form.teacherTitle" maxlength="40" /></label><label class="console-check full"><input v-model="form.featured" type="checkbox" /><span>推荐展示（公共目录仅展示公开且已上架课程）</span></label></fieldset>
    <div v-if="schoolError" class="console-error" role="alert">来源读取失败，保存已暂停。<button @click="loadSchools">重新读取来源</button></div>
    <header class="course-section-head"><h3>课时编排</h3><span>{{ form.lessons.length }} / 100 课时 · {{ totalMinutes }} 分钟</span><button class="admin-secondary" :disabled="saving||needsCheck||form.lessons.length>=100" @click="addLesson">添加课时</button></header><p class="console-help">拖动内容顺序请使用上移/下移。空标题课时会阻止保存；有学习记录的课时不能直接删除。</p>
    <fieldset v-for="(lesson,index) in form.lessons" :key="lesson.id||index" class="course-lesson" :disabled="saving||needsCheck"><legend>第 {{ index+1 }} 课时</legend><div class="course-actions"><button class="admin-secondary" :disabled="index===0" @click="moveLesson(index,-1)">上移</button><button class="admin-secondary" :disabled="index===form.lessons.length-1" @click="moveLesson(index,1)">下移</button><button class="admin-text-btn danger" @click="removeLesson(index)">移除课时</button></div><div class="course-fields"><label class="admin-field"><span>课时标题</span><input v-model="lesson.title" maxlength="80" /></label><label class="admin-field"><span>时长（分钟）</span><input v-model.number="lesson.durationMinutes" type="number" min="0" max="1440" step="1" /></label><label class="admin-field full"><span>课时简介</span><input v-model="lesson.summary" maxlength="300" /></label><label class="admin-field full"><span>视频地址</span><input v-model="lesson.videoUrl" maxlength="2048" placeholder="站内路径或 https:// 地址" /></label><label class="admin-field full"><span>教学正文 / 资源说明</span><textarea v-model="lesson.content" maxlength="2000" rows="5" /></label></div></fieldset>
    <label class="console-check"><input v-model="confirmed" type="checkbox" :disabled="saving||needsCheck" /><span>已核对来源、发布状态与课时变更，确认保存。</span></label></div><template #footer><button class="admin-secondary" :disabled="saving||checking" @click="closeEditor">关闭</button><button class="admin-primary" :disabled="saving||!confirmed||needsCheck" @click="saveCourse">{{ saving?'保存中…':'保存课程' }}</button></template></AdminModal>
  <AdminModal :open="actionOpen" :title="needsCheck?'核对课程结果':action==='delete'?'删除课程':action==='published'?'上架课程':'归档课程'" width="650px" :busy="saving||checking" @close="actionOpen=false"><div class="course-editor"><h3>{{ target?.title }}</h3><p>{{ target?.id }}</p><div v-if="actionError" class="console-error" role="alert">{{ actionError }}</div><template v-if="needsCheck"><button class="admin-secondary" :disabled="checking" @click="inspect">查询最新课程</button><p v-if="inspection">{{ inspection.course.title }} · {{ sourceName(inspection) }} · {{ label(inspection.course.status) }} · {{ inspection.course.lessonCount }} 课时<br />最近更新 {{ date(inspection.course.updatedAt) }}</p><p v-else-if="checked">未找到匹配课程，创建或删除结果需结合审计核对。</p><button class="admin-primary" :disabled="!checked||checking" @click="accept">已核对，重新读取列表</button></template><template v-else><p class="course-note">{{ action==='delete'?'删除不可撤销，有班级、作业或学习记录引用时服务器会拒绝。':action==='published'?(target?.schoolId?'机构课程上架后仅授权班级学生可学习。':'公共课程上架后可匿名浏览。'):'归档后课程停止学习入口，保留历史内容和学习记录。' }}</p><label v-if="action==='delete'" class="admin-field"><span>输入完整课程标题</span><input v-model="titleConfirmation" /></label><label class="console-check"><input v-model="actionConfirmed" type="checkbox" /><span>已核对课程与影响，确认执行。</span></label></template></div><template #footer><button class="admin-secondary" :disabled="saving||checking" @click="actionOpen=false">关闭</button><button v-if="!needsCheck" class="admin-primary" :disabled="saving||!actionConfirmed" @click="executeAction">{{ saving?'处理中…':'确认执行' }}</button></template></AdminModal>
  <AdminModal :open="previewOpen" title="课程预览" width="900px" @close="previewOpen=false"><div v-if="preview" class="course-preview"><h3>{{ preview.course.title }}</h3><p>{{ sourceName(preview) }} · {{ label(preview.course.status) }} · {{ preview.course.teacherName||'教师未填写' }}</p><p>{{ preview.course.summary }}</p><a v-if="!preview.course.schoolId&&preview.course.status==='published'" :href="`${SITE_BASE_URL}/edu/courses/${encodeURIComponent(preview.course.id)}`" target="_blank" rel="noopener">查看公共课程</a><label class="admin-field"><span>选择课时</span><select v-model.number="previewIndex"><option v-for="(lesson,index) in preview.course.lessons||[]" :key="lesson.id||index" :value="index">{{ index+1 }} · {{ lesson.title }}</option></select></label><article v-if="previewLesson"><h4>{{ previewLesson.title }} · {{ previewLesson.durationMinutes }} 分钟</h4><p>{{ previewLesson.summary }}</p><video v-if="previewLesson.videoUrl" :key="previewLesson.id+previewLesson.videoUrl" v-media-src="previewLesson.videoUrl" controls preload="metadata" @error="mediaError='视频读取失败，请核对资源地址与访问权限。'" /><p v-if="mediaError" class="console-error" role="alert">{{ mediaError }}</p><p class="course-content">{{ previewLesson.content||'本课时未填写教学正文。' }}</p></article><p v-else>尚无课时。</p></div></AdminModal>
  <AdminModal :open="discardOpen" title="放弃未保存课程？" width="440px" @close="discardOpen=false"><p class="course-note">本次填写的课程与课时将丢弃，服务器内容不会改变。</p><template #footer><button class="admin-secondary" @click="discardOpen=false">继续编辑</button><button class="admin-primary" @click="discard">放弃修改</button></template></AdminModal>
</div></template>
