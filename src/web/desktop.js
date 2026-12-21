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
function render(st){
  state=st;
  const cloud=st.cloud||{},overCloud=!!cloud.mode;
  const route=device(),onAir=!!st.peer,off=st.disabled,alone=!overCloud&&st.config.network==='127.0.0.1';
  const base=st.link.split('/#')[0],paused=st.audio.paused;
  const waiting=onAir&&(st.audio.ageMs>1200||st.audio.ageMs<0&&st.duration>=2)&&!paused;
  const silent=st.muted||paused||st.config.gain===0;
  const quiet=onAir&&!waiting&&!silent&&st.audio.quietMs>=4500;
  let title='等待连接',sub='手机扫码，或在其他电脑上打开配对链接。';
  if(off){title='已暂停接收';sub='重新开启后，设备才能连接。'}
  else if(overCloud&&st.offline){
    title=cloud.phase==='error'?'连接未就绪':cloud.phase==='installing'?'准备连接器':cloud.phase==='checking'?'验证公网地址':'正在连接';
    sub=cloud.note||'正在启动 Cloudflare Tunnel…';
  }
  else if(st.offline){title='跨网已断开';sub='重新连接 Tailscale，或切换到局域网。'}
  else if(st.testing){title='检查音频回路';sub='正在验证虚拟麦克风的输入信号。'}
  else if(onAir){
    title=waiting?'等待音频':silent?(paused?'对方已暂停':'已静音'):'正在传音';
    sub=waiting?'请检查发送端的麦克风和网络。':paused?'在发送端点「继续传音」。':silent?(st.config.gain===0?'请调高输入增益。':'取消静音后恢复声音。'):'已连接 '+st.peer;
    if(quiet)sub='暂未检测到声音，请对着麦克风说话。';
  }
  else if(!route){title='设置麦克风';sub=st.os==='windows'?'请先安装 VB-CABLE，再刷新设备。':'请选择一个虚拟音频设备来接收声音。'}
  else if(st.muted){sub='接收端已静音，取消静音后才能传入声音。'}
  else if(overCloud)sub='手机用流量或其他 Wi-Fi 扫码，即可传音。';
  text('headline',title);text('subhead',sub);
  $('dot').className='dot '+(off?'off':st.offline||silent||waiting||quiet?'muted':onAir?'live':'');
  text('hostName',st.host+'  ·  '+(overCloud?'Cloudflare':isRemote(st)?'Tailscale':'局域网'));text('lanURL',base||cloud.host||'等待连接');
  text('addressTip',overCloud?'点上方地址复制完整配对链接，仅分享给自己的设备。':'在浏览器中打开此地址，输入主界面的六位配对码。');
  $('lanURL').disabled=st.offline;
  show('localCert',!overCloud);show('lanCert',!overCloud);show('webGuide',!overCloud);
  show('pinCaption',!overCloud);show('pin',!overCloud);show('cloudBadge',overCloud);
  text('cloudLabel',cloud.mode==='quick'?'临时加密链接':cloud.host||'加密配对');
  $('rotate').title=overCloud?'更新二维码并使旧链接失效':'更新二维码与配对码';
  $('rotate').setAttribute('aria-label',overCloud?'更新配对链接':'更新配对码');
  text('deviceName',route?.name||'选择虚拟音频设备');
  text('pin',st.pin.slice(0,3)+' '+st.pin.slice(3));
  const blocked=off||!route||st.offline;
  show('pairActions',!onAir&&!blocked);show('liveActions',onAir);show('offAction',!onAir&&blocked);show('sessionInfo',onAir);
  show('waitingPanel',!onAir&&!blocked);show('connectedPanel',onAir);show('offPanel',!onAir&&blocked);
  if(blocked){
    icon('offIcon',off?'power':'cable');
    text('offAction',off?'继续接收':overCloud&&st.offline?'连接设置':st.offline?'选择网络':'查看设置');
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
  if($('webGuide').open)webGuide();
  if($('linkMode').open&&farMode==='cloud')cloudControls();
  if(!sendMode){
    if(st.problem)alertBar(st.problem,'知道了',()=>act('clear'));
    else if(alone)alertBar('当前只有本机能访问。请连接局域网，再刷新网络列表。','刷新',()=>act('scan'));
    else if(route&&!route.isDefault)alertBar('系统输入当前为「'+(st.routes.input||'未选择')+'」，Skydive 需要使用「'+route.input+'」。','设置输入',openPrefs);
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
  $('level').style.color=db(val)>-3?'var(--coral)':val>.0002?'var(--mint)':'';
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
  $('routeSelect').replaceChildren(...st.routes.devices.map(d=>new Option(d.name+(d.isDefault?' · 系统默认输入':''),d.id)));
  if(!route)$('routeSelect').add(new Option('尚未找到兼容设备',''));
  $('routeSelect').value=st.config.device;
  $('lanURL').disabled=st.offline;
  $('delay').value=st.config.delay;
  for(const id of ['routeSelect','delay'])$(id).disabled=!!st.peer||st.testing;
  $('routeSelect').disabled||=!route;
  text('settingsNote',st.peer?'传音期间不能切换设备、网络或缓冲时长。请先断开。':st.cloud?.mode?'跨网选 80 或 120 ms 时，会按连接延迟增加起始缓冲。':'有断音时可以适当增加缓冲时间。');
  show('soundTest',!!route);show('selectInput',mac&&!!route&&!route.isDefault);
  show('driver',!route);
  text('routeDesc',route?(mac?(route.isDefault?'已设为系统输入。声桥不会更改扬声器。':'当前系统输入为「'+(st.routes.input||'未选择')+'」。'):'在 Windows 的声音设置中，将「'+route.input+'」选为输入。'):(mac?'请安装 BlackHole 2ch 后刷新设备。':'请安装 VB-CABLE，重启后将 CABLE Output 设为输入。'));
  fingerprints();
}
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
  $('preferences').scrollTop=0;
}
on('soundTab',()=>prefsTab('sound'));on('generalTab',()=>prefsTab('general'));
function openGuide(tab){
  if(!state)return;
  show('skyInfo',tab==='sky');show('mobileInfo',tab==='mobile');show('troubleInfo',tab==='trouble');
  choose('guideTabs',tab+'Tab');
  const route=device();
  text('skyRoute',route?'在系统声音设置的「输入」中选择「'+route.input+'」。系统输出保留原来的扬声器。':'在设置中先配置一个可用的虚拟音频设备。');
  show('continuity',state.os==='darwin');
  show('getAPK',state.apk);show('apkQR',false);
  text('apkInfo',state.apk?'安装后用 App 扫主界面配对码，可锁屏传音。':'使用发行包中的 AirMic.apk。安装后用 App 扫主界面配对码。');
  fingerprints();
  if(!$('guideDialog').open)dialog('guideDialog');
  $('guideDialog').scrollTop=0;
}
let testRunning=false;
async function doTest(){
  if(testRunning)return;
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
on('settings',openPrefs);on('device',openPrefs);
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
function isRemote(st){return !!st?.remote}
const selectedNetwork=()=>state?.cloud?.mode?'cloud':isRemote(state);
let farMode=false,cloudMode='fixed',cloudBusy=false;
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
  let hint=managed?'声桥将启动本机专用隧道，暂停接收或退出后关闭。':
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
on('cloudTab',()=>fillAdapter('cloud'));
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
on('cloudStop',async()=>{if(await act('cloud-stop')){closeModal();toast('已停止跨网接收，恢复原网络')}});
function fillAdapter(far){
  show('cloudPane',far==='cloud');show('privatePane',far!=='cloud');
  if(far==='cloud'){farMode=far;choose('networkType','cloudTab');cloudControls();return}
  farMode=far;show('nearHelp',!far);show('farHelp',far);
  choose('networkType',far?'far':'near');
  const list=state.networks.filter(n=>!!n.remote===far&&n.ip!=='127.0.0.1');
  $('adapter').replaceChildren(...list.map(n=>new Option(n.ip+' · '+n.name,n.ip)));
  if(!list.length)$('adapter').add(new Option(far?'未检测到 Tailscale 私网地址':'未检测到局域网地址',''));
  if(list.some(n=>n.ip===state.config.network))$('adapter').value=state.config.network;
  $('applyNetwork').disabled=!list.length||!!state.peer||state.testing;
  $('adapter').disabled=$('applyNetwork').disabled;
  text('networkHelp',state.peer?'断开连接后可更换网络。':!list.length?(far?'开启 Tailscale 后刷新，选择与本机一致的 100.x 地址。':'请连接 Wi-Fi 或网线。'):far?'核对本机的 100.x 地址。音频约消耗 6 MB/分钟。':'切换网络后会更新配对链接。');
}
async function networking(far=false){
  const c=state.cloud||{};
  cloudMode=c.mode||'fixed';
  $('cloudDomain').value=c.mode==='fixed'?c.host:c.fixed||'';
  fillAdapter(far);dialog('linkMode');
  if(await act('scan')&&$('linkMode').open)fillAdapter(farMode);
}
on('connection',()=>networking(selectedNetwork()));
on('networkGuide',()=>networking(selectedNetwork()));
on('mobileNetwork',()=>networking('cloud'));
on('getTailscale',()=>act('tailscale'));
let webBusy=false,webQRURL='',webQRToken='',webDomain='',webNetwork='';
function webNote(note=''){show('webNote',!!note);text('webNote',note)}
async function webGuide(){
  if(!state||!$('webGuide').open)return;
  if(webNetwork!==state.config.network){
    webNetwork=state.config.network;webDomain='';webNote();
  }
  const ready=!!state.webLink;
  show('webReady',ready);show('webSetup',!ready);show('webConsent',!!webDomain&&!ready);
  text('webName',webDomain);
  $('checkWeb').disabled=$('enableWeb').disabled=webBusy;
  if(!ready||webQRToken===state.webLink)return;
  const desired=webQRToken=state.webLink;
  show('webQR',false);
  try{
    const res=await request('qr?kind=web');const blob=await res.blob();
    if(state.webLink!==desired)return;
    if(webQRURL)URL.revokeObjectURL(webQRURL);
    $('webQR').src=webQRURL=URL.createObjectURL(blob);show('webQR');
  }catch{webNote('二维码加载失败，请复制网页链接。')}
}
$('webGuide').addEventListener('toggle',webGuide);
async function getWeb(cert){
  if(webBusy||!state)return;
  if(state.cloud?.mode||!isRemote(state)||state.offline){networking(true);return}
  if(cert&&!webDomain)return;
  webBusy=true;
  webNote(cert?'正在获取并验证证书，可能需要一分钟…':'正在检查本机 Tailscale 地址…');
  webGuide();
  try{
    const result=await call(cert?'web-cert':'web-domain',{domain:cert?webDomain:''});
    if(result.state.config.network===state.config.network)webDomain=result.domain;
    webNote();
  }catch(e){webNote(e.message)}
  finally{webBusy=false;webGuide();poll()}
}
on('checkWeb',()=>getWeb(false));on('enableWeb',()=>getWeb(true));
on('copyWeb',()=>{if(state.webLink)copyText(state.webLink,'网页配对链接已复制，请只发给自己的设备')});
on('near',()=>fillAdapter(false));on('far',()=>fillAdapter(true));
on('scanNetwork',async()=>{if(await act('scan')){fillAdapter(farMode);toast('已刷新网络')}});
on('applyNetwork',async()=>{
  const network=$('adapter').value;if(!network)return;
  const config={...state.config,network,delay:!state.cloud?.mode&&farMode===isRemote(state)?state.config.delay:(farMode?80:40)};
  if(await act('network',{config})){closeModal();toast(farMode?'已选择 Tailscale':'已选择局域网连接')}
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
on('offAction',()=>state.disabled?act('disable',{value:false}):state.offline?networking(selectedNetwork()):openPrefs());
on('rotate',async()=>{if(await act('rotate'))toast(state.cloud?.mode?'已更新二维码，旧链接已失效':'已更换配对码，旧链接已失效')});
on('pin',()=>copyText(state.pin,'配对码已复制'));
on('copy',async()=>{
  if(await copyText(state.link,'链接已复制，请只发给自己的设备')){
    text('copyLabel','已复制');clearTimeout(copyTimeout);
    copyTimeout=setTimeout(()=>text('copyLabel','复制链接'),2100);
  }
});
$('gain').oninput=e=>gainChange(Number(e.target.value));on('gainValue',()=>gainChange(100));
window.addEventListener('focus',()=>poll());
document.addEventListener('visibilitychange',()=>{if(!document.hidden)poll()});

async function switchMode(send){
  if(!state||sendMode===send)return;
  if(send&&(state.peer||state.testing)){toast('请先结束接收或等待检测完成。',true);return}
  if(send)savedDisable=state.disabled;
  if(!send&&sending)stopSender();
  if(!await act('disable',{value:send||savedDisable}))return;
  sendMode=send;
  show('strip',!send);show('receive',!send);show('send',send);
  choose('mode',send?'senderMode':'receiverMode');
  if(send){listMics($('micSelect'));$('destination').focus()}
  render(state);
}
on('receiverMode',()=>switchMode(false));on('senderMode',()=>switchMode(true));
function senderUI(active,joining=false){
  $('send').classList.toggle('active',active);
  for(const id of ['destination','micSelect','sendVoice'])$(id).disabled=active||joining;
  $('sendStart').classList.toggle('stop',active||joining);
  text('sendStartLabel',joining?'取消连接':active?'停止传音':'开始传音');
  icon('sendStartIcon',active||joining?'square':'mic');
  show('sendPause',active);
  text('sendPauseLabel','暂停传音');
  if(!active){
    text('sendTitle',joining?'正在连接…':'共享麦克风');
    text('sendStatus',joining?'连接中':'发送端');
    text('sendDesc',joining?'请允许麦克风权限，并保持接收端开启。':'粘贴另一台电脑的配对链接。');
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
      text('sendPauseLabel',event.value?'继续传音':'暂停传音');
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
