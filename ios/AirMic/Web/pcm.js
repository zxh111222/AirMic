'use strict';
// 48 kHz / 20 ms. Keep fractional position across audio callbacks; otherwise
// a 44.1 kHz microphone will drift by several samples every second.
class PCMFramer {
  constructor(inputRate,emit){
    this.emit=emit;this.step=inputRate/48000;
    this.next=0;this.previous=0;this.haveLast=false;
    this.count=0;this.samples=new Int16Array(960);
    this.peak=0;
  }
  reset(){this.count=0;this.next=0;this.haveLast=false;this.peak=0;}
  write(x){
    const value=Math.max(-1,Math.min(1,x||0));
    this.peak=Math.max(this.peak,Math.abs(value));
    this.samples[this.count++]=Math.round(value*(value<0?32768:32767));
    if(this.count===960){
      this.emit(this.samples.buffer,this.peak);
      this.samples=new Int16Array(960);this.count=0;this.peak=0;
    }
  }
  process(input){
    if(this.step===1){
      for(let i=0;i<input.length;i++)this.write(input[i]);
      return;
    }
    for(let i=0;i<input.length;i++){
      const x=input[i];
      if(!this.haveLast){this.previous=x;this.haveLast=true;continue}
      while(this.next<1){
        this.write(this.previous+(x-this.previous)*this.next);
        this.next+=this.step;
      }
      this.next-=1;
      this.previous=x;
    }
  }
}
if(typeof AudioWorkletProcessor!=='undefined'){
  class MicProcessor extends AudioWorkletProcessor {
    constructor(){
      super();
      this.framer=new PCMFramer(sampleRate,(pcm,peak)=>this.port.postMessage({pcm,peak},[pcm]));
      this.paused=false;
      this.port.onmessage=({data})=>{this.paused=data.paused;this.framer.reset()};
    }
    process(inputs,outputs){
      if(!this.paused&&inputs[0]?.[0])this.framer.process(inputs[0][0]);
      // This node is in a silent graph. Never monitor mic audio on speakers.
      for(const buffer of outputs[0]||[])buffer.fill(0);
      return true;
    }
  }
  registerProcessor('airmic-pcm',MicProcessor);
}else{globalThis.PCMFramer=PCMFramer}
