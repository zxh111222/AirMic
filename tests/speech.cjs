// Two independent desktop services. The second has an isolated mock Chrome
// microphone fed from a known mono 48 kHz synthetic speech WAV.
const {chromium}=require('playwright');
const {spawn}=require('child_process');
const {once}=require('events');
const path=require('path'),fs=require('fs'),assert=require('assert/strict');
const out=path.resolve('.build/qa');
const publicTest=process.argv.includes('--cloud');
const endpoint=fs.readFileSync(publicTest?process.env.AIRMIC_CLOUD_UI:'.build/ui.url','utf8').trim();
const [base,key]=endpoint.split('#');
const state=async()=>await (await fetch(base+'api/state',{headers:{Authorization:'Bearer '+key}})).json();
(async()=>{
 const initial=await state();
 assert(!initial.peer);
 if(publicTest)assert(initial.cloud?.phase==='ready','need a verified, unused test tunnel');
 assert.equal(initial.config.device,process.env.AIRMIC_TEST_ROUTE);
 const other=spawn('.build/airmic',['-headless','-local-only','-port','0','-ephemeral'],{stdio:['ignore','pipe','inherit']});
 let browser,probe;
 try{
 const sender=(await once(other.stdout,'data'))[0].toString().trim();
 browser=await chromium.launch({executablePath:process.env.CHROME_BIN,headless:true,args:[
  '--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream',
  '--use-file-for-fake-audio-capture='+path.resolve(out,publicTest?'speech-cloud.wav':'speech.wav'),'--no-proxy-server'
 ]});
 const rc=await browser.newContext({viewport:{width:842,height:526}, deviceScaleFactor:2});
 const rx=await rc.newPage();
 await rx.goto(endpoint);
 await rx.waitForSelector('#qrImage[src]');
 const tc=await browser.newContext({viewport:{width:842,height:526},deviceScaleFactor:2});
 const tx=await tc.newPage();
 if(process.argv.includes('--no-dsp')||process.argv.includes('--echo-only')||process.argv.includes('--no-gain'))await tx.addInitScript(profile=>{
   // Isolate resampling and packet delivery from browser noise suppression
   // and gain control, while still using a real MediaStream capture path.
   const media=navigator.mediaDevices;
   if(!media)return;
   const gum=media.getUserMedia.bind(media);
   media.getUserMedia=constraints=>gum({...constraints,audio:{...constraints.audio,echoCancellation:profile.echo,noiseSuppression:profile.denoise,autoGainControl:false}});
 },{echo:!process.argv.includes('--no-dsp'),denoise:process.argv.includes('--no-gain')});
 await tx.goto(sender);
 await tx.waitForSelector('#qrImage[src]');
 await tx.click('#senderMode');
 await tx.waitForSelector('#destination');
 await tx.screenshot({path:path.resolve(out,'send-blank.png')});
 await tx.fill('#destination',initial.link);
 await tx.selectOption('#sendVoice',process.argv.includes('--voice')?'voice':'raw');
 probe=spawn('.build/capture-test',[process.env.AIRMIC_TEST_ROUTE,path.resolve(out,'speech.pcm')],{stdio:['ignore','pipe','inherit']});
 const result=once(probe,'exit');
 probe.stdout.on('data',d=>process.stdout.write(d));
 const started=await Promise.race([once(probe.stdout,'data'),result.then(()=>null)]);
 assert(started,'probe refused to use this device');
 await tx.click('#sendStart');
 try{await tx.waitForSelector('#send.active',{timeout:publicTest?14500:4500})}
 catch(e){console.error('Send failure:',await tx.innerText('#sendError'));throw e}
 await rx.waitForSelector('#connectedPanel');
 await rx.waitForTimeout(5700);
 if(!publicTest)await rx.screenshot({path:path.resolve(out,'speech-receive.png')});
 await rx.waitForTimeout(publicTest?7100:2800);
 const st=await state();
 assert(st.peer);
 console.log('Voice transport',st.audio);
 await tx.click('#sendStart');
 const [code]=await result;
 assert.equal(code,0);
 if(publicTest)await rx.waitForSelector('#waitingPanel',{timeout:12000});
 assert(!(await state()).peer);
 console.log('PASS, sender stopped and virtual loopback verified.');
 }finally{
   other.kill('SIGTERM');
   if(probe && probe.exitCode===null)probe.kill('SIGTERM');
   if(browser)await browser.close();
 }
})().catch(e=>{console.error(e.message);process.exitCode=1})
