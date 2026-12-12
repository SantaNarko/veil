// Veil VPN desktop app (Windows, macOS, Linux)
const { app, BrowserWindow, ipcMain, Tray, Menu, nativeImage, dialog, safeStorage, shell } = require('electron');
const path = require('path');
const fs = require('fs');
const http = require('http');
const crypto = require('crypto');
const { spawn, execFile } = require('child_process');

const PORT = 47820;
const isMac = process.platform === 'darwin';
const isWin = process.platform === 'win32';

let win = null;

// updates from GitHub Releases (Settings → Check for updates, and once a day by itself)
require('./updater')({
  repo: 'SantaNarko/veil', name: 'Veil', window: () => win,
  lang: () => { try { const l = loadSettings().language; return l && l !== 'auto' ? l : app.getLocale(); } catch { return app.getLocale(); } },
});
let tray = null;
let quitting = false;
let helperStarting = null;
let lastState = 'disconnected';

if (!app.requestSingleInstanceLock()) {
  app.quit();
}
app.on('second-instance', () => showWindow());

const dataDir = () => app.getPath('userData');
const serversFile = () => path.join(dataDir(), 'servers.json');
const settingsFile = () => path.join(dataDir(), 'settings.json');
const tokenFile = () => path.join(dataDir(), 'helper.token');

// ---------- storage ----------
function readJSON(file, fallback) {
  try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return fallback; }
}
function writeJSON(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(value, null, 2));
}
function seal(text) {
  if (safeStorage.isEncryptionAvailable()) return { enc: safeStorage.encryptString(text).toString('base64') };
  return { plain: text };
}
function unseal(v) {
  if (!v) return '';
  if (v.enc) { try { return safeStorage.decryptString(Buffer.from(v.enc, 'base64')); } catch { return ''; } }
  return v.plain || '';
}
function loadServers() { return readJSON(serversFile(), []); }
function saveServers(list) { writeJSON(serversFile(), list); }
function loadSettings() { return Object.assign({ language: 'auto', selected: null, totalRx: 0, totalTx: 0 }, readJSON(settingsFile(), {})); }
function saveSettings(s) { writeJSON(settingsFile(), s); }

function publicServer(s) {
  const cfg = unseal(s.config);
  const ep = (cfg.match(/^\s*Endpoint\s*=\s*(.+)$/mi) || [])[1] || '';
  const addr = (cfg.match(/^\s*Address\s*=\s*(.+)$/mi) || [])[1] || '';
  const full = /AllowedIPs\s*=.*(0\.0\.0\.0\/0|::\/0)/i.test(cfg);
  return { id: s.id, name: s.name, endpoint: ep.trim(), address: addr.trim(), fullTunnel: full, added: s.added };
}

function validateConfig(text) {
  const t = String(text || '');
  if (!/\[Interface\]/i.test(t) || !/\[Peer\]/i.test(t)) return 'This is not a WireGuard config (it needs [Interface] and [Peer]).';
  if (!/PrivateKey\s*=/i.test(t)) return 'The config has no PrivateKey.';
  if (!/PublicKey\s*=/i.test(t)) return 'The config has no PublicKey for the server.';
  if (!/Endpoint\s*=/i.test(t)) return 'The config has no Endpoint (server address).';
  return null;
}

// ---------- helper (veild) ----------
function helperPath() {
  const exe = isWin ? 'veild.exe' : 'veild';
  const packed = path.join(process.resourcesPath || '', 'bin', exe);
  if (fs.existsSync(packed)) return packed;
  return path.join(__dirname, 'bin', process.platform === 'win32' ? 'win' : isMac ? 'mac' : 'linux', exe);
}

function getToken() {
  try {
    const t = fs.readFileSync(tokenFile(), 'utf8').trim();
    if (t.length >= 32) return t;
  } catch {}
  const t = crypto.randomBytes(24).toString('hex');
  fs.mkdirSync(dataDir(), { recursive: true });
  fs.writeFileSync(tokenFile(), t, { mode: 0o600 });
  return t;
}

function api(method, route, body, timeout = 4000) {
  return new Promise((resolve, reject) => {
    const req = http.request({
      host: '127.0.0.1', port: PORT, path: route, method, timeout,
      headers: { 'X-Veil-Token': getToken(), 'Content-Type': 'text/plain' },
    }, (res) => {
      let data = '';
      res.on('data', (c) => (data += c));
      res.on('end', () => {
        let json = {};
        try { json = JSON.parse(data); } catch { json = { error: data.trim() }; }
        if (res.statusCode === 403) return reject(Object.assign(new Error('forbidden'), { code: 'FORBIDDEN' }));
        if (res.statusCode >= 400) return reject(new Error(json.error || ('HTTP ' + res.statusCode)));
        resolve(json);
      });
    });
    req.on('timeout', () => req.destroy(new Error('timeout')));
    req.on('error', reject);
    if (body) req.write(body);
    req.end();
  });
}

async function helperAlive() {
  try { await api('GET', '/status', null, 1500); return true; } catch { return false; }
}

function sleep(ms) { return new Promise((r) => setTimeout(r, ms)); }

async function startHelper() {
  if (await helperAlive()) return true;
  if (helperStarting) return helperStarting;
  helperStarting = (async () => {
    const exe = helperPath();
    if (!fs.existsSync(exe)) throw new Error('The VPN helper is missing: ' + exe);
    getToken();
    const args = ['serve', '--port', String(PORT), '--token-file', tokenFile(), '--idle-exit', '45s'];
    if (isMac) {
      const q = (s) => "'" + s.replace(/'/g, "'\\''") + "'";
      const cmd = [exe, ...args].map(q).join(' ') + ' >/dev/null 2>&1 &';
      const script = `do shell script ${JSON.stringify(cmd)} with administrator privileges with prompt "Veil needs your password to create the VPN connection."`;
      await new Promise((resolve, reject) => {
        execFile('osascript', ['-e', script], (err) => (err ? reject(new Error('Permission was not given.')) : resolve()));
      });
    } else if (isWin) {
      const p = spawn(exe, args, { detached: true, stdio: 'ignore', windowsHide: true });
      p.unref();
    } else {
      const runner = process.getuid && process.getuid() === 0 ? exe : 'pkexec';
      const p = spawn(runner, runner === exe ? args : [exe, ...args], { detached: true, stdio: 'ignore' });
      p.unref();
    }
    for (let i = 0; i < 40; i++) {
      if (await helperAlive()) return true;
      await sleep(250);
    }
    throw new Error('The VPN helper did not start.');
  })();
  try { return await helperStarting; } finally { helperStarting = null; }
}

// ---------- window ----------
function iconPath() {
  return path.join(__dirname, 'assets', isWin ? 'icon.ico' : 'icon.png');
}

function createWindow() {
  win = new BrowserWindow({
    width: 420, height: 720, minWidth: 380, minHeight: 640,
    backgroundColor: '#0b0d14', title: 'Veil',
    icon: iconPath(),
    titleBarStyle: isMac ? 'hiddenInset' : 'default',
    autoHideMenuBar: true,
    webPreferences: { preload: path.join(__dirname, 'preload.js'), contextIsolation: true, sandbox: true },
  });
  win.loadFile(path.join(__dirname, 'renderer', 'index.html'));
  win.webContents.setWindowOpenHandler(({ url }) => { shell.openExternal(url); return { action: 'deny' }; });
  win.on('close', (e) => {
    if (!quitting) { e.preventDefault(); win.hide(); if (isMac) app.dock.hide(); }
  });
}

function showWindow() {
  if (!win) createWindow();
  if (isMac) app.dock.show();
  win.show();
  win.focus();
}

function trayImage(on) {
  const file = path.join(__dirname, 'assets', on ? 'tray-on.png' : 'tray-off.png');
  const img = nativeImage.createFromPath(file);
  if (isMac) img.setTemplateImage(false);
  return img.resize({ width: 18, height: 18 });
}

function updateTray() {
  if (!tray) return;
  const on = lastState === 'connected' || lastState === 'connecting';
  tray.setImage(trayImage(lastState === 'connected'));
  tray.setToolTip('Veil: ' + (lastState === 'connected' ? 'Connected' : lastState === 'connecting' ? 'Connecting…' : 'Off'));
  tray.setContextMenu(Menu.buildFromTemplate([
    { label: 'Open Veil', click: showWindow },
    { type: 'separator' },
    on ? { label: 'Disconnect', click: () => disconnect() } : { label: 'Connect', click: () => connect(loadSettings().selected) },
    { type: 'separator' },
    { label: 'Quit Veil', click: () => quitApp() },
  ]));
}

async function connect(id) {
  const list = loadServers();
  const s = list.find((x) => x.id === id) || list[0];
  if (!s) throw new Error('Add a server first.');
  const settings = loadSettings();
  settings.selected = s.id;
  saveSettings(settings);
  await startHelper();
  lastState = 'connecting';
  updateTray();
  try {
    return await api('POST', '/up', unseal(s.config), 15000);
  } catch (e) {
    lastState = 'disconnected';
    updateTray();
    throw e;
  }
}

async function disconnect() {
  try { await api('POST', '/down'); } catch {}
  lastState = 'disconnected';
  updateTray();
}

async function quitApp() {
  quitting = true;
  try { await api('POST', '/quit', null, 3000); } catch {}
  app.quit();
}

// ---------- IPC ----------
function newId() { return crypto.randomBytes(6).toString('hex'); }

ipcMain.handle('servers:list', () => loadServers().map(publicServer));
ipcMain.handle('servers:add', (_e, { name, config }) => {
  const err = validateConfig(config);
  if (err) throw new Error(err);
  const list = loadServers();
  const s = { id: newId(), name: (name || '').trim() || 'Server ' + (list.length + 1), config: seal(config.trim() + '\n'), added: Date.now() };
  list.push(s);
  saveServers(list);
  const settings = loadSettings();
  if (!settings.selected) { settings.selected = s.id; saveSettings(settings); }
  return publicServer(s);
});
ipcMain.handle('servers:rename', (_e, { id, name }) => {
  const list = loadServers();
  const s = list.find((x) => x.id === id);
  if (s && name.trim()) { s.name = name.trim(); saveServers(list); }
  return loadServers().map(publicServer);
});
ipcMain.handle('servers:remove', (_e, id) => {
  saveServers(loadServers().filter((x) => x.id !== id));
  const settings = loadSettings();
  if (settings.selected === id) { settings.selected = (loadServers()[0] || {}).id || null; saveSettings(settings); }
  return loadServers().map(publicServer);
});
ipcMain.handle('servers:openFile', async () => {
  const r = await dialog.showOpenDialog(win, {
    title: 'Choose a WireGuard config or QR code',
    filters: [{ name: 'Config or QR image', extensions: ['conf', 'txt', 'png', 'jpg', 'jpeg'] }],
    properties: ['openFile'],
  });
  if (r.canceled || !r.filePaths[0]) return null;
  const file = r.filePaths[0];
  const ext = path.extname(file).toLowerCase();
  const base = path.basename(file, ext);
  if (['.png', '.jpg', '.jpeg'].includes(ext)) {
    return { kind: 'image', name: base, dataUrl: 'data:image/' + (ext === '.png' ? 'png' : 'jpeg') + ';base64,' + fs.readFileSync(file).toString('base64') };
  }
  return { kind: 'text', name: base, text: fs.readFileSync(file, 'utf8') };
});
ipcMain.handle('settings:get', () => {
  const s = loadSettings();
  return { language: s.language, selected: s.selected, locale: app.getLocale(), totalRx: s.totalRx, totalTx: s.totalTx, version: app.getVersion(), platform: process.platform };
});
ipcMain.handle('settings:set', (_e, patch) => {
  const s = Object.assign(loadSettings(), patch || {});
  saveSettings(s);
  return s;
});
ipcMain.handle('vpn:status', async () => {
  try {
    const st = await api('GET', '/status', null, 1500);
    if (st.state !== lastState) { lastState = st.state; updateTray(); }
    return st;
  } catch (e) {
    if (lastState !== 'disconnected') { lastState = 'disconnected'; updateTray(); }
    return { state: 'disconnected', helper: false };
  }
});
ipcMain.handle('vpn:connect', async (_e, id) => {
  try { return { ok: true, status: await connect(id) }; } catch (e) { return { ok: false, error: e.message }; }
});
ipcMain.handle('vpn:disconnect', async () => { await disconnect(); return { ok: true }; });
ipcMain.handle('usage:add', (_e, { rx, tx }) => {
  const s = loadSettings();
  s.totalRx = (s.totalRx || 0) + Math.max(0, rx | 0);
  s.totalTx = (s.totalTx || 0) + Math.max(0, tx | 0);
  saveSettings(s);
  return { totalRx: s.totalRx, totalTx: s.totalTx };
});

// ---------- app ----------
app.whenReady().then(async () => {
  app.setAppUserModelId('com.santanarko.veil');
  createWindow();
  tray = new Tray(trayImage(false));
  tray.on('click', showWindow);
  updateTray();
  if (process.argv.includes('--selftest')) {
    // used by CI: open the window, list servers and quit
    setTimeout(() => { console.log('VEIL_SELFTEST ok servers=' + loadServers().length); quitting = true; app.quit(); }, 3000);
  }
});

app.on('activate', showWindow);
app.on('before-quit', () => { quitting = true; });
app.on('window-all-closed', (e) => { /* stay in the tray */ });
