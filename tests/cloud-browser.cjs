// Opt in by providing AIRMIC_CLOUD_UI, a private file containing the local
// --headless control URL. Uses the dedicated fixed tunnel and synthetic audio.
// Does not log hostnames, credentials, live links or any QR code.
const fs=require('fs'),path=require('path'),assert=require('assert/strict');
const {chromium,webkit}=require('playwright');
const type=process.argv[2]||'chrome',isWebKit=type==='webkit';
const voice=process.argv.includes('--voice');
const control=fs.readFileSync(process.env.AIRMIC_CLOUD_UI,'utf8').trim();
const [base,key]=control.split('#');
const headers={Authorization:'Bearer '+key,'Content-Type':'application/json'};
const get=async()=>await(await fetch(base+'api/state',{headers})).json();
const command=async data=>await(await fetch(base+'api/do',{method:'POST',headers,body:JSON.stringify(data)})).json();
const wait=ms=>new Promise(r=>setTimeout(r,ms));
async function until(cond,ms=7000){
  const limit=Date.now()+ms;
  do{
    const s=await get();
    if(cond(s))return s;
    if(s.cloud.phase==='error')throw Error(s.cloud.note);
    await wait(180);
  }while(Date.now()<limit);
  const state=await get();
  throw Error('Receiver condition timeout: '+cond.toString()+' | '+JSON.stringify({connected:!!state.peer,audio:state.audio,rtt:state.rtt}));
}
const scrub=s=>String(s).replace(/(?:https?|wss?):\/\/[^\s]+/g,'[URL]').replace(/[\w-]{22,}/g,'[…]');
async function run(){
  const before=await get();
  assert(before.cloud.fixed&&before.config.device===process.env.AIRMIC_TEST_ROUTE&&!before.peer,'Require idle dedicated test receiver and virtual device');
  const browser=isWebKit?await webkit.launch({headless:true}):await chromium.launch({executablePath:process.env.CHROME_BIN,headless:true,args:['--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream','--use-file-for-fake-audio-capture='+path.resolve('.build/qa/test-tone.wav'),'--no-proxy-server']});
  const errors=[];
  const observe=p=>{
    p.on('pageerror',e=>{errors.push(scrub(e.message));console.log('Page error',scrub(e.message))});
    p.on('response',r=>{if(r.status()>=400)console.log('HTTP result',new URL(r.url()).pathname,r.status())});
    p.setDefaultTimeout(18000);
  };
  try{
    const desk=await browser.newPage({viewport:{width:842,height:526}});
    observe(desk);
    await desk.goto(control);
    await desk.waitForSelector('#connection');
    if(!before.cloud.mode){
      await desk.click('#cloudTab');
      assert(await desk.isHidden('#linkMode'),'configured tunnel should start in one click');
    }
    const current=await until(s=>s.cloud.phase==='ready',99000);
    assert(current.link.includes('/#am1.')&&!current.pin&&!current.apk,'unprotected entry point');
    await desk.waitForSelector('#cloudBadge');await desk.waitForSelector('#qrImage[src]');
    await desk.click('#connection');
    assert(await desk.inputValue('#cloudDomain')===before.cloud.fixed,'profile not loaded');
    await desk.click('#cloudSwitch');assert(await desk.isHidden('#domainBox'));
    await desk.click('#cloudSwitch');await desk.click('#cloudConnect');
    assert(await desk.isHidden('#pin'));
    console.log('PASS desktop UI and verified public address');
    const ctx=await browser.newContext({viewport:{width:390,height:844},isMobile:true,hasTouch:true,userAgent:isWebKit?'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1':'Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Mobile Safari/537.36'});
    await ctx.grantPermissions(['microphone']);
    const p=await ctx.newPage();observe(p);
    const [url,secret]=current.link.split('#');
    let leaked=false,bridge=false,downgrade=false,audioFrames=0;
    p.on('request',r=>{if(r.url().includes(secret.slice(4))||r.postData()?.includes(secret.slice(4)))leaked=true;if(new URL(r.url()).pathname.startsWith('/audio'))downgrade=true});
    p.on('websocket',ws=>{
      if(new URL(ws.url()).pathname==='/bridge')bridge=true;else downgrade=true;
      ws.on('framesent',f=>{
        if(typeof f.payload==='string'||f.payload.includes(secret.slice(4)))leaked=true;
        if(f.payload.length===(voice?640:1920)+17)audioFrames++;
      });
    });
    await p.goto(url);
    await p.waitForSelector('#mainButton');
    assert(await p.isHidden('#manual')&&await p.innerText('#mainLabel')==='粘贴配对链接','naked domain must require full pairing');
    await p.click('#mainButton');await p.fill('#linkField',current.link);await p.click('#pair');
    assert(await p.innerText('#mainLabel')==='开始传音');
    await p.reload();
    assert(await p.innerText('#mainLabel')==='开始传音');
    await p.goto(current.link);await p.waitForTimeout(300);
    assert(await p.evaluate(()=>!location.hash&&isSecureContext&&!!crypto.subtle),'public page security');
    await p.click('#prefs');await p.click(voice?'#voice':'#raw');
    assert((await p.innerText('#audioFormat')).includes(voice?'16 kHz':'48 kHz'));
    await p.click('#done');
    await p.click('#mainButton');
    try{await p.waitForSelector('[data-state="live"]',{timeout:15000})}
    catch(e){console.log('Sender error',scrub(await p.innerText('#message')));throw e}
    const received=await until(s=>s.audio.bytes>95000&&s.audio.peak>.0001&&s.rtt>0,13000);
    console.log('PASS',type,voice?'16 kHz':'48 kHz','output bytes',received.audio.bytes,'round trip ms',received.rtt,'peak',received.audio.peak.toFixed(3),'underruns',received.audio.underruns,'skipped',received.audio.skipped);
    await p.click('#mainButton');
    const paused=await until(s=>s.audio.paused&&s.audio.peak===0);
    await wait(420);assert.equal((await get()).audio.bytes,paused.audio.bytes);
    await p.click('#mainButton');await until(s=>!s.audio.paused&&s.audio.bytes>paused.audio.bytes);
    await desk.click('#mute');await until(s=>s.muted&&s.audio.peak===0);
    await desk.click('#mute');await until(s=>!s.muted);
    await p.click('#alternative');await until(s=>!s.peer);
    await p.click('#mainButton');await p.waitForSelector('[data-state="live"]');
    await desk.click('#end');await until(s=>!s.peer&&s.link!==current.link);
    await p.waitForSelector('[data-state="idle"]');
    await p.click('#mainButton');await p.waitForSelector('#message');
    assert(!(await get()).peer&&await p.isHidden('#manual'),'old key or downgrade allowed');
    assert(!leaked&&!downgrade&&bridge,'secret leak, fallback or non-encrypted frames');
    assert(audioFrames>45,'PCM frame length did not match selected quality');
    assert.equal(errors.length,0);
    console.log('PASS pause/resume, mute, reconnect, key rotation and no PIN downgrade');
  }finally{
    if((await get()).peer)await command({action:'disconnect'});
    if((await get()).muted)await command({action:'mute',value:false});
    await browser.close();
  }
}
run().catch(err=>{console.error(scrub(err.message));process.exitCode=1});
