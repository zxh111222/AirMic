// Render the actual interface with sample data only. No receiver, camera,
// network, microphone or stored device identities are used for documentation.
'use strict';
const {webkit,chromium}=require('playwright');
const fs=require('node:fs'), path=require('node:path'), assert=require('node:assert/strict');
const QRCode=require('qrcode');
const repository='https://github.com/zxh111222/AirMic';
const directory=process.env.AIRMIC_PREVIEWS||'docs/previews';
const web=path.resolve('src/web');
const lan='192.0.2.10';
const defaultRoute={name:'BlackHole 2ch',input:'BlackHole 2ch',id:'example',isDefault:true};
const state={
  os:'darwin',host:'Mac mini',networks:[{ip:lan,name:'en0'}],
  config:{device:'example',gain:100,delay:40,network:lan},routes:{devices:[defaultRoute],input:defaultRoute.input},
  link:'https://'+lan+':47688/#example',fingerprint:'00'.repeat(32),pin:'123456',apk:true,awake:false,
  audio:{ageMs:-1,peak:0,rms:0,bufferMs:0,targetMs:40,underruns:0,skipped:0,paused:false},
  peer:'',muted:false,disabled:false,remote:false,offline:false,testing:false,cloud:{fixed:'mic.example.com'}
};
const snap=async(page,name)=>{
  await page.evaluate(()=>document.fonts.ready);
  await page.waitForTimeout(350);
  await page.screenshot({path:path.join(directory,name+'.png'),animations:'disabled'});
};
async function wave(page,desktop){
  await page.evaluate(isDesktop=>{
    const visual=isDesktop?receiverGraph:graph;
    const data=visual.history;
    for(let i=0;i<data.length;i++){
      const x=i/data.length;
      const env=.14+.55*Math.exp(-((x-.32)**2)/.014)+.84*Math.exp(-((x-.62)**2)/.012)+.38*Math.exp(-((x-.88)**2)/.004);
      data[i]=Math.min(.95,env*(.78+.16*Math.cos(i*1.52)+.12*Math.sin(i*3.05)));
    }
    visual.draw();
  },desktop);
}
(async()=>{
  fs.mkdirSync(directory,{recursive:true});
  const qr=await QRCode.toBuffer(repository,{margin:4,scale:12,errorCorrectionLevel:'H'});
  const browser=process.argv.includes('--chrome')?await chromium.launch({headless:true,executablePath:process.env.CHROME_BIN}):await webkit.launch({headless:true});
  const errors=[],actions=[];
  const lanState=structuredClone(state);
  function resetLAN(){
    Object.assign(state,{cloud:{fixed:state.cloud.fixed},link:lanState.link,offline:false,remote:false,pin:lanState.pin,apk:true});
  }
  function setCloud(phase){
    const ready=phase==='ready';
    Object.assign(state,{cloud:{fixed:'mic.example.com',mode:'fixed',host:'mic.example.com',phase},offline:!ready,remote:true,
      link:ready?'https://mic.example.com/#example':'',pin:'',apk:false});
  }
  try{
    async function create(kind){
      const phone=kind!=='desktop';
      const ctx=await browser.newContext({viewport:phone?{width:390,height:844}:{width:860,height:554},
        deviceScaleFactor:2,locale:'zh-CN',isMobile:phone,hasTouch:phone,serviceWorkers:'block'});
      await ctx.route('**/*',async r=>{
        const url=new URL(r.request().url());
        if(url.protocol==='blob:')return r.continue();
        if(url.hostname!==lan)return r.abort();
        const name=url.pathname.slice(1)||(phone?'sender.html':'desktop.html');
        if(name==='api/state')return r.fulfill({json:state});
        if(name==='api/qr')return r.fulfill({body:qr,contentType:'image/png'});
        if(name==='api/do'){
          const cmd=r.request().postDataJSON();
          actions.push(cmd.action);
          if(cmd.action==='disable'){
            state.disabled=cmd.value;
            if(state.cloud.mode)setCloud(cmd.value?'paused':'ready');
          }
          if(cmd.action==='cloud-stop')resetLAN();
          if(cmd.action==='cloud')setCloud('ready');
          if(cmd.action==='config')state.config=cmd.config;
          return r.fulfill({json:{state}});
        }
        if(path.basename(name)!==name||!fs.existsSync(path.join(web,name)))return r.fulfill({status:404});
        return r.fulfill({path:path.join(web,name)});
      });
      const p=await ctx.newPage();
      p.on('pageerror',e=>errors.push(e.message));
      if(kind==='native')await p.addInitScript(()=>{window.AirMicNative={send(){}}});
      p.setDefaultTimeout(5000);await p.goto('https://'+lan+':47688/');
      return p;
    }
    const p=await create('desktop');
    await p.waitForFunction(()=>document.getElementById('qrImage').naturalWidth>100);
    await snap(p,'接收');
    await p.click('#settings');await snap(p,'声音设置');
    await p.click('#generalTab');await snap(p,'网络与电源');
    await p.keyboard.press('Escape');
    await p.click('#connection');await snap(p,'局域网设置');
    await p.keyboard.press('Escape');
    await p.evaluate(()=>networking(true));await snap(p,'Cloudflare');
    await p.click('#cloudSwitch');await snap(p,'临时链接');
    await p.keyboard.press('Escape');
    await p.click('#cloudTab');await p.waitForSelector('#cloudBadge');
    assert.equal(actions.at(-1),'cloud');
    assert(!await p.isVisible('#linkMode'));
    await snap(p,'公网接收');
    await p.click('#near');await p.waitForSelector('#pin');
    assert.equal(actions.at(-1),'cloud-stop');
    await p.click('#cloudTab');await p.waitForSelector('#cloudBadge');
    await p.click('#senderMode');await p.waitForSelector('#destination');
    assert.equal(state.cloud.phase,'paused');
    await p.locator('#destination').blur();await snap(p,'发送');
    const n=actions.length;
    await p.click('#near');await p.waitForSelector('#waitingPanel');
    assert.deepEqual(actions.slice(n),['cloud-stop','disable']);
    assert(!state.cloud.mode&&!state.disabled);
    setCloud('checking');await p.waitForSelector('#offActions');
    await p.click('#offAction');await p.waitForSelector('#pin');
    setCloud('error');state.cloud.note='验证未通过，请检查连接器和域名设置。';
    await p.waitForSelector('#editCloud');await p.click('#offAction');
    await p.waitForSelector('#cloudBadge');
    await p.click('#near');await p.waitForSelector('#pin');
    console.log('PASS single-click switch, pause, cancel, retry and LAN return without public restart');
    for(const [width,height] of [[716,466],[842,526],[860,554],[1180,780]]){
      await p.setViewportSize({width,height});
      const clipped=await p.evaluate(()=>['#near','#cloudTab','#senderMode','#qrBox','#copy','#install','#strip','#settings','#device'].filter(selector=>{
        const box=document.querySelector(selector).getBoundingClientRect();
        return !box.height||box.right>innerWidth+1||box.bottom>innerHeight+1||box.left<0||box.top<0;
      }));
      assert.deepEqual(clipped,[],width+' x '+height+' desktop clipping: '+clipped.join(','));
      const over=await p.evaluate(()=>document.getElementById('receive').scrollHeight-document.getElementById('receive').clientHeight);
      assert(over<=1,'receiver overflow '+width+' by '+over+'px');
    }
    await p.setViewportSize({width:860,height:554});
    Object.assign(state,{peer:'iPhone',peerIP:'192.0.2.12',duration:82,rtt:8});
    Object.assign(state.audio,{peak:.26,rms:.13,ageMs:8,bufferMs:40});
    await p.waitForSelector('#connectedPanel');
    await p.click('#cloudTab');
    assert(!state.cloud.mode && !!state.peer,'changing network must not interrupt an active microphone');
    await p.evaluate(()=>clearTimeout(pollTimer));
    await wave(p,true);await snap(p,'传音');
    Object.assign(state,structuredClone(lanState),{os:'windows',host:'Windows PC',routes:{devices:[],input:'Microphone'}});
    state.config.device='';
    const win=await create('desktop');
    await win.waitForSelector('#detectMic');
    assert(await win.isHidden('#cloudTab'),'Windows must only receive on the LAN, even with a stale Mac profile');
    await win.click('#offAction');
    await win.waitForSelector('#winDownload');await snap(win,'Windows安装');
    await win.keyboard.press('Escape');
    state.routes.setup='未启用录音端。请检查声音设置。';
    await win.waitForFunction(()=>document.getElementById('offAction').textContent==='修复指引');
    await win.click('#offAction');await win.waitForSelector('#winEnable');
    assert(await win.isHidden('#winDownload'));
    await win.keyboard.press('Escape');
    state.routes={devices:[{id:'CABLE',name:'CABLE Input',input:'CABLE Output',isDefault:false},{id:'CABLE-A',name:'CABLE-A Input',input:'CABLE-A Output',isDefault:false}],input:'Microphone'};
    state.config.device='CABLE';
    await win.click('#detectMic');await win.waitForSelector('#qrImage[src]');
    assert.match(await win.innerText('#deviceName'),/CABLE Output/);
    await win.waitForSelector('#toast.show',{state:'hidden'});await win.mouse.move(1,1);await snap(win,'Windows接收');
    await win.click('#device');await win.waitForSelector('#copyInput');await snap(win,'Windows声音');
    for(const [width,height] of [[716,466],[860,554]]){
      await win.setViewportSize({width,height});
      assert(await win.evaluate(()=>{
        const b=document.getElementById('applySettings').getBoundingClientRect();
        const d=document.getElementById('preferences').getBoundingClientRect();
        return b.bottom<=d.bottom&&b.top>=d.top&&d.bottom<=innerHeight;
      }),'settings action clipped '+width);
    }
    await win.selectOption('#routeSelect','CABLE-A');
    assert.equal(await win.innerText('#inputLabel'),'CABLE-A Output');
    await win.click('#applySettings');await win.waitForFunction(()=>document.getElementById('deviceName').textContent.includes('CABLE-A Output'));
    console.log('PASS Windows first-run instructions, partial driver, device scan and app microphone selection');
    await win.close();
    await p.close();
        const phone=await create('native');
    await phone.waitForSelector('#mainButton');await snap(phone,'安卓配对');
    await phone.evaluate(()=>{airmicReceive({type:'paired',address:location.host});airmicReceive({type:'ready',host:'Mac mini',since:Date.now()-82000});airmicReceive({type:'status',rtt:8})});
    await wave(phone,false);await snap(phone,'安卓传音');
    const site=await create('web');
    await site.evaluate(()=>{manual=false;sync()});
    await snap(site,'手机网页');
    for(const [width,height] of [[320,568],[375,667],[390,844],[430,932],[844,390]]){
      for(const target of [site,phone]){
        await target.setViewportSize({width,height});
        const overflow=await target.evaluate(()=>{
          const root=document.getElementById('mobile');
          const bad=Array.from(root.querySelectorAll('button:not([hidden])')).filter(b=>{
            const rect=b.getBoundingClientRect();
            return rect.height&&(rect.bottom>innerHeight+1||rect.left<0||rect.right>innerWidth+1||rect.top<0);
          }).map(b=>b.id);
          if(root.scrollWidth>innerWidth+1||root.scrollHeight>innerHeight+1)bad.push('page');
          return bad;
        });
        assert.deepEqual(overflow,[],width+' x '+height+' mobile clipping: '+overflow.join(','));
      }
    }
    assert.deepEqual(errors,[]);
    console.log('Rendered 15 previews with sample data. QR destination',repository);
  }finally{await browser.close()}
})().catch(e=>{console.error(e.message);process.exitCode=1});
