'use strict';
// Only use the full fragment on its own HTTPS origin. Never submit this
// secret to a server or fall back to the private-network PIN transport.
function cloudLink(value){
  const m=/^https:\/\/([a-z0-9.-]{1,253})\/#am1\.([A-Za-z0-9_-]{43})$/.exec(value);
  if(!m)return null;
  const parts=m[1].split('.');
  if(parts.length<3||!/^[a-z]{2,63}$/.test(parts[parts.length-1])||
     ['local','localhost','lan','home','internal','invalid','test','onion','arpa'].includes(parts[parts.length-1])||
     parts.some(p=>!/^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(p)))return null;
  return {host:m[1],key:m[2]};
}

class CloudSocket {
  constructor(host,secret){
    if(!crypto.subtle)throw Error('请使用支持 Web Crypto 的新版 Safari 或 Chrome。');
    const ws=this.ws=new WebSocket('wss://'+host+'/bridge');
    ws.binaryType='arraybuffer';
    this.receiving=this.sending=Promise.resolve();
    this.pending=0;this.rx=0;this.tx=0;
    this.encoding=new TextEncoder();
    this.decoding=new TextDecoder('utf-8',{fatal:true});
    this.closed=false;
    this.readyState=0;
    ws.onmessage=event=>{
      this.receiving=this.receiving.then(async()=>{
        if(this.closed)return;
        const msg=event.data;
        if(!(msg instanceof ArrayBuffer)||msg.byteLength>4096)throw Error();
        if(!this.key){
          if(msg.byteLength!==16)throw Error();
          this.client=crypto.getRandomValues(new Uint8Array(16));
          const salt=new Uint8Array(32);
          salt.set(new Uint8Array(msg));salt.set(this.client,16);
          const bytes=Uint8Array.from(atob(secret.replace(/-/g,'+').replace(/_/g,'/')+'='),c=>c.charCodeAt(0));
          const raw=await crypto.subtle.importKey('raw',bytes,'HKDF',false,['deriveKey']);
          this.key=await crypto.subtle.deriveKey({name:'HKDF',salt,hash:'SHA-256',
            info:this.encoding.encode('AirMic Tunnel v1/'+host)},raw,{name:'AES-GCM',length:256},false,['encrypt','decrypt']);
          if(this.closed)return;
          this.readyState=1;this.onopen?.();return;
        }
        const data=new Uint8Array(await crypto.subtle.decrypt(this.params(2,this.rx++),this.key,msg));
        if(data[0]!==1)throw Error();
        if(!this.closed)this.onmessage?.({data:this.decoding.decode(data.subarray(1))});
      }).catch(()=>this.abort());
    };
    ws.onclose=()=>{
      this.receiving.finally(()=>{this.readyState=3;this.closed=true;this.onclose?.()});
    };
    ws.onerror=()=>{if(!this.closed)this.onerror?.()};
  }
  params(side,sequence){
    if(sequence>=0x80000000)throw Error();
    const iv=new DataView(new ArrayBuffer(12));
    iv.setUint32(0,side);iv.setUint32(8,sequence);
    return {name:'AES-GCM',iv:iv.buffer,tagLength:128};
  }
  get bufferedAmount(){return this.ws.bufferedAmount+this.pending}
  send(value){
    if(this.closed||this.readyState!==1)return;
    const control=typeof value==='string';
    const data=control?this.encoding.encode(value):new Uint8Array(value);
    const frame=new Uint8Array(1+data.byteLength);
    frame[0]=control?1:data.byteLength===640?3:2;frame.set(data,1);
    this.pending+=frame.byteLength;
    // Web Crypto promises may resolve out of order. Serialize encryption
    // and keep pending audio in the same bounded budget as the raw socket.
    this.sending=this.sending.then(async()=>{
      const index=this.tx++;
      const bytes=new Uint8Array(await crypto.subtle.encrypt(this.params(1,index),this.key,frame));
      if(index===0){
        const first=new Uint8Array(16+bytes.byteLength);
        first.set(this.client);first.set(bytes,16);
        this.ws.send(first);
      }else this.ws.send(bytes);
    }).catch(()=>this.abort()).finally(()=>{this.pending-=frame.byteLength});
  }
  abort(){
    if(this.closed)return;
    this.closed=true;this.readyState=3;
    this.ws.close();this.onerror?.();
  }
  close(){
    if(this.closed)return;
    this.closed=true;this.readyState=2;
    this.sending.finally(()=>this.ws.close());
  }
}

// Same symmetric Q15 anti-alias filter as src/speech.go, one output
// sample per three input samples, continuous across 20 ms frames.
class Speech16 {
  constructor(){
    this.filter=[0,0,0,1,1,0,-2,-5,-4,2,11,14,5,-14,-29,-24,5,43,57,26,-40,-94,-86,0,114,166,93,-81,-238,-240,-40,249,410,273,-130,-537,-608,-190,513,1002,797,-171,-1378,-1899,-933,1649,5087,8023,9172];
    this.window=new Int16Array(96+960);
  }
  reset(){this.window.fill(0)}
  convert(pcm){
    const x=this.window,out=new Int16Array(320),taps=this.filter;
    x.set(new Int16Array(pcm),96);
    for(let i=0;i<320;i++){
      const start=3*i;
      let sum=x[start+48]*taps[48];
      for(let j=0;j<48;j++)sum+=(x[start+j]+x[start+96-j])*taps[j];
      out[i]=Math.max(-32768,Math.min(32767,Math.round(sum/32768)));
    }
    x.copyWithin(0,960);
    return out.buffer;
  }
}
