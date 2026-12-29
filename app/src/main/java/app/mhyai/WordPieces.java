package app.mhyai;

import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.text.Normalizer;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** Pemecah kata SentencePiece jenis BPE, cukup untuk model suara Indonesia. */
final class WordPieces {
    private static final char GAP = '\u2581';
    private final Map<String, Integer> ids = new HashMap<>();
    private final List<Float> scores = new ArrayList<>();

    WordPieces(byte[] model) throws IOException {
        ByteBuffer b = ByteBuffer.wrap(model).order(ByteOrder.LITTLE_ENDIAN);
        while (b.hasRemaining()) {
            long key = varint(b);
            if (key != 10) { skip(b, key); continue; }
            int end = (int) varint(b) + b.position();
            String piece = "";
            float score = 0;
            long type = 1;
            while (b.position() < end) {
                long k = varint(b);
                if (k == 10) {
                    byte[] t = new byte[(int) varint(b)];
                    b.get(t);
                    piece = new String(t, StandardCharsets.UTF_8);
                } else if (k == 21) score = b.getFloat();
                else if (k == 24) type = varint(b);
                else skip(b, k);
            }
            if (type == 1) ids.put(piece, scores.size());
            scores.add(score);
        }
        if (ids.isEmpty()) throw new IOException("Kamus suara rusak");
    }

    private static long varint(ByteBuffer b) {
        long v = 0;
        for (int shift = 0; ; shift += 7) {
            byte x = b.get();
            v |= (long) (x & 127) << shift;
            if (x >= 0) return v;
        }
    }

    private static void skip(ByteBuffer b, long key) throws IOException {
        switch ((int) (key & 7)) {
            case 0: varint(b); break;
            case 1: b.position(b.position() + 8); break;
            case 2: { int n = (int) varint(b); b.position(b.position() + n); break; }
            case 5: b.position(b.position() + 4); break;
            default: throw new IOException("Kamus suara rusak");
        }
    }

    /**
     * Hanya huruf a sampai z, koma, titik, dan tanda tanya yang dikenal modelnya. Tanda seru dibiarkan dulu
     * sebagai penanda kalimat bersemangat, lalu menjadi titik saat dibacakan.
     */
    static String plain(String text) {
        return Normalizer.normalize(text, Normalizer.Form.NFKD).toLowerCase(java.util.Locale.ROOT).replaceAll("\\p{M}+", "")
                .replaceAll("['\u2019]", "").replaceAll("[;\n]+", ".").replace(':', ',')
                .replaceAll("[^a-z,.?!~]+", " ").replaceAll(" +([,.?!])", "$1").replaceAll("(~+)([,.?!]+)", "$2$1").replaceAll("[,.!]*\\?[,.?!]*", "?")
                .replaceAll("([,.?!])[,.?!]+", "$1").replaceAll("([,.?!])(?=[a-z])", "$1 ").replaceAll("^[ ,.?!]+", "").trim();
    }

    long[] encode(String plain) {
        List<String> parts = new ArrayList<>();
        for (char c : (GAP + plain.replace('!', '.').replace(' ', GAP)).toCharArray()) parts.add(String.valueOf(c));
        while (true) {
            int at = -1;
            float best = Float.NEGATIVE_INFINITY;
            for (int i = 0; i + 1 < parts.size(); i++) {
                Integer id = ids.get(parts.get(i) + parts.get(i + 1));
                if (id != null && scores.get(id) > best) { best = scores.get(id); at = i; }
            }
            if (at < 0) break;
            parts.set(at, parts.get(at) + parts.remove(at + 1));
        }
        long[] out = new long[parts.size()];
        for (int i = 0; i < out.length; i++) {
            Integer id = ids.get(parts.get(i));
            out[i] = id == null ? 0 : id;
        }
        return out;
    }

    /**
     * Potong per kalimat supaya nada dan jedanya wajar. Kalimat yang terlalu panjang dipotong di koma,
     * dan kalimat yang sangat pendek digabung ke kalimat berikutnya. Tiap potongan selalu berakhir titik atau
     * tanda tanya, karena tanpa itu modelnya suka mengulang kata terakhir.
     */
    List<String> chunks(String plain, int max) {
        // Tanda ~ berarti bunyi akhir kata itu dipanjangkan, jadi potongannya harus berakhir di situ.
        List<String> all = new ArrayList<>();
        for (String piece : plain.split("(?<=~)[ ,.?!]+")) {
            List<String> some = sentences(piece.replace("~", ""), max);
            if (some.isEmpty()) continue;
            int last = some.size() - 1;
            some.set(last, some.get(last) + piece.replaceAll("[^~]", ""));
            all.addAll(some);
        }
        return all;
    }

    private List<String> sentences(String plain, int max) {
        List<String> out = new ArrayList<>();
        String wait = "";
        for (String sentence : plain.split("(?<=[.?!]) ")) {
            String now = wait.isEmpty() ? sentence : wait + " " + sentence;
            wait = "";
            if (now.split(" ").length < 4) { wait = now; continue; }
            List<String> parts = fit(now, max);
            // Akhiran koma menandai potongan di tengah kalimat, dipakai untuk jeda yang lebih pendek.
            for (int i = 0; i < parts.size(); i++) out.add(i + 1 < parts.size() ? parts.get(i).replaceFirst("[,.?!]*$", ",") : parts.get(i));
        }
        if (!wait.isEmpty()) {
            if (out.isEmpty()) out.add(wait);
            else out.set(out.size() - 1, out.get(out.size() - 1) + " " + wait);
        }
        return out;
    }

    /** Teks yang dibacakan untuk satu potongan. */
    static String closed(String marked) {
        String chunk = marked.replace("~", "");
        return chunk.endsWith("?") ? chunk : chunk.replaceFirst("[,.!]*$", ".");
    }

    private List<String> fit(String s, int max) {
        List<String> out = new ArrayList<>();
        if (encode(s).length <= max) { out.add(s); return out; }
        String[] parts = s.contains(", ") ? s.split("(?<=,) ") : s.split(" ");
        if (parts.length == 1) { out.add(s); return out; }
        String now = "";
        for (String p : parts) {
            String joined = now.isEmpty() ? p : now + " " + p;
            if (now.isEmpty() || encode(joined).length <= max) now = joined;
            else { out.addAll(fit(now, max)); now = p; }
        }
        if (now.equals(s)) out.add(s); else out.addAll(fit(now, max));
        return out;
    }
}
