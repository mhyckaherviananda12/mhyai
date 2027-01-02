package app.mhyai;

import android.app.ActivityManager;
import android.app.Service;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.ServiceConnection;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.IBinder;
import android.os.Looper;
import android.os.Message;
import android.os.Messenger;
import android.os.RemoteException;

import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.FileReader;
import java.io.IOException;
import java.io.OutputStream;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * Mesin suara yang mirip, dijalankan di proses sendiri. Modelnya besar, jadi bila HP kehabisan memori yang
 * ditutup Android hanya proses ini, botnya tetap jalan dan pesan suaranya dibuat dengan mesin biasa.
 */
public class TwinService extends Service {
    private static final int LEARN = 1, SPEAK = 2, READY = 3;
    private static final String HUB = "Zyphra/ZONOS3-Mini/resolve/8843977b1f3340c2bd8d7082692809ad5189e33c/gguf/";
    private static final String[][] MODELS = {
            {"ciri.gguf", HUB + "spk-encoder.gguf", "9539f340b70be246005403b9c254732e180e85e0b3c57fb1973f0d6bc6c59bdc"},
            {"tulis.gguf", HUB + "backbone-ptq.gguf", "66fceb6d73a8c30bde80249e4112bb308380ab7f3384fa11c8e4048115e4ceec"},
            {"baca.gguf", HUB + "zac-keep2.gguf", "834e5b70b88294afc3c702a478487e0664dcc6b574c16fc6167d72444aabeafd"},
    };
    private static final long[] SIZES = {45385728L, 663150624L, 452325440L};
    /** Memori HP paling sedikit, kira-kira HP 6 GB. */
    private static final long LEAST_MEMORY = 5L * 1000 * 1000 * 1000;
    private static volatile int percent = -1;

    private static File folder(Context c) { return new File(c.getFilesDir(), "mesin-mirip"); }

    private static File model(Context c, int i) { return new File(folder(c), MODELS[i][0]); }

    /** Nama pustaka untuk prosesor ini, atau null bila HP-nya tidak sanggup. */
    private static String library(Context c) {
        ActivityManager.MemoryInfo m = new ActivityManager.MemoryInfo();
        ((ActivityManager) c.getSystemService(ACTIVITY_SERVICE)).getMemoryInfo(m);
        String abi = Build.SUPPORTED_ABIS[0];
        if (m.totalMem < LEAST_MEMORY) return null;
        if (abi.equals("x86_64")) return "suara";
        if (!abi.equals("arm64-v8a")) return null;
        try (BufferedReader r = new BufferedReader(new FileReader("/proc/cpuinfo"))) {
            for (String line; (line = r.readLine()) != null; ) {
                if (!line.startsWith("Features")) continue;
                String all = line + " ";
                return !all.contains(" asimddp ") || !all.contains(" asimdhp ") ? null : all.contains(" i8mm ") ? "suara_i8mm" : "suara";
            }
        } catch (IOException ignored) { }
        return null;
    }

    /** Keadaan mesinnya untuk halaman Suara. percent -1 berarti tidak sedang mengunduh. */
    static String state(Context c) {
        try {
            long left = 0;
            for (int i = 0; i < MODELS.length; i++) if (!model(c, i).exists()) left += SIZES[i] - Math.min(SIZES[i], new File(folder(c), MODELS[i][0] + ".unduh").length());
            return new JSONObject().put("bisa", library(c) != null).put("siap", ready(c)).put("sisa", Math.round(left / 1e6)).put("persen", percent).toString();
        } catch (Exception e) {
            return "{}";
        }
    }

    static boolean ready(Context c) { return model(c, 1).exists() && model(c, 2).exists(); }

    /** Unduh pembuat ucapan dan pembaca suaranya. */
    static void download(Context c) throws Exception {
        long all = SIZES[1] + SIZES[2];
        try {
            long done = 0;
            percent = 0;
            for (int i = 1; i <= 2; i++) {
                final long before = done;
                ModelStore.fetch(folder(c), MODELS[i], n -> percent = (int) ((before + n) * 100 / all));
                done += SIZES[i];
            }
        } finally {
            percent = -1;
        }
    }

    /** Tambahkan ciri untuk mesin ini ke suara yang baru dibuat. Bila HP-nya tidak sanggup, suaranya dikembalikan apa adanya. */
    static byte[] learn(Context c, byte[] voice, byte[] wav) throws Exception {
        if (library(c) == null) return voice;
        ModelStore.fetch(folder(c), MODELS[0], null);
        return VoiceLab.withTwin(voice, call(c, LEARN, "", wav, 120));
    }

    static boolean usable(Context c, byte[] voice) { return VoiceLab.allowed(voice) && ready(c) && library(c) != null; }

    static byte[] speak(Context c, String text, byte[] voice) throws Exception { return call(c, SPEAK, text, voice, 420); }

    /* ---------------- Pemanggilnya, di proses bot ---------------- */

    private static synchronized byte[] call(Context c, int what, String text, byte[] data, int seconds) throws Exception {
        File in = File.createTempFile("mirip", ".in", c.getCacheDir()), out = File.createTempFile("mirip", ".out", c.getCacheDir());
        final CountDownLatch done = new CountDownLatch(1);
        final String[] trouble = {null};
        HandlerThread thread = new HandlerThread("mirip");
        thread.start();
        final Messenger answer = new Messenger(new Handler(thread.getLooper()) {
            @Override public void handleMessage(Message m) { trouble[0] = m.getData().getString("galat"); done.countDown(); }
        });
        try (OutputStream o = new FileOutputStream(in)) { o.write(data); }
        final Bundle b = new Bundle();
        b.putString("teks", text);
        b.putString("masuk", in.getAbsolutePath());
        b.putString("keluar", out.getAbsolutePath());
        ServiceConnection link = new ServiceConnection() {
            @Override public void onServiceConnected(ComponentName n, IBinder s) {
                Message m = Message.obtain(null, what);
                m.setData(b);
                m.replyTo = answer;
                try { new Messenger(s).send(m); } catch (RemoteException e) { gone(); }
            }
            @Override public void onServiceDisconnected(ComponentName n) { gone(); }
            @Override public void onBindingDied(ComponentName n) { gone(); }
            private void gone() { if (done.getCount() > 0) { trouble[0] = "Mesin suara yang mirip kehabisan memori"; done.countDown(); } }
        };
        Context app = c.getApplicationContext();
        boolean bound = false;
        try {
            bound = app.bindService(new Intent(app, TwinService.class), link, BIND_AUTO_CREATE | BIND_IMPORTANT);
            if (!bound) throw new IOException("Mesin suara yang mirip tidak mau menyala");
            if (!done.await(seconds, TimeUnit.SECONDS)) throw new IOException("Mesin suara yang mirip terlalu lama");
            if (trouble[0] != null) throw new IOException(trouble[0]);
            return MediaTools.readAll(new FileInputStream(out));
        } finally {
            try { app.unbindService(link); } catch (IllegalArgumentException ignored) { }
            thread.quitSafely();
            in.delete();
            out.delete();
        }
    }

    /* ---------------- Pekerjanya, di proses sendiri ---------------- */

    private HandlerThread worker;
    private Messenger door;

    @Override public void onCreate() {
        super.onCreate();
        worker = new HandlerThread("suara", android.os.Process.THREAD_PRIORITY_FOREGROUND);
        worker.start();
        door = new Messenger(new Handler(worker.getLooper()) {
            @Override public void handleMessage(Message m) {
                Bundle in = m.getData(), out = new Bundle();
                int what = m.what;
                Messenger to = m.replyTo;
                try (OutputStream o = new FileOutputStream(in.getString("keluar"))) {
                    o.write(work(what, in.getString("teks"), MediaTools.readAll(new FileInputStream(in.getString("masuk")))));
                } catch (Throwable e) {
                    String why = e.getMessage();
                    out.putString("galat", why == null || why.isEmpty() ? e.toString() : why);
                }
                Message r = Message.obtain(null, READY);
                r.setData(out);
                try { to.send(r); } catch (RemoteException ignored) { }
            }
        });
    }

    private byte[] work(int what, String text, byte[] data) throws Exception {
        String library = library(this);
        if (library == null) throw new IOException("HP ini tidak sanggup menjalankan mesin suara yang mirip");
        System.loadLibrary(library);
        int threads = Math.max(2, Math.min(4, Runtime.getRuntime().availableProcessors() / 2));
        if (what == LEARN) return VoiceLab.twinPrint(VoiceDsp.fromPcm(data, 44), model(this, 0), threads);
        return new VoiceLab(this).speakTwin(text, data, new File[]{model(this, 1), model(this, 2)}, threads);
    }

    @Override public IBinder onBind(Intent i) { return door.getBinder(); }

    /** Prosesnya langsung ditutup sesudah dipakai, supaya seluruh memorinya kembali. */
    @Override public void onDestroy() {
        worker.quitSafely();
        super.onDestroy();
        new Handler(Looper.getMainLooper()).postDelayed(() -> android.os.Process.killProcess(android.os.Process.myPid()), 300);
    }
}
