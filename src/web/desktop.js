'use strict';
const admin=location.hash.slice(1);
if(admin){
  try{sessionStorage.setItem('access',admin);history.replaceState(null,'',location.pathname)}catch{}
}
const key=admin||sessionStorage.getItem('access')||'';
let state,prevQR='',pendingQR=null,currentQR,apkQR,pollTimer,inRequest=false;
let gainEdit=false,gainTimer,sendMode=false,sending=null,joined=0,savedDisable=false;
let lastRefresh=0,copyTimeout,latestRequest=0,applied=0;
const graph=new LevelGraph($('sendWave'));
const receiverGraph=new LevelGraph($('receiverWave'));
const request=async(path,data)=>{
  const headers={Authorization:'Bearer '+key};
  const opts={headers,cache:'no-store'};
  if(data){
    headers['Content-Type']='application/json';
    opts.method='POST';opts.body=JSON.stringify(data);
  }
  const res=await fetch('/api/'+path,opts);
  if(!res.ok){const e=await res.json().catch(()=>({}));throw Error(e.error||'接收服务暂不可用')}
  return res;
};
async function call(action,args={}){
  const serial=++latestRequest;
  const res=await request('do',{action,...args});
  const obj=await res.json();
  if(obj.state&&serial>=applied){applied=serial;render(obj.state)}
  return obj;
}
async function act(action,args={}){
  try{return await call(action,args)}catch(err){toast(err.message,true,5000)}
}
function on(id,fn){$(id).addEventListener('click',fn)}
function setGain(value){
  $('gain').value=value;$('gain').style.setProperty('--pos',(value/2)+'%');text('gainValue',value+'%');
}
function gainChange(v){
  if(!state)return;
  setGain(v);gainEdit=true;
  clearTimeout(gainTimer);
  gainTimer=setTimeout(async()=>{
    const now=Number($('gain').value);
    await act('config',{config:{...state.config,gain:now}});
    if(Number($('gain').value)===now)gainEdit=false;
  },110);
}
async function qrCode(st){
  if(prevQR===st.link||pendingQR===st.link)return;
  const token=pendingQR=st.link;show('qrImage',false);
  try{
    const r=await request('qr'),blob=await r.blob();
    if(state.link!==token)return;
    if(currentQR)URL.revokeObjectURL(currentQR);
    currentQR=URL.createObjectURL(blob);
    $('qrImage').src=currentQR;prevQR=token;show('qrImage');
  }catch{toast('二维码加载失败，请刷新',true)}
  finally{if(pendingQR===token)pendingQR=null}
}
function alertBar(msg,button='查看设置',action=openPrefs){
  show('alert',!!msg);text('alertText',msg);text('alertFix',button);$('alertFix').onclick=action;
}
function device(st=state){
  return st?.routes?.devices?.find(d=>d.id===st.config.device);
}
function remoteReceiver(st){
  return st?.os==='darwin'&&!!st.cloud?.fixed;
}
function render(st){
  state=st;
  const cloud=st.cloud||{},overCloud=!!cloud.mode,win=st.os==='windows';
  const canReceiveRemote=remoteReceiver(st);
  for(const id of ['cloudTab','mobileNetwork','mobileRemote','cloudTrouble'])show(id,canReceiveRemote);
  const route=device(),onAir=!!st.peer,off=st.disabled,alone=!overCloud&&st.config.network==='127.0.0.1';
  const base=st.link.split('/#')[0],paused=st.audio.paused;
  const waiting=onAir&&(st.audio.ageMs>1200||st.audio.ageMs<0&&st.duration>=2)&&!paused;
  const silent=st.muted||paused||st.config.gain===0;
  const quiet=onAir&&!waiting&&!silent&&st.audio.quietMs>=4500;
  let title='扫码连接',sub='手机和电脑连接同一路由器，也可以复制链接配对';
  if(off){title='已暂停接收';sub='重新开启后，设备才能连接。'}
  else if(overCloud&&st.offline){
    title=cloud.phase==='error'?'连接未就绪':cloud.phase==='installing'?'准备连接器':cloud.phase==='checking'?'验证公网地址':'正在连接';
    sub=cloud.note||'正在启动 Cloudflare Tunnel…';
  }
  else if(st.offline){title='局域网已断开';sub=canReceiveRemote?'请检查网络，或选择跨网连接。':'请连接 Wi-Fi 或网线后重试。'}
  else if(st.testing){title='检查音频回路';sub='正在验证虚拟麦克风的输入信号。'}
  else if(onAir){
    title=waiting?'等待音频':silent?(paused?'对方已暂停':'已静音'):'正在传音';
    sub=waiting?'请检查发送端的麦克风和网络。':paused?'在发送端点「继续传音」。':silent?(st.config.gain===0?'请调高输入增益。':'取消静音后恢复声音。'):'已连接 '+st.peer;
    if(quiet)sub='暂未检测到声音，请对着麦克风说话。';
  }
  else if(!route){
    title=win?(st.routes.setup?'检查虚拟麦克风':'启用虚拟麦克风'):'设置麦克风';
    sub=win?st.routes.setup||'首次接收需要安装虚拟声卡，之后就能在其他应用里选择它':'请选择一个虚拟音频设备来接收声音。';
  }
  else if(st.muted){sub='接收端已静音，取消静音后才能传入声音。'}
  else if(overCloud)sub='使用手机流量或其他 Wi-Fi，扫码即可传音';
  text('headline',title);text('subhead',sub);
  text('hostName',st.host);
  text('networkTitle',overCloud?'跨网设置':'网络设置');
  $('connection').title=overCloud?'查看 Cloudflare 配置或关闭隧道':'选择局域网地址';
  text('lanURL',base||cloud.host||'等待连接');
  const page=sendMode?'senderMode':overCloud?'cloudTab':'near';
  if(!$(page).classList.contains('selected'))choose('mode',page);
  show('hostBar',!sendMode);
  document.body.dataset.view=page;
  text('addressTip',overCloud?'点上方地址复制完整配对链接，仅分享给自己的设备。':'在浏览器中打开此地址，输入主界面的六位配对码。');
  $('lanURL').disabled=st.offline||st.disabled;
  show('localCert',!overCloud);show('lanCert',!overCloud);
  show('pinCaption',!overCloud);show('pin',!overCloud);show('cloudBadge',overCloud);
  text('cloudLabel',cloud.mode==='quick'?'临时加密链接':cloud.host||'加密配对');
  $('rotate').title=overCloud?'更新二维码并使旧链接失效':'更新二维码与配对码';
  $('rotate').setAttribute('aria-label',overCloud?'更新配对链接':'更新配对码');
  text('deviceName',win?(route?'应用麦克风 · '+route.input:'设置虚拟麦克风'):route?.name||'选择虚拟音频设备');
  $('device').title=win&&route?'在其他应用中选择 '+route.input:'选择虚拟音频设备';
  if($('windowsMic').open)updateWinGuide();
  text('pin',st.pin.slice(0,3)+' '+st.pin.slice(3));
  const blocked=off||!route||st.offline;
  show('pairActions',!onAir&&!blocked);show('liveActions',onAir);show('offActions',!onAir&&blocked);show('sessionInfo',onAir);
  show('waitingPanel',!onAir&&!blocked);show('connectedPanel',onAir);show('offPanel',!onAir&&blocked);
  if(blocked){
    const preparing=overCloud&&st.offline&&!off&&cloud.phase!=='error';
    $('offPanel').classList.toggle('preparing',preparing);
    const setup=win&&!off&&!st.offline&&!route;
    show('detectMic',setup);
    icon('offIcon',off?'power':preparing?'refresh-cw':overCloud&&st.offline?'cloud-off':setup?'mic':'cable');
    text('offAction',off?'继续接收':preparing?'取消连接':overCloud&&st.offline?'重新连接':st.offline?'选择网络':setup?(st.routes.setup?'修复指引':'安装指引'):'查看设置');
    show('editCloud',!off&&overCloud&&cloud.phase==='error');
  }
  const powerTitle=off?'继续接收':onAir?'断开并暂停接收':'暂停接收';
  $('awake').setAttribute('aria-checked',String(!!st.awake));
  $('awake').disabled=off||sendMode;
  text('awakeHelp',st.awake?(st.os==='darwin'?'关闭窗口后保留在菜单栏。暂停接收或退出后恢复自动睡眠。':'请将窗口最小化。暂停接收或退出后恢复自动睡眠。'):'仅本次有效，屏幕可正常熄灭。暂停接收或退出后恢复。');
  text('powerLabel',powerTitle);$('power').disabled=sendMode; $('power').title=powerTitle;$('power').setAttribute('aria-label',powerTitle);$('power').setAttribute('aria-pressed',off);
  $('soundTest').disabled=onAir||!route||st.testing||testRunning;
  $('soundTest').title=onAir?'断开后可进行回路检测':'向虚拟设备发送约一秒的测试音并核对输入';
  if(!testRunning)text('testLabel',st.testing?'检测中…':'检测回路');
  if(onAir){
    text('peerIP',st.peerIP);text('duration',formatTime(st.duration));
    text('rtt',st.rtt?st.rtt+' ms':'—');text('gaps',st.audio.underruns+st.audio.skipped);
    text('buffer',st.audio.bufferMs+' ms');
    $('buffer').title='当前目标缓冲 '+(st.audio.targetMs||st.config.delay)+' ms';
  }else if(!blocked)qrCode(st);
  if($('linkMode').open&&!$('cloudPane').hidden)cloudControls();
  if(!sendMode){
    if(st.problem)alertBar(st.problem,'知道了',()=>act('clear'));
    else if(alone)alertBar('当前只有本机能访问。请连接局域网，再刷新网络列表。','刷新',()=>act('scan'));
    else if(!win&&route&&!route.isDefault)alertBar('系统输入当前为「'+(st.routes.input||'未选择')+'」，Skydive 需要使用「'+route.input+'」。','设置输入',openPrefs);
    else alertBar('');
  }else alertBar('');
  if(!gainEdit)setGain(st.config.gain);
  icon('muteIcon',st.muted?'mic-off':'mic');
  $('mute').classList.toggle('muted-icon',st.muted);$('mute').setAttribute('aria-pressed',st.muted);
  $('mute').title=st.muted?'取消静音':'静音';
  icon('peerMuteIcon',st.muted?'mic':'mic-off');text('peerMuteLabel',st.muted?'取消静音':'静音');
  const val=onAir&&!silent?st.audio.peak:0;
  if(onAir&&!sendMode)receiverGraph.push(val?Math.min(val,st.audio.rms*1.6):0);else if(receiverGraph.last){receiverGraph.clear();receiverGraph.last=0}
  text('level',Number.isFinite(db(val))?Math.round(db(val))+' dB':'−∞ dB');
  $('level').style.color=db(val)>-3?'var(--coral)':val>.0002?'var(--accent)':'';
}
async function poll(){
  clearTimeout(pollTimer);
  if(!inRequest){
    inRequest=true;
    const serial=++latestRequest;
    try{
      const res=await request('state');const st=await res.json();
      if(serial>=applied){applied=serial;render(st)}
      lastRefresh=Date.now();
    }catch(err){
      if(Date.now()-lastRefresh>2000)alertBar(err.message||'接收端暂时没有响应','重试',poll);
    }finally{inRequest=false}
  }
  pollTimer=setTimeout(poll,document.hidden?1200:state?.peer?95:540);
}
function fillPrefs(){
  const st=state,route=device(st),mac=st.os==='darwin';
  $('networkGuide').disabled=sendMode;
  text('routeLabel',mac?'虚拟音频设备':'声桥写入的播放端');
  $('routeSelect').replaceChildren(...st.routes.devices.map(d=>new Option(d.name+(d.isDefault&&mac?' · 系统默认输入':''),d.id)));
  if(!route)$('routeSelect').add(new Option('尚未找到兼容设备',''));
  $('routeSelect').value=st.config.device;
  $('lanURL').disabled=st.offline||st.disabled;
  $('delay').value=st.config.delay;
  for(const id of ['routeSelect','delay'])$(id).disabled=!!st.peer||st.testing;
  $('routeSelect').disabled||=!route;
  text('settingsNote',st.peer?'传音期间不能切换设备、网络或缓冲时长。请先断开。':st.cloud?.mode?'跨网选 80 或 120 ms 时，会按连接延迟增加起始缓冲。':'有断音时可以适当增加缓冲时间。');
  updateRouteDetails();
  fingerprints();
}
function selectedRoute(){
  return state.routes.devices.find(d=>d.id===$('routeSelect').value);
}
function updateRouteDetails(){
  const st=state,route=selectedRoute(),mac=st.os==='darwin';
  show('soundTest',!!route);show('selectInput',mac&&!!route&&!route.isDefault);
  show('driver',mac&&!route);show('winGuide',!mac);show('copyInput',!mac&&!!route);
  text('inputLabel',route?.input||'');
  if(mac){
    text('routeDesc',route?(route.isDefault?'已设为系统输入。声桥不会更改扬声器。':'当前系统输入为「'+(st.routes.input||'未选择')+'」。'):'请安装 BlackHole 2ch 后刷新设备。');
  }else{
    text('routeDesc',route?(route.isDefault?'此麦克风已是系统默认输入。扬声器保留耳机或音箱。':'在通话或录音应用里选择上方麦克风，扬声器保持原样。'):st.routes.setup||'安装 VB-CABLE 并重启电脑后，声桥将自动识别。');
  }
}
$('routeSelect').addEventListener('change',updateRouteDetails);
on('copyInput',()=>{const route=selectedRoute();if(route)copyText(route.input,'麦克风名称已复制')});
function updateWinGuide(){
  const route=device(),partial=!!state.routes.setup;
  show('winGet',!route&&!partial);show('winInstall',!route&&!partial);
  show('winEnable',partial||!!route&&!route.isDefault);
  show('winCheck',!!route);
  text('winMicName',route?.input||'CABLE Output');
  text('endpointTip',route?'播放端为 '+route.name+'，录音端为 '+route.input+'。':'播放端和录音端应属于同一条虚拟线路。');
  text('winHint',route?'已识别 '+route.name+' → '+route.input:state.routes.setup||'将手机的声音送到 Windows 应用。只用电脑发送时，无需安装驱动。');
  text('winRefresh',route?'知道了':'重新检测');
}
function windowsMic(){updateWinGuide();dialog('windowsMic')}
async function detectWindows(){
  if(!await act('scan'))return;
  if(device()){
    closeModal();
    toast('已识别虚拟麦克风 '+device().input);
  }else{
    if($('windowsMic').open)updateWinGuide();
    toast(state.routes.setup||'未检测到虚拟麦克风。请安装驱动并重启电脑。',true);
  }
}
on('winGuide',windowsMic);
on('winDownload',()=>act('driver'));
on('winSound',()=>act('sound'));
on('winPermission',()=>act('permissions'));
on('winRefresh',()=>device()?closeModal():detectWindows());
on('detectMic',detectWindows);
function fingerprints(){
  document.querySelectorAll('.fingerprint').forEach(el=>el.textContent=state.fingerprint.match(/../g).join(':'));
}
async function openPrefs(){
  if(!state)return;
  fillPrefs();prefsTab('sound');dialog('preferences');
  const res=await act('scan');
  if(res&&$('preferences').open)fillPrefs();
}
function prefsTab(pane){
  choose('prefsTabs',pane+'Tab');
  show('soundPane',pane==='sound');show('generalPane',pane==='general');
  $('preferences').querySelector('.modal-body').scrollTop=0;
}
on('soundTab',()=>prefsTab('sound'));on('generalTab',()=>prefsTab('general'));
function openGuide(tab){
  if(!state)return;
  show('skyInfo',tab==='sky');show('mobileInfo',tab==='mobile');show('troubleInfo',tab==='trouble');
  choose('guideTabs',tab+'Tab');
  const route=device();
  text('skyRoute',state.os==='windows'&&route?'在应用的麦克风列表中选择「'+route.input+'」。如果只支持默认输入，请在 Windows 声音设置中选择它。':route?'在系统声音设置的「输入」中选择「'+route.input+'」。系统输出保留原来的扬声器。':'在设置中先配置一个可用的虚拟音频设备。');
  show('continuity',state.os==='darwin');
  show('getAPK',state.apk);show('apkQR',false);
  text('apkInfo',state.apk?'安装后用 App 扫主界面配对码，可锁屏传音。':'使用发行包中的 AirMic.apk。安装后用 App 扫主界面配对码。');
  fingerprints();
  if(!$('guideDialog').open)dialog('guideDialog');
  $('guideDialog').scrollTop=0;
}
let testRunning=false;
async function doTest(){
  if(testRunning||state.peer||state.testing)return;
  if($('routeSelect').value!==state.config.device&&!await act('config',{config:formConfig()}))return;
  testRunning=true;$('soundTest').disabled=true;text('testLabel','检测中…');
  try{
    const r=await call('test');
    toast('回路正常，已从虚拟麦克风读回测试音（'+Math.round(db(r.amplitude))+' dB）。',false,5000);
  }catch(e){toast(e.message,true,6000)}
  finally{testRunning=false;render(state)}
}
function mute(){if(state)act('mute',{value:!state.muted})}
function end(){if(state?.peer)act('disconnect')}
window.airmicAction=action=>{if(action==='mute')mute();if(action==='disconnect')end()};
on('mute',mute);on('peerMute',mute);on('end',end);
on('settings',openPrefs);on('device',()=>state?.os==='windows'&&!device()?windowsMic():openPrefs());
on('soundTest',doTest);on('help',()=>openGuide('sky'));
on('install',()=>openGuide('mobile'));
on('skyTab',()=>openGuide('sky'));on('mobileTab',()=>openGuide('mobile'));on('troubleTab',()=>openGuide('trouble'));
on('rescan',async()=>{if(await act('scan')){fillPrefs();toast('已刷新网络和设备')}});
on('systemSound',()=>act('sound'));on('skySettings',()=>act('sound'));
on('driver',()=>act('driver'));on('appleHelp',()=>act('microphone'));on('micSettings',()=>act('permissions'));
on('getAPK',async()=>{
  if(!$('apkQR').hidden){show('apkQR',false);return}
  try{
    const res=await request('qr?kind=apk');const blob=await res.blob();
    if(apkQR)URL.revokeObjectURL(apkQR);apkQR=URL.createObjectURL(blob);
    $('apkImage').src=apkQR;show('apkQR');$('apkQR').scrollIntoView({block:'nearest'});
  }catch{toast('未能加载下载二维码',true)}
});
let cloudMode='fixed',cloudBusy=false,navigating=false;
function enteredHost(){return $('cloudDomain').value.trim().toLowerCase().replace(/^https:\/\//,'').replace(/\/$/,'')}
function cloudControls(){
  const c=state.cloud||{},fixed=cloudMode==='fixed',domain=enteredHost();
  const managed=fixed&&domain&&domain===c.fixed;
  const current=c.mode===cloudMode&&(!fixed||domain===c.host);
  const ready=current&&c.phase==='ready',pending=current&&['starting','checking','installing'].includes(c.phase);
  const locked=!!state.peer||state.testing||state.disabled;
  show('domainBox',fixed);
  text('cloudHeading',fixed?'固定域名':'临时地址');
  text('cloudSwitch',fixed?'改用临时地址':'改用固定域名');
  text('cloudIntro',fixed?'手机用流量或其他 Wi-Fi 即可传音，无需安装 VPN。':'无需账号，退出后地址失效。适合偶尔使用，可能受限流影响。');
  let hint=managed?'已配置本机专用隧道。暂停接收或退出后关闭。':
    fixed?'请在本机运行 Cloudflare Tunnel，将子域名指向 http://127.0.0.1:47689。':'首次使用时，声桥会按需下载并校验 Cloudflare 官方连接器。';
  if(ready)hint='已通过公网验证。请只把配对链接发给自己的设备。';
  if(current&&c.note)hint=c.note;
  if(current&&c.phase==='starting')hint='正在启动 Cloudflare Tunnel…';
  if(locked)hint=state.disabled?'请先恢复接收。':'结束传音或检测后可更换网络。';
  text('cloudHint',hint);
  $('cloudHint').dataset.tone=locked?'':ready?'ok':current&&c.phase==='error'?'bad':'';
  show('externalOrigin',fixed&&!managed&&!ready);
  $('cloudDomain').disabled=locked||cloudBusy;
  $('cloudSwitch').disabled=locked||cloudBusy;
  $('cloudConnect').disabled=locked||cloudBusy||pending||fixed&&!domain;
  text('cloudConnect',ready?'查看配对二维码':pending?'正在连接…':current&&c.phase==='error'?'重新连接':fixed?'开启跨网连接':'生成临时链接');
  show('cloudStop',!!c.mode&&!locked);
  text('cloudStop',c.phase==='error'||c.fixed!==c.host&&c.mode==='fixed'?'退出跨网接收':pending?'取消连接':'关闭隧道');
}
on('cloudSwitch',()=>{cloudMode=cloudMode==='fixed'?'quick':'fixed';cloudControls()});
$('cloudDomain').oninput=cloudControls;
$('cloudDomain').onkeydown=e=>{if(e.key==='Enter')$('cloudConnect').click()};
on('copyOrigin',()=>copyText('http://127.0.0.1:47689','已复制本机源站地址'));
on('cloudDocs',()=>act('cloudflare'));
on('cloudConnect',async()=>{
  const domain=enteredHost(),c=state.cloud||{};
  if(c.phase==='ready'&&c.mode===cloudMode&&(cloudMode==='quick'||domain===c.host)){closeModal();return}
  cloudBusy=true;cloudControls();
  try{if(await act('cloud',{mode:cloudMode,domain})){closeModal();poll()}}
  finally{cloudBusy=false;cloudControls()}
});
on('cloudStop',async()=>{if(await act('cloud-stop')){closeModal();toast('已切回局域网')}});
function fillAdapter(){
  const list=state.networks.filter(n=>n.ip!=='127.0.0.1');
  $('adapter').replaceChildren(...list.map(n=>new Option(n.ip+' · '+n.name,n.ip)));
  if(!list.length)$('adapter').add(new Option('未检测到局域网地址',''));
  if(list.some(n=>n.ip===state.config.network))$('adapter').value=state.config.network;
  $('applyNetwork').disabled=!list.length||!!state.peer||state.testing||sendMode;
  $('adapter').disabled=$('applyNetwork').disabled;
  text('networkHelp',state.peer?'断开麦克风后可更换网络。':!list.length?'请连接 Wi-Fi 或网线。':'更换地址后，原配对链接会失效。');
}
async function networking(cloud=!!state?.cloud?.mode){
  if(!state||cloud&&!remoteReceiver(state))return;
  if(sendMode){toast('请先在左侧选择接收方式。');return}
  const c=state.cloud||{};
  cloudMode=c.mode||'fixed';
  $('cloudDomain').value=c.mode==='fixed'?c.host:c.fixed||'';
  text('linkTitle',cloud?'跨网连接 · Cloudflare':'局域网设置');
  show('cloudPane',cloud);show('privatePane',!cloud);
  if(cloud)cloudControls();else fillAdapter();
  dialog('linkMode');
  if(!cloud&&await act('scan')&&$('linkMode').open&&$('cloudPane').hidden)fillAdapter();
}
on('connection',()=>networking());
on('networkGuide',()=>networking());
on('mobileNetwork',()=>networking(true));
on('scanNetwork',async()=>{if(await act('scan')){fillAdapter();toast('已刷新网络')}});
on('applyNetwork',async()=>{
  const network=$('adapter').value;if(!network)return;
  if(await act('network',{config:{...state.config,network}})){
    closeModal();toast('正在使用 '+network);
  }
});
function formConfig(){
  return {...state.config,device:$('routeSelect').value,delay:Number($('delay').value)};
}
on('selectInput',async()=>{
  if(!await act('config',{config:formConfig()}))return;
  if(await act('select')){fillPrefs();toast('已请求切换系统输入')}
});
on('applySettings',async()=>{
  if(state.peer||state.testing||await act('config',{config:formConfig()}))closeModal();
});
on('lanURL',()=>state.cloud?.mode?copyText(state.link,'已复制完整配对链接'):copyText($('lanURL').textContent,'已复制地址，打开后请填写配对码'));
on('power',async()=>{if(state&&await act('disable',{value:!state.disabled}))closeModal()});
on('awake',async()=>{
  if(!state)return;
  if(await act('awake',{value:!state.awake}))toast(state.awake?'本次接收将保持电脑唤醒':'已恢复自动睡眠');
});
on('offAction',async()=>{
  if(!state)return;
  const c=state.cloud||{};
  if(state.disabled)return act('disable',{value:false});
  if(!state.offline)return state.os==='windows'&&!device()?windowsMic():openPrefs();
  if(!c.mode)return networking(false);
  if(c.phase==='error')return act('cloud',{mode:c.mode,domain:c.host||''});
  await act('cloud-stop');
});
on('editCloud',()=>networking(true));
on('rotate',async()=>{if(await act('rotate'))toast(state.cloud?.mode?'已更新二维码，旧链接已失效':'已更换配对码，旧链接已失效')});
on('pin',()=>copyText(state.pin,'配对码已复制'));
on('copy',async()=>{
  if(await copyText(state.link,'链接已复制，请只发给自己的设备')){
    text('copyLabel','已复制');clearTimeout(copyTimeout);
    copyTimeout=setTimeout(()=>text('copyLabel','复制链接'),2100);
  }
});
$('gain').oninput=e=>gainChange(Number(e.target.value));on('gainValue',()=>gainChange(100));
window.addEventListener('focus',()=>{if(state?.os==='windows'&&!state.peer&&!sendMode)act('scan').then(()=>{if($('preferences').open&&!selectedRoute())fillPrefs()});else poll()});
document.addEventListener('visibilitychange',()=>{if(!document.hidden)poll()});

// Navigation doubles as the connection selector. Changing from sender to LAN
// must never briefly restart a paused public tunnel.
async function navigate(page){
  if(!state||navigating||cloudBusy)return;
  const send=page==='senderMode',cloud=page==='cloudTab';
  if(cloud&&!remoteReceiver(state)||send&&sendMode)return;
  if(!sendMode&&!send&&cloud===!!state.cloud?.mode){
    if(state.disabled)await act('disable',{value:false});
    else if(state.cloud?.phase==='error')networking(true);
    return;
  }
  if(state.peer||state.testing||testRunning){toast('请先断开麦克风或等待检测完成。');return}
  if(sending){toast('请先停止传音，再选择接收方式。');return}
  navigating=true;
  try{
    if(send){
      savedDisable=state.disabled;
      if(!state.disabled&&!await act('disable',{value:true}))return;
      sendMode=true;
    }else{
      if(!cloud&&state.cloud?.mode&&!await act('cloud-stop'))return;
      if(state.disabled&&(!sendMode||!savedDisable||cloud)){
        if(!await act('disable',{value:false}))return;
      }
      sendMode=false;
    }
    show('strip',!send);show('receive',!send);show('send',send);
    render(state);
    if(send){
      listMics($('micSelect'));$('destination').focus();
    }else if(cloud&&!state.cloud?.mode){
      await act('cloud',{mode:'fixed',domain:state.cloud.fixed});
    }
  }finally{navigating=false}
}
for(const id of ['near','cloudTab','senderMode'])on(id,()=>navigate(id));
function senderUI(active,joining=false){
  $('send').classList.toggle('active',active);
  show('sendSetup',!active);show('sendPreview',active);
  for(const id of ['destination','micSelect','sendVoice'])$(id).disabled=active||joining;
  $('sendStart').classList.toggle('stop',active||joining);
  text('sendStartLabel',joining?'取消连接':active?'停止传音':'开始传音');
  icon('sendStartIcon',active||joining?'square':'mic');
  show('sendPause',active);
  text('sendPauseLabel','暂停传音');icon('sendPauseIcon','pause');
  if(!active){
    text('sendTitle',joining?'正在连接…':'共享麦克风');
    text('sendStatus',joining?'连接中':'发送端');
    text('sendDesc',joining?'请允许麦克风权限，并保持接收端开启':'把这台电脑的麦克风声音传给另一台电脑');
    graph.clear();text('sendTime','00:00');text('sendLevel','−∞ dB');
  }
}
let remoteMuted=false;
function sendUpdate(event){
  switch(event.type){
    case 'joining':senderUI(false,true);break;
    case 'ready':
      joined=Date.now();remoteMuted=event.muted;
      senderUI(true);listMics($('micSelect'));
      text('sendTitle',event.host);text('sendDesc',(event.device||'本机麦克风')+' · '+(sending?.speech?16:48)+' kHz');
      text('sendStatus',event.muted?'接收端已静音':'正在传音');break;
    case 'level':graph.push(event.peak);text('sendLevel',Number.isFinite(db(event.peak))?Math.round(db(event.peak))+' dB':'−∞ dB');break;
    case 'status':remoteMuted=event.muted;text('sendStatus',sending?.paused?'已暂停':event.muted?'接收端已静音':'正在传音');break;
    case 'pause':
      text('sendPauseLabel',event.value?'继续传音':'暂停传音');icon('sendPauseIcon',event.value?'play':'pause');
      text('sendStatus',event.value?'已暂停':remoteMuted?'接收端已静音':'正在传音');
      if(event.value){graph.clear();text('sendLevel','−∞ dB')}break;
    case 'error':stopSender();show('sendError');text('sendError',event.message);break;
  }
}
function stopSender(){
  sending?.stop();sending=null;joined=0;senderUI(false);
}
on('sendStart',async()=>{
  if(sending){stopSender();return}
  const link=$('destination').value.trim();
  if(!cloudLink(link)&&!/^https:\/\/[^/]+\/#[\w-]{22}\.[\w-]{43}$/.test(link)){toast('请先粘贴接收端复制的完整配对链接。',true);$('destination').focus();return}
  show('sendError',false);
  const mic=new Microphone(sendUpdate);sending=mic;
  try{await mic.start({name:state.host,device:$('micSelect').value,mode:$('sendVoice').value,relay:{link,admin:key}})}
  catch(err){if(sending===mic)sendUpdate({type:'error',message:err.message})}
});
on('sendPause',()=>sending?.setPaused(!sending.paused));
setInterval(()=>{if(joined)text('sendTime',formatTime((Date.now()-joined)/1000))},300);
poll();
