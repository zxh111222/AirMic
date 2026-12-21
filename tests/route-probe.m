#import <CoreAudio/CoreAudio.h>
#import <Foundation/Foundation.h>
#include <math.h>
#include <stdatomic.h>
#include <unistd.h>
static const AudioObjectPropertyScope scopes[]={kAudioObjectPropertyScopeInput,kAudioObjectPropertyScopeOutput};
static const AudioObjectID systemID=kAudioObjectSystemObject;
static OSStatus readProperty(AudioObjectID id, AudioObjectPropertySelector key, AudioObjectPropertyScope scope, UInt32 *size, void *dst) {
    AudioObjectPropertyAddress a={key,scope,kAudioObjectPropertyElementMain};
    return AudioObjectGetPropertyData(id,&a,0,NULL,size,dst);
}
static NSString* stringProperty(AudioObjectID device, AudioObjectPropertySelector key) {
    CFStringRef s=NULL; UInt32 n=sizeof s;
    if (readProperty(device,key,kAudioObjectPropertyScopeGlobal,&n,&s)) return @"";
    return CFBridgingRelease(s);
}
static UInt64 framesOut=0,framesIn=0;
static double re=0,im=0,power=0,rate=48000;
static _Atomic(bool) sending=true;
static OSStatus route(AudioDeviceID device, const AudioTimeStamp* now, const AudioBufferList* input, const AudioTimeStamp* inputTime, AudioBufferList* output, const AudioTimeStamp* outputTime, void *data) {
    if(input && input->mNumberBuffers){
        const AudioBuffer* b=&input->mBuffers[0];
        if (b->mData && b->mNumberChannels>0) {
            const Float32* p=b->mData;
            UInt32 count=b->mDataByteSize/(b->mNumberChannels*sizeof(Float32));
            for(UInt32 i=0;i<count;i++,framesIn++) {
                const double v=p[i*b->mNumberChannels];
                if (framesIn>rate*0.4 && framesIn<rate*1.2) {
                    const double phase=2*M_PI*997.0*framesIn/rate;
                    re+=v*cos(phase); im+=v*sin(phase); power+=v*v;
                }
            }
        }
    }
    if(output) {
        UInt32 count=0;
        for(UInt32 k=0;k<output->mNumberBuffers;k++) {
            AudioBuffer* b=&output->mBuffers[k];
            if(!b->mData || b->mNumberChannels==0)continue;
            Float32* p=b->mData;
            count=b->mDataByteSize/(b->mNumberChannels*sizeof(Float32));
            for(UInt32 i=0;i<count;i++){
                UInt64 f=i+framesOut;
                Float32 v=atomic_load(&sending) && f<rate*1.4 ? 0.048*sin(2*M_PI*997.0*f/rate):0;
                for(UInt32 ch=0;ch<b->mNumberChannels;ch++)p[i*b->mNumberChannels+ch]=v;
            }
        }
        framesOut+=count;
    }
    return noErr;
}
int main(int argc, char* argv[]){ @autoreleasepool {
    AudioDeviceID devices[256]; UInt32 size=sizeof devices; int code=2;
    if (readProperty(systemID,kAudioHardwarePropertyDevices,kAudioObjectPropertyScopeGlobal,&size,devices))return 1;
    for (UInt32 i=0;i<size/sizeof(AudioDeviceID);i++){
        AudioDeviceID d=devices[i];
        NSString* name=stringProperty(d,kAudioObjectPropertyName);
        printf("%u. %s (%s) ",d,name.UTF8String,stringProperty(d,kAudioDevicePropertyDeviceUID).UTF8String);
        BOOL ok=true;
        for(int j=0;j<2;j++) {
            AudioStreamBasicDescription format={}; UInt32 n=sizeof format;
            OSStatus err=readProperty(d,kAudioDevicePropertyStreamFormat,scopes[j],&n,&format);
            printf("%s: %dch @%.0f Hz flags=%02x, bytes=%d ",j?"out":"in",format.mChannelsPerFrame,format.mSampleRate,format.mFormatFlags,format.mBytesPerFrame);
            ok &= (!err && format.mChannelsPerFrame>0 && format.mFormatID==kAudioFormatLinearPCM && (format.mFormatFlags&kAudioFormatFlagIsFloat) && format.mBitsPerChannel==32);
            rate=format.mSampleRate;
        }
        printf("\n");
        if(!ok || argc<2 || ![name isEqualToString:@(argv[1])] || (![name isEqualToString:@"OrayVirtualAudioDevice"] && ![name hasPrefix:@"BlackHole"] && ![name isEqualToString:@"AirMic Input"]))continue;
        AudioDeviceIOProcID ioProc=NULL;
        OSStatus err=AudioDeviceCreateIOProcID(d,route,NULL,&ioProc);
        if(err){printf("io error: %d\n",err);return 3;}
        if((err=AudioDeviceStart(d,ioProc))){printf("start error: %d\n",err);return 4;}
        usleep(1700000);atomic_store(&sending,false);
        AudioDeviceStop(d,ioProc); AudioDeviceDestroyIOProcID(d,ioProc);
        double len=rate*0.8;
        double tone=2*hypot(re,im)/len;
        printf("Wrote %llu frames, read %llu frames, amplitude %.6f, RMS %.6f at 997 Hz\n",framesOut,framesIn,tone,sqrt(power/len));
        code=(tone>0.002 && tone<0.2)?0:5;
    }
    return argc<2?0:code;
}}
