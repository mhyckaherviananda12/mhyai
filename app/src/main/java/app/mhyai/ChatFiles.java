package app.mhyai;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.content.Intent;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import android.webkit.MimeTypeMap;
import android.webkit.WebResourceResponse;

import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileNotFoundException;
import java.io.FileOutputStream;
import java.io.FilterInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * Berkas media tampilan Chat. Melayani halaman lewat /media/, /kirim/, dan /foto/, dan meminjamkan satu berkas ke
 * aplikasi lain saat diketuk. Namanya selalu dicocokkan dulu supaya berkas lain milik bot tidak bisa terbaca.
 */
public class ChatFiles extends ContentProvider {
    private static final String AUTHORITY = "app.mhyai.chatfiles";
    private static final String MEDIA = "[0-9a-f]{32}\\.[a-z0-9]{1,5}";
    private static final String ATTACH = "[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}";

    /** Media yang sudah diunduh, atau null bila namanya tidak dikenal atau berkasnya tidak ada. */
    static File file(File engine, String name) {
        if (name == null || !name.matches(MEDIA)) return null;
        File f = new File(new File(engine, "media"), name);
        return f.isFile() ? f : null;
    }

    /* ---------------- Untuk halaman ---------------- */

    /** Hanya gambar, suara, dan video. Kembalian null berarti alamatnya bukan urusan kelas ini. */
    static WebResourceResponse serve(File engine, String path, Map<String, String> asked) {
        if (path == null) return null;
        File f = null;
        String mime = null;
        if (path.startsWith("/media/")) {
            String name = path.substring(7);
            f = file(engine, name);
            mime = mimeOf(name);
        } else if (path.startsWith("/kirim/")) {
            String name = path.substring(7);
            if (name.matches(ATTACH)) f = new File(new File(engine, "kirim"), name);
            mime = "image/*";
        } else if (path.startsWith("/foto/")) {
            String name = path.substring(6);
            if (name.matches("[0-9a-f]{32}\\.jpg")) f = new File(new File(engine, "foto"), name);
            mime = "image/jpeg";
        } else {
            return null;
        }
        Map<String, String> headers = new HashMap<>();
        // Nama berkas foto profil berganti setiap fotonya berganti, jadi aman diingat halaman.
        headers.put("Cache-Control", path.startsWith("/foto/") ? "max-age=604800, immutable" : "no-store");
        headers.put("X-Content-Type-Options", "nosniff");
        if (f == null || !f.isFile() || mime == null || !mime.matches("(image|audio|video)/.*") || mime.contains("svg")) return empty(404, "Not Found", headers);
        try {
            long size = f.length(), from = 0, to = size - 1;
            String range = null;
            if (asked != null) for (Map.Entry<String, String> h : asked.entrySet()) if ("range".equalsIgnoreCase(h.getKey())) range = h.getValue();
            headers.put("Accept-Ranges", "bytes");
            if (range == null || !range.matches("bytes=\\d+-\\d*")) {
                headers.put("Content-Length", String.valueOf(size));
                return new WebResourceResponse(mime, null, 200, "OK", headers, new FileInputStream(f));
            }
            String[] p = range.substring(6).split("-", 2);
            from = Long.parseLong(p[0]);
            if (!p[1].isEmpty()) to = Math.min(to, Long.parseLong(p[1]));
            if (from > to) {
                headers.put("Content-Range", "bytes */" + size);
                return empty(416, "Range Not Satisfiable", headers);
            }
            FileInputStream in = new FileInputStream(f);
            in.getChannel().position(from);
            headers.put("Content-Range", "bytes " + from + "-" + to + "/" + size);
            headers.put("Content-Length", String.valueOf(to - from + 1));
            return new WebResourceResponse(mime, null, 206, "Partial Content", headers, new Part(in, to - from + 1));
        } catch (IOException | NumberFormatException e) {
            return empty(404, "Not Found", headers);
        }
    }

    private static WebResourceResponse empty(int code, String text, Map<String, String> headers) {
        return new WebResourceResponse("text/plain", "UTF-8", code, text, headers, new ByteArrayInputStream(new byte[0]));
    }

    private static String mimeOf(String name) {
        String ext = name.substring(name.lastIndexOf('.') + 1).toLowerCase();
        if (ext.equals("ogg")) return "audio/ogg";
        return MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext);
    }

    /** Potongan berkas sepanjang yang diminta pemutar. */
    private static class Part extends FilterInputStream {
        private long left;

        Part(InputStream in, long size) { super(in); left = size; }

        @Override public int read() throws IOException {
            if (left <= 0) return -1;
            int c = super.read();
            if (c >= 0) left--;
            return c;
        }

        @Override public int read(byte[] b, int off, int len) throws IOException {
            if (left <= 0) return -1;
            int n = super.read(b, off, (int) Math.min(len, left));
            if (n > 0) left -= n;
            return n;
        }

        @Override public int available() throws IOException { return (int) Math.min(super.available(), left); }
    }

    /* ---------------- Berkas yang akan dikirim ---------------- */

    /** Salin berkas pilihan ke folder kirim. Mesin menghapusnya lagi sesudah terkirim. */
    static String take(Context c, File engine, Uri from, String name, long most) throws Exception {
        File folder = new File(engine, "kirim");
        if (!folder.isDirectory() && !folder.mkdirs()) throw new IOException("Penyimpanan HP penuh");
        File[] old = folder.listFiles();
        if (old != null) for (File f : old) f.delete();
        File to = new File(folder, UUID.randomUUID().toString());
        try (InputStream in = c.getContentResolver().openInputStream(from); OutputStream out = new FileOutputStream(to)) {
            if (in == null) throw new IOException("Berkas itu tidak bisa dibaca");
            copy(in, out, most);
        } catch (IOException e) {
            to.delete();
            throw e;
        }
        String mime = c.getContentResolver().getType(from);
        return new JSONObject().put("file", to.getName()).put("name", name).put("mime", mime == null ? "" : mime).put("size", to.length()).toString();
    }

    static void copy(InputStream in, OutputStream out, long most) throws IOException {
        byte[] buf = new byte[65536];
        long total = 0;
        for (int n; (n = in.read(buf)) > 0; ) {
            if ((total += n) > most) throw new IOException("Berkasnya terlalu besar, batasnya " + (most >> 20) + " MB");
            out.write(buf, 0, n);
        }
    }

    /* ---------------- Untuk aplikasi lain ---------------- */

    static Intent view(File engine, String file, String name, String mime) {
        if (file(engine, file) == null || file.endsWith(".apk")) return null;
        Uri u = new Uri.Builder().scheme("content").authority(AUTHORITY).appendPath(file).appendPath(name == null || name.isEmpty() ? file : name).build();
        Intent i = new Intent(Intent.ACTION_VIEW);
        i.setDataAndType(u, mime == null || mime.isEmpty() ? "*/*" : mime);
        i.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        return i;
    }

    private File of(Uri u) throws FileNotFoundException {
        List<String> p = u.getPathSegments();
        File f = getContext() == null || p.isEmpty() ? null : file(new File(getContext().getFilesDir(), "engine"), p.get(0));
        if (f == null) throw new FileNotFoundException("tidak ada");
        return f;
    }

    @Override public boolean onCreate() { return true; }

    @Override public ParcelFileDescriptor openFile(Uri u, String mode) throws FileNotFoundException {
        if (!"r".equals(mode)) throw new FileNotFoundException("hanya bisa dibaca");
        return ParcelFileDescriptor.open(of(u), ParcelFileDescriptor.MODE_READ_ONLY);
    }

    @Override public Cursor query(Uri u, String[] columns, String where, String[] args, String order) {
        if (columns == null) columns = new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
        MatrixCursor c = new MatrixCursor(columns, 1);
        try {
            File f = of(u);
            Object[] row = new Object[columns.length];
            for (int i = 0; i < columns.length; i++) {
                if (OpenableColumns.DISPLAY_NAME.equals(columns[i])) row[i] = u.getLastPathSegment();
                if (OpenableColumns.SIZE.equals(columns[i])) row[i] = f.length();
            }
            c.addRow(row);
        } catch (FileNotFoundException ignored) { }
        return c;
    }

    @Override public String getType(Uri u) {
        List<String> p = u.getPathSegments();
        return p.isEmpty() ? null : mimeOf(p.get(0));
    }

    @Override public Uri insert(Uri u, ContentValues v) { return null; }
    @Override public int delete(Uri u, String w, String[] a) { return 0; }
    @Override public int update(Uri u, ContentValues v, String w, String[] a) { return 0; }
}
