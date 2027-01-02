package app.mhyai;

import java.util.Arrays;
import java.util.List;

/**
 * Satu kalimat hasil mesin suara beserta sunyi alaminya. Kalimat disambung lewat desis latar suara itu
 * sendiri, jadi saat jeda terdengar orang berhenti bicara, bukan rekaman yang dipotong.
 */
final class VoicePart {
    private final float[] a;
    private final int from, to, start, stop;
    /** Lama ucapannya saja, dalam sampel. */
    final int spoken;

    /** Batas start sampai stop adalah bagian yang dipakai, from sampai to adalah ucapannya. */
    private VoicePart(float[] a, int start, int from, int to, int stop) {
        this.a = a;
        this.start = start;
        this.from = from;
        this.to = to;
        this.stop = stop;
        spoken = to - from;
    }

    /**
     * Cari ucapan di hasil mesin. Kata tambahan sesudah perkiraan akhir (end, dalam sampel) dibuang. Frasa pendek tidak
     * punya jeda di tengahnya, jadi bila least diisi (dalam detik), sunyi pertama sesudah itu sudah dianggap akhirnya.
     */
    static VoicePart find(float[] a, int rate, int end, double least) {
        int w = rate / 50, n = a.length / w, from = 0, to = n, stop = n;
        double top = 0;
        double[] level = new double[n];
        for (int i = 0; i < n; i++) {
            for (int k = i * w; k < (i + 1) * w; k++) level[i] += a[k] * a[k];
            top = Math.max(top, level[i]);
        }
        if (top < 1e-6 * w) return new VoicePart(a, 0, 0, 0, 0);
        // Rekaman contoh yang berdesis membuat hasilnya ikut berdesis. Desis itu bukan ucapan.
        double[] sorted = level.clone();
        Arrays.sort(sorted);
        double quiet = Math.max(top * 4e-4, Math.min(top * 0.01, sorted[n / 10] * 3));
        while (level[from] < quiet) from++;
        // Decak atau tarikan napas pendek sebelum kata pertama bukan bagian dari ucapannya.
        for (int i = from; i < Math.min(n, from + 8); i++) {
            if (level[i] >= quiet) continue;
            int next = i;
            while (next < n && level[next] < quiet) next++;
            if (next - i >= 5 && next < n && next * w < end) { from = next; i = next - 1; } else i = next - 1;
        }
        int sure = end / w;
        for (int i = Math.max(from, least > 0 ? Math.min(sure, from + (int) (least * 50)) : sure), run = 0; i < n; i++) {
            run = level[i] < quiet ? run + 1 : 0;
            int need = i < sure ? 8 : 5;
            if (run >= need) {
                to = i - run + 1;
                for (stop = i + 1; stop < n && level[stop] < quiet; ) stop++;
                if (stop < n) stop--; // jangan ikutkan awal kata tambahan
                break;
            }
        }
        while (to > from + 1 && level[to - 1] < quiet) to--;
        // Begitu juga bunyi pendek yang terpisah jauh sesudah kata terakhir.
        int tick = to, gap;
        while (tick > from && level[tick - 1] >= quiet) tick--;
        for (gap = tick; gap > from && level[gap - 1] < quiet; ) gap--;
        if (to - tick <= 5 && tick - gap >= 8 && gap - from >= 10) { to = gap; stop = tick; }
        // Desah pelan di ekor kata sudah termasuk jeda, cukup disisakan 0,1 detik.
        int strong = to;
        while (strong > from + 1 && level[strong - 1] < top * 2.5e-3) strong--;
        to = Math.min(to, strong + 5);
        return new VoicePart(a, Math.max(0, from - 5) * w, from * w, to * w, stop * w);
    }

    /** Seluruh hasil mesin yang tahu sendiri kapan kalimatnya selesai. Ujungnya diberi desis pelan supaya jedanya tidak terasa terpotong. */
    static VoicePart whole(float[] a, int rate) {
        int w = rate / 50, tail = rate * 3 / 10;
        double least = Double.MAX_VALUE;
        for (int at = 0; at + w <= a.length; at += w) {
            double e = 0;
            for (int k = at; k < at + w; k++) e += a[k] * a[k];
            least = Math.min(least, e / w);
        }
        float[] b = Arrays.copyOf(a, a.length + tail);
        java.util.Random random = new java.util.Random(7);
        double hiss = Math.min(1e-3, Math.sqrt(least == Double.MAX_VALUE ? 0 : least));
        for (int i = a.length; i < b.length; i++) b[i] = (float) (random.nextGaussian() * hiss);
        int mix = Math.min(a.length, rate / 100);
        for (int i = 0; i < mix; i++) b[a.length - mix + i] *= (float) (mix - i) / mix;
        return find(b, rate, a.length - w, 0);
    }

    /** Sunyi di tengah ucapan, masing-masing berisi awal dan lamanya dalam perseratus detik. Yang sangat pendek dilewati, karena itu hanya huruf seperti t dan k. */
    private List<int[]> gaps(int rate) { return gaps(rate, 1e-3, 11); }

    private List<int[]> gaps(int rate, double quiet, int least) {
        int w = rate / 100, n = (to - from) / w;
        double top = 0;
        double[] level = new double[n];
        for (int i = 0; i < n; i++) {
            for (int k = from + i * w; k < from + (i + 1) * w; k++) level[i] += a[k] * a[k];
            top = Math.max(top, level[i]);
        }
        List<int[]> out = new java.util.ArrayList<>();
        for (int i = 0, run = 0; i < n; i++) {
            if (level[i] < top * quiet) { run++; continue; }
            if (run >= least && i > run) out.add(new int[]{i - run, run});
            run = 0;
        }
        return out;
    }

    /** Sunyi yang paling pas untuk tanda baca di perkiraan letak where (0 sampai 1), sesudah perseratus detik ke-after. */
    private static int[] near(List<int[]> gaps, double where, int after, int length) {
        int[] best = null;
        double most = -0.3;
        for (int[] g : gaps) {
            double away = Math.abs(g[0] + g[1] / 2.0 - where * length) / 100, fit = Math.min(0.5, g[1] / 100.0) - 0.4 * away;
            if (g[0] > after && away < 1.2 && fit > most) { most = fit; best = g; }
        }
        return best;
    }

    /**
     * Bagian sebelum sunyi yang letaknya kira-kira di where. sure[0] menjadi false bila di situ tidak ada sunyi yang jelas,
     * lalu dipotong di tempat yang paling pelan.
     */
    VoicePart before(int rate, double where, boolean[] sure) {
        int w = rate / 100, n = (to - from) / w;
        int[] g = near(gaps(rate), where, 0, n);
        if (g == null) g = near(gaps(rate, 4e-3, 7), where, 0, n);
        sure[0] = g != null;
        if (g == null) {
            double least = Double.MAX_VALUE;
            g = new int[]{Math.max(1, n / 4), 5};
            for (int i = Math.max(5, (int) (where * n) - 40); i < Math.min(n - 6, where * n + 40); i++) {
                double e = 1e-9 * Math.abs(i - where * n);
                for (int k = from + i * w; k < from + (i + 5) * w; k++) e += a[k] * a[k];
                if (e < least) { least = e; g[0] = i; }
            }
        }
        int end = from + (g[0] + 1) * w, stop = from + (g[0] + g[1]) * w;
        // Yang sesudahnya diganti sunyi yang sama, supaya awal kata berikutnya tidak ikut terdengar.
        float[] b = Arrays.copyOf(a, stop + rate * 3 / 10);
        int from = end + w, size = Math.max(w, stop - w - from);
        for (int i = stop - w; i < b.length; i++) b[i] = a[from + (i - from) % size];
        return new VoicePart(b, start, this.from, end, b.length - w);
    }

    /**
     * Panjangkan jeda di tengah ucapan. Tiap tanda baca di where (0 sampai 1) dicarikan sunyi terdekatnya, lalu yang
     * kurang dari want detik ditambah dengan sunyinya sendiri.
     */
    VoicePart breathe(int rate, double[] where, double[] want) {
        int w = rate / 100, moved = 0, last = 0;
        List<int[]> gaps = gaps(rate);
        VoicePart p = this;
        for (int j = 0; j < where.length; j++) {
            int[] g = near(gaps, where[j], last, (to - from) / w);
            if (g == null) continue;
            last = g[0];
            int add = (int) (want[j] * rate) - g[1] * w;
            if (add < w) continue;
            // Bagian tengah sunyinya diputar bolak-balik, jadi tidak ada sambungan yang berbunyi.
            int s = from + moved + (g[0] + 3) * w, size = (g[1] - 6) * w, at = s + size / 2;
            float[] b = new float[p.a.length + add];
            System.arraycopy(p.a, 0, b, 0, at);
            for (int i = 0; i < add; i++) {
                int k = i % (2 * size);
                b[at + i] = p.a[k < size / 2 ? at - 1 - k : k < size * 3 / 2 ? s + k - size / 2 : s + size - 1 - (k - size * 3 / 2)];
            }
            System.arraycopy(p.a, at, b, at + add, p.a.length - at);
            p = new VoicePart(b, p.start, p.from, p.to + add, p.stop + add);
            moved += add;
        }
        return p;
    }

    /**
     * Panjangkan bunyi terakhir selama extra detik, untuk ucapan seperti "imammm" yang tidak bisa ditulis
     * ke mesin suaranya. Akhiran sengau seperti m dan n (hum) lebih pelan, jadi batas kerasnya lebih rendah. Bagian tengah suku kata terakhir diulur dengan WSOLA, jadi nadanya tetap.
     */
    VoicePart stretch(int rate, double extra, boolean hum) {
        int w = rate / 100, n = (to - from) / w;
        double top = 0;
        double[] level = new double[n];
        for (int i = 0; i < n; i++) {
            for (int k = from + i * w; k < from + (i + 1) * w; k++) level[i] += a[k] * a[k];
            top = Math.max(top, level[i]);
        }
        // Bunyi pendek di ujung, seperti letupan huruf k atau t, dilewati sampai ketemu bunyi yang bisa diulur.
        int end = n, begin = n;
        while (end - begin < 8) {
            end = begin - 1;
            while (end > 0 && level[end] < top * (hum ? 0.008 : 0.05)) end--;
            if (end < 8 || n - end > 80) return this;
            begin = end;
            while (begin > 0 && level[begin - 1] >= top * (hum ? 0.005 : 0.03) && end - begin < 20) begin--;
        }
        // Sisakan pinggirnya, supaya awal dan akhir bunyinya tetap alami.
        int s = from + (begin + (end - begin) * (hum ? 50 : 35) / 100) * w, e = from + (end - 2) * w;
        return warp(s, e, rate, (int) (extra * rate));
    }

    /** Ubah lama seluruh ucapan sebanyak times kali. Nadanya tetap, dan sunyi di pinggirnya tidak ikut berubah. */
    VoicePart pace(int rate, double times) {
        int e = Math.min(to, a.length - rate / 20);
        return times == 1 || e - from < rate / 5 ? this : warp(from, e, rate, (int) ((times - 1) * (e - from)));
    }

    /** Ulur atau ringkas bagian s sampai e sebanyak extra sampel dengan WSOLA. */
    private VoicePart warp(int s, int e, int rate, int extra) {
        int frame = rate * 3 / 100 / 2 * 2, hop = frame / 2, reach = rate / 125, add = extra / hop * hop;
        int length = e - s, steps = (length + add) / hop;
        if (length < frame || steps < 2 || e + frame + 2 * reach > a.length) return this;
        float[] out = new float[(steps + 2) * hop];
        int last = s;
        for (int k = 0; k <= steps; k++) {
            int ideal = s + (int) ((long) length * k / steps), best = ideal;
            if (k > 0) {
                double most = -Double.MAX_VALUE;
                for (int c = ideal - reach; c <= ideal + reach; c++) {
                    if (c < 0 || c + frame > a.length) continue;
                    double dot = 0, own = 1e-9;
                    for (int i = 0; i < hop; i += 2) { dot += a[c + i] * a[last + hop + i]; own += a[c + i] * a[c + i]; }
                    double fit = dot / Math.sqrt(own);
                    if (fit > most) { most = fit; best = c; }
                }
            }
            for (int i = 0; i < frame; i++) {
                double g = i < hop ? (k == 0 ? 1 : 0.5 - 0.5 * Math.cos(Math.PI * i / hop)) : (0.5 + 0.5 * Math.cos(Math.PI * (i - hop) / hop));
                out[k * hop + i] += (float) (a[best + i] * g);
            }
            last = best;
        }
        // Paruh pertama bingkai terakhir sudah utuh, sesudahnya rekaman asli berlanjut dari titik yang sama.
        int joined = (steps + 1) * hop, resume = last + hop;
        float[] all = new float[s + joined + a.length - resume];
        System.arraycopy(a, 0, all, 0, s);
        System.arraycopy(out, 0, all, s, joined);
        System.arraycopy(a, resume, all, s + joined, a.length - resume);
        int moved = all.length - a.length;
        return new VoicePart(all, start, from, to + moved, stop + moved);
    }

    float[] sound() { return a; }

    /** Ucapan yang sama dengan bunyi yang sudah diolah, panjangnya harus tetap. */
    VoicePart with(float[] b) { return new VoicePart(b, start, from, to, stop); }

    /** Samakan keras ucapannya. */
    VoicePart level(int rate, double want) {
        double now = VoiceMood.level(speech(), rate);
        if (now < 1e-5) return this;
        float[] b = a.clone();
        float gain = (float) Math.min(8, want / now);
        for (int i = 0; i < b.length; i++) b[i] *= gain;
        return with(b);
    }

    float[] speech() { return Arrays.copyOfRange(a, from, to); }

    /** Desis latar, diambil dari 0,2 detik paling tenang di semua kalimat. */
    private static float[] room(List<VoicePart> parts, int rate) {
        int w = rate / 50;
        float[] best = new float[0];
        double least = Double.MAX_VALUE;
        for (int size = 10; size >= 4 && best.length == 0; size -= 3) {
            for (VoicePart p : parts) for (int at = p.to + 2 * w; at + size * w <= p.stop; at += w) {
                double e = 0;
                for (int k = at; k < at + size * w; k++) e += p.a[k] * p.a[k];
                if (e < least) { least = e; best = Arrays.copyOfRange(p.a, at, at + size * w); }
            }
        }
        return best;
    }

    /** Sambung dengan jeda sepanjang pause[i] detik sesudah kalimat ke-i. */
    static float[] join(List<VoicePart> parts, double[] pause, int rate) {
        float[] room = room(parts, rate);
        int mix = rate * 3 / 100, total = rate;
        for (int i = 0; i < parts.size(); i++) total += parts.get(i).stop - parts.get(i).start + (int) ((pause[i] + 0.3) * rate);
        float[] out = new float[total];
        int at = 0;
        for (int i = 0; i < parts.size(); i++) {
            VoicePart p = parts.get(i);
            boolean last = i + 1 == parts.size();
            int want = (int) (pause[i] * rate), lead = last ? 0 : parts.get(i + 1).from - parts.get(i + 1).start;
            int tail = Math.min(p.stop - p.to, Math.max(want - lead + mix, 2 * mix));
            at = add(out, at, p.a, p.start, p.to + tail, mix);
            for (int need = want - lead - tail + mix; need > 0 && room.length > 2 * mix; ) {
                int before = at;
                at = add(out, at, room, 0, Math.min(room.length, need + mix), mix);
                need -= at - before;
            }
        }
        out = Arrays.copyOf(out, at);
        int rise = Math.min(at, rate / 50), fade = Math.min(at, rate / 5);
        for (int i = 0; i < rise; i++) out[i] *= (float) i / rise;
        for (int i = 0; i < fade; i++) out[at - fade + i] *= (float) (0.5 + 0.5 * Math.cos(Math.PI * i / fade));
        return out;
    }

    /** Tambahkan potongan dengan peleburan sepanjang mix, dan kembalikan ujung barunya. */
    private static int add(float[] out, int at, float[] src, int from, int to, int mix) {
        int over = Math.min(mix, Math.min(at, to - from)), base = at - over;
        for (int i = 0; i < to - from; i++) {
            if (i < over) {
                double x = Math.PI / 2 * (i + 0.5) / over;
                out[base + i] = (float) (out[base + i] * Math.cos(x) + src[from + i] * Math.sin(x));
            } else out[base + i] = src[from + i];
        }
        return base + to - from;
    }
}
