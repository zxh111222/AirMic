'use strict';
const android=window.AirMicNative?.send?window.AirMicNative:null;
const ios=window.webkit?.messageHandlers?.airmic;
const native=!!(android||ios);
const cloudPage=!native&&!!document.querySelector('meta[name="airmic-network"][content="cloud"]');
const dispatch=(type,args={})=>{
  const payload={type,...args};
  if(android)android.send(JSON.stringify(payload));
  else if(ios)ios.postMessage(payload);
};
const graph=new LevelGraph($('wave'));
let target='',token='',mic=null,phase='idle',mode='voice',host='',since=0;
let remoteMute=false,interrupted=false,rtt=0,manual=false,warning='',repair=false;
const active=()=>phase==='live'||phase==='paused';
function localName(){
  const ua=navigator.userAgent;
  if(/iPhone/.test(ua))return 'iPhone';
  if(/iPad/.test(ua)||/Macintosh/.test(ua)&&navigator.maxTouchPoints>1)return 'iPad';
  if(/Android/.test(ua))return 'Android';
  if(/Windows/.test(ua))return 'Windows PC';
  if(/Mac/.test(ua))return 'Mac';
  return '浏览器麦克风';
}
function preference(value){
  mode=value;
  const speech=mode==='voice'&&(cloudPage||native&&target&&!target.includes(':'));
  choose('modeChoice',value);
  text('selectedMode',value==='voice'?'清晰人声':'原声');
  text('modeDetail',active()||phase==='joining'?'停止传音后可更改模式。':speech?'优先保留说话声，跨网流量约为原声的三分之一。':value==='voice'?'使用设备支持的人声降噪与回声消除功能。':'关闭可控的语音处理，保留环境声。');
  text('audioFormat',(speech?'16':'48')+' kHz · 16 bit · 单声道');
  try{localStorage.setItem('micMode',value)}catch{}
}
function sync(){
  const live=active(),joining=phase==='joining',paused=phase==='paused';
  const start=!!target;
  $('mobile').dataset.state=phase;
  text('target',host||target||'');
  show('targetRow',start);
  $('mobile').classList.toggle('active',live);
  $('mobile').classList.toggle('manual',manual&&!live&&!joining);
  $('targetDot').className='dot'+(paused||remoteMute?' muted':!start?' off':live?' live':'');
  let heading=start?(manual?'输入配对码':'准备就绪'):'连接电脑';
  let detail=start?(manual?'配对后即可使用手机麦克风':'轻点麦克风，把声音传给电脑'):'在电脑上选择「局域网」或「跨网连接」';
  let glyphName=start?'mic':'scan-line',label=start?'开始传音':'扫码配对';
  if(cloudPage&&!start){
    detail='用相机扫描电脑上的二维码，或粘贴完整链接';
    glyphName='link-2';label='粘贴配对链接';
  }
  if(warning&&native&&start){
    heading='等待重试';detail='点按麦克风重试，或更换电脑';label='重新连接';
  }
  if(warning&&native&&!start)heading='重新配对';
  if(joining){heading='正在连接';detail='正在准备麦克风和加密连接';glyphName='x';label='取消'}
  if(live){
    heading=paused?'已暂停':interrupted?'采集中断':remoteMute?'电脑已静音':'正在传音';
    detail=paused?'麦克风声音已暂停发送':interrupted?'请保持页面在前台，或停止后重试':remoteMute?'请在电脑端取消静音':native?'锁屏后可以继续传音':'请保持页面在前台';
    glyphName=paused?'play':'pause';label=paused?'继续传音':'暂停传音';
  }
  text('heading',heading);text('description',detail);icon('mainGlyph',glyphName);
  $('mainButton').setAttribute('aria-label',label);
  text('mainLabel',label);
  show('alternative',!joining&&(native||live));
  text('alternativeLabel',live?'停止传音':start?'更换电脑':'粘贴配对链接');
  icon('alternativeIcon',live?'square':start?'refresh-cw':'link-2');
  show('progress',live);show('manual',manual&&!live&&!joining);
  if(!live||paused)graph.clear();
  text('message',warning);show('message',!!warning);
  text('address',target||'尚未配对');
  text('statusNote',live?(rtt>0?rtt+' ms 往返':'已加密'):'加密传输');
  text('latency',rtt>0?rtt+' ms':'测量中');
  show('stats',live);show('micChoice',!native);
  show('move',!live&&!joining&&(native?!!target:!!token));
  text('moveLabel',native||cloudPage?'断开配对':'改用六位配对码');
  for(const key of ['voice','raw','micInput'])$(key).disabled=live||joining;
  if(native)text('privacy','点按开始后才会使用麦克风。声桥不保存录音。允许后台传音时，锁屏后也会继续占用麦克风，使用完请点停止。');
  if(live)text('time',formatTime(Math.max(0,(Date.now()-since)/1000)));
}
function receive(e){
  if(!e?.type)return;
  switch(e.type){
    case 'paired':
      reset();target=e.address||'';if(!repair||target)warning='';repair=false;manual=false;
      if($('linkDialog').open)closeModal();
      $('linkField').value='';break;
    case 'joining':phase='joining';warning='';break;
    case 'ready':
      host=e.host||target;phase=e.paused?'paused':'live';
      remoteMute=!!e.muted;warning='';since=e.since||Date.now();
      if(e.address)target=e.address;
      if(e.mode)preference(e.mode);
      if(!native)listMics($('micInput'));
      break;
    case 'level':
      if(phase==='live')graph.push(Number(e.peak)||0);
      return;
    case 'status':
      remoteMute=!!e.muted;rtt=e.rtt||0;break;
    case 'interrupted':
      interrupted=e.value;break;
    case 'pause':
      phase=e.value?'paused':'live';interrupted=false;break;
    case 'error':
      if($('linkDialog').open){text('linkError',e.message);show('linkError');return}
      warning=e.message||'连接失败，请重试。';
      if(!native&&/过期|失效|配对码/.test(warning))forgetLink();
      reset();break;
    case 'stopped':
      warning=e.message||'';reset();break;
    default:return;
  }
  if(native&&target&&!active()&&/配对链接已失效|证书.*(失败|不匹配)|请重新扫描接收端/.test(warning)){
    target='';repair=true;dispatch('forget');
  }
  sync();
}
window.airmicReceive=receive;
function forgetLink(){
  token='';manual=!cloudPage;$('code').value='';
  if(cloudPage)target='';
  try{sessionStorage.removeItem(cloudPage?'cloudPair':'pairToken')}catch{}
}
function pairCloud(pair){
  target=pair.host;token=pair.key;manual=false;warning='';
  try{sessionStorage.setItem('cloudPair',token)}catch{}
}
function reset(){
  mic?.stop();mic=null;phase='idle';remoteMute=false;rtt=0;interrupted=false;since=0;host='';
}
function stop(){
  if(native)dispatch('stop');
  warning='';reset();sync();
}
async function mainAction(){
  if(phase==='joining'){stop();return}
  if(active()){
    if(native)dispatch('pause',{value:phase!=='paused'});
    else await mic?.setPaused(phase!=='paused');
    return;
  }
  warning='';
  if(!target&&native){dispatch('scan');return}
  if(cloudPage&&!token){show('linkError',false);dialog('linkDialog');return}
  if(manual&&!/^\d{6}$/.test($('code').value)){
    warning='请先输入电脑上的六位配对码。';sync();$('code').focus();return;
  }
  if(native){receive({type:'joining'});dispatch('start',{mode});return}
  const current=new Microphone(receive);mic=current;
  try{await current.start({mode,device:$('micInput').value,name:localName(),token:cloudPage?'':token,cloudKey:cloudPage?token:'',pin:manual?$('code').value:''})}
  catch(e){if(current===mic)receive({type:'error',message:e.message})}
}
function pasted(){
  const link=$('linkField').value.trim();
  const pair=cloudLink(link);
  if(cloudPage){
    if(!pair||pair.host!==location.host){
      show('linkError');text('linkError','请粘贴当前域名的完整配对链接，或重新扫码。');return;
    }
    pairCloud(pair);$('linkField').value='';closeModal();sync();return;
  }
  if(!pair&&!/^https:\/\/(?:\d{1,3}\.){3}\d{1,3}:\d{4,5}\/#[\w-]{22}\.[\w-]{43}$/.test(link)){
    show('linkError');text('linkError','请粘贴接收端复制的完整配对链接。');return;
  }
  dispatch('link',{link});
}
$('mainLabel').onclick=$('mainButton').onclick=mainAction;
$('prefs').onclick=$('modeButton').onclick=()=>{
  if(!native)listMics($('micInput'));
  preference(mode);dialog('audioPreferences');
};
$('raw').onclick=()=>preference('raw');$('voice').onclick=()=>preference('voice');
$('move').onclick=()=>{
  closeModal();
  if(native)dispatch('forget');
  else{forgetLink();warning='';sync();if(!cloudPage)$('code').focus()}
};
$('alternative').onclick=()=>{
  if(active())return stop();
  if(target){dispatch('forget');return}
  show('linkError',false);dialog('linkDialog');
};
$('pair').onclick=pasted;
$('code').oninput=e=>{e.target.value=e.target.value.replace(/\D/g,'').slice(0,6)};
$('code').onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();e.target.blur();mainAction()}};
setInterval(()=>{if(active()&&since)text('time',formatTime(Math.max(0,(Date.now()-since)/1000)))},300);
try{mode=localStorage.getItem('micMode')==='raw'?'raw':'voice'}catch{}
preference(mode);
if(native){
  sync();dispatch('init');
}else{
  const fragment=location.hash.slice(1);
  if(cloudPage){
    let restored='';
    if(!fragment)try{restored=sessionStorage.getItem('cloudPair')||''}catch{}
    const pair=cloudLink(location.origin+'/#'+(fragment||'am1.'+restored));
    if(pair)pairCloud(pair);else forgetLink();
    try{history.replaceState(null,'',location.pathname)}catch{}
    window.addEventListener('hashchange',()=>{
      const next=cloudLink(location.origin+'/'+location.hash);
      try{history.replaceState(null,'',location.pathname)}catch{}
      if(next&&!active()&&phase!=='joining'){pairCloud(next);sync()}
    });
  }else if(/^[\w-]{22}\.[\w-]{43}$/.test(fragment)){
    token=fragment.split('.')[0];
    try{sessionStorage.setItem('pairToken',token);history.replaceState(null,'',location.pathname)}catch{}
  }else if(!fragment){try{token=sessionStorage.getItem('pairToken')||''}catch{}}
  if(!cloudPage){target=location.host;manual=!token}
  if(!window.isSecureContext||!navigator.mediaDevices?.getUserMedia){
    warning='当前浏览器不允许采音。请用系统浏览器打开 HTTPS 地址，或使用原生 App。';
  }
  window.addEventListener('pageshow',e=>{if(e.persisted){reset();sync()}});
  sync();
}
