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
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Random;

import ai.onnxruntime.NodeInfo;
import ai.onnxruntime.OnnxJavaType;
import ai.onnxruntime.OnnxTensor;
import ai.onnxruntime.OrtEnvironment;
import ai.onnxruntime.OrtSession;
import ai.onnxruntime.TensorInfo;

/**
 * Suara tiruan di HP. Ucapannya dibuat Pocket TTS Indonesia (CC BY 4.0, anak10thn dan Kyutai),
 * pencocokan pembicara memakai WeSpeaker ResNet34-LM (CC BY 4.0). Modelnya diunduh sekali.
 */
final class VoiceLab {
    /** Kemiripan paling rendah agar dua rekaman dianggap orang yang sama. */
    static final double SAME = 0.55;
    static final int RATE = AudioClip.RATE;
    private static final int PROMPT = 12 * RATE, FRAME = 1920, WIDTH = 1024, LATENT = 32, PRINT = 256;
    private static final float TEMPERATURE = 0.3f, END = -6f;
    /** Langkah tambahan sesudah tanda selesai, karena ekor kata terakhir masih berbunyi. */
    private static final int TAIL = 10;
    /** Detik per huruf paling cepat yang masih wajar. */
    private static final double SHORTEST = 0.04;
    private static final String HUB = "https://huggingface.co/";
    private static final String POCKET = "anak10thn/pocket-tts-indonesian/resolve/382fe85ca848546efb04bf1b7fdba78c6396e2ce/onnx/";
    private static final String[][] MODELS = {
            {"penyandi.onnx", POCKET + "mimi_encoder.onnx", "ec1ec959af10d161776a4385043448409e371312ceed5d7ff2ee7e47c24b766a"},
            {"teks.onnx", POCKET + "text_conditioner.onnx", "f3927e4c01994d1aaad306820aead1033cabc30bb3ac43469ff9919a3d2006e7"},
            {"orang.onnx", "Wespeaker/wespeaker-voxceleb-resnet34-LM/resolve/f0c48c298fd835726c27956a5d617bad7115627e/voxceleb_resnet34_LM.onnx", "7bb2f06e9df17cdf1ef14ee8a15ab08ed28e8d0ef5054ee135741560df2ec068"},
            {"utama.onnx", POCKET + "flow_lm_main_int8.onnx", "dba97a71fdb9f099165298f930936d170a42d14967d1fb0ab6853a84a7fef026"},
            {"alir.onnx", POCKET + "flow_lm_flow_int8.onnx", "5160e2a82d0ce3839c048b3da413ab8c2fa330202a7dd00b55fe81934b8e0791"},
            {"pembaca.onnx", POCKET + "mimi_decoder_int8.onnx", "a05a81992037d3322e8945c3c7884e7a1f31b31932bdb550e5ee2861f2a6f79d"},
            {"kamus.model", POCKET + "tokenizer.model", "3ae0af2658bf8f54c6720603b4d965cad97d67cb0f245636d0eb23ff4f865fd8"},
            {"awal.npy", POCKET + "bos_before_voice.npy", "2c52fe74873052f8daa1d0e6ff079c474b184ec2165c20cc4e5bca41ff9bbf0c"},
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
            for (String old : new String[]{"warna.onnx", "ciri.onnx"}) new File(dir, old).delete(); // mesin versi lama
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

    /** Sesi model yang dibuka bersama dan ditutup bersama, supaya memori lekas kembali. */
    private final class Models implements AutoCloseable {
        final OrtEnvironment env = OrtEnvironment.getEnvironment();
        final OrtSession[] s = new OrtSession[6];

        Models(int... which) throws Exception {
            prepare();
            try (OrtSession.SessionOptions o = new OrtSession.SessionOptions()) {
                o.setIntraOpNumThreads(Math.max(1, Math.min(4, Runtime.getRuntime().availableProcessors() / 2)));
                for (int i : which) s[i] = env.createSession(new File(dir, MODELS[i][0]).getAbsolutePath(), o);
            } catch (Throwable e) {
                close();
                throw e;
            }
        }

        OnnxTensor floats(float[] a, long... shape) throws Exception {
            FloatBuffer b = ByteBuffer.allocateDirect(a.length * 4).order(ByteOrder.nativeOrder()).asFloatBuffer();
            b.put(a).rewind();
            return OnnxTensor.createTensor(env, b, shape);
        }

        /** Keadaan awal model berurutan, semuanya nol kecuali penanda pertama. */
        Map<String, OnnxTensor> fresh(int model, int skip) throws Exception {
            Map<String, OnnxTensor> out = new LinkedHashMap<>();
            int i = 0;
            for (Map.Entry<String, NodeInfo> e : s[model].getInputInfo().entrySet()) {
                if (i++ < skip) continue;
                TensorInfo t = (TensorInfo) e.getValue().getInfo();
                long[] shape = t.getShape();
                int n = 1;
                for (long x : shape) n *= (int) x;
                OnnxTensor v;
                if (t.type == OnnxJavaType.BOOL) v = OnnxTensor.createTensor(env, new boolean[]{true});
                else if (t.type == OnnxJavaType.INT64) v = OnnxTensor.createTensor(env, new long[n]);
                else if (t.type == OnnxJavaType.FLOAT16) v = OnnxTensor.createTensor(env, ByteBuffer.allocateDirect(n * 2).order(ByteOrder.nativeOrder()), shape, OnnxJavaType.FLOAT16);
                else v = floats(new float[n], shape);
                out.put(e.getKey(), v);
            }
            return out;
        }

        @Override public void close() {
            for (OrtSession x : s) if (x != null) try { x.close(); } catch (Exception ignored) { }
        }
    }

    private static float[] output(OrtSession.Result r, int i) throws Exception {
        FloatBuffer b = ((OnnxTensor) r.get(i)).getFloatBuffer();
        float[] out = new float[b.remaining()];
        b.get(out);
        return out;
    }

    /** Keluaran keadaan dipasang kembali sebagai masukan langkah berikutnya. */
    private static Map<String, OnnxTensor> next(Map<String, OnnxTensor> names, OrtSession.Result r, int skip) {
        Map<String, OnnxTensor> out = new LinkedHashMap<>();
        int i = skip;
        for (String n : names.keySet()) out.put(n, (OnnxTensor) r.get(i++));
        return out;
    }

    private static void closeAll(Map<String, OnnxTensor> m) { for (OnnxTensor t : m.values()) t.close(); }

    private static float[] head(float[] a, int max) { return a.length <= max ? a : Arrays.copyOf(a, max); }

    private static float[] person(Models m, float[] audio) throws Exception {
        float[][] frames = VoiceDsp.fbank(VoiceDsp.resample(head(audio, RATE * 30), RATE, 16000));
        float[] flat = new float[frames.length * 80];
        for (int t = 0; t < frames.length; t++) System.arraycopy(frames[t], 0, flat, t * 80, 80);
        try (OnnxTensor in = m.floats(flat, 1, frames.length, 80);
             OrtSession.Result r = m.s[2].run(Collections.singletonMap(m.s[2].getInputNames().iterator().next(), in))) {
            return output(r, 0);
        }
    }

    double similarity(float[] a, float[] b) throws Exception {
        try (Models m = new Models(2)) { return VoiceDsp.cosine(person(m, a), person(m, b)); }
    }

    /** Ciri suara contoh dari satu rekaman WAV dari AudioClip. */
    byte[] print(byte[] sampleWav) throws Exception {
        return learn(VoiceDsp.fromPcm(sampleWav, 44));
    }

    /** Isinya ciri pembicara untuk menilai hasil, contoh suara yang sudah disandikan, lalu catatan gaya bicaranya. */
    byte[] learn(float[] sample) throws Exception {
        float[] clean = VoiceDsp.tidy(sample, RATE);
        if (clean.length < RATE) throw new IOException("Suaranya terlalu pelan atau sunyi");
        float[] prompt = head(clean, PROMPT);
        try (Models m = new Models(0, 2)) {
            float[] who = person(m, sample), code;
            try (OnnxTensor in = m.floats(prompt, 1, 1, prompt.length); OrtSession.Result r = m.s[0].run(Collections.singletonMap("audio", in))) {
                code = output(r, 0);
            }
            float[] style = VoicePace.style(sample, RATE);
            ByteBuffer b = ByteBuffer.allocate((who.length + code.length + style.length) * 4).order(ByteOrder.LITTLE_ENDIAN);
            b.asFloatBuffer().put(who).put(code).put(style);
            return b.array();
        }
    }

    /** Membacakan teks dengan suara yang sudah dipelajari. Hasilnya PCM 24 kHz. */
    byte[] speak(String text, byte[] voice) throws Exception {
        float[] all = new float[voice.length / 4];
        ByteBuffer.wrap(voice).order(ByteOrder.LITTLE_ENDIAN).asFloatBuffer().get(all);
        // Suara yang ditambahkan sebelum ada catatan gaya tetap bisa dipakai, hanya lajunya memakai perkiraan umum.
        float[] style = null;
        if (all.length > PRINT + WIDTH && (all.length - PRINT) % WIDTH == VoicePace.STYLE) {
            float[] tail = Arrays.copyOfRange(all, all.length - VoicePace.STYLE, all.length);
            if (VoicePace.isStyle(tail)) { style = tail; all = Arrays.copyOf(all, all.length - VoicePace.STYLE); }
        }
        if ((all.length - PRINT) % WIDTH != 0 || all.length < PRINT + WIDTH)
            throw new IOException("Suara ini dari versi lama. Hapus di aplikasi MhyAi lalu tambahkan lagi");
        float[] who = Arrays.copyOf(all, PRINT);
        String plain = WordPieces.plain(text);
        if (plain.isEmpty()) throw new IOException("Tidak ada kata yang bisa dibacakan");

        try (Models m = new Models(1, 2, 3, 4, 5)) {
            WordPieces words = new WordPieces(read("kamus.model"));
            byte[] npy = read("awal.npy");
            float[] prompt = new float[all.length - PRINT + WIDTH];
            ByteBuffer.wrap(npy, npy.length - WIDTH * 4, WIDTH * 4).order(ByteOrder.LITTLE_ENDIAN).asFloatBuffer().get(prompt, 0, WIDTH);
            System.arraycopy(all, PRINT, prompt, WIDTH, all.length - PRINT);

            List<String> chunks = words.chunks(plain, 50);
            int tries = plain.length() <= 160 ? 3 : 2;
            List<VoicePart> parts = new ArrayList<>();
            double[] pause = new double[chunks.size()];
            Map<String, OnnxTensor> blank = m.fresh(3, 2);
            try (OrtSession.Result heard = step(m, new float[0], prompt, blank)) {
                Map<String, OnnxTensor> ready = next(blank, heard, 2);
                Random random = new Random();
                for (int k = 0; k < chunks.size(); k++) {
                    String chunk = chunks.get(k);
                    // Hasilnya selalu sedikit berbeda, jadi dibuat beberapa kali lalu diambil yang suara, laju, dan nadanya paling seperti orangnya.
                    // Yang terlalu pendek berarti terpotong, diganti dengan percobaan tambahan.
                    double least = chunk.length() * SHORTEST;
                    long[] ids = words.encode(WordPieces.closed(chunk));
                    List<VoicePart> made = new ArrayList<>();
                    VoicePart longest = null;
                    for (int i = 0; i < tries + 3 && made.size() < tries; i++) {
                        VoicePart p = say(m, ready, ids, least, random);
                        if (longest == null || p.spoken > longest.spoken) longest = p;
                        if (p.spoken >= least * RATE) made.add(p);
                    }
                    if (made.isEmpty()) made.add(longest);
                    double[] lengths = new double[made.size()];
                    for (int i = 0; i < lengths.length; i++) lengths[i] = made.get(i).spoken;
                    Arrays.sort(lengths);
                    double usual = (lengths[(lengths.length - 1) / 2] + lengths[lengths.length / 2]) / 2;
                    VoicePart best = made.get(0);
                    double score = -9;
                    for (VoicePart p : made) {
                        double s = p.spoken < RATE / 4 ? -5 : VoicePace.score(VoiceDsp.cosine(who, person(m, p.speech())), p.speech(), RATE, chunk, style);
                        if (p.spoken < usual * 0.75 || p.spoken > usual * 1.3) s -= 1; // kurang kata, atau ada kata yang terulang
                        if (s > score) { score = s; best = p; }
                    }
                    if (best.spoken >= RATE / 4) best = best.pace(RATE, VoicePace.longer(best.speech(), RATE, chunk, style));
                    int longer = chunk.length() - chunk.replace("~", "").length();
                    parts.add(longer == 0 ? best : best.stretch(RATE, longer * 0.25, chunk.matches(".*[mnglry][,.?!]?~+")));
                    boolean whole = chunk.replace("~", "").matches(".*[.?!]");
                    pause[k] = k + 1 == chunks.size() ? 0.3 : longer > 0 ? (whole ? 0.42 : 0.15) : chunk.endsWith(",") ? 0.2 : 0.42;
                    // Orang yang bicaranya pelan jedanya lebih panjang, yang cepat lebih rapat.
                    if (k + 1 < chunks.size() && !chunk.endsWith(",")) pause[k] *= Math.max(0.75, Math.min(1.4, 5.4 / VoicePace.target(chunk, style)));
                }
            } finally {
                closeAll(blank);
            }
            return VoiceDsp.toPcm(VoicePart.join(parts, pause, RATE));
        }
    }

    private byte[] read(String name) throws IOException { return MediaTools.readAll(new FileInputStream(new File(dir, name))); }

    private static OrtSession.Result step(Models m, float[] sequence, float[] text, Map<String, OnnxTensor> state) throws Exception {
        Map<String, OnnxTensor> in = new HashMap<>(state);
        try (OnnxTensor a = m.floats(sequence, 1, sequence.length / LATENT, LATENT); OnnxTensor b = m.floats(text, 1, text.length / WIDTH, WIDTH)) {
            in.put("sequence", a);
            in.put("text_embeddings", b);
            return m.s[3].run(in);
        }
    }

    private static VoicePart say(Models m, Map<String, OnnxTensor> ready, long[] ids, double least, Random random) throws Exception {
        float[] text;
        try (OnnxTensor in = OnnxTensor.createTensor(m.env, new long[][]{ids}); OrtSession.Result r = m.s[1].run(Collections.singletonMap("token_ids", in))) {
            text = output(r, 0);
        }
        List<float[]> latents = new ArrayList<>();
        int end = -1;
        OrtSession.Result last = step(m, new float[0], text, ready);
        try {
            float[] now = new float[LATENT];
            Arrays.fill(now, Float.NaN);
            int limit = (int) ((ids.length / 3.0 + 2) * 12.5) + TAIL;
            for (int k = 0; k < limit; k++) {
                OrtSession.Result r = step(m, now, new float[0], next(ready, last, 2));
                last.close();
                last = r;
                if (end < 0 && k >= least * 12.5 && output(r, 1)[0] > END) end = k;
                if (end >= 0 && k >= end + TAIL) break;
                float[] x = new float[LATENT];
                for (int i = 0; i < LATENT; i++) x[i] = (float) (random.nextGaussian() * Math.sqrt(TEMPERATURE));
                try (OnnxTensor c = m.floats(output(r, 0), WIDTH); OnnxTensor s = m.floats(new float[]{0}, 1, 1);
                     OnnxTensor t = m.floats(new float[]{1}, 1, 1); OnnxTensor n = m.floats(x, 1, LATENT)) {
                    Map<String, OnnxTensor> in = new HashMap<>();
                    in.put("c", c);
                    in.put("s", s);
                    in.put("t", t);
                    in.put("x", n);
                    try (OrtSession.Result f = m.s[4].run(in)) {
                        float[] d = output(f, 0);
                        for (int i = 0; i < LATENT; i++) x[i] += d[i];
                    }
                }
                latents.add(x);
                now = x;
            }
        } finally {
            last.close();
        }
        return VoicePart.find(decode(m, latents), RATE, Math.max(0, end < 0 ? latents.size() - 1 : end - 1) * FRAME);
    }

    private static float[] decode(Models m, List<float[]> latents) throws Exception {
        float[] out = new float[latents.size() * FRAME];
        Map<String, OnnxTensor> first = m.fresh(5, 1), state = first;
        OrtSession.Result last = null;
        try {
            for (int from = 0; from < latents.size(); from += 12) {
                int n = Math.min(12, latents.size() - from);
                float[] flat = new float[n * LATENT];
                for (int i = 0; i < n; i++) System.arraycopy(latents.get(from + i), 0, flat, i * LATENT, LATENT);
                Map<String, OnnxTensor> in = new HashMap<>(state);
                try (OnnxTensor l = m.floats(flat, 1, n, LATENT)) {
                    in.put("latent", l);
                    OrtSession.Result r = m.s[5].run(in);
                    if (last != null) last.close();
                    last = r;
                }
                float[] a = output(last, 0);
                System.arraycopy(a, 0, out, from * FRAME, Math.min(a.length, n * FRAME));
                state = next(first, last, 1);
            }
        } finally {
            if (last != null) last.close();
            closeAll(first);
        }
        return out;
    }
}
