package app.mhyai;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.BitmapShader;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ImageDecoder;
import android.graphics.Matrix;
import android.graphics.Paint;
import android.graphics.Shader;
import android.graphics.Typeface;
import android.graphics.pdf.PdfRenderer;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaFormat;
import android.media.MediaMetadataRetriever;
import android.media.MediaMuxer;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.os.Build;
import android.text.Layout;
import android.text.StaticLayout;
import android.text.TextPaint;
import android.util.Log;

import com.google.android.gms.common.moduleinstall.ModuleInstall;
import com.google.android.gms.common.moduleinstall.ModuleInstallRequest;
import com.google.android.gms.tasks.Tasks;
import com.google.mlkit.vision.common.InputImage;
import com.google.mlkit.vision.segmentation.subject.SubjectSegmentation;
import com.google.mlkit.vision.segmentation.subject.SubjectSegmentationResult;
import com.google.mlkit.vision.segmentation.subject.SubjectSegmenter;
import com.google.mlkit.vision.segmentation.subject.SubjectSegmenterOptions;

import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.TimeUnit;

import app.mhyai.core.engine.Host;

/** Pekerjaan gambar, suara, dan video yang diminta mesin Go. */
public class MediaTools implements Host {
    private static final int SIDE = 512;
    private final Context context;
    private final Runnable onState;

    MediaTools(Context c, Runnable onState) {
        this.context = c.getApplicationContext();
        this.onState = onState;
    }

    @Override
    public void event(String kind, String text) {
        if ("state".equals(kind) && onState != null) onState.run();
    }

    /* ---------------- Suara ---------------- */

    @Override
    public byte[] pcmToOgg(byte[] pcm, long sampleRate) throws Exception {
        if (Build.VERSION.SDK_INT < 29) throw new IOException("Android di bawah 10");
        int rate = (int) sampleRate;
        File out = File.createTempFile("suara", ".ogg", context.getCacheDir());
        MediaCodec codec = null;
        MediaMuxer muxer = null;
        boolean started = false;
        try {
            MediaFormat f = MediaFormat.createAudioFormat(MediaFormat.MIMETYPE_AUDIO_OPUS, rate, 1);
            f.setInteger(MediaFormat.KEY_BIT_RATE, 32000);
            f.setInteger(MediaFormat.KEY_MAX_INPUT_SIZE, 16384);
            codec = MediaCodec.createEncoderByType(MediaFormat.MIMETYPE_AUDIO_OPUS);
            codec.configure(f, null, null, MediaCodec.CONFIGURE_FLAG_ENCODE);
            codec.start();
            muxer = new MediaMuxer(out.getAbsolutePath(), MediaMuxer.OutputFormat.MUXER_OUTPUT_OGG);
            MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
            int pos = 0, track = -1;
            boolean inputDone = false;
            long deadline = System.currentTimeMillis() + 60000;
            while (true) {
                if (System.currentTimeMillis() > deadline) throw new IOException("penyandi Opus macet");
                if (!inputDone) {
                    int in = codec.dequeueInputBuffer(10000);
                    if (in >= 0) {
                        ByteBuffer b = codec.getInputBuffer(in);
                        b.clear();
                        int n = Math.min(Math.min(b.remaining(), rate / 25 * 2), pcm.length - pos);
                        b.put(pcm, pos, n);
                        long at = (pos / 2) * 1000000L / rate;
                        pos += n;
                        inputDone = pos >= pcm.length;
                        codec.queueInputBuffer(in, 0, n, at, inputDone ? MediaCodec.BUFFER_FLAG_END_OF_STREAM : 0);
                    }
                }
                int o = codec.dequeueOutputBuffer(info, 10000);
                if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                    track = muxer.addTrack(codec.getOutputFormat());
                    muxer.start();
                    started = true;
                } else if (o >= 0) {
                    ByteBuffer b = codec.getOutputBuffer(o);
                    if (started && info.size > 0 && (info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG) == 0) {
                        muxer.writeSampleData(track, b, info);
                    }
                    codec.releaseOutputBuffer(o, false);
                    if ((info.flags & MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0) break;
                }
            }
            muxer.stop();
            started = false;
            return readAll(new FileInputStream(out));
        } finally {
            if (muxer != null) {
                try { if (started) muxer.stop(); } catch (Exception ignored) { }
                muxer.release();
            }
            if (codec != null) codec.release();
            out.delete();
        }
    }

    @Override
    public byte[] voicePrint(byte[] sample) throws Exception {
        byte[] voice = new VoiceLab(context).print(sample);
        try {
            return TwinService.learn(context, voice, sample);
        } catch (Exception e) {
            android.util.Log.w("suara", "Ciri untuk mesin yang mirip gagal dibuat", e);
            return voice;
        }
    }

    /** Cocokkan pembaca kalimat izin dengan suaranya. Hasilnya suara yang sama dengan tanda izin. */
    public byte[] voiceConsent(byte[] voice, byte[] live) throws Exception { return new VoiceLab(context).consent(voice, VoiceDsp.fromPcm(live, 44)); }

    /** Dibuat mesin yang mirip bila pemilik suaranya sudah memberi izin. Bila mesinnya gagal, dipakai mesin biasa supaya pesannya tetap terkirim. */
    public byte[] speakAs(String text, byte[] voice) throws Exception {
        if (TwinService.usable(context, voice)) {
            try {
                return TwinService.speak(context, text, voice);
            } catch (Exception e) {
                android.util.Log.w("suara", "Mesin yang mirip gagal", e);
                app.mhyai.core.engine.Engine.note("Suara mirip gagal, dipakai mesin biasa. " + e.getMessage());
            }
        }
        return new VoiceLab(context).speak(text, voice);
    }

    /* ---------------- Stiker ---------------- */

    private static Bitmap decode(byte[] data, int maxSide) throws IOException {
        Bitmap b;
        if (Build.VERSION.SDK_INT >= 28) {
            b = ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(data)), (decoder, info, source) -> {
                decoder.setAllocator(ImageDecoder.ALLOCATOR_SOFTWARE);
                int big = Math.max(info.getSize().getWidth(), info.getSize().getHeight());
                if (big > maxSide) decoder.setTargetSampleSize(Math.max(1, big / maxSide));
            });
        } else {
            BitmapFactory.Options o = new BitmapFactory.Options();
            o.inJustDecodeBounds = true;
            BitmapFactory.decodeByteArray(data, 0, data.length, o);
            int sample = Math.max(1, Math.max(o.outWidth, o.outHeight) / maxSide);
            o = new BitmapFactory.Options();
            o.inSampleSize = sample;
            b = BitmapFactory.decodeByteArray(data, 0, data.length, o);
        }
        if (b == null) throw new IOException("gambar tidak terbaca");
        return b;
    }

    private static Bitmap blank() { return Bitmap.createBitmap(SIDE, SIDE, Bitmap.Config.ARGB_8888); }

    private static void drawFit(Canvas c, Bitmap src) {
        float s = Math.min((float) SIDE / src.getWidth(), (float) SIDE / src.getHeight());
        Matrix m = new Matrix();
        m.setScale(s, s);
        m.postTranslate((SIDE - src.getWidth() * s) / 2f, (SIDE - src.getHeight() * s) / 2f);
        c.drawBitmap(src, m, new Paint(Paint.FILTER_BITMAP_FLAG | Paint.ANTI_ALIAS_FLAG));
    }

    @SuppressWarnings("deprecation")
    private static byte[] webp(Bitmap b, int quality) {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        Bitmap.CompressFormat f = Build.VERSION.SDK_INT >= 30 ? Bitmap.CompressFormat.WEBP_LOSSY : Bitmap.CompressFormat.WEBP;
        b.compress(f, quality, o);
        return o.toByteArray();
    }

    /** Stiker diam dibuat sekecil mungkin di bawah 100 KB. */
    private static byte[] stickerBytes(Bitmap b) {
        int q = 85;
        byte[] data = webp(b, q);
        while (data.length > 100_000 && q > 20) data = webp(b, q -= 15);
        return data;
    }

    private static StaticLayout layout(String text, TextPaint p, int width) {
        return StaticLayout.Builder.obtain(text, 0, text.length(), p, width)
                .setAlignment(Layout.Alignment.ALIGN_CENTER).setIncludePad(false).build();
    }

    private static boolean wordsFit(String text, TextPaint p, int width) {
        for (String w : text.split("\\s+")) if (p.measureText(w) > width) return false;
        return true;
    }

    /** Tulisan putih bergaris tepi hitam. where 0 di atas, 1 di tengah, 2 di bawah. */
    private static void drawText(Canvas c, String text, int where, float startSize, int maxHeight) {
        if (text == null || text.isEmpty()) return;
        TextPaint p = new TextPaint(Paint.ANTI_ALIAS_FLAG);
        p.setTypeface(Typeface.create("sans-serif-condensed", Typeface.BOLD));
        int width = SIDE - 32;
        float size = startSize;
        p.setTextSize(size);
        StaticLayout l = layout(text, p, width);
        while (size > 18 && (l.getHeight() > maxHeight || !wordsFit(text, p, width))) {
            size -= 4;
            p.setTextSize(size);
            l = layout(text, p, width);
        }
        float y = where == 0 ? 10 : where == 2 ? SIDE - l.getHeight() - 14 : (SIDE - l.getHeight()) / 2f;
        c.save();
        c.translate(16, y);
        p.setStyle(Paint.Style.STROKE);
        p.setStrokeJoin(Paint.Join.ROUND);
        p.setStrokeWidth(Math.max(4, size / 6));
        p.setColor(Color.BLACK);
        l.draw(c);
        p.setStyle(Paint.Style.FILL);
        p.setColor(Color.WHITE);
        l.draw(c);
        c.restore();
    }

    @Override
    public byte[] sticker(byte[] image, String top, String bottom, boolean round) throws Exception {
        Bitmap src = decode(image, 1024);
        Bitmap out = blank();
        Canvas c = new Canvas(out);
        if (round) {
            int side = Math.min(src.getWidth(), src.getHeight());
            BitmapShader shader = new BitmapShader(src, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP);
            Matrix m = new Matrix();
            m.setTranslate(-(src.getWidth() - side) / 2f, -(src.getHeight() - side) / 2f);
            m.postScale((float) SIDE / side, (float) SIDE / side);
            shader.setLocalMatrix(m);
            Paint p = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
            p.setShader(shader);
            c.drawCircle(SIDE / 2f, SIDE / 2f, SIDE / 2f, p);
        } else {
            drawFit(c, src);
        }
        drawText(c, top.toUpperCase(), 0, 68, 170);
        drawText(c, bottom.toUpperCase(), 2, 68, 170);
        return stickerBytes(out);
    }

    @Override
    public byte[] textSticker(String text) throws Exception {
        Bitmap out = blank();
        drawText(new Canvas(out), text, 1, 150, SIDE - 40);
        return stickerBytes(out);
    }

    private static SubjectSegmenter segmenter() {
        return SubjectSegmentation.getClient(new SubjectSegmenterOptions.Builder().enableForegroundBitmap().build());
    }

    /** Minta Google Play mengunduh modul hapus latar lebih awal. */
    void prepare() {
        try {
            ModuleInstall.getClient(context).installModules(ModuleInstallRequest.newBuilder().addApi(segmenter()).build());
        } catch (Exception e) {
            Log.w("MhyAi", "Modul hapus latar belum bisa diminta", e);
        }
    }

    @Override
    public byte[] removeBackground(byte[] image) throws Exception {
        SubjectSegmenter seg = segmenter();
        try {
            Bitmap src = decode(image, 1024);
            SubjectSegmentationResult r = Tasks.await(seg.process(InputImage.fromBitmap(src, 0)), 60, TimeUnit.SECONDS);
            Bitmap fg = r.getForegroundBitmap();
            if (fg == null) throw new IOException("tidak ada objek yang dikenali");
            int w = fg.getWidth(), h = fg.getHeight(), x0 = w, y0 = h, x1 = -1, y1 = -1;
            int[] row = new int[w];
            for (int y = 0; y < h; y++) {
                fg.getPixels(row, 0, w, 0, y, w, 1);
                for (int x = 0; x < w; x++) {
                    if ((row[x] >>> 24) > 24) {
                        if (x < x0) x0 = x;
                        if (x > x1) x1 = x;
                        if (y < y0) y0 = y;
                        y1 = y;
                    }
                }
            }
            if (x1 < 0) throw new IOException("tidak ada objek yang dikenali");
            Bitmap out = blank();
            drawFit(new Canvas(out), Bitmap.createBitmap(fg, x0, y0, x1 - x0 + 1, y1 - y0 + 1));
            return stickerBytes(out);
        } finally {
            seg.close();
        }
    }

    @Override
    public byte[] videoFrames(String path, long maxBytes) throws Exception {
        MediaMetadataRetriever r = new MediaMetadataRetriever();
        List<Bitmap> frames = new ArrayList<>();
        int step = 125;
        try {
            r.setDataSource(path);
            String d = r.extractMetadata(MediaMetadataRetriever.METADATA_KEY_DURATION);
            long ms = Math.min(6000, d == null ? 0 : Long.parseLong(d));
            int count = (int) Math.max(1, Math.min(48, ms / step));
            for (int i = 0; i < count; i++) {
                Bitmap f = r.getFrameAtTime(i * step * 1000L, MediaMetadataRetriever.OPTION_CLOSEST);
                if (f == null) continue;
                Bitmap out = blank();
                drawFit(new Canvas(out), f);
                frames.add(out);
                f.recycle();
            }
        } finally {
            r.release();
        }
        if (frames.isEmpty()) throw new IOException("video tidak bisa dibaca");
        int quality = 50;
        while (true) {
            List<byte[]> parts = new ArrayList<>();
            long total = 0;
            for (Bitmap f : frames) {
                byte[] w = webp(f, quality);
                parts.add(w);
                total += w.length + 32;
            }
            if (total <= maxBytes || (quality <= 10 && frames.size() <= 6)) {
                ByteArrayOutputStream o = new ByteArrayOutputStream();
                writeLe(o, step);
                for (byte[] w : parts) {
                    writeLe(o, w.length);
                    o.write(w);
                }
                return o.toByteArray();
            }
            if (quality > 10) {
                quality -= 20;
            } else {
                // Masih kebesaran, separuh bingkai dibuang dan sisanya ditahan dua kali lebih lama.
                List<Bitmap> half = new ArrayList<>();
                for (int i = 0; i < frames.size(); i += 2) half.add(frames.get(i));
                frames = half;
                step *= 2;
            }
        }
    }

    /** Potret satu halaman PDF, dipakai untuk menyalin gambar di dalamnya ke Word. */
    @Override
    public byte[] pdfPage(String path, long page, long width) throws Exception {
        try (ParcelFileDescriptor fd = ParcelFileDescriptor.open(new File(path), ParcelFileDescriptor.MODE_READ_ONLY);
             PdfRenderer doc = new PdfRenderer(fd);
             PdfRenderer.Page p = doc.openPage((int) page)) {
            int w = (int) Math.min(width, 2400), h = Math.round(w * (float) p.getHeight() / Math.max(1, p.getWidth()));
            if (h > 3400) {
                w = Math.max(1, Math.round(w * 3400f / h));
                h = 3400;
            }
            Bitmap b = Bitmap.createBitmap(w, Math.max(1, h), Bitmap.Config.ARGB_8888);
            b.eraseColor(Color.WHITE);
            p.render(b, null, null, PdfRenderer.Page.RENDER_MODE_FOR_PRINT);
            ByteArrayOutputStream o = new ByteArrayOutputStream();
            b.compress(Bitmap.CompressFormat.JPEG, 95, o);
            b.recycle();
            return o.toByteArray();
        }
    }

    /** Suara video sebagai WAV, atau kosong bila videonya tidak bersuara. */
    @Override
    public byte[] videoSound(String path) throws Exception {
        MediaMetadataRetriever r = new MediaMetadataRetriever();
        try {
            r.setDataSource(path);
            if (!"yes".equals(r.extractMetadata(MediaMetadataRetriever.METADATA_KEY_HAS_AUDIO))) return new byte[0];
        } finally {
            r.release();
        }
        return AudioClip.toWav(context, Uri.fromFile(new File(path)), 7);
    }

    private static void writeLe(OutputStream o, int v) throws IOException {
        o.write(v);
        o.write(v >> 8);
        o.write(v >> 16);
        o.write(v >> 24);
    }

    @Override
    public byte[] stickerToPng(byte[] data) throws Exception {
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        decode(data, 1024).compress(Bitmap.CompressFormat.PNG, 100, o);
        return o.toByteArray();
    }

    @Override
    public byte[] thumbnail(byte[] image) throws Exception {
        Bitmap b = decode(image, 200);
        float s = Math.min(1f, 96f / Math.max(b.getWidth(), b.getHeight()));
        Bitmap t = Bitmap.createScaledBitmap(b, Math.max(1, Math.round(b.getWidth() * s)), Math.max(1, Math.round(b.getHeight() * s)), true);
        ByteArrayOutputStream o = new ByteArrayOutputStream();
        t.compress(Bitmap.CompressFormat.JPEG, 60, o);
        return o.toByteArray();
    }

    /* ---------------- Gambar menu ---------------- */

    private static File customMenu(Context c) { return new File(c.getFilesDir(), "menu.jpg"); }

    static byte[] menuBytes(Context c) throws IOException {
        File f = customMenu(c);
        return readAll(f.exists() ? new FileInputStream(f) : c.getAssets().open("menu.jpg"));
    }

    static boolean saveMenuImage(Context c, Uri uri) {
        try {
            byte[] data = readAll(c.getContentResolver().openInputStream(uri));
            Bitmap b = decode(data, 1600);
            Bitmap flat = Bitmap.createBitmap(b.getWidth(), b.getHeight(), Bitmap.Config.ARGB_8888);
            Canvas canvas = new Canvas(flat);
            canvas.drawColor(Color.WHITE);
            canvas.drawBitmap(b, 0, 0, null);
            try (OutputStream o = new FileOutputStream(customMenu(c))) {
                flat.compress(Bitmap.CompressFormat.JPEG, 88, o);
            }
            return true;
        } catch (Exception e) {
            Log.w("MhyAi", "Gambar menu gagal disimpan", e);
            return false;
        }
    }

    static void resetMenuImage(Context c) { customMenu(c).delete(); }

    @Override
    public byte[] menuImage() throws Exception { return menuBytes(context); }

    static byte[] readAll(InputStream in) throws IOException {
        if (in == null) throw new IOException("berkas tidak ada");
        try (InputStream input = in) {
            ByteArrayOutputStream o = new ByteArrayOutputStream();
            byte[] buf = new byte[65536];
            int n;
            while ((n = input.read(buf)) > 0) {
                o.write(buf, 0, n);
                if (o.size() > 30 * 1024 * 1024) throw new IOException("berkas terlalu besar");
            }
            return o.toByteArray();
        }
    }
}
