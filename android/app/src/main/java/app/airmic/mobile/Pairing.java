package app.airmic.mobile;

import java.net.URI;
import java.security.MessageDigest;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import java.util.Base64;
import java.util.Collection;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLSocketFactory;
import javax.net.ssl.TrustManager;
import javax.net.ssl.X509TrustManager;

/** Parsed only from an explicit scan or paste. Private hosts require a leaf
 * pin. Cloud links require public TLS plus a dedicated channel secret. */
final class Pairing {
    private static final Pattern CLOUD=Pattern.compile("^https://((?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\\.){2,}[a-z]{2,63})/#am1\\.([a-zA-Z0-9_-]{43})$");
    final byte[] cloudKey;
    private static final Pattern LINK=Pattern.compile("^https://((?:[0-9]{1,3}\\.){3}[0-9]{1,3}):([0-9]{4,5})/#([a-zA-Z0-9_-]{22})\\.([a-zA-Z0-9_-]{43})$");
    final String address;
    final String ip;
    final String token;
    final byte[] pin;
    final URI socket;

    Pairing(String link) throws IllegalArgumentException {
        if(link==null||link.length()>320)throw new IllegalArgumentException("配对链接无效。");
        Matcher cloud=CLOUD.matcher(link.trim());
        if(cloud.matches()){
            address=cloud.group(1);
            if(address.length()>253||address.matches(".*\\.(local|localhost|internal|lan|home|invalid|test|onion|arpa)"))
                throw new IllegalArgumentException("跨网连接需要完整的公网子域名。");
            cloudKey=Base64.getUrlDecoder().decode(cloud.group(2));
            if(cloudKey.length!=32||!Base64.getUrlEncoder().withoutPadding().encodeToString(cloudKey).equals(cloud.group(2)))
                throw new IllegalArgumentException("配对链接不完整。");
            ip="";token="";pin=new byte[0];
            socket=URI.create("wss://"+address+"/bridge");
            return;
        }
        cloudKey=null;
        Matcher match=LINK.matcher(link.trim());
        if(!match.matches()) throw new IllegalArgumentException("请扫描声桥接收页上的配对码，或粘贴完整链接。");
        ip=match.group(1);
        int port=Integer.parseInt(match.group(2));
        if(!allowed(ip)||port<1024||port>65535) throw new IllegalArgumentException("仅支持局域网或 Tailscale 私网地址。");
        address=ip+":"+port;
        token=match.group(3);
        pin=Base64.getUrlDecoder().decode(match.group(4));
        if(pin.length!=32) throw new IllegalArgumentException("配对链接不完整。");
        socket=URI.create("wss://"+address+"/audio");
    }
    static boolean allowed(String ip){
        String[] parts=ip.split("\\.",-1);
        if(parts.length!=4)return false;
        int[] n=new int[4];
        for(int i=0;i<4;i++){
            if(parts[i].length()>1&&parts[i].startsWith("0"))return false;
            n[i]=Integer.parseInt(parts[i]);if(n[i]>255)return false;
        }
        return n[0]==10 || n[0]==192&&n[1]==168 || n[0]==172&&n[1]>=16&&n[1]<=31 ||
            n[0]==169&&n[1]==254 || n[0]==100&&n[1]>=64&&n[1]<=127&&
            !(n[1]==100&&(n[2]==0||n[2]==100)) && !(n[1]==115&&(n[2]==92||n[2]==93));
    }
    SSLSocketFactory tls() throws Exception{
        if(cloudKey!=null)return (SSLSocketFactory)SSLSocketFactory.getDefault();
        X509TrustManager pinned=new X509TrustManager(){
            @Override public void checkServerTrusted(X509Certificate[] chain,String authType) throws CertificateException{
                if(chain==null||chain.length==0)throw new CertificateException("缺少接收端证书");
                try{
                    X509Certificate leaf=chain[0];leaf.checkValidity();
                    byte[] hash=MessageDigest.getInstance("SHA-256").digest(leaf.getEncoded());
                    if(!MessageDigest.isEqual(pin,hash)||leaf.getBasicConstraints()>=0)throw new CertificateException("指纹不匹配");
                    Collection<List<?>> names=leaf.getSubjectAlternativeNames();
                    if(names!=null) for(List<?> field:names) {
                        if(Integer.valueOf(7).equals(field.get(0))&&ip.equals(field.get(1)))return;
                    }
                    throw new CertificateException("地址不匹配");
                } catch(CertificateException e){throw e;}catch(Exception e){throw new CertificateException(e);}
            }
            @Override public void checkClientTrusted(X509Certificate[] chain,String type) throws CertificateException{throw new CertificateException("client certificates not supported");}
            @Override public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
        };
        SSLContext context=SSLContext.getInstance("TLS");
        context.init(null,new TrustManager[]{pinned},null);
        return context.getSocketFactory();
    }
}
