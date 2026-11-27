package main

const dashboardAuth = `
const cpaLegacyStoragePrefix='enc::v1::';
const cpaStoragePrefix='enc::v2::';
const cpaSecureStorageSalt='cli-proxy-api-webui::secure-storage';

function safeLocalStorage(){try{return window.localStorage}catch(e){return null}}
function safeSessionStorage(){try{return window.sessionStorage}catch(e){return null}}
function safeStorageGet(storage,key){try{return storage?storage.getItem(key):null}catch(e){return null}}
function safeStorageSet(storage,key,value){try{if(storage)storage.setItem(key,value)}catch(e){}}
function safeStorageRemove(storage,key){try{if(storage)storage.removeItem(key)}catch(e){}}

function showFallbackKeyInput(){
  keyEl.classList.add('on');
  keyEl.focus();
}

function managementKey(){
  const typed=firstText(keyEl.value);
  const rejected=recentRejectedManagementKey();
  let key=typed;
  if(!key){
    for(const candidate of [cpaStoredManagementKey(),safeStorageGet(safeSessionStorage(),'cpa_token_usage_key')]){
      const value=firstText(candidate);
      if(value&&value!==rejected){key=value;break}
    }
  }
  if(key){
    keyEl.value=key;
    safeStorageSet(safeSessionStorage(),'cpa_token_usage_key',key);
    safeStorageRemove(safeSessionStorage(),'cpa_token_usage_rejected_key');
    safeStorageRemove(safeSessionStorage(),'cpa_token_usage_rejected_at');
    keyEl.classList.remove('on');
  }
  return key;
}
function recentRejectedManagementKey(){
  const storage=safeSessionStorage();
  const key=safeStorageGet(storage,'cpa_token_usage_rejected_key')||'';
  if(!key)return '';
  const ts=Number(safeStorageGet(storage,'cpa_token_usage_rejected_at')||0);
  if(!ts||Date.now()-ts>5*60*1000){
    safeStorageRemove(storage,'cpa_token_usage_rejected_key');
    safeStorageRemove(storage,'cpa_token_usage_rejected_at');
    return '';
  }
  return key;
}
function rejectManagementKey(key){
  if(key)safeStorageSet(safeSessionStorage(),'cpa_token_usage_rejected_key',key);
  if(key)safeStorageSet(safeSessionStorage(),'cpa_token_usage_rejected_at',String(Date.now()));
  safeStorageRemove(safeSessionStorage(),'cpa_token_usage_key');
  keyEl.value='';
  showFallbackKeyInput();
}
function cpaStoredManagementKey(){
  return firstText(
    readCPAStorageValue(safeSessionStorage(),'managementKey'),
    readCPAStorageValue(safeLocalStorage(),'managementKey'),
    readCPAAuthStoreKey(safeSessionStorage()),
    readCPAAuthStoreKey(safeLocalStorage())
  );
}
function readCPAAuthStoreKey(storage){
  const auth=readCPAStorageValue(storage,'cli-proxy-auth');
  if(!auth||typeof auth!=='object')return '';
  return firstText(auth.state&&auth.state.managementKey,auth.managementKey);
}
function readCPAStorageValue(storage,name){
  if(!storage)return null;
  const raw=readStorageText(storage,name);
  if(!raw)return null;
  const decoded=decodeCPAStorage(raw);
  return parseStoredValue(decoded||raw);
}
function readStorageText(storage,name){
  try{return String(storage.getItem(name)||'').trim()}catch(e){return ''}
}
function parseStoredValue(value){
  if(!value)return null;
  try{return JSON.parse(value)}catch(e){return value}
}
function decodeCPAStorage(value){
  const legacy=value.startsWith(cpaLegacyStoragePrefix);
  if(!legacy&&!value.startsWith(cpaStoragePrefix))return value;
  try{
    const prefix=legacy?cpaLegacyStoragePrefix:cpaStoragePrefix;
    const context=cpaSecureStorageSalt+'|'+window.location.host+(legacy?'|'+navigator.userAgent:'');
    const data=Uint8Array.from(atob(value.slice(prefix.length)),c=>c.charCodeAt(0));
    const key=new TextEncoder().encode(context);
    const out=new Uint8Array(data.length);
    for(let i=0;i<data.length;i++)out[i]=data[i]^key[i%key.length];
    return new TextDecoder().decode(out);
  }catch(e){return ''}
}

function firstText(){for(const v of arguments){if(v!==undefined&&v!==null&&String(v).trim())return String(v)}return ''}
`
