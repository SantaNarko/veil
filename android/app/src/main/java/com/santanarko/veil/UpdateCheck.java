package com.santanarko.veil;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.URL;
import java.util.Locale;

/** Once a day: is there a newer Veil on GitHub? If so, offer the new .apk. Only public release info is read. */
final class UpdateCheck {
    static final String API = "https://api.github.com/repos/SantaNarko/veil/releases/latest";

    static boolean newer(String a, String b) {
        String[] pa = a.replaceFirst("^v", "").split("[.-]"), pb = b.replaceFirst("^v", "").split("[.-]");
        for (int i = 0; i < 3; i++) {
            int x = i < pa.length ? num(pa[i]) : 0, y = i < pb.length ? num(pb[i]) : 0;
            if (x != y) return x > y;
        }
        return false;
    }

    static int num(String s) { try { return Integer.parseInt(s); } catch (Exception e) { return 0; } }

    static void run(Activity act, boolean force) {
        SharedPreferences p = act.getSharedPreferences("update", 0);
        if (!force && System.currentTimeMillis() - p.getLong("last", 0) < 20L * 3600 * 1000) return;
        new Thread(() -> {
            try {
                HttpURLConnection c = (HttpURLConnection) new URL(API).openConnection();
                c.setConnectTimeout(15000);
                c.setReadTimeout(15000);
                c.setRequestProperty("Accept", "application/vnd.github+json");
                if (c.getResponseCode() != 200) return;
                StringBuilder sb = new StringBuilder();
                try (BufferedReader r = new BufferedReader(new InputStreamReader(c.getInputStream(), "UTF-8"))) {
                    String l;
                    while ((l = r.readLine()) != null) sb.append(l).append('\n');
                }
                JSONObject j = new JSONObject(sb.toString());
                String latest = j.optString("tag_name").replaceFirst("^v", "");
                String page = j.optString("html_url");
                String apk = null;
                JSONArray as = j.optJSONArray("assets");
                if (as != null) for (int i = 0; i < as.length(); i++) {
                    JSONObject a = as.getJSONObject(i);
                    if (a.optString("name").toLowerCase(Locale.ROOT).endsWith(".apk")) apk = a.optString("browser_download_url");
                }
                p.edit().putLong("last", System.currentTimeMillis()).apply();
                String current = BuildConfig.VERSION_NAME;
                if (!newer(latest, current) || (!force && latest.equals(p.getString("skip", "")))) return;
                final String url = apk != null ? apk : page;
                act.runOnUiThread(() -> {
                    if (act.isFinishing()) return;
                    boolean lt = Locale.getDefault().getLanguage().equals("lt");
                    new AlertDialog.Builder(act)
                        .setTitle(lt ? "Yra nauja Veil versija: " + latest : "Veil " + latest + " is available")
                        .setMessage(lt ? "Dabar turite " + current + ". Atsisiųskite naują versiją ir įdiekite ją ant esamos – serveriai išliks."
                                       : "You have " + current + ". Download the new version and install it over this one – your servers stay.")
                        .setPositiveButton(lt ? "Atsisiųsti" : "Download", (d, w) -> act.startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url))))
                        .setNegativeButton(lt ? "Vėliau" : "Later", null)
                        .setNeutralButton(lt ? "Praleisti" : "Skip", (d, w) -> p.edit().putString("skip", latest).apply())
                        .show();
                });
            } catch (Exception ignored) { }
        }).start();
    }
}
