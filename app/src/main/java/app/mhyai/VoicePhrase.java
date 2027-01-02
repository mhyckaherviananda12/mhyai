package app.mhyai;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Random;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Satu tarikan ucapan di antara dua jeda. Mesin suaranya hampir tidak pernah berhenti di koma, jadi tiap frasa
 * diucapkan sendiri lalu disambung dengan jeda yang lamanya mengikuti tanda baca, emosi, dan kebiasaan orangnya.
 */
final class VoicePhrase {
    /** Kata terbanyak dalam satu tarikan napas. */
    private static final int BREATH = 12;
    private static final Pattern PIECE = Pattern.compile("([a-z ]+)([,.?!\u2026]?)(~*)");
    /** Imbuhan di ujung kalimat yang diucapkan menyambung, misalnya "makan dulu, ya". */
    private static final Set<String> CLOSING = new HashSet<>(Arrays.asList("ya", "yah", "kan", "sih", "deh", "dong", "nih", "tuh", "lho", "loh", "kok", "gitu", "oke", "bro", "sis", "kak", "bang", "mas", "mbak"));
    /** Kata yang enak didahului jeda bila kalimatnya terlalu panjang. */
    private static final Set<String> OPENING = new HashSet<>(Arrays.asList("yang", "dan", "di", "ke", "dari", "untuk", "buat", "dengan", "sama", "karena", "soalnya", "kalau", "kalo", "tapi", "terus", "jadi", "biar", "supaya", "sampai", "waktu", "pas", "atau", "sambil", "lalu"));

    /** Hurufnya saja, koma di dalamnya berarti tidak perlu berhenti. */
    final String text;
    /** Tanda baca sesudahnya. Spasi berarti dipotong karena terlalu panjang. */
    final char mark;
    /** Seberapa panjang bunyi terakhirnya diulur, dari tulisan seperti "imammm". */
    final int longer;

    private VoicePhrase(String text, char mark, int longer) { this.text = text; this.mark = mark; this.longer = longer; }

    /** Kalimatnya belum selesai di sini. */
    boolean open() { return mark == ',' || mark == ' ' || mark == '\u2026'; }

    /** Teks untuk mesinnya. Harus berakhir titik atau tanda tanya, karena tanpa itu ia suka mengulang kata terakhir. */
    String spoken() { return text + (mark == '?' ? "?" : "."); }

    /** Teks untuk menilai laju dan nadanya. */
    String marked() { return text + (open() ? ',' : mark); }

    int words() { return text.split(" ").length; }

    /** Masukannya sudah dirapikan oleh WordPieces.plain. */
    static List<VoicePhrase> split(String plain) {
        List<VoicePhrase> raw = new ArrayList<>(), out = new ArrayList<>();
        Matcher m = PIECE.matcher(plain);
        while (m.find()) {
            String text = m.group(1).trim();
            if (text.isEmpty()) continue;
            char mark = m.group(2).isEmpty() ? (m.end() == plain.length() ? '.' : ' ') : m.group(2).charAt(0);
            raw.add(new VoicePhrase(text, mark, m.group(3).length()));
        }
        for (int i = 0; i < raw.size(); i++) {
            VoicePhrase p = raw.get(i), before = out.isEmpty() ? null : out.get(out.size() - 1), after = i + 1 < raw.size() ? raw.get(i + 1) : null;
            boolean single = p.words() == 1 && p.longer == 0;
            if (single && before != null && before.mark == ',' && before.longer == 0 && !(p.mark == ',' || p.mark == ' ') && CLOSING.contains(p.text)) {
                out.set(out.size() - 1, new VoicePhrase(before.text + ", " + p.text, p.mark, 0));
            } else if (single && p.mark == ',' && after != null && (p.text.length() < 3 || after.words() < 4)) {
                raw.set(i + 1, new VoicePhrase(p.text + ", " + after.text, after.mark, after.longer)); // "nah, jadi gini" diucapkan menyambung
            } else out.addAll(p.breathe());
        }
        return out;
    }

    /** Potong yang tidak muat dalam satu tarikan napas, sedekat mungkin ke tengahnya. */
    private List<VoicePhrase> breathe() {
        String[] w = text.split(" ");
        List<VoicePhrase> out = new ArrayList<>();
        if (w.length <= BREATH) { out.add(this); return out; }
        int best = w.length / 2;
        double least = 99;
        for (int i = 4; i <= w.length - 4; i++) {
            double far = Math.abs(i - w.length / 2.0) + (w[i - 1].endsWith(",") ? 0 : OPENING.contains(w[i]) && !OPENING.contains(w[i - 1]) ? 1 : 6);
            if (far < least) { least = far; best = i; }
        }
        out.addAll(new VoicePhrase(String.join(" ", Arrays.copyOf(w, best)).replaceAll(",$", ""), ' ', 0).breathe());
        out.addAll(new VoicePhrase(String.join(" ", Arrays.copyOfRange(w, best, w.length)), mark, longer).breathe());
        return out;
    }

    /** Lama jeda di koma pada kalimat yang diucapkan utuh. */
    double comma(VoiceMood feel, float[] habit, double pace) {
        double brief = 0.22 * Math.max(0.85, Math.min(1.2, 5.4 / pace));
        return (habit == null ? brief : (brief + habit[0]) / 2) * feel.rest;
    }

    /**
     * Lama jeda sesudah frasa ini, dalam detik. habit adalah jeda pendek dan panjang yang biasa dipakai orangnya, atau null.
     * pace adalah laju bicaranya, dipakai bila kebiasaan jedanya belum tercatat.
     */
    double rest(VoiceMood feel, float[] habit, double pace, Random random) {
        double slow = Math.max(0.85, Math.min(1.2, 5.4 / pace)), brief = 0.22 * slow, full = 0.52 * slow;
        if (habit != null) { brief = (brief + habit[0]) / 2; full = (full + habit[1]) / 2; }
        double out;
        switch (mark) {
            case ' ': out = brief * 0.7; break;
            case ',': out = brief * (words() < 3 ? 0.8 : words() > 7 ? 1.2 : 1); break;
            case '\u2026': out = Math.max(0.55, Math.min(0.68, full * 1.2)); break;
            case '!': out = full * 0.9; break;
            case '?': out = full * 1.1; break;
            default: out = full;
        }
        if (longer > 0 && open()) out *= 0.7; // bunyi yang diulur sudah terasa seperti jeda
        // Tidak ada orang yang berhenti persis sama lama tiap kali.
        return out * feel.rest * (0.88 + 0.24 * random.nextDouble());
    }
}
