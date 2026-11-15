import {api} from './api';

export async function downloadFile(path:string,filename:string){
  const blob=await api.assetBlob(path);
  saveBlob(blob,filename);
}

export function saveBlob(blob:Blob,filename:string){
  const url=URL.createObjectURL(blob);
  const anchor=document.createElement('a');
  anchor.href=url;anchor.download=filename;document.body.appendChild(anchor);anchor.click();anchor.remove();
  window.setTimeout(()=>URL.revokeObjectURL(url),1000);
}
