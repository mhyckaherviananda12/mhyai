package app.mhyai;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Mengatur supaya suara tiruan tidak ngebut dan tidak datar. Laju sasarannya mengikuti isi kalimat, dan
 * dari beberapa hasil mesin dipilih yang nadanya paling hidup. Semuanya hitungan murni, tanpa bagian Android.
 */
final class VoicePace {
    /** Suku kata per detik saat orang ngobrol santai. Mesinnya sendiri rata-rata hampir 7 dan naik turun 4 sampai 9. */
    private static final double CALM = 5.4;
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

    /** Laju yang pas untuk satu potongan kalimat, dalam suku kata per detik. */
    static double target(String chunk) {
        double pace = CALM;
        boolean slow = SLOW.matcher(chunk).find();
        if (slow) pace *= 0.9;
        else if (chunk.contains("!") || FAST.matcher(chunk).find()) pace *= 1.1;
        if (chunk.contains("?")) pace *= 0.97;
        int n = syllables(chunk);
        if (n < 7) pace *= 0.92;
        else if (n > 22) pace *= 1.04;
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
    private static double[] contour(float[] in, int rate) {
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

    /** Nada tengah, atau nol bila bagian yang bernada terlalu sedikit. */
    private static double middle(double[] pitch) {
        double[] sorted = java.util.Arrays.stream(pitch).filter(x -> x != 0).sorted().toArray();
        return sorted.length < 10 ? 0 : sorted[sorted.length / 2];
    }

    /** Naik turunnya nada (simpangan baku) dan kenaikan nada di ujung kalimat, keduanya dalam semiton. */
    static double[] melody(float[] in, int rate) { return melody(contour(in, rate)); }

    private static double[] melody(double[] pitch) {
        double middle = middle(pitch), sum = 0, square = 0, end = 0;
        if (middle == 0) return new double[]{0, 0};
        int used = 0, tail = 0, last = pitch.length - 1;
        while (pitch[last] == 0) last--;
        for (int t = 0; t < pitch.length; t++) {
            double d = pitch[t] - middle;
            if (pitch[t] == 0 || Math.abs(d) > 9) continue;
            used++;
            sum += d;
            square += d * d;
            if (t > last - 20) { end += d; tail++; }
        }
        if (used < 10) return new double[]{0, 0};
        return new double[]{Math.sqrt(Math.max(0, square / used - sum / used * (sum / used))), tail == 0 ? 0 : end / tail};
    }

    /**
     * Perbesar naik turun nada bila ucapannya datar. Suaranya dibaca sedikit lebih cepat di nada tinggi dan
     * sedikit lebih lambat di nada rendah, jadi tidak ada sambungan yang bisa terdengar.
     */
    static float[] lively(float[] in, int rate) {
        double[] pitch = contour(in, rate);
        double spread = melody(pitch)[0], middle = middle(pitch), gain = Math.min(1.45, 2.8 / Math.max(spread, 0.1));
        if (spread < 0.3 || gain < 1.08) return in;
        int n = pitch.length;
        double[] bend = new double[n];
        // Loncatan sesaat biasanya salah baca, jadi tiap titik memakai nilai tengah dari lima tetangganya.
        for (int t = 0; t < n; t++) {
            double[] near = java.util.Arrays.stream(pitch, Math.max(0, t - 2), Math.min(n, t + 3)).filter(x -> x != 0 && Math.abs(x - middle) <= 9).sorted().toArray();
            bend[t] = pitch[t] == 0 || near.length < 2 ? Double.NaN : near[near.length / 2] - middle;
        }
        int seen = -1;
        for (int t = 0; t <= n; t++) {
            if (t < n && Double.isNaN(bend[t])) continue;
            for (int k = seen + 1; k < t; k++) {
                double left = seen < 0 ? bend[t < n ? t : 0] : bend[seen], right = t == n ? left : bend[t];
                bend[k] = left + (right - left) * (k - seen) / (t - seen);
            }
            seen = t;
        }
        double[] smooth = new double[n];
        double mean = 0;
        for (int t = 0; t < n; t++) {
            int from = Math.max(0, t - 4), to = Math.min(n, t + 5);
            for (int k = from; k < to; k++) smooth[t] += bend[k] / (to - from);
            smooth[t] = Math.max(-1.8, Math.min(1.8, smooth[t] * (gain - 1)));
            mean += smooth[t] / n;
        }
        float[] out = new float[in.length + in.length / 6];
        int size = 0;
        for (double at = 0; at < in.length && size < out.length; size++) {
            double x = Math.max(0, Math.min(n - 1.001, at / rate * 100 - 2));
            int t = (int) x;
            double shift = smooth[t] + (smooth[t + 1] - smooth[t]) * (x - t) - mean;
            int mid = (int) at;
            double sum = 0, norm = 0;
            for (int k = mid - 11; k <= mid + 12; k++) {
                double d = at - k, y = Math.PI * d * 0.97, g = (Math.abs(y) < 1e-9 ? 1 : Math.sin(y) / y) * (0.5 + 0.5 * Math.cos(Math.PI * d / 12.5));
                norm += g;
                if (k >= 0 && k < in.length) sum += in[k] * g;
            }
            out[size] = (float) (sum / norm);
            at += Math.pow(2, shift / 12);
        }
        return java.util.Arrays.copyOf(out, size);
    }

    /** Nilai satu hasil mesin. Kemiripan tetap yang utama, lalu nada yang hidup dan laju yang mendekati sasaran. */
    static double score(double alike, float[] speech, int rate, String chunk) {
        double[] tune = melody(speech, rate);
        double s = alike + 0.03 * Math.min(4, tune[0]);
        s -= 0.35 * Math.max(0, Math.abs(Math.log(speed(speech, rate, chunk) / target(chunk))) - 0.1);
        // Pertanyaan ya atau tidak lazimnya naik di ujung, sedangkan kalimat biasa turun.
        if (chunk.contains("?") && !ASKING.matcher(chunk).find()) s += 0.02 * Math.max(-3, Math.min(4, tune[1]));
        else if (!chunk.contains("?") && !chunk.endsWith(",")) s -= 0.015 * Math.max(-2, Math.min(4, tune[1]));
        return s;
    }

    static double speed(float[] speech, int rate, String chunk) { return syllables(chunk) / talking(speech, rate); }

    /** Pengali lama ucapan supaya lajunya mendekati sasaran, dibatasi agar suaranya tetap alami. */
    static double longer(float[] speech, int rate, String chunk) {
        double f = Math.pow(speed(speech, rate, chunk) / target(chunk), 0.85);
        return Math.abs(f - 1) < 0.04 ? 1 : Math.max(0.85, Math.min(1.35, f));
    }

    private VoicePace() { }
}
