package app.mhyai;

import android.content.Context;

import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.FloatBuffer;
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
 * Suara yang pemiliknya sudah membaca kalimat izin memakai mesin yang jauh lebih mirip, lihat VoiceTwin.
 */
final class VoiceLab {
    /** Kemiripan paling rendah agar dua rekaman dianggap orang yang sama. */
    static final double SAME = 0.55;
    static final int RATE = AudioClip.RATE;
    /** Kemiripan paling rendah antara yang membaca kalimat izin dan rekamannya. */
    private static final double CONSENTING = 0.5;
    /** Nama isian di berkas suara untuk ciri mesin yang mirip dan tanda izin pemiliknya. Dibaca juga oleh mesin Go. */
    static final String TWIN = "kembar", CONSENT = "izin";
    /** Seberapa kuat mesin yang mirip berpegang pada suara contohnya. Lebih dari ini kata-katanya mulai kabur. */
    private static final float GUIDE = 1.5f;
    private static final int PROMPT = 12 * RATE, FRAME = 1920, WIDTH = 1024, LATENT = 32, PRINT = 256;
    private static final float TEMPERATURE = 0.3f, END = -6f;
    /** Langkah tambahan sesudah tanda selesai, karena ekor kata terakhir masih berbunyi. */
    private static final int TAIL = 10;
    /** Detik per huruf paling cepat yang masih wajar. */
    private static final double SHORTEST = 0.04;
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

    /** Unduh model yang belum ada. */
    private void prepare() throws Exception {
        for (String old : new String[]{"warna.onnx", "ciri.onnx"}) new File(dir, old).delete(); // mesin versi lama
        for (String[] m : MODELS) ModelStore.fetch(dir, m, null);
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

    /** Tambahkan ciri untuk mesin yang mirip ke berkas suaranya. */
    static byte[] withTwin(byte[] voice, byte[] twin) {
        Map<String, byte[]> box = VoiceBox.open(voice);
        box.put(TWIN, twin);
        return VoiceBox.pack(box);
    }

    /** Ciri suara untuk mesin yang mirip, dari rekaman yang sama. */
    static byte[] twinPrint(float[] sample, File model, int threads) throws IOException {
        return bytes(VoiceTwin.learn(model.getAbsolutePath(), VoiceDsp.resample(VoiceDsp.tidy(sample, RATE), RATE, 16000), threads));
    }

    /** Isinya ciri pembicara untuk menilai hasil, contoh suara yang sudah disandikan, catatan gaya bicaranya, lalu kebiasaan jedanya. */
    byte[] learn(float[] sample) throws Exception {
        float[] clean = VoiceDsp.tidy(sample, RATE);
        if (clean.length < RATE) throw new IOException("Suaranya terlalu pelan atau sunyi");
        try (Models m = new Models(0, 2)) {
            float[] who = person(m, sample), code = encode(m, head(clean, PROMPT)), style = VoicePace.style(sample, RATE), rests = VoicePace.rests(clean, RATE);
            byte[] base = bytes(who, code, style);
            if (rests == null) return base;
            Map<String, byte[]> box = new LinkedHashMap<>();
            box.put("", base);
            box.put("jeda", bytes(rests));
            return VoiceBox.pack(box);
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

    /** Rekaman emosi yang ditambahkan pemiliknya, atau null bila tidak ada yang cocok. */
    private static String sampleFor(Map<String, byte[]> box, VoiceMood mood) {
        for (String s : mood.samples) if (box.containsKey(s)) return s;
        return null;
    }

    /** Suara biasanya tetap jadi dasar, rekaman emosinya cukup 3 detik di ujung. Lebih dari itu ciri khas suaranya hilang. */
    private static float[] blend(float[] usual, float[] mood) {
        int second = WIDTH * 25 / 2 / WIDTH * WIDTH, a = Math.min(usual.length, second * 9), b = Math.min(mood.length, second * 3);
        float[] out = Arrays.copyOf(usual, a + b);
        System.arraycopy(mood, 0, out, a, b);
        return out;
    }

    private static final java.util.regex.Pattern TAG = java.util.regex.Pattern.compile("\\[([a-z]+)\\]");
    /** Keras ucapan biasa, supaya beda antara lembut dan marah selalu terdengar. */
    private static final double LEVEL = 0.1;
    /** Turunnya kemiripan yang masih boleh saat nadanya diubah. */
    private static final double LOSS = 0.05;

    /** Satu frasa yang siap diucapkan. */
    private static final class Line {
        final VoicePhrase phrase;
        final VoiceMood feel;

        Line(VoicePhrase phrase, VoiceMood feel) { this.phrase = phrase; this.feel = feel; }
    }

    static Map<String, byte[]> unpack(byte[] voice) {
        Map<String, byte[]> box = VoiceBox.open(voice);
        if (VoiceBox.open(box.get("")).size() > 1) { // contoh emosi buatan pemiliknya membungkus berkas suara aslinya
            Map<String, byte[]> own = VoiceBox.open(box.remove(""));
            own.putAll(box);
            box = own;
        }
        return box;
    }

    /** Pecah teks menjadi frasa beserta emosinya. Penanda seperti [marah] berlaku sampai penanda berikutnya. */
    private static List<Line> lines(String text) throws IOException {
        List<Line> lines = new ArrayList<>();
        java.util.regex.Matcher tag = TAG.matcher(text);
        VoiceMood mood = VoiceMood.PLAIN;
        int at = 0;
        for (boolean more = true; more; ) {
            more = tag.find();
            for (VoicePhrase p : VoicePhrase.split(WordPieces.plain(text.substring(at, more ? tag.start() : text.length())))) lines.add(new Line(p, mood));
            if (!more) break;
            at = tag.end();
            mood = VoiceMood.of(tag.group(1));
        }
        if (lines.isEmpty()) throw new IOException("Tidak ada kata yang bisa dibacakan");
        return lines;
    }

    /** Suara ini punya ciri untuk mesin yang mirip dan pemiliknya sudah memberi izin. */
    static boolean allowed(byte[] voice) {
        Map<String, byte[]> box = unpack(voice);
        return box.containsKey(TWIN) && box.containsKey(CONSENT);
    }

    /**
     * Cocokkan orang yang baru membaca kalimat izin dengan suara yang mau ditiru. Bila orangnya sama, berkas suaranya
     * dikembalikan dengan tanda izin.
     */
    byte[] consent(byte[] voice, float[] live) throws Exception {
        Map<String, byte[]> box = VoiceBox.open(voice);
        if (!box.containsKey(TWIN)) throw new IOException("Suara ini ditambahkan di versi lama. Hapus lalu tambahkan lagi rekamannya dulu");
        float[] clean = VoiceDsp.tidy(live, RATE);
        if (clean.length < 2 * RATE) throw new IOException("Suaranya tidak terdengar jelas, coba baca lagi lebih dekat ke HP");
        double alike;
        try (Models m = new Models(2)) { alike = VoiceDsp.cosine(new Person(box.get("")).who, person(m, clean)); }
        if (alike < CONSENTING) throw new IOException("Suara yang membaca tidak cocok dengan rekamannya. Yang membaca harus pemilik suaranya sendiri");
        box.put(CONSENT, new byte[]{1});
        return VoiceBox.pack(box);
    }

    /** Frasa yang diucapkan dalam satu tarikan oleh mesin yang mirip, bisa lebih dari satu kalimat. */
    private static final class Group {
        /** Kata terbanyak dalam satu tarikan, dan paling sedikit supaya tidak ada kata tambahan di ujungnya. */
        static final int MOST = 26, LEAST = 6;
        /** Kalimat penutup untuk teks yang sangat pendek. Mesinnya suka menambah kata sendiri di situ, jadi ia diberi kalimat ini lalu bagiannya dibuang. */
        static final String FILLER = " Burung kecil terbang di atas sungai yang tenang.";
        static final int FILLER_BEATS = VoicePace.syllables("burung kecil terbang di atas sungai yang tenang");

        final List<VoicePhrase> phrases = new ArrayList<>();
        final VoiceMood feel;
        int words, beats;
        final List<int[]> made = new ArrayList<>();
        final List<Boolean> moody = new ArrayList<>();

        Group(VoiceMood feel) { this.feel = feel; }

        void add(VoicePhrase p) {
            phrases.add(p);
            words += p.words();
            beats += VoicePace.syllables(p.text);
        }

        VoicePhrase last() { return phrases.get(phrases.size() - 1); }

        boolean takes(Group next) { return feel == next.feel && last().longer == 0 && words + next.words <= MOST; }

        boolean brief() { return words <= 3; }

        String spoken() {
            StringBuilder s = new StringBuilder();
            boolean fresh = true;
            for (VoicePhrase p : phrases) {
                if (s.length() > 0) s.append(' ');
                s.append(fresh ? Character.toUpperCase(p.text.charAt(0)) + p.text.substring(1) : p.text);
                s.append(p.mark == '\u2026' ? "..." : p.mark == ' ' ? "" : String.valueOf(p.mark));
                fresh = !p.open();
            }
            if (last().mark == ' ') s.append(',');
            return brief() ? s + (last().open() ? "." : "") + FILLER : s.toString();
        }

        String marked() {
            StringBuilder s = new StringBuilder();
            for (VoicePhrase p : phrases) s.append(s.length() > 0 ? " " : "").append(p.text).append(p == last() && p.open() ? ',' : p.mark);
            return s.toString();
        }

        /** Letak tiap tanda baca di tengahnya, dari 0 sampai 1 menurut suku kata. */
        double[] where() {
            double[] out = new double[phrases.size() - 1];
            int sum = 0;
            for (int i = 0; i < out.length; i++) out[i] = (sum += VoicePace.syllables(phrases.get(i).text)) / (double) beats;
            return out;
        }

        double[] wants(float[] habit, double pace, Random random) {
            double[] out = new double[phrases.size() - 1];
            for (int i = 0; i < out.length; i++) {
                VoicePhrase p = phrases.get(i);
                out[i] = p.mark == ' ' ? 0 : p.mark == ',' ? p.comma(feel, habit, pace) : p.rest(feel, habit, pace, random);
            }
            return out;
        }
    }

    /**
     * Sama seperti speak, tetapi memakai mesin yang jauh lebih mirip. Kalimatnya diucapkan utuh, jadi lagunya wajar,
     * lalu jeda di tanda bacanya dipanjangkan sesuai kebiasaan orangnya. files berisi pembuat ucapan dan pembaca suaranya.
     */
    byte[] speakTwin(String text, byte[] voice, File[] files, int threads) throws Exception {
        Map<String, byte[]> box = unpack(voice);
        Person person = new Person(box.get(""));
        float[] habit = box.containsKey("jeda") ? floats(box.get("jeda")) : null, twin = floats(box.get(TWIN));
        List<Group> groups = new ArrayList<>();
        int beats = 0;
        for (Line l : lines(text)) {
            Group g = groups.isEmpty() ? null : groups.get(groups.size() - 1), next = new Group(l.feel);
            next.add(l.phrase);
            beats += next.beats;
            if (g != null && g.takes(next) && (g.last().open() || g.words < Group.LEAST)) g.add(l.phrase);
            else groups.add(next);
        }
        for (int i = groups.size() - 1; i > 0; i--) {
            Group g = groups.get(i), before = groups.get(i - 1);
            if (g.words >= Group.LEAST || !before.takes(g)) continue;
            for (VoicePhrase p : g.phrases) before.add(p);
            groups.remove(i);
        }
        Map<String, float[]> moods = new HashMap<>();
        for (Group g : groups) {
            String sample = sampleFor(box, g.feel);
            if (sample == null || moods.containsKey(sample)) continue;
            Map<String, byte[]> own = VoiceBox.open(box.get(sample));
            // Contoh nadanya harus dari orang yang sama, karena izinnya hanya untuk orang itu.
            boolean same = own.containsKey(TWIN) && VoiceDsp.cosine(person.who, new Person(own.get("")).who) > CONSENTING;
            moods.put(sample, same ? floats(own.get(TWIN)) : null);
        }

        Random random = new Random();
        long pen = VoiceTwin.openPen(files[0].getAbsolutePath(), threads);
        try {
            int tries = beats <= 110 ? 2 : 1;
            long begun = System.nanoTime();
            double written = 0;
            for (Group g : groups) {
                int n = g.beats + (g.brief() ? Group.FILLER_BEATS : 0);
                double usual = n / VoicePace.target(g.marked(), g.feel.tempo(person.style)), most = usual * 1.5 + 0.7 * g.phrases.size() + 0.8;
                String sample = sampleFor(box, g.feel);
                float[] special = sample == null ? null : moods.get(sample);
                int[] spare = null;
                double far = Double.MAX_VALUE;
                int enough = g.brief() ? 3 : tries;
                for (int i = 0; i < enough + 3 && g.made.size() < enough; i++) {
                    boolean own = special != null && g.made.isEmpty();
                    int[] made = VoiceTwin.write(pen, g.spoken(), own ? special : twin, GUIDE, random.nextInt(1 << 30), (int) ((most + 2) * 15));
                    double seconds = made[0] < 0 ? 99 : (made[0] - made[1]) / 15.0;
                    written += (made.length - 2) / 150.0;
                    // Di HP yang pelan cukup satu kali coba, supaya pesannya tidak kelamaan.
                    if ((System.nanoTime() - begun) / 1e9 > 20 + 1.6 * written) tries = enough = 1;
                    // Yang tidak pernah selesai, terlalu pendek, atau terlalu panjang berarti ada kata yang hilang atau bertambah.
                    if (seconds > usual * 0.5 && seconds < most) { g.made.add(made); g.moody.add(own); }
                    else if (Math.abs(seconds - usual) < far) { far = Math.abs(seconds - usual); spare = made; }
                }
                if (g.made.isEmpty()) { g.made.add(spare); g.moody.add(false); }
            }
        } finally {
            VoiceTwin.closePen(pen);
        }

        List<VoicePart> parts = new ArrayList<>();
        double[] pause = new double[groups.size()];
        long mouth = VoiceTwin.openMouth(files[1].getAbsolutePath(), threads);
        try (Models m = new Models(2)) {
            for (int i = 0; i < groups.size(); i++) {
                Group g = groups.get(i);
                float[] style = g.feel.tempo(person.style);
                String chunk = g.marked();
                double[] where = g.where();
                VoicePart best = null;
                double score = -99, alike = 0;
                for (int k = 0; k < g.made.size(); k++) {
                    VoicePart p = VoicePart.whole(VoiceDsp.resample(VoiceTwin.speakOut(mouth, g.made.get(k)), 44100, RATE), RATE);
                    double s = 0;
                    if (g.brief()) {
                        boolean[] sure = new boolean[1];
                        p = p.before(RATE, g.beats / (double) (g.beats + Group.FILLER_BEATS), sure);
                        if (!sure[0]) s = -2;
                    }
                    boolean tiny = p.spoken < RATE / 5;
                    double same = tiny ? 0 : VoiceDsp.cosine(person.who, person(m, p.speech()));
                    s += tiny ? -5 : VoicePace.score(same, p.speech(), RATE, chunk, style) - 0.03 * Math.max(0, where.length - VoicePace.gaps(p.speech(), RATE).size());
                    if (g.moody.get(k)) s += LOSS * 2;
                    if (s > score) { score = s; best = p; alike = same; }
                }
                best = finish(m, best, alike, g.feel, person, style, chunk, g.last(), false);
                double pace = VoicePace.target(chunk, style);
                if (where.length > 0) best = best.breathe(RATE, where, g.wants(habit, pace, random));
                parts.add(best.level(RATE, LEVEL * Math.pow(10, g.feel.loud / 20)));
                pause[i] = g.last().rest(g.feel, habit, pace, random);
                if (i + 1 < groups.size() && groups.get(i + 1).feel != g.feel && !g.last().open()) pause[i] += 0.12;
            }
        } finally {
            VoiceTwin.closeMouth(mouth);
        }
        pause[pause.length - 1] = 0.3;
        float[] out = VoicePart.join(parts, pause, RATE);
        VoiceMood.soften(out);
        return VoiceDsp.toPcm(out);
    }

    /**
     * Membacakan teks dengan suara yang sudah dipelajari. Hasilnya PCM 24 kHz. Penanda seperti [marah] berlaku sampai
     * penanda berikutnya.
     */
    byte[] speak(String text, byte[] voice) throws Exception {
        Map<String, byte[]> box = unpack(voice);
        Person person = new Person(box.get(""));
        float[] habit = box.containsKey("jeda") ? floats(box.get("jeda")) : null;
        List<Line> lines = lines(text);
        int length = 0;
        for (Line l : lines) length += l.phrase.text.length();

        List<VoicePart> parts = new ArrayList<>();
        double[] pause = new double[lines.size()];
        try (Models m = new Models(1, 2, 3, 4, 5)) {
            WordPieces dictionary = new WordPieces(read("kamus.model"));
            byte[] npy = read("awal.npy");
            float[] start = floats(Arrays.copyOfRange(npy, npy.length - WIDTH * 4, npy.length));
            int tries = length <= 160 ? 3 : 2, after = 0;
            Map<String, Voice> voices = new HashMap<>();
            Random random = new Random();
            try {
                Voice usual = new Voice(m, start, person.code);
                voices.put("", usual);
                for (int i = 0; i < lines.size(); i++) {
                    Line l = lines.get(i);
                    String sample = sampleFor(box, l.feel);
                    Voice special = sample == null ? null : voices.get(sample);
                    if (sample != null && special == null)
                        voices.put(sample, special = new Voice(m, start, blend(person.code, new Person(VoiceBox.open(box.get(sample)).get("")).code)));
                    float[] style = l.feel.tempo(person.style);
                    VoicePart p = best(m, usual, special, dictionary, l.phrase, tries, random, person, style, l.feel);
                    // Dalam satu kalimat, tenaga orang bicara makin turun ke belakang.
                    parts.add(p.level(RATE, LEVEL * Math.pow(10, (l.feel.loud - 0.8 * Math.min(2, after)) / 20)));
                    after = l.phrase.open() && l.phrase.mark != '\u2026' ? after + 1 : 0;
                    pause[i] = l.phrase.rest(l.feel, habit, VoicePace.target(l.phrase.marked(), style), random);
                    // Ganti emosi perlu waktu sedikit lebih lama.
                    if (i + 1 < lines.size() && lines.get(i + 1).feel != l.feel && !l.phrase.open()) pause[i] += 0.12;
                }
            } finally {
                for (Voice v : voices.values()) v.close();
            }
        }
        pause[pause.length - 1] = 0.3;
        float[] out = VoicePart.join(parts, pause, RATE);
        VoiceMood.soften(out);
        return VoiceDsp.toPcm(out);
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
     * orangnya saat beremosi itu. Yang terlalu pendek berarti terpotong, diganti dengan percobaan tambahan. Bila ada contoh emosinya
     * (special), sebagian percobaan memakai contoh itu dan dipilih hanya bila suaranya masih mirip.
     */
    private static VoicePart best(Models m, Voice usual, Voice special, WordPieces words, VoicePhrase phrase, int tries, Random random, Person person, float[] style, VoiceMood feel) throws Exception {
        String chunk = phrase.marked();
        double least = phrase.text.length() * SHORTEST;
        int beats = VoicePace.syllables(phrase.text);
        // Hanya frasa pendek yang bisa dipastikan tidak punya jeda di tengahnya.
        double sure = beats <= 6 && !phrase.text.contains(",") ? beats * 0.15 : 0;
        long[] ids = words.encode(phrase.spoken());
        List<VoicePart> made = new ArrayList<>();
        List<Boolean> moody = new ArrayList<>();
        VoicePart longest = null;
        for (int i = 0; i < tries + 3 && made.size() < tries; i++) {
            boolean own = special != null && made.size() % 2 == 0;
            VoicePart p = say(m, (own ? special : usual).ready, ids, least, sure, random);
            if (longest == null || p.spoken > longest.spoken) longest = p;
            if (p.spoken >= least * RATE) { made.add(p); moody.add(own); }
        }
        if (made.isEmpty()) { made.add(longest); moody.add(false); }
        double[] lengths = new double[made.size()];
        for (int i = 0; i < lengths.length; i++) lengths[i] = made.get(i).spoken;
        Arrays.sort(lengths);
        double middle = (lengths[(lengths.length - 1) / 2] + lengths[lengths.length / 2]) / 2;
        VoicePart best = made.get(0);
        double score = -9, alike = 0;
        for (int i = 0; i < made.size(); i++) {
            VoicePart p = made.get(i);
            boolean tiny = p.spoken < RATE / 5;
            double same = tiny ? 0 : VoiceDsp.cosine(person.who, person(m, p.speech())), s = tiny ? -5 : VoicePace.score(same, p.speech(), RATE, chunk, style);
            if (p.spoken < middle * 0.75 || p.spoken > middle * 1.3) s -= 1; // kurang kata, atau ada kata yang terulang
            if (moody.get(i)) s += LOSS * 2;
            if (s > score) { score = s; best = p; alike = same; }
        }
        return finish(m, best, alike, feel, person, style, chunk, phrase, true);
    }

    /** Emosi, nada sambung, dan laju untuk ucapan yang terpilih. */
    private static VoicePart finish(Models m, VoicePart best, double alike, VoiceMood feel, Person person, float[] style, String chunk, VoicePhrase phrase, boolean falling) throws Exception {
        if (best.spoken >= RATE / 4) {
            float[] sound = best.sound();
            // Nadanya diubah sebanyak yang masih terdengar seperti orangnya.
            for (double part = 1; feel != VoiceMood.PLAIN && part > 0.2; part -= 0.3) {
                VoicePart p = best.with(feel.apply(sound, RATE, person.style, part));
                if (VoiceDsp.cosine(person.who, person(m, p.speech())) < alike - LOSS) continue;
                best = p;
                break;
            }
            if (falling && phrase.open()) best = best.with(VoiceMood.hold(best.sound(), RATE));
            double pace = VoicePace.longer(best.speech(), RATE, chunk, style);
            // Suara lama belum punya catatan laju, jadi laju emosinya dipasang langsung.
            best = best.pace(RATE, person.style == null ? pace / feel.pace : pace);
        }
        return phrase.longer > 0 ? best.stretch(RATE, phrase.longer * 0.25, phrase.text.matches(".*[mnglry]")) : best;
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

    private static VoicePart say(Models m, Map<String, OnnxTensor> ready, long[] ids, double least, double sure, Random random) throws Exception {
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
        return VoicePart.find(decode(m, latents), RATE, Math.max(0, end < 0 ? latents.size() - 1 : end - 1) * FRAME, sure);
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
