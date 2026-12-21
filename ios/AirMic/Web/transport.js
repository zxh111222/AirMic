'use strict';
function micError(err){
  const explain={
    NotAllowedError:'麦克风权限被拒绝。请在系统和浏览器设置中允许麦克风，再重试。',
    NotFoundError:'没有找到可用的麦克风，请检查这台设备的输入设置。',
    NotReadableError:'无法读取麦克风，可能正被其他应用独占。',
    AbortError:'操作已取消，请重新开始。',
    OverconstrainedError:'所选麦克风不可用，请重新选择。',
    SecurityError:'浏览器阻止了麦克风访问，请使用本机 App 或可信 HTTPS 页面。'
  };
  return explain[err.name]||err.message||'无法开始传音，请检查网络和麦克风权限。';
}
async function listMics(el){
  if(!navigator.mediaDevices?.enumerateDevices||!el)return;
  try{
    const old=el.value;
    const mics=(await navigator.mediaDevices.enumerateDevices()).filter(d=>d.kind==='audioinput'&&d.deviceId&&d.deviceId!=='default'&&d.deviceId!=='communications');
    el.replaceChildren(new Option('跟随系统默认输入',''));
    for(const [idx,d] of mics.entries())el.add(new Option(d.label||('麦克风 '+(idx+1)),d.deviceId));
    if(mics.some(m=>m.deviceId===old))el.value=old;
  }catch{}
}
class Microphone {
  constructor(update) {
    this.update=update;this.stopped=true;this.paused=false;this.list=[];this.inflight=0;
    this.sequence=0;this.rtt=0;this.holds=0;this.samplesSeen=0;
    this.onVisibility=()=>{if(!document.hidden&&!this.stopped){this.lockScreen();if(this.ac?.state==='suspended')this.ac.resume().catch(()=>{})}};
    this.unload=()=>this.stop();
  }
  async start({mode='voice',device='',name,token,pin,relay=null,cloudKey=''}){
    if(!window.isSecureContext||!navigator.mediaDevices?.getUserMedia)throw Error('此浏览器未开放麦克风，请在 Safari 或 Chrome 中用 HTTPS 打开，或改用原生 App。');
    this.stopped=false;this.update({type:'joining'});
    const Context=window.AudioContext||window.webkitAudioContext;
    try {
      try{this.ac=new Context({sampleRate:48000,latencyHint:'interactive'})}catch{this.ac=new Context()}
      const ac=this.ac;
      ac.resume().catch(()=>{});
      const voice=mode==='voice';
      this.speech=voice&&(cloudKey||relay&&cloudLink(relay.link))?new Speech16():null;
      const audio={channelCount:{ideal:1},sampleRate:{ideal:48000},echoCancellation:voice,noiseSuppression:voice,autoGainControl:voice&&!this.speech};
      if(device)audio.deviceId={exact:device};
      const stream=await navigator.mediaDevices.getUserMedia({audio,video:false});
      if(this.stopped){stream.getTracks().forEach(t=>t.stop());return}
      this.stream=stream;
      const track=stream.getAudioTracks()[0];
      track.onended=()=>this.fail('麦克风已被系统关闭，请重新开始。');
      track.onmute=()=>{if(!this.paused)this.update({type:'interrupted',value:true})};
      track.onunmute=()=>this.update({type:'interrupted',value:false});
      const src=ac.createMediaStreamSource(stream);
      this.input=src;
      if(ac.audioWorklet&&window.AudioWorkletNode){
        try{
          await ac.audioWorklet.addModule('pcm.js');
          if(this.stopped)return;
          this.node=new AudioWorkletNode(ac,'airmic-pcm',{numberOfInputs:1,numberOfOutputs:1,outputChannelCount:[1],channelCount:1,channelCountMode:'explicit'});
          this.node.port.onmessage=e=>this.packet(e.data.pcm,e.data.peak);
        }catch{this.node=null}
      }
      if(this.stopped)return;
      if(!this.node){
        this.node=ac.createScriptProcessor(1024,1,1);
        this.framer=new PCMFramer(ac.sampleRate,(pcm,peak)=>this.packet(pcm,peak));
        this.node.onaudioprocess=e=>{
          if(!this.paused)this.framer.process(e.inputBuffer.getChannelData(0));
          e.outputBuffer.getChannelData(0).fill(0);
        };
      }
      const hello=cloudKey?{type:'hello',name}:{type:'hello',name,token,pin};
      if(relay){hello.link=relay.link;hello.token=relay.admin}
      let result;
      try { result=await this.socket(!!relay,hello,cloudKey) }
      catch(err){
        if(!err.retry||relay||cloudKey||this.stopped)throw err;
        // Same-origin POST works with some WebKit network configurations that
        // do not share the site's local certificate decision with a WebSocket.
        result=await this.post('open',JSON.stringify(hello));
        this.session=result.session;
      }
      if(this.stopped){this.stopWire();return}
      this.ready=true;this.lastPong=this.lastFrame=Date.now();
      src.connect(this.node);this.node.connect(ac.destination);
      if(ac.state!=='running')ac.resume().catch(()=>{});
      this.update({type:'ready',host:result.host,muted:result.muted,device:track.label,protocol:this.session?'HTTPS':'WSS'});
      this.lockScreen();
      this.keepalive=setInterval(()=>this.heartbeat(),1800);
      document.addEventListener('visibilitychange',this.onVisibility);
      window.addEventListener('pagehide',this.unload);
    }catch(err){
      if(this.stopped)return;
      this.stop();
      throw Error(micError(err));
    }
  }
  socket(relay,hello,cloudKey){
    return new Promise((resolve,reject)=>{
      let opened=false,done=false;
      const fail=(message,retry=false)=>{
        if(done)return;
        done=true;
        clearTimeout(timer);
        ws.onclose=ws.onerror=ws.onmessage=null;
        try{ws.close()}catch{}
        if(this.ws===ws)this.ws=null;
        reject(Object.assign(Error(message),{retry}));
      };
      const ws=this.ws=cloudKey?new CloudSocket(location.host,cloudKey):new WebSocket((relay?'ws://':'wss://')+location.host+(relay?'/relay':'/audio'));
      const timer=setTimeout(()=>fail('连接超时，请检查两台设备的网络。',!opened),cloudKey||relay?12500:5200);
      ws.onopen=()=>{opened=true;ws.send(JSON.stringify(hello))};
      ws.onmessage=({data})=>{
        let m;try{m=JSON.parse(data)}catch{return}
        if(m.type==='error'){
          if(!done)fail(m.error);else this.fail(m.error);
        }else if(m.type==='ready'){
          clearTimeout(timer);done=true;resolve(m);
        }else if(m.type==='pong')this.pong(m,m.time);
      };
      ws.onerror=()=>{if(!done)fail(cloudKey?'无法验证跨网连接，请检查隧道或重新扫码。':'无法连接到接收端，请检查网络。',!opened)};
      ws.onclose=()=>{if(!done)fail(cloudKey&&opened?'配对链接已失效，请重新扫码。':'未能完成连接，请刷新配对链接。',!opened);else this.fail('与接收端的连接已结束。')};
    });
  }
  async post(path,payload=null,seq=this.sequence){
    const controller=new AbortController();
    const timer=setTimeout(()=>controller.abort(),4500);
    try{
      const headers={'X-Sequence':String(seq),'X-Rtt':String(this.rtt),'Content-Type':'application/octet-stream'};
      if(this.session)headers.Authorization='Bearer '+this.session;
      const res=await fetch('/audio/'+path,{method:'POST',headers,body:payload,signal:controller.signal,cache:'no-store',keepalive:path==='stop'});
      const obj=await res.json();
      if(!res.ok)throw Error(obj.error||'接收端拒绝了连接。');
      return obj;
    }catch(err){
      if(err.name==='TypeError'||err.name==='AbortError')throw Error('无法连接接收端，请检查网络或重新扫码。');
      throw err;
    }finally{clearTimeout(timer)}
  }
  pong(msg,sent){
    this.lastPong=Date.now();
    this.rtt=Math.max(0,this.lastPong-sent);
    this.update({type:'status',muted:msg.muted,rtt:this.rtt});
  }
  heartbeat(){
    if(this.stopped)return;
    const now=Date.now();
    if(now-this.lastPong>7200)return this.fail('网络中断，请重新连接。');
    if(!this.paused && now-this.lastFrame>5800)return this.fail('麦克风采集已中断，请保持页面在前台后重试。');
    if(this.session)this.post('ping').then(m=>{if(!this.stopped)this.pong(m,now)}).catch(e=>this.fail(e.message));
    else if(this.ws?.readyState===1)this.ws.send(JSON.stringify({type:'ping',time:now,rtt:this.rtt}));
  }
  packet(pcm,peak){
    if(!this.ready||this.paused||this.stopped)return;
    this.lastFrame=Date.now();
    if(this.session){
      if(this.inflight>=6)return;
      this.list.push(new Uint8Array(pcm));
      if(this.list.length>=2){
        const data=new Uint8Array(3840);
        data.set(this.list[0]);data.set(this.list[1],1920);
        this.list.length=0;
        this.inflight++;
        this.post('pcm',data,this.sequence++).catch(e=>this.fail(e.message)).finally(()=>this.inflight--);
      }
    }else if(this.ws?.readyState===1 && this.ws.bufferedAmount<(this.speech?6400:19200)){
      this.ws.send(this.speech?this.speech.convert(pcm):pcm);
    }
    this.update({type:'level',peak});
  }
  async setPaused(value) {
    if(!this.ready||this.stopped||this.changing)return;
    this.changing=true;
    try{
      const type=value?'pause':'resume';
      this.paused=true;this.list.length=0;
      this.speech?.reset();
      this.stream.getTracks().forEach(t=>t.enabled=!value);
      if(this.session)await this.post(type);
      else if(this.ws?.readyState===1)this.ws.send(JSON.stringify({type}));
      if(this.stopped)return;
      this.node?.port?.postMessage({paused:value});this.framer?.reset();
      this.paused=value;this.lastFrame=Date.now();
      this.update({type:'pause',value});
    }catch(e){this.fail(e.message)}finally{this.changing=false}
  }
  fail(message){if(!this.stopped){this.stop();this.update({type:'error',message})}}
  async lockScreen(){
    if(this.lock||document.hidden||!navigator.wakeLock)return;
    try{
      const lock=await navigator.wakeLock.request('screen');
      if(this.stopped){await lock.release();return}
      this.lock=lock;lock.addEventListener('release',()=>{this.lock=null});
    }catch{}
  }
  stopWire(){
    if(this.ws){
      try{if(this.ws.readyState===1)this.ws.send('{"type":"stop"}');this.ws.close()}catch{}
      this.ws=null;
    }
    if(this.session){
      const session=this.session;
      // Deliver the final unbatched 20 ms before announcing a normal stop.
      if(this.list.length){
        const last=this.list.shift();
        this.post('pcm',last,this.sequence++).catch(()=>{}).finally(()=>{
          if(this.session===session){this.post('stop').catch(()=>{});this.session=null}
        });
      }else{this.post('stop').catch(()=>{});this.session=null}
    }
  }
  stop(){
    this.stopped=true;this.ready=false;
    clearInterval(this.keepalive);this.stopWire();
    this.input?.disconnect();this.node?.disconnect();
    if(this.node?.port)this.node.port.close();
    if(this.node?.onaudioprocess)this.node.onaudioprocess=null;
    this.stream?.getTracks().forEach(t=>t.stop());
    this.ac?.close().catch(()=>{});
    this.lock?.release().catch(()=>{});
    window.removeEventListener('pagehide',this.unload);
    document.removeEventListener('visibilitychange',this.onVisibility);
    this.list.length=0;
  }
}
class LevelGraph {
  constructor(canvas){
    this.canvas=canvas;
    this.history=new Float32Array(96);
    this.last=0;this.high=0;
    this.observer=new ResizeObserver(()=>this.draw());this.observer.observe(canvas);
  }
  push(x){
    this.high=Math.max(this.high,x);
    const now=performance.now();
    if(now-this.last<30)return;
    this.last=now;this.history.copyWithin(0,1);
    this.history[this.history.length-1]=power(this.high);this.high=0;
    this.draw();
  }
  clear(){this.history.fill(0);this.high=0;this.draw()}
  draw(){
    const el=this.canvas,w=el.clientWidth,h=el.clientHeight,dpr=Math.min(3,window.devicePixelRatio||1);
    if(!w||!h)return;
    if(el.width!==Math.round(w*dpr)||el.height!==Math.round(h*dpr)){
      el.width=Math.round(w*dpr);el.height=Math.round(h*dpr);
    }
    const ctx=el.getContext('2d');ctx.setTransform(dpr,0,0,dpr,0,0);ctx.clearRect(0,0,w,h);
    const count=Math.min(96,Math.floor(w/5.5));
    ctx.lineCap='round';ctx.lineWidth=3;
    for(let i=0;i<count;i++){
      const v=this.history[96-count+i],x=(i+.5)*w/count,scale=Math.max(.35,Math.pow(v,2.2)*h*.43);
      ctx.strokeStyle=v>.96?'#ffb692':v>0?'#79eed1':'rgba(178,232,239,.35)';
      ctx.beginPath();ctx.moveTo(x,h*.5-scale);ctx.lineTo(x,h*.5+scale);ctx.stroke();
    }
  }
}
