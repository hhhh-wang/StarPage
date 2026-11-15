import {fieldBody,organizationFields,type Data} from './schema';
export function parseOrganizationCSV(text:string){
  const inputs:Data[]=[],issues:string[]=[];const lines=text.split(/\r?\n/).filter(line=>line.trim()&&!line.trim().startsWith('#'));
  if(!lines.length)return {inputs,issues:['请填写至少一行机构数据。']};if(lines.length>100)return {inputs,issues:['每批最多 100 行机构数据。']};
  for(const [index,line]of lines.entries()){
    try{
      const values:string[]=[];let value='',quoted=false,closed=false;
      for(let position=0;position<line.length;position++){const char=line[position];if(quoted){if(char==='"'){if(line[position+1]==='"'){value+='"';position++;}else{quoted=false;closed=true;}}else value+=char;}else if(char===','){values.push(value.trim());value='';closed=false;}else if(char==='"'&&!value.trim()&&!closed){quoted=true;value='';}else if(closed&&char.trim())throw new Error('引号结束后应为逗号');else value+=char;}
      if(quoted)throw new Error('CSV 引号未闭合');values.push(value.trim());if(values.length!==9)throw new Error('每行必须包含九列');
      const [name,code,contact,phone,quotaPoints,storageQuotaMb,planId,adminUsername,adminPassword]=values;
      const form={name,code,contact,phone,quotaPoints:quotaPoints||'0',storageQuotaMb:storageQuotaMb||'10240',adminUsername,adminPassword,status:'active'};
      const body=fieldBody(organizationFields.filter(field=>field.key!=='confirmPassword'),form);if(!/^[a-zA-Z0-9_-]{2,20}$/.test(code)||!/^[a-zA-Z0-9_-]{3,32}$/.test(adminUsername)||Array.from(adminPassword).length<8)throw new Error('编码、账号或密码格式无效');body.planId=planId;inputs.push(body);
    }catch(error){issues.push(`第 ${index+1} 行：${error&&typeof error==='object'&&'message' in error?String(error.message):'格式无效'}`);}
  }
  return {inputs,issues};
}
