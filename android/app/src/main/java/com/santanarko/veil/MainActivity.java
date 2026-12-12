package com.santanarko.veil;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Intent;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.net.VpnService;
import android.os.Bundle;
import android.text.InputType;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.*;

import com.journeyapps.barcodescanner.ScanOptions;

import java.io.BufferedReader;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.util.List;
import java.util.Locale;

public class MainActivity extends Activity {
    static final int REQ_VPN = 1, REQ_FILE = 2, REQ_SCAN = 3;
    static final int BG = 0xFF0B0D14, CARD = 0xFF141826, CARD2 = 0xFF1B2032, LINE = 0xFF262C42,
            TEXT = 0xFFEEF1FA, MUTED = 0xFF8B93AD, ACCENT = 0xFF5B8CFF, BAD = 0xFFFF5D6C;

    VeilApp a;
    PowerButton power;
    TextView stateText, subText, errorText, down, up, session, serverName, serverHost;
    long lastRx = -1, lastTx = -1, lastAt = 0, connectStarted = 0;
    final Runnable ticker = new Runnable() { public void run() { tick(); power.postDelayed(this, 1000); } };
    final Runnable listener = this::tick;

    int dp(float v) { return (int) TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v, getResources().getDisplayMetrics()); }
    static String t(String en, String lt) { return VeilApp.t(en, lt); }

    GradientDrawable box(int color, float radius, int stroke) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(color);
        g.setCornerRadius(dp(radius));
        if (stroke != 0) g.setStroke(dp(1), stroke);
        return g;
    }

    TextView text(String s, float size, int color, boolean bold) {
        TextView v = new TextView(this);
        v.setText(s);
        v.setTextSize(size);
        v.setTextColor(color);
        if (bold) v.setTypeface(Typeface.create("sans-serif-medium", Typeface.BOLD));
        return v;
    }

    @Override protected void onCreate(Bundle b) {
        super.onCreate(b);
        a = VeilApp.app;
        build();
        handleIntent(getIntent());
        UpdateCheck.run(this, false);
    }

    @Override protected void onNewIntent(Intent i) { super.onNewIntent(i); handleIntent(i); }

    void handleIntent(Intent i) {
        if (i == null) return;
        String txt = i.getStringExtra(Intent.EXTRA_TEXT);
        if (txt != null && txt.contains("[Interface]")) showAdd(null, txt);
    }

    void build() {
        ScrollView scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setPadding(dp(20), dp(28), dp(20), dp(24));
        scroll.addView(root);

        // header
        LinearLayout head = new LinearLayout(this);
        head.setGravity(Gravity.CENTER_VERTICAL);
        ImageView logo = new ImageView(this);
        logo.setImageResource(R.mipmap.ic_launcher);
        head.addView(logo, new LinearLayout.LayoutParams(dp(32), dp(32)));
        TextView title = text("Veil", 21, TEXT, true);
        title.setPadding(dp(10), 0, 0, 0);
        head.addView(title, new LinearLayout.LayoutParams(0, -2, 1));
        TextView gear = text("⚙", 20, MUTED, false);
        gear.setGravity(Gravity.CENTER);
        gear.setBackground(box(CARD, 12, LINE));
        gear.setOnClickListener(v -> showSettings());
        head.addView(gear, new LinearLayout.LayoutParams(dp(42), dp(42)));
        root.addView(head);

        power = new PowerButton(this);
        power.setOnClickListener(v -> toggle());
        LinearLayout.LayoutParams pl = new LinearLayout.LayoutParams(-1, dp(290));
        pl.topMargin = dp(10);
        root.addView(power, pl);

        stateText = text("", 27, TEXT, true);
        stateText.setGravity(Gravity.CENTER);
        root.addView(stateText);
        subText = text("", 15, MUTED, false);
        subText.setGravity(Gravity.CENTER);
        root.addView(subText);
        errorText = text("", 13, BAD, false);
        errorText.setGravity(Gravity.CENTER);
        errorText.setPadding(dp(10), dp(8), dp(10), 0);
        errorText.setVisibility(View.GONE);
        root.addView(errorText);

        // stats
        LinearLayout stats = new LinearLayout(this);
        LinearLayout.LayoutParams sl = new LinearLayout.LayoutParams(-1, -2);
        sl.topMargin = dp(26);
        root.addView(stats, sl);
        down = stat(stats, t("DOWNLOAD", "ATSISIUNTIMAS"), 0);
        up = stat(stats, t("UPLOAD", "IŠSIUNTIMAS"), dp(8));
        session = stat(stats, t("SESSION", "SEANSAS"), dp(8));

        // server card
        LinearLayout card = new LinearLayout(this);
        card.setGravity(Gravity.CENTER_VERTICAL);
        card.setPadding(dp(16), dp(14), dp(16), dp(14));
        card.setBackground(box(CARD, 16, LINE));
        View dot = new View(this);
        GradientDrawable g = new GradientDrawable(GradientDrawable.Orientation.TL_BR, new int[]{0xFF5B8CFF, 0xFF8B6CFF});
        g.setCornerRadius(dp(12));
        dot.setBackground(g);
        card.addView(dot, new LinearLayout.LayoutParams(dp(42), dp(42)));
        LinearLayout info = new LinearLayout(this);
        info.setOrientation(LinearLayout.VERTICAL);
        info.setPadding(dp(14), 0, 0, 0);
        info.addView(text(t("SERVER", "SERVERIS"), 11, MUTED, false));
        serverName = text("", 16, TEXT, true);
        info.addView(serverName);
        serverHost = text("", 12, MUTED, false);
        serverHost.setSingleLine(true);
        info.addView(serverHost);
        card.addView(info, new LinearLayout.LayoutParams(0, -2, 1));
        card.addView(text("›", 26, MUTED, false));
        card.setOnClickListener(v -> { if (a.servers().isEmpty()) showAddChooser(); else showServers(); });
        LinearLayout.LayoutParams cl = new LinearLayout.LayoutParams(-1, -2);
        cl.topMargin = dp(14);
        root.addView(card, cl);

        setContentView(scroll);
    }

    TextView stat(LinearLayout parent, String label, int margin) {
        LinearLayout box = new LinearLayout(this);
        box.setOrientation(LinearLayout.VERTICAL);
        box.setPadding(dp(12), dp(11), dp(12), dp(11));
        box.setBackground(box(CARD, 14, LINE));
        TextView l = text(label, 10.5f, MUTED, false);
        l.setSingleLine(true);
        box.addView(l);
        TextView v = text("0 B/s", 15, TEXT, true);
        v.setSingleLine(true);
        box.addView(v);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(0, -2, 1);
        p.leftMargin = margin;
        parent.addView(box, p);
        return v;
    }

    @Override protected void onResume() {
        super.onResume();
        a.listeners.add(listener);
        power.post(ticker);
    }

    @Override protected void onPause() {
        super.onPause();
        a.listeners.remove(listener);
        power.removeCallbacks(ticker);
    }

    static String bytes(double n) {
        String[] u = {"B", "KB", "MB", "GB", "TB"};
        int i = 0;
        while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
        if (i == 0) return ((long) n) + " B";
        return String.format(Locale.US, n < 10 ? "%.1f %s" : "%.0f %s", n, u[i]);
    }

    void tick() {
        VeilApp.Server s = a.selected();
        serverName.setText(s == null ? t("No server yet", "Serverio dar nėra") : s.name);
        serverHost.setText(s == null ? t("Add a server to start", "Pridėk serverį, kad pradėtum") : s.endpoint());

        long[] st = a.stats();
        String state;
        if (st == null) {
            state = a.state.equals("connecting") ? "connecting" : "off";
        } else {
            boolean fresh = st[2] > 0 && System.currentTimeMillis() - st[2] < 180_000;
            state = fresh ? "on" : "connecting";
        }
        power.setState(state);
        if (state.equals("on")) {
            stateText.setText(t("Protected", "Apsaugota"));
            long sec = a.since > 0 ? (System.currentTimeMillis() - a.since) / 1000 : 0;
            subText.setText(sec >= 3600 ? String.format(Locale.US, "%d:%02d:%02d", sec / 3600, sec / 60 % 60, sec % 60)
                    : String.format(Locale.US, "%d:%02d", sec / 60, sec % 60));
            connectStarted = 0;
            errorText.setVisibility(View.GONE);
        } else if (state.equals("connecting")) {
            stateText.setText(t("Connecting…", "Jungiamasi…"));
            subText.setText(t("Reaching your server", "Jungiamasi prie tavo serverio"));
            if (connectStarted == 0) connectStarted = System.currentTimeMillis();
            if (System.currentTimeMillis() - connectStarted > 12000) {
                errorText.setText(t("The server is not answering yet. Check that it is running and the port is open.",
                        "Serveris dar neatsako. Patikrink, ar jis įjungtas ir ar atidarytas portas."));
                errorText.setVisibility(View.VISIBLE);
            }
        } else {
            stateText.setText(t("Not protected", "Neapsaugota"));
            subText.setText(s == null ? t("Add a server to start", "Pridėk serverį, kad pradėtum") : t("Tap to connect", "Paspausk, kad prisijungtum"));
            connectStarted = 0;
            if (a.lastError != null) { errorText.setText(a.lastError); errorText.setVisibility(View.VISIBLE); }
            else errorText.setVisibility(View.GONE);
        }
        if (st != null) {
            long now = System.currentTimeMillis();
            if (lastRx >= 0 && now > lastAt) {
                double dt = (now - lastAt) / 1000.0;
                down.setText(bytes(Math.max(0, (st[0] - lastRx) / dt)) + "/s");
                up.setText(bytes(Math.max(0, (st[1] - lastTx) / dt)) + "/s");
            }
            session.setText(bytes(st[0] + st[1]));
            lastRx = st[0]; lastTx = st[1]; lastAt = now;
        } else {
            lastRx = lastTx = -1;
            down.setText("0 B/s");
            up.setText("0 B/s");
        }
    }

    void toggle() {
        if (a.isUp() || a.state.equals("connecting")) { a.disconnect(); return; }
        if (a.selected() == null) { showAddChooser(); return; }
        Intent i = VpnService.prepare(this);
        if (i != null) startActivityForResult(i, REQ_VPN);
        else a.connect();
    }

    @Override protected void onActivityResult(int req, int res, Intent data) {
        super.onActivityResult(req, res, data);
        if (req == REQ_VPN && res == RESULT_OK) a.connect();
        if (req == REQ_FILE && res == RESULT_OK && data != null && data.getData() != null) {
            Uri u = data.getData();
            try (InputStream in = getContentResolver().openInputStream(u)) {
                BufferedReader r = new BufferedReader(new InputStreamReader(in));
                StringBuilder sb = new StringBuilder();
                String line;
                while ((line = r.readLine()) != null && sb.length() < 65536) sb.append(line).append('\n');
                String name = u.getLastPathSegment() == null ? "" : u.getLastPathSegment();
                name = name.replaceAll(".*[/:]", "").replaceAll("\\.conf$", "");
                showAdd(name, sb.toString());
            } catch (Exception e) {
                Toast.makeText(this, e.getMessage(), Toast.LENGTH_LONG).show();
            }
        }
        if (req == REQ_SCAN) {
            com.journeyapps.barcodescanner.ScanIntentResult r = com.journeyapps.barcodescanner.ScanIntentResult.parseActivityResult(res, data);
            if (r != null && r.getContents() != null) {
                if (r.getContents().contains("[Interface]")) showAdd(null, r.getContents());
                else Toast.makeText(this, t("This QR code is not a VPN config.", "Šis QR kodas nėra VPN konfigūracija."), Toast.LENGTH_LONG).show();
            }
        }
    }

    // ---------- dialogs ----------
    void showAddChooser() {
        String[] items = {t("Scan a QR code", "Nuskenuoti QR kodą"), t("Open a .conf file", "Atidaryti .conf failą"), t("Paste the config", "Įklijuoti konfigūraciją")};
        new AlertDialog.Builder(this).setTitle(t("Add a server", "Pridėti serverį")).setItems(items, (d, w) -> {
            if (w == 0) scan();
            else if (w == 1) {
                Intent i = new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*");
                startActivityForResult(i, REQ_FILE);
            } else {
                ClipboardManager cm = (ClipboardManager) getSystemService(CLIPBOARD_SERVICE);
                String clip = "";
                if (cm != null && cm.hasPrimaryClip() && cm.getPrimaryClip().getItemCount() > 0) {
                    CharSequence c = cm.getPrimaryClip().getItemAt(0).coerceToText(this);
                    if (c != null) clip = c.toString();
                }
                showAdd(null, clip.contains("[Interface]") ? clip : "");
            }
        }).show();
    }

    void scan() {
        ScanOptions o = new ScanOptions();
        o.setDesiredBarcodeFormats(ScanOptions.QR_CODE);
        o.setPrompt(t("Point the camera at the Veil QR code", "Nukreipk kamerą į Veil QR kodą"));
        o.setBeepEnabled(false);
        o.setOrientationLocked(true);
        startActivityForResult(o.createScanIntent(this), REQ_SCAN);
    }

    EditText field(String hint, String value, boolean multi) {
        EditText e = new EditText(this);
        e.setHint(hint);
        e.setText(value == null ? "" : value);
        e.setTextColor(TEXT);
        e.setHintTextColor(MUTED);
        e.setBackground(box(BG, 11, LINE));
        e.setPadding(dp(12), dp(10), dp(12), dp(10));
        if (multi) {
            e.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
            e.setMinLines(7);
            e.setGravity(Gravity.TOP);
            e.setTypeface(Typeface.MONOSPACE);
            e.setTextSize(12);
        } else e.setSingleLine(true);
        return e;
    }

    void showAdd(String name, String config) {
        LinearLayout l = new LinearLayout(this);
        l.setOrientation(LinearLayout.VERTICAL);
        l.setPadding(dp(20), dp(8), dp(20), 0);
        EditText n = field(t("Name (for example Home)", "Pavadinimas (pvz. Namai)"), name, false);
        EditText c = field("[Interface]\nPrivateKey = …\n\n[Peer]\nPublicKey = …\nEndpoint = …", config, true);
        l.addView(n);
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(-1, -2);
        p.topMargin = dp(10);
        l.addView(c, p);
        AlertDialog d = new AlertDialog.Builder(this).setTitle(t("Add a server", "Pridėti serverį")).setView(l)
                .setPositiveButton(t("Add", "Pridėti"), null).setNegativeButton(t("Cancel", "Atšaukti"), null).create();
        d.setOnShowListener(x -> d.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v -> {
            try {
                VeilApp.Server s = a.addServer(n.getText().toString(), c.getText().toString());
                a.select(s.id);
                d.dismiss();
                Toast.makeText(this, t("Server added", "Serveris pridėtas"), Toast.LENGTH_SHORT).show();
                tick();
            } catch (Exception e) {
                c.setError(t("This is not a valid WireGuard config", "Tai netinkama WireGuard konfigūracija")
                        + (e.getMessage() != null ? ": " + e.getMessage() : ""));
            }
        }));
        d.show();
    }

    void showServers() {
        List<VeilApp.Server> list = a.servers();
        VeilApp.Server cur = a.selected();
        String[] names = new String[list.size()];
        int checked = 0;
        for (int i = 0; i < list.size(); i++) {
            names[i] = list.get(i).name + "\n" + list.get(i).endpoint();
            if (cur != null && list.get(i).id.equals(cur.id)) checked = i;
        }
        new AlertDialog.Builder(this).setTitle(t("Servers", "Serveriai"))
                .setSingleChoiceItems(names, checked, (d, w) -> {
                    boolean changed = cur == null || !list.get(w).id.equals(cur.id);
                    a.select(list.get(w).id);
                    d.dismiss();
                    tick();
                    if (changed && a.isUp()) { a.disconnect(); a.io.execute(() -> a.main.post(a::connect)); }
                })
                .setPositiveButton(t("Add", "Pridėti"), (d, w) -> showAddChooser())
                .setNeutralButton(t("Edit", "Redaguoti"), (d, w) -> editServer(a.selected()))
                .setNegativeButton(t("Close", "Uždaryti"), null).show();
    }

    void editServer(VeilApp.Server s) {
        if (s == null) return;
        EditText n = field(t("Name", "Pavadinimas"), s.name, false);
        FrameLayout f = new FrameLayout(this);
        f.setPadding(dp(20), dp(8), dp(20), 0);
        f.addView(n);
        new AlertDialog.Builder(this).setTitle(s.name).setView(f)
                .setPositiveButton(t("Save", "Išsaugoti"), (d, w) -> { a.renameServer(s.id, n.getText().toString()); tick(); })
                .setNeutralButton(t("Delete", "Ištrinti"), (d, w) -> new AlertDialog.Builder(this)
                        .setMessage(t("Remove this server?", "Pašalinti šį serverį?") + "\n\n" + s.name)
                        .setPositiveButton(t("Remove", "Pašalinti"), (d2, w2) -> {
                            if (a.isUp()) a.disconnect();
                            a.removeServer(s.id);
                            tick();
                        }).setNegativeButton(t("Cancel", "Atšaukti"), null).show())
                .setNegativeButton(t("Cancel", "Atšaukti"), null).show();
    }

    void showSettings() {
        String lang = getSharedPreferences("veil", MODE_PRIVATE).getString("language", "auto");
        String[] opts = {"Auto", "English", "Lietuvių"};
        int sel = lang.equals("en") ? 1 : lang.equals("lt") ? 2 : 0;
        String msg = t("Data through Veil: ", "Duomenų per Veil: ") + bytes(a.totalBytes()) + "\n"
                + t("Version ", "Versija ") + BuildConfigVersion() + "\n\n"
                + t("Veil is a free, open-source VPN app built on WireGuard.", "Veil yra nemokama atviro kodo VPN programėlė, sukurta su WireGuard.")
                + "\ngithub.com/SantaNarko/veil";
        TextView info = text(msg, 14, MUTED, false);
        info.setPadding(dp(24), dp(4), dp(24), dp(8));
        new AlertDialog.Builder(this).setTitle(t("Settings · Language", "Nustatymai · Kalba"))
                .setSingleChoiceItems(opts, sel, (d, w) -> {
                    getSharedPreferences("veil", MODE_PRIVATE).edit().putString("language", w == 1 ? "en" : w == 2 ? "lt" : "auto").apply();
                    d.dismiss();
                    recreate();
                })
                .setView(info)
                .setNegativeButton(t("Close", "Uždaryti"), null).show();
    }

    String BuildConfigVersion() {
        try { return getPackageManager().getPackageInfo(getPackageName(), 0).versionName; } catch (Exception e) { return ""; }
    }
}
