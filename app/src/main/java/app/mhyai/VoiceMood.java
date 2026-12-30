package app.mhyai;

import java.util.Arrays;
import java.util.Locale;

/**
 * Emosi untuk satu bagian ucapan. Dasarnya potongan rekaman orangnya sendiri yang emosinya paling dekat, lalu nada,
 * rentang nada, keras, dan terangnya digeser secukupnya dari kebiasaan bicaranya. Bentuk mulutnya tidak ikut bergeser,
 * jadi warna suaranya tetap. Kalimat biasa tidak diubah nadanya sama sekali.
 */
final class VoiceMood {
    /** Geseran nada (semiton), pengali rentang nada, geseran keras dan terang (desibel), lalu pengali laju. */
    final double pitch, range, loud, bright, pace;
    /** Keberanian mesin memilih nada. */
    final float heat;
    /** Nama rekaman contoh yang dicari, dari yang paling cocok. */
    final String[] samples;

    private VoiceMood(double pitch, double range, double loud, double bright, double pace, float heat, String... samples) {
        this.pitch = pitch; this.range = range; this.loud = loud; this.bright = bright; this.pace = pace; this.heat = heat; this.samples = samples;
    }

    static final VoiceMood PLAIN = new VoiceMood(0, 1, 0, 0, 1, 0.3f);
    private static final VoiceMood
            ANGRY = new VoiceMood(2.2, 1.35, 4.5, 4, 1.07, 0.5f, "marah", "kuat"),
            HAPPY = new VoiceMood(1.9, 1.4, 2, 2, 1.06, 0.5f, "senang", "kuat"),
            SHOCKED = new VoiceMood(2.8, 1.5, 3, 2, 1, 0.5f, "kaget", "senang", "kuat"),
            SAD = new VoiceMood(-1.2, 0.72, -4, -3, 0.86, 0.3f, "sedih", "lembut", "pelan"),
            SOFT = new VoiceMood(-0.6, 0.85, -5, -3.5, 0.9, 0.3f, "lembut", "pelan");

    static VoiceMood of(String name) {
        switch (name.toLowerCase(Locale.ROOT)) {
            case "marah": return ANGRY;
            case "senang": return HAPPY;
            case "kaget": return SHOCKED;
            case "sedih": return SAD;
            case "lembut": return SOFT;
            default: return PLAIN;
        }
    }

    /** Catatan gaya orangnya setelah dibawa ke emosi ini, dipakai untuk memilih hasil yang paling pas. */
    float[] shift(float[] style) {
        if (style == null || this == PLAIN) return style;
        float[] s = style.clone();
        s[1] *= (float) pace;
        if (s[5] == 0) return s;
        float middle = s[5];
        for (int i = 3; i < 8; i++) s[i] = (float) (middle + pitch + (s[i] - middle) * range);
        return s;
    }

    /** Bawa satu ucapan ke emosi ini. style adalah gaya biasa orangnya, atau null bila belum tercatat. */
    float[] apply(float[] a, int rate, float[] style) {
        if (this == PLAIN) return a;
        double[] tune = VoicePace.contour(a, rate), mine = VoicePace.spread(tune);
        float[] out = a;
        if (mine != null) {
            double move = pitch, wide = range;
            if (style != null && style[5] != 0) {
                // Hasil dari contoh yang memang marah sudah tinggi, jadi yang ditambah hanya kekurangannya.
                move = style[5] + pitch - mine[2];
                wide = (style[7] - style[3]) * range / Math.max(1, mine[4] - mine[0]);
            }
            // Rekaman yang memang emosional boleh lebih jauh dari sasaran, jangan ditarik balik.
            if (pitch > 0) { move = Math.max(0, move); wide = Math.max(1, wide); }
            else { move = Math.min(0, move); wide = Math.min(1, wide); }
            move = Math.max(-2, Math.min(3, move));
            wide = Math.max(0.7, Math.min(1.5, wide));
            if (Math.abs(move) > 0.2 || Math.abs(wide - 1) > 0.05) out = bend(a, rate, tune, mine[2], move, wide);
        }
        return tilt(out, rate, bright);
    }

    /** Naikkan atau turunkan bagian terang suara, di atas sekitar 1500 Hz. */
    private static float[] tilt(float[] a, int rate, double db) {
        double gain = Math.pow(10, db / 20) - 1, keep = Math.exp(-2 * Math.PI * 1500 / rate), low = 0;
        float[] out = new float[a.length];
        for (int i = 0; i < a.length; i++) {
            low = keep * low + (1 - keep) * a[i];
            out[i] = (float) (a[i] + gain * (a[i] - low));
        }
        return out;
    }

    /** Rapikan bacaan nada, yaitu lompatan oktaf dibuang dan lubang pendek ditutup. */
    private static double[] smooth(double[] tune, double middle) {
        double[] p = tune.clone();
        for (int i = 0; i < p.length; i++) if (p[i] != 0 && Math.abs(p[i] - middle) > 10) p[i] = 0;
        for (int i = 1; i < p.length; i++) {
            if (p[i] != 0 || p[i - 1] == 0) continue;
            int k = i;
            while (k < p.length && p[k] == 0) k++;
            if (k < p.length && k - i <= 3) for (int j = i; j < k; j++) p[j] = p[i - 1] + (p[k] - p[i - 1]) * (j - i + 1) / (k - i + 1);
            i = k;
        }
        for (int i = 0; i < p.length; ) {
            if (p[i] == 0) { i++; continue; }
            int k = i;
            while (k < p.length && p[k] != 0) k++;
            if (k - i < 4) Arrays.fill(p, i, k, 0);
            i = k;
        }
        double[] out = p.clone();
        for (int i = 1; i + 1 < p.length; i++) {
            if (p[i - 1] == 0 || p[i] == 0 || p[i + 1] == 0) continue;
            out[i] = Math.max(Math.min(p[i - 1], p[i]), Math.min(Math.max(p[i - 1], p[i]), p[i + 1]));
        }
        return out;
    }

    /**
     * Geser nada dengan TD-PSOLA. Tiap getaran pita suara dipotong utuh lalu dirapatkan atau direnggangkan,
     * jadi panjang ucapan dan bentuk mulutnya tetap.
     */
    static float[] bend(float[] a, int rate, double[] raw, double middle, double move, double wide) {
        double[] tune = smooth(raw, middle);
        int plain = rate / 200, n = 0, cap = a.length / (rate / 500) + 8;
        int[] at = new int[cap], size = new int[cap];
        double[] pitch = new double[cap];
        for (int pos = plain; pos < a.length && n < cap; ) {
            double p = read(tune, pos, rate);
            if (p == 0) { at[n] = pos; size[n] = plain; pitch[n++] = 0; pos += plain; continue; }
            int period = (int) Math.round(rate / (55 * Math.pow(2, p / 12))), best = pos;
            if (n > 0 && pitch[n - 1] != 0) {
                // Titik berikutnya sekitar satu getaran sesudahnya, di tempat yang bentuknya paling serupa.
                int from = at[n - 1], half = period / 2;
                double most = -9;
                for (int c = from + period * 4 / 5; c <= from + period * 6 / 5; c++) {
                    if (c + half >= a.length || from < half) continue;
                    double dot = 0, own = 1e-9;
                    for (int i = -half; i < half; i += 2) { dot += a[from + i] * a[c + i]; own += a[c + i] * a[c + i]; }
                    double fit = dot / Math.sqrt(own);
                    if (fit > most) { most = fit; best = c; }
                }
                if (best <= from) best = from + period;
            } else {
                for (int i = pos; i < Math.min(a.length, pos + period); i++) if (Math.abs(a[i]) > Math.abs(a[best])) best = i;
            }
            if (best >= a.length) break;
            at[n] = best; size[n] = period; pitch[n++] = p;
            pos = best + period;
            if (read(tune, Math.min(pos, a.length - 1), rate) != 0) pos = best + 1; // masih bersuara, titiknya dicari dari sini
        }
        if (n < 3) return a;
        float[] out = new float[a.length], weight = new float[a.length];
        int k = 0;
        for (double t = at[0]; t < a.length; ) {
            while (k + 1 < n && Math.abs(at[k + 1] - t) <= Math.abs(at[k] - t)) k++;
            int w = size[k], to = (int) Math.round(t), source = pitch[k] == 0 ? to : at[k]; // konsonan disalin persis di tempatnya
            for (int i = -w; i < w; i++) {
                int from = source + i, put = to + i;
                if (from < 0 || from >= a.length || put < 0 || put >= a.length) continue;
                double g = 0.5 + 0.5 * Math.cos(Math.PI * i / w);
                out[put] += (float) (a[from] * g);
                weight[put] += (float) g;
            }
            double by = pitch[k] == 0 ? 0 : Math.max(-5, Math.min(7, move + (wide - 1) * (pitch[k] - middle)));
            t += w / Math.pow(2, by / 12);
        }
        for (int i = 0; i < out.length; i++) out[i] = i < at[0] ? a[i] : out[i] / Math.max(0.35f, weight[i]);
        return out;
    }

    private static double read(double[] tune, int sample, int rate) {
        int t = (int) Math.round((sample / (double) rate - 0.02) * 100);
        return t < 0 || t >= tune.length ? 0 : tune[t];
    }

    /** Keras suara di bagian yang berbunyi saja. */
    static double level(float[] a, int rate) {
        int w = rate / 50, n = a.length / w, busy = 0;
        double top = 0, sum = 0;
        double[] e = new double[n];
        for (int i = 0; i < n; i++) {
            for (int k = i * w; k < (i + 1) * w; k++) e[i] += a[k] * a[k];
            top = Math.max(top, e[i]);
        }
        for (double x : e) if (x > top * 0.003) { sum += x / w; busy++; }
        return busy == 0 ? 0 : Math.sqrt(sum / busy);
    }

    static float[] scale(float[] a, int rate, double want) {
        double now = level(a, rate);
        float[] out = a.clone();
        if (now > 1e-5) for (int i = 0; i < out.length; i++) out[i] *= (float) Math.min(12, want / now);
        return out;
    }

    /** Panjang potongan emosi dari rekaman contoh, dalam detik. */
    static final int PIECE = 6;

    /**
     * Cari bagian paling bertenaga dan paling pelan di rekaman contoh, dinilai dari tinggi nada dan kerasnya.
     * Bernilai -1 bila cara bicaranya datar, karena potongannya tidak akan berbeda dari suara biasanya.
     */
    static int[] peaks(float[] a, int rate) {
        int[] out = {-1, -1};
        int n = a.length / rate - PIECE + 1;
        if (n < 6) return out;
        double[] tune = VoicePace.contour(a, rate), all = VoicePace.spread(tune);
        if (all == null) return out;
        double usual = level(a, rate), high = 0.9, low = -0.9;
        for (int s = 0; s < n; s++) {
            double[] here = VoicePace.spread(Arrays.copyOfRange(tune, Math.min(tune.length, s * 100), Math.min(tune.length, (s + PIECE) * 100)));
            if (here == null) continue;
            double loud = 20 * Math.log10(level(Arrays.copyOfRange(a, s * rate, (s + PIECE) * rate), rate) / usual + 1e-9);
            double force = (here[2] - all[2]) / 2 + loud / 4;
            if (force > high) { high = force; out[0] = s * rate; }
            if (force < low) { low = force; out[1] = s * rate; }
        }
        // Mulai dari jeda terdekat, supaya tidak ada kata yang terpotong di depan.
        int w = rate / 50;
        for (int i = 0; i < 2; i++) {
            if (out[i] < 0) continue;
            double least = Double.MAX_VALUE;
            int from = Math.max(0, out[i] - rate / 2), best = out[i];
            for (int at = from; at + 5 * w < Math.min(a.length, out[i] + rate / 2); at += w) {
                double e = 0;
                for (int k = at; k < at + 5 * w; k++) e += a[k] * a[k];
                if (e < least) { least = e; best = at + 2 * w; }
            }
            out[i] = best;
        }
        return out;
    }

    /** Puncak yang terlalu tinggi dilengkungkan, supaya teriakan tidak pecah. */
    static void soften(float[] a) {
        for (int i = 0; i < a.length; i++) {
            float x = Math.abs(a[i]);
            if (x > 0.6f) a[i] = Math.signum(a[i]) * (float) (0.6 + 0.38 * Math.tanh((x - 0.6) / 0.38));
        }
    }
}
