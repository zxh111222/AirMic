package app.airmic.mobile;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.view.WindowInsets;
import android.webkit.JavascriptInterface;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.FrameLayout;

import java.io.ByteArrayInputStream;
import java.lang.ref.WeakReference;
import java.util.Locale;
import org.json.JSONObject;

public final class MainActivity extends Activity {
    private static final String ORIGIN="https://airmic.invalid/";
    private static final Handler UI=new Handler(Looper.getMainLooper());
    private static WeakReference<MainActivity> visible=new WeakReference<>(null);
    private static Pairing receiver; // Ephemeral. No microphone credentials on disk.
    private WebView page;
    private boolean ready;
    private boolean waitingMic;
    private String pendingError;
    private String mode="voice";
    private static final int SCAN_PERMISSION=4,MIC_PERMISSION=5,SCAN_REQUEST=6;

    @Override protected void onCreate(Bundle state){
        super.onCreate(state);
        FrameLayout frame=new FrameLayout(this);
        frame.setBackgroundColor(Color.rgb(255,251,253));
        if(Build.VERSION.SDK_INT>=30){
            getWindow().setDecorFitsSystemWindows(false);
            frame.setOnApplyWindowInsetsListener((v,ins)->{
                android.graphics.Insets bars=ins.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());
                v.setPadding(bars.left,bars.top,bars.right,bars.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        page=new WebView(this);
        page.setBackgroundColor(Color.rgb(255,251,253));
        page.getSettings().setJavaScriptEnabled(true);
        page.getSettings().setDomStorageEnabled(true);
        page.getSettings().setAllowFileAccess(false);
        page.getSettings().setAllowContentAccess(false);
        page.getSettings().setMediaPlaybackRequiresUserGesture(true);
        page.setOverScrollMode(View.OVER_SCROLL_NEVER);
        page.setWebViewClient(new WebViewClient(){
            @Override public boolean shouldOverrideUrlLoading(WebView view,WebResourceRequest request){
                return true; // All UI and scripts ship inside the signed APK.
            }
            @Override public WebResourceResponse shouldInterceptRequest(WebView view,WebResourceRequest req){
                String url=req.getUrl().toString();
                if(url.startsWith(ORIGIN)){
                    String name=url.substring(ORIGIN.length());
                    if(name.matches("[A-Za-z0-9_-]+\\.(html|css|js|webmanifest|png|jpg)")){
                        String ext=name.substring(name.lastIndexOf('.')+1).toLowerCase(Locale.ROOT);
                        String type=ext.equals("js")?"application/javascript":ext.equals("png")?"image/png":
                            ext.equals("jpg")?"image/jpeg":ext.equals("webmanifest")?"application/manifest+json":"text/"+ext;
                        try{return new WebResourceResponse(type,"UTF-8",getAssets().open(name));}catch(Exception ignored){}
                    }
                }
                return new WebResourceResponse("text/plain","utf-8",403,"Forbidden",null,new ByteArrayInputStream(new byte[0]));
            }
        });
        page.addJavascriptInterface(new Control(),"AirMicNative");
        frame.addView(page,new FrameLayout.LayoutParams(-1,-1));setContentView(frame);
        page.loadUrl(ORIGIN+"sender.html");
    }
    @Override protected void onResume(){
        super.onResume();visible=new WeakReference<>(this);if(ready)sync();
    }
    @Override protected void onPause(){
        if(visible.get()==this)visible.clear();
        super.onPause();
    }
    @Override protected void onDestroy(){
        ready=false;
        if(page!=null){page.removeJavascriptInterface("AirMicNative");page.destroy();page=null;}
        super.onDestroy();
    }
    static JSONObject event(String type,Object...pairs){
        JSONObject result=new JSONObject();
        try{
            result.put("type",type);
            for(int i=0;i+1<pairs.length;i+=2)result.put((String)pairs[i],pairs[i+1]);
        }catch(Exception ignored){}
        return result;
    }
    static void deliver(JSONObject obj){
        UI.post(()->{MainActivity a=visible.get();if(a!=null&&obj!=null)a.emit(obj);});
    }
    static boolean reportError(String message){
        MainActivity a=visible.get();
        if(a==null||!a.ready||a.page==null)return false;
        a.error(message);
        return true;
    }
    private void emit(JSONObject obj){
        if(ready&&page!=null)page.evaluateJavascript("window.airmicReceive("+obj.toString()+")",null);
    }
    private void sync(){
        JSONObject running=MicService.snapshot();
        if(running!=null){emit(running);return;}
        if(waitingMic||MicService.starting){emit(event("joining"));return;}
        emit(event("paired","address",receiver==null?"":receiver.address));
        String reason=MicService.takeReason();
        if(pendingError!=null){reason=pendingError;pendingError=null;}
        if(reason!=null)emit(event("error","message",reason));
    }
    private void error(String message){
        if(visible.get()!=this||!ready){pendingError=message;return;}
        emit(event("error","message",message));
    }
    private void pair(String raw){
        if(MicService.snapshot()!=null)return;
        try{
            receiver=new Pairing(raw);
            emit(event("paired","address",receiver.address));
        }catch(Exception e){error(e.getMessage());}
    }
    private void scan(){
        if(checkSelfPermission(Manifest.permission.CAMERA)!=PackageManager.PERMISSION_GRANTED){
            requestPermissions(new String[]{Manifest.permission.CAMERA},SCAN_PERMISSION);return;
        }
        startActivityForResult(new Intent(this,ScanActivity.class),SCAN_REQUEST);
    }
    @Override protected void onActivityResult(int code,int result,Intent intent){
        super.onActivityResult(code,result,intent);
        if(code==SCAN_REQUEST&&intent!=null&&result==RESULT_OK)pair(intent.getStringExtra("pairing"));
        else if(code==SCAN_REQUEST&&intent!=null&&intent.hasExtra("error"))error(intent.getStringExtra("error"));
    }
    private void requestAudio(){
        if(receiver==null){error("请先连接电脑。");return;}
        boolean mic=checkSelfPermission(Manifest.permission.RECORD_AUDIO)==PackageManager.PERMISSION_GRANTED;
        boolean notice=Build.VERSION.SDK_INT<33||checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)==PackageManager.PERMISSION_GRANTED;
        if(!mic||(!notice&&!getPreferences(0).getBoolean("notificationOffered",false))){
            waitingMic=true;
            String[] permissions;
            if(!notice){
                permissions=new String[]{Manifest.permission.RECORD_AUDIO,Manifest.permission.POST_NOTIFICATIONS};
                getPreferences(0).edit().putBoolean("notificationOffered",true).apply();
            }else permissions=new String[]{Manifest.permission.RECORD_AUDIO};
            requestPermissions(permissions,MIC_PERMISSION);return;
        }
        startAudio();
    }
    private void startAudio(){
        if(receiver==null)return;
        try{
            MicService.destination=receiver;MicService.starting=true;
            startForegroundService(new Intent(this,MicService.class).setAction(MicService.START).putExtra("mode",mode));
        }catch(RuntimeException e){MicService.starting=false;error("无法开启前台拾音，请返回应用后重试。");}
    }
    @Override public void onRequestPermissionsResult(int code,String[] permissions,int[] results){
        super.onRequestPermissionsResult(code,permissions,results);
        if(code==SCAN_PERMISSION){
            if(checkSelfPermission(Manifest.permission.CAMERA)==PackageManager.PERMISSION_GRANTED)scan();
            else error("扫码需要相机权限，也可以直接粘贴配对链接。");
        }else if(code==MIC_PERMISSION){
            if(!waitingMic)return;
            waitingMic=false;
            if(checkSelfPermission(Manifest.permission.RECORD_AUDIO)==PackageManager.PERMISSION_GRANTED)startAudio();
            else error("需要麦克风权限。请在系统设置中允许声桥使用麦克风。");
        }
    }
    private final class Control {
        @JavascriptInterface public void send(String msg){
            if(msg==null||msg.length()>2048)return;
            runOnUiThread(()->{
                if(page==null||isFinishing())return;
                try{
                    JSONObject obj=new JSONObject(msg);
                    switch(obj.optString("type")){
                        case "init":ready=true;sync();break;
                        case "scan":scan();break;
                        case "link":pair(obj.optString("link"));break;
                        case "forget":
                            if(MicService.snapshot()==null){receiver=null;MicService.destination=null;sync();}
                            break;
                        case "start":mode=obj.optString("mode").equals("raw")?"raw":"voice";requestAudio();break;
                        case "pause":MicService.pauseNow(obj.optBoolean("value"));break;
                        case "stop":waitingMic=false;MicService.starting=false;MicService.stopNow();stopService(new Intent(MainActivity.this,MicService.class));break;
                        default:break;
                    }
                }catch(Exception e){error("操作失败，请重试。");}
            });
        }
    }
}
