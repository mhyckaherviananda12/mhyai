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
