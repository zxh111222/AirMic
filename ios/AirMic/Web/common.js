'use strict';
const $ = id => document.getElementById(id);
const show = (element,visible=true) => { if (typeof element==='string') element=$(element); if(element)element.hidden=!visible; };
const text = (id,value) => { const el=$(id); if(el && el.textContent!==String(value)) el.textContent=value; };
function glyph(name){
  return '<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8">'+(AirIcons[name]||'')+'</svg>';
}
function icon(el,name) {
  if(typeof el==='string')el=$(el);
  if(!el || el.dataset.drawn===name)return;
  el.innerHTML=glyph(name);
  el.dataset.drawn=name;
}
function drawIcons(root=document){
  root.querySelectorAll('[data-icon]').forEach(el=>icon(el,el.dataset.icon));
}
const formatTime = n => {
  const prefix=n>=3600?Math.floor(n/3600)+':':'';
  return prefix+[Math.floor(n%3600/60),Math.floor(n%60)].map(m=>String(m).padStart(2,'0')).join(':');
};
const db = peak => peak>0.0002 ? Math.max(-72,Math.min(0,20*Math.log10(peak))) : -Infinity;
const power = peak => Math.max(0,(db(peak)+60)/60);
let toastTimer;
function toast(msg,bad=false,ms=3300){
  const el=$("toast"); if(el)(document.querySelector("dialog[open]")||document.body).append(el);
  if(!el)return;
  clearTimeout(toastTimer);
  el.textContent=msg;el.classList.toggle('bad',!!bad);el.classList.add('show');
  toastTimer=setTimeout(()=>el.classList.remove('show'),ms);
}
async function copyText(value,success='已复制'){
  try{
    if(window.webkit?.messageHandlers?.airmicCopy)window.webkit.messageHandlers.airmicCopy.postMessage(value);
    else{
      try{await navigator.clipboard.writeText(value)}
      catch{
        const field=document.createElement('textarea');field.value=value;
        Object.assign(field.style,{position:'fixed',opacity:0,top:'1px',left:'1px'});
        (document.querySelector('dialog[open]')||document.body).append(field);
        field.select();const ok=document.execCommand('copy');field.remove();
        if(!ok)throw Error('系统未允许复制');
      }
    }
    toast(success);return true;
  }catch {toast('复制失败，请选中文字手动复制',true);return false}
}
function choose(root,target) {
  $(root).querySelectorAll('button').forEach(btn=>{
    btn.classList.toggle('selected',btn.id===target);
    btn.setAttribute('aria-pressed',String(btn.id===target));
  });
}
function closeModal(){
  const el=document.querySelector('dialog[open]');
  if(el)el.close();
}
function dialog(id){
  closeModal();
  const d=$(id);
  if(!d||d.open)return;
  const title=d.querySelector('.modal-title h2');
  if(title){
    if(!title.id)title.id=id+'Label';
    d.setAttribute('aria-labelledby',title.id);
    title.tabIndex=-1;
    title.setAttribute('autofocus','');
  }
  d.showModal();
  d.scrollTop=0;
}
document.addEventListener('click',e=>{
  if(e.target.closest('[data-close]'))closeModal();
  if(e.target.nodeName==='DIALOG'&&e.target===e.currentTarget?.activeElement){
    const b=e.target.getBoundingClientRect();
    if(e.clientX<b.left||e.clientX>b.right||e.clientY<b.top||e.clientY>b.bottom)closeModal();
  }
});
drawIcons();
