import { api } from './api';
import type { Report,Work } from '../types';

export type ModerationOperation='takedown'|'restore'|'batch_takedown'|'batch_restore'|'report'|'batch_report';
export type PendingModeration={requestKey:string;operation:ModerationOperation;ids:string[];publicationId?:string;expectedUpdatedAt?:string;action?:string};
export type ModerationBatch={requested:number;succeeded:number;failed:number;errors:string[]};
export type ModerationResult={requestKey:string;operation:ModerationOperation;targetIds:string[];workId?:string;reportId?:string;work?:Work;report?:Report;batch?:ModerationBatch;updatedAt:string};
type Source='works'|'reports';
const key=(adminId:string,source:Source)=>`starpage.admin.moderation.${source}.${adminId}`;
const workOperations=['takedown','restore','batch_takedown','batch_restore'];
const reportActions=['processing','resolve','take_down','reject'];

export function rememberModeration(adminId:string,source:Source,value:PendingModeration|null){
 if(!adminId)return;
 try{if(value)sessionStorage.setItem(key(adminId,source),JSON.stringify({requestKey:value.requestKey,operation:value.operation,ids:[...value.ids],...(value.publicationId?{publicationId:value.publicationId}:{}),...(value.expectedUpdatedAt?{expectedUpdatedAt:value.expectedUpdatedAt}:{}),...(value.action?{action:value.action}:{})}));else sessionStorage.removeItem(key(adminId,source));}catch{}
}

export function restoreModeration(adminId:string,source:Source):PendingModeration|null{
 if(!adminId)return null;
 try{
  const value=JSON.parse(sessionStorage.getItem(key(adminId,source))||'null');
  if(!value||typeof value.requestKey!=='string'||!/^[A-Za-z0-9_-]{8,100}$/.test(value.requestKey)||!Array.isArray(value.ids)||value.ids.length<1||value.ids.length>(source==='works'?50:100)||!value.ids.every((id:unknown)=>typeof id==='string'&&/^[A-Za-z0-9_-]{1,200}$/.test(id))||new Set(value.ids).size!==value.ids.length)return null;
  if(source==='works'?!workOperations.includes(value.operation):!['report','batch_report'].includes(value.operation)||!reportActions.includes(value.action))return null;
  if(!value.operation.startsWith('batch_')&&value.ids.length!==1)return null;
  if(value.publicationId!==undefined&&(typeof value.publicationId!=='string'||!/^[A-Za-z0-9_-]{1,200}$/.test(value.publicationId)))return null;
  if(value.expectedUpdatedAt!==undefined&&(typeof value.expectedUpdatedAt!=='string'||!Number.isFinite(Date.parse(value.expectedUpdatedAt))))return null;
  return {requestKey:value.requestKey,operation:value.operation,ids:[...value.ids],...(value.publicationId?{publicationId:value.publicationId}:{}),...(value.expectedUpdatedAt?{expectedUpdatedAt:value.expectedUpdatedAt}:{}),...(source==='reports'?{action:value.action}:{})};
 }catch{return null;}
}

export function moderationRequest(value:PendingModeration,reason:string){
 const base='/api/admin/v1';
 const options={requestKey:value.requestKey,...(value.publicationId?{publicationId:value.publicationId}:{}),...(value.expectedUpdatedAt?{expectedUpdatedAt:value.expectedUpdatedAt}:{})};
 if(value.operation==='batch_report')return {url:base+'/reports/batch',body:{reportIds:value.ids,action:value.action,resolution:reason,requestKey:value.requestKey}};
 if(value.operation==='report')return {url:`${base}/reports/${encodeURIComponent(value.ids[0])}/resolve`,body:{action:value.action,resolution:reason,...options}};
 if(value.operation.startsWith('batch_'))return {url:`${base}/works/batch/${value.operation.slice(6)}`,body:{workIds:value.ids,reason,note:reason,requestKey:value.requestKey}};
 return {url:`${base}/works/${encodeURIComponent(value.ids[0])}/${value.operation}`,body:{reason,note:reason,...options}};
}

export async function queryModeration(value:PendingModeration):Promise<ModerationResult|null>{
 const result=await api.get<ModerationResult|null>(`/api/admin/v1/moderation-commands/${encodeURIComponent(value.requestKey)}`);
 if(result&&(result.requestKey!==value.requestKey||result.operation!==value.operation||!Array.isArray(result.targetIds)||result.targetIds.length!==value.ids.length||result.targetIds.some((id,index)=>id!==value.ids[index])||!Number.isFinite(Date.parse(result.updatedAt))))throw new Error('原操作结果与已保存的对象不一致，请继续核对。');
 if(result&&value.operation.startsWith('batch_')&&(!result.batch||result.batch.requested!==value.ids.length||!Number.isInteger(result.batch.succeeded)||!Number.isInteger(result.batch.failed)||result.batch.succeeded<0||result.batch.failed<0||result.batch.requested!==result.batch.succeeded+result.batch.failed||!Array.isArray(result.batch.errors)||result.batch.errors.length!==result.batch.failed))throw new Error('原批量结果不完整，请继续核对。');
 if(result&&['takedown','restore'].includes(value.operation)&&(result.work?.id!==value.ids[0]||result.work.status!==(value.operation==='restore'?'published':'draft')||!Number.isFinite(Date.parse(result.work.updatedAt))))throw new Error('原作品处置结果不完整，请继续核对。');
 if(result&&value.operation==='report'&&(result.report?.id!==value.ids[0]||result.report.status!==(value.action==='processing'?'processing':value.action==='reject'?'rejected':'resolved')||!Number.isFinite(Date.parse(result.report.updatedAt))))throw new Error('原举报处置结果不完整，请继续核对。');
 return result;
}
