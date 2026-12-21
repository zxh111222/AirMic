// Render the actual interface with sample data only. No receiver, camera,
// network, microphone or stored device identities are used for documentation.
'use strict';
const {webkit}=require('playwright');
const fs=require('node:fs'), path=require('node:path'), assert=require('node:assert/strict');
const QRCode=require('qrcode');
const repository='https://github.com/zxh111222/AirMic';
const directory='docs/previews';
const web=path.resolve('src/web');
const lan='192.0.2.10';
const remote='100.72.20.8';
const defaultRoute={name:'BlackHole 2ch',input:'BlackHole 2ch',id:'example',isDefault:true};
const state={
  os:'darwin',host:'Mac mini',networks:[{ip:lan,name:'en0',remote:false},{ip:remote,name:'Tailscale',remote:true}],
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
  const browser=await webkit.launch({headless:true});
  const errors=[];
  try{
    async function create(kind){
      const phone=kind!=='desktop';
      const ctx=await browser.newContext({viewport:phone?{width:390,height:844}:{width:842,height:526},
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
          if(cmd.action==='disable')state.disabled=cmd.value;
          return r.fulfill({json:{state}});
        }
        if(path.basename(name)!==name||!fs.existsSync(path.join(web,name)))return r.fulfill({status:404});
        return r.fulfill({path:path.join(web,name)});
      });
      const p=await ctx.newPage();
      p.on('pageerror',e=>errors.push(e.message));
      if(kind==='native')await p.addInitScript(()=>{window.AirMicNative={send(){}}});
      await p.goto('https://'+lan+':47688/');
      return p;
    }
    const p=await create('desktop');
    await p.waitForFunction(()=>document.getElementById('qrImage').naturalWidth>100);
    await snap(p,'接收');
    await p.click('#settings');await snap(p,'声音设置');
    await p.click('#generalTab');await snap(p,'网络与电源');
    await p.keyboard.press('Escape');
    await p.click('#connection');await p.click('#far');await snap(p,'跨网');
    await p.click('#cloudTab');await snap(p,'Cloudflare');
    await p.click('#cloudSwitch');await snap(p,'临时链接');
    await p.keyboard.press('Escape');
    const previous={cloud:state.cloud,link:state.link,pin:state.pin,remote:state.remote,apk:state.apk};
    Object.assign(state,{cloud:{fixed:'mic.example.com',mode:'fixed',host:'mic.example.com',phase:'ready'},link:'https://mic.example.com/#example',pin:'',remote:true,apk:false});
    await p.waitForSelector('#cloudBadge');await snap(p,'公网接收');
    Object.assign(state,previous);await p.waitForSelector('#pin');
    await p.click('#senderMode');await p.waitForSelector('#destination');
    await p.locator('#destination').blur();await snap(p,'发送');
    await p.click('#receiverMode');
    await p.waitForSelector('#waitingPanel');
    Object.assign(state,{peer:'iPhone',peerIP:'192.0.2.12',duration:82,rtt:8});
    Object.assign(state.audio,{peak:.26,rms:.13,ageMs:8,bufferMs:40});
    await p.waitForSelector('#connectedPanel');
    await p.evaluate(()=>clearTimeout(pollTimer));
    await wave(p,true);await snap(p,'传音');
    const phone=await create('native');
    await phone.waitForSelector('#mainButton');await snap(phone,'安卓配对');
    await phone.evaluate(()=>{airmicReceive({type:'paired',address:location.host});airmicReceive({type:'ready',host:'Mac mini',since:Date.now()-82000});airmicReceive({type:'status',rtt:8})});
    await wave(phone,false);await snap(phone,'安卓传音');
    const site=await create('web');
    await site.evaluate(()=>{manual=false;sync()});
    await snap(site,'手机网页');
    assert.deepEqual(errors,[]);
    console.log('Rendered 12 previews with sample data. QR destination',repository);
  }finally{await browser.close()}
})().catch(e=>{console.error(e.message);process.exitCode=1});
