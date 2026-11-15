<script setup lang="ts">
import {computed,nextTick,onBeforeUnmount,onMounted,ref,watch} from 'vue';
import AdminModal from './AdminModal.vue';
import {api,API_BASE_URL} from '../lib/api';
import {cleanHTML,previewHTML,safeURL} from '../views/cms/rich-text';
const props=defineProps<{modelValue:string;disabled?:boolean}>();const emit=defineEmits<{ 'update:modelValue':[string] }>();
const editor=ref<HTMLElement|null>(null),mode=ref<'edit'|'source'|'preview'>('edit'),inserting=ref(false),kind=ref<'link'|'image'|'video'>('link'),url=ref(''),caption=ref(''),error=ref('');
const source=ref(props.modelValue),previewVersion=ref(0);
const mediaError=ref('');
const mediaLoads=new Map<string,{node:Element;attribute:string;original:string;controller:AbortController;release:()=>void;ready:boolean}>();
const mediaElements=new WeakMap<Element,number>();let nextMediaElement=0;
function mediaKey(node:Element,attribute:string){if(!mediaElements.has(node))mediaElements.set(node,++nextMediaElement);return mediaElements.get(node)+':'+attribute;}
let stopMediaObservation:(()=>void)|undefined;

function editableHTML(){
  const copy=editor.value?.cloneNode(true) as HTMLElement|undefined;
  if(!copy)return '';
  for(const node of copy.querySelectorAll('[data-media-original-src],[data-media-original-href],[data-media-original-poster]')){
    for(const attribute of ['src','href','poster']){const original=node.getAttribute('data-media-original-'+attribute);if(original!==null){node.setAttribute(attribute,original);node.removeAttribute('data-media-original-'+attribute);}}
  }
  return cleanHTML(copy.innerHTML);
}
function resetEditableMedia(){
  for(const load of mediaLoads.values()){load.controller.abort();load.release();load.node.removeAttribute(load.attribute);}
  mediaLoads.clear();
}
function refreshEditableMedia(retry=false){
  const root=editor.value;if(!root||!api?.needsMediaResolution)return;
  if(retry)mediaError.value='';
  for(const [key,load] of mediaLoads){if(!root.contains(load.node)||retry&&!load.ready){load.controller.abort();load.release();mediaLoads.delete(key);}}
  for(const node of root.querySelectorAll('img,video,audio,source,a')){
    for(const attribute of ['src','poster','href']){
      const original=node.getAttribute('data-media-original-'+attribute)||node.getAttribute(attribute);
      if(!original||!api.needsMediaResolution(original))continue;
      const key=mediaKey(node,attribute),existing=mediaLoads.get(key);if(existing&&existing.original===original)continue;
      if(existing){existing.controller.abort();existing.release();}
      node.setAttribute('data-media-original-'+attribute,original);node.removeAttribute(attribute);
      const load={node,attribute,original,controller:new AbortController(),release:()=>{},ready:false};mediaLoads.set(key,load);
      void api.mediaSource(original,load.controller.signal).then(media=>{
        if(load.controller.signal.aborted||mediaLoads.get(key)!==load||!root.contains(node)){media.release();return;}
        load.release=media.release;load.ready=true;node.setAttribute(attribute,media.url);
      }).catch(()=>{if(!load.controller.signal.aborted&&mediaLoads.get(key)===load)mediaError.value='部分正文媒体读取失败，请核对当前资源权限或重试。';});
    }
  }
}
const toolbar: {label:string;cmd:string;value?:string}[]=[
  {label:'标题',cmd:'formatBlock',value:'h2'},{label:'正文',cmd:'formatBlock',value:'p'},
  {label:'加粗',cmd:'bold'},{label:'斜体',cmd:'italic'},{label:'列表',cmd:'insertUnorderedList'},
  {label:'引用',cmd:'formatBlock',value:'blockquote'},{label:'清除格式',cmd:'removeFormat'},
];
let selection:Range|null=null,lastEmitted:string|undefined;
const preview=computed(()=>{let base=document.baseURI;try{const value=new URL(API_BASE_URL||'/',window.location.href);if(['http:','https:'].includes(value.protocol)&&!value.username&&!value.password)base=value.href;}catch{}return previewHTML(props.modelValue,base);});
function update(value:string){lastEmitted=value;if(value!==props.modelValue)emit('update:modelValue',value);}
function sync(){if(editor.value&&!props.disabled){update(editableHTML());refreshEditableMedia();}}
function validRange(range:Range){return !!editor.value?.contains(range.startContainer)&&!!editor.value?.contains(range.endContainer);}
function remember(){
  if(document.activeElement!==editor.value||inserting.value||mode.value!=='edit')return;
  const current=window.getSelection();
  if(current?.rangeCount&&validRange(current.getRangeAt(0)))selection=current.getRangeAt(0).cloneRange();
}
function restore(){
  const element=editor.value;if(!element)return;
  const range=selection&&validRange(selection)?selection.cloneRange():document.createRange();
  if(!selection||!validRange(selection)){range.selectNodeContents(element);range.collapse(false);}
  element.focus({preventScroll:true});
  const selected=window.getSelection();selected?.removeAllRanges();selected?.addRange(range);
}
function command(name:string,value=''){if(props.disabled)return;restore();document.execCommand(name,false,value);sync();remember();}
function openInsert(next:typeof kind.value){if(props.disabled)return;remember();kind.value=next;url.value='';caption.value='';error.value='';inserting.value=true;}
async function closeInsert(){inserting.value=false;await nextTick();if(!props.disabled)restore();}
async function insert(){
  if(props.disabled)return;
  const address=url.value.trim();
  if(!safeURL(address,kind.value!=='link')){error.value='地址需为安全的 HTTP(S)、站内路径，链接还支持 mailto: 与锚点。';return;}
  const doc=document.createElement('div');
  if(kind.value==='link'){
    const a=document.createElement('a');a.href=address;a.textContent=caption.value||selection?.toString()||address;a.rel='noopener noreferrer';doc.append(a);
  }else if(kind.value==='image'){
    const figure=document.createElement('figure'),img=document.createElement('img'),description=document.createElement('figcaption');
    img.src=address;img.alt=caption.value;description.textContent=caption.value;figure.append(img,description);doc.append(figure);
  }else{
    const video=document.createElement('video');video.src=address;video.controls=true;video.preload='none';doc.append(video);
  }
  await closeInsert();command('insertHTML',cleanHTML(doc.innerHTML));
}
function paste(event:ClipboardEvent){event.preventDefault();if(props.disabled)return;remember();const html=event.clipboardData?.getData('text/html');if(html)command('insertHTML',cleanHTML(html));else command('insertText',event.clipboardData?.getData('text/plain')||'');}
function editSource(event:Event){
  if(props.disabled)return;
  source.value=(event.target as HTMLTextAreaElement).value;
  // 源码同步给表单以保留脏状态，应用或切换视图时再净化，避免改写未输入完整的标签。
  update(source.value);
}
function applySource(){
  if(props.disabled)return;
  source.value=cleanHTML(source.value);update(source.value);selection=null;
  if(editor.value){editor.value.innerHTML=source.value;refreshEditableMedia();}
}
async function setMode(value:typeof mode.value){
  if(props.disabled||value===mode.value)return;
  if(mode.value==='edit'){sync();source.value=lastEmitted??props.modelValue;}
  else if(mode.value==='source')applySource();
  mode.value=value;await nextTick();
  if(value==='edit'&&editor.value){editor.value.innerHTML=cleanHTML(props.modelValue);selection=null;refreshEditableMedia();}
}
watch(()=>props.modelValue,value=>{
  // 自身输入的 v-model 回传保留 DOM 和选区；外部重置即使编辑区有焦点也立即同步。
  if(value===lastEmitted){lastEmitted=undefined;return;}
  lastEmitted=undefined;source.value=value;selection=null;
  if(editor.value){editor.value.innerHTML=cleanHTML(value);refreshEditableMedia();}
});
watch(()=>props.disabled,value=>{if(value)inserting.value=false;});
onMounted(()=>{if(editor.value){editor.value.innerHTML=cleanHTML(props.modelValue);refreshEditableMedia();}stopMediaObservation=api?.observeMedia?.(()=>{resetEditableMedia();refreshEditableMedia();});document.addEventListener('selectionchange',remember);});onBeforeUnmount(()=>{resetEditableMedia();stopMediaObservation?.();document.removeEventListener('selectionchange',remember);});
</script>
<template>
  <section class="cms-rich">
    <div class="cms-rich-tabs">
      <button type="button" :disabled="disabled" :aria-pressed="mode==='edit'" @click="setMode('edit')">富文本编辑</button>
      <button type="button" :disabled="disabled" :aria-pressed="mode==='source'" @click="setMode('source')">HTML 源码</button>
      <button type="button" :disabled="disabled" :aria-pressed="mode==='preview'" @click="setMode('preview')">正文预览</button>
    </div>
    <div v-show="mode==='edit'">
      <div class="cms-rich-toolbar" role="toolbar" aria-label="正文格式">
        <button v-for="item in toolbar" :key="item.label" type="button" :disabled="disabled" @mousedown.prevent @click="command(item.cmd,item.value)">{{ item.label }}</button>
        <button type="button" :disabled="disabled" @mousedown.prevent @click="openInsert('link')">插入链接</button>
        <button type="button" :disabled="disabled" @mousedown.prevent @click="openInsert('image')">插入图片</button>
        <button type="button" :disabled="disabled" @mousedown.prevent @click="openInsert('video')">插入视频</button>
      </div>
      <div ref="editor" class="cms-rich-content" :contenteditable="!disabled" :aria-disabled="!!disabled" role="textbox" aria-label="文章正文" aria-multiline="true" @input="sync" @keyup="remember" @mouseup="remember" @keydown.tab="remember" @paste="paste" @drop.prevent />
      <p v-if="mediaError" class="console-error" role="alert">{{ mediaError }} <button type="button" class="admin-secondary" @click="refreshEditableMedia(true)">重试正文媒体</button></p>
    </div>
    <template v-if="mode==='source'">
      <textarea class="cms-rich-source" aria-label="文章 HTML 源码" :disabled="disabled" :value="source" @input="editSource" />
      <button type="button" class="admin-secondary" :disabled="disabled" @click="applySource">应用 HTML 源码</button>
    </template>
    <template v-if="mode==='preview'">
      <iframe :key="previewVersion" v-media-srcdoc="preview" sandbox="" referrerpolicy="no-referrer" title="文章正文预览" class="cms-preview-frame" />
      <button type="button" class="admin-secondary" @click="previewVersion++">重新加载预览</button>
    </template>
    <p class="console-help">应用源码、切换视图和保存时会清理脚本与不受支持的属性，服务端再次净化正文。</p>
    <AdminModal :open="inserting" :title="kind==='link'?'插入链接':kind==='image'?'插入图片':'插入视频'" width="560px" @close="closeInsert">
      <div class="cms-fields">
        <label class="admin-field"><span>资源地址</span><input v-model="url" maxlength="2048" :disabled="disabled" /></label>
        <label v-if="kind!=='video'" class="admin-field"><span>{{ kind==='image'?'图片说明':'链接文字' }}</span><input v-model="caption" maxlength="200" :disabled="disabled" /></label>
        <p v-if="error" class="console-error" role="alert">{{ error }}</p>
      </div>
      <template #footer><button type="button" class="admin-secondary" @click="closeInsert">取消</button><button type="button" class="admin-primary" :disabled="disabled" @click="insert">插入正文</button></template>
    </AdminModal>
  </section>
</template>
