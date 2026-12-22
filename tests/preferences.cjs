const {chromium,webkit}=require('playwright'),fs=require('fs'),assert=require('assert/strict'),cp=require('child_process');
const [url,key]=fs.readFileSync(process.env.AIRMIC_TEST_UI||'.build/ui.url','utf8').trim().split('#');
const type=process.argv[2]||'webkit';
const get=async()=>await(await fetch(url+'api/state',{headers:{Authorization:'Bearer '+key}})).json();
const headers={Authorization:'Bearer '+key, 'Content-Type':'application/json'};
const command=async data=>await(await fetch(url+'api/do',{method:'POST',headers,body:JSON.stringify(data)})).json();
const sleepAssert=()=>process.platform==='darwin'&&cp.execFileSync('/usr/bin/pmset',['-g','assertions'],{encoding:'utf8'}).split('\n').some(s=>s.includes('pid '+(process.env.AIRMIC_TEST_PID||fs.readFileSync('.build/test.pid','utf8').trim())+'(')&&s.includes('PreventUserIdleSystemSleep'));
(async()=>{
 const b=type==='webkit'?await webkit.launch({headless:true}):await chromium.launch({executablePath:process.env.CHROME_BIN,headless:true});
 try {
 const p=await b.newPage({viewport:{width:842,height:526},deviceScaleFactor:2});
 const errors=[];p.on('pageerror',e=>errors.push(e.message));
 const snap=async name=>{await p.waitForTimeout(330);await p.screenshot({path:'.build/qa/'+type+'-qa-'+name+'.png'})}
 await p.goto(url+'#'+key);
 await p.waitForSelector('#qrImage[src]');
 await snap('receiver');
 const initial=await get();assert(!initial.peer&&!initial.awake);
 await p.click('#settings');await snap('settings');await p.click('#generalTab');await snap('general');
 await p.click('#awake');await p.waitForTimeout(550);assert((await get()).awake);
 if(process.platform==='darwin')assert(sleepAssert(),'no IOPM assertion');
 await p.click('#power');await p.waitForTimeout(400);
 assert((await get()).disabled&&!(await get()).awake);
 if(process.platform==='darwin')assert(!sleepAssert(),'sleep assertion remained active');
 await p.click('#offAction');await p.waitForSelector('#qrImage[src]');
 console.log('PASS keep awake toggled, OS assertion released when idle');
 for(const selector of ['#near','#senderMode'])assert(await p.isVisible(selector),'missing direct navigation');
 assert(await p.isHidden('#cloudTab'),'unconfigured desktop must only receive on LAN');
 assert(!(await get()).cloud.mode);
 await p.click('#connection');await p.waitForSelector('#privatePane');
 if(await p.isEnabled('#applyNetwork'))await p.click('#applyNetwork');
 else await p.keyboard.press('Escape');
 await p.click('#install');
 assert(await p.isHidden('#mobileNetwork')&&await p.isHidden('#mobileRemote'));
 if(initial.apk){await p.click('#getAPK');await p.waitForSelector('#apkImage[src]');await snap('apk')}
 await p.keyboard.press('Escape');
 await p.click('#senderMode');await p.waitForSelector('#destination');await p.locator('#destination').blur();await p.waitForTimeout(1750);await snap('sender');
 await p.click('#near');
 await p.waitForSelector('#waitingPanel');
 await p.setViewportSize({width:716,height:466});await snap('min');
 await p.click('#rotate');await p.waitForTimeout(300);
 assert.notEqual(initial.link,(await get()).link);
 console.log('PASS settings, links, QR, sender and rotation');assert.deepEqual(errors,[]);
 } finally {await command({action:'awake',value:false});await command({action:'disable',value:false});await b.close()}
})().catch(e=>{console.error(e);process.exit(1)})
