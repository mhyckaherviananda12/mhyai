package app.mhyai;

import java.util.Arrays;
import java.util.Locale;

/**
 * Emosi untuk satu bagian ucapan. Suara biasa orangnya tetap jadi dasar, lalu nada, rentang nada,
 * keras, dan terangnya digeser sedikit dari kebiasaan bicaranya. Bentuk mulutnya tidak ikut bergeser,
 * dan geserannya dikurangi sendiri bila suaranya mulai tidak mirip. Kalimat biasa tidak diubah nadanya sama sekali.
 */
final class VoiceMood {
    /** Geseran nada (semiton), pengali rentang nada, geseran keras dan terang (desibel), lalu pengali laju dan jeda. */
    final double pitch, range, loud, bright, pace, rest;
    /** Rekaman emosi yang bisa ditambahkan pemiliknya, dari yang paling cocok. */
    final String[] samples;

    private VoiceMood(double pitch, double range, double loud, double bright, double pace, double rest, String... samples) {
        this.pitch = pitch; this.range = range; this.loud = loud; this.bright = bright; this.pace = pace; this.rest = rest; this.samples = samples;
    }

    static final VoiceMood PLAIN = new VoiceMood(0, 1, 0, 0, 1, 1);
    private static final VoiceMood
            ANGRY = new VoiceMood(1.6, 1.25, 3.5, 2, 1.05, 0.85, "marah"),
            HAPPY = new VoiceMood(1.4, 1.25, 1.5, 1, 1.04, 0.92, "senang"),
            SHOCKED = new VoiceMood(2, 1.3, 2, 1, 1, 1, "senang"),
            SAD = new VoiceMood(-0.9, 0.8, -3, -1.5, 0.9, 1.3, "sedih", "lembut"),
            SOFT = new VoiceMood(-0.5, 0.88, -3.5, -1.5, 0.93, 1.15, "lembut");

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

    /**
     * Bawa satu ucapan ke emosi ini. style adalah gaya biasa orangnya, atau null bila belum tercatat.
     * part mengatur seberapa banyak, dari 0 sampai 1.
     */
    float[] apply(float[] a, int rate, float[] style, double part) {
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
            move = Math.max(-1.5, Math.min(2.2, move)) * part;
            wide = 1 + (Math.max(0.75, Math.min(1.35, wide)) - 1) * part;
            if (Math.abs(move) > 0.2 || Math.abs(wide - 1) > 0.05) out = bend(a, rate, smooth(tune, mine[2]), mine[2], move, wide, null);
        }
        return tilt(out, rate, bright * part);
    }

    /**
     * Mesinnya selalu mengakhiri frasa dengan nada turun seperti kalimat yang tamat. Di frasa yang masih berlanjut,
     * nada 0,3 detik terakhirnya ditahan sedikit supaya terdengar ada sambungannya.
     */
    static float[] hold(float[] a, int rate) {
        double[] tune = VoicePace.contour(a, rate), mine = VoicePace.spread(tune);
        if (mine == null) return a;
        tune = smooth(tune, mine[2]);
        int to = tune.length;
        while (to > 0 && tune[to - 1] == 0) to--;
        double need = Math.min(1.5, 0.3 - VoicePace.ending(tune, 0, to, mine[2]));
        if (!(need > 0.3)) return a;
        int from = Math.max(0, to - 30);
        double[] extra = new double[tune.length];
        for (int t = from; t < tune.length; t++) extra[t] = need * (0.5 - 0.5 * Math.cos(Math.PI * Math.min(1, (t - from) / 18.0)));
        float[] out = bend(a, rate, tune, mine[2], 0, 1, extra);
        // Bagian depannya tetap bunyi aslinya.
        int start = (int) ((from / 100.0 + 0.02) * rate), mix = rate / 100;
        if (start + mix >= a.length) return a;
        System.arraycopy(a, 0, out, 0, start);
        for (int i = 0; i < mix; i++) out[start + i] = a[start + i] + (out[start + i] - a[start + i]) * i / mix;
        return out;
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
     * jadi panjang ucapan dan bentuk mulutnya tetap. extra berisi geseran tambahan tiap 10 milidetik, boleh null.
     */
    static float[] bend(float[] a, int rate, double[] tune, double middle, double move, double wide, double[] extra) {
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
            double by = pitch[k] == 0 ? 0 : Math.max(-5, Math.min(7, move + (wide - 1) * (pitch[k] - middle) + (extra == null ? 0 : read(extra, at[k], rate))));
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

    /** Puncak yang terlalu tinggi dilengkungkan, supaya teriakan tidak pecah. */
    static void soften(float[] a) {
        for (int i = 0; i < a.length; i++) {
            float x = Math.abs(a[i]);
            if (x > 0.6f) a[i] = Math.signum(a[i]) * (float) (0.6 + 0.38 * Math.tanh((x - 0.6) / 0.38));
        }
    }
}
