// Verify the signed Mac bundle in an isolated instance, with no settings
// changes, recording, logging of pair links or modifications to system trust.
'use strict';
const {spawn}=require('node:child_process');
const {once}=require('node:events');
const {readFileSync}=require('node:fs');
const {X509Certificate,createHash}=require('node:crypto');
const tls=require('node:tls'),https=require('node:https');
const {PNG}=require('pngjs');
const {RGBLuminanceSource,QRCodeReader,HybridBinarizer,BinaryBitmap,DecodeHintType}=require('@zxing/library');
const assert=require('node:assert/strict');
const exe=process.argv[2]||'release/声桥 AirMic.app/Contents/MacOS/AirMic';

function decode(png){
  const {width,height,data}=PNG.sync.read(png);
  const pixels=new Uint8ClampedArray(width*height);
  for(let i=0;i<pixels.length;i++)pixels[i]=data[4*i+1];
  const src=new RGBLuminanceSource(pixels,width,height);
  // The input here is the exact square PNG, not a camera image. Tell ZXing
  // to read the whole symbol instead of searching the image for candidates.
  return new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(src)),
    new Map([[DecodeHintType.PURE_BARCODE,true]])).getText();
}

async function fetchLeaf(url,expected){
  // Inspect a fresh TLS handshake only. Verify the pin before sending HTTP.
  const socket=tls.connect({host:url.hostname,port:Number(url.port),rejectUnauthorized:false});
  socket.setTimeout(3500,()=>socket.destroy(new Error('TLS timeout')));
  try{
    await once(socket,'secureConnect');
    const raw=socket.getPeerCertificate().raw;
    assert(createHash('sha256').update(raw).digest('base64url')===expected,'Unrecognized receiver certificate');
    const leaf=new X509Certificate(raw);
    assert(!leaf.ca && leaf.checkIP(url.hostname),'Wrong certificate usage');
    return leaf.toString();
  } finally {socket.destroy()}
}
function request(url,ca){
  return new Promise((resolve,reject)=>{
    const req=https.get(url,{ca,agent:false,rejectUnauthorized:true,timeout:4500},r=>{
      const chunks=[];
      r.on('data',chunk=>chunks.push(chunk));
      r.once('error',reject);
      r.on('end',()=>resolve({code:r.statusCode,data:Buffer.concat(chunks),mime:r.headers['content-type']}));
    });
    req.on('timeout',()=>req.destroy(new Error('HTTPS timeout')));
    req.once('error',reject);
  });
}
(async()=>{
  const app=spawn(exe,['--ephemeral','--headless','--port','0'],{stdio:['ignore','pipe','inherit']});
  const exited=once(app,'exit');
  const timer=setTimeout(()=>app.kill('SIGTERM'),18000);
  try{
    const line=await Promise.race([once(app.stdout,'data'),exited.then(()=>null)]);
    assert(line,'App did not launch');
    const [base,secret]=line[0].toString().trim().split('#');
    const get=async path=>{
      const res=await fetch(base+path,{headers:{Authorization:'Bearer '+secret}});
      assert.equal(res.status,200);
      return Buffer.from(await res.arrayBuffer());
    };
    const state=JSON.parse(await get('api/state'));
    assert(state.apk && !state.peer && !state.disabled && !state.offline);
    assert.equal((await fetch(base+'api/state')).status,401);
    const pair=decode(await get('api/qr'));
    const apk=decode(await get('api/qr?kind=apk'));
    assert(pair===state.link,'Pair QR does not match the current link');
    const url=new URL(pair);
    assert(apk===url.origin+'/android.apk','APK QR must exclude all credentials');
    const ca=await fetchLeaf(url,url.hash.split('.')[1]);
    const site=await request(url.origin+'/',ca);
    assert.equal(site.code,200);
    assert(site.data.toString().includes('id="mobile"'));
    for(const path of ['/api/state','/desktop.html']){
      assert.equal((await request(url.origin+path,ca)).code,404);
    }
    const file=await request(apk,ca);
    assert.equal(file.code,200);
    assert.equal(file.mime,'application/vnd.android.package-archive');
    assert(file.data.equals(readFileSync('release/AirMic.apk')),'Mismatched Android APK');
    console.log('PASS · decoded both QR images · verified pinned HTTPS · mobile page · control isolation · APK bytes',file.data.length);
  }finally{
    clearTimeout(timer);
    if(app.exitCode===null)app.kill('SIGTERM');
    await exited;
  }
})().catch(e=>{console.error(e.name,e.message);process.exitCode=1});
