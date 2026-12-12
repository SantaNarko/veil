const TOKEN = document.querySelector('meta[name="veil-token"]').content;
const $ = (id) => document.getElementById(id);

const LT = {
  'Settings': 'Nustatymai', 'Status': 'Būsena', 'Devices online': 'Prisijungę įrenginiai', 'Data': 'Duomenys', 'Address': 'Adresas',
  'Devices': 'Įrenginiai', 'Add device': 'Pridėti įrenginį', 'Name': 'Pavadinimas', 'VPN address': 'VPN adresas', 'Last seen': 'Paskutinį kartą',
  'footer': 'Telefonai ir kompiuteriai jungiasi per Veil programėlę (Android, Windows, Mac) arba nemokamą WireGuard programėlę (iPhone). Laikyk šį kompiuterį įjungtą ir prijungtą prie interneto.',
  'Add a device': 'Pridėti įrenginį', 'addHint': 'Duok pavadinimą, kurį atpažinsi, pvz. „Vakario telefonas“.', 'Cancel': 'Atšaukti', 'Create': 'Sukurti',
  'qrHint': 'Atidaryk Veil programėlę (arba WireGuard iPhone), pasirink „Pridėti serverį“ ir nuskenuok šį kodą. Kompiuteryje atsisiųsk failą ir atidaryk jį Veil programoje.',
  'Copy text': 'Kopijuoti tekstą', 'Download .conf': 'Atsisiųsti .conf', 'Done': 'Baigta', 'Start with Windows': 'Paleisti kartu su Windows',
  'autostartHint': 'Veil Server tyliai pasileis, kai prisijungsi prie Windows.', 'Open the port automatically (UPnP)': 'Atidaryti portą automatiškai (UPnP)',
  'upnpHint': 'Paprašo routerio nukreipti VPN portą į šį kompiuterį.', 'Server address for devices': 'Serverio adresas įrenginiams',
  'hostHint': 'Palik tuščią, kad būtų naudojamas tavo viešas IP. Čia gali įrašyti dinaminio DNS vardą.', 'Stop server': 'Sustabdyti serverį', 'Save': 'Išsaugoti',
  'Running': 'Veikia', 'online': 'prisijungęs', 'never': 'niekada', 'just now': 'ką tik', 'min ago': 'min. prieš', 'h ago': 'val. prieš', 'Show QR': 'Rodyti QR',
  'Remove': 'Pašalinti', 'Pause': 'Pristabdyti', 'Resume': 'Įjungti', 'paused': 'pristabdyta', 'noDevices': 'Įrenginių dar nėra. Spausk „Pridėti įrenginį“.',
  'Copied': 'Nukopijuota', 'Saved': 'Išsaugota', 'confirmRemove': 'Pašalinti šį įrenginį? Jis nebegalės prisijungti.', 'confirmQuit': 'Sustabdyti VPN serverį? Visi įrenginiai atsijungs.',
  'Stopped': 'Sustabdyta. Galima uždaryti šį langą.', 'Server stopped': 'Serveris sustabdytas',
  'upnpOk': 'Routeris automatiškai atidarė portą', 'upnpOkText': 'Įrenginiai gali prisijungti iš bet kur adresu',
  'portTitle': 'Routeryje reikia atidaryti portą', 'portIntro': 'Routeris automatiškai neatidarė porto. Padaryk tai vieną kartą:',
  'portStep1': 'Atidaryk routerio puslapį', 'portStep2': 'Rask „Port Forwarding“ arba „NAT“ (Zyxel: Network Setting → NAT).',
  'portStep3': 'Pridėk taisyklę: protokolas UDP, išorinis ir vidinis portas', 'portStep4': 'vidinis IP (šis kompiuteris)', 'portStep5': 'Išsaugok. Tada telefone išjunk Wi-Fi ir pabandyk prisijungti per mobilųjį internetą.',
  'noIp': 'Nepavyko nustatyti viešo IP. Patikrink interneto ryšį.', 'uptime': 'veikia nuo', 'version': 'versija', 'updateAvail': 'Yra nauja versija', 'updateBtn': 'Atnaujinti', 'updating': 'Atnaujinama… serveris tuoj vėl veiks', 'updateFail': 'Atnaujinti nepavyko', 'updatePage': 'Atsisiųsti',
  'Ad blocker': 'Reklamų blokatorius', 'ads and trackers blocked': 'užblokuota reklamų ir sekiklių', 'Block lists': 'Blokavimo sąrašai', 'Update lists now': 'Atnaujinti sąrašus dabar',
  'Add a list…': 'Pridėti sąrašą…', 'Most blocked': 'Dažniausiai blokuojama', 'Always allow (one site per line)': 'Visada leisti (po vieną svetainę eilutėje)',
  'Always block (one site per line)': 'Visada blokuoti (po vieną svetainę eilutėje)', 'Save lists': 'Išsaugoti sąrašus', 'abOn': 'Įjungtas visiems įrenginiams', 'abOff': 'Išjungtas',
  'abSub': 'blokuojamų adresų', 'abLoading': 'atsisiunčiami sąrašai…', 'names': 'adresų', 'updated': 'atnaujinta', 'nothingYet': 'Kol kas nieko neužblokuota.',
  'Ads': 'Blokuoti reklamas', 'Usage': 'Duomenys', 'Activity': 'Veikla', 'usageInfo': 'Per 30 dienų', 'received': 'gauta', 'sent': 'išsiųsta', 'today': 'šiandien', 'total': 'iš viso',
  'actHint': 'Paskutinės svetainės, kurias įrenginys bandė pasiekti. Raudonos – užblokuotos.', 'blocked': 'užblokuota', 'listUrl': 'Sąrašo adresas (hosts arba domenų sąrašas):',
  'adsOffFor': 'Reklamų blokavimas išjungtas šiam įrenginiui',
};
let lang = (localStorage.getItem('lang') || (navigator.language || '').slice(0, 2)) === 'lt' ? 'lt' : 'en';
const t = (k) => (lang === 'lt' ? LT[k] : null) || ({
  footer: 'Phones and computers connect with the Veil app (Android, Windows, Mac) or the free WireGuard app (iPhone). Keep this computer on and connected to the internet.',
  addHint: 'Give it a name you will recognise, for example “Vakaris phone”.', qrHint: 'Open the Veil app (or WireGuard on iPhone), choose “Add a server”, then scan this code. On a computer, download the file and open it in Veil.',
  autostartHint: 'Veil Server starts quietly when you log in.', upnpHint: 'Asks your router to forward the VPN port to this computer.',
  hostHint: 'Leave empty to use your public IP automatically. You can put a dynamic DNS name here.', online: 'online', never: 'never', 'just now': 'just now',
  'min ago': 'min ago', 'h ago': 'h ago', noDevices: 'No devices yet. Press “Add device”.', confirmRemove: 'Remove this device? It will not be able to connect any more.',
  confirmQuit: 'Stop the VPN server? All devices will disconnect.', Stopped: 'Stopped. You can close this window.',
  upnpOk: 'Your router opened the port automatically', upnpOkText: 'Devices can connect from anywhere at',
  portTitle: 'Open a port on your router', portIntro: 'Your router did not open the port automatically. Do this once:',
  portStep1: 'Open your router page', portStep2: 'Find “Port Forwarding” or “NAT” (Zyxel: Network Setting → NAT).',
  portStep3: 'Add a rule: protocol UDP, external and internal port', portStep4: 'internal IP (this computer)', portStep5: 'Save. Then turn off Wi-Fi on your phone and try to connect over mobile data.',
  noIp: 'Could not find your public IP. Check the internet connection.', uptime: 'running since', version: 'version', updateAvail: 'A new version is available', updateBtn: 'Update', updating: 'Updating… the server is back in a moment', updateFail: 'The update failed', updatePage: 'Download',
  abOn: 'On for all devices', abOff: 'Off', abSub: 'blocked addresses', abLoading: 'downloading lists…', names: 'names', updated: 'updated', nothingYet: 'Nothing blocked yet.',
  usageInfo: 'Last 30 days', actHint: 'The latest sites this device looked up. Red ones were blocked.', listUrl: 'List address (hosts file or a list of domains):',
  adsOffFor: 'Ad blocking is off for this device',
}[k]) || k;

function applyLang() {
  document.documentElement.lang = lang;
  $('langBtn').textContent = lang === 'lt' ? 'EN' : 'LT';
  document.querySelectorAll('[data-t]').forEach((el) => (el.textContent = t(el.dataset.t)));
  refresh();
}
$('langBtn').onclick = () => { lang = lang === 'lt' ? 'en' : 'lt'; localStorage.setItem('lang', lang); applyLang(); };

async function api(path, body) {
  const r = await fetch(path, { method: body ? 'POST' : 'GET', headers: { 'X-Veil-Token': TOKEN, 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
  if (!r.ok) throw new Error(await r.text());
  const ct = r.headers.get('Content-Type') || '';
  return ct.includes('json') ? r.json() : r.text();
}
const authedUrl = async (path) => URL.createObjectURL(await (await fetch(path, { headers: { 'X-Veil-Token': TOKEN } })).blob());

function bytes(n) { const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0; while (n >= 1024 && i < 4) { n /= 1024; i++; } return (i ? n.toFixed(n < 10 ? 1 : 0) : n) + ' ' + u[i]; }
function ago(sec) {
  if (!sec) return t('never');
  const d = Date.now() / 1000 - sec;
  if (d < 90) return t('just now');
  if (d < 3600) return Math.round(d / 60) + ' ' + t('min ago');
  if (d < 86400 * 2) return Math.round(d / 3600) + ' ' + t('h ago');
  return new Date(sec * 1000).toLocaleDateString(lang === 'lt' ? 'lt-LT' : undefined);
}
function toast(m) { const el = $('toast'); el.textContent = m; el.style.display = 'block'; clearTimeout(toast.t); toast.t = setTimeout(() => (el.style.display = 'none'), 2200); }
const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));

let last = null;
async function refresh() {
  let s;
  try { s = await api('/api/status'); } catch { $('stState').innerHTML = `<span class="dot bad"></span>${t('Server stopped')}`; return; }
  last = s;
  $('subline').textContent = `${t('version')} ${s.version} · ${t('uptime')} ${new Date(s.since * 1000).toLocaleString(lang === 'lt' ? 'lt-LT' : undefined)}`;
  $('stState').innerHTML = `<span class="dot on"></span>${t('Running')}`;
  $('stOnline').textContent = `${s.online} / ${s.peers.length}`;
  $('stData').textContent = bytes(s.rx + s.tx);
  $('stAddr').textContent = s.host ? `${s.host}:${s.port}` : '–';
  const n = $('notice');
  if (!s.host) n.innerHTML = `<div class="notice warn"><b>${t('noIp')}</b></div>`;
  else if (s.upnpState === 'ok') n.innerHTML = `<div class="notice ok"><b>✓ ${t('upnpOk')}</b>${t('upnpOkText')} <code>${esc(s.host)}:${s.port}</code></div>`;
  else if (s.upnpState === '' && s.upnp) n.innerHTML = '';
  else n.innerHTML = `<div class="notice warn"><b>${t('portTitle')}</b>${t('portIntro')}<ol>
      <li>${t('portStep1')} <code>http://192.168.1.1</code></li><li>${t('portStep2')}</li>
      <li>${t('portStep3')} <code>${s.port}</code>, ${t('portStep4')} <code>${esc(s.lanIP || '?')}</code></li><li>${t('portStep5')}</li></ol></div>`;
  const tb = $('peers');
  if (!s.peers.length) { tb.innerHTML = `<tr><td colspan="5" class="empty">${t('noDevices')}</td></tr>`; return; }
  tb.innerHTML = s.peers.map((p) => `<tr>
    <td><span class="dot ${p.online ? 'on' : ''}"></span>${esc(p.name)}${p.enabled ? '' : ` <span class="hint">(${t('paused')})</span>`}</td>
    <td class="hide-sm"><code>${p.address}</code></td>
    <td>${p.online ? t('online') : ago(p.handshake)}</td>
    <td class="hide-sm">${bytes(p.totalRx + p.totalTx)}<div class="hint">${t('today')} ${bytes(p.today[0] + p.today[1])}</div></td>
    <td class="actions">
      <span class="adsw" title="${t('Ad blocker')}">${t('Ads')}<label class="switch"><input type="checkbox" data-ad="${p.publicKey}" ${p.adBlock ? 'checked' : ''} ${s.adBlock ? '' : 'disabled'}><span></span></label></span>
      <button class="btn mini" data-usage="${p.publicKey}">${t('Usage')}</button>
      <button class="btn mini" data-act="${p.publicKey}">${t('Activity')}</button>
      <button class="btn" data-qr="${p.publicKey}">${t('Show QR')}</button>
      <button class="btn" data-toggle="${p.publicKey}" data-en="${p.enabled}">${p.enabled ? t('Pause') : t('Resume')}</button>
      <button class="btn danger" data-rm="${p.publicKey}">${t('Remove')}</button>
    </td></tr>`).join('');
}

document.addEventListener('click', async (e) => {
  const b = e.target.closest('button,a');
  if (!b) return;
  if (b.dataset.qr) return showQR(b.dataset.qr);
  if (b.dataset.usage) return showUsage(b.dataset.usage);
  if (b.dataset.act) return showActivity(b.dataset.act);
  if (b.dataset.rm) { if (confirm(t('confirmRemove'))) { await api('/api/peers/remove?key=' + encodeURIComponent(b.dataset.rm), {}); refresh(); } return; }
  if (b.dataset.toggle) { await api('/api/peers/update', { Key: b.dataset.toggle, Enabled: b.dataset.en !== 'true' }); refresh(); return; }
  if (b.hasAttribute('data-close')) document.querySelectorAll('.modal').forEach((m) => m.classList.remove('on'));
});
document.querySelectorAll('.modal').forEach((m) => m.addEventListener('mousedown', (e) => { if (e.target === m) m.classList.remove('on'); }));

$('addBtn').onclick = () => { $('newName').value = ''; $('addModal').classList.add('on'); setTimeout(() => $('newName').focus(), 50); };
$('newName').onkeydown = (e) => { if (e.key === 'Enter') $('createBtn').click(); };
$('createBtn').onclick = async () => {
  const r = await api('/api/peers/add', { Name: $('newName').value });
  $('addModal').classList.remove('on');
  await refresh();
  showQR(r.publicKey);
};

async function showQR(key) {
  const p = last.peers.find((x) => x.publicKey === key);
  $('qrTitle').textContent = p ? p.name : '';
  const q = '/api/peers/config?key=' + encodeURIComponent(key);
  $('qrImg').src = await authedUrl(q + '&format=qr');
  $('dlBtn').href = await authedUrl(q + '&download=1');
  $('dlBtn').download = (p ? p.name : 'veil').replace(/[^\w -]/g, '') + '.conf';
  $('copyBtn').onclick = async () => { await navigator.clipboard.writeText(await api(q)); toast(t('Copied')); };
  $('qrModal').classList.add('on');
}

$('settingsBtn').onclick = () => {
  if (!last) return;
  $('setAutostart').checked = last.autostart;
  $('setAutostart').closest('.setting').style.display = last.platform === 'windows' ? '' : 'none';
  $('setUpnp').checked = last.upnp;
  $('setHost').value = last.autoHost ? '' : last.publicHost;
  $('setModal').classList.add('on');
};
$('saveSet').onclick = async () => {
  const host = $('setHost').value.trim();
  const body = { UPnP: $('setUpnp').checked, PublicHost: host, AutoHost: host === '' };
  if (last.platform === 'windows') body.Autostart = $('setAutostart').checked;
  await api('/api/settings', body);
  $('setModal').classList.remove('on');
  toast(t('Saved'));
  setTimeout(refresh, 600);
};
$('quitBtn').onclick = async () => {
  if (!confirm(t('confirmQuit'))) return;
  await api('/api/quit', {});
  document.body.innerHTML = `<div class="wrap"><h1 style="margin-top:80px;text-align:center">${t('Stopped')}</h1></div>`;
};

document.addEventListener('change', async (e) => {
  const k = e.target.dataset && e.target.dataset.ad;
  if (!k) return;
  await api('/api/peers/update', { Key: k, AdBlock: e.target.checked });
  if (!e.target.checked) toast(t('adsOffFor'));
  refresh();
});

// ---- ad blocker
let abDirty = false;
async function refreshAds(force) {
  let a;
  try { a = await api('/api/adblock'); } catch { return; }
  $('abOn').checked = a.enabled;
  $('abState').textContent = a.enabled ? t('abOn') : t('abOff');
  $('abSub').textContent = a.loading ? t('abLoading') : `${a.total.toLocaleString()} ${t('abSub')}`;
  $('abBlocked').textContent = a.blocked.toLocaleString();
  $('abLists').innerHTML = a.lists.map((l) => `<div class="ab-item"><label class="switch"><input type="checkbox" data-list="${esc(l.url)}" ${l.on ? 'checked' : ''}><span></span></label>
    <div class="grow"><b>${esc(l.name)}</b><small>${l.on ? (l.error ? `<span class="err">${esc(l.error)}</span>` : `${(l.count || 0).toLocaleString()} ${t('names')} · ${t('updated')} ${l.updated ? new Date(l.updated * 1000).toLocaleDateString(lang === 'lt' ? 'lt-LT' : undefined) : '–'}`) : esc(l.url)}</small></div></div>`).join('');
  $('abTop').innerHTML = a.top.length ? a.top.map((x) => `<li><code>${esc(x.name)}</code><span>${x.count}</span></li>`).join('') : `<li class="hint">${t('nothingYet')}</li>`;
  if (!abDirty || force) { $('abAllow').value = (a.allow || []).join('\n'); $('abDeny').value = (a.deny || []).join('\n'); abDirty = false; }
}
$('abAllow').oninput = $('abDeny').oninput = () => (abDirty = true);
$('abOn').onchange = async () => { await api('/api/adblock', { Enabled: $('abOn').checked }); refreshAds(); refresh(); };
$('abLists').addEventListener('change', async (e) => {
  if (!e.target.dataset.list) return;
  const lists = [...document.querySelectorAll('[data-list]')].map((x) => ({ url: x.dataset.list, on: x.checked }));
  await api('/api/adblock', { Lists: lists });
  setTimeout(refreshAds, 400);
});
$('abRefresh').onclick = async () => { await api('/api/adblock/refresh', {}); toast(t('abLoading')); setTimeout(refreshAds, 1500); };
$('abAddList').onclick = async () => { const u = prompt(t('listUrl'), 'https://'); if (u && /^https?:\/\/./.test(u)) { await api('/api/adblock', { AddURL: u.trim() }); setTimeout(refreshAds, 800); } };
$('abSave').onclick = async () => {
  const lines = (id) => $(id).value.split(/[\s,]+/).map((x) => x.trim()).filter(Boolean);
  await api('/api/adblock', { Allow: lines('abAllow'), Deny: lines('abDeny') });
  abDirty = false; toast(t('Saved')); setTimeout(() => refreshAds(true), 600);
};

async function showUsage(key) {
  const u = await api('/api/usage?key=' + encodeURIComponent(key));
  $('usageTitle').textContent = `${u.name} · ${t('Usage')}`;
  const max = Math.max(1, ...u.days.map((d) => d.rx + d.tx));
  $('usageChart').innerHTML = u.days.map((d) => `<div class="b" title="${d.day}: ↓ ${bytes(d.rx)} ↑ ${bytes(d.tx)}"><div class="rx" style="height:${(d.rx / max) * 140}px"></div><div class="tx" style="height:${(d.tx / max) * 140}px"></div></div>`).join('');
  const sum = u.days.reduce((a, d) => [a[0] + d.rx, a[1] + d.tx], [0, 0]);
  $('usageInfo').innerHTML = `${t('usageInfo')}: ↓ ${t('received')} <b>${bytes(sum[0])}</b> · ↑ ${t('sent')} <b>${bytes(sum[1])}</b> &nbsp;·&nbsp; ${t('total')} ${bytes(u.totalRx + u.totalTx)}`;
  $('usageModal').classList.add('on');
}
async function showActivity(key) {
  const p = last.peers.find((x) => x.publicKey === key);
  $('actTitle').textContent = `${p ? p.name : ''} · ${t('Activity')}`;
  const a = await api('/api/activity?key=' + encodeURIComponent(key));
  $('actLog').innerHTML = a.recent.length ? a.recent.map((e) => `<div class="${e.blocked ? 'bl' : ''}"><time>${new Date(e.t * 1000).toLocaleTimeString(lang === 'lt' ? 'lt-LT' : undefined)}</time><span>${esc(e.name)}${e.blocked ? ` · ${t('blocked')}` : ''}</span></div>`).join('') : `<div class="hint">${t('nothingYet')}</div>`;
  $('actModal').classList.add('on');
}

applyLang();
refreshAds(true);
setInterval(refresh, 3000);
setInterval(refreshAds, 5000);


// ---- updates: a banner under the title when GitHub has a newer Veil Server
async function checkServerUpdate() {
  let u;
  try { u = await api('/api/update'); } catch (e) { return; }
  if (!u || !u.newer) return;
  $('updateText').textContent = `${t('updateAvail')}: ${u.latest}`;
  const b = $('updateBtn');
  b.textContent = u.asset ? t('updateBtn') : t('updatePage');
  b.onclick = async () => {
    if (!u.asset) { window.open(u.page, '_blank'); return; }
    b.disabled = true; b.textContent = t('updating');
    try {
      const r = await api('/api/update/install', {});
      if (!r.ok) throw new Error(r.error);
      setTimeout(() => location.reload(), 8000);
    } catch (e) { b.disabled = false; b.textContent = t('updateBtn'); alert(t('updateFail') + ': ' + e.message); }
  };
  $('updateLine').hidden = false;
}
setTimeout(checkServerUpdate, 3000);
setInterval(checkServerUpdate, 12 * 3600 * 1000);
