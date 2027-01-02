package app.mhyai;

import java.io.IOException;

/**
 * Pintu ke mesin suara yang jauh lebih mirip, yaitu ZONOS3-Mini dari Zyphra (kode MIT, model Apache 2.0) yang berjalan di HP.
 * Isinya di cpp/suara.cpp. Hanya dipakai untuk suara yang pemiliknya sudah membaca kalimat izin.
 */
final class VoiceTwin {
    /** Ciri suara dari rekaman 16 kHz. */
    static native float[] learn(String model, float[] pcm, int threads) throws IOException;

    static native long openPen(String model, int threads) throws IOException;
    /** Satu ucapan dalam bentuk sandi. Isi pertama bingkai akhirnya, atau -1 bila tidak pernah selesai, lalu panjang sunyi pembukanya. */
    static native int[] write(long pen, String text, float[] who, float guide, int seed, int most) throws IOException;
    static native void closePen(long pen);

    static native long openMouth(String model, int threads) throws IOException;
    /** Sandi menjadi suara 44,1 kHz. */
    static native float[] speakOut(long mouth, int[] made) throws IOException;
    static native void closeMouth(long mouth);

    private VoiceTwin() { }
}
