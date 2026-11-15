import {defineStore} from 'pinia';
import {ApiError,formatApiError} from '@starpage/api-client';
import type {OrgAdmin,Organization,OrgProfile,OrgSession} from '../types';
import {api,REFRESH_KEY,TOKEN_KEY} from '../lib/api';
const hydrations=new WeakMap<object,Promise<boolean>>();
function validProfile(profile:OrgProfile){return !!profile.admin?.id&&!!profile.organization?.id&&profile.admin.organizationId===profile.organization.id&&profile.admin.status==='active'&&profile.organization.status==='active'&&Array.isArray(profile.permissions)&&profile.permissions.every(permission=>typeof permission==='string'&&permission.length>0);}

export const useOrgSession=defineStore('org-session',{
  state:()=>({token:'',signedIn:false,loading:true,loadError:'',generation:0,admin:null as OrgAdmin|null,organization:null as Organization|null,permissions:[] as string[]}),
  getters:{displayName:state=>state.admin?.displayName||'机构账号',orgName:state=>state.organization?.name||'机构空间',roleName:state=>({owner:'机构所有者',org_admin:'机构管理员',admin:'机构管理员',teacher:'任课教师'} as Record<string,string>)[state.admin?.role||'']||'机构账号'},
  actions:{
    can(permission:string){return this.permissions.includes(permission);},
    applySession(value:OrgSession){
      if(!value.accessToken||!value.admin?.id||!value.organization?.id||value.admin.organizationId!==value.organization.id)throw new Error('机构登录信息不完整，请重新登录。');
      this.generation++;hydrations.delete(this);localStorage.setItem(TOKEN_KEY,value.accessToken);if(value.refreshToken)localStorage.setItem(REFRESH_KEY,value.refreshToken);else localStorage.removeItem(REFRESH_KEY);
      api.resetSession?.();
      this.token=value.accessToken;this.signedIn=false;this.loading=false;this.permissions=[];this.admin=value.admin;this.organization=value.organization;this.loadError='';
    },
    applyProfile(value:OrgProfile){
      if(!validProfile(value)||this.admin&&value.admin.id!==this.admin.id||this.organization&&value.organization.id!==this.organization.id)throw new Error('机构资料与当前会话不一致，请重新登录。');
      this.generation++;hydrations.delete(this);
      this.admin=value.admin;this.organization=value.organization;this.permissions=[...value.permissions];this.signedIn=true;this.loading=false;this.loadError='';
    },
    async login(organizationCode:string,username:string,password:string){
      const generation=++this.generation;hydrations.delete(this);
      const value=await api.post<OrgSession>('/api/org/v1/auth/login',{organizationCode,username,password});if(this.generation!==generation)return false;
      this.applySession(value);return this.hydrate();
    },
    async hydrate(){
      const existing=hydrations.get(this);if(existing)return existing;
      const token=localStorage.getItem(TOKEN_KEY);if(!token&&!localStorage.getItem(REFRESH_KEY)){this.clear();return false;}
      this.token=token||'';this.loading=true;this.loadError='';const generation=this.generation;
      const task=(async()=>{try{const profile=await api.get<OrgProfile>('/api/org/v1/auth/me');if(generation!==this.generation)return this.signedIn;if(!validProfile(profile)||this.admin&&profile.admin.id!==this.admin.id||this.organization&&profile.organization.id!==this.organization.id){this.clear();this.loadError='机构资料与当前登录不一致，请重新登录。';return false;}this.applyProfile(profile);return true;}
        catch(failure){if(generation!==this.generation)return this.signedIn;if(failure instanceof ApiError&&(failure.status===401||failure.status===403))this.clear();else{this.signedIn=false;this.permissions=[];this.loading=false;this.loadError=formatApiError(failure);}return false;}})();
      hydrations.set(this,task);try{return await task;}finally{if(hydrations.get(this)===task)hydrations.delete(this);}
    },
    async logout(){const refreshToken=localStorage.getItem(REFRESH_KEY),generation=++this.generation;hydrations.delete(this);this.signedIn=false;this.permissions=[];this.loading=false;try{await api.post('/api/org/v1/auth/logout',{refreshToken});}catch{}if(this.generation!==generation)return false;this.clear();return true;},
    clear(){this.generation++;hydrations.delete(this);localStorage.removeItem(TOKEN_KEY);localStorage.removeItem(REFRESH_KEY);api.resetSession?.();this.$patch({token:'',signedIn:false,loading:false,admin:null,organization:null,permissions:[],loadError:''});},
  },
});
