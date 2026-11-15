export function safeURL(value:string,media=false){
  if(!value||value.length>2048||/[\\\u0000-\u0020]/.test(value)||value.startsWith('//'))return false;
  if(value.startsWith('/')||!media&&value.startsWith('#'))return true;
  try{const u=new URL(value);return !u.username&&!u.password&&(['https:','http:'].includes(u.protocol)||!media&&u.protocol==='mailto:');}catch{return false;}
}

export function cleanHTML(html:string){
  const doc=new DOMParser().parseFromString(html,'text/html');
  const allowed=new Set(['P','DIV','BR','H1','H2','H3','H4','H5','H6','STRONG','B','EM','I','U','S','UL','OL','LI','BLOCKQUOTE','A','IMG','FIGURE','FIGCAPTION','VIDEO','SOURCE','TABLE','THEAD','TBODY','TFOOT','TR','TH','TD','HR','PRE','CODE','SPAN']);
  for(const el of Array.from(doc.body.querySelectorAll('*'))){
    const tag=el.tagName.toUpperCase();
    if(['SCRIPT','STYLE','IFRAME','OBJECT','EMBED','FORM','INPUT','BUTTON','META','LINK','SVG','MATH','TEMPLATE'].includes(tag)){el.remove();continue;}
    if(!allowed.has(tag)){el.replaceWith(...Array.from(el.childNodes));continue;}
    for(const attr of Array.from(el.attributes)){
      const name=attr.name.toLowerCase();
      if(name==='href'&&tag==='A'&&safeURL(attr.value))continue;
      if(['src','poster'].includes(name)&&['IMG','VIDEO','SOURCE'].includes(tag)&&safeURL(attr.value,true))continue;
      if(name==='alt'&&tag==='IMG'||name==='title'||name==='type'&&tag==='SOURCE'||['colspan','rowspan'].includes(name)&&/^[1-9]\d?$/.test(attr.value))continue;
      el.removeAttribute(attr.name);
    }
    if(tag==='A')el.setAttribute('rel','noopener noreferrer');
    if(tag==='VIDEO'){el.setAttribute('controls','');el.setAttribute('playsinline','');el.setAttribute('preload','none');}
    if(tag==='IMG')el.setAttribute('loading','lazy');
  }
  return doc.body.innerHTML;
}
export function previewHTML(html:string,baseURL=document.baseURI){
  let base:URL;
  try{base=new URL(baseURL,document.baseURI);if(!['http:','https:'].includes(base.protocol)||base.username||base.password)throw new Error('invalid preview base');}
  catch{base=new URL(document.baseURI);}
  const attribute=(value:string)=>value.replace(/&/g,'&amp;').replace(/"/g,'&quot;').replace(/</g,'&lt;');
  const policy=`default-src 'none'; img-src blob: https: ${base.origin}; media-src blob: https: ${base.origin}; style-src 'unsafe-inline'; base-uri ${base.origin}; form-action 'none';`;
  return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${attribute(policy)}"><base href="${attribute(base.href)}"><style>body{font-family:'Microsoft YaHei','微软雅黑',sans-serif;font-size:16px;font-variant-numeric:lining-nums tabular-nums;line-height:1.9;color:#32283d;margin:0;padding:24px;overflow-wrap:anywhere}h1,h2,h3{line-height:1.5}img,video{max-width:100%;height:auto}figure{margin:20px 0}figcaption{font-size:14px;color:#62596e}blockquote{border-left:3px solid #8061bd;padding-left:18px;margin-left:0}table{border-collapse:collapse;max-width:100%}td,th{border:1px solid #ccc;padding:8px}</style></head><body>${cleanHTML(html)||'<p>暂无正文。</p>'}</body></html>`;
}
