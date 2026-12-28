package app.mhyai;

import android.content.Context;
import android.content.SharedPreferences;

/** Pengaturan yang disimpan di penyimpanan pribadi aplikasi. */
final class Prefs {
    private static SharedPreferences of(Context c) { return c.getSharedPreferences("mhyai", Context.MODE_PRIVATE); }

    static boolean enabled(Context c) { return of(c).getBoolean("enabled", false); }

    static void setEnabled(Context c, boolean v) { of(c).edit().putBoolean("enabled", v).commit(); }

    static String config(Context c) { return of(c).getString("config", "{}"); }

    static void setConfig(Context c, String json) { of(c).edit().putString("config", json).apply(); }

    private Prefs() { }
}
