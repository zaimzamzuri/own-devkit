'use strict';
// Backups and Publish, for OWN DevKit's window (app.js holds the rest:
// h, api, act, task, follow, toggle, modal, toast, S).

const B = { state: null, servers: null, pub: {} };

function ago(iso) {
  if (!iso) return 'never';
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 90) return 'just now';
  if (s < 5400) return `${Math.round(s / 60)} min ago`;
  if (s < 129600) return `${Math.round(s / 3600)} h ago`;
  return new Date(iso).toLocaleDateString();
}
const when = (iso) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });
const size = (b) => b >= 1 << 30 ? `${(b / (1 << 30)).toFixed(1)} GB` : b >= 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : `${Math.max(0, Math.round(b / 1024))} KB`;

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

function restore(id, project) {
  if (!confirm(`Restore ${project} as it was then? It comes back beside the one you have now, never over it.`)) return;
  follow(api('POST', '/api/backup/restore', { id }), `Restoring ${project}`)
    .then((j) => { const r = j.result || {}; toast(`Restored as ${r.name}${r.note ? '. ' + r.note : ''}`); refresh(); loadBackups(); })
    .catch((e) => toast(e.message));
}

function showPassword() {
  api('GET', '/api/backup/password').then((r) => {
    modal([h('h3', {}, 'The backups\' password'),
      h('p', { class: 'small muted' }, 'Everything in the backups is encrypted with it. OWN DevKit keeps it in the kit; write it down somewhere else too, because if the kit is lost, only this password opens the backups.'),
      h('p', { class: 'mono', style: { fontSize: '20px', letterSpacing: '.04em', userSelect: 'all', margin: '14px 0' } }, r.password),
      h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: () => navigator.clipboard.writeText(r.password).then(() => toast('Copied')) }, 'Copy'))]);
  }).catch((e) => toast(e.message));
}

function backupsPage() {
  const st = B.state;
  if (!st) { loadBackups(); return [h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, 'Backups'))), h('p', { class: 'muted' }, 'Loading…')]; }
  const dest = h('input', { type: 'text', value: st.dest || '', placeholder: 'D:\\Backups   E:\\   \\\\nas\\backups', 'aria-label': 'Where backups go', style: { flex: '1', minWidth: '240px' } });
  const snaps = st.snapshots || [];
  const head = h('div', { class: 'page-head' },
    h('div', {}, h('h1', {}, 'Backups'), h('p', {}, 'Every project and database, every hour you work. Only what changed is stored, encrypted, so months of history stay small.')),
    h('div', { class: 'row' }, st.dest ? [h('button', { class: 'btn icon', title: 'Their folder', 'aria-label': 'Show their folder', onclick: () => act(api('POST', '/api/open', { what: 'backups' })) }, ico('folder', 15)),
      h('button', { class: 'btn', onclick: showPassword }, 'The password')] : null,
      h('button', { class: 'btn primary', disabled: !st.dest || st.busy, onclick: backupNow }, st.busy ? 'Backing up…' : 'Back up now')));
  const settings = h('section', { class: 'panel' },
    h('h2', {}, 'Where they go'),
    h('p', { class: 'small muted' }, 'Another drive, a USB stick or a shared folder: somewhere that survives this one. They\'re kept in a folder called OWN DevKit backups there.'),
    h('div', { class: 'row', style: { marginBottom: '12px' } }, dest, h('button', { class: 'btn', onclick: () => act(api('POST', '/api/backup/settings', { dest: dest.value }), 'Saved').then(loadBackups) }, 'Save')),
    h('div', { class: 'row' }, toggle(!!st.auto, 'Every hour while OWN DevKit is open', (on) => act(api('POST', '/api/backup/settings', { auto: on }), on ? 'Backing up every hour' : 'Hourly backups are off').then(loadBackups)),
      h('span', { class: 'small muted' }, `Last backup: ${ago(st.last)}`)),
    st.error ? h('div', { class: 'notice bad', style: { marginTop: '12px' } }, st.error) : null,
    st.listError && st.dest ? h('div', { class: 'notice soft', style: { marginTop: '12px' } }, `Couldn't read the backups: ${st.listError}`) : null,
    !st.ready ? h('p', { class: 'small dim' }, 'The first backup gets restic, the open-source backup program that does the work (a 13 MB download from its makers, checked against its SHA-256).') : null,
    h('p', { class: 'small dim', style: { marginBottom: 0 } }, 'Left out, because a project gets them back by itself: node_modules, vendor, .venv and build caches. Kept for each project: hourly for a day, daily for two weeks, weekly for two months, monthly for a year.'));
  const list = snaps.length ? h('div', { class: 'list' }, runs(snaps).slice(0, 60).map(runRow))
    : h('div', { class: 'notice soft' }, st.dest ? 'No backups yet: Back up now makes the first one.' : 'Pick where backups go, then Back up now.');
  return [head, settings, h('h2', { class: 'sec' }, 'History'), list];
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
  const changed = projects.filter((s) => s.changed > 0).map((s) => s.project);
  const list = (a) => a.length > 3 ? `${a.slice(0, 3).join(', ')} and ${a.length - 3} more` : a.join(', ');
  const title = !projects.length ? 'The kit' : changed.length ? `${changed.length} of ${projects.length} project${projects.length > 1 ? 's' : ''} changed` : 'No changes';
  const sub = !projects.length ? 'databases and settings' : changed.length ? list(changed) : `${projects.length} project${projects.length > 1 ? 's' : ''}, as they were`;
  const d = h('details', { class: 'run', open: B.open.has(r.key) },
    h('summary', {}, h('div', { class: 'nm' }, h('b', {}, when(r.time)), h('span', {}, ago(r.time))),
      h('div', { class: changed.length ? 'nm' : 'nm same' }, h('b', {}, title), h('span', {}, sub)),
      h('span', { class: 'chip' }, `+${size(r.items.reduce((a, s) => a + s.added, 0))}`), h('span', { class: 'chev', 'aria-hidden': 'true' }, '›')),
    projects.filter((s) => s.changed > 0).sort((a, b) => a.project.localeCompare(b.project)).map((s) => snapRow(s, false)),
    sameRow(projects.filter((s) => !s.changed).map((s) => s.project).sort(), changed.length > 0),
    !projects.length ? r.items.map((s) => snapRow(s, false)) : null);
  d.addEventListener('toggle', () => { if (d.open) B.open.add(r.key); else B.open.delete(r.key); });
  return d;
}

// sameRow is one line for the projects a backup found unchanged.
function sameRow(names, others) {
  if (!names.length) return null;
  return h('div', { class: 'trow same', style: { gridTemplateColumns: 'minmax(0,1fr)' } },
    h('div', { class: 'nm' }, h('b', {}, `${others ? 'The others' : 'Every project'}, as they were`), h('span', {}, `${names.join(', ')}: each one's History tab restores it`)));
}

function snapRow(sn, withTime = true) {
  const what = `${sn.files} file${sn.files === 1 ? '' : 's'} · ${sn.changed ? `${sn.changed} new or changed` : 'no changes'}`;
  return h('div', { class: sn.changed ? 'trow' : 'trow same', style: { gridTemplateColumns: 'minmax(0,1fr) auto auto' } },
    withTime ? h('div', { class: 'nm' }, h('b', {}, when(sn.time)), h('span', {}, `${ago(sn.time)} · ${what}`))
      : h('div', { class: 'nm' }, h('b', {}, sn.project || 'The kit'), h('span', {}, sn.project ? what : 'databases and settings, to set up a kit again')),
    h('span', { class: 'chip' }, `+${size(sn.added)}`),
    sn.project ? h('button', { class: 'btn sm', onclick: () => restore(sn.id, sn.project) }, 'Restore') : h('span'));
}

// ---- the project sheet's History and Publish tabs

function historyTab(p) {
  if (!B.state) { loadBackups(); return [h('p', { class: 'muted small' }, 'Loading…')]; }
  const snaps = (B.state.snapshots || []).filter((s) => s.project === p.name);
  return [h('p', { class: 'small muted', style: { margin: 0 } }, B.state.dest ? 'This project\'s files, and its database when it has one, as backed up. Restore brings a moment back beside the project, never over it.' : 'Backups aren\'t set up yet.'),
    !B.state.dest ? h('button', { class: 'btn primary', onclick: () => go('backups') }, 'Set up backups') : h('div', { class: 'row' }, h('button', { class: 'btn', onclick: backupNow }, 'Back up now')),
    snaps.length ? h('div', { class: 'list' }, snaps.slice(0, 40).map((s) => snapRow(s))) : (B.state.dest ? h('p', { class: 'small dim' }, 'No backups of it yet.') : null)];
}

async function loadPublish(name) {
  try { B.pub[name] = await api('GET', `/api/publish/${encodeURIComponent(name)}`); } catch (e) { B.pub[name] = { error: e.message }; }
  try { if (!B.servers) B.servers = await api('GET', '/api/publish/servers'); } catch (_) { B.servers = []; }
  if (S.sel === name && S.tab === 'publish') drawSheet();
}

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
  for (const srv of B.servers) for (const site of srv.sites || []) options.push({ v: `${srv.url}|${site.id}`, label: `${site.domain}  (${srv.url.replace('https://', '')})` });
  const sel = h('select', { 'aria-label': 'The site it publishes to' }, h('option', { value: '' }, 'Not linked'), options.map((o) => h('option', { value: o.v, selected: st.link && o.v === `${st.link.server}|${st.link.site}` }, o.label)));
  sel.addEventListener('change', () => {
    const [server, site] = sel.value ? sel.value.split('|') : ['', ''];
    act(api('POST', '/api/publish/link', { project: p.name, server, site }), site ? 'Linked' : 'Unlinked').then(() => loadPublish(p.name));
  });
  out.push(h('div', { class: 'field' }, h('label', {}, 'Publishes to'), sel));
  const g = st.git || {};
  if (st.link) {
    const d = st.deploy;
    out.push(h('div', { class: 'box' }, h('dl', { class: 'kv', style: { margin: 0 } },
      h('dt', {}, 'Here'), h('dd', {}, g.repo ? `${g.branch || '?'} · ${g.ahead ? g.ahead + ' to push' : 'pushed'}${g.changed ? ' · ' + g.changed + ' not committed' : ''}` : 'not a Git repository'),
      h('dt', {}, 'The site'), h('dd', {}, st.link.domain),
      h('dt', {}, 'Deploys from'), h('dd', {}, d ? (d.connected ? `${d.repo.replace(/^https:\/\//, '').replace(/\.git$/, '')} · ${d.branch || 'default branch'}` : 'no repository yet') : '…'))));
    if (st.error) out.push(h('div', { class: 'notice bad' }, st.error));
    out.push(h('div', { class: 'row' }, h('button', { class: 'btn primary', disabled: !g.repo || p.busy || p.publishing, onclick: () => publish(p.name) }, ico('upload', 15), p.publishing ? 'Publishing…' : 'Publish'),
      h('a', { class: 'link', href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'site', name: p.name })); } }, `https://${st.link.domain}`)));
    if (d && d.history && d.history.length) {
      out.push(h('div', { class: 'small dim' }, 'Recent deploys'), h('div', { class: 'list' }, d.history.map((r) => h('div', { class: 'trow', style: { gridTemplateColumns: '14px minmax(0,1fr) auto' } },
        h('span', { class: r.ok ? 'dot ok' : 'dot bad' }), h('div', { class: 'nm' }, h('b', {}, r.message || r.error || r.release || 'deploy'), h('span', {}, `${r.commit ? r.commit.slice(0, 7) + ' · ' : ''}${r.by || ''}`)),
        h('span', { class: 'small muted' }, ago(r.started))))));
    }
  }
  return out;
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
