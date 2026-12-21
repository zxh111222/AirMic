package app.airmic.mobile;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import javax.net.ssl.SSLParameters;
import org.java_websocket.client.WebSocketClient;
import org.java_websocket.handshake.ServerHandshake;

/** Smoke test using the same Pairing, CloudChannel and WebSocket library as
 * Android. Read a private URL from stdin; never save or print it. */
public final class AndroidCloud {
    public static void main(String[] args) throws Exception {
        String link = new BufferedReader(new InputStreamReader(System.in)).readLine();
        Pairing peer = new Pairing(link);
        if (peer.cloudKey == null || !peer.token.isEmpty() || !"/bridge".equals(peer.socket.getPath()))
            throw new AssertionError("bad public URL");
        for (String host : new String[]{"127.0.0.1", "user@example.com", "machine.home.local", "mic.example.com:1234"}) {
            try {
                new Pairing(link.replace(peer.address, host));
                throw new AssertionError("accepted invalid endpoint");
            } catch (IllegalArgumentException expected) {}
        }
        CountDownLatch ready = new CountDownLatch(1), pong = new CountDownLatch(1);
        Speech16 speech = args.length == 0 ? null : new Speech16();
        CloudChannel[] secure = new CloudChannel[1];
        WebSocketClient client = new WebSocketClient(peer.socket) {
            @Override protected void onSetSSLParameters(SSLParameters params) { params.setEndpointIdentificationAlgorithm("HTTPS"); }
            @Override public void onOpen(ServerHandshake handshake) {}
            @Override public void onClose(int code, String reason, boolean remote) {}
            @Override public void onError(Exception e) { System.err.println(e.getClass().getSimpleName()); }
            @Override public void onMessage(String msg) { throw new AssertionError("unexpected plain text"); }
            @Override public void onMessage(ByteBuffer b) {
                byte[] packet = new byte[b.remaining()];
                b.get(packet);
                try {
                    if (secure[0] == null) {
                        secure[0] = new CloudChannel(peer, packet);
                        send(secure[0].seal(bytes("{\"type\":\"hello\",\"name\":\"Android QA\"}"), false));
                    } else {
                        String control = secure[0].open(packet);
                        if (control.contains("\"type\":\"ready\"")) ready.countDown();
                        if (control.contains("\"type\":\"pong\"")) pong.countDown();
                    }
                } catch (Exception e) { throw new AssertionError(e.getClass().getSimpleName()); }
            }
        };
        client.setTcpNoDelay(true);
        client.setConnectionLostTimeout(0);
        client.addHeader("User-Agent","AirMic/1.1 (Android)");
        client.setSocketFactory(peer.tls());
        client.connect();
        try {
            if (!ready.await(14, TimeUnit.SECONDS)) throw new AssertionError("handshake timeout");
            for (int i = 0; i < 260; i++) {
                if (i == 80) client.send(secure[0].seal(bytes("{\"type\":\"ping\",\"time\":8}"),false));
                if (i == 135) client.send(secure[0].seal(bytes("{\"type\":\"pause\"}"),false));
                if (i == 150) client.send(secure[0].seal(bytes("{\"type\":\"resume\"}"),false));
                if (i < 135 || i >= 150) {
                    ByteBuffer raw = ByteBuffer.allocate(1920).order(ByteOrder.LITTLE_ENDIAN);
                    for (int n = 0; n < 960; n++) raw.putShort((short) (2400 * Math.sin(2*Math.PI*997*(i*960+n)/48000)));
                    client.send(secure[0].seal(speech == null ? raw.array() : speech.convert(raw.array()), true));
                }
                Thread.sleep(20);
            }
            if (!pong.await(5,TimeUnit.SECONDS)) throw new AssertionError("heartbeat failed");
            client.send(secure[0].seal(bytes("{\"type\":\"stop\"}"), false));
            System.out.println("PASS Android library, TLS, cloud pairing, audio and controls");
        } finally { client.closeBlocking(); }
    }
    private static byte[] bytes(String s) { return s.getBytes(StandardCharsets.UTF_8); }
}
