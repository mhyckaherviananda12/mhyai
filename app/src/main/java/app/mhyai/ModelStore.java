package app.mhyai;

import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.security.MessageDigest;

/** Mengunduh berkas model sekali saja. Unduhan yang terputus dilanjutkan, dan isinya harus cocok dengan sidik SHA-256. */
final class ModelStore {
    interface Progress { void at(long bytes); }

    private static final String HUB = "https://huggingface.co/";

    /** file berisi nama di HP, alamat di Hugging Face, lalu sidiknya. */
    static synchronized void fetch(File dir, String[] file, Progress progress) throws Exception {
        File f = new File(dir, file[0]);
        if (f.exists()) return;
        dir.mkdirs();
        File part = new File(dir, file[0] + ".unduh");
        for (int trial = 0; ; trial++) {
            try {
                download(file[1], part, progress);
                break;
            } catch (java.net.SocketException | java.net.SocketTimeoutException | java.net.UnknownHostException | java.net.ProtocolException | javax.net.ssl.SSLException e) {
                if (trial == 4) throw new IOException("Mesin suara gagal diunduh, periksa internet. Nanti dilanjutkan dari yang sudah terunduh");
                Thread.sleep(1500L << trial);
            }
        }
        MessageDigest sha = MessageDigest.getInstance("SHA-256");
        try (InputStream in = new FileInputStream(part)) {
            byte[] buf = new byte[1 << 20];
            for (int n; (n = in.read(buf)) > 0; ) sha.update(buf, 0, n);
        }
        StringBuilder hex = new StringBuilder();
        for (byte b : sha.digest()) hex.append(String.format("%02x", b));
        if (!hex.toString().equals(file[2])) { part.delete(); throw new IOException("Unduhan mesin suara rusak, coba lagi"); }
        if (!part.renameTo(f)) throw new IOException("Mesin suara gagal disimpan");
    }

    private static void download(String path, File part, Progress progress) throws Exception {
        long have = part.length();
        HttpURLConnection h = (HttpURLConnection) new URL(HUB + path).openConnection();
        h.setConnectTimeout(20000);
        h.setReadTimeout(30000);
        if (have > 0) h.setRequestProperty("Range", "bytes=" + have + "-");
        try {
            int code = h.getResponseCode();
            if (code == 416) { part.delete(); throw new java.net.ProtocolException("ulang"); }
            if (code != 200 && code != 206) throw new IOException("Mesin suara gagal diunduh (" + code + "), coba lagi nanti");
            if (code == 200) have = 0;
            long length = h.getContentLengthLong();
            if (length > 0 && part.getParentFile().getUsableSpace() < length + (200L << 20))
                throw new IOException("Penyimpanan HP kurang, kosongkan sekitar " + Math.max(1, Math.round((length + (200L << 20)) / 1e9)) + " GB dulu");
            long got = 0;
            try (InputStream in = h.getInputStream(); OutputStream o = new FileOutputStream(part, have > 0)) {
                byte[] buf = new byte[1 << 16];
                for (int n; (n = in.read(buf)) > 0; ) {
                    o.write(buf, 0, n);
                    got += n;
                    if (progress != null) progress.at(have + got);
                }
            }
            if (length > 0 && got < length) throw new java.net.ProtocolException("putus");
        } finally {
            h.disconnect();
        }
    }

    private ModelStore() { }
}
