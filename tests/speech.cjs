// Two independent desktop services. The second has an isolated mock Chrome
// microphone fed from a known mono 48 kHz synthetic speech WAV.
const {chromium}=require('playwright');
const {spawn}=require('child_process');
const {once}=require('events');
const path=require('path'),fs=require('fs'),assert=require('assert/strict');
const out=path.resolve('.build/qa');
const endpoint=fs.readFileSync('.build/ui.url','utf8').trim();
const [base,key]=endpoint.split('#');
const state=async()=>await (await fetch(base+'api/state',{headers:{Authorization:'Bearer '+key}})).json();
(async()=>{
 const initial=await state();
 assert(!initial.peer);
 assert.equal(initial.config.device,process.env.AIRMIC_TEST_ROUTE);
 const other=spawn('.build/airmic',['-headless','-local-only','-port','0','-ephemeral'],{stdio:['ignore','pipe','inherit']});
 let browser,probe;
 try{
 const sender=(await once(other.stdout,'data'))[0].toString().trim();
 browser=await chromium.launch({executablePath:process.env.CHROME_BIN,headless:true,args:[
  '--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream',
  '--use-file-for-fake-audio-capture='+path.resolve(out,'speech.wav'),'--no-proxy-server'
 ]});
 const rc=await browser.newContext({viewport:{width:842,height:526}, deviceScaleFactor:2});
 const rx=await rc.newPage();
 await rx.goto(endpoint);
 await rx.waitForSelector('#qrImage[src]');
 const tc=await browser.newContext({viewport:{width:842,height:526},deviceScaleFactor:2});
 const tx=await tc.newPage();
 await tx.goto(sender);
 await tx.waitForSelector('#qrImage[src]');
 await tx.click('#senderMode');
 await tx.waitForSelector('#destination');
 await tx.screenshot({path:path.resolve(out,'send-blank.png')});
 await tx.fill('#destination',initial.link);
 await tx.selectOption('#sendVoice','raw');
 probe=spawn('.build/capture-test',[process.env.AIRMIC_TEST_ROUTE,path.resolve(out,'speech.pcm')],{stdio:['ignore','pipe','inherit']});
 const result=once(probe,'exit');
 probe.stdout.on('data',d=>process.stdout.write(d));
 const started=await Promise.race([once(probe.stdout,'data'),result.then(()=>null)]);
 assert(started,'probe refused to use this device');
 await tx.click('#sendStart');
 await tx.waitForSelector('#send.active',{timeout:4500});
 await rx.waitForSelector('#connectedPanel');
 await rx.waitForTimeout(5700);
 await rx.screenshot({path:path.resolve(out,'speech-receive.png')});
 await rx.waitForTimeout(2800);
 const st=await state();
 assert(st.peer);
 console.log('Voice transport',st.audio);
 await tx.click('#sendStart');
 const [code]=await result;
 assert.equal(code,0);
 assert(!(await state()).peer);
 console.log('PASS, sender stopped and virtual loopback verified.');
 }finally{
   other.kill('SIGTERM');
   if(probe && probe.exitCode===null)probe.kill('SIGTERM');
   if(browser)await browser.close();
 }
})().catch(e=>{console.error(e.message);process.exitCode=1})
