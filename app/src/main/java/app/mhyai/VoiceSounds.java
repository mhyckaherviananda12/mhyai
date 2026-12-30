package app.mhyai;

import java.util.Random;

/**
 * Ketawa, helaan napas, dan napas kaget. Mesin suaranya hanya bisa membaca kata, jadi bunyinya memakai rekaman orang
 * sungguhan (CC0) yang nada dan warnanya disesuaikan dengan orang yang ditiru. Semuanya hitungan murni.
 */
final class VoiceSounds {
    private static final int BANDS = 18, SIZE = 1024;
    /** Warna rata-rata suara orang bicara di tiap pita, dalam desibel. Baris pertama laki-laki, kedua perempuan. */
    private static final double[][] USUAL = {
            {27.7, 22.7, 19.6, 18.1, 12.3, 8.1, 7.4, 3.0, -1.1, -1.1, -4.5, -3.9, -5.9, -8.0, -8.5, -13, -16, -20},
            {22.9, 20.9, 19.6, 21.2, 19.1, 15.9, 13.9, 7.9, 2.5, 1.6, -2.4, 2.0, -3.4, -11.9, -12.3, -17, -20, -24}};
    /** Nada bicara yang lazim, dalam semiton di atas 55 Hz. */
    private static final double[] MIDDLE = {12.8, 22.8};
    /** Batas nada antara contoh laki-laki dan perempuan, sekitar 160 Hz. */
    static final double SPLIT = 18.5;

    static boolean is(String name) { return name.equals("ketawa") || name.equals("napas") || name.equals("terkesiap"); }

    static String file(String name, double middle, Random random) {
        String who = middle > SPLIT ? "p" : "l";
        return "bunyi/" + name + "-" + who + (name.equals("terkesiap") ? 1 : 1 + random.nextInt(name.equals("ketawa") ? 3 : 2)) + ".wav";
    }

    /** Sesuaikan bunyi contoh dengan orangnya. speech adalah ucapan orang itu, middle nada tengahnya. */
    static float[] fit(float[] sound, float[] speech, double middle, int rate) {
        int who = middle > SPLIT ? 1 : 0;
        double move = Math.max(-3.5, Math.min(3.5, middle - MIDDLE[who]));
        float[] a = Math.abs(move) < 0.3 ? sound : VoiceDsp.resample(sound, (int) Math.round(rate * Math.pow(2, move / 12)), rate);
        if (speech.length < rate) return a;
        double[] mine = colour(speech, rate), gain = new double[BANDS];
        double mean = 0;
        for (int b = 0; b < BANDS; b++) mean += (gain[b] = mine[b] - USUAL[who][b]) / BANDS;
        for (int b = 0; b < BANDS; b++) gain[b] = Math.max(-9, Math.min(9, 0.7 * (gain[b] - mean)));
        return filter(a, gain, rate);
    }

    private static double mel(double hz) { return 1127 * Math.log(1 + hz / 700); }

    /** Letak satu frekuensi di antara pita, dari 0 sampai BANDS - 1. */
    private static double place(double hz) { return Math.max(0, Math.min(BANDS - 1, (mel(hz) - mel(100)) / (mel(11000) - mel(100)) * (BANDS - 1))); }

    /** Rata-rata keras tiap pita dalam desibel, dikurangi rata-ratanya. */
    static double[] colour(float[] a, int rate) {
        double[] sum = new double[BANDS], n = new double[BANDS], re = new double[SIZE], im = new double[SIZE];
        for (int at = 0; at + SIZE <= a.length; at += SIZE / 2) {
            java.util.Arrays.fill(im, 0);
            for (int i = 0; i < SIZE; i++) re[i] = a[at + i] * (0.5 - 0.5 * Math.cos(2 * Math.PI * i / SIZE));
            VoiceDsp.fft(re, im);
            for (int k = 4; k < SIZE / 2; k++) {
                int b = (int) Math.round(place((double) k * rate / SIZE));
                sum[b] += re[k] * re[k] + im[k] * im[k];
                n[b]++;
            }
        }
        double mean = 0;
        for (int b = 0; b < BANDS; b++) mean += (sum[b] = 10 * Math.log10(sum[b] / Math.max(1, n[b]) + 1e-9)) / BANDS;
        for (int b = 0; b < BANDS; b++) sum[b] -= mean;
        return sum;
    }

    private static float[] filter(float[] a, double[] gain, int rate) {
        double[] times = new double[SIZE / 2 + 1], re = new double[SIZE], im = new double[SIZE];
        for (int k = 0; k <= SIZE / 2; k++) {
            double at = place((double) k * rate / SIZE);
            int b = Math.min(BANDS - 2, (int) at);
            times[k] = Math.pow(10, (gain[b] + (gain[b + 1] - gain[b]) * (at - b)) / 20);
        }
        float[] out = new float[a.length];
        for (int at = -SIZE / 2; at < a.length; at += SIZE / 2) {
            java.util.Arrays.fill(im, 0);
            for (int i = 0; i < SIZE; i++) re[i] = at + i < 0 || at + i >= a.length ? 0 : a[at + i] * Math.sin(Math.PI * (i + 0.5) / SIZE);
            VoiceDsp.fft(re, im);
            // Balikannya memakai konjugat, jadi cukup satu FFT.
            for (int k = 0; k < SIZE; k++) { double g = times[Math.min(k, SIZE - k)]; re[k] *= g; im[k] *= -g; }
            VoiceDsp.fft(re, im);
            for (int i = 0; i < SIZE; i++) if (at + i >= 0 && at + i < a.length) out[at + i] += (float) (re[i] / SIZE * Math.sin(Math.PI * (i + 0.5) / SIZE));
        }
        return out;
    }

    private VoiceSounds() { }
}
