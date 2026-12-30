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
    private static final float END = -6f;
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
    private final Context context;

    VoiceLab(Context c) { context = c; dir = new File(c.getFilesDir(), "mesin-suara"); }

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

    /**
     * Isinya ciri pembicara untuk menilai hasil, contoh suara yang sudah disandikan, lalu catatan gaya bicaranya.
     * Dari rekaman yang cukup panjang ikut disimpan bagian paling bertenaga dan paling pelan, dipakai saat emosinya cocok.
     */
    byte[] learn(float[] sample) throws Exception {
        float[] clean = VoiceDsp.tidy(sample, RATE);
        if (clean.length < RATE) throw new IOException("Suaranya terlalu pelan atau sunyi");
        try (Models m = new Models(0, 2)) {
            float[] who = person(m, sample), code = encode(m, head(clean, PROMPT)), style = VoicePace.style(sample, RATE);
            Map<String, byte[]> box = new LinkedHashMap<>();
            box.put("", bytes(who, code, style));
            int[] peaks = VoiceMood.peaks(clean, RATE);
            String[] names = {"kuat", "pelan"};
            for (int i = 0; i < 2; i++) if (peaks[i] >= 0)
                box.put(names[i], bytes(encode(m, Arrays.copyOfRange(clean, peaks[i], Math.min(clean.length, peaks[i] + VoiceMood.PIECE * RATE)))));
            return box.size() == 1 ? box.get("") : VoiceBox.pack(box);
        }
    }

    private static float[] encode(Models m, float[] audio) throws Exception {
        try (OnnxTensor in = m.floats(audio, 1, 1, audio.length); OrtSession.Result r = m.s[0].run(Collections.singletonMap("audio", in))) { return output(r, 0); }
    }

    private static byte[] bytes(float[]... all) {
        int n = 0;
        for (float[] a : all) n += a.length;
        ByteBuffer b = ByteBuffer.allocate(n * 4).order(ByteOrder.LITTLE_ENDIAN);
        for (float[] a : all) for (float x : a) b.putFloat(x);
        return b.array();
    }

    private static float[] floats(byte[] data) {
        float[] out = new float[data.length / 4];
        ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN).asFloatBuffer().get(out);
        return out;
    }

    /** Satu orang yang suaranya sudah dipelajari. */
    private static final class Person {
        final float[] who, code, style;

        Person(byte[] data) throws IOException {
            float[] all = floats(data), found = null;
            // Suara yang ditambahkan sebelum ada catatan gaya tetap bisa dipakai, hanya lajunya memakai perkiraan umum.
            if (all.length > PRINT + WIDTH && (all.length - PRINT) % WIDTH == VoicePace.STYLE) {
                float[] tail = Arrays.copyOfRange(all, all.length - VoicePace.STYLE, all.length);
                if (VoicePace.isStyle(tail)) { found = tail; all = Arrays.copyOf(all, all.length - VoicePace.STYLE); }
            }
            if ((all.length - PRINT) % WIDTH != 0 || all.length < PRINT + WIDTH)
                throw new IOException("Suara ini dari versi lama. Hapus di aplikasi MhyAi lalu tambahkan lagi");
            style = found;
            who = Arrays.copyOf(all, PRINT);
            code = Arrays.copyOfRange(all, PRINT, all.length);
        }
    }

    /** Contoh suara yang paling cocok untuk satu emosi. Tanpa contoh khusus, dipakai suara biasanya. */
    private static String sampleFor(Map<String, byte[]> box, VoiceMood mood) {
        for (String s : mood.samples) if (box.containsKey(s)) return s;
        return "";
    }

    private static final java.util.regex.Pattern TAG = java.util.regex.Pattern.compile("\\[([a-z]+)\\]");
    /** Keras ucapan biasa, supaya beda antara lembut dan marah selalu terdengar. */
    private static final double LEVEL = 0.1;

    /**
     * Membacakan teks dengan suara yang sudah dipelajari. Hasilnya PCM 24 kHz. Penanda seperti [marah] berlaku sampai
     * penanda berikutnya, sedangkan [ketawa], [napas], dan [terkesiap] menjadi bunyi di tempat itu.
     */
    byte[] speak(String text, byte[] voice) throws Exception {
        Map<String, byte[]> box = VoiceBox.open(voice);
        if (VoiceBox.open(box.get("")).size() > 1) { // contoh emosi buatan pemiliknya membungkus berkas suara aslinya
            Map<String, byte[]> own = VoiceBox.open(box.remove(""));
            own.putAll(box);
            box = own;
        }
        Person person = new Person(box.get(""));

        List<String[]> pieces = new ArrayList<>(); // nama emosi atau bunyi, lalu teksnya
        java.util.regex.Matcher tag = TAG.matcher(text);
        String mood = "biasa";
        int at = 0;
        boolean words = false;
        for (boolean more = true; more; ) {
            more = tag.find();
            String plain = WordPieces.plain(text.substring(at, more ? tag.start() : text.length()));
            if (!plain.isEmpty()) { pieces.add(new String[]{mood, plain}); words = true; }
            if (!more) break;
            at = tag.end();
            if (VoiceSounds.is(tag.group(1))) pieces.add(new String[]{tag.group(1), null});
            else mood = tag.group(1);
        }
        if (pieces.isEmpty()) throw new IOException("Tidak ada kata yang bisa dibacakan");

        List<VoicePart> parts = new ArrayList<>();
        List<Double> pause = new ArrayList<>();
        Map<Integer, String> sounds = new HashMap<>();
        if (words) try (Models m = new Models(1, 2, 3, 4, 5)) {
            WordPieces dictionary = new WordPieces(read("kamus.model"));
            byte[] npy = read("awal.npy");
            float[] start = floats(Arrays.copyOfRange(npy, npy.length - WIDTH * 4, npy.length));
            int length = 0;
            for (String[] p : pieces) if (p[1] != null) length += p[1].length();
            int tries = length <= 160 ? 3 : 2;
            Map<String, Voice> voices = new HashMap<>();
            Random random = new Random();
            try {
                for (String[] p : pieces) {
                    if (p[1] == null) {
                        if (!pause.isEmpty()) pause.set(pause.size() - 1, 0.16);
                        sounds.put(parts.size(), p[0]);
                        parts.add(null);
                        pause.add(0.2);
                        continue;
                    }
                    VoiceMood feel = VoiceMood.of(p[0]);
                    String sample = sampleFor(box, feel);
                    Voice v = voices.get(sample);
                    if (v == null) {
                        // Contoh emosi dari pemiliknya berupa ciri suara lengkap, yang dipetik mesin hanya sandinya.
                        byte[] raw = box.get(sample);
                        float[] code = sample.isEmpty() ? person.code : sample.equals("kuat") || sample.equals("pelan") ? floats(raw) : new Person(VoiceBox.open(raw).get("")).code;
                        voices.put(sample, v = new Voice(m, start, code));
                    }
                    List<String> chunks = dictionary.chunks(p[1], 50);
                    float[] style = feel.shift(person.style);
                    for (int k = 0; k < chunks.size(); k++) {
                        String chunk = chunks.get(k);
                        parts.add(best(m, v, dictionary, chunk, tries, random, person, style, feel));
                        int longer = chunk.length() - chunk.replace("~", "").length();
                        boolean whole = chunk.replace("~", "").matches(".*[.?!]");
                        double rest = longer > 0 ? (whole ? 0.42 : 0.15) : chunk.endsWith(",") ? 0.2 : 0.42;
                        // Orang yang bicaranya pelan jedanya lebih panjang, yang cepat lebih rapat.
                        if (!chunk.endsWith(",")) rest *= Math.max(0.7, Math.min(1.5, 5.4 / VoicePace.target(chunk, style)));
                        pause.add(rest);
                    }
                }
            } finally {
                for (Voice v : voices.values()) v.close();
            }
        } else for (String[] p : pieces) { sounds.put(parts.size(), p[0]); parts.add(null); pause.add(0.2); }

        // Bunyi dibuat paling akhir, karena warnanya mengikuti ucapan yang sudah jadi.
        float[] spoken = new float[0];
        for (VoicePart p : parts) if (p != null && spoken.length < RATE * 6) {
            float[] more = p.speech();
            int n = spoken.length;
            spoken = Arrays.copyOf(spoken, n + more.length);
            System.arraycopy(more, 0, spoken, n, more.length);
        }
        double middle = person.style != null && person.style[5] != 0 ? person.style[5] : VoicePace.middle(spoken, RATE);
        for (Map.Entry<Integer, String> e : sounds.entrySet()) parts.set(e.getKey(), sound(e.getValue(), box, spoken, middle));

        double[] rest = new double[pause.size()];
        for (int i = 0; i < rest.length; i++) rest[i] = i + 1 == rest.length ? 0.3 : pause.get(i);
        float[] out = VoicePart.join(parts, rest, RATE);
        VoiceMood.soften(out);
        return VoiceDsp.toPcm(out);
    }

    /** Rekaman ketawa atau napas milik orangnya bila ada, kalau tidak contoh umum yang disesuaikan. */
    private VoicePart sound(String name, Map<String, byte[]> box, float[] spoken, double middle) throws IOException {
        float[] a;
        byte[] own = box.get(name);
        if (own != null && own.length > 44) a = VoiceDsp.tidy(VoiceDsp.fromPcm(own, 44), RATE);
        else a = VoiceSounds.fit(VoiceDsp.fromPcm(MediaTools.readAll(context.getAssets().open(VoiceSounds.file(name, middle, new Random()))), 44), spoken, middle, RATE);
        return VoicePart.clip(VoiceMood.scale(a, RATE, LEVEL * (name.equals("ketawa") ? 0.95 : 0.55)));
    }

    /** Mesin yang sudah mendengarkan satu contoh suara, siap mengucapkan apa saja. */
    private static final class Voice implements AutoCloseable {
        final Map<String, OnnxTensor> blank, ready;
        final OrtSession.Result heard;

        Voice(Models m, float[] start, float[] code) throws Exception {
            float[] prompt = Arrays.copyOf(start, WIDTH + code.length);
            System.arraycopy(code, 0, prompt, WIDTH, code.length);
            blank = m.fresh(3, 2);
            OrtSession.Result r = null;
            try { r = step(m, new float[0], prompt, blank); } finally { if (r == null) closeAll(blank); }
            heard = r;
            ready = next(blank, heard, 2);
        }

        @Override public void close() { heard.close(); closeAll(blank); }
    }

    /**
     * Hasil mesin selalu sedikit berbeda, jadi dibuat beberapa kali lalu diambil yang suara, laju, dan nadanya paling seperti
     * orangnya saat beremosi itu. Yang terlalu pendek berarti terpotong, diganti dengan percobaan tambahan.
     */
    private static VoicePart best(Models m, Voice v, WordPieces words, String chunk, int tries, Random random, Person person, float[] style, VoiceMood feel) throws Exception {
        double least = chunk.length() * SHORTEST;
        long[] ids = words.encode(WordPieces.closed(chunk));
        List<VoicePart> made = new ArrayList<>();
        VoicePart longest = null;
        for (int i = 0; i < tries + 3 && made.size() < tries; i++) {
            VoicePart p = say(m, v.ready, ids, least, random, feel.heat);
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
            double s = p.spoken < RATE / 4 ? -5 : VoicePace.score(VoiceDsp.cosine(person.who, person(m, p.speech())), p.speech(), RATE, chunk, style);
            if (p.spoken < usual * 0.75 || p.spoken > usual * 1.3) s -= 1; // kurang kata, atau ada kata yang terulang
            if (s > score) { score = s; best = p; }
        }
        if (best.spoken >= RATE / 4) {
            best = best.with(feel.apply(best.sound(), RATE, person.style));
            double pace = VoicePace.longer(best.speech(), RATE, chunk, style);
            // Suara lama belum punya catatan laju, jadi laju emosinya dipasang langsung.
            best = best.pace(RATE, person.style == null ? pace / feel.pace : pace);
        }
        int longer = chunk.length() - chunk.replace("~", "").length();
        if (longer > 0) best = best.stretch(RATE, longer * 0.25, chunk.matches(".*[mnglry][,.?!]?~+"));
        return best.level(RATE, LEVEL * Math.pow(10, feel.loud / 20));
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

    private static VoicePart say(Models m, Map<String, OnnxTensor> ready, long[] ids, double least, Random random, float heat) throws Exception {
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
                for (int i = 0; i < LATENT; i++) x[i] = (float) (random.nextGaussian() * Math.sqrt(heat));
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
