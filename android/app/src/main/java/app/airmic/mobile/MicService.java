package app.airmic.mobile;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.media.audiofx.AcousticEchoCanceler;
import android.media.audiofx.AutomaticGainControl;
import android.media.audiofx.NoiseSuppressor;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.PowerManager;
import android.os.Process;
import android.os.SystemClock;

import java.util.concurrent.atomic.AtomicBoolean;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import javax.net.ssl.SSLParameters;
import org.java_websocket.client.WebSocketClient;
import org.java_websocket.handshake.ServerHandshake;
import org.json.JSONObject;
import static app.airmic.mobile.MainActivity.event;
import static app.airmic.mobile.MainActivity.deliver;

/** The microphone is owned by a visible foreground service, never by the
 * WebView. All state transitions are serialized on the Android main looper. */
public final class MicService extends Service {
    static final String START="app.airmic.mobile.START", STOP="app.airmic.mobile.STOP", PAUSE="app.airmic.mobile.PAUSE";
    private static final String CHANNEL="mic";
    private static final int ID=487;
    static volatile Pairing destination;
    static boolean starting;
    private static MicService live;
    private static String reason;
    private final Handler main=new Handler(Looper.getMainLooper());
    private final AtomicBoolean done=new AtomicBoolean(false);
    private volatile WebSocketClient channel;
    private CloudChannel secured;
    private Speech16 speech;
    private NotificationManager notifications;
    private Pairing peer;
    private PowerManager.WakeLock lock;
    private volatile boolean paused;
    private volatile boolean connected;
    private volatile long lastAck;
    private long since;
    private boolean muted;
    private int rtt;
    private String mode,host="";
    private Thread worker;

    static JSONObject snapshot(){
        MicService s=live;if(s==null||s.done.get())return null;
        if(!s.connected)return event("joining");
        return event("ready","mode",s.mode,"host",s.host,"since",s.since,"muted",s.muted,"paused",s.paused,"address",s.peer.address);
    }
    static String takeReason(){String msg=reason;reason=null;return msg;}
    static void pauseNow(boolean value){if(live!=null)live.pause(value);}
    static void stopNow(){if(live!=null)live.finish(null);}
    @Override public IBinder onBind(Intent intent){return null;}
    @Override public void onCreate(){
        super.onCreate();
        notifications=getSystemService(NotificationManager.class);
        NotificationChannel ch=new NotificationChannel(CHANNEL,"麦克风传音",NotificationManager.IMPORTANCE_LOW);
        ch.setDescription("显示当前传音状态，并可随时暂停或停止。");
        ch.setShowBadge(false);notifications.createNotificationChannel(ch);
    }
    private PendingIntent command(String action,int code){
        return PendingIntent.getService(this,code,new Intent(this,MicService.class).setAction(action),PendingIntent.FLAG_UPDATE_CURRENT|PendingIntent.FLAG_IMMUTABLE);
    }
    private Notification notification(){
        PendingIntent view=PendingIntent.getActivity(this,0,new Intent(this,MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),PendingIntent.FLAG_IMMUTABLE);
        Notification.Builder n=new Notification.Builder(this,CHANNEL).setSmallIcon(R.drawable.mic)
            .setContentTitle(!connected?"声桥 · 正在连接":paused?"声桥 · 已暂停":muted?"声桥 · 电脑已静音":"声桥 · 正在传音")
            .setContentText(connected?"接收端  "+host:"正在验证接收端证书")
            .setColor(0xff71dfd2).setOngoing(true).setOnlyAlertOnce(true)
            .setContentIntent(view).setVisibility(Notification.VISIBILITY_PRIVATE).setShowWhen(false)
            .setCategory(Notification.CATEGORY_SERVICE);
        if(Build.VERSION.SDK_INT>=31)n.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
        if(connected)n.addAction(new Notification.Action.Builder(null,paused?"继续":"暂停",command(PAUSE,1)).build());
        n.addAction(new Notification.Action.Builder(null,"停止",command(STOP,2)).build());
        return n.build();
    }
    private void updateNotification(){if(!done.get())notifications.notify(ID,notification());}
    @Override public int onStartCommand(Intent intent,int flags,int id){
        String action=intent==null?STOP:intent.getAction();
        if(STOP.equals(action)){finish(null);return START_NOT_STICKY;}
        if(PAUSE.equals(action)){if(connected)pause(!paused);else stopSelf();return START_NOT_STICKY;}
        starting=false;
        if(live!=null||done.get())return START_NOT_STICKY;
        peer=destination;mode=intent.getStringExtra("mode");
        if(peer==null){finish("配对已失效，请重新扫码。");return START_NOT_STICKY;}
        if(peer.cloudKey!=null&&!"raw".equals(mode))speech=new Speech16();
        live=this;reason=null;
        try{
            if(Build.VERSION.SDK_INT>=30)startForeground(ID,notification(),ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE);
            else startForeground(ID,notification());
            lock=getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"AirMic:audio");
            lock.acquire();
            begin();
        }catch(Exception e){finish("无法启动麦克风服务，请检查权限。");}
        return START_NOT_STICKY;
    }
    private final Runnable ping=new Runnable(){
        @Override public void run(){
            if(done.get()||channel==null)return;
            long now=SystemClock.elapsedRealtime();
            if(now-lastAck>(connected?7600L:13000L)){finish("连接已超时，请检查网络和接收端。");return;}
            if(connected)send(event("ping","time",now,"rtt",rtt));
            main.postDelayed(this,1800L);
        }
    };
    private void begin()throws Exception{
        lastAck=SystemClock.elapsedRealtime();
        channel=new WebSocketClient(peer.socket){
            @Override protected void onSetSSLParameters(SSLParameters params){
                params.setEndpointIdentificationAlgorithm("HTTPS");
            }
            @Override public void onOpen(ServerHandshake handshake){
                if(done.get()){close();return;}
                if(peer.cloudKey!=null)return;
                String model=Build.MODEL==null?"Android":Build.MODEL;
                send(event("hello","name",model,"token",peer.token).toString());
            }
            @Override public void onMessage(String message){
                if(peer.cloudKey!=null){main.post(()->finish("接收端返回了未加密的消息。"));return;}
                main.post(()->process(message));
            }
            @Override public void onMessage(ByteBuffer data){
                if(peer.cloudKey==null||data.remaining()>4096){main.post(()->finish("接收端响应无效。"));return;}
                byte[] bytes=new byte[data.remaining()];data.get(bytes);
                main.post(()->secureMessage(bytes));
            }
            @Override public void onClose(int code,String msg,boolean remote){
                main.post(()->finish(peer.cloudKey!=null&&!connected&&secured!=null?"配对链接已失效，请重新扫描接收端二维码。":"与接收端的连接已结束。"));
            }
            @Override public void onError(Exception e){
                String hint=e instanceof javax.net.ssl.SSLException?"证书校验失败，请重新扫描接收端二维码。":"无法连接接收端，请检查网络和配对链接。";
                main.post(()->finish(hint));
            }
        };
        channel.addHeader("User-Agent","AirMic/1.1 (Android)");
        channel.setSocketFactory(peer.tls());
        channel.setTcpNoDelay(true);channel.setConnectionLostTimeout(0);
        channel.connect();main.postDelayed(ping,1650L);
    }
    private void secureMessage(byte[] data){
        if(done.get())return;
        try{
            if(secured==null){
                secured=new CloudChannel(peer,data);
                send(event("hello","name",Build.MODEL==null?"Android":Build.MODEL));
            }else process(secured.open(data));
        }catch(Exception e){finish("未能验证配对链接，请重新扫描接收端二维码。");}
    }
    private void process(String raw){
        if(done.get())return;
        try{
            JSONObject m=new JSONObject(raw);
            lastAck=SystemClock.elapsedRealtime();
            switch(m.getString("type")){
                case "ready":
                    if(connected)return;
                    connected=true;since=System.currentTimeMillis();host=m.optString("host",peer.address);muted=m.optBoolean("muted");
                    updateNotification();deliver(snapshot());
                    worker=new Thread(this::capture,"AirMic PCM");worker.start();break;
                case "pong":
                    rtt=(int)Math.max(0,Math.min(60000,lastAck-m.optLong("time",lastAck)));
                    if(muted!=m.optBoolean("muted")){muted=m.optBoolean("muted");updateNotification();}
                    deliver(event("status","rtt",rtt,"muted",muted));break;
                case "error":finish(m.optString("error","连接被拒绝。"));break;
                default:break;
            }
        }catch(Exception e){finish("接收端响应无效。");}
    }
    private synchronized void send(JSONObject obj){
        if(channel==null||!channel.isOpen())return;
        try{
            if(peer.cloudKey==null)channel.send(obj.toString());
            else if(secured!=null)channel.send(secured.seal(obj.toString().getBytes(StandardCharsets.UTF_8),false));
        }catch(Exception e){finish("连接已断开。");}
    }
    private synchronized void audio(byte[] packet) throws Exception{
        if(paused||done.get())return;
        if(peer.cloudKey==null)channel.send(packet);
        else channel.send(secured.seal(speech!=null?speech.convert(packet):packet,true));
    }
    private synchronized void pause(boolean value){
        if(done.get()||!connected||paused==value)return;
        if(speech!=null)speech.reset();
        paused=value;send(event(value?"pause":"resume"));updateNotification();deliver(event("pause","value",value));
    }
    private AudioRecord open(int source){
        int min=AudioRecord.getMinBufferSize(48000,AudioFormat.CHANNEL_IN_MONO,AudioFormat.ENCODING_PCM_16BIT);
        if(min<=0)return null;
        try{
            AudioRecord r=new AudioRecord(source,48000,AudioFormat.CHANNEL_IN_MONO,AudioFormat.ENCODING_PCM_16BIT,Math.max(7680,min*2));
            if(r.getState()==AudioRecord.STATE_INITIALIZED)return r;
            r.release();
        }catch(RuntimeException ignored){}
        return null;
    }
    private void capture(){
        Process.setThreadPriority(Process.THREAD_PRIORITY_AUDIO);
        final boolean voice=!"raw".equals(mode);
        AudioRecord r=open(voice?MediaRecorder.AudioSource.VOICE_COMMUNICATION:MediaRecorder.AudioSource.UNPROCESSED);
        if(r==null)r=open(MediaRecorder.AudioSource.MIC);
        if(r==null){main.post(()->finish("无法打开麦克风，设备可能正在通话。"));return;}
        NoiseSuppressor ns=null;AcousticEchoCanceler aec=null;AutomaticGainControl agc=null;
        try{
            int session=r.getAudioSessionId();
            try{ns=NoiseSuppressor.create(session);if(ns!=null)ns.setEnabled(voice);}catch(Exception ignored){}
            try{aec=AcousticEchoCanceler.create(session);if(aec!=null)aec.setEnabled(voice);}catch(Exception ignored){}
            try{agc=AutomaticGainControl.create(session);if(agc!=null)agc.setEnabled(voice);}catch(Exception ignored){}
            if(done.get())return;
            r.startRecording();
            if(r.getRecordingState()!=AudioRecord.RECORDSTATE_RECORDING)throw new IllegalStateException();
            short[] frame=new short[960];
            int index=0,count=0,blocked=0;
            double peak=0;
            while(!done.get()&&channel.isOpen()){
                if(paused){
                    if(r.getRecordingState()==AudioRecord.RECORDSTATE_RECORDING)r.stop();
                    index=0;peak=0;SystemClock.sleep(30);continue;
                }
                if(r.getRecordingState()!=AudioRecord.RECORDSTATE_RECORDING)r.startRecording();
                int n=r.read(frame,index,frame.length-index,AudioRecord.READ_BLOCKING);
                if(n<0)throw new IllegalStateException();
                if(n==0){SystemClock.sleep(3);continue;}
                index+=n;if(index<frame.length)continue;
                index=0;
                if(paused||done.get())continue;
                // Do not enqueue unbounded audio if the TCP link stalls.
                if(channel.hasBufferedData()){
                    if(++blocked>=8)continue;
                }else blocked=0;
                byte[] packet=new byte[1920];
                for(int i=0;i<960;i++){
                    int value=frame[i];
                    packet[i*2]=(byte)value;packet[i*2+1]=(byte)(value>>8);
                    peak=Math.max(peak,Math.abs(value)/32768.0);
                }
                audio(packet);
                if(++count%3==0){deliver(event("level","peak",peak));peak=0;}
            }
        }catch(Exception e){if(!done.get())main.post(()->finish("采音中断。请检查麦克风权限和网络连接。"));}
        finally{
            try{r.stop();}catch(Exception ignored){}
            if(ns!=null)ns.release();if(aec!=null)aec.release();if(agc!=null)agc.release();r.release();
        }
    }
    private void finish(String message){
        if(!done.compareAndSet(false,true))return;
        main.removeCallbacks(ping);
        if(live==this)live=null;
        starting=false;
        WebSocketClient ws=channel;
        if(ws!=null){
            try{if(connected)send(event("stop"));ws.close();}catch(Exception ignored){}
        }
        if(lock!=null&&lock.isHeld())lock.release();
        if(message==null)deliver(event("stopped"));
        else if(!MainActivity.reportError(message))reason=message;
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }
    @Override public void onTaskRemoved(Intent rootIntent){finish(null);}
    @Override public void onDestroy(){finish(null);super.onDestroy();}
}
