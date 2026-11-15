export const orgNavigation=[
  {to:'/dashboard',label:'机构概览',icon:'dashboard',permissions:['dashboard.read']},
  {to:'/members',label:'教师与学生',icon:'users',permissions:['members.read']},
  {to:'/courses',label:'课程与班级',icon:'courses',permissions:['courses.read','classes.read']},
  {to:'/works',label:'校内作品',icon:'works',permissions:['works.read']},
  {to:'/quota',label:'积分与配额',icon:'quota',permissions:['quota.read']},
  {to:'/settings',label:'设置与审计',icon:'settings',permissions:['settings.write','audit.read']},
];
export function orgAllowed(path:string,can:(permission:string)=>boolean){return orgNavigation.find(item=>item.to===path)?.permissions.some(can)||false;}
export function orgLanding(can:(permission:string)=>boolean){return orgNavigation.find(item=>item.permissions.some(can))?.to||'/access';}
export function orgRedirect(value:unknown,can:(permission:string)=>boolean){if(typeof value!=='string'||!/^\/(?!\/)/.test(value)||/[\\\u0000-\u001f]/.test(value))return orgLanding(can);const path=value.split(/[?#]/)[0];return orgAllowed(path,can)?value:orgLanding(can);}
