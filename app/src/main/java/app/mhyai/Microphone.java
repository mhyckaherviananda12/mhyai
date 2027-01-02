package app.mhyai;

import android.annotation.SuppressLint;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;

import java.io.IOException;
import java.util.Arrays;

/** Merekam bacaan kalimat izin, paling lama 20 detik. Hasilnya WAV 24 kHz mono dan hanya ada di memori. */
final class Microphone {
    private static final int RATE = 48000, MOST = 20 * RATE;
    private AudioRecord record;
    private Thread reader;
    private volatile boolean on;
    private short[] data;
    private volatile int size;

    /** Kosong bila berhasil mulai. Izin mikrofonnya sudah diperiksa pemanggilnya. */
    @SuppressLint("MissingPermission")
    synchronized String start() {
        try { stop(); } catch (IOException ignored) { }
        try {
            int least = AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT);
            record = new AudioRecord(MediaRecorder.AudioSource.MIC, RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, Math.max(least, RATE / 2));
            if (record.getState() != AudioRecord.STATE_INITIALIZED) throw new IllegalStateException();
            record.startRecording();
        } catch (RuntimeException e) {
            if (record != null) record.release();
            record = null;
            return "Mikrofonnya tidak bisa dipakai, mungkin sedang dipakai aplikasi lain";
        }
        data = new short[MOST];
        size = 0;
        on = true;
        final AudioRecord r = record;
        reader = new Thread(() -> {
            while (on && size < MOST) {
                int n = r.read(data, size, Math.min(4800, MOST - size));
                if (n <= 0) break;
                size += n;
            }
        }, "mikrofon");
        reader.start();
        return "";
    }

    /** Berhenti dan ambil hasilnya, atau null bila tidak ada yang terekam. */
    synchronized byte[] stop() throws IOException {
        if (record == null) return null;
        on = false;
        try { reader.join(1500); } catch (InterruptedException ignored) { }
        try { record.stop(); } catch (IllegalStateException ignored) { }
        record.release();
        record = null;
        short[] all = Arrays.copyOf(data, size);
        data = null;
        if (all.length < RATE / 2) return null;
        float[] a = new float[all.length];
        for (int i = 0; i < a.length; i++) a[i] = all[i] / 32768f;
        float[] b = VoiceDsp.resample(a, RATE, AudioClip.RATE);
        short[] out = new short[b.length];
        for (int i = 0; i < out.length; i++) out[i] = (short) Math.round(Math.max(-1, Math.min(1, b[i])) * 32767);
        return AudioClip.wav(out);
    }
}
