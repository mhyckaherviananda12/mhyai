package app.mhyai;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.pm.ApplicationInfo;
import android.os.PowerManager;
import android.provider.Settings;
import app.mhyai.core.engine.Engine;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.VibrationEffect;
import android.os.Vibrator;
import android.print.PrintAttributes;
import android.print.PrintDocumentAdapter;
import android.print.PrintManager;
import android.provider.OpenableColumns;
import android.util.Base64;
import android.view.WindowManager;
import android.webkit.JavascriptInterface;
import android.webkit.PermissionRequest;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * MhyAi. Isi aplikasi berupa halaman web di folder assets yang dilayani
 * lewat alamat https palsu, jadi aplikasi berjalan penuh tanpa internet.
 * Jembatan "Android" memberi halaman akses ke berkas, bagikan, cetak, getar dan papan klip.
 */
public class MainActivity extends Activity {

    private static final String HOST = "appassets.androidplatform.net";
    private static final String START_URL = "https://" + HOST + "/assets/index.html";

    private static final int REQ_OPEN = 3001;
    private static final int REQ_SAVE = 3002;
    private static final int REQ_CHOOSER = 3003;
    private static final int REQ_PERM = 3004;
    private static final int REQ_MENU = 3005;
    private static final int REQ_SAMPLE = 3006;
    private static final int REQ_EXTRA = 3007;
    private static final int REQ_ATTACH = 3008;
    private static final int REQ_SAVE_MEDIA = 3009;
    private static final int REQ_MIC = 3010;
    private static final long MAX_ATTACH = 64L * 1024 * 1024;
    private static final long MAX_FILE = 200L * 1024 * 1024;

    private final ExecutorService io = Executors.newSingleThreadExecutor();
    private final Handler ui = new Handler(Looper.getMainLooper());
    private final ExecutorService work = Executors.newSingleThreadExecutor();
    private final ExecutorService chats = Executors.newCachedThreadPool(); // tampilan Chat, supaya unduhan tidak saling menunggu
    private volatile String mediaToSave = "";
    private volatile String selfResult = "";
    private volatile int extraVoice;       // suara yang sedang ditambah contoh nadanya
    private volatile String extraKind = "";
    private final Microphone mic = new Microphone();
    private static final java.util.concurrent.atomic.AtomicBoolean fetching = new java.util.concurrent.atomic.AtomicBoolean();
    private volatile byte[] voiceSample; // WAV yang dipilih, belum dikirim

    private WebView web;
    private ValueCallback<Uri[]> chooserCallback;
    private PermissionRequest pendingPerm;

    private volatile byte[] toSave;
    private volatile String opened;      // JSON {name, mime, b64} berkas terakhir yang dibuka
    private volatile String sharedIn;    // JSON berkas yang dikirim aplikasi lain lewat VIEW atau SEND

    @SuppressLint({"SetJavaScriptEnabled", "AddJavascriptInterface"})
    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);

        // Bisa diperiksa lewat DevTools hanya pada build debug (dipakai uji emulator)
        if ((getApplicationInfo().flags & android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE) != 0) {
            WebView.setWebContentsDebuggingEnabled(true);
        }
        web = new WebView(this);
        web.setBackgroundColor(getResources().getColor(R.color.latar, getTheme()));
        setContentView(web);

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setDatabaseEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setTextZoom(100);
        s.setSupportZoom(false);
        s.setBuiltInZoomControls(false);
        s.setDisplayZoomControls(false);
        s.setUseWideViewPort(true);
        s.setLoadWithOverviewMode(false);
        s.setMediaPlaybackRequiresUserGesture(false);
        s.setCacheMode(WebSettings.LOAD_NO_CACHE);

        web.addJavascriptInterface(new Bridge(), "Android");

        web.setWebViewClient(new WebViewClient() {
            @Override
            public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                Uri u = request.getUrl();
                if (HOST.equals(u.getHost())) {
                    WebResourceResponse media = ChatFiles.serve(engineFolder(), u.getPath(), request.getRequestHeaders());
                    return media != null ? media : serveAsset(u);
                }
                return null;
            }

            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri u = request.getUrl();
                if (HOST.equals(u.getHost())) return false;
                openExternal(u.toString());
                return true;
            }
        });

        web.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback, FileChooserParams params) {
                if (chooserCallback != null) chooserCallback.onReceiveValue(null);
                chooserCallback = callback;
                try {
                    Intent i = params.createIntent();
                    i.addCategory(Intent.CATEGORY_OPENABLE);
                    if (params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE) i.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
                    startActivityForResult(i, REQ_CHOOSER);
                } catch (ActivityNotFoundException e) {
                    chooserCallback = null;
                    return false;
                }
                return true;
            }

            // Kamera atau mikrofon untuk getUserMedia. Izin Android diminta dulu bila perlu.
            @Override
            public void onPermissionRequest(final PermissionRequest request) {
                List<String> need = new ArrayList<>();
                for (String r : request.getResources()) {
                    if (PermissionRequest.RESOURCE_VIDEO_CAPTURE.equals(r)) need.add(android.Manifest.permission.CAMERA);
                    if (PermissionRequest.RESOURCE_AUDIO_CAPTURE.equals(r)) need.add(android.Manifest.permission.RECORD_AUDIO);
                }
                List<String> missing = new ArrayList<>();
                for (String p : need) if (checkSelfPermission(p) != PackageManager.PERMISSION_GRANTED) missing.add(p);
                if (missing.isEmpty()) { request.grant(request.getResources()); return; }
                pendingPerm = request;
                requestPermissions(missing.toArray(new String[0]), REQ_PERM);
            }
        });

        handleIntent(getIntent());
        web.loadUrl(START_URL);
        if (Prefs.enabled(this)) BotService.start(this);
    }

    @Override
    public void onRequestPermissionsResult(int code, String[] perms, int[] results) {
        super.onRequestPermissionsResult(code, perms, results);
        if (code == REQ_MIC) {
            boolean given = results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED;
            String err = given ? mic.start() : "Izinkan mikrofon dulu, supaya pemilik suaranya bisa membaca kalimatnya";
            callJs("window.onRecord && window.onRecord(" + JSONObject.quote(err) + ")");
            return;
        }
        if (code != REQ_PERM || pendingPerm == null) return;
        boolean ok = true;
        for (int r : results) ok &= r == PackageManager.PERMISSION_GRANTED;
        if (ok) pendingPerm.grant(pendingPerm.getResources()); else pendingPerm.deny();
        pendingPerm = null;
    }

    /* ---------------- Penyajian assets ---------------- */

    private WebResourceResponse serveAsset(Uri uri) {
        String path = uri.getPath();
        Map<String, String> headers = new HashMap<>();
        headers.put("Access-Control-Allow-Origin", "*");
        headers.put("Cache-Control", "no-cache");
        if (path == null || !path.startsWith("/assets/") || path.contains("..")) {
            return new WebResourceResponse("text/plain", "UTF-8", 404, "Not Found", headers, new ByteArrayInputStream(new byte[0]));
        }
        String rel = path.substring("/assets/".length());
        try {
            InputStream in = getAssets().open(rel);
            return new WebResourceResponse(mimeFor(rel), "UTF-8", 200, "OK", headers, in);
        } catch (IOException e) {
            return new WebResourceResponse("text/plain", "UTF-8", 404, "Not Found", headers, new ByteArrayInputStream(new byte[0]));
        }
    }

    private static String mimeFor(String name) {
        String n = name.toLowerCase();
        if (n.endsWith(".html")) return "text/html";
        if (n.endsWith(".js") || n.endsWith(".mjs")) return "text/javascript";
        if (n.endsWith(".css")) return "text/css";
        if (n.endsWith(".json")) return "application/json";
        if (n.endsWith(".svg")) return "image/svg+xml";
        if (n.endsWith(".png")) return "image/png";
        if (n.endsWith(".jpg") || n.endsWith(".jpeg")) return "image/jpeg";
        if (n.endsWith(".webp")) return "image/webp";
        if (n.endsWith(".gif")) return "image/gif";
        if (n.endsWith(".woff2")) return "font/woff2";
        if (n.endsWith(".woff")) return "font/woff";
        if (n.endsWith(".ttf")) return "font/ttf";
        if (n.endsWith(".mp3")) return "audio/mpeg";
        if (n.endsWith(".ogg")) return "audio/ogg";
        if (n.endsWith(".wav")) return "audio/wav";
        if (n.endsWith(".mp4")) return "video/mp4";
        if (n.endsWith(".wasm")) return "application/wasm";
        return "application/octet-stream";
    }

    /* ---------------- Berkas ---------------- */

    private void handleIntent(Intent intent) {
        if (intent == null) return;
        Uri u = null;
        if (Intent.ACTION_VIEW.equals(intent.getAction()) || Intent.ACTION_EDIT.equals(intent.getAction())) u = intent.getData();
        if (Intent.ACTION_SEND.equals(intent.getAction())) u = intent.getParcelableExtra(Intent.EXTRA_STREAM);
        if (u == null) return;
        final Uri src = u;
        io.execute(() -> {
            String json = readAsJson(src);
            if (json == null) return;
            sharedIn = json;
            ui.post(() -> callJs("window.onAndroidIncoming && window.onAndroidIncoming()"));
        });
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        handleIntent(intent);
    }

    private String nameOf(Uri u) {
        String name = "berkas";
        try (Cursor c = getContentResolver().query(u, new String[]{OpenableColumns.DISPLAY_NAME}, null, null, null)) {
            if (c != null && c.moveToFirst()) {
                String n = c.getString(0);
                if (n != null) name = n;
            }
        } catch (Exception ignored) { }
        return name;
    }

    private String readAsJson(Uri u) {
        try (InputStream in = getContentResolver().openInputStream(u)) {
            if (in == null) return null;
            ByteArrayOutputStream bo = new ByteArrayOutputStream();
            byte[] buf = new byte[65536];
            int n;
            long total = 0;
            while ((n = in.read(buf)) > 0) {
                total += n;
                if (total > MAX_FILE) throw new IOException("berkas terlalu besar");
                bo.write(buf, 0, n);
            }
            JSONObject o = new JSONObject();
            o.put("name", nameOf(u));
            String mime = getContentResolver().getType(u);
            o.put("mime", mime == null ? "" : mime);
            o.put("b64", Base64.encodeToString(bo.toByteArray(), Base64.NO_WRAP));
            return o.toString();
        } catch (Exception e) {
            ui.post(() -> toast("Gagal membaca berkas"));
            return null;
        }
    }

    @Override
    protected void onActivityResult(int req, int res, Intent data) {
        super.onActivityResult(req, res, data);
        if (req == REQ_CHOOSER) {
            if (chooserCallback != null) {
                Uri[] r = null;
                if (res == RESULT_OK && data != null) {
                    if (data.getClipData() != null) {
                        ClipData cd = data.getClipData();
                        r = new Uri[cd.getItemCount()];
                        for (int i = 0; i < r.length; i++) r[i] = cd.getItemAt(i).getUri();
                    } else if (data.getData() != null) {
                        r = new Uri[]{data.getData()};
                    }
                }
                chooserCallback.onReceiveValue(r);
                chooserCallback = null;
            }
            return;
        }
        if (req == REQ_MENU) {
            if (res != RESULT_OK || data == null || data.getData() == null) return;
            final Uri u = data.getData();
            io.execute(() -> {
                final boolean ok = MediaTools.saveMenuImage(this, u);
                ui.post(() -> {
                    toast(ok ? "Gambar menu diganti" : "Gambar tidak bisa dibaca");
                    callJs("window.onMenuImage && window.onMenuImage()");
                });
            });
            return;
        }
        if (req == REQ_EXTRA) {
            if (res != RESULT_OK || data == null || data.getData() == null) return;
            final Uri u = data.getData();
            final int n = extraVoice;
            final String kind = extraKind;
            callJs("window.onVoiceExtra && window.onVoiceExtra(null)");
            work.execute(() -> {
                String err = "";
                byte[] wav = null;
                try {
                    wav = AudioClip.toWav(this, u, 20);
                } catch (Throwable e) {
                    err = reason(e);
                }
                try {
                    if (wav != null) Engine.addVoiceSample(engineDir(), n, kind, wav, new MediaTools(this, null));
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onVoiceExtra && window.onVoiceExtra(" + JSONObject.quote(err) + ")";
                ui.post(() -> callJs(js));
            });
            return;
        }
        if (req == REQ_SAMPLE) {
            if (res != RESULT_OK || data == null || data.getData() == null) return;
            final Uri u = data.getData();
            callJs("window.onVoiceReading && window.onVoiceReading(true)");
            io.execute(() -> {
                String text = nameOf(u);
                long seconds = 0;
                byte[] wav = null;
                try {
                    wav = AudioClip.toWav(this, u, 60);
                    double length = AudioClip.seconds(wav);
                    seconds = Math.round(length);
                    if (length < 9.5) {
                        text = "Contohnya cuma " + seconds + " detik, minimal 10 detik";
                        wav = null;
                    }
                } catch (Throwable e) {
                    text = reason(e);
                }
                voiceSample = wav;
                final String js = voiceFileJs(true, wav != null, text, seconds);
                ui.post(() -> callJs(js));
            });
            return;
        }
        if (req == REQ_ATTACH) {
            if (res != RESULT_OK || data == null || data.getData() == null) return;
            final Uri u = data.getData();
            callJs("window.onAttach && window.onAttach('', null)");
            io.execute(() -> {
                String err = "", json = "null";
                try {
                    json = ChatFiles.take(this, engineFolder(), u, nameOf(u), MAX_ATTACH);
                } catch (Exception e) {
                    err = reason(e);
                }
                final String js = "window.onAttach && window.onAttach(" + JSONObject.quote(err) + "," + json + ")";
                ui.post(() -> callJs(js));
            });
            return;
        }
        if (req == REQ_SAVE_MEDIA) {
            if (res != RESULT_OK || data == null || data.getData() == null) return;
            final Uri u = data.getData();
            final File from = ChatFiles.file(engineFolder(), mediaToSave);
            io.execute(() -> {
                boolean ok = false;
                if (from != null) try (InputStream in = new java.io.FileInputStream(from); OutputStream os = getContentResolver().openOutputStream(u, "wt")) {
                    if (os != null) { ChatFiles.copy(in, os, Long.MAX_VALUE); ok = true; }
                } catch (Exception ignored) { }
                final boolean fin = ok;
                ui.post(() -> toast(fin ? "Tersimpan" : "Gagal menyimpan"));
            });
            return;
        }
        if (req == REQ_OPEN) {
            if (res != RESULT_OK || data == null || data.getData() == null) { callJs("window.onAndroidOpen && window.onAndroidOpen(false)"); return; }
            final Uri u = data.getData();
            io.execute(() -> {
                opened = readAsJson(u);
                final boolean ok = opened != null;
                ui.post(() -> callJs("window.onAndroidOpen && window.onAndroidOpen(" + ok + ")"));
            });
            return;
        }
        if (req == REQ_SAVE) {
            final byte[] bytes = toSave;
            toSave = null;
            if (res != RESULT_OK || data == null || data.getData() == null || bytes == null) { callJs("window.onAndroidSave && window.onAndroidSave(false)"); return; }
            final Uri u = data.getData();
            io.execute(() -> {
                boolean ok = false;
                try (OutputStream os = getContentResolver().openOutputStream(u, "wt")) {
                    if (os != null) { os.write(bytes); ok = true; }
                } catch (Exception ignored) { }
                final boolean fin = ok;
                final String nm = JSONObject.quote(nameOf(u));
                ui.post(() -> {
                    toast(fin ? "Tersimpan" : "Gagal menyimpan");
                    callJs("window.onAndroidSave && window.onAndroidSave(" + fin + "," + nm + ")");
                });
            });
        }
    }

    private static String voiceFileJs(boolean sample, boolean ok, String text, long seconds) {
        return "window.onVoiceFile && window.onVoiceFile(" + sample + "," + ok + "," + JSONObject.quote(text) + "," + seconds + ")";
    }

    private static String reason(Throwable e) {
        return e instanceof IOException && e.getMessage() != null ? e.getMessage() : "Berkas itu tidak bisa dibaca";
    }

    private void pickClip(int request) {
        ui.post(() -> {
            Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
            i.addCategory(Intent.CATEGORY_OPENABLE);
            i.setType("*/*");
            i.putExtra(Intent.EXTRA_MIME_TYPES, new String[]{"audio/*", "video/*", "application/ogg"});
            try { startActivityForResult(i, request); }
            catch (ActivityNotFoundException e) { toast("Pengelola berkas tidak ada"); }
        });
    }

    /* ---------------- Lain-lain ---------------- */

    private void callJs(String code) {
        if (web != null) web.evaluateJavascript(code, null);
    }

    private void toast(String msg) {
        Toast.makeText(this, msg, Toast.LENGTH_SHORT).show();
    }

    private void openExternal(String url) {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url)));
        } catch (Exception e) {
            toast("Tidak ada aplikasi untuk membuka tautan");
        }
    }

    // Tombol kembali ditanyakan dulu ke halaman. Kalau halaman menjawab true, aplikasi tidak ditutup.
    @Override
    public void onBackPressed() {
        if (web == null) { super.onBackPressed(); return; }
        web.evaluateJavascript("(function(){try{return !!(window.onAndroidBack && window.onAndroidBack())}catch(e){return false}})()", v -> {
            if (!"true".equals(v)) finish();
        });
    }

    @Override
    protected void onPause() {
        super.onPause();
        callJs("window.onAndroidPause && window.onAndroidPause()");
    }

    @Override
    protected void onDestroy() {
        io.shutdown();
        work.shutdown();
        chats.shutdown();
        if (web != null) web.destroy();
        web = null;
        super.onDestroy();
    }

    /** Fungsi yang bisa dipanggil halaman lewat window.Android */
    private class Bridge {
        @JavascriptInterface public String version() {
            try { return getPackageManager().getPackageInfo(getPackageName(), 0).versionName; } catch (Exception e) { return ""; }
        }

        @JavascriptInterface public void toast(String msg) { ui.post(() -> MainActivity.this.toast(msg)); }

        /** Buka pemilih berkas Android. mimeCsv contoh "application/json,text/plain" atau "*\/*". Hasil lewat onAndroidOpen lalu takeOpened(). */
        @JavascriptInterface public void openFile(String mimeCsv) {
            ui.post(() -> {
                Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                String[] types = (mimeCsv == null || mimeCsv.isEmpty() ? "*/*" : mimeCsv).split(",");
                i.setType(types.length == 1 ? types[0].trim() : "*/*");
                if (types.length > 1) i.putExtra(Intent.EXTRA_MIME_TYPES, types);
                try { startActivityForResult(i, REQ_OPEN); } catch (ActivityNotFoundException e) { MainActivity.this.toast("Pengelola berkas tidak ada"); }
            });
        }

        /** JSON {name, mime, b64} dari berkas yang terakhir dibuka, lalu dikosongkan. */
        @JavascriptInterface public String takeOpened() { String s = opened; opened = null; return s; }

        /** JSON berkas kiriman aplikasi lain (VIEW atau SEND), lalu dikosongkan. */
        @JavascriptInterface public String takeIncoming() { String s = sharedIn; sharedIn = null; return s; }

        /** Simpan berkas lewat dialog Android. Hasil lewat onAndroidSave(ok, nama). */
        @JavascriptInterface public void saveFile(String name, String mime, String b64) {
            try { toSave = Base64.decode(b64, Base64.DEFAULT); } catch (Exception e) { toSave = null; return; }
            ui.post(() -> {
                Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType(mime == null || mime.isEmpty() ? "application/octet-stream" : mime);
                i.putExtra(Intent.EXTRA_TITLE, name);
                try { startActivityForResult(i, REQ_SAVE); } catch (ActivityNotFoundException e) { MainActivity.this.toast("Pengelola berkas tidak ada"); }
            });
        }

        /** Bagikan teks ke aplikasi lain (WhatsApp, Gmail, dan lain-lain). */
        @JavascriptInterface public void shareText(String subject, String text) {
            ui.post(() -> {
                Intent i = new Intent(Intent.ACTION_SEND);
                i.setType("text/plain");
                i.putExtra(Intent.EXTRA_SUBJECT, subject);
                i.putExtra(Intent.EXTRA_TEXT, text);
                try { startActivity(Intent.createChooser(i, "Bagikan")); } catch (Exception ignored) { }
            });
        }

        @JavascriptInterface public void copyText(String text) {
            ui.post(() -> {
                ClipboardManager cm = (ClipboardManager) getSystemService(Context.CLIPBOARD_SERVICE);
                if (cm != null) cm.setPrimaryClip(ClipData.newPlainText("teks", text));
            });
        }

        @JavascriptInterface public void openUrl(String url) { ui.post(() -> openExternal(url)); }

        @JavascriptInterface public void vibrate(int ms) {
            ui.post(() -> {
                Vibrator v = (Vibrator) getSystemService(Context.VIBRATOR_SERVICE);
                if (v == null) return;
                if (Build.VERSION.SDK_INT >= 26) v.vibrate(VibrationEffect.createOneShot(Math.max(1, ms), VibrationEffect.DEFAULT_AMPLITUDE));
            });
        }

        /** Layar tetap menyala selama on true (misalnya timer, presentasi, pemutar). */
        @JavascriptInterface public void keepScreenOn(boolean on) {
            ui.post(() -> {
                if (on) getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
                else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
            });
        }

        /** Cetak halaman atau simpan sebagai PDF lewat dialog cetak Android. */
        @JavascriptInterface public void print(String jobName) {
            ui.post(() -> {
                PrintManager pm = (PrintManager) getSystemService(Context.PRINT_SERVICE);
                if (pm == null) return;
                String job = jobName == null || jobName.isEmpty() ? getString(R.string.app_name) : jobName;
                PrintDocumentAdapter ad = web.createPrintDocumentAdapter(job);
                pm.print(job, ad, new PrintAttributes.Builder().setMediaSize(PrintAttributes.MediaSize.ISO_A4).build());
            });
        }

        @JavascriptInterface public void exitApp() { ui.post(MainActivity.this::finish); }

        /* ---------- Bot ---------- */

        @JavascriptInterface public String status() { return Engine.status(); }

        /** Keadaan sisi Android, dipakai halaman untuk menandai yang belum beres. */
        @JavascriptInterface public String info() {
            try {
                JSONObject o = new JSONObject();
                o.put("enabled", Prefs.enabled(MainActivity.this));
                PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
                o.put("battery", pm != null && pm.isIgnoringBatteryOptimizations(getPackageName()));
                o.put("samsung", "samsung".equalsIgnoreCase(Build.MANUFACTURER));
                return o.toString();
            } catch (Exception e) { return "{}"; }
        }

        @JavascriptInterface public String getConfig() { return Prefs.config(MainActivity.this); }

        @JavascriptInterface public boolean saveConfig(String json) {
            try {
                new JSONObject(json);
                Engine.configure(json);
                Prefs.setConfig(MainActivity.this, json);
                return true;
            } catch (Exception e) { return false; }
        }

        @JavascriptInterface public void startBot() {
            ui.post(() -> {
                Prefs.setEnabled(MainActivity.this, true);
                BotService.start(MainActivity.this);
            });
        }

        @JavascriptInterface public void stopBot() { ui.post(() -> BotService.stop(MainActivity.this)); }

        /** Minta kode tautan. Hasil lewat window.onPair(ok, teks). */
        @JavascriptInterface public void pair(String phone) {
            startBot();
            work.execute(() -> {
                String text;
                boolean ok = false;
                try {
                    for (int i = 0; i < 100 && !new JSONObject(Engine.status()).getBoolean("running"); i++) Thread.sleep(100);
                    text = Engine.pair(phone);
                    ok = true;
                } catch (Exception e) {
                    text = String.valueOf(e.getMessage());
                }
                final String js = "window.onPair && window.onPair(" + ok + "," + JSONObject.quote(text) + ")";
                ui.post(() -> callJs(js));
            });
        }

        /** Tampilkan QR tautan. Gambarnya muncul di status(). Galat lewat window.onQr(teks). */
        @JavascriptInterface public void showQr() {
            startBot();
            work.execute(() -> {
                String err = "";
                try {
                    for (int i = 0; i < 100 && !new JSONObject(Engine.status()).getBoolean("running"); i++) Thread.sleep(100);
                    Engine.showQR();
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onQr && window.onQr(" + JSONObject.quote(err) + ")";
                ui.post(() -> callJs(js));
            });
        }

        @JavascriptInterface public void hideQr() { work.execute(Engine::hideQR); }

        @JavascriptInterface public void logout() {
            work.execute(() -> {
                String err = "";
                try { Engine.logout(); } catch (Exception e) { err = String.valueOf(e.getMessage()); }
                final String js = "window.onLogout && window.onLogout(" + JSONObject.quote(err) + ")";
                ui.post(() -> callJs(js));
            });
        }

        @SuppressLint("BatteryLife")
        @JavascriptInterface public void askBattery() {
            ui.post(() -> {
                if (!tryStart(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:" + getPackageName())))) openAppSettings();
            });
        }

        /** Daftar aplikasi yang tidak pernah tidur milik Samsung, atau info aplikasi bila tidak ada. */
        @JavascriptInterface public void openSamsungBattery() {
            ui.post(() -> {
                Intent a = new Intent("com.samsung.android.sm.ACTION_OPEN_CHECKABLE_LISTACTIVITY");
                a.setPackage("com.samsung.android.lool");
                a.putExtra("activity_type", 2);
                if (tryStart(a)) return;
                if (tryStart(new Intent().setClassName("com.samsung.android.lool", "com.samsung.android.sm.battery.ui.BatteryActivity"))) return;
                openAppSettings();
            });
        }

        @JavascriptInterface public String menuImage() {
            try { return "data:image/jpeg;base64," + Base64.encodeToString(MediaTools.menuBytes(MainActivity.this), Base64.NO_WRAP); }
            catch (Exception e) { return ""; }
        }

        @JavascriptInterface public void pickMenuImage() {
            ui.post(() -> {
                Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType("image/*");
                try { startActivityForResult(i, REQ_MENU); } catch (ActivityNotFoundException e) { MainActivity.this.toast("Pengelola berkas tidak ada"); }
            });
        }

        @JavascriptInterface public void resetMenuImage() {
            MediaTools.resetMenuImage(MainActivity.this);
            ui.post(() -> callJs("window.onMenuImage && window.onMenuImage()"));
        }

        /* ---------- Tampilan Chat ---------- */

        /** Angka yang berubah setiap ada pesan baru. */
        @JavascriptInterface public double chatVersion() { return Engine.chatVersion(engineDir()); }

        /** Alamat media yang sudah diunduh, dan berkas yang siap dikirim. */
        @JavascriptInterface public String mediaBase() { return "/media/"; }
        @JavascriptInterface public String attachBase() { return "/kirim/"; }
        @JavascriptInterface public String faceBase() { return "/foto/"; }

        /** Jalankan satu permintaan. Hasil lewat window.onChatCall(id, galat, isi). */
        @JavascriptInterface public void chatCall(int id, String method, String args) {
            chats.execute(() -> {
                String err = "", out = "null";
                try {
                    out = Engine.chat(engineDir(), method, args);
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onChatCall && window.onChatCall(" + id + "," + JSONObject.quote(err) + "," + JSONObject.quote(out) + ")";
                ui.post(() -> callJs(js));
            });
        }

        /** Pilih foto, video, atau berkas untuk dikirim. Hasil lewat window.onAttach(galat, {file, name, mime, size}). */
        @JavascriptInterface public void pickAttach() {
            ui.post(() -> {
                Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType("*/*");
                try { startActivityForResult(i, REQ_ATTACH); } catch (ActivityNotFoundException e) { MainActivity.this.toast("Pengelola berkas tidak ada"); }
            });
        }

        /** Buka media yang sudah diunduh dengan aplikasi lain. */
        @JavascriptInterface public void openMedia(String file, String name, String mime) {
            ui.post(() -> {
                Intent i = ChatFiles.view(engineFolder(), file, name, mime);
                if (i == null || !tryStart(i)) MainActivity.this.toast("Tidak ada aplikasi untuk membukanya. Coba simpan ke HP.");
            });
        }

        /** Simpan media yang sudah diunduh ke folder pilihan. */
        @JavascriptInterface public void saveMedia(String file, String name, String mime) {
            mediaToSave = file;
            ui.post(() -> {
                Intent i = new Intent(Intent.ACTION_CREATE_DOCUMENT);
                i.addCategory(Intent.CATEGORY_OPENABLE);
                i.setType(mime == null || mime.isEmpty() ? "application/octet-stream" : mime);
                i.putExtra(Intent.EXTRA_TITLE, name);
                try { startActivityForResult(i, REQ_SAVE_MEDIA); } catch (ActivityNotFoundException e) { MainActivity.this.toast("Pengelola berkas tidak ada"); }
            });
        }

        /* ---------- Suara tiruan ---------- */

        @JavascriptInterface public String voices() { return Engine.voices(engineDir()); }

        /** Pilih satu rekaman suara, boleh audio atau video. */
        @JavascriptInterface public void pickVoice(boolean sample) { pickClip(REQ_SAMPLE); }

        @JavascriptInterface public boolean voiceReady() { return new VoiceLab(MainActivity.this).ready(); }

        /** learn berarti rekamannya boleh dikirim ke layanan AI untuk mempelajari cara bicaranya. */
        @JavascriptInterface public void addVoice(String name, boolean learn) {
            work.execute(() -> {
                String err = "", note = "";
                long n = 0;
                try {
                    if (voiceSample == null) throw new IOException("Pilih dulu file suaranya");
                    Engine.configure(Prefs.config(MainActivity.this));
                    n = Engine.addVoice(engineDir(), name, voiceSample, new MediaTools(MainActivity.this, null));
                    if (learn) {
                        // Suaranya sudah jadi, jadi kegagalan di sini cukup diberitahukan.
                        try {
                            Engine.setVoiceStyle(engineDir(), n, Engine.styleFromSample(voiceSample));
                        } catch (Exception e) {
                            note = String.valueOf(e.getMessage());
                        }
                    }
                    voiceSample = null;
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onVoiceAdded && window.onVoiceAdded(" + JSONObject.quote(err) + "," + n + "," + JSONObject.quote(note) + ")";
                ui.post(() -> callJs(js));
            });
        }

        /* Mesin suara yang sangat mirip, dibuka sesudah pemilik suaranya membaca kalimat acak langsung di HP ini. */

        @JavascriptInterface public String voiceSentence() { return Engine.voiceSentence(); }

        @JavascriptInterface public void recordStart() {
            ui.post(() -> {
                if (checkSelfPermission(android.Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
                    requestPermissions(new String[]{android.Manifest.permission.RECORD_AUDIO}, REQ_MIC);
                    callJs("window.onRecord && window.onRecord('izin')");
                    return;
                }
                String err = mic.start();
                callJs("window.onRecord && window.onRecord(" + JSONObject.quote(err) + ")");
            });
        }

        @JavascriptInterface public void recordCancel() { try { mic.stop(); } catch (IOException ignored) { } }

        @JavascriptInterface public void recordStop(int n, String sentence) {
            work.execute(() -> {
                String err = "";
                try {
                    byte[] wav = mic.stop();
                    if (wav == null) throw new IOException("Rekamannya kosong, coba lagi");
                    Engine.configure(Prefs.config(MainActivity.this));
                    Engine.proveVoice(engineDir(), n, sentence, wav, new MediaTools(MainActivity.this, null));
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onProof && window.onProof(" + JSONObject.quote(err) + "," + n + ")";
                ui.post(() -> callJs(js));
            });
        }

        @JavascriptInterface public String twinState() { return TwinService.state(MainActivity.this); }

        @JavascriptInterface public void twinDownload() {
            if (!fetching.compareAndSet(false, true)) return;
            final Context app = getApplicationContext();
            new Thread(() -> {
                String err = "";
                try {
                    TwinService.download(app);
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                } finally {
                    fetching.set(false);
                }
                final String js = "window.onTwin && window.onTwin(" + JSONObject.quote(err) + ")";
                ui.post(() -> callJs(js));
            }, "unduh-mirip").start();
        }

        @JavascriptInterface public String renameVoice(int n, String name) {
            try {
                Engine.renameVoice(engineDir(), n, name);
                return "";
            } catch (Exception e) {
                return String.valueOf(e.getMessage());
            }
        }

        /** Pilih rekaman untuk satu emosi, misalnya marah. */
        @JavascriptInterface public void pickExtra(int n, String kind) {
            extraVoice = n;
            extraKind = kind;
            pickClip(REQ_EXTRA);
        }

        @JavascriptInterface public void removeExtra(int n, String kind) { Engine.removeVoiceSample(engineDir(), n, kind); }

        @JavascriptInterface public String setVoiceStyle(int n, String note) {
            try {
                Engine.setVoiceStyle(engineDir(), n, note);
                return "";
            } catch (Exception e) {
                return String.valueOf(e.getMessage());
            }
        }

        /** Minta AI menguraikan keterangan singkat menjadi catatan gaya bicara. */
        @JavascriptInterface public void suggestStyle(int n, String note) {
            work.execute(() -> {
                String err = "", text = "";
                try {
                    Engine.configure(Prefs.config(MainActivity.this));
                    text = Engine.suggestStyle(note);
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onVoiceStyle && window.onVoiceStyle(" + JSONObject.quote(err) + "," + n + "," + JSONObject.quote(text) + ")";
                ui.post(() -> callJs(js));
            });
        }

        @JavascriptInterface public void removeVoice(int n) {
            work.execute(() -> {
                String err = "";
                try {
                    Engine.removeVoice(engineDir(), n);
                } catch (Exception e) {
                    err = String.valueOf(e.getMessage());
                }
                final String js = "window.onVoiceRemoved && window.onVoiceRemoved(" + JSONObject.quote(err) + ")";
                ui.post(() -> callJs(js));
            });
        }

        /* ---------- Uji diri, hanya pada build debug ---------- */

        @JavascriptInterface public void selfTest() {
            if ((getApplicationInfo().flags & ApplicationInfo.FLAG_DEBUGGABLE) == 0) return;
            selfResult = "";
            work.execute(() -> selfResult = SelfTestRunner.run(MainActivity.this));
        }

        @JavascriptInterface public String selfTestResult() { return selfResult; }
    }

    // Folder yang sama dengan yang dipakai mesin bot di BotService.
    private File engineFolder() { return new File(getFilesDir(), "engine"); }

    private String engineDir() { return new File(getFilesDir(), "engine").getAbsolutePath(); }

    private boolean tryStart(Intent i) {
        try { startActivity(i); return true; } catch (Exception e) { return false; }
    }

    private void openAppSettings() {
        tryStart(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:" + getPackageName())));
    }
}
