package app.mhyai;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Menjaga gaya bicara tiap suara tiruan. Laju, tinggi nada, rentang nada, dan cara mengakhiri kalimat diukur
 * dari rekaman contohnya, lalu dari beberapa hasil mesin dipilih yang paling dekat dan lajunya dirapikan ke situ.
 * Nadanya sendiri tidak pernah diubah, karena menggeser nada ikut mengubah warna suara orangnya. Semuanya hitungan murni, tanpa bagian Android.
 */
final class VoicePace {
    /** Suku kata per detik untuk suara lama yang belum punya catatan gaya bicara. */
    private static final double USUAL = 5.4;
    /** Panjang catatan gaya, yaitu laju, nada akhir kalimat, lalu lima titik sebaran nada. */
    static final int STYLE = 8;
    private static final float MARK = 20261230f;
    /** Hasil pencocokan taksiran laju dengan laju sebenarnya. */
    private static final double SLOPE = 0.89, BASE = 1.19;
    private static final double[] POINTS = {0.1, 0.25, 0.5, 0.75, 0.9};
    private static final Pattern VOWELS = Pattern.compile("(?:ai|au|oi)(?![a-z])|[aiueo]");
    private static final Pattern SLOW = Pattern.compile("\\b(?:maaf|maafin|sedih|kangen|rindu|cape|capek|lelah|sabar|duka|berduka|menyesal|nyesel|kecewa|nangis|sakit|" +
            "sayang|tenang|pelan|sepi|sendiri|kehilangan|tidur|ngantuk|semoga|terima kasih|makasih|hati hati)\\b");
    private static final Pattern FAST = Pattern.compile("\\b(?:ayo|yuk|buruan|cepat|cepet|cepetan|awas|woi|woy|hei|asik|asyik|hore|yes|gila|keren|mantap|mantul|semangat|gas|" +
            "parah|kaget|serius|sumpah|marah|kesel|kesal|anjay|wah|wih|selamat)\\b");
    private static final Pattern ASKING = Pattern.compile("\\b(?:apa|apaan|siapa|mana|kapan|kenapa|mengapa|gimana|bagaimana|berapa|ngapain)\\b");

    static int syllables(String text) {
        Matcher m = VOWELS.matcher(text.replaceAll("([aiueo])\\1{2,}", "$1$1"));
        int n = 0;
        while (m.find()) n++;
        return Math.max(1, n);
    }

    /** Laju yang pas untuk satu potongan kalimat, berangkat dari laju bicara orangnya sendiri. */
    static double target(String chunk, float[] style) {
        double pace = style == null ? USUAL : Math.max(3.4, Math.min(7, 0.85 * style[1] + 0.15 * 5.2));
        if (SLOW.matcher(chunk).find()) pace *= 0.94;
        else if (chunk.contains("!") || FAST.matcher(chunk).find()) pace *= 1.07;
        int n = syllables(chunk);
        if (n < 7) pace *= 0.94;
        else if (n > 22) pace *= 1.03;
        return pace;
    }

    /** Lama bicara tanpa jeda di tengah kalimat, dalam detik. */
    static double talking(float[] a, int rate) {
        int w = rate / 50, n = a.length / w, busy = n, run = 0;
        double top = 0;
        double[] level = new double[n];
        for (int i = 0; i < n; i++) {
            for (int k = i * w; k < (i + 1) * w; k++) level[i] += a[k] * a[k];
            top = Math.max(top, level[i]);
        }
        for (int i = 0; i <= n; i++) {
            if (i < n && level[i] < top * 4e-4) { run++; continue; }
            if (run >= 6) busy -= run;
            run = 0;
        }
        return Math.max(0.1, busy * 0.02);
    }

    /** Nada tiap 10 milidetik dalam semiton, dihitung dari tengah bingkai 40 milidetik. Nol bila tidak bernada. */
    static double[] contour(float[] in, int rate) {
        int down = rate / 8000, size = 320, hop = 80, low = 8000 / 400, high = 8000 / 65;
        float[] a = new float[in.length / down];
        for (int i = 0; i < a.length; i++) {
            for (int k = 0; k < down; k++) a[i] += in[i * down + k] / down;
        }
        int frames = (a.length - size - high) / hop;
        if (frames < 10) return new double[0];
        double top = 0;
        double[] power = new double[frames], pitch = new double[frames];
        for (int t = 0; t < frames; t++) {
            for (int i = 0; i < size; i++) power[t] += a[t * hop + i] * a[t * hop + i];
            top = Math.max(top, power[t]);
        }
        double[] fit = new double[high + 1];
        for (int t = 0; t < frames; t++) {
            if (power[t] < top * 0.003) continue;
            double best = 0;
            for (int lag = low; lag <= high; lag++) {
                double dot = 0, own = 1e-9;
                for (int i = t * hop; i < t * hop + size; i++) { dot += a[i] * a[i + lag]; own += a[i + lag] * a[i + lag]; }
                fit[lag] = dot / Math.sqrt(own * power[t]);
                best = Math.max(best, fit[lag]);
            }
            if (best < 0.6) continue;
            // Puncak pertama yang hampir setinggi puncak tertinggi, supaya tidak terbaca satu oktaf di bawahnya.
            for (int lag = low + 1; lag < high; lag++) {
                if (fit[lag] < best * 0.9 || fit[lag] < fit[lag - 1] || fit[lag] < fit[lag + 1]) continue;
                double bend = fit[lag - 1] - 2 * fit[lag] + fit[lag + 1];
                double exact = lag + (bend < 0 ? 0.5 * (fit[lag - 1] - fit[lag + 1]) / bend : 0);
                pitch[t] = 12 * Math.log(8000 / exact / 55) / Math.log(2);
                break;
            }
        }
        return pitch;
    }

    /** Lima titik sebaran nada, atau null bila bagian yang bernada terlalu sedikit. */
    static double[] spread(double[] pitch) {
        double[] all = java.util.Arrays.stream(pitch).filter(x -> x != 0).sorted().toArray();
        if (all.length < 15) return null;
        // Bacaan yang jauh dari nada tengah hampir selalu salah satu oktaf.
        double middle = all[all.length / 2];
        double[] sane = java.util.Arrays.stream(all).filter(x -> Math.abs(x - middle) <= 9).toArray(), out = new double[POINTS.length];
        for (int i = 0; i < out.length; i++) out[i] = sane[(int) (POINTS[i] * (sane.length - 1))];
        return out;
    }

    /** Nada di ujung ucapan dibanding nada tengahnya, dalam semiton. from dan to dalam bingkai 10 milidetik. */
    static double ending(double[] pitch, int from, int to, double middle) {
        while (to > from && pitch[to - 1] == 0) to--;
        double sum = 0;
        int n = 0;
        for (int t = Math.max(from, to - 20); t < to; t++) if (pitch[t] != 0 && Math.abs(pitch[t] - middle) <= 9) { sum += pitch[t] - middle; n++; }
        return n < 4 ? Double.NaN : sum / n;
    }

    /** Taksiran suku kata per detik dari puncak kerasnya suara, dicocokkan dengan 307 rekaman orang Indonesia. */
    static double rhythm(float[] a, int rate) {
        // Pita 300 sampai 2500 Hz, tempat bunyi vokal paling kuat.
        double lowKeep = Math.exp(-2 * Math.PI * 300 / rate), highKeep = Math.exp(-2 * Math.PI * 2500 / rate), slow = 0, slower = 0, soft = 0, softer = 0;
        int hop = rate / 100, n = a.length / hop;
        if (n < 20) return USUAL;
        double[] power = new double[n], level = new double[n];
        for (int i = 0; i < n * hop; i++) {
            slow = lowKeep * slow + (1 - lowKeep) * a[i];
            double x = a[i] - slow;
            slower = lowKeep * slower + (1 - lowKeep) * x;
            x -= slower;
            soft = highKeep * soft + (1 - highKeep) * x;
            softer = highKeep * softer + (1 - highKeep) * soft;
            power[i / hop] += softer * softer;
        }
        double top = -200;
        for (int t = 0; t < n; t++) {
            double sum = 0, norm = 0;
            for (int k = -3; k <= 3; k++) {
                double w = 0.5 + 0.5 * Math.cos(Math.PI * k / 4);
                norm += w;
                if (t + k >= 0 && t + k < n) sum += power[t + k] * w;
            }
            level[t] = 10 * Math.log10(sum / norm + 1e-9);
            top = Math.max(top, level[t]);
        }
        // Puncak dihitung bila lembah di kedua sisinya cukup dalam.
        int peaks = 0;
        double peak = -200, valley = level[0];
        for (int t = 0; t < n; t++) {
            if (peak == -200) {
                valley = Math.min(valley, level[t]);
                if (level[t] > valley + 2.5) peak = level[t];
            } else {
                peak = Math.max(peak, level[t]);
                if (level[t] < peak - 2.5) {
                    if (peak > top - 28) peaks++;
                    peak = -200;
                    valley = level[t];
                }
            }
        }
        return SLOPE * peaks / talking(a, rate) + BASE;
    }

    /** Catatan gaya bicara dari rekaman contoh. */
    static float[] style(float[] a, int rate) {
        double[] pitch = contour(a, rate), spread = spread(pitch);
        float[] out = new float[STYLE];
        out[0] = MARK;
        out[1] = (float) rhythm(a, rate);
        if (spread == null) return out;
        // Tiap ucapan di antara dua jeda punya nada akhir sendiri. Yang dicatat nilai tengahnya.
        java.util.List<Double> ends = new java.util.ArrayList<>();
        int from = -1, quiet = 0;
        for (int t = 0; t <= pitch.length; t++) {
            boolean voiced = t < pitch.length && pitch[t] != 0;
            if (voiced) { if (from < 0) from = t; quiet = 0; continue; }
            quiet++;
            if (from >= 0 && (quiet == 25 || t == pitch.length)) {
                double e = t - from > 60 ? ending(pitch, from, Math.min(t, pitch.length), spread[2]) : Double.NaN;
                if (!Double.isNaN(e)) ends.add(e);
                from = -1;
            }
        }
        java.util.Collections.sort(ends);
        out[2] = ends.isEmpty() ? -1 : (float) (double) ends.get(ends.size() / 2);
        for (int i = 0; i < 5; i++) out[3 + i] = (float) spread[i];
        return out;
    }

    static boolean isStyle(float[] s) { return s.length == STYLE && s[0] == MARK; }

    private static boolean hasTune(float[] style) { return style != null && style[5] != 0; }

    /** Nilai satu hasil mesin. Kemiripan tetap yang utama, lalu kedekatannya dengan gaya bicara orangnya. */
    static double score(double alike, float[] speech, int rate, String chunk, float[] style) {
        double s = alike - 0.25 * Math.max(0, Math.abs(Math.log(speed(speech, rate, chunk) / target(chunk, style))) - 0.15);
        if (!hasTune(style)) return s;
        double[] pitch = contour(speech, rate), mine = spread(pitch);
        if (mine == null) return s - 0.1;
        s -= 0.012 * Math.min(4, Math.abs(mine[2] - style[5])) + 0.01 * Math.min(6, Math.abs(mine[4] - mine[0] - style[7] + style[3]));
        double end = ending(pitch, 0, pitch.length, mine[2]);
        // Pertanyaan ya atau tidak lazimnya naik di ujung. Selain itu ikuti kebiasaan orangnya.
        double goal = chunk.endsWith(",") ? Math.max(style[2], 0.3) : style[2] + (chunk.contains("?") && !ASKING.matcher(chunk).find() ? 2 : 0);
        return Double.isNaN(end) ? s : s - 0.01 * Math.min(4, Math.abs(end - goal));
    }

    /** Nada tengah satu ucapan, atau nilai yang lazim bila tidak terbaca. */
    static double middle(float[] a, int rate) {
        double[] s = a.length < rate / 2 ? null : spread(contour(a, rate));
        return s == null ? 14 : s[2];
    }

    /** Lama tiap jeda di tengah rekaman, dalam detik. */
    static java.util.List<Double> gaps(float[] a, int rate) {
        int w = rate / 100, n = a.length / w;
        double[] level = new double[n];
        for (int i = 0; i < n; i++) for (int k = i * w; k < (i + 1) * w; k++) level[i] += a[k] * a[k];
        java.util.List<Double> all = new java.util.ArrayList<>();
        if (n < 20) return all;
        double[] sorted = level.clone();
        java.util.Arrays.sort(sorted);
        double loud = sorted[n * 19 / 20], quiet = Math.max(loud * 1.6e-3, Math.min(loud * 0.02, sorted[n / 20] * 3));
        for (int i = 0, run = 0; i < n; i++) {
            if (level[i] < quiet) { run++; continue; }
            if (run >= 14 && run <= 150 && i > run) all.add(run / 100.0);
            run = 0;
        }
        return all;
    }

    /** Jeda pendek dan jeda panjang yang biasa dipakai orangnya, dalam detik. Null bila jedanya terlalu sedikit untuk dinilai. */
    static float[] rests(float[] a, int rate) {
        java.util.List<Double> all = gaps(a, rate);
        if (all.size() < 3) return null;
        java.util.Collections.sort(all);
        return new float[]{(float) Math.max(0.16, Math.min(0.4, all.get((all.size() - 1) * 3 / 10))), (float) Math.max(0.4, Math.min(1, all.get((all.size() - 1) * 8 / 10)))};
    }

    static double speed(float[] speech, int rate, String chunk) { return syllables(chunk) / talking(speech, rate); }

    /** Pengali lama ucapan supaya lajunya mendekati sasaran, dibatasi agar suaranya tetap alami. */
    static double longer(float[] speech, int rate, String chunk, float[] style) {
        double now = speed(speech, rate, chunk), goal = target(chunk, style);
        // Suara lama belum punya catatan laju. Mesinnya rata-rata seperempat lebih cepat dari orangnya, jadi itu yang dikurangi.
        if (style == null) goal = (goal + now / 1.25) / 2;
        double f = Math.pow(now / goal, 0.6);
        return Math.abs(f - 1) < 0.04 ? 1 : Math.max(0.82, Math.min(1.4, f));
    }

    private VoicePace() { }
}
