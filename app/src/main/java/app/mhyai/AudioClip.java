package app.mhyai;

import android.content.Context;
import android.media.AudioFormat;
import android.media.MediaCodec;
import android.media.MediaExtractor;
import android.media.MediaFormat;
import android.net.Uri;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;

/** Mengambil suara dari berkas audio atau video, lalu menjadikannya WAV 24 kHz mono 16 bit. */
final class AudioClip {
    static final int RATE = 24000;

    /** Kumpulan sampel mono pada laju aslinya, dibatasi beberapa detik pertama. */
    private static final class Mono {
        private final int maxSeconds;
        short[] data = new short[1 << 16];
        int size, rate, channels, encoding = AudioFormat.ENCODING_PCM_16BIT;

        Mono(int maxSeconds) { this.maxSeconds = maxSeconds; }

        void format(MediaFormat f) throws IOException {
            if (f.containsKey(MediaFormat.KEY_SAMPLE_RATE)) rate = f.getInteger(MediaFormat.KEY_SAMPLE_RATE);
            if (f.containsKey(MediaFormat.KEY_CHANNEL_COUNT)) channels = f.getInteger(MediaFormat.KEY_CHANNEL_COUNT);
            if (f.containsKey(MediaFormat.KEY_PCM_ENCODING)) encoding = f.getInteger(MediaFormat.KEY_PCM_ENCODING);
            if (rate < 4000 || channels < 1 || (encoding != AudioFormat.ENCODING_PCM_16BIT && encoding != AudioFormat.ENCODING_PCM_FLOAT))
                throw new IOException("Format suaranya tidak didukung");
        }

        boolean full() { return rate > 0 && size >= maxSeconds * rate; }

        void add(ByteBuffer b) {
            b.order(ByteOrder.nativeOrder());
            boolean floats = encoding == AudioFormat.ENCODING_PCM_FLOAT;
            int frame = channels * (floats ? 4 : 2);
            while (b.remaining() >= frame && !full()) {
                float sum = 0;
                for (int c = 0; c < channels; c++) sum += floats ? b.getFloat() * 32767f : b.getShort();
                if (size == data.length) data = java.util.Arrays.copyOf(data, size * 2);
                data[size++] = (short) Math.max(-32768, Math.min(32767, Math.round(sum / channels)));
            }
        }
    }

    static byte[] toWav(Context c, Uri u, int maxSeconds) throws IOException {
        MediaExtractor ex = new MediaExtractor();
        MediaCodec codec = null;
        try {
            ex.setDataSource(c, u, null);
            MediaFormat format = null;
            for (int i = 0; i < ex.getTrackCount() && format == null; i++) {
                MediaFormat f = ex.getTrackFormat(i);
                String mime = f.getString(MediaFormat.KEY_MIME);
                if (mime != null && mime.startsWith("audio/")) {
                    ex.selectTrack(i);
                    format = f;
                }
            }
            if (format == null) throw new IOException("Tidak ada suara di berkas itu");
            Mono out = new Mono(maxSeconds);
            String mime = format.getString(MediaFormat.KEY_MIME);
            if ("audio/raw".equals(mime)) {
                // WAV sudah berupa PCM, tidak perlu didekode.
                out.format(format);
                ByteBuffer buf = ByteBuffer.allocate(1 << 20);
                while (!out.full()) {
                    int n = ex.readSampleData(buf, 0);
                    if (n < 0) break;
                    buf.position(0).limit(n);
                    out.add(buf);
                    buf.clear();
                    ex.advance();
                }
            } else {
                codec = MediaCodec.createDecoderByType(mime);
                codec.configure(format, null, null, 0);
                codec.start();
                decode(ex, codec, out);
            }
            if (out.size == 0) throw new IOException("Suaranya tidak terbaca");
            return wav(resample(out.data, out.size, out.rate));
        } catch (IllegalArgumentException | IllegalStateException e) {
            throw new IOException("Berkas itu tidak bisa dibaca");
        } finally {
            if (codec != null) codec.release();
            ex.release();
        }
    }

    private static void decode(MediaExtractor ex, MediaCodec codec, Mono out) throws IOException {
        MediaCodec.BufferInfo info = new MediaCodec.BufferInfo();
        boolean fed = false, formatted = false;
        long last = System.currentTimeMillis();
        while (!out.full()) {
            if (System.currentTimeMillis() - last > 10000) throw new IOException("Membaca suaranya macet");
            if (!fed) {
                int i = codec.dequeueInputBuffer(10000);
                if (i >= 0) {
                    int n = ex.readSampleData(codec.getInputBuffer(i), 0);
                    if (n < 0) {
                        codec.queueInputBuffer(i, 0, 0, 0, MediaCodec.BUFFER_FLAG_END_OF_STREAM);
                        fed = true;
                    } else {
                        codec.queueInputBuffer(i, 0, n, ex.getSampleTime(), 0);
                        ex.advance();
                    }
                }
            }
            int o = codec.dequeueOutputBuffer(info, 10000);
            if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                out.format(codec.getOutputFormat());
                formatted = true;
            } else if (o >= 0) {
                if (!formatted) {
                    out.format(codec.getOutputFormat());
                    formatted = true;
                }
                ByteBuffer b = codec.getOutputBuffer(o);
                if (b != null && info.size > 0) {
                    b.position(info.offset).limit(info.offset + info.size);
                    out.add(b);
                }
                codec.releaseOutputBuffer(o, false);
                last = System.currentTimeMillis();
                if ((info.flags & MediaCodec.BUFFER_FLAG_END_OF_STREAM) != 0) break;
            }
        }
    }

    /** Turun laju dengan merata-ratakan sampel, naik laju dengan menyisipkan di antaranya. */
    private static short[] resample(short[] in, int n, int rate) {
        double step = (double) rate / RATE;
        short[] out = new short[(int) (n / step)];
        for (int i = 0; i < out.length; i++) {
            double from = i * step;
            int a = (int) from;
            if (step > 1) {
                int b = Math.min(n, Math.max(a + 1, (int) (from + step)));
                long sum = 0;
                for (int k = a; k < b; k++) sum += in[k];
                out[i] = (short) (sum / (b - a));
            } else {
                double f = from - a;
                out[i] = (short) Math.round(in[a] * (1 - f) + in[Math.min(n - 1, a + 1)] * f);
            }
        }
        return out;
    }

    private static byte[] wav(short[] pcm) throws IOException {
        ByteBuffer b = ByteBuffer.allocate(44 + pcm.length * 2).order(ByteOrder.LITTLE_ENDIAN);
        b.put("RIFF".getBytes("US-ASCII")).putInt(36 + pcm.length * 2).put("WAVEfmt ".getBytes("US-ASCII"));
        b.putInt(16).putShort((short) 1).putShort((short) 1).putInt(RATE).putInt(RATE * 2).putShort((short) 2).putShort((short) 16);
        b.put("data".getBytes("US-ASCII")).putInt(pcm.length * 2);
        for (short s : pcm) b.putShort(s);
        ByteArrayOutputStream o = new ByteArrayOutputStream(b.capacity());
        o.write(b.array());
        return o.toByteArray();
    }

    static double seconds(byte[] wav) { return (wav.length - 44) / (RATE * 2.0); }

    private AudioClip() { }
}
