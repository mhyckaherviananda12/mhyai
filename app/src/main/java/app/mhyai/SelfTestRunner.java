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

    /** Mengubah suara pembicara A menjadi B, lalu mengukur kemiripan, penolakan orang berbeda, dan lamanya. */
    private static String clone(Context c, File out) {
        try {
            VoiceLab lab = new VoiceLab(c);
            int rate = AudioClip.RATE;
            float[] a = VoiceDsp.fromPcm(read(c, "uji-asal.wav"), 44), b = VoiceDsp.fromPcm(read(c, "uji-tujuan.wav"), 44),
                    other = VoiceDsp.fromPcm(read(c, "uji-lain.wav"), 44);
            float[] b1 = java.util.Arrays.copyOfRange(b, 0, b.length / 2), b2 = java.util.Arrays.copyOfRange(b, b.length / 2, b.length);
            double same = lab.similarity(b1, b2, rate), differ = Math.max(lab.similarity(b1, other, rate), lab.similarity(b1, a, rate));
            long start = System.currentTimeMillis();
            float[] target = lab.tone(b, rate), made = lab.change(a, rate, target);
            double took = (System.currentTimeMillis() - start) / 1000.0;
            double before = VoiceDsp.cosine(lab.tone(a, rate), target), after = VoiceDsp.cosine(lab.tone(made, 22050), target);
            try (OutputStream o = new FileOutputStream(new File(out, "tiru.pcm"))) { o.write(VoiceDsp.toPcm(made)); }
            String text = String.format(java.util.Locale.US, "orang sama %.2f, orang beda %.2f, mirip tujuan %.2f jadi %.2f, %.1f detik suara dalam %.1f detik",
                    same, differ, before, after, made.length / 22050.0, took);
            return (same >= VoiceLab.SAME && differ < VoiceLab.SAME && after > before ? "ok " : "salah ") + text;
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
