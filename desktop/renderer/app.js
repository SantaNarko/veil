/* Veil renderer */
const $ = (id) => document.getElementById(id);

const T = {
  en: {
    notProtected: 'Not protected', tapConnect: 'Tap to connect', connecting: 'Connecting…', reaching: 'Reaching your server',
    protected: 'Protected', noServer: 'No server yet', addFirst: 'Add a server to start',
    down: 'Download', up: 'Upload', session: 'This session', server: 'Server', servers: 'Servers', done: 'Done',
    addServer: 'Add a server', cancel: 'Cancel', addHint: 'Open a WireGuard .conf file or a QR code picture, drop it here, or paste the config text.',
    name: 'Name', config: 'Config', openFile: 'Open file or QR', save: 'Add', settings: 'Settings', language: 'Language',
    totalData: 'Data through Veil', version: 'Version', checkUpdates: 'Check for updates',
    about: 'Veil is a free, open-source VPN app built on WireGuard. Your traffic goes encrypted through your own server.',
    added: 'Server added', removed: 'Server removed', noQR: 'No QR code was found in that picture.',
    confirmRemove: 'Remove this server?', rename: 'New name', fullTunnel: 'All traffic', splitTunnel: 'Some traffic',
    noHandshake: 'The server is not answering yet. Check that it is running and the port is open.',
  },
  lt: {
    notProtected: 'Neapsaugota', tapConnect: 'Paspausk, kad prisijungtum', connecting: 'Jungiamasi…', reaching: 'Jungiamasi prie tavo serverio',
    protected: 'Apsaugota', noServer: 'Serverio dar nėra', addFirst: 'Pridėk serverį, kad pradėtum',
    down: 'Atsisiuntimas', up: 'Išsiuntimas', session: 'Šis seansas', server: 'Serveris', servers: 'Serveriai', done: 'Baigta',
    addServer: 'Pridėti serverį', cancel: 'Atšaukti', addHint: 'Atidaryk WireGuard .conf failą ar QR kodo nuotrauką, nutempk čia arba įklijuok konfigūraciją.',
    name: 'Pavadinimas', config: 'Konfigūracija', openFile: 'Atidaryti failą ar QR', save: 'Pridėti', settings: 'Nustatymai', language: 'Kalba',
    totalData: 'Duomenų per Veil', version: 'Versija', checkUpdates: 'Ieškoti atnaujinimų',
    about: 'Veil yra nemokama atviro kodo VPN programėlė, sukurta su WireGuard. Tavo duomenys šifruoti keliauja per tavo paties serverį.',
    added: 'Serveris pridėtas', removed: 'Serveris pašalintas', noQR: 'Nuotraukoje QR kodo nerasta.',
    confirmRemove: 'Pašalinti šį serverį?', rename: 'Naujas pavadinimas', fullTunnel: 'Visas srautas', splitTunnel: 'Dalis srauto',
    noHandshake: 'Serveris dar neatsako. Patikrink, ar jis įjungtas ir ar atidarytas portas.',
  },
};

let lang = 'en';
let servers = [];
let selected = null;
let state = 'disconnected';
let last = null;          // previous status sample
let sessionStart = null;
let busy = false;
let connectingSince = 0;

const t = (k) => (T[lang] && T[lang][k]) || T.en[k] || k;

function applyLanguage() {
  document.documentElement.lang = lang;
  document.querySelectorAll('[data-t]').forEach((el) => { el.textContent = t(el.dataset.t); });
  render();
}

function fmtBytes(n) {
  if (!n || n < 0) n = 0;
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i === 0 ? n : n.toFixed(n < 10 ? 1 : 0)) + ' ' + u[i];
}
const fmtSpeed = (n) => fmtBytes(n) + '/s';
function fmtTime(sec) {
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60), s = sec % 60;
  return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s).padStart(2, '0');
}

function toast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => (el.hidden = true), 2600);
}

function current() { return servers.find((s) => s.id === selected) || servers[0] || null; }

function render(status) {
  const hero = $('hero');
  hero.dataset.state = state;
  const srv = current();
  $('serverName').textContent = srv ? srv.name : t('noServer');
  $('serverHost').textContent = srv ? srv.endpoint + ' · ' + (srv.fullTunnel ? t('fullTunnel') : t('splitTunnel')) : t('addFirst');
  if (state === 'connected') {
    $('stateText').textContent = t('protected');
    const since = status && status.since ? status.since : sessionStart;
    $('subText').textContent = since ? fmtTime(Math.max(0, Math.floor(Date.now() / 1000 - since))) : '';
  } else if (state === 'connecting') {
    $('stateText').textContent = t('connecting');
    $('subText').textContent = t('reaching');
  } else {
    $('stateText').textContent = t('notProtected');
    $('subText').textContent = srv ? t('tapConnect') : t('addFirst');
  }
  $('power').setAttribute('aria-label', state === 'disconnected' ? 'Connect' : 'Disconnect');
}

function showError(msg) {
  const el = $('errorText');
  el.textContent = msg || '';
  el.hidden = !msg;
}

async function refreshServers() {
  servers = await window.veil.listServers();
  if (!servers.find((s) => s.id === selected)) selected = servers[0] ? servers[0].id : null;
  const ul = $('serverList');
  ul.innerHTML = '';
  if (!servers.length) {
    const li = document.createElement('li');
    li.className = 'empty';
    li.textContent = t('addFirst');
    ul.appendChild(li);
  }
  for (const s of servers) {
    const li = document.createElement('li');
    li.className = 'server' + (s.id === selected ? ' selected' : '');
    li.innerHTML = `<div class="radio"></div><div class="meta"><strong></strong><small></small></div>
      <button class="rename" title="Rename"><svg viewBox="0 0 24 24"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg></button>
      <button class="remove" title="Remove"><svg viewBox="0 0 24 24"><path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14H6L5 6"/></svg></button>`;
    li.querySelector('strong').textContent = s.name;
    li.querySelector('small').textContent = s.endpoint + ' · ' + s.address;
    li.addEventListener('click', async (e) => {
      if (e.target.closest('button')) return;
      const changed = selected !== s.id;
      selected = s.id;
      await window.veil.setSettings({ selected });
      await refreshServers();
      render();
      if (changed && state !== 'disconnected') { await window.veil.disconnect(); connect(); }
    });
    li.querySelector('.rename').addEventListener('click', () => {
      const strong = li.querySelector('strong');
      const input = document.createElement('input');
      input.value = s.name;
      input.placeholder = t('rename');
      strong.replaceWith(input);
      input.focus();
      input.select();
      const done = async () => { await window.veil.renameServer(s.id, input.value); await refreshServers(); render(); };
      input.addEventListener('blur', done);
      input.addEventListener('keydown', (e) => { if (e.key === 'Enter') input.blur(); if (e.key === 'Escape') { input.value = s.name; input.blur(); } });
    });
    li.querySelector('.remove').addEventListener('click', async () => {
      if (!confirm(t('confirmRemove') + '\n\n' + s.name)) return;
      if (s.id === selected && state !== 'disconnected') await window.veil.disconnect();
      await window.veil.removeServer(s.id);
      await refreshServers();
      render();
      toast(t('removed'));
    });
    ul.appendChild(li);
  }
}

async function connect() {
  if (busy) return;
  const srv = current();
  if (!srv) { openSheet('addSheet'); return; }
  busy = true;
  showError('');
  state = 'connecting';
  connectingSince = Date.now();
  render();
  const r = await window.veil.connect(srv.id);
  busy = false;
  if (!r.ok) {
    state = 'disconnected';
    render();
    showError(r.error);
  }
}

async function disconnect() {
  if (busy) return;
  busy = true;
  await window.veil.disconnect();
  busy = false;
  state = 'disconnected';
  render();
}

$('power').addEventListener('click', () => (state === 'disconnected' ? connect() : disconnect()));

// ---------- polling ----------
let lastSession = { rx: 0, tx: 0 };
async function poll() {
  const st = await window.veil.status();
  const prev = state;
  if (!busy) state = st.state === 'error' ? 'disconnected' : (st.state || 'disconnected');
  if (st.state === 'error' && st.error && prev !== 'disconnected') showError(st.error);

  if (state !== 'disconnected' && st.rx !== undefined) {
    const now = Date.now();
    if (last && last.since === st.since) {
      const dt = Math.max(0.2, (now - last.at) / 1000);
      $('down').textContent = fmtSpeed(Math.max(0, (st.rx - last.rx) / dt));
      $('up').textContent = fmtSpeed(Math.max(0, (st.tx - last.tx) / dt));
    }
    $('session').textContent = fmtBytes((st.rx || 0) + (st.tx || 0));
    last = { rx: st.rx, tx: st.tx, since: st.since, at: now };
    lastSession = { rx: st.rx, tx: st.tx };
    if (state === 'connecting' && connectingSince && Date.now() - connectingSince > 12000) showError(t('noHandshake'));
    if (state === 'connected') { connectingSince = 0; showError(''); }
  } else {
    if (prev !== 'disconnected' && (lastSession.rx || lastSession.tx)) {
      const tot = await window.veil.addUsage(lastSession.rx, lastSession.tx);
      $('totalData').textContent = fmtBytes(tot.totalRx + tot.totalTx);
      lastSession = { rx: 0, tx: 0 };
    }
    last = null;
    $('down').textContent = fmtSpeed(0);
    $('up').textContent = fmtSpeed(0);
  }
  render(st);
}

// ---------- sheets ----------
function openSheet(id) {
  document.querySelectorAll('.sheet').forEach((s) => (s.hidden = s.id !== id));
  if (id === 'addSheet') { $('addError').hidden = true; setTimeout(() => $('newName').focus(), 50); }
}
function closeSheets() { document.querySelectorAll('.sheet').forEach((s) => (s.hidden = true)); }
document.querySelectorAll('[data-close]').forEach((b) => b.addEventListener('click', closeSheets));
document.querySelectorAll('.sheet').forEach((s) => s.addEventListener('click', (e) => { if (e.target === s) closeSheets(); }));
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeSheets(); });
$('serverCard').addEventListener('click', async () => { await refreshServers(); openSheet(servers.length ? 'serversSheet' : 'addSheet'); });
$('addServerBtn').addEventListener('click', () => openSheet('addSheet'));
$('openSettings').addEventListener('click', () => openSheet('settingsSheet'));

function decodeQR(dataUrl) {
  return new Promise((resolve) => {
    const img = new Image();
    img.onload = () => {
      const c = $('qrCanvas');
      const scale = Math.min(1, 1600 / Math.max(img.width, img.height));
      c.width = Math.round(img.width * scale);
      c.height = Math.round(img.height * scale);
      const ctx = c.getContext('2d');
      ctx.drawImage(img, 0, 0, c.width, c.height);
      const data = ctx.getImageData(0, 0, c.width, c.height);
      const code = window.jsQR(data.data, c.width, c.height, { inversionAttempts: 'attemptBoth' });
      resolve(code ? code.data : null);
    };
    img.onerror = () => resolve(null);
    img.src = dataUrl;
  });
}

async function takeInput(item) {
  if (!item) return;
  let text = item.text;
  if (item.kind === 'image') {
    text = await decodeQR(item.dataUrl);
    if (!text) { const e = $('addError'); e.textContent = t('noQR'); e.hidden = false; return; }
  }
  $('newConfig').value = (text || '').trim();
  if (!$('newName').value && item.name) $('newName').value = item.name;
}

$('openFileBtn').addEventListener('click', async () => takeInput(await window.veil.openFile()));
$('saveServerBtn').addEventListener('click', async () => {
  const err = $('addError');
  try {
    const s = await window.veil.addServer($('newName').value, $('newConfig').value);
    $('newName').value = '';
    $('newConfig').value = '';
    selected = s.id;
    await window.veil.setSettings({ selected });
    await refreshServers();
    closeSheets();
    render();
    toast(t('added'));
  } catch (e) {
    err.textContent = String(e.message || e).replace(/^Error invoking remote method '[^']+': (Error: )?/, '');
    err.hidden = false;
  }
});

// drag and drop / paste of configs and QR pictures
function fileToItem(file) {
  return new Promise((resolve) => {
    const r = new FileReader();
    const name = file.name.replace(/\.[^.]+$/, '');
    if (file.type.startsWith('image/')) { r.onload = () => resolve({ kind: 'image', name, dataUrl: r.result }); r.readAsDataURL(file); }
    else { r.onload = () => resolve({ kind: 'text', name, text: r.result }); r.readAsText(file); }
  });
}
document.addEventListener('dragover', (e) => { e.preventDefault(); document.body.classList.add('dropping'); });
document.addEventListener('dragleave', (e) => { if (!e.relatedTarget) document.body.classList.remove('dropping'); });
document.addEventListener('drop', async (e) => {
  e.preventDefault();
  document.body.classList.remove('dropping');
  const f = e.dataTransfer.files[0];
  if (!f) return;
  openSheet('addSheet');
  takeInput(await fileToItem(f));
});
document.addEventListener('paste', async (e) => {
  const img = [...e.clipboardData.items].find((i) => i.type.startsWith('image/'));
  if (img) { e.preventDefault(); openSheet('addSheet'); takeInput(await fileToItem(img.getAsFile())); return; }
  const txt = e.clipboardData.getData('text');
  if ($('addSheet').hidden && /\[Interface\]/i.test(txt)) { e.preventDefault(); openSheet('addSheet'); takeInput({ kind: 'text', text: txt }); }
});

$('langSelect').addEventListener('change', async () => {
  const v = $('langSelect').value;
  await window.veil.setSettings({ language: v });
  lang = v === 'auto' ? autoLang : v;
  applyLanguage();
});

let autoLang = 'en';
(async function init() {
  const s = await window.veil.getSettings();
  autoLang = (s.locale || '').toLowerCase().startsWith('lt') ? 'lt' : 'en';
  lang = s.language === 'auto' ? autoLang : s.language;
  selected = s.selected;
  $('langSelect').value = s.language;
  $('version').textContent = s.version;
  $('checkUpdates').onclick = () => veil.checkUpdates();
  $('totalData').textContent = fmtBytes((s.totalRx || 0) + (s.totalTx || 0));
  if (s.platform === 'darwin') document.body.classList.add('mac');
  await refreshServers();
  applyLanguage();
  poll();
  setInterval(poll, 1000);
})();
