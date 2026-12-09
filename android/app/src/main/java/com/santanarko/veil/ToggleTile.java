package com.santanarko.veil;

import android.content.Intent;
import android.net.VpnService;
import android.service.quicksettings.Tile;
import android.service.quicksettings.TileService;

public class ToggleTile extends TileService {
    private final Runnable update = this::refresh;

    @Override public void onStartListening() { VeilApp.app.listeners.add(update); refresh(); }
    @Override public void onStopListening() { VeilApp.app.listeners.remove(update); }

    void refresh() {
        Tile t = getQsTile();
        if (t == null) return;
        boolean up = VeilApp.app.isUp();
        t.setState(up ? Tile.STATE_ACTIVE : Tile.STATE_INACTIVE);
        t.setLabel("Veil");
        t.updateTile();
    }

    @Override public void onClick() {
        VeilApp a = VeilApp.app;
        if (a.isUp()) { a.disconnect(); return; }
        if (VpnService.prepare(this) != null || a.selected() == null) {
            Intent i = new Intent(this, MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            if (android.os.Build.VERSION.SDK_INT >= 34) {
                startActivityAndCollapse(android.app.PendingIntent.getActivity(this, 0, i, android.app.PendingIntent.FLAG_IMMUTABLE));
            } else {
                startActivityAndCollapse(i);
            }
            return;
        }
        a.connect();
    }
}
