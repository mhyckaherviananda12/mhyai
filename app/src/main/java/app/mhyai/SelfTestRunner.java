package app.mhyai;

import android.content.Context;

import org.json.JSONObject;

import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;

import app.mhyai.core.engine.Engine;

/** Uji diri untuk emulator. Berkas uji.mp4 hanya ada di APK debug. */
final class SelfTestRunner {
    static String run(Context c) {
        try {
            File video = new File(c.getCacheDir(), "uji.mp4");
            try (InputStream in = c.getAssets().open("uji.mp4"); OutputStream o = new FileOutputStream(video)) {
                o.write(MediaTools.readAll(in));
            }
            MediaTools tools = new MediaTools(c, null);
            byte[] photo = MediaTools.menuBytes(c);
            File out = new File(c.getFilesDir(), "selftest");
            out.mkdirs();
            JSONObject o = new JSONObject(Engine.selfTest(out.getAbsolutePath(), tools, photo, video.getAbsolutePath()));
            o.put("server", Engine.probe(out.getAbsolutePath()));
            return o.toString();
        } catch (Throwable e) {
            return "{\"galat\":" + JSONObject.quote(String.valueOf(e)) + "}";
        }
    }

    private SelfTestRunner() { }
}
