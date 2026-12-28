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

    /** Cari ucapan di hasil mesin. Kata tambahan sesudah perkiraan akhir (end, dalam sampel) dibuang. */
    static VoicePart find(float[] a, int rate, int end) {
        int w = rate / 50, n = a.length / w, from = 0, to = n, stop = n;
        double top = 0;
        double[] level = new double[n];
        for (int i = 0; i < n; i++) {
            for (int k = i * w; k < (i + 1) * w; k++) level[i] += a[k] * a[k];
            top = Math.max(top, level[i]);
        }
        if (top < 1e-6 * w) return new VoicePart(a, 0, 0, 0, 0);
        double quiet = top * 4e-4;
        while (level[from] < quiet) from++;
        for (int i = Math.max(from, end / w), run = 0; i < n; i++) {
            run = level[i] < quiet ? run + 1 : 0;
            if (run == 5) {
                to = i - 4;
                for (stop = i + 1; stop < n && level[stop] < quiet; ) stop++;
                if (stop < n) stop--; // jangan ikutkan awal kata tambahan
                break;
            }
        }
        while (to > from + 1 && level[to - 1] < quiet) to--;
        return new VoicePart(a, Math.max(0, from - 5) * w, from * w, to * w, stop * w);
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
            int tail = Math.min(p.stop - p.to, Math.max(want - lead + mix, 4 * mix));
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
