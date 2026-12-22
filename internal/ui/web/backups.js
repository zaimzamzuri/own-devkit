'use strict';
// Backups and Publish, for OWN DevKit's window (app.js holds the rest:
// h, api, act, task, follow, toggle, modal, toast, S).

const B = { state: null, servers: null, pub: {}, keep: null };

function ago(iso) {
  if (!iso) return 'never';
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 90) return 'just now';
  if (s < 5400) return `${Math.round(s / 60)} min ago`;
  if (s < 129600) return `${Math.round(s / 3600)} h ago`;
  return new Date(iso).toLocaleDateString();
}
const when = (iso) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
const size = (b) => b >= 1 << 30 ? `${(b / (1 << 30)).toFixed(1)} GB` : b >= 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : b >= 1024 ? `${Math.round(b / 1024)} KB` : `${Math.max(0, b)} bytes`;
const plural = (n, one, many) => `${n} ${n === 1 ? one : (many || one + 's')}`;
const everyText = (m) => m === 1440 ? 'once a day' : m === 60 ? 'every hour' : m < 60 ? `every ${m} minutes` : `every ${m / 60} hours`;
function keepText(k) {
  if (k.all) return 'every backup, forever';
  const parts = [];
  if (k.hours) parts.push(`every backup for ${plural(k.hours, 'hour')}`);
  if (k.days) parts.push(`one a day for ${plural(k.days, 'day')}`);
  if (k.weeks) parts.push(`one a week for ${plural(k.weeks, 'week')}`);
  if (k.months) parts.push(`one a month for ${plural(k.months, 'month')}`);
  if (k.years) parts.push(`one a year for ${plural(k.years, 'year')}`);
  return parts.join(', ');
}

async function loadBackups() {
  if (B.loading) return;
  B.loading = true;
  try { B.state = await api('GET', '/api/backup'); } catch (e) { B.state = { error: e.message, snapshots: [] }; }
  B.loading = false; B.at = Date.now();
  if (S.view === 'backups') render(); else if (S.sel && S.tab === 'history') drawSheet();
}

function backupNow() {
  task(api('POST', '/api/backup/run', {}), 'Backing up', 'Backed up').then(loadBackups);
}

function showPassword() {
  api('GET', '/api/backup/password').then((r) => {
    modal([h('h3', {}, 'The backups\' password'),
      h('p', { class: 'small muted' }, 'Everything in the backups, databases too, is encrypted with it. OWN DevKit keeps it in the kit; write it down somewhere else too, because if the kit is lost, only this password opens the backups.'),
      h('p', { class: 'mono', style: { fontSize: '20px', letterSpacing: '.04em', userSelect: 'all', margin: '14px 0' } }, r.password),
      h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: () => navigator.clipboard.writeText(r.password).then(() => toast('Copied')) }, 'Copy'))]);
  }).catch((e) => toast(e.message));
}

function setPassword(on) {
  const msg = on
    ? 'Give the backups a password? Everything in them, the ones made already too, gets locked with it, and only it opens them. OWN DevKit keeps it and shows it to you, to write down.'
    : 'Take the password off? Then anyone who has the backups\' drive can open them, with OWN DevKit or restic, and there\'s no password to lose. The backups made already stay, and open without one from now on.';
  if (!confirm(msg)) { render(); return; }
  task(api('POST', '/api/backup/password', { on }), on ? 'Giving the backups a password' : 'Taking the password off', on ? 'The backups have a password' : 'The backups have no password')
    .then(() => { loadBackups(); if (on) showPassword(); });
}

function backupsPage() {
  const st = B.state;
  if (!st) { loadBackups(); return [h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, 'Backups'))), h('p', { class: 'muted' }, 'Loading…')]; }
  const snaps = st.snapshots || [];
  const head = h('div', { class: 'page-head' },
    h('div', {}, h('h1', {}, 'Backups'), h('p', {}, `Every project and its database, ${st.auto ? everyText(st.every) + ` while OWN DevKit runs, in the ${tray()} too` : 'when you press Back up now'}. Each backup is complete, yet a file that didn't change is never stored again, so months of history stay small.`)),
    h('div', { class: 'row' }, st.dest && !st.kind ? h('button', { class: 'btn icon', title: 'Their folder', 'aria-label': 'Show their folder', onclick: () => act(api('POST', '/api/open', { what: 'backups' })) }, ico('folder', 15)) : null,
      h('button', { class: 'btn primary', disabled: !st.configured || st.busy, onclick: backupNow }, st.busy ? 'Backing up…' : 'Back up now')));

  const where = wherePanel(st);

  // how often, and how long: the keep fields are a draft until Save
  const k = B.keep || st.keep;
  const every = h('select', { 'aria-label': 'How often' }, (st.intervals || [60]).map((m) => h('option', { value: m, selected: m === st.every }, everyText(m))));
  every.addEventListener('change', () => act(api('POST', '/api/backup/settings', { every: +every.value }), `Backing up ${everyText(+every.value)}`).then(loadBackups));
  const save = h('button', { class: 'btn', disabled: !B.keep, onclick: () => act(api('POST', '/api/backup/settings', { keep: B.keep }), 'Saved: the next backup thins out the old ones by it').then(() => { B.keep = null; loadBackups(); }) }, 'Save');
  const num = (key, label, unit, max) => {
    const inp = h('input', { type: 'number', min: 0, max, value: k[key] || 0, disabled: k.all, 'aria-label': `${label}, for how many ${unit}` });
    inp.addEventListener('input', () => { B.keep = { ...k, ...(B.keep || {}), [key]: Math.max(0, Math.min(max, parseInt(inp.value || '0', 10) || 0)) }; save.disabled = false; });
    return h('div', { class: 'keepf' }, h('label', {}, label), h('div', { class: 'unit' }, inp, h('span', { class: 'small muted' }, unit)));
  };
  const schedule = h('section', { class: 'panel' },
    h('h2', {}, 'How often, and for how long'),
    h('div', { class: 'row' }, toggle(!!st.auto, 'Back up automatically', (on) => act(api('POST', '/api/backup/settings', { auto: on }), on ? `Backing up ${everyText(st.every)}` : 'Automatic backups are off').then(loadBackups)),
      every, h('span', { class: 'small muted' }, `while OWN DevKit runs, in the ${tray()} too`), h('span', { class: 'small muted', style: { marginLeft: 'auto' } }, `Last backup: ${ago(st.last)}`)),
    h('h3', { class: 'sub' }, 'Keep'),
    h('div', { class: 'keep' }, num('hours', 'Every backup', 'hours', 8784), num('days', 'One a day', 'days', 3660), num('weeks', 'One a week', 'weeks', 520), num('months', 'One a month', 'months', 1200), num('years', 'One a year', 'years', 100)),
    h('div', { class: 'row' }, toggle(!!k.all, 'Keep every backup, forever', (on) => { B.keep = { ...k, all: on }; render(); }),
      h('span', { style: { marginLeft: 'auto' } }), B.keep || !k.all && JSON.stringify(k) !== JSON.stringify(st.defaultKeep) ? h('button', { class: 'link', onclick: () => { B.keep = { ...st.defaultKeep }; render(); } }, 'Back to the usual') : null, save),
    h('p', { class: 'small dim', style: { marginBottom: 0 } }, 'Older backups are thinned out once a day, after a backup; what\'s kept counts back from each project\'s newest backup. Left out of every backup, because a project gets them back by itself: node_modules, vendor, .venv and build caches.'));

  const lock = h('section', { class: 'panel' },
    h('h2', {}, 'Password'),
    h('div', { class: 'row' }, toggle(!st.noPassword, 'Lock the backups with a password', setPassword),
      !st.noPassword && st.configured ? h('button', { class: 'btn sm', style: { marginLeft: 'auto' }, onclick: showPassword }, 'Show the password') : null),
    h('p', { class: 'small muted', style: { marginBottom: 0 } }, st.noPassword
      ? 'Off: anyone who has the backups\' drive can open them, with OWN DevKit or restic, and there\'s no password to lose. They\'re still kept in restic\'s own format (that\'s how a file that didn\'t change is stored only once), so open them from here.'
      : 'On: everything in the backups, databases too, is encrypted, and only the password opens it. OWN DevKit keeps it in the kit; write it down somewhere else too, because if the kit is lost, only the password opens the backups.'));

  const all = runs(snaps);
  const full = snaps.reduce((a, s) => a + (s.bytes || 0), 0);
  const usage = st.usage && snaps.length ? h('p', { class: 'small muted', style: { margin: '-4px 0 12px' } },
    full > st.usage * 1.2
      ? `${all.length === 1 ? '1 backup takes' : all.length + ' backups take'} ${size(st.usage)} ${st.kind ? 'there' : 'on the drive'}. As separate full copies they'd take ${size(full)}: a file that didn't change is stored once, however many backups have it.`
      : `${all.length === 1 ? '1 backup takes' : all.length + ' backups take'} ${size(st.usage)} ${st.kind ? 'there' : 'on the drive'}. A file that didn't change is stored once, however many backups have it.`) : null;
  const list = snaps.length ? h('div', { class: 'list' }, all.slice(0, 60).map(runRow))
    : h('div', { class: 'notice soft' }, st.configured ? 'No backups yet: Back up now makes the first one.' : 'Pick where backups go, then Back up now.');
  return [head, where, schedule, lock, copiesPanel(), h('h2', { class: 'sec' }, 'History'), usage, list];
}

// ---- copies of Project OWN servers' backups, kept here

async function loadCopies() {
  if (B.copiesLoading) return;
  B.copiesLoading = true;
  try { B.copies = await api('GET', '/api/servercopies'); } catch (e) { B.copies = { copies: [], servers: [], error: e.message }; }
  B.copiesLoading = false;
  if (S.view === 'backups') render();
}

const hostOf = (u) => { try { return new URL(u).host; } catch (_) { return u; } };

function copiesPanel() {
  const c = B.copies;
  if (!c) { loadCopies(); return h('section', { class: 'panel' }, h('h2', {}, 'Copies of your servers\' backups'), h('p', { class: 'small muted' }, 'Loading…')); }
  const run = (server) => task(api('POST', '/api/servercopies/run', { server }), `Copying ${hostOf(server)}'s backups`, 'Copied').then(loadCopies).catch(loadCopies);
  const rows = c.copies.map((x) => h('div', { class: 'row', style: { padding: '8px 0', borderTop: '1px solid var(--line)' } },
    h('div', { style: { flex: '1', minWidth: '0' } },
      h('div', {}, h('b', {}, hostOf(x.server)), h('span', { class: 'small muted' }, ` → ${x.dest}`)),
      h('div', { class: 'small muted' }, x.last ? `Copied ${ago(x.last)}${x.stores ? ` · ${plural(x.stores, 'site or app', 'sites and apps')}, ${size(x.bytes || 0)}` : ''}` : 'Not copied yet',
        ` · ${everyText(x.every || 360)} while OWN DevKit runs · what the server removes stays ${plural(x.keepDays || 30, 'day')}`),
      x.error ? h('div', { class: 'small', style: { color: 'var(--bad)' } }, x.error) : null),
    h('button', { class: 'btn icon', title: 'Its folder', 'aria-label': 'Show its folder', onclick: () => act(api('POST', '/api/open', { what: 'servercopy', name: x.server })) }, ico('folder', 15)),
    x.last ? h('button', { class: 'btn sm', onclick: () => serverOpenWindow(x.server) }, 'Open') : null,
    h('button', { class: 'btn sm', disabled: c.busy, onclick: () => run(x.server) }, c.busy ? 'Copying…' : 'Copy now'),
    h('button', { class: 'link', onclick: () => { if (confirm(`Stop copying ${hostOf(x.server)}'s backups? What's in the folder stays.`)) act(api('POST', '/api/servercopies/remove', { server: x.server }), 'Stopped').then(loadCopies); } }, 'Stop')));
  const free = c.servers.filter((u) => !c.copies.some((x) => x.server === u));
  let add = null;
  if (free.length) {
    const server = h('select', { 'aria-label': 'Server' }, free.map((u) => h('option', { value: u }, hostOf(u))));
    const dest = h('input', { type: 'text', placeholder: folderExample('Server backups'), 'aria-label': 'Folder', style: { flex: '1', minWidth: '12em' } });
    const every = h('select', { 'aria-label': 'How often' }, [[360, 'every 6 hours'], [720, 'every 12 hours'], [1440, 'once a day']].map(([m, t]) => h('option', { value: m }, t)));
    add = h('div', { class: 'row', style: { marginTop: '10px', flexWrap: 'wrap' } }, server, dest, every,
      h('button', { class: 'btn primary', onclick: () => task(api('POST', '/api/servercopies', { server: server.value, dest: dest.value, every: +every.value, keepDays: 30 }), `Copying ${hostOf(server.value)}'s backups`, 'Copied').then(loadCopies).catch(loadCopies) }, 'Keep a copy here'));
  }
  return h('section', { class: 'panel' },
    h('h2', {}, 'Copies of your servers\' backups'),
    h('p', { class: 'small muted' }, `Keep the backups of your Project OWN servers here too, on this ${pc()}, a drive or a NAS: OWN DevKit fetches what's new while it runs. The ${pc()} asks and the server answers, so` + ' it works behind your router, and a break-in on the server can\'t reach this copy. They stay encrypted: Open one with the server\'s recovery kit to bring a site\'s files and databases back here, so keep the kit somewhere safe. It needs Project OWN v0.29.0 or newer, and the server connected with an owner\'s or admin\'s token (read-only is enough).'),
    rows.length ? h('div', {}, rows) : null,
    add || (c.servers.length ? null : h('p', { class: 'small' }, 'Connect a server first (Settings, Project OWN servers).')));
}

// serverOpenWindow opens a server's copy: its recovery kit first (read
// from the file, kept only while OWN DevKit runs), then a site, one of its
// backups, and what to bring back from it: its files as a new project,
// its databases loaded here with their users as on the server.
function serverOpenWindow(server) {
  const O = { step: 'loading', stores: [], store: null, snaps: null, snap: null, path: '', files: {}, sel: new Map(), load: true, err: '' };
  const body = h('div');
  const title = h('h3', {}, `${hostOf(server)}'s backups`);
  const close = modal([title, body], 'wide');
  const get = (u) => api('GET', u);
  const q = (o) => Object.entries(o).map(([k, v]) => `${k}=${encodeURIComponent(v)}`).join('&');
  const show = async (fn) => { O.err = ''; try { await fn(); } catch (e) { O.err = e.message; } draw(); };
  const opened = (r) => { O.stores = r.stores || []; O.step = r.kit ? 'stores' : 'kit'; };
  const pickKit = () => {
    const inp = h('input', { type: 'file', accept: '.json,application/json', 'aria-label': 'The recovery kit' });
    inp.addEventListener('change', () => {
      const f = inp.files && inp.files[0];
      if (!f) return;
      f.text().then((text) => show(async () => opened(await api('POST', '/api/servercopies/kit', { server, kit: text }))));
    });
    return inp;
  };
  const openStore = (st) => show(async () => { O.store = st; O.snaps = null; O.step = 'snaps'; draw(); O.snaps = (await get(`/api/servercopies/snapshots?${q({ server, store: st.id })}`)).snapshots; });
  const openSnap = (sn) => { O.snap = sn; O.path = ''; O.files = {}; O.sel = new Map(); O.step = 'files'; loadFiles(); };
  const loadFiles = () => show(async () => { draw(); if (!O.files[O.path]) O.files[O.path] = (await get(`/api/servercopies/files?${q({ server, store: O.store.id, id: O.snap.id, path: O.path })}`)).files; });
  const holder = (p) => { for (const k of O.sel.keys()) if (p === k || p.startsWith(k + '/')) return k; return null; };
  const back = (to, label) => h('button', { class: 'link', onclick: () => { O.step = to; O.err = ''; draw(); } }, label);
  const draw = () => {
    const parts = [];
    if (O.err) parts.push(h('div', { class: 'notice bad', style: { margin: '0 0 10px' } }, O.err));
    if (O.step === 'loading') parts.push(h('p', { class: 'muted small' }, 'Looking at the copy…'));
    if (O.step === 'kit') {
      parts.push(h('p', { class: 'small' }, `The copy is encrypted with the keys in ${hostOf(server)}'s recovery kit: the .json file from Download the recovery kit, on its Backups page. Pick it to open the copy. OWN DevKit keeps it only while it runs, and never next to the copy.`),
        h('div', { class: 'row', style: { margin: '12px 0' } }, pickKit()),
        O.stores.length ? h('p', { class: 'small muted' }, `In the copy: ${O.stores.map((s) => s.label).join(', ')}.`) : h('p', { class: 'small muted' }, 'The copy has nothing in it yet.'));
    }
    if (O.step === 'stores') {
      parts.push(h('p', { class: 'small muted', style: { margin: '0 0 8px' } }, 'Pick a site or app to see its backups.'),
        ...O.stores.map((st) => h('div', { class: 'row', style: { padding: '8px 0', borderTop: '1px solid var(--line)' } },
          h('div', { style: { flex: '1', minWidth: '0' } }, h('b', {}, st.label),
            h('div', { class: 'small muted' }, [st.kind, (st.databases || []).length + (st.pgDatabases || []).length ? plural((st.databases || []).length + (st.pgDatabases || []).length, 'database') : ''].filter(Boolean).join(' · ') || ' ')),
          st.opens ? h('button', { class: 'btn sm', onclick: () => openStore(st) }, 'Backups') : h('span', { class: 'small muted' }, 'not in this recovery kit: a newer kit has it'))),
        h('div', { class: 'actions' }, h('button', { class: 'link', onclick: () => { api('POST', '/api/servercopies/forget-kit', { server }).then(() => close()); } }, 'Forget the recovery kit'), h('span', { class: 'grow' }), h('button', { class: 'btn', onclick: () => close() }, 'Close')));
    }
    if (O.step === 'snaps') {
      parts.push(h('p', { class: 'small', style: { margin: '0 0 8px' } }, back('stores', 'All sites'), ` / ${O.store.label}`));
      if (!O.snaps) parts.push(h('p', { class: 'muted small' }, 'Reading its backups…'));
      else if (!O.snaps.length) parts.push(h('p', { class: 'muted small' }, 'It has no backups in the copy yet.'));
      else parts.push(...O.snaps.map((sn) => h('div', { class: 'row', style: { padding: '7px 0', borderTop: '1px solid var(--line)' } },
        h('div', { style: { flex: '1' } }, h('b', {}, when(sn.time)), h('span', { class: 'small muted' }, ` · ${ago(sn.time)}${sn.bytes ? ` · ${size(sn.bytes)}, ${plural(sn.files, 'file')}` : ''}`)),
        h('button', { class: 'btn sm', onclick: () => openSnap(sn) }, 'Open'))));
    }
    if (O.step === 'files') {
      const segs = O.path ? O.path.split('/') : [];
      const crumbs = h('div', { class: 'crumbs' }, ...[O.store.label, ...segs].flatMap((p, i, a) => i === a.length - 1 ? [h('b', {}, p)]
        : [h('button', { onclick: () => { O.path = segs.slice(0, i).join('/'); loadFiles(); } }, p), h('span', { 'aria-hidden': 'true' }, '/')]));
      const files = O.files[O.path];
      const row = (f) => {
        const held = holder(f.path);
        const box = h('input', { type: 'checkbox', checked: !!held, disabled: held && held !== f.path, 'aria-label': `Pick ${f.name}` });
        box.addEventListener('change', () => {
          if (box.checked) { for (const k of [...O.sel.keys()]) if (k.startsWith(f.path + '/')) O.sel.delete(k); O.sel.set(f.path, f); } else O.sel.delete(f.path);
          draw();
        });
        const icon = ico(f.db ? 'db' : f.dir ? 'folder' : 'file', 15);
        const name = f.dir ? h('button', { class: 'fname', onclick: () => { O.path = (O.path ? O.path + '/' : '') + f.name; loadFiles(); } }, icon, f.name) : h('span', { class: 'fname' }, icon, f.name);
        const note = f.db ? (f.name.endsWith('.pgsql') ? 'a PostgreSQL database' : 'a MariaDB database') : '';
        return h('div', { class: 'frow' }, box, h('div', { class: 'nm' }, h('div', { class: 'row', style: { gap: '8px', flexWrap: 'nowrap' } }, name), note ? h('span', {}, note) : null),
          h('span', { class: 'small muted num' }, f.dir ? '' : size(f.size)),
          h('span', { class: 'small dim when' }, f.mtime && !f.mtime.startsWith('0001') ? when(f.mtime) : ''));
      };
      const list = h('div', { class: 'rw-list' }, ...(!files ? [h('p', { class: 'muted small pad' }, 'Reading the backup…')] : !files.length ? [h('p', { class: 'muted small pad' }, 'This folder is empty.')] : files.map(row)));
      const n = O.sel.size, picked = [...O.sel.values()], anyDB = n ? picked.some((f) => f.db) : true;
      const loadBox = h('input', { type: 'checkbox', checked: O.load, 'aria-label': 'Load its databases here', style: { accentColor: 'var(--accent)', width: '16px', height: '16px', margin: '0' } });
      loadBox.addEventListener('change', () => { O.load = loadBox.checked; });
      parts.push(h('p', { class: 'small', style: { margin: '0 0 6px' } }, back('stores', 'All sites'), ' / ', back('snaps', O.store.label), ` / as it was on ${when(O.snap.time)}`),
        h('p', { class: 'small muted', style: { margin: '0 0 10px' } }, 'Pick files, folders or databases to bring back, or nothing for all of it. Its files come back as a new project in your projects folder; nothing here is replaced.'),
        h('div', { class: 'rw-bar' }, crumbs), list,
        h('div', { class: 'rw-foot' }, h('span', { class: 'small muted' }, n ? `${n} picked` : 'Nothing picked: all of it'),
          n ? h('button', { class: 'link', onclick: () => { O.sel.clear(); draw(); } }, 'Clear') : null,
          anyDB ? h('label', { class: 'small', style: { display: 'flex', gap: '6px', alignItems: 'center' } }, loadBox, 'Load its databases here, with their users') : null,
          h('span', { class: 'grow' }),
          h('button', { class: 'btn', onclick: () => close() }, 'Cancel'),
          h('button', { class: 'btn primary', onclick: go }, n ? `Bring back ${n}` : 'Bring all of it back')));
    }
    body.replaceChildren(...parts);
  };
  const go = () => {
    const paths = [...O.sel.keys()], label = O.store.label;
    close();
    follow(api('POST', '/api/servercopies/restore', { server, store: O.store.id, id: O.snap.id, paths, load: O.load }), `Bringing back ${label}`)
      .then((j) => { const r = j.result || {}; toast(`${r.name ? 'Back as ' + r.name : 'Back'}${r.note ? '. ' + r.note : ''}`); refresh(); })
      .catch((e) => toast(e.message));
  };
  show(async () => opened(await get(`/api/servercopies/open?${q({ server })}`)));
}

// ---- where backups go: a folder, S3-compatible storage or an SFTP server.
// What's typed is a draft (B.dst) until Save; S3's secret key is never
// shown again (the kit keeps it), and SFTP signs in with the kit's own key.

const KINDS = [['folder', 'A folder'], ['s3', 'S3-compatible storage'], ['sftp', 'An SFTP server']];

function dstDraft(st) {
  if (!B.dst) {
    B.dst = { kind: st.kind || 'folder', dest: st.dest || '',
      s3: { endpoint: '', bucket: '', path: '', region: '', ...(st.s3 || {}), keyId: st.s3KeyId || '', secret: '' },
      sftp: { user: '', host: '', path: '', ...(st.sftp || {}), port: st.sftp && st.sftp.port ? String(st.sftp.port) : '' } };
    B.dirty = false;
  }
  return B.dst;
}

function saveDst() {
  const d = B.dst;
  const body = d.kind === 'folder' ? { kind: 'folder', dest: d.dest }
    : d.kind === 's3' ? { kind: 's3', s3: { ...d.s3 } }
      : { kind: 'sftp', sftp: { ...d.sftp, port: parseInt(d.sftp.port || '0', 10) || 0 } };
  return api('POST', '/api/backup/settings', body).then(() => { B.dst = null; B.dirty = false; B.test = null; return loadBackups(); });
}

// testDst saves what's typed, then reaches it: restic opens the backups
// there, or makes them the first time.
function testDst() {
  B.test = null;
  (B.dirty ? saveDst() : Promise.resolve())
    .then(() => follow(api('POST', '/api/backup/test', {}), 'Testing where backups go'))
    .then((j) => { B.test = { ok: true, msg: (j.result && j.result.message) || 'It works.' }; })
    .catch((e) => { B.test = { ok: false, msg: e.message }; })
    .then(loadBackups);
}

function forgetHostKey() {
  if (!confirm('Forget the server\'s key? Only when you know the server was set up again: the next connection pins the key it has then.')) return;
  act(api('POST', '/api/backup/forget-host', {}), 'Forgotten: Test it to pin the new one').then(loadBackups);
}

function wherePanel(st) {
  const d = dstDraft(st);
  const field = (obj, key, label, attrs) => {
    const inp = h('input', { type: 'text', value: obj[key] || '', spellcheck: 'false', autocomplete: 'off', 'aria-label': label, ...(attrs || {}) });
    inp.addEventListener('input', () => { obj[key] = inp.value; B.dirty = true; });
    return h('div', { class: 'field' }, h('label', {}, label), inp);
  };
  const seg = h('div', { class: 'seg', role: 'radiogroup', 'aria-label': 'Where backups go' }, KINDS.map(([k, label]) =>
    h('button', { class: d.kind === k ? 'on' : null, role: 'radio', 'aria-checked': String(d.kind === k),
      onclick: () => { if (d.kind !== k) { d.kind = k; B.dirty = true; B.test = null; render(); } } }, label)));
  const save = h('button', { class: 'btn', onclick: () => saveDst().then(() => toast(d.kind === 'sftp' ? 'Saved: add the key below to the server, then Test it' : 'Saved')).catch((e) => toast(e.message)) }, 'Save');
  const test = h('button', { class: 'btn primary', disabled: !!st.busy, onclick: testDst }, 'Test it');
  let body;
  if (d.kind === 'folder') {
    const dest = h('input', { type: 'text', value: d.dest, placeholder: onMac() ? '/Volumes/Backups   /Volumes/NAS/backups' : 'D:\\Backups   E:\\   \\\\nas\\backups', 'aria-label': 'The folder backups go to', style: { flex: '1', minWidth: '240px' } });
    dest.addEventListener('input', () => { d.dest = dest.value; B.dirty = true; });
    body = [h('p', { class: 'small muted' }, 'Another drive, a USB stick or a shared folder: somewhere that survives this one. They\'re kept in a folder called OWN DevKit backups there.'),
      h('div', { class: 'row' }, dest, save)];
  } else if (d.kind === 's3') {
    body = [h('p', { class: 'small muted' }, `A bucket on AWS S3, Backblaze B2, Cloudflare R2, Wasabi, MinIO or other storage that speaks S3: off this ${pc()}, so losing the ${pc()} loses nothing.` + ' The first backup makes the bucket if it isn\'t there. The access key stays in the kit, never in its settings; a key that may use only this bucket is best.'),
      h('div', { class: 'dgrid' },
        field(d.s3, 'endpoint', 'Endpoint', { placeholder: 'https://s3.eu-central-1.amazonaws.com' }),
        field(d.s3, 'bucket', 'Bucket', { placeholder: 'my-backups' }),
        field(d.s3, 'path', 'Folder in the bucket', { placeholder: 'own-devkit-backups' }),
        field(d.s3, 'region', 'Region, if it needs one', { placeholder: 'us-east-1, or auto for R2' }),
        field(d.s3, 'keyId', 'Access key ID'),
        field(d.s3, 'secret', 'Secret access key', { type: 'password', placeholder: st.s3KeyId ? 'Kept in the kit: empty keeps it' : '' })),
      h('div', { class: 'row' }, save, test)];
  } else {
    const pub = st.kind === 'sftp' ? st.sftpPublicKey : '';
    body = [h('p', { class: 'small muted' }, `A folder on a server you reach with SSH, off this ${pc()}.` + ' OWN DevKit signs in with a key of its own, made in the kit, so no password is kept: add its public key to that user\'s ~/.ssh/authorized_keys on the server. A Project OWN site\'s SFTP takes it too (Sign in with an SSH key instead, then Add key): give a folder beside public, such as backups, so they\'re never on the web.'),
      h('div', { class: 'dgrid' },
        field(d.sftp, 'user', 'User', { placeholder: 'backup' }),
        field(d.sftp, 'host', 'Server', { placeholder: 'backup.example.com' }),
        field(d.sftp, 'port', 'Port', { inputmode: 'numeric', placeholder: '22' }),
        field(d.sftp, 'path', 'Folder', { placeholder: 'own-devkit-backups, or /srv/backups' })),
      pub ? h('div', { class: 'field' }, h('label', {}, 'OWN DevKit\'s public key, for the server\'s authorized_keys'),
        h('div', { class: 'row', style: { flexWrap: 'nowrap', alignItems: 'flex-start' } },
          h('div', { class: 'box mono small', style: { wordBreak: 'break-all', flex: '1', userSelect: 'all', margin: 0 } }, pub),
          h('button', { class: 'btn', onclick: () => navigator.clipboard.writeText(pub).then(() => toast('Key copied')) }, 'Copy'))) : null,
      st.kind === 'sftp' && st.sftpHostKey ? h('p', { class: 'small muted' }, 'The server\'s own key, pinned the first time: ', h('span', { class: 'mono' }, st.sftpHostKey),
        '. If it\'s ever different, OWN DevKit stops rather than send backups to another server. ', h('button', { class: 'link', onclick: forgetHostKey }, 'Forget it')) : null,
      h('div', { class: 'row' }, save, test)];
  }
  return h('section', { class: 'panel' },
    h('h2', {}, 'Where they go'),
    h('div', { class: 'row', style: { marginBottom: '12px' } }, seg,
      st.configured && !B.dirty ? h('span', { class: 'small muted' }, 'Now: ', h('span', { class: 'mono' }, st.where)) : null),
    ...body,
    B.test ? h('div', { class: B.test.ok ? 'notice good' : 'notice bad', style: { marginTop: '12px' } }, B.test.msg) : null,
    st.error ? h('div', { class: 'notice bad', style: { marginTop: '12px' } }, st.error) : null,
    st.listError && st.configured ? h('div', { class: 'notice soft', style: { marginTop: '12px' } }, `Couldn't read the backups: ${st.listError}`) : null,
    !st.ready ? h('p', { class: 'small dim', style: { marginBottom: 0 } }, 'The first backup gets restic, the open-source backup program that does the work (a 13 MB download from its makers, checked against its SHA-256).') : null);
}

// runs groups the snapshots (newest first) into the backups that made
// them. A backup gives all its snapshots its start time, in whole seconds;
// those from before that (with fractions of a second) go by closeness.
function runs(snaps) {
  const out = [];
  for (const s of snaps) {
    const t = new Date(s.time).getTime(), loose = t % 1000 !== 0, last = out[out.length - 1];
    if (last && (t === last.t || (loose && last.loose && last.t - t < 3 * 60 * 1000))) { last.items.push(s); last.t = t; }
    else out.push({ t, loose, key: s.time, time: s.time, items: [s] });
  }
  return out;
}

B.open = new Set();
// A backup is every project as it was at that moment, like a Time Machine
// backup; what it says first is which projects had changed since the one
// before.
function runRow(r) {
  const projects = r.items.filter((s) => s.project);
  const before = projects.length > 0 && r.items.every((s) => s.before);
  const changed = projects.filter((s) => s.changed > 0).map((s) => s.project);
  const list = (a) => a.length > 3 ? `${a.slice(0, 3).join(', ')} and ${a.length - 3} more` : a.join(', ');
  const title = before ? 'Before putting files back' : !projects.length ? 'The kit' : changed.length ? `${changed.length} of ${plural(projects.length, 'project')} changed` : 'No changes';
  const sub = before ? `${list(projects.map((s) => s.project))}, as it was just before` : !projects.length ? 'databases and settings' : changed.length ? list(changed) : `${plural(projects.length, 'project')}, as they were`;
  const added = r.items.reduce((a, s) => a + s.added, 0);
  const d = h('details', { class: 'run', open: B.open.has(r.key) },
    h('summary', {}, h('div', { class: 'nm' }, h('b', {}, when(r.time)), h('span', {}, ago(r.time))),
      h('div', { class: changed.length || before ? 'nm' : 'nm same' }, h('b', {}, title), h('span', {}, sub)),
      h('span', { class: 'chip', title: 'What this backup added to the drive: only what changed since the one before' }, `+${size(added)} stored`), h('span', { class: 'chev', 'aria-hidden': 'true' }, '›')),
    before ? projects.map((s) => snapRow(s, false)) : [
      projects.filter((s) => s.changed > 0).sort((a, b) => a.project.localeCompare(b.project)).map((s) => snapRow(s, false)),
      sameRow(projects.filter((s) => !s.changed), changed.length > 0)],
    !projects.length ? r.items.map((s) => snapRow(s, false)) : null);
  d.addEventListener('toggle', () => { if (d.open) B.open.add(r.key); else B.open.delete(r.key); });
  return d;
}

// sameRow is one line for the projects a backup found unchanged, each
// still openable: unchanged, it's every bit as complete.
function sameRow(snaps, others) {
  if (!snaps.length) return null;
  const names = snaps.map((s) => s.project).sort();
  return h('div', { class: 'trow same', style: { gridTemplateColumns: 'minmax(0,1fr) auto' } },
    h('div', { class: 'nm' }, h('b', {}, `${others ? 'The others' : 'Every project'}, as they were`), h('span', {}, `${names.join(', ')}: complete in this backup too, at no extra space`)),
    snaps.length === 1 ? h('button', { class: 'btn sm', onclick: () => restoreWindow(snaps[0]) }, 'Restore')
      : h('select', { class: 'sm', 'aria-label': 'Restore one of them', onchange: (e) => { const s = snaps.find((x) => x.id === e.target.value); e.target.value = ''; if (s) restoreWindow(s); } },
        h('option', { value: '' }, 'Restore…'), snaps.slice().sort((a, b) => a.project.localeCompare(b.project)).map((s) => h('option', { value: s.id }, s.project))));
}

function snapRow(sn, withTime = true) {
  const what = `${plural(sn.files, 'file')} · ${sn.changed ? `${sn.changed} new or changed` : 'no changes'}${sn.before ? ' · kept before putting files back' : ''}`;
  return h('div', { class: sn.changed || sn.before ? 'trow' : 'trow same', style: { gridTemplateColumns: 'minmax(0,1fr) auto auto' } },
    withTime ? h('div', { class: 'nm' }, h('b', {}, when(sn.time)), h('span', {}, `${ago(sn.time)} · ${what}`))
      : h('div', { class: 'nm' }, h('b', {}, sn.project || 'The kit'), h('span', {}, sn.project ? what : 'databases and settings, to set up a kit again')),
    h('span', { class: 'chip', title: 'What this backup added to the drive' }, `+${size(sn.added)}`),
    sn.project ? h('button', { class: 'btn sm', onclick: () => restoreWindow(sn) }, 'Restore') : h('span'));
}

// ---- the restore window

const CHANGE = { '+': ['new', 'add'], M: ['changed', 'mod'], '-': ['gone', 'del'] };

// restoreWindow opens one project's backup: folder by folder, or as what
// changed in it. Pick files and folders (or nothing, for all of it) and
// bring them back into a new folder, or put them back where they were.
function restoreWindow(sn) {
  const R = { view: 'files', path: '', files: {}, changes: null, first: false, sel: new Map(), err: '' };
  const tabs = h('div', { class: 'seg', role: 'tablist' });
  const crumbs = h('div', { class: 'crumbs' });
  const listBox = h('div', { class: 'rw-list' });
  const foot = h('div', { class: 'rw-foot' });
  const close = modal([
    h('h3', {}, `${sn.project}, as it was on ${when(sn.time)}`),
    h('p', { class: 'small muted', style: { margin: '0 0 12px' } }, 'Pick the files and folders to bring back, or nothing for the whole project. Nothing changes until you press a button below.'),
    h('div', { class: 'rw-bar' }, tabs, crumbs), listBox, foot], 'wide');

  const holder = (p) => { for (const k of R.sel.keys()) if (p === k || p.startsWith(k + '/')) return k; return null; };
  const pick = (f, on) => {
    if (on) { for (const k of [...R.sel.keys()]) if (k.startsWith(f.path + '/')) R.sel.delete(k); R.sel.set(f.path, f); } else R.sel.delete(f.path);
    draw();
  };
  const load = async () => {
    R.err = '';
    draw();
    try {
      if (R.view === 'files' && !R.files[R.path]) R.files[R.path] = (await api('GET', `/api/backup/files?id=${encodeURIComponent(sn.id)}&path=${encodeURIComponent(R.path)}`)).files;
      if (R.view === 'changes' && !R.changes) { const r = await api('GET', `/api/backup/changes?id=${encodeURIComponent(sn.id)}`); R.changes = r.changes; R.first = r.first; }
    } catch (e) { R.err = e.message; }
    draw();
  };
  const open = (p) => { R.path = p; load(); };
  const row = (f, label) => {
    const held = holder(f.path), gone = f.change === '-';
    const box = h('input', { type: 'checkbox', checked: !!held && !gone, disabled: gone || (held && held !== f.path), 'aria-label': `Pick ${label}` });
    box.addEventListener('change', () => pick(f, box.checked));
    const icon = ico(f.db ? 'db' : f.dir ? 'folder' : 'file', 15);
    const name = f.dir && R.view === 'files' ? h('button', { class: 'fname', onclick: () => open((R.path ? R.path + '/' : '') + f.name) }, icon, label)
      : h('span', { class: 'fname' }, icon, label);
    const c = CHANGE[f.change];
    const note = f.db ? 'the database: comes back as a .sql file, to import' : gone ? 'gone in this backup: it\'s in the backup before this one' : '';
    return h('div', { class: gone ? 'frow gone' : 'frow' }, box,
      h('div', { class: 'nm' }, h('div', { class: 'row', style: { gap: '8px', flexWrap: 'nowrap' } }, name, c ? h('span', { class: `badge ${c[1]}` }, c[0]) : null), note ? h('span', {}, note) : null),
      h('span', { class: 'small muted num' }, f.dir || f.change ? '' : size(f.size)),
      h('span', { class: 'small dim when' }, f.mtime && !f.mtime.startsWith('0001') ? when(f.mtime) : ''));
  };
  const draw = () => {
    tabs.replaceChildren(...[['files', 'Files'], ['changes', 'What changed']].map(([key, label]) =>
      h('button', { class: R.view === key ? 'on' : null, role: 'tab', 'aria-selected': String(R.view === key), onclick: () => { R.view = key; load(); } }, label)));
    const parts = R.path ? R.path.split('/') : [];
    crumbs.replaceChildren(...(R.view !== 'files' ? [] : [sn.project, ...parts].flatMap((p, i, a) => i === a.length - 1 ? [h('b', {}, p)]
      : [h('button', { onclick: () => open(parts.slice(0, i).join('/')) }, p), h('span', { 'aria-hidden': 'true' }, '/')])));
    let body;
    if (R.err) body = h('div', { class: 'notice bad', style: { margin: '10px' } }, R.err);
    else if (R.view === 'files') {
      const files = R.files[R.path];
      body = !files ? h('p', { class: 'muted small pad' }, 'Reading the backup…') : !files.length ? h('p', { class: 'muted small pad' }, 'This folder is empty.')
        : files.map((f) => row(f, f.db ? f.name : f.name));
    } else {
      const ch = R.changes;
      body = !ch ? h('p', { class: 'muted small pad' }, 'Comparing it with the backup before…')
        : R.first ? h('p', { class: 'muted small pad' }, `The first backup of ${sn.project}: everything in it was new. Open Files to pick from it.`)
          : !ch.length ? h('p', { class: 'muted small pad' }, `Nothing in ${sn.project} changed since the backup before this one, so this backup stored next to nothing: it's still complete, so Files has everything.`)
            : [h('p', { class: 'muted small pad', style: { borderBottom: '1px solid var(--line)' } }, `${[[ch.filter((f) => !f.dir).length, 'file'], [ch.filter((f) => f.dir).length, 'folder']].filter(([n]) => n).map(([n, w]) => plural(n, w)).join(' and ')} new, changed or gone since the backup before: the only ones this backup had to store. `,
              ch.some((f) => f.change !== '-') ? h('button', { class: 'link', onclick: () => { for (const f of ch) if (f.change !== '-' && !holder(f.path)) R.sel.set(f.path, f); draw(); } }, 'Pick all of them') : null), ch.map((f) => row(f, f.name))];
    }
    listBox.replaceChildren(...[body].flat(Infinity).filter(Boolean));
    const n = R.sel.size, db = [...R.sel.values()].some((f) => f.db);
    foot.replaceChildren(...[
      h('span', { class: 'small muted' }, n ? `${n} picked` : 'Nothing picked: the whole project'),
      n ? h('button', { class: 'link', onclick: () => { R.sel.clear(); draw(); } }, 'Clear') : null,
      h('span', { class: 'grow' }),
      h('button', { class: 'btn', onclick: () => close() }, 'Cancel'),
      h('button', { class: 'btn', disabled: !n, title: n ? null : 'Pick what to put back first', onclick: () => go(true, db) }, n ? `Put back ${n}` : 'Put back'),
      h('button', { class: 'btn primary', onclick: () => go(false, db) }, n ? `Restore ${n} to a new folder` : 'Restore all to a new folder')].filter(Boolean));
  };
  const go = (inPlace, db) => {
    const n = R.sel.size, paths = [...R.sel.keys()];
    if (inPlace && !confirm(`Put ${n === 1 ? 'it' : 'these ' + n} back into ${sn.project}, as on ${when(sn.time)}? What's there now is replaced, but ${sn.project} is backed up first, so it stays in History too. Files made since then stay.${db ? ' The database comes back as a .sql file to import; it isn\'t loaded for you.' : ''}`)) return;
    close();
    follow(api('POST', '/api/backup/restore', { id: sn.id, paths, inPlace }), inPlace ? `Putting files back into ${sn.project}` : `Restoring ${sn.project}`)
      .then((j) => {
        const r = j.result || {};
        toast(inPlace ? `Put back into ${sn.project}${r.note ? '. ' + r.note : ''}` : `${n ? 'Restored into' : 'Restored as'} ${r.name}${r.note ? '. ' + r.note : ''}`);
        refresh(); loadBackups();
      })
      .catch((e) => toast(e.message));
  };
  load();
}

// ---- the project sheet's History and Publish tabs

function historyTab(p) {
  if (!B.state) { loadBackups(); return [h('p', { class: 'muted small' }, 'Loading…')]; }
  const snaps = (B.state.snapshots || []).filter((s) => s.project === p.name);
  return [h('p', { class: 'small muted', style: { margin: 0 } }, B.state.configured ? 'Every backup has all of this project, its database too when it has one, even when nothing changed. Restore opens one: bring back the whole project or just some files and folders, into a new folder or put back where they were.' : 'Backups aren\'t set up yet.'),
    !B.state.configured ? h('button', { class: 'btn primary', onclick: () => go('backups') }, 'Set up backups') : h('div', { class: 'row' }, h('button', { class: 'btn', onclick: backupNow }, 'Back up now')),
    snaps.length ? h('div', { class: 'list' }, snaps.slice(0, 40).map((s) => snapRow(s))) : (B.state.configured ? h('p', { class: 'small dim' }, 'No backups of it yet.') : null)];
}

async function loadPublish(name) {
  try { B.pub[name] = await api('GET', `/api/publish/${encodeURIComponent(name)}`); } catch (e) { B.pub[name] = { error: e.message }; }
  try { if (!B.servers) B.servers = await api('GET', '/api/publish/servers'); } catch (_) { B.servers = []; }
  // the database's sync asks the server, so once when the tab opens
  if (B.pub[name] && B.pub[name].link) {
    try { B.pub[name].db = await api('GET', `/api/publish/${encodeURIComponent(name)}/database`); } catch (e) { B.pub[name].db = { why: e.message }; }
  }
  if (S.sel === name && S.tab === 'publish') drawSheet();
}

// The form that makes a project's site keeps what was typed and found
// across the page's refreshes.
B.make = {};

function publishTab(p) {
  const st = B.pub[p.name];
  if (!st || !B.servers) { loadPublish(p.name); return [h('p', { class: 'muted small' }, 'Loading…')]; }
  const out = [h('p', { class: 'small muted', style: { margin: 0 } }, 'From here to its site on your Project OWN (Open Web Node) server: Publish pushes the commits you haven\'t pushed, then has the server deploy them.')];
  if (!B.servers.length) {
    out.push(h('div', { class: 'notice soft' }, 'Connect a Project OWN server first, with an API token from its panel (Settings, API tokens) that may deploy the site.'),
      h('button', { class: 'btn primary', onclick: connectServer }, 'Connect a server'));
    return out;
  }
  const options = [];
  for (const srv of B.servers) for (const site of srv.sites || []) options.push({ v: `${srv.url}|${site.id}`, label: `${site.domain}${site.staging && site.staging.of ? ', staging copy of ' + site.staging.of.domain : ''}  (${srv.url.replace('https://', '')})` });
  const sel = h('select', { 'aria-label': 'The site it publishes to' }, h('option', { value: '' }, 'Not linked'), options.map((o) => h('option', { value: o.v, selected: st.link && o.v === `${st.link.server}|${st.link.site}` }, o.label)));
  sel.addEventListener('change', () => {
    const [server, site] = sel.value ? sel.value.split('|') : ['', ''];
    act(api('POST', '/api/publish/link', { project: p.name, server, site }), site ? 'Linked' : 'Unlinked').then(() => loadPublish(p.name));
  });
  out.push(h('div', { class: 'field' }, h('label', {}, 'Publishes to'), sel));
  if (!st.link) out.push(makeSiteBox(p));
  const g = st.git || {};
  if (st.link) {
    const d = st.deploy;
    out.push(h('div', { class: 'box' }, h('dl', { class: 'kv', style: { margin: 0 } },
      h('dt', {}, 'Here'), h('dd', {}, g.repo ? `${g.branch || '?'} · ${!g.upstream ? 'a new branch, pushed by Publish' : g.ahead ? g.ahead + ' to push' : 'pushed'}${g.changed ? ' · ' + g.changed + ' not committed' : ''}` : 'not a Git repository'),
      h('dt', {}, 'The site'), h('dd', {}, st.link.domain),
      h('dt', {}, 'Deploys from'), h('dd', {}, d ? (d.connected ? `${d.repo.replace(/^https:\/\//, '').replace(/\.git$/, '')} · ${d.branch || 'default branch'}` : 'no repository yet') : '…'))));
    if (st.error) out.push(h('div', { class: 'notice bad' }, st.error));
    out.push(h('div', { class: 'row' }, h('button', { class: 'btn primary', disabled: !g.repo || p.busy || p.publishing, onclick: () => publish(p.name) }, ico('upload', 15), p.publishing ? 'Publishing…' : 'Publish'),
      h('a', { class: 'link', href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'site', name: p.name })); } }, `https://${st.link.domain}`)));
    out.push(databaseBox(p, st.link));
    const box = stagingBox(p, st.link);
    if (box) out.push(box);
    if (d && d.history && d.history.length) {
      out.push(h('div', { class: 'small dim' }, 'Recent deploys'), h('div', { class: 'list' }, d.history.map((r) => h('div', { class: 'trow', style: { gridTemplateColumns: '14px minmax(0,1fr) auto' } },
        h('span', { class: r.ok ? 'dot ok' : 'dot bad' }), h('div', { class: 'nm' }, h('b', {}, r.message || r.error || r.release || 'deploy'), h('span', {}, `${r.commit ? r.commit.slice(0, 7) + ' · ' : ''}${r.by || ''}`)),
        h('span', { class: 'small muted' }, ago(r.started))))));
    }
  }
  return out;
}

// stagingBox: on a staging copy, push it to the live site; on a live site,
// make a copy to publish a branch to first (Project OWN v0.25.0 and newer).
B.stg = {};
function stagingBox(p, link) {
  const srv = (B.servers || []).find((x) => x.url === link.server);
  const site = srv && (srv.sites || []).find((x) => x.id === link.site);
  const st = site && site.staging;
  if (!st) return null;
  const m = B.stg[p.name] || (B.stg[p.name] = { files: true, database: false, domain: 'staging.' + link.domain });
  if (st.of) {
    const files = h('input', { type: 'checkbox', checked: m.files, 'aria-label': 'Its files' });
    const dbs = h('input', { type: 'checkbox', checked: m.database, 'aria-label': 'Its databases' });
    files.addEventListener('change', () => { m.files = files.checked; });
    dbs.addEventListener('change', () => { m.database = dbs.checked; });
    return h('div', { class: 'box' }, h('div', { class: 'small' }, h('b', {}, 'Staging copy'), ` of ${st.of.domain}: Publish deploys this project's branch here. When it's right, push it to ${st.of.domain}.`),
      h('div', { class: 'row', style: { marginTop: '8px' } }, h('label', { class: 'row small' }, files, 'Its files'), h('label', { class: 'row small' }, dbs, 'Its databases'),
        h('button', { class: 'btn sm', disabled: p.publishing, onclick: () => {
          if (!m.files && !m.database) { toast('Choose its files, its databases, or both'); return; }
          const what = m.files && m.database ? 'files and databases' : m.files ? 'files' : 'databases';
          if (!confirm(`Replace ${st.of.domain}'s ${what} with ${link.domain}'s? The server keeps a safety snapshot of ${st.of.domain} first, and puts it back if the push fails. What changed on ${st.of.domain} since the copy was made is replaced.`)) return;
          follow(api('POST', '/api/publish/staging/push', { project: p.name, files: m.files, database: m.database }), `Pushing to ${st.of.domain}`)
            .then((j) => toast((j.result || {}).note || 'Pushed')).catch((e) => toast(e.message));
        } }, `Push to ${st.of.domain}`)));
  }
  if (!st.canCopy) return null;
  const domain = h('input', { type: 'text', value: m.domain, 'aria-label': 'The copy\'s domain' });
  domain.addEventListener('input', () => { m.domain = domain.value.trim(); });
  return h('details', { class: 'box' }, h('summary', {}, 'Or try it on a staging copy first'),
    h('p', { class: 'small muted' }, `The server copies ${link.domain}, its files and its databases, to another domain. This project then publishes there (any branch), and you push the copy to ${link.domain} when it's right.`),
    h('div', { class: 'field' }, h('label', {}, 'Its domain'), domain),
    h('button', { class: 'btn', disabled: p.publishing, onclick: () => {
      follow(api('POST', '/api/publish/staging', { project: p.name, domain: m.domain, link: true }), `Making ${m.domain}`)
        .then((j) => { const r = j.result || {}; B.servers = null; loadPublish(p.name);
          if (r.publicKey) deployKeyWindow(p, { domain: r.domain || m.domain, publicKey: r.publicKey, keyUrl: r.keyUrl, copy: true }); else toast(`${r.domain || m.domain} is ready: this project publishes there now`); })
        .catch((e) => toast(e.message));
    } }, 'Make the copy and publish there'));
}

// makeSiteBox makes the project's site on a server: a domain, then what it
// makes (kind, version, database, build, kept files), then Make it.
function makeSiteBox(p) {
  const servers = B.servers || [];
  const m = B.make[p.name] || (B.make[p.name] = { open: false, domain: '', server: (servers[0] || {}).url || '', plan: null, err: '', looking: false });
  const srv = h('select', { 'aria-label': 'The server' }, servers.map((s) => h('option', { value: s.url, selected: s.url === m.server }, s.url.replace('https://', ''))));
  srv.addEventListener('change', () => { m.server = srv.value; m.plan = null; });
  const domain = h('input', { type: 'text', placeholder: 'shop.example.com', 'aria-label': 'Its domain', value: m.domain });
  domain.addEventListener('input', () => { m.domain = domain.value.trim(); });
  const show = async () => {
    m.err = ''; m.looking = true; m.plan = null; drawSheet();
    try { m.plan = await api('GET', `/api/publish/plan?project=${encodeURIComponent(p.name)}&server=${encodeURIComponent(m.server)}`); } catch (e) { m.err = e.message; }
    m.looking = false; drawSheet();
  };
  let planBox = null;
  const plan = m.plan;
  if (m.looking) planBox = h('p', { class: 'small muted' }, 'Looking…');
  else if (plan) {
    const runsOn = plan.phpVersion ? `on PHP ${plan.phpVersion}` : plan.runtime ? `on ${plan.runtime.replace('@', ' ')}` : (plan.kind === 'static' ? 'its files served as they are' : `on the server's own ${plan.kind}`);
    planBox = h('div', {}, h('div', { class: 'box' }, h('dl', { class: 'kv', style: { margin: 0 } },
      h('dt', {}, 'A site for'), h('dd', {}, `${plan.framework || p.name}, ${runsOn}`),
      h('dt', {}, 'Database'), h('dd', {}, plan.database ? `a ${plan.databaseEngine === 'postgresql' ? 'PostgreSQL' : 'MariaDB'} database of its own` : 'none'),
      h('dt', {}, 'From'), h('dd', {}, `${plan.repo.replace(/^https:\/\//, '').replace(/\.git$/, '')} · ${plan.branch}${plan.private ? ' (private: the server gets a key to it)' : ''}`),
      plan.build ? [h('dt', {}, 'Each deploy runs'), h('dd', { class: 'mono small', style: { whiteSpace: 'pre-wrap' } }, plan.build)] : null,
      (plan.shared || []).length ? [h('dt', {}, 'Kept between deploys'), h('dd', {}, plan.shared.join(', '))] : null,
      (plan.files || []).length ? [h('dt', {}, 'Written for the server'), h('dd', {}, `${plan.files.join(', ')} (with the server's settings and new secret keys)`)] : null)),
      (plan.notes || []).map((n) => h('p', { class: 'small muted', style: { margin: '6px 0 0' } }, n)),
      h('div', { class: 'row', style: { marginTop: '10px' } }, h('button', { class: 'btn primary', disabled: p.publishing, onclick: () => makeSite(p, m.server, m.domain) }, `Make ${m.domain || 'it'}`)));
  }
  const box = h('details', { class: 'box', open: m.open }, h('summary', {}, 'Or make its site on your server'),
    h('p', { class: 'small muted' }, 'OWN DevKit makes the site for this project on a Project OWN server: the kind and version it runs on, its database, its repository with the build its framework needs, and the files a deploy keeps, written for the server. Then it publishes. It needs a token with your own access ("Same access as me").'),
    servers.length > 1 ? h('div', { class: 'field' }, h('label', {}, 'Server'), srv) : null,
    h('div', { class: 'field' }, h('label', {}, 'Its domain'), domain),
    h('div', { class: 'row' }, h('button', { class: 'btn', disabled: m.looking, onclick: show }, 'See what it makes')),
    m.err ? h('div', { class: 'notice bad' }, m.err) : null, planBox);
  box.addEventListener('toggle', () => { m.open = box.open; });
  return box;
}

function makeSite(p, server, domain) {
  if (!domain) { toast('Give its domain first'); return; }
  follow(api('POST', '/api/publish/make', { project: p.name, server, domain }), `Making ${domain}`)
    .then((j) => {
      const m = j.result || {};
      delete B.make[p.name];
      B.servers = null; loadPublish(p.name);
      if (m.publicKey) deployKeyWindow(p, m); else toast(m.published ? `Published: ${m.published}` : `Made ${domain}`);
    })
    .catch((e) => { toast(e.message); B.servers = null; loadPublish(p.name); });
}

// deployKeyWindow shows the key a private repository needs before the
// first deploy, then publishes.
function deployKeyWindow(p, m) {
  const close = modal([h('h3', {}, `${m.domain} is made`),
    h('p', { class: 'small' }, m.copy ? 'The repository is private, and a staging copy has a deploy key of its own (the live site keeps its own), so the server needs this one too to read it. Add it to the repository as a deploy key (read access only is enough), then publish.'
      : 'The repository is private, so the server needs this key to read it. Add it to the repository as a deploy key (read access only is enough), then publish.'),
    h('div', { class: 'box mono small', style: { wordBreak: 'break-all' } }, m.publicKey),
    h('div', { class: 'actions' },
      h('button', { class: 'btn', onclick: () => { navigator.clipboard.writeText(m.publicKey); toast('Key copied'); } }, 'Copy the key'),
      m.keyUrl ? h('button', { class: 'btn', onclick: () => act(api('POST', '/api/open', { what: 'deploykey', name: p.name })) }, 'Open GitHub\'s deploy keys') : null,
      h('button', { class: 'btn primary', onclick: () => { close(); publish(p.name); } }, 'Added: publish'))]);
}

// databaseBox pulls the site's database here, or pushes this one there.
function databaseBox(p, link) {
  const d = (B.pub[p.name] || {}).db;
  if (!d) return h('div', { class: 'box' }, h('p', { class: 'small muted', style: { margin: 0 } }, 'Database: looking…'));
  if (d.why) return h('div', { class: 'box' }, h('p', { class: 'small muted', style: { margin: 0 } }, `Database sync: ${d.why}.`));
  const run = async (direction) => {
    const pull = direction === 'pull';
    const ok = confirm(pull
      ? `Replace ${d.local} here with ${link.domain}'s database (${d.server})? This project's database is saved first, in the kit.`
      : `Replace ${link.domain}'s live database (${d.server}) with ${d.local} from here? The server keeps its database as it is now first.`);
    if (!ok) return;
    try { const j = await follow(api('POST', '/api/publish/database', { project: p.name, direction }), pull ? `Pulling ${d.server}` : `Pushing ${d.local}`); toast((j.result || {}).note || 'Done'); } catch (e) { toast(e.message); }
  };
  return h('div', { class: 'box' }, h('div', { class: 'row', style: { justifyContent: 'space-between' } },
    h('div', { class: 'small' }, h('b', {}, 'Database'), ` ${d.local} here, ${d.server} on the server${d.wordpress ? '; WordPress\'s address is changed on the way' : ''}`),
    h('div', { class: 'row' }, h('button', { class: 'btn sm', disabled: p.publishing, onclick: () => run('pull') }, 'Pull from the server'), h('button', { class: 'btn sm', disabled: p.publishing, onclick: () => run('push') }, 'Push to the server'))));
}

function publish(name) {
  follow(api('POST', '/api/publish/run', { name }), `Publishing ${name}`)
    .then((j) => { toast(`Published: ${(j.result || {}).url || ''}`); loadPublish(name); })
    .catch((e) => { toast(e.message); loadPublish(name); });
}

// connectServer asks for a panel's address and a token; a panel with its
// own certificate is trusted after its fingerprint is shown.
function connectServer() {
  const url = h('input', { type: 'text', placeholder: 'https://panel.example.com:8443', 'aria-label': 'The panel\'s address' });
  const token = h('input', { type: 'password', placeholder: 'own_…', 'aria-label': 'API token', autocomplete: 'off' });
  const err = h('div', { class: 'notice bad', hidden: true });
  const trust = h('div', { hidden: true });
  let pin = '';
  // a fingerprint is trusted for the address it came from, never another
  url.addEventListener('input', () => { pin = ''; trust.hidden = true; });
  const go2 = async () => {
    err.hidden = true;
    try {
      const r = await api('POST', '/api/publish/servers', { url: url.value, token: token.value, pin });
      if (r.untrusted) {
        pin = r.fingerprint;
        trust.hidden = false;
        trust.replaceChildren(h('div', { class: 'notice' }, h('b', {}, 'The panel uses its own certificate. '), 'Its fingerprint is:', h('p', { class: 'mono', style: { wordBreak: 'break-all', margin: '8px 0 0' } }, r.fingerprint),
          h('p', { class: 'small', style: { margin: '8px 0 0' } }, 'Press Connect again to trust it. OWN DevKit then accepts only this certificate from that address.')));
        return;
      }
      const n = (r.sites || []).length;
      close(); B.servers = null; toast(n ? `Connected: ${n} site${n > 1 ? 's' : ''} to publish to` : 'Connected, but the token may deploy no sites: give it Deploy access in the panel'); refresh();
      if (S.sel) loadPublish(S.sel);
    } catch (e) { err.textContent = e.message; err.hidden = false; }
  };
  const close = modal([h('h3', {}, 'Connect a Project OWN server'),
    h('p', { class: 'small muted' }, 'In the panel: Settings, API tokens, New token, with Deploy access to the sites to publish. Paste it here.'),
    h('div', { class: 'field' }, h('label', {}, 'The panel\'s address'), url), h('div', { class: 'field' }, h('label', {}, 'API token'), token), trust, err,
    h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: () => close() }, 'Cancel'), h('button', { class: 'btn primary', onclick: go2 }, 'Connect'))]);
  url.focus();
}

function serversPanel() {
  const list = B.servers;
  if (!list) { api('GET', '/api/publish/servers').then((r) => { B.servers = r; if (S.view === 'settings') render(); }).catch(() => {}); }
  return h('section', { class: 'panel' }, h('h2', {}, 'Project OWN servers'),
    h('p', { class: 'small muted' }, 'Publish projects to their sites on your own servers running Project OWN (Open Web Node).'),
    list && list.length ? h('div', { class: 'list', style: { marginBottom: '12px' } }, list.map((s) => h('div', { class: 'trow', style: { gridTemplateColumns: 'minmax(0,1fr) auto' } },
      h('div', { class: 'nm' }, h('b', {}, s.url.replace('https://', '')), h('span', {}, s.error ? s.error : `${(s.sites || []).length} sites: ${(s.sites || []).map((x) => x.domain).join(', ')}`)),
      h('button', { class: 'btn sm', onclick: () => { if (confirm(`Forget ${s.url} and its token?`)) act(api('POST', '/api/publish/servers/remove', { url: s.url }), 'Forgotten').then(() => { B.servers = null; render(); }); } }, 'Forget')))) : null,
    h('button', { class: 'btn', onclick: connectServer }, 'Connect a server'));
}
