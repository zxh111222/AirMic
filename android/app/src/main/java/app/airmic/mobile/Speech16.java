package app.airmic.mobile;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;

/** Continuous 48 to 16 kHz FIR decimator. Same Q15 taps as src/speech.go. */
final class Speech16 {
    private static final int[] FILTER = {0,0,0,1,1,0,-2,-5,-4,2,11,14,5,-14,-29,-24,5,43,57,26,-40,-94,-86,0,114,166,93,-81,-238,-240,-40,249,410,273,-130,-537,-608,-190,513,1002,797,-171,-1378,-1899,-933,1649,5087,8023,9172};
    private final short[] window = new short[96+960];

    void reset() { Arrays.fill(window,(short)0); }

    byte[] convert(byte[] packet) {
        if (packet.length != 1920) throw new IllegalArgumentException("Invalid audio frame");
        ByteBuffer.wrap(packet).order(ByteOrder.LITTLE_ENDIAN).asShortBuffer().get(window,96,960);
        ByteBuffer out = ByteBuffer.allocate(640).order(ByteOrder.LITTLE_ENDIAN);
        for (int i = 0; i < 960; i += 3) {
            int sum = FILTER[48] * window[i+48];
            for (int j = 0; j < 48; j++) sum += FILTER[j] * (window[i+j] + window[i+96-j]);
            out.putShort((short)Math.min(32767,Math.max(-32768,(sum+16384)>>15)));
        }
        System.arraycopy(window,960,window,0,96);
        return out.array();
    }
}
