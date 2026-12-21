#import "bridge_darwin.h"
#import <Foundation/Foundation.h>
#import <CoreAudio/CoreAudio.h>
#import <AudioToolbox/AudioToolbox.h>
#import <stdatomic.h>
#import <math.h>

static OSStatus get(AudioObjectID object, AudioObjectPropertySelector selector,
                    AudioObjectPropertyScope scope, UInt32 *n, void *dst) {
    AudioObjectPropertyAddress address={selector,scope,kAudioObjectPropertyElementMain};
    return AudioObjectGetPropertyData(object,&address,0,NULL,n,dst);
}
static NSString *strProp(AudioObjectID d, AudioObjectPropertySelector key) {
    CFStringRef value=NULL;
    UInt32 size=sizeof value;
    if(get(d,key,kAudioObjectPropertyScopeGlobal,&size,&value) || !value) return @"";
    return [((NSString *)value) autorelease];
}
static AudioDeviceID currentInput(void) {
    AudioDeviceID id=0;UInt32 size=sizeof id;
    get(kAudioObjectSystemObject,kAudioHardwarePropertyDefaultInputDevice,
        kAudioObjectPropertyScopeGlobal,&size,&id);
    return id;
}
static BOOL loopback(AudioDeviceID d) {
    NSString *name=strProp(d,kAudioObjectPropertyName);
    UInt32 type=0,n=sizeof type;
    if (get(d,kAudioDevicePropertyTransportType,kAudioObjectPropertyScopeGlobal,&n,&type)
        || type!=kAudioDeviceTransportTypeVirtual) return NO;
    if (!([name isEqualToString:@"OrayVirtualAudioDevice"] ||
          [name hasPrefix:@"BlackHole "] || [name hasPrefix:@"VB-Cable"] ||
          [name hasPrefix:@"VB-Audio Virtual Cable"] || [name isEqualToString:@"AirMic Input"])) return NO;
    const AudioObjectPropertyScope scopes[]={kAudioObjectPropertyScopeInput,kAudioObjectPropertyScopeOutput};
    for(int i=0;i<2;i++) {
        AudioStreamBasicDescription format={};n=sizeof format;
        if(get(d,kAudioDevicePropertyStreamFormat,scopes[i],&n,&format)
           || format.mChannelsPerFrame<1) return NO;
    }
    return YES;
}
static AudioDeviceID findDevice(NSString *uid, NSMutableArray *routes) {
    AudioDeviceID devices[512],current=currentInput();
    UInt32 n=sizeof devices;
    if (get(kAudioObjectSystemObject,kAudioHardwarePropertyDevices,kAudioObjectPropertyScopeGlobal,&n,devices)) return 0;
    for (int i=0;i<n/sizeof(AudioDeviceID);i++){
        AudioDeviceID d=devices[i];
        if(!loopback(d))continue;
        NSString *identifier=strProp(d,kAudioDevicePropertyDeviceUID);
        if(!identifier.length)continue;
        if ([identifier isEqualToString:uid]) return d;
        NSString *name=strProp(d,kAudioObjectPropertyName);
        [routes addObject:@{@"name":name,@"id":identifier,@"input":name,@"isDefault":@((BOOL)(d==current))}];
    }
    return 0;
}
char *am_devices(void) { @autoreleasepool {
    NSMutableArray *devices=[NSMutableArray array];findDevice(nil,devices);
    AudioDeviceID d=currentInput();
    NSDictionary *data=@{@"devices":devices,@"input":d?strProp(d,kAudioObjectPropertyName):@""};
    NSData *json=[NSJSONSerialization dataWithJSONObject:data options:0 error:NULL];
    return strdup([[[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding] autorelease].UTF8String);
}}
int am_select_input(const char *uid) { @autoreleasepool {
    AudioDeviceID d=findDevice(@(uid),nil);
    if(!d) return -1;
    AudioObjectPropertyAddress a={kAudioHardwarePropertyDefaultInputDevice,
        kAudioObjectPropertyScopeGlobal,kAudioObjectPropertyElementMain};
    return AudioObjectSetPropertyData(kAudioObjectSystemObject,&a,0,NULL,sizeof d,&d);
}}

// Core Audio owns each buffer from Enqueue until the callback. The tiny
// SPSC queue returns handles in the same order; no allocations in the callback.
#define SLOTS 3
#define BLOCK 480
struct AMQueue {
    AudioQueueRef queue;
    dispatch_semaphore_t freeSlots;
    AudioQueueBufferRef buffers[SLOTS];
    unsigned writeIndex,callbackIndex;
    bool started;
    AudioDeviceID device;
};
static void ready(void *opaque, AudioQueueRef aq, AudioQueueBufferRef buf) {
    AMQueue *q=opaque;
    q->buffers[q->callbackIndex++%SLOTS]=buf;
    dispatch_semaphore_signal(q->freeSlots);
}
void am_close(AMQueue *q) {
    if(!q)return;
    if(q->queue) {
        AudioQueueStop(q->queue,true);
        AudioQueueDispose(q->queue,true);
    }
    if(q->freeSlots)dispatch_release(q->freeSlots);
    free(q);
}
AMQueue *am_open(const char *uid, int *status) { @autoreleasepool {
    *status=-1;
    AudioDeviceID d=findDevice(@(uid),nil);
    if(!d)return NULL;
    AMQueue *q=calloc(1,sizeof(*q));
    if(!q)return NULL;
    q->device=d;
    q->freeSlots=dispatch_semaphore_create(SLOTS);
    AudioStreamBasicDescription fmt={
        .mSampleRate=48000,.mFormatID=kAudioFormatLinearPCM,
        .mFormatFlags=kLinearPCMFormatFlagIsSignedInteger|kAudioFormatFlagIsPacked,
        .mBytesPerPacket=4,.mFramesPerPacket=1,.mBytesPerFrame=4,.mChannelsPerFrame=2,.mBitsPerChannel=16
    };
    OSStatus e=AudioQueueNewOutput(&fmt,ready,q,NULL,NULL,0,&q->queue);
    CFStringRef target=(CFStringRef)@(uid);
    if(!e)e=AudioQueueSetProperty(q->queue,kAudioQueueProperty_CurrentDevice,&target,sizeof target);
    if(!e) {
        CFStringRef actual=NULL;UInt32 n=sizeof actual;
        e=AudioQueueGetProperty(q->queue,kAudioQueueProperty_CurrentDevice,&actual,&n);
        if(!actual || !CFEqual(actual,target)) e=-2;
        if(actual)CFRelease(actual);
    }
    for(int i=0;!e && i<SLOTS;i++)e=AudioQueueAllocateBuffer(q->queue,BLOCK*4,&q->buffers[i]);
    *status=e;
    if(e){am_close(q);return NULL;}
    return q;
}}
int am_write(AMQueue *q,const int16_t *mono) {
    if(dispatch_semaphore_wait(q->freeSlots,dispatch_time(DISPATCH_TIME_NOW,700*NSEC_PER_MSEC)))return -3;
    AudioQueueBufferRef buf=q->buffers[q->writeIndex++%SLOTS];
    int16_t *out=buf->mAudioData;
    for(int i=0;i<BLOCK;i++){out[2*i]=out[2*i+1]=mono[i];}
    buf->mAudioDataByteSize=BLOCK*4;
    OSStatus e=AudioQueueEnqueueBuffer(q->queue,buf,0,NULL);
    if(!e && !q->started && q->writeIndex==SLOTS){
        e=AudioQueueStart(q->queue,NULL);q->started=!e;
    }
    return e;
}

// A route check only inspects the selected virtual input. It keeps a running
// correlation with a reference tone rather than retaining any audio samples.
struct AMProbe {
    AudioDeviceID device;
    AudioDeviceIOProcID proc;
    double rate,re,im,best;
    int count;
};
static OSStatus probeInput(AudioDeviceID dev,const AudioTimeStamp* now,
    const AudioBufferList *in,const AudioTimeStamp *ts,AudioBufferList *out,
    const AudioTimeStamp *outTs,void *data) {
    AMProbe *p=data;
    if(out)for(UInt32 i=0;i<out->mNumberBuffers;i++) {
        AudioBuffer b=out->mBuffers[i];
        if(b.mData)memset(b.mData,0,b.mDataByteSize);
    }
    if(!in||!in->mNumberBuffers)return 0;
    AudioBuffer b=in->mBuffers[0];if (!b.mData || !b.mNumberChannels) return 0;
    const float *x=b.mData;
    for(int i=0;i<b.mDataByteSize/sizeof(float);i+=b.mNumberChannels) {
        double phase=2*M_PI*997.0*p->count/p->rate;
        p->re+=x[i]*cos(phase);p->im+=x[i]*sin(phase);
        if(++p->count>=p->rate*.16){
            p->best=fmax(p->best,2.0*hypot(p->re,p->im)/p->count);
            p->re=p->im=0;p->count=0;
        }
    }
    return 0;
}
AMProbe *am_probe_start(const char *uid,int *status) { @autoreleasepool {
    *status=-1;
    AudioDeviceID device=findDevice(@(uid),nil);if(!device)return NULL;
    AudioStreamBasicDescription fmt={};UInt32 size=sizeof fmt;
    if(get(device,kAudioDevicePropertyStreamFormat,kAudioObjectPropertyScopeInput,&size,&fmt) ||
        fmt.mFormatID!=kAudioFormatLinearPCM || !(fmt.mFormatFlags&kAudioFormatFlagIsFloat) ||
        fmt.mBitsPerChannel!=32) return NULL;
    AMProbe *p=calloc(1,sizeof(*p));if(!p)return NULL;
    p->device=device;p->rate=fmt.mSampleRate;
    OSStatus e=AudioDeviceCreateIOProcID(device,probeInput,p,&p->proc);
    if(!e)e=AudioDeviceStart(device,p->proc);
    *status=e;
    if(e){if(p->proc)AudioDeviceDestroyIOProcID(device,p->proc);free(p);return NULL;}
    return p;
}}
double am_probe_end(AMProbe *p) {
    AudioDeviceStop(p->device,p->proc);AudioDeviceDestroyIOProcID(p->device,p->proc);
    double result=p->best;free(p);return result;
}
