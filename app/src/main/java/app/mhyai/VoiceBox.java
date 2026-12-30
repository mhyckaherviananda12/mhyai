package app.mhyai;

import java.io.ByteArrayOutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Wadah beberapa ciri suara dalam satu berkas. Yang tanpa nama adalah suara biasanya, yang lain contoh emosi atau bunyi.
 * Bentuknya sama dengan packVoice di mesin Go. Berkas versi lama tanpa penanda dianggap berisi suara biasa saja.
 */
final class VoiceBox {
    private static final byte[] MARK = {'M', 'H', 'Y', 'S'};

    static byte[] pack(Map<String, byte[]> all) {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        out.write(MARK, 0, 4);
        for (Map.Entry<String, byte[]> e : all.entrySet()) {
            byte[] name = e.getKey().getBytes(StandardCharsets.UTF_8);
            out.write(name.length);
            out.write(name, 0, name.length);
            out.write(ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(e.getValue().length).array(), 0, 4);
            out.write(e.getValue(), 0, e.getValue().length);
        }
        return out.toByteArray();
    }

    static Map<String, byte[]> open(byte[] data) {
        Map<String, byte[]> out = new LinkedHashMap<>();
        boolean boxed = data.length > 4;
        for (int i = 0; i < 4 && boxed; i++) boxed = data[i] == MARK[i];
        if (!boxed) { out.put("", data); return out; }
        ByteBuffer b = ByteBuffer.wrap(data, 4, data.length - 4).order(ByteOrder.LITTLE_ENDIAN);
        while (b.remaining() > 5) {
            byte[] name = new byte[b.get() & 255];
            if (b.remaining() < name.length + 4) break;
            b.get(name);
            int n = b.getInt();
            if (n < 0 || n > b.remaining()) break;
            byte[] body = new byte[n];
            b.get(body);
            out.put(new String(name, StandardCharsets.UTF_8), body);
        }
        return out;
    }

    private VoiceBox() { }
}
