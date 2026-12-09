package com.santanarko.veil;

import android.app.Application;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;

import com.wireguard.android.backend.Backend;
import com.wireguard.android.backend.GoBackend;
import com.wireguard.android.backend.Statistics;
import com.wireguard.android.backend.Tunnel;
import com.wireguard.config.Config;
import com.wireguard.config.Peer;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class VeilApp extends Application {
    public static VeilApp app;
    public Backend backend;
    public final ExecutorService io = Executors.newSingleThreadExecutor();
    public final Handler main = new Handler(Looper.getMainLooper());
    public final VeilTunnel tunnel = new VeilTunnel();
    public volatile String state = "off";           // off, connecting, on
    public volatile String lastError = null;
    public volatile long since = 0;
    public final List<Runnable> listeners = new CopyOnWriteArrayList<>();

    @Override public void onCreate() {
        super.onCreate();
        app = this;
        backend = new GoBackend(this);
    }

    public static boolean lt() {
        SharedPreferences p = app.getSharedPreferences("veil", MODE_PRIVATE);
        String l = p.getString("language", "auto");
        if (l.equals("auto")) return Locale.getDefault().getLanguage().equals("lt");
        return l.equals("lt");
    }
    public static String t(String en, String lt) { return lt() ? lt : en; }

    // ---------- servers ----------
    public static class Server {
        public String id, name, config;
        public String endpoint() {
            for (String l : config.split("\n")) {
                String s = l.trim();
                if (s.toLowerCase(Locale.ROOT).startsWith("endpoint")) {
                    int i = s.indexOf('=');
                    if (i > 0) return s.substring(i + 1).trim();
                }
            }
            return "";
        }
    }

    SharedPreferences prefs() { return getSharedPreferences("veil", MODE_PRIVATE); }

    public List<Server> servers() {
        List<Server> out = new ArrayList<>();
        try {
            JSONArray a = new JSONArray(prefs().getString("servers", "[]"));
            for (int i = 0; i < a.length(); i++) {
                JSONObject o = a.getJSONObject(i);
                Server s = new Server();
                s.id = o.getString("id"); s.name = o.getString("name"); s.config = o.getString("config");
                out.add(s);
            }
        } catch (Exception ignored) {}
        return out;
    }

    void saveServers(List<Server> list) {
        JSONArray a = new JSONArray();
        try {
            for (Server s : list) a.put(new JSONObject().put("id", s.id).put("name", s.name).put("config", s.config));
        } catch (Exception ignored) {}
        prefs().edit().putString("servers", a.toString()).apply();
    }

    public static Config parse(String text) throws Exception {
        return Config.parse(new ByteArrayInputStream(text.getBytes(StandardCharsets.UTF_8)));
    }

    public Server addServer(String name, String config) throws Exception {
        parse(config); // throws if invalid
        List<Server> list = servers();
        Server s = new Server();
        s.id = UUID.randomUUID().toString().substring(0, 8);
        s.name = (name == null || name.trim().isEmpty()) ? t("Server ", "Serveris ") + (list.size() + 1) : name.trim();
        s.config = config.trim() + "\n";
        list.add(s);
        saveServers(list);
        if (selected() == null) select(s.id);
        return s;
    }

    public void renameServer(String id, String name) {
        List<Server> list = servers();
        for (Server s : list) if (s.id.equals(id) && !name.trim().isEmpty()) s.name = name.trim();
        saveServers(list);
    }

    public void removeServer(String id) {
        List<Server> list = servers();
        list.removeIf(s -> s.id.equals(id));
        saveServers(list);
        if (id.equals(prefs().getString("selected", ""))) prefs().edit().putString("selected", list.isEmpty() ? "" : list.get(0).id).apply();
    }

    public Server selected() {
        String id = prefs().getString("selected", "");
        List<Server> list = servers();
        for (Server s : list) if (s.id.equals(id)) return s;
        return list.isEmpty() ? null : list.get(0);
    }

    public void select(String id) { prefs().edit().putString("selected", id).apply(); }

    public long totalBytes() { return prefs().getLong("total", 0); }
    void addTotal(long n) { prefs().edit().putLong("total", totalBytes() + Math.max(0, n)).apply(); }

    // ---------- tunnel ----------
    public class VeilTunnel implements Tunnel {
        @Override public String getName() { return "veil"; }
        @Override public void onStateChange(State newState) {
            if (newState == State.DOWN) { state = "off"; since = 0; notifyListeners(); }
        }
    }

    void notifyListeners() { main.post(() -> { for (Runnable r : listeners) r.run(); }); }

    long sessionBytes = 0;

    public void connect() {
        Server s = selected();
        if (s == null) { lastError = t("Add a server first.", "Pirma pridėk serverį."); notifyListeners(); return; }
        state = "connecting"; lastError = null; notifyListeners();
        io.execute(() -> {
            try {
                backend.setState(tunnel, Tunnel.State.UP, parse(s.config));
                since = System.currentTimeMillis();
                state = "connecting";
            } catch (Exception e) {
                state = "off";
                lastError = e.getMessage() == null ? e.toString() : e.getMessage();
            }
            notifyListeners();
        });
    }

    public void disconnect() {
        io.execute(() -> {
            try {
                Statistics st = backend.getStatistics(tunnel);
                addTotal(st.totalRx() + st.totalTx());
            } catch (Exception ignored) {}
            try { backend.setState(tunnel, Tunnel.State.DOWN, null); } catch (Exception ignored) {}
            state = "off"; since = 0;
            notifyListeners();
        });
    }

    public boolean isUp() {
        try { return backend.getState(tunnel) == Tunnel.State.UP; } catch (Exception e) { return false; }
    }

    /** Returns {rx, tx, lastHandshakeMillis} or null. */
    public long[] stats() {
        try {
            if (!isUp()) return null;
            Statistics st = backend.getStatistics(tunnel);
            long hs = 0;
            for (com.wireguard.crypto.Key k : st.peers()) {
                Statistics.PeerStats ps = st.peer(k);
                if (ps != null) hs = Math.max(hs, ps.latestHandshakeEpochMillis());
            }
            return new long[]{st.totalRx(), st.totalTx(), hs};
        } catch (Exception e) {
            return null;
        }
    }
}
