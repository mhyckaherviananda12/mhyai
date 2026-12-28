package app.mhyai;

/** Hitungan suara murni, tanpa bagian Android. */
final class VoiceDsp {

    /** Ubah laju sampel dengan sinc berjendela, jadi tidak ada desis lipatan. */
    static float[] resample(float[] in, int from, int to) {
        if (from == to) return in;
        double step = (double) from / to, cut = Math.min(1, 1 / step) * 0.95;
        int half = (int) Math.ceil(16 / cut);
        float[] out = new float[(int) (in.length / step)];
        for (int i = 0; i < out.length; i++) {
            double at = i * step, sum = 0, norm = 0;
            int mid = (int) at;
            for (int k = mid - half + 1; k <= mid + half; k++) {
                double x = at - k, w = 0.5 + 0.5 * Math.cos(Math.PI * x / half), y = Math.PI * x * cut;
                double g = (Math.abs(y) < 1e-9 ? 1 : Math.sin(y) / y) * w;
                norm += g;
                if (k >= 0 && k < in.length) sum += in[k] * g;
            }
            out[i] = (float) (sum / norm);
        }
        return out;
    }

    static float[] fromPcm(byte[] b, int offset) {
        float[] out = new float[(b.length - offset) / 2];
        for (int i = 0; i < out.length; i++) out[i] = (short) ((b[offset + i * 2] & 255) | b[offset + i * 2 + 1] << 8) / 32768f;
        return out;
    }

    static byte[] toPcm(float[] a) {
        byte[] out = new byte[a.length * 2];
        for (int i = 0; i < a.length; i++) {
            int v = Math.round(Math.max(-1, Math.min(1, a[i])) * 32767);
            out[i * 2] = (byte) v;
            out[i * 2 + 1] = (byte) (v >> 8);
        }
        return out;
    }

    private static void fft(double[] re, double[] im) {
        int n = re.length;
        for (int i = 1, j = 0; i < n; i++) {
            int bit = n >> 1;
            for (; (j & bit) != 0; bit >>= 1) j ^= bit;
            j ^= bit;
            if (i < j) {
                double t = re[i]; re[i] = re[j]; re[j] = t;
                t = im[i]; im[i] = im[j]; im[j] = t;
            }
        }
        for (int len = 2; len <= n; len <<= 1) {
            double wr = Math.cos(-2 * Math.PI / len), wi = Math.sin(-2 * Math.PI / len);
            for (int i = 0; i < n; i += len) {
                double cr = 1, ci = 0;
                for (int k = i; k < i + len / 2; k++) {
                    int m = k + len / 2;
                    double xr = re[m] * cr - im[m] * ci, xi = re[m] * ci + im[m] * cr;
                    re[m] = re[k] - xr; im[m] = im[k] - xi;
                    re[k] += xr; im[k] += xi;
                    double t = cr * wr - ci * wi;
                    ci = cr * wi + ci * wr;
                    cr = t;
                }
            }
        }
    }

    /** Spektrogram linear OpenVoice, [bingkai][513]. Masukan 22050 Hz. */
    static float[][] linear(float[] a) {
        int pad = 384;
        float[] p = new float[a.length + 2 * pad];
        for (int i = 0; i < p.length; i++) {
            int k = i - pad;
            if (k < 0) k = -k;
            if (k >= a.length) k = 2 * a.length - 2 - k;
            p[i] = a[k];
        }
        int frames = 1 + (p.length - 1024) / 256;
        float[][] out = new float[frames][513];
        double[] re = new double[1024], im = new double[1024];
        for (int t = 0; t < frames; t++) {
            for (int i = 0; i < 1024; i++) {
                re[i] = p[t * 256 + i] * (0.5 - 0.5 * Math.cos(2 * Math.PI * i / 1024));
                im[i] = 0;
            }
            fft(re, im);
            for (int k = 0; k < 513; k++) out[t][k] = (float) Math.sqrt(re[k] * re[k] + im[k] * im[k] + 1e-6);
        }
        return out;
    }

    private static double mel(double hz) { return 1127 * Math.log(1 + hz / 700); }

    /** Fbank gaya Kaldi 80 pita dengan rata-rata dikurangkan. Masukan 16 kHz. */
    static float[][] fbank(float[] a) {
        int frames = 1 + (a.length - 400) / 160, bins = 80;
        double lo = mel(20), step = (mel(8000) - lo) / (bins + 1);
        double[][] bank = new double[bins][257];
        for (int b = 0; b < bins; b++) for (int k = 0; k < 256; k++) {
            double m = (mel(k * 16000.0 / 512) - lo) / step - b;
            if (m > 0 && m < 2) bank[b][k] = m <= 1 ? m : 2 - m;
        }
        float[][] out = new float[frames][bins];
        double[] mean = new double[bins], re = new double[512], im = new double[512];
        for (int t = 0; t < frames; t++) {
            double dc = 0;
            for (int i = 0; i < 400; i++) dc += a[t * 160 + i] * 32768.0;
            dc /= 400;
            java.util.Arrays.fill(re, 0);
            java.util.Arrays.fill(im, 0);
            for (int i = 0; i < 400; i++) {
                double x = a[t * 160 + i] * 32768.0 - dc, prev = a[t * 160 + Math.max(0, i - 1)] * 32768.0 - dc;
                re[i] = (x - 0.97 * prev) * (0.54 - 0.46 * Math.cos(2 * Math.PI * i / 399));
            }
            fft(re, im);
            for (int b = 0; b < bins; b++) {
                double e = 0;
                for (int k = 0; k < 257; k++) if (bank[b][k] > 0) e += bank[b][k] * (re[k] * re[k] + im[k] * im[k]);
                out[t][b] = (float) Math.log(Math.max(e, 1.1920929e-7));
                mean[b] += out[t][b] / frames;
            }
        }
        for (float[] f : out) for (int b = 0; b < bins; b++) f[b] -= mean[b];
        return out;
    }

    static double cosine(float[] a, float[] b) {
        double ab = 0, aa = 0, bb = 0;
        for (int i = 0; i < a.length; i++) { ab += a[i] * b[i]; aa += a[i] * a[i]; bb += b[i] * b[i]; }
        return ab / Math.sqrt(aa * bb + 1e-12);
    }

    /** Titik potong di bagian paling sunyi antara lo dan hi. */
    static int quietest(float[] a, int lo, int hi, int window) {
        int best = hi;
        double least = Double.MAX_VALUE;
        for (int i = lo; i + window < hi; i += window / 2) {
            double e = 0;
            for (int k = i; k < i + window; k++) e += a[k] * a[k];
            if (e < least) { least = e; best = i + window / 2; }
        }
        return best;
    }

    private VoiceDsp() { }
}
