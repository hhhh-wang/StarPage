<script lang="ts">
let openCount=0;
let previousOverflow='';
</script>
<script setup lang="ts">
import {onBeforeUnmount,onMounted,ref,watch} from 'vue';
import OrgIcon from './OrgIcon.vue';
const props=withDefaults(defineProps<{open:boolean;title?:string;subtitle?:string;width?:string;busy?:boolean;closable?:boolean}>(),{title:'',subtitle:'',width:'620px',busy:false,closable:true});
const emit=defineEmits<{close:[]}>();const dialog=ref<HTMLDialogElement|null>(null);
let locked=false,previousFocus:HTMLElement|null=null,backdropStart=false;
function close(){if(!props.busy&&props.closable)emit('close');}
function trapTab(event:KeyboardEvent){const element=dialog.value;if(!element)return;const controls=[...element.querySelectorAll<HTMLElement>('a[href],button,input,select,textarea,[tabindex]')].filter(control=>!control.matches(':disabled')&&control.tabIndex>=0&&control.getClientRects().length);const first=controls[0],last=controls.at(-1);if(!first){event.preventDefault();element.focus();}else if(event.shiftKey&&(document.activeElement===first||document.activeElement===element)){event.preventDefault();last?.focus();}else if(!event.shiftKey&&(document.activeElement===last||!element.contains(document.activeElement))){event.preventDefault();first.focus();}}
function release(){if(!locked)return;locked=false;openCount=Math.max(0,openCount-1);if(!openCount)document.body.style.overflow=previousOverflow;if(previousFocus?.isConnected)previousFocus.focus({preventScroll:true});}
function synchronize(value:boolean){if(!dialog.value)return;if(value){if(dialog.value.open)return;previousFocus=document.activeElement as HTMLElement|null;if(!openCount++){previousOverflow=document.body.style.overflow;document.body.style.overflow='hidden';}locked=true;dialog.value.showModal();}else{dialog.value.close();release();}}
function pointerDown(event:PointerEvent){backdropStart=event.target===dialog.value;}
function pointerUp(event:PointerEvent){if(backdropStart&&event.target===dialog.value)close();backdropStart=false;}
watch(()=>props.open,synchronize,{flush:'post'});onMounted(()=>synchronize(props.open));onBeforeUnmount(()=>{dialog.value?.close();release();});
</script>
<template><Teleport to="body"><dialog ref="dialog" tabindex="-1" class="org-native-dialog" :style="{width}" :aria-label="title||'机构操作'" :aria-busy="busy" @cancel.prevent="close" @keydown.tab="trapTab" @pointerdown="pointerDown" @pointerup="pointerUp"><section class="org-modal-card"><header><div><p v-if="subtitle">{{ subtitle }}</p><h2>{{ title }}</h2></div><button autofocus type="button" aria-label="关闭对话框" :disabled="busy||!closable" @click="close"><OrgIcon name="close" :size="21" /></button></header><div class="org-modal-body"><slot /></div><footer v-if="$slots.footer"><slot name="footer" /></footer></section></dialog></Teleport></template>
