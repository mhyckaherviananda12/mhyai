package app.mhyai;

import android.content.Context;

import org.json.JSONObject;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;

import app.mhyai.core.engine.Engine;

/** Uji diri untuk emulator. Berkas uji.mp4 hanya ada di APK debug. */
final class SelfTestRunner {
    static String run(Context c) {
        try {
            File video = new File(c.getCacheDir(), "uji.mp4");
            try (InputStream in = c.getAssets().open("uji.mp4"); OutputStream o = new FileOutputStream(video)) {
                o.write(MediaTools.readAll(in));
            }
            MediaTools tools = new MediaTools(c, null);
            byte[] photo = MediaTools.menuBytes(c);
            File out = new File(c.getFilesDir(), "selftest");
            out.mkdirs();
            JSONObject o = new JSONObject(Engine.selfTest(out.getAbsolutePath(), tools, photo, video.getAbsolutePath()));
            o.put("server", Engine.probe(out.getAbsolutePath()));
            o.put("suara", clips(c));
            o.put("tiru", clone(c, out));
            o.put("rasa", feel(c, out));
            o.put("simpan", keep(c, tools));
            o.put("bunyi", sound(c, tools));
            return o.toString();
        } catch (Throwable e) {
            return "{\"galat\":" + JSONObject.quote(String.valueOf(e)) + "}";
        }
    }

    /** Membaca suara dari AAC, Opus dan WAV. */
    private static String clips(Context c) {
        try {
            double aac = AudioClip.seconds(read(c, "uji-suara.m4a")), opus = AudioClip.seconds(read(c, "uji-suara.ogg")),
                    wav = AudioClip.seconds(read(c, "uji-suara.wav"));
            String text = String.format(java.util.Locale.US, "aac %.1f, opus %.1f, wav %.1f", aac, opus, wav);
            boolean ok = Math.abs(aac - 20) < 0.3 && Math.abs(opus - 12) < 0.3 && Math.abs(wav - 12) < 0.3;
            return (ok ? "ok " : "salah ") + text;
        } catch (Throwable e) {
            return "galat " + e;
        }
    }

    /** Meniru empat orang Indonesia dari Common Voice (CC0), lalu mengukur kemiripan dan lamanya. */
    private static String clone(Context c, File out) {
        try {
            VoiceLab lab = new VoiceLab(c);
            int n = 4;
            float[][] who = new float[n][];
            for (int i = 0; i < n; i++) who[i] = VoiceDsp.fromPcm(read(c, "uji-orang" + i + ".mp3"), 44);
            double same = lab.similarity(java.util.Arrays.copyOf(who[0], who[0].length / 2), java.util.Arrays.copyOfRange(who[0], who[0].length / 2, who[0].length));
            String each = "";
            double differ = -1, own = 0, other = 0, took = 0, length = 0;
            for (int i = 0; i < n; i++) for (int j = 0; j < i; j++) differ = Math.max(differ, lab.similarity(who[i], who[j]));
            for (int i = 0; i < n; i++) {
                byte[] voice = lab.learn(who[i]);
                long start = System.currentTimeMillis();
                byte[] pcm = lab.speak("Halooooo, lagi apa? Aku baru pulang dari kampus, capek banget hari ini. Tadi macetnya parah bang~~. Kalian udah makan belum", voice);
                took += (System.currentTimeMillis() - start) / 1000.0;
                length += pcm.length / 48000.0;
                each += String.format(java.util.Locale.US, " %.1f", pcm.length / 48000.0);
                try (OutputStream o = new FileOutputStream(new File(out, "tiru" + i + ".pcm"))) { o.write(pcm); }
                float[] made = VoiceDsp.fromPcm(pcm, 0);
                own += lab.similarity(made, who[i]) / n;
                other += lab.similarity(made, who[(i + 1) % n]) / n;
            }
            String text = String.format(java.util.Locale.US, "orang sama %.2f, orang beda paling mirip %.2f, tiruan ke pemilik %.2f, ke orang lain %.2f, %.1f detik suara dalam %.1f detik, panjang%s",
                    same, differ, own, other, length, took, each);
            // Delapan detik pertama orang lain, sisanya pemilik suara. Yang dipelajari harus pemiliknya.
            int second = VoiceLab.RATE;
            float[] mix = new float[22 * second];
            for (int i = 0; i < mix.length; i++) { float[] a = who[i < 8 * second ? 1 : 2]; mix[i] = a[i % Math.min(a.length, 14 * second)]; }
            byte[] mixed = lab.learn(mix);
            double mine = lab.owner(mixed, who[2]), guest = lab.owner(mixed, who[1]);
            text += String.format(java.util.Locale.US, ", rekaman campur mirip pemilik %.2f dan tamu %.2f", mine, guest);
            return (differ < VoiceLab.SAME && own > other + 0.15 && length > 20 && mine > guest + 0.4 ? "ok " : "salah ") + text;
        } catch (Throwable e) {
            return "galat " + android.util.Log.getStackTraceString(e);
        }
    }

    /** Marah harus lebih keras dan tinggi daripada lembut tanpa menghilangkan ciri orangnya, dan setiap koma harus berjeda. */
    private static String feel(Context c, File out) {
        try {
            VoiceLab lab = new VoiceLab(c);
            StringBuilder note = new StringBuilder();
            boolean ok = true;
            for (int who = 1; who <= 2; who++) {
                byte[] wav = read(c, "uji-orang" + who + ".mp3"), voice = lab.print(wav);
                float[] real = VoiceDsp.fromPcm(wav, 44);
                String say = "Kamu tuh gimana sih, udah dibilangin berkali kali, masih aja diulangin.";
                String[] texts = {say, "[marah] " + say, "[lembut] " + say,
                        "Nah, jadi gini, kemarin aku ketemu dia di kampus, terus dia cerita banyak... tapi aku lupa semuanya. Maaf ya."};
                double[] level = new double[4], pitch = new double[4], alike = new double[4];
                String rests = "";
                for (int i = 0; i < texts.length; i++) {
                    byte[] pcm = lab.speak(texts[i], voice);
                    try (OutputStream o = new FileOutputStream(new File(out, "rasa" + who + i + ".pcm"))) { o.write(pcm); }
                    float[] a = VoiceDsp.fromPcm(pcm, 0);
                    level[i] = 20 * Math.log10(VoiceMood.level(a, VoiceLab.RATE) + 1e-9);
                    pitch[i] = VoicePace.middle(a, VoiceLab.RATE);
                    alike[i] = lab.similarity(real, a);
                    if (i == 3) {
                        java.util.List<Double> gaps = VoicePace.gaps(a, VoiceLab.RATE);
                        ok &= gaps.size() >= 3 && gaps.size() <= 7 && java.util.Collections.max(gaps) < 1.05;
                        rests = gaps.toString();
                    }
                }
                ok &= level[1] - level[2] > 5 && pitch[1] - pitch[2] > 0.5 && Math.min(alike[1], alike[2]) > alike[0] - 0.12;
                note.append(String.format(java.util.Locale.US, " orang %d marah lebih keras %.1f dB dan lebih tinggi %.1f seminada, mirip biasa %.2f marah %.2f lembut %.2f cerita %.2f, jeda %s.",
                        who, level[1] - level[2], pitch[1] - pitch[2], alike[0], alike[1], alike[2], alike[3], rests));
            }
            return (ok ? "ok" : "salah") + note;
        } catch (Throwable e) {
            return "galat " + android.util.Log.getStackTraceString(e);
        }
    }

    /** Suara video untuk stiker bersuara. Video tanpa suara harus menghasilkan kosong. */
    private static String sound(Context c, MediaTools tools) {
        try {
            double[] len = new double[2];
            String[] names = {"uji-bunyi.mp4", "uji-diam.mp4"};
            for (int i = 0; i < 2; i++) {
                File f = new File(c.getCacheDir(), names[i]);
                try (InputStream in = c.getAssets().open(names[i]); OutputStream o = new FileOutputStream(f)) { o.write(MediaTools.readAll(in)); }
                byte[] wav = tools.videoSound(f.getAbsolutePath());
                len[i] = wav.length == 0 ? 0 : AudioClip.seconds(wav);
            }
            return (Math.abs(len[0] - 3) < 0.3 && len[1] == 0 ? "ok " : "salah ") + String.format(java.util.Locale.US, "bersuara %.1f, diam %.1f", len[0], len[1]);
        } catch (Throwable e) {
            return "galat " + e;
        }
    }

    /** Menyimpan suara sebelum bot pernah dinyalakan, saat folder mesinnya belum ada. */
    private static String keep(Context c, MediaTools tools) {
        try {
            File dir = new File(c.getFilesDir(), "engine");
            boolean fresh = !dir.exists();
            // Rekaman contohnya cuma 4,6 detik, jadi diulang tiga kali supaya lewat batas 10 detik.
            byte[] one = read(c, "uji-orang0.mp3");
            int size = one.length - 44;
            byte[] sample = java.util.Arrays.copyOf(one, 44 + size * 3);
            for (int i = 1; i < 3; i++) System.arraycopy(one, 44, sample, 44 + size * i, size);
            java.nio.ByteBuffer.wrap(sample).order(java.nio.ByteOrder.LITTLE_ENDIAN).putInt(40, size * 3);
            long n = Engine.addVoice(dir.getAbsolutePath(), "uji", sample, tools);
            String list = Engine.voices(dir.getAbsolutePath());
            byte[] pcm = tools.speakAs("Halo, ini uji suara", MediaTools.readAll(new java.io.FileInputStream(new File(dir, "suara-" + n + ".bin"))));
            Engine.removeVoice(dir.getAbsolutePath(), n);
            boolean ok = fresh && list.contains("\"uji\"") && pcm.length > 24000 && !Engine.voices(dir.getAbsolutePath()).contains("\"uji\"");
            return (ok ? "ok " : "salah ") + "folder baru " + fresh + ", " + list + ", " + pcm.length;
        } catch (Throwable e) {
            return "galat " + e;
        }
    }

    private static byte[] read(Context c, String name) throws java.io.IOException {
        File f = new File(c.getCacheDir(), name);
        try (InputStream in = c.getAssets().open(name); OutputStream o = new FileOutputStream(f)) {
            o.write(MediaTools.readAll(in));
        }
        return AudioClip.toWav(c, android.net.Uri.fromFile(f), 75);
    }

    private SelfTestRunner() { }
}
