package app.mhyai;

import android.content.Context;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.HashMap;
import java.util.Map;
import java.util.Random;

import ai.onnxruntime.OnnxTensor;
import ai.onnxruntime.OrtEnvironment;
import ai.onnxruntime.OrtSession;

/**
 * Suara tiruan di HP. Warna suara memakai OpenVoice V2 (MIT, MyShell.ai), pencocokan pembicara
 * memakai WeSpeaker ResNet34-LM (CC BY 4.0). Modelnya diunduh sekali saat pertama dipakai.
 */
final class VoiceLab {
    /** Kemiripan paling rendah agar dua rekaman dianggap orang yang sama. */
    static final double SAME = 0.55;
    private static final int RATE = 22050;
    private static final String HUB = "https://huggingface.co/";
    private static final String[][] MODELS = {
            {"warna.onnx", "moonbox-dev/OpenVoiceV2-ONNX/resolve/main/int8/converter.onnx", "17c254cb33ca437f192d80e3bdc9cfdde39620aeb995a472345352e393955b64"},
            {"ciri.onnx", "moonbox-dev/OpenVoiceV2-ONNX/resolve/main/int8/ref_encoder.onnx", "2e8b8b34c880b6f5759b31e7a8ee4ac0a5eeeca2362ec5d1270c10793703ad02"},
            {"orang.onnx", "Wespeaker/wespeaker-voxceleb-resnet34-LM/resolve/main/voxceleb_resnet34_LM.onnx", "7bb2f06e9df17cdf1ef14ee8a15ab08ed28e8d0ef5054ee135741560df2ec068"},
    };

    private final File dir;

    VoiceLab(Context c) { dir = new File(c.getFilesDir(), "mesin-suara"); }

    boolean ready() {
        for (String[] m : MODELS) if (!new File(dir, m[0]).exists()) return false;
        return true;
    }

    /** Unduh model yang belum ada. Isinya harus cocok dengan sidik SHA-256. */
    private void prepare() throws Exception {
        synchronized (VoiceLab.class) {
            dir.mkdirs();
            for (String[] m : MODELS) {
                File f = new File(dir, m[0]);
                if (f.exists()) continue;
                File part = new File(dir, m[0] + ".unduh");
                MessageDigest sha = MessageDigest.getInstance("SHA-256");
                HttpURLConnection h = (HttpURLConnection) new URL(HUB + m[1]).openConnection();
                h.setConnectTimeout(20000);
                h.setReadTimeout(30000);
                try {
                    if (h.getResponseCode() != 200) throw new IOException("Mesin suara gagal diunduh (" + h.getResponseCode() + "), coba lagi nanti");
                    try (InputStream in = h.getInputStream(); OutputStream o = new FileOutputStream(part)) {
                        byte[] buf = new byte[65536];
                        for (int n; (n = in.read(buf)) > 0; ) { o.write(buf, 0, n); sha.update(buf, 0, n); }
                    }
                } catch (java.net.SocketException | java.net.SocketTimeoutException | java.net.UnknownHostException e) {
                    throw new IOException("Mesin suara gagal diunduh, periksa internet");
                } finally {
                    h.disconnect();
                }
                StringBuilder hex = new StringBuilder();
                for (byte b : sha.digest()) hex.append(String.format("%02x", b));
                if (!hex.toString().equals(m[2])) { part.delete(); throw new IOException("Unduhan mesin suara rusak, coba lagi"); }
                if (!part.renameTo(f)) throw new IOException("Mesin suara gagal disimpan");
            }
        }
    }

    private interface Job<T> { T run(OrtEnvironment env, OrtSession s) throws Exception; }

    private <T> T with(int model, Job<T> job) throws Exception {
        prepare();
        OrtEnvironment env = OrtEnvironment.getEnvironment();
        try (OrtSession.SessionOptions o = new OrtSession.SessionOptions()) {
            o.setIntraOpNumThreads(Math.max(1, Math.min(4, Runtime.getRuntime().availableProcessors() / 2)));
            try (OrtSession s = env.createSession(new File(dir, MODELS[model][0]).getAbsolutePath(), o)) { return job.run(env, s); }
        }
    }

    private static OnnxTensor tensor(OrtEnvironment env, float[] a, long... shape) throws Exception {
        FloatBuffer b = ByteBuffer.allocateDirect(a.length * 4).order(ByteOrder.nativeOrder()).asFloatBuffer();
        b.put(a).rewind();
        return OnnxTensor.createTensor(env, b, shape);
    }

    private static float[] output(OrtSession.Result r) throws Exception {
        FloatBuffer b = ((OnnxTensor) r.get(0)).getFloatBuffer();
        float[] out = new float[b.remaining()];
        b.get(out);
        return out;
    }

    /** Menjalankan model bermasukan tunggal [1, bingkai, pita]. */
    private float[] embed(int model, float[][] frames) throws Exception {
        int width = frames[0].length;
        float[] flat = new float[frames.length * width];
        for (int t = 0; t < frames.length; t++) System.arraycopy(frames[t], 0, flat, t * width, width);
        return with(model, (env, s) -> {
            try (OnnxTensor in = tensor(env, flat, 1, frames.length, width);
                 OrtSession.Result r = s.run(java.util.Collections.singletonMap(s.getInputNames().iterator().next(), in))) {
                return output(r);
            }
        });
    }

    private static float[] head(float[] a, int max) { return a.length <= max ? a : Arrays.copyOf(a, max); }

    float[] tone(float[] audio, int rate) throws Exception {
        return embed(1, VoiceDsp.linear(VoiceDsp.resample(head(audio, rate * 30), rate, RATE)));
    }

    double similarity(float[] a, float[] b, int rate) throws Exception {
        float[] x = embed(2, VoiceDsp.fbank(VoiceDsp.resample(head(a, rate * 30), rate, 16000)));
        float[] y = embed(2, VoiceDsp.fbank(VoiceDsp.resample(head(b, rate * 30), rate, 16000)));
        return VoiceDsp.cosine(x, y);
    }

    /** Ciri suara contoh, hanya bila pembaca persetujuannya orang yang sama. Masukan WAV dari AudioClip. */
    byte[] print(byte[] sampleWav, byte[] consentWav) throws Exception {
        float[] sample = VoiceDsp.fromPcm(sampleWav, 44), consent = VoiceDsp.fromPcm(consentWav, 44);
        double same = similarity(sample, consent, AudioClip.RATE);
        if (!(same >= SAME))
            throw new IOException("Suara di dua rekaman itu terdengar seperti orang berbeda. Pakai rekaman yang jelas, tanpa musik atau suara orang lain");
        float[] tone = tone(sample, AudioClip.RATE);
        ByteBuffer b = ByteBuffer.allocate(tone.length * 4).order(ByteOrder.LITTLE_ENDIAN);
        b.asFloatBuffer().put(tone);
        return b.array();
    }

    byte[] change(byte[] pcm, int rate, byte[] toneBytes) throws Exception {
        float[] target = new float[toneBytes.length / 4];
        ByteBuffer.wrap(toneBytes).order(ByteOrder.LITTLE_ENDIAN).asFloatBuffer().get(target);
        return VoiceDsp.toPcm(change(VoiceDsp.fromPcm(pcm, 0), rate, target));
    }

    /** Diolah per potongan sekitar 8 detik yang dipotong di jeda, supaya memori tetap kecil. */
    float[] change(float[] audio, int rate, float[] target) throws Exception {
        float[] a = VoiceDsp.resample(audio, rate, RATE);
        if (a.length < 2048) return a;
        float[] source = tone(a, RATE);
        return with(0, (env, s) -> {
            float[] out = new float[a.length];
            Random random = new Random(1);
            for (int from = 0; from < a.length; ) {
                int to = a.length;
                if (to - from > 11 * RATE) to = VoiceDsp.quietest(a, from + 5 * RATE, from + 9 * RATE, RATE / 20);
                float[][] spec = VoiceDsp.linear(Arrays.copyOfRange(a, from, to));
                int t = spec.length;
                float[] flat = new float[513 * t], noise = new float[192 * t];
                for (int i = 0; i < t; i++) for (int k = 0; k < 513; k++) flat[k * t + i] = spec[i][k];
                for (int i = 0; i < noise.length; i++) noise[i] = (float) random.nextGaussian();
                Map<String, OnnxTensor> in = new HashMap<>();
                try {
                    in.put("spec", tensor(env, flat, 1, 513, t));
                    in.put("noise", tensor(env, noise, 1, 192, t));
                    in.put("src_se", tensor(env, source, 1, 256, 1));
                    in.put("tgt_se", tensor(env, target, 1, 256, 1));
                    try (OrtSession.Result r = s.run(in)) {
                        float[] part = output(r);
                        System.arraycopy(part, 0, out, from, Math.min(part.length, to - from));
                    }
                } finally {
                    for (OnnxTensor x : in.values()) x.close();
                }
                from = to;
            }
            return out;
        });
    }
}
