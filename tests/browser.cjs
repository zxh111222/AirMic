// Use an isolated browser profile and simulated microphones; never use the user's mic.
const {chromium,webkit}=require('playwright');
const fs=require('fs'),path=require('path'),assert=require('assert/strict');
const {spawnSync}=require('child_process');
const out='.build/qa';
const type=process.argv[2]||'chrome';
const slow=process.argv.includes('--https');
const nativeUI=process.argv.includes('--native-ui');
const endpoint=fs.readFileSync(process.env.AIRMIC_TEST_UI||'.build/ui.url','utf8').trim();
const [base,key]=endpoint.split('#');
const get=async()=>await(await fetch(base+'api/state',{headers:{Authorization:'Bearer '+key}})).json();
const snap=async(page,name)=>{await page.waitForTimeout(360);await page.screenshot({path:out+'/'+type+'-'+name+'.png'})}
const seen=[];
const observe=page=>{
  page.setDefaultTimeout(9500);
  page.on('pageerror',e=>{console.error(e.message);seen.push(e.message)});
  page.on('console',m=>{if(m.type()==='error')console.error('Browser:',m.text().replace(/#[\w.-]+/g,'#…'))});
};
(async()=>{
 const w=type==='webkit';
 const browser=w?await webkit.launch({headless:true}):await chromium.launch({executablePath:process.env.CHROME_BIN,headless:true,args:['--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream','--use-file-for-fake-audio-capture='+path.resolve(out+'/test-tone.wav'),'--no-proxy-server']});
 try{
 const desktop=await browser.newContext({ignoreHTTPSErrors:true,viewport:{width:842,height:526}});
 const desk=await desktop.newPage();observe(desk);await desk.goto(endpoint);
 await desk.waitForSelector('#qrImage[src]');await snap(desk,'home');
 await desk.click('#connection');await desk.waitForSelector('#privatePane');await snap(desk,'local');
 await desk.keyboard.press('Escape');
 const ctx=await browser.newContext({ignoreHTTPSErrors:true,viewport:{width:390,height:844},isMobile:true,deviceScaleFactor:1,hasTouch:true,userAgent:w?'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1':'Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/144.0.0.0 Mobile Safari/537.36'});
 try{await ctx.grantPermissions(['microphone'])}catch(e){console.log('Permissions:',e.message)}
 const page=await ctx.newPage();observe(page);
 if(slow)await page.addInitScript(()=>{window.WebSocket=class{constructor(){setTimeout(()=>this.onerror?.(),100)}close(){}}});
 if(nativeUI)await page.addInitScript(()=>{window.AirMicNative={send(){}}});
 const initial=await get();assert(!initial.peer);
 await page.goto(initial.link);
 await page.waitForSelector('#mainButton');
 console.log('secure media',await page.evaluate(()=>[isSecureContext,!!navigator.mediaDevices?.getUserMedia,!!window.AudioWorkletNode]));
 await snap(page,nativeUI?'scan':'mobile');
 if(nativeUI){await page.evaluate(()=>airmicReceive({type:'paired',address:'192.168.1.30:47688'}));await snap(page,'paired');return}
 await page.click('#prefs');await page.click('#raw');await snap(page,'mode');await page.click('#done');
 await page.click('#mainButton');
 try{await page.waitForSelector('[data-state="live"]',{timeout:8000})}
 catch(e){console.log('phase',await page.locator('main').getAttribute('data-state'),'message',await page.locator('#message').innerText());await snap(page,'failed');throw e}
 await page.waitForTimeout(1950);
 console.log('stream',JSON.stringify((await get()).audio),await page.evaluate(()=>({transport:mic.session?'HTTPS':'WSS',source:mic.ac.sampleRate,node:mic.node.constructor.name})));
 await snap(page,'live');await snap(desk,'receiving');
 const value=await get();assert(value.audio.bytes>100000&&value.audio.peak>0.0001,'no audio');
 await desk.click('#senderMode');
 assert((await get()).peer&&await desk.isVisible('#connectedPanel')&&await desk.isHidden('#linkMode'),'active receiver interrupted');
 if(!w&&!process.env.AIRMIC_TEST_UI&&process.env.AIRMIC_TEST_ROUTE&&fs.existsSync('.build/listen')){
    const result=spawnSync('.build/listen',[initial.config.device],{encoding:'utf8'});console.log(result.stdout,result.stderr);assert.equal(result.status,0,'no returned signal');
 }
 await page.click('#mainButton');await page.waitForSelector('[data-state="paused"]');await snap(page,'paused');
 const paused=(await get()).audio;
 assert(paused.paused&&paused.peak<0.001,'pause failed');
 await page.waitForTimeout(300);assert.equal((await get()).audio.bytes,paused.bytes,'packets sent while paused');
 await page.click('#mainButton');await page.waitForTimeout(380);assert((await get()).audio.bytes>paused.bytes);
 await desk.click('#mute');await page.waitForTimeout(450);
 assert((await get()).audio.peak<.001,'receiver mute failed');await desk.click('#mute');
 await page.click('#alternative');await page.waitForTimeout(300);assert.equal((await get()).peer,'');
 await page.click('#mainButton');await page.waitForSelector('[data-state="live"]');
 await desk.waitForSelector('#end');await desk.click('#end');
 await page.waitForSelector('[data-state="idle"]',{timeout:9000});assert.notEqual((await get()).link,initial.link);
 console.log('sender released:',await page.evaluate(()=>mic===null),'errors',seen.length);assert.equal(seen.length,0);
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exit(1)});
