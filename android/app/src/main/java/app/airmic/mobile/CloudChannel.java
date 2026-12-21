package app.airmic.mobile;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.SecureRandom;
import javax.crypto.Cipher;
import javax.crypto.Mac;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

/** One connection, one client salt and two ordered sequences. The service
 * holds its write lock through channel.send so PCM and controls never cross. */
final class CloudChannel {
    private final SecretKeySpec key;
    private final byte[] client = new byte[16];
    private long sent, received;

    CloudChannel(Pairing peer, byte[] challenge) throws GeneralSecurityException {
        if (challenge.length != 16 || peer.cloudKey == null) throw new GeneralSecurityException();
        new SecureRandom().nextBytes(client);
        byte[] salt = ByteBuffer.allocate(32).put(challenge).put(client).array();
        // RFC 5869, HKDF-SHA256, a single 32-byte output block.
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(salt, "HmacSHA256"));
        byte[] prk = mac.doFinal(peer.cloudKey);
        mac.init(new SecretKeySpec(prk, "HmacSHA256"));
        mac.update(("AirMic Tunnel v1/" + peer.address).getBytes(StandardCharsets.UTF_8));
        mac.update((byte) 1);
        key = new SecretKeySpec(mac.doFinal(), "AES");
    }

    private Cipher cipher(int mode, int side, long index) throws GeneralSecurityException {
        if (index >= (1L << 31)) throw new GeneralSecurityException();
        byte[] iv = ByteBuffer.allocate(12).putInt(side).putLong(index).array();
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(mode, key, new GCMParameterSpec(128, iv));
        return cipher;
    }

    byte[] seal(byte[] body, boolean pcm) throws GeneralSecurityException {
        byte[] frame = new byte[1 + body.length];
        frame[0] = (byte) (pcm ? (body.length == 640 ? 3 : 2) : 1);
        System.arraycopy(body, 0, frame, 1, body.length);
        byte[] payload = cipher(Cipher.ENCRYPT_MODE, 1, sent).doFinal(frame);
        if (sent++ > 0) return payload;
        return ByteBuffer.allocate(16 + payload.length).put(client).put(payload).array();
    }

    String open(byte[] body) throws GeneralSecurityException {
        if (body.length < 17 || body.length > 4096) throw new GeneralSecurityException();
        byte[] plain = cipher(Cipher.DECRYPT_MODE, 2, received).doFinal(body);
        if (plain.length == 0 || plain[0] != 1) throw new GeneralSecurityException();
        received++;
        return new String(plain, 1, plain.length - 1, StandardCharsets.UTF_8);
    }
}
