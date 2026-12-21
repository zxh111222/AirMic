package app.airmic.mobile;

import android.app.Activity;
import android.content.Intent;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.RectF;
import android.hardware.Camera;
import android.os.Bundle;
import android.view.Gravity;
import android.view.SurfaceHolder;
import android.view.SurfaceView;
import android.view.View;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.TextView;

import com.google.zxing.BinaryBitmap;
import com.google.zxing.DecodeHintType;
import com.google.zxing.PlanarYUVLuminanceSource;
import com.google.zxing.Result;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

import java.util.Collections;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicBoolean;

@SuppressWarnings("deprecation")
public final class ScanActivity extends Activity implements SurfaceHolder.Callback,Camera.PreviewCallback {
    private Camera camera;
    private SurfaceView preview;
    private int width,height;
    private final ExecutorService decoder=Executors.newSingleThreadExecutor();
    private final AtomicBoolean busy=new AtomicBoolean();
    private long lastFrame;
    private boolean completed;
    private int dp(int size){return Math.round(getResources().getDisplayMetrics().density*size);}
    private void label(FrameLayout root,String text,boolean button,int gravity){
        TextView v=button?new Button(this):new TextView(this);
        v.setText(text);v.setTextSize(button?16:20);v.setTextColor(Color.WHITE);
        v.setGravity(Gravity.CENTER);v.setBackgroundColor(0);
        FrameLayout.LayoutParams lp=new FrameLayout.LayoutParams(-2,-2,Gravity.CENTER_HORIZONTAL|gravity);
        lp.setMargins(0,dp(84),0,dp(64));root.addView(v,lp);
        if(button)v.setOnClickListener(view->finish());
    }
    @Override protected void onCreate(Bundle state){
        super.onCreate(state);
        FrameLayout root=new FrameLayout(this);root.setBackgroundColor(Color.rgb(9,16,23));
        preview=new SurfaceView(this);root.addView(preview,new FrameLayout.LayoutParams(-1,-1,Gravity.CENTER));
        preview.getHolder().addCallback(this);
        root.addView(new View(this){
            private final Paint pen=new Paint(Paint.ANTI_ALIAS_FLAG);
            @Override protected void onDraw(Canvas c){
                float w=getWidth(),h=getHeight(),r=Math.min(w,h)*.35f;
                float l=w/2-r,t=h/2-r,b=h/2+r;
                pen.setColor(0xb0060d17);pen.setStyle(Paint.Style.FILL);
                c.drawRect(0,0,w,t,pen);c.drawRect(0,b,w,h,pen);
                c.drawRect(0,t,l,b,pen);c.drawRect(w-l,t,w,b,pen);
                pen.setStyle(Paint.Style.STROKE);pen.setColor(0xff84ebe0);pen.setStrokeWidth(dp(2));
                c.drawRoundRect(new RectF(l,t,w-l,b),dp(15),dp(15),pen);
            }
        },new FrameLayout.LayoutParams(-1,-1));
        label(root,"扫描声桥配对码",false,Gravity.TOP);
        label(root,"取消",true,Gravity.BOTTOM);
        setContentView(root);
    }
    private void begin(){
        if(camera!=null||completed||isFinishing()||!preview.getHolder().getSurface().isValid())return;
        try{
            int chosen=0;
            Camera.CameraInfo info=new Camera.CameraInfo();
            for(int i=0;i<Camera.getNumberOfCameras();i++){
                Camera.getCameraInfo(i,info);if(info.facing==Camera.CameraInfo.CAMERA_FACING_BACK){chosen=i;break;}
            }
            camera=Camera.open(chosen);Camera.getCameraInfo(chosen,info);
            Camera.Parameters params=camera.getParameters();
            Camera.Size best=null;
            for(Camera.Size s:params.getSupportedPreviewSizes()){
                if(best==null||Math.abs(s.width-1280)<Math.abs(best.width-1280))best=s;
            }
            if(best==null)throw new IllegalStateException();
            width=best.width;height=best.height;params.setPreviewSize(width,height);
            if(params.getSupportedFocusModes().contains(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE))
                params.setFocusMode(Camera.Parameters.FOCUS_MODE_CONTINUOUS_PICTURE);
            camera.setParameters(params);camera.setDisplayOrientation(info.orientation);
            int sw=getResources().getDisplayMetrics().widthPixels,sh=getResources().getDisplayMetrics().heightPixels;
            float scale=Math.max((float)sw/height,(float)sh/width);
            preview.setLayoutParams(new FrameLayout.LayoutParams(Math.round(height*scale),Math.round(width*scale),Gravity.CENTER));
            camera.setPreviewDisplay(preview.getHolder());camera.setPreviewCallback(this);camera.startPreview();
        }catch(Exception e){
            release();setResult(RESULT_CANCELED,new Intent().putExtra("error","相机暂时不可用，请粘贴配对链接。"));finish();
        }
    }
    @Override public void onPreviewFrame(byte[] input,Camera cam){
        long now=android.os.SystemClock.elapsedRealtime();
        if(completed||input==null||now-lastFrame<170||!busy.compareAndSet(false,true))return;
        lastFrame=now;
        final int w=width,h=height,side=Math.min(w,h);
        byte[] data=java.util.Arrays.copyOf(input,w*h);
        decoder.execute(()->{
            try{
                PlanarYUVLuminanceSource src=new PlanarYUVLuminanceSource(data,w,h,(w-side)/2,(h-side)/2,side,side,false);
                Result decoded=new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(src)),Collections.singletonMap(DecodeHintType.TRY_HARDER,Boolean.TRUE));
                String link=decoded.getText();new Pairing(link);
                runOnUiThread(()->{
                    if(isFinishing()||completed)return;
                    completed=true;
                    setResult(RESULT_OK,new Intent().putExtra("pairing",link));finish();
                });
            }catch(Exception ignored){}
            finally{busy.set(false);}
        });
    }
    @Override public void surfaceCreated(SurfaceHolder h){begin();}
    @Override public void surfaceChanged(SurfaceHolder h,int fmt,int w,int hgt){}
    @Override public void surfaceDestroyed(SurfaceHolder h){release();}
    private void release(){
        if(camera!=null){camera.setPreviewCallback(null);camera.stopPreview();camera.release();camera=null;}
    }
    @Override public void onResume(){super.onResume();begin();}
    @Override public void onPause(){release();super.onPause();}
    @Override public void onDestroy(){decoder.shutdownNow();super.onDestroy();}
}
