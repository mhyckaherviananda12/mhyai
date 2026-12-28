package app.mhyai;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/** Menyalakan bot lagi setelah HP menyala, setelah aplikasi diperbarui, dan dari alarm penjaga. */
public class Wake extends BroadcastReceiver {
    static final String CHECK = "app.mhyai.CHECK";

    @Override
    public void onReceive(Context context, Intent intent) {
        if (!Prefs.enabled(context)) return;
        BotService.scheduleCheck(context, 10 * 60 * 1000L);
        BotService.start(context);
    }
}
