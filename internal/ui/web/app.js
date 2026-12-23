'use strict';
// OWN DevKit's window. Projects first: each project is a card (what it is,
// whether it runs, its Git state), and its sheet runs it, shares it and
// shows its output. Pulse is what every project does, live. My kit is your
// editors, tools and identity. Ctrl+K (⌘K on a Mac) runs anything.
// Everything goes through the app's own API on 127.0.0.1.

// ------------------------------------------------------------ helpers

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const k of kids.flat(Infinity)) if (k !== null && k !== undefined && k !== false) el.append(k.nodeType ? k : String(k));
  return el;
}

// Icons: our own constant markup only.
const ICONS = {
  folder: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  pulse: '<path d="M3 12h4l3-8 4 16 3-8h4"/>',
  kit: '<rect x="7" y="2" width="10" height="6" rx="1"/><path d="M5 8h14v10a4 4 0 0 1-4 4H9a4 4 0 0 1-4-4z"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M4.2 4.2l2.1 2.1M17.7 17.7l2.1 2.1M2 12h3M19 12h3M4.2 19.8l2.1-2.1M17.7 6.3l2.1-2.1"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="M20 20l-3.5-3.5"/>',
  play: '<path d="M7 4l13 8-13 8z"/>',
  stop: '<rect x="6" y="6" width="12" height="12" rx="2"/>',
  code: '<path d="M8 6l-6 6 6 6M16 6l6 6-6 6"/>',
  terminal: '<path d="M4 17l6-5-6-5M12 19h8"/>',
  globe: '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/>',
  share: '<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4"/>',
  branch: '<circle cx="6" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="7" r="2"/><path d="M6 7v10M18 9a6 6 0 0 1-6 6H6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  history: '<path d="M3.5 12a8.5 8.5 0 1 0 2.6-6.1L3.5 8.5"/><path d="M3.5 3.5v5h5"/><path d="M12 7.5V12l3 2"/>',
  upload: '<path d="M12 15V4M7.5 8.5L12 4l4.5 4.5"/><path d="M4 15v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"/>',
  file: '<path d="M14 3H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z"/><path d="M14 3v6h6"/>',
  db: '<ellipse cx="12" cy="5.5" rx="7.5" ry="2.8"/><path d="M4.5 5.5v13c0 1.5 3.4 2.8 7.5 2.8s7.5-1.3 7.5-2.8v-13M4.5 12c0 1.5 3.4 2.8 7.5 2.8s7.5-1.3 7.5-2.8"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
};
function ico(name, size = 16) {
  const t = document.createElement('template');
  t.innerHTML = `<svg width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ''}</svg>`;
  return t.content.firstChild;
}

async function api(method, path, body) {
  const r = await fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
  const d = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(d.error || r.statusText);
  return d;
}

const hush = () => document.querySelectorAll('.toast').forEach((t) => t.remove());

function toast(msg) {
  hush();
  const t = h('div', { class: 'toast', role: 'status' }, msg);
  document.body.append(t);
  setTimeout(() => t.remove(), 4000);
}

// problem says what went wrong, until it's read and closed, or something
// else is said. When another program has a service's port, one press moves
// the service to a free one, then does what was asked again.
function problem(e, again) {
  hush();
  const p = e.taken, move = p && p.free && again;
  document.body.append(h('div', { class: 'toast bad', role: e.fine ? 'status' : 'alert' }, h('span', {}, e.message),
    move ? h('button', { onclick: async () => {
      hush();
      try { await (p.https ? api('POST', '/api/https', { on: true, port: p.free }) : api('POST', '/api/service', { tool: p.tool, action: 'port', port: p.free })); } catch (x) { problem(x); return; }
      again();
    } }, `Use port ${p.free}`) : null,
    h('button', { class: 'x', 'aria-label': 'Close', onclick: hush }, '✕')));
}

// tell says something worth reading, until it's closed.
const tell = (message) => problem({ message, fine: true });

function modal(kids, cls) {
  const bg = h('div', { class: 'modal-bg' }, h('div', { class: cls ? 'modal ' + cls : 'modal', role: 'dialog', 'aria-modal': 'true' }, kids));
  const esc = (e) => { if (e.key === 'Escape' && [...document.querySelectorAll('.modal-bg')].pop() === bg) done(); };
  const done = () => { bg.remove(); document.removeEventListener('keydown', esc); };
  bg.addEventListener('click', (e) => { if (e.target === bg) done(); });
  document.addEventListener('keydown', esc);
  document.body.append(bg);
  return done;
}

const fmtMB = (b) => b >= 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : `${Math.round(b / 1024)} KB`;

// follow shows a background job's progress in a small window (which can
// be hidden: the job carries on).
function follow(promise, title) {
  return new Promise((resolve, reject) => {
    const bar = h('div'), barBox = h('div', { class: 'bar indet' }, bar), step = h('p', { class: 'small muted' }, 'Starting…');
    let close = () => {};
    promise.then((r) => {
      close = modal([h('h3', {}, title), barBox, step, h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: () => close() }, 'Hide'))]);
      const poll = async () => {
        let j;
        try { j = await api('GET', `/api/jobs/${r.job}`); } catch (e) { close(); reject(e); return; }
        if (j.total > 0) { barBox.className = 'bar'; bar.style.width = `${Math.min(100, (100 * j.done) / j.total)}%`; step.textContent = `${j.step || 'Working'}: ${fmtMB(j.done)} of ${fmtMB(j.total)}`; }
        else { barBox.className = 'bar indet'; step.textContent = j.step || 'Working…'; }
        if (j.status === 'running') { setTimeout(poll, 500); return; }
        close();
        if (j.status !== 'done') { reject(Object.assign(new Error([j.error || 'It failed', j.note].filter(Boolean).join('. ')), { taken: j.taken })); return; }
        resolve(j);
        if (j.note) setTimeout(() => tell(j.note)); // in place of a short "done"
      };
      poll();
    }).catch(reject);
  });
}

// task does something that takes a while. Given as a function, it can be
// done again after what was in its way is gone.
async function task(what, title, done) {
  const again = typeof what === 'function' ? () => task(what, title, done) : null;
  let fine = true;
  try { await follow(again ? what() : what, title); if (done) toast(done); } catch (e) { fine = false; problem(e, again); }
  refresh();
  return fine;
}

// run starts a project; when that didn't work out, its log is there to read.
async function run(p) {
  if (!await task(() => api('POST', '/api/projects/run', { name: p.name }), `Running ${p.name}`, `${p.name} is running`)) openSheet(p.name);
}

function act(promise, done) {
  return promise.then((r) => { if (r && r.note) tell(r.note); else if (done) toast(done); refresh(); return r; }).catch((e) => { problem(e); refresh(); });
}

// actOrTask is for what may take a moment: the web server starts again when
// projects are served with it.
function actOrTask(promise, title, done) {
  return promise.then((r) => (r && r.job ? task(Promise.resolve(r), title, done) : act(Promise.resolve(r), done)), (e) => act(Promise.reject(e)));
}

const use = (t, version) => actOrTask(api('POST', '/api/use', { tool: t.name, version }), `Switching to ${t.title} ${version}`, `Now using ${t.title} ${version}`);

function toggle(checked, label, onchange, title) {
  const box = h('input', { type: 'checkbox', checked, 'aria-label': label || title || '' });
  box.addEventListener('change', () => onchange(box.checked));
  return h('label', { class: 'toggle', title: title || null }, box, h('span', { class: 'track' }), label ? h('span', {}, label) : null);
}

// ------------------------------------------------------------ state

const S = { view: 'projects', sel: null, tab: 'run', d: null, projects: [], presets: [], pulse: [], seq: 0, log: null, share: null, kit: 'editors', open: null, ext: {}, extAll: false };
const MARK = { php: 'php', node: 'js', python: 'py', go: 'go', java: 'jdk', bun: 'bun', deno: 'dno', composer: 'cmp', mariadb: 'mdb', postgresql: 'pg', garnet: 'kv', sqlite: 'sq3', dotnet: 'net', mysql: 'my', ruby: 'rb', msys2: 'gcc', apache: 'apa', '7zip': '7z', adminer: 'adm', phpmyadmin: 'pma', mailpit: '@', caddy: 'web',
  git: 'git', cloudflared: 'cf', vscode: 'VS', vscodium: 'Vo', sublime: 'ST', notepadpp: 'N++', neovim: 'nv', phpstorm: 'PS', webstorm: 'WS', pycharm: 'PC', intellij: 'IJ', goland: 'GO' };
const tool = (name) => S.d && S.d.tools.find((t) => t.name === name);
const installedOf = (t) => t.versions.filter((v) => v.installed);
// Windows or a Mac: the few words that differ.
const onMac = () => !!(S.d && S.d.mac);
const pc = () => (onMac() ? 'Mac' : 'PC');
const tray = () => (onMac() ? 'menu bar' : 'tray');
const folderExample = (name) => (onMac() ? '/Volumes/Work/' : 'D:\\') + name;
// Editors: the kit's own (on Windows), and the ones found on the PC or Mac.
const apps = () => (S.d && S.d.apps) || [];
const editorTitle = () => (tool(S.d.editor) || apps().find((t) => t.name === S.d.editor) || { title: onMac() ? 'Editor' : 'VS Code' }).title;

async function refresh() {
  try {
    const [d, projects, presets] = await Promise.all([api('GET', '/api/state'), api('GET', '/api/projects'), api('GET', '/api/presets')]);
    S.d = d; S.projects = projects; S.presets = presets;
    document.documentElement.classList.toggle('mica', !!d.mica);
    render();
  } catch (e) {
    document.getElementById('app').replaceChildren(h('p', { class: 'loading' }, e.message));
  }
}

async function pollPulse() {
  try {
    const ev = await api('GET', `/api/pulse?since=${S.seq}`);
    if (ev.length) {
      S.pulse = S.pulse.concat(ev).slice(-500);
      S.seq = ev[ev.length - 1].seq;
      drawFeeds();
    }
  } catch (_) { /* the app is closing */ }
}

// ------------------------------------------------------------ frame

function go(view) { S.view = view; S.sel = null; render(); document.querySelector('.page')?.scrollTo(0, 0); }

function render() {
  const d = S.d;
  if (!d) return;
  const running = S.projects.filter((p) => p.state.running).length;
  const page = { projects: projectsPage, pulse: pulsePage, kit: kitPage, backups: backupsPage, settings: settingsPage }[S.view]();
  const app = document.getElementById('app');
  const scroll = document.querySelector('.page')?.scrollTop || 0;
  app.replaceChildren(
    h('header', { class: 'top' },
      h('div', { class: 'brand' }, h('img', { src: 'icon.svg', alt: '' }), h('div', {}, h('b', {}, 'OWN DevKit'), h('small', {}, d.version))),
      h('button', { class: 'cmdbar', onclick: openPalette, 'aria-label': `Run anything (${onMac() ? 'Command' : 'Ctrl'} K)` }, h('span', {}, ico('search'), 'Run, switch, share, open anything…'), h('kbd', {}, onMac() ? '⌘K' : 'Ctrl K')),
      h('div', { class: 'right' },
        h('button', { class: 'btn', onclick: () => go('pulse'), title: 'Pulse' }, h('span', { class: running ? 'dot ok' : 'dot' }), h('span', { class: 'mono small' }, running ? `live · ${running} running` : 'nothing running')),
        h('button', { class: 'btn', onclick: () => go('kit') }, ico('kit'), h('span', { class: 'mono small' }, d.portable ? kitDrive(d.root) : 'Installed')),
        h('button', { class: 'btn icon', onclick: toggleTheme, title: isDark() ? 'Light' : 'Dark', 'aria-label': isDark() ? 'Switch to light' : 'Switch to dark' }, ico('sun')))),
    h('div', { class: 'body' },
      h('nav', { class: 'side', 'aria-label': 'Pages' },
        navBtn('projects', 'Projects', 'folder', S.projects.length || null),
        navBtn('pulse', 'Pulse', 'pulse', null, running ? h('span', { class: 'dot ok' }) : null),
        navBtn('kit', 'My kit', 'kit'),
        navBtn('backups', 'Backups', 'history', null, B.state && B.state.busy ? h('span', { class: 'dot ok' }) : S.d.backupTrouble ? h('span', { class: 'dot bad', role: 'img', title: S.d.backupTrouble, 'aria-label': S.d.backupTrouble }) : null),
        navBtn('settings', 'Settings', 'gear'),
        h('div', { class: 'kitbox' }, h('span', {}, d.portable ? 'This kit runs from' : 'Installed for you in'), h('b', { title: d.root }, shortPath(d.root)),
          h('span', {}, d.portable ? (onMac() ? 'Plug it into any Mac: your tools and projects come along.' : 'Plug it in anywhere: tools, editor, projects and you come along.') : onMac() ? 'Your own folder, no administrator needed.' : 'Your own AppData, no admin rights.'),
          d.onDrive ? h('button', { class: 'btn sm', title: 'Stops everything that runs from this drive, then quits OWN DevKit' + (onMac() ? ' and ejects the drive' : ''), onclick: leaveDrive }, leaving()) : null)),
      h('main', {}, h('div', { class: 'page' }, banner(d), page), S.view !== 'pulse' ? dock() : null)));
  const p = document.querySelector('.page');
  if (p) p.scrollTop = scroll;
  drawSheet();
}

// shortPath keeps a long folder readable: its drive and last two parts; on a
// Mac, ~ for your home folder, as its terminal says it.
function shortPath(p) { const home = S.d && S.d.home; if (home && p.startsWith(home + '/')) p = '~' + p.slice(home.length); const sep = p.includes('\\') ? '\\' : '/'; const parts = p.split(sep); return parts.length > 4 ? parts[0] + sep + '…' + sep + parts.slice(-2).join(sep) : p; }

// leaveDrive: before a drive with a kit on it is unplugged, everything that
// runs from it stops, and OWN DevKit quits (and a Mac ejects the drive).
const leaving = () => (onMac() ? 'Eject the drive' : 'Stop everything and quit');
const leaveDrive = () => task(() => api('POST', '/api/stop-all', { quit: true }), 'Stopping everything on this drive', onMac() ? 'Ejecting the drive' : 'You can eject the drive now');

// kitDrive: E:\ kit, and on a Mac, the drive's or the folder's name.
function kitDrive(root) {
  const m = root.match(/^[A-Za-z]:\\/) || root.match(/^\/Volumes\/([^/]+)/);
  return (m ? m[1] || m[0] : root.split(/[\\/]/).pop()) + ' kit';
}

function navBtn(view, label, icon, n, extra) {
  return h('button', { class: S.view === view ? 'nav on' : 'nav', 'aria-current': S.view === view ? 'page' : null, onclick: () => go(view) },
    ico(icon, 18), h('span', { class: 'grow' }, label), n ? h('span', { class: 'n' }, n) : null, extra || null);
}

// ---- light or dark (look.js puts it on): the owner's choice, kept in the
// kit, or '' to follow the system. The window's title bar goes along.
const looks = () => [['', 'Automatic'], ['light', 'Light'], ['dark', 'Dark']];
const isDark = () => document.documentElement.dataset.theme !== 'light';
function setLook(look) {
  document.documentElement.dataset.look = look;
  wear();
  render();
  api('POST', '/api/window', { look, dark: isDark() }).catch(problem);
}
bright.addEventListener('change', () => {
  if (document.documentElement.dataset.look) return;
  wear();
  api('POST', '/api/window', { dark: isDark() }).catch(() => {});
});
const toggleTheme = () => setLook(isDark() ? 'light' : 'dark');

function lookPanel() {
  const now = document.documentElement.dataset.look || '';
  return h('section', { class: 'panel' }, h('h2', {}, 'Look'),
    h('div', { class: 'seg', role: 'group', 'aria-label': 'Look' }, looks().map(([id, t]) => h('button', { class: now === id ? 'on' : '', 'aria-pressed': String(now === id), onclick: () => setLook(id) }, t))),
    h('p', { class: 'small muted', style: { marginBottom: 0 } }, `Automatic is light or dark as your ${pc()} is, and changes with it.`));
}

function banner(d) {
  const a = d.update && d.update.available;
  if (!a) return null;
  return h('div', { class: 'banner', role: 'status' }, h('span', {}, `OWN DevKit ${a.version} is out (you have ${d.version}).`),
    h('button', { class: 'link', onclick: () => act(api('POST', '/api/open', { what: 'release' })) }, "What's new"),
    d.update.via ? h('code', {}, d.update.via) : h('button', { class: 'btn sm primary', onclick: updateNow }, 'Update and restart'));
}

async function updateNow() {
  try {
    await follow(api('POST', '/api/update', {}), 'Updating OWN DevKit');
    modal([h('h3', {}, 'Restarting'), h('p', { class: 'small muted' }, 'The new OWN DevKit opens in a moment. Your services and projects keep running.')]);
  } catch (e) { problem(e); }
}

// ------------------------------------------------------------ projects

const LOOKS = {
  laravel: ['#1b1410', '#f2e6da', '#ff6a45'], symfony: ['#141414', '#e8e8e8', '#9ca3af'], wordpress: ['#f1ece2', '#2a2722', '#2f7d5b'], php: ['#16131f', '#ddd6f5', '#a78bfa'],
  next: ['#0e1626', '#dde7f7', '#60a5fa'], nuxt: ['#0f1a14', '#d7ebdd', '#4ade80'], vite: ['#140f22', '#e4dcf7', '#c084fc'], astro: ['#1a0f1f', '#f3dcf2', '#f472b6'],
  sveltekit: ['#1f120e', '#f7dfd6', '#fb923c'], node: ['#0f1a12', '#d4ecd9', '#4ade80'], express: ['#121418', '#c7cdd5', '#a3abb6'], fastify: ['#121418', '#c7cdd5', '#a3abb6'],
  django: ['#0f1d17', '#d1ebe0', '#34d399'], flask: ['#121418', '#d1d5db', '#9ca3af'], fastapi: ['#0d1c1b', '#ccf0ea', '#2dd4bf'], python: ['#10181f', '#d4e4f0', '#38bdf8'],
  rails: ['#1f0f10', '#f5d9da', '#f87171'], ruby: ['#1f0f12', '#f3d6dc', '#fb7185'], sinatra: ['#141414', '#e8e8e8', '#fb7185'], rack: ['#141414', '#e8e8e8', '#fb7185'],
  go: ['#0e1a24', '#d2e9f5', '#22d3ee'], static: ['#16161a', '#d4d4d8', '#f59e0b'], folder: ['#121418', '#a3abb6', '#4b5563'], empty: ['#111317', '#4b5563', '#2a3038'],
};

function hash(s) { let x = 0; for (const c of s) x = (x * 31 + c.charCodeAt(0)) >>> 0; return x; }

// preview is a sketch of a page in the project's colours (not a screenshot).
function preview(p) {
  const [bg, ink, hi] = LOOKS[p.kind] || LOOKS.folder;
  const x = hash(p.name);
  const w1 = 46 + (x % 22), w2 = 28 + ((x >> 5) % 20), side = (x >> 9) % 2;
  const bar = (left, top, width, height, color, opacity, right) => h('i', { style: { left, top, width, height, background: color, opacity, right: right || 'auto' } });
  return h('div', { class: 'preview', style: { background: bg }, 'aria-hidden': 'true' },
    bar('14px', '14px', '34px', '8px', ink, '.9'), bar('auto', '15px', '64px', '6px', ink, '.3', '14px'),
    bar('14px', '40px', `${w1}%`, '13px', ink, '1'), bar('14px', '61px', `${w2}%`, '8px', ink, '.45'),
    bar('14px', '80px', '70px', '20px', hi, '1'),
    bar(side ? '62%' : '70%', '38px', side ? '30%' : '22%', '74px', hi, '.5'),
    p.url ? h('span', { class: 'url' }, p.url.replace(/^https?:\/\//, '')) : null);
}

function stateOf(p) {
  if (p.busy) return ['dot warn', 'Working…'];
  if (p.state.running) return ['dot ok', p.state.procs.length ? 'Running' : 'Ready'];
  return ['dot', p.kind === 'empty' ? 'Empty' : 'Stopped'];
}

function projectsPage() {
  const clone = h('input', { type: 'text', placeholder: 'Or bring one from a repository: https://github.com/you/app.git', 'aria-label': 'Repository address to clone' });
  const doClone = () => {
    const url = clone.value.trim();
    if (!url) { clone.focus(); return; }
    task(api('POST', '/api/projects/clone', { url }), 'Cloning and setting up', 'Cloned, set up and running');
  };
  clone.addEventListener('keydown', (e) => { if (e.key === 'Enter') doClone(); });
  const head = h('div', { class: 'page-head' },
    h('div', {}, h('h1', {}, 'Projects'), h('p', {}, 'Every folder in your projects folder is a project: OWN DevKit reads what it is, installs the versions it needs, and runs it. Drop one in, or start a new one.')),
    h('div', { class: 'row' }, h('button', { class: 'btn', onclick: () => act(api('POST', '/api/open', { what: 'projects' })) }, ico('folder'), 'Folder'),
      h('button', { class: 'btn primary', onclick: newProject }, ico('plus'), 'New project')));
  const bar = h('div', { class: 'clone' }, ico('branch'), clone, h('button', { class: 'btn', onclick: doClone }, 'Clone and run'));
  if (!S.projects.length) {
    return [head, bar, h('div', { class: 'empty' }, h('h2', {}, 'No projects yet'),
      h('p', {}, 'Start one from a template, clone one, or put a folder in ', h('code', {}, S.d.projectsDir), '.'),
      h('button', { class: 'btn primary', onclick: newProject }, ico('plus'), 'New project'))];
  }
  return [head, bar, h('div', { class: 'grid' }, S.projects.map(card))];
}

function card(p) {
  const [dot, label] = stateOf(p);
  // the project's own language and its version in one chip: PHP 8.4, Node.js 24.22
  const own = (p.versions || {})[p.kind === 'php' ? 'php' : p.kind === 'node' ? 'node' : ''];
  const chips = [h('span', { class: 'chip accent' }, own && !/[0-9]/.test(p.title) ? `${p.title} ${own.split('.').slice(0, 2).join('.')}` : p.title)];
  for (const [t, v] of Object.entries(p.versions || {})) if (v && t !== 'composer' && !(t === p.kind)) chips.push(h('span', { class: 'chip' }, `${(tool(t) || { title: t }).title} ${v.split('.').slice(0, 2).join('.')}`));
  if (p.dbTool) chips.push(h('span', { class: 'chip' }, (tool(p.dbTool) || { title: p.dbTool }).title));
  const g = p.git || {};
  const gitLine = g.repo ? [g.branch || 'detached', g.ahead ? `${g.ahead} ahead` : null, g.behind ? `${g.behind} behind` : null, g.changed ? `${g.changed} changed` : 'clean'].filter(Boolean).join(' · ') : null;
  return h('button', { class: 'card', onclick: () => openSheet(p.name), 'aria-label': `${p.name}: ${p.title}, ${label}` },
    preview(p),
    h('div', { class: 'body2' },
      h('div', { class: 'title' }, h('b', {}, p.name), h('span', { class: 'pill' }, h('span', { class: dot }), label)),
      h('div', { class: 'chips' }, chips),
      gitLine ? h('div', { class: 'git' }, ico('branch', 14), gitLine) : null,
      p.network || p.public ? h('div', { class: 'git' }, ico('share', 14), [p.network ? 'on your network' : null, p.public ? 'public link' : null].filter(Boolean).join(' · ')) : null));
}

const TEMPLATES = [
  ['laravel', 'Laravel', 'PHP, Composer, Vite'], ['wordpress', 'WordPress', 'PHP, its database, wp-config.php'], ['venturi', 'Venturi', 'Sales funnels and checkout, installed'], ['next', 'Next.js', 'React, Node.js'],
  ['django', 'Django', 'Python, its own .venv'], ['rails', 'Rails', 'Ruby, SQLite, its compilers'], ['go', 'Go', 'A small web server'], ['php', 'PHP page', 'index.php'], ['html', 'HTML page', 'index.html'], ['', 'Empty folder', 'Bring your own'],
];

// templatesHere: the ones whose tools this system's kit has.
const templatesHere = () => TEMPLATES.filter(([id]) => ['php', 'html', ''].includes(id) || !S.d.templates || S.d.templates.includes(id));

function newProject(pick) {
  let chosen = typeof pick === 'string' ? pick : 'laravel';
  const name = h('input', { type: 'text', placeholder: 'my-shop', 'aria-label': 'Project name' });
  const err = h('div', { class: 'notice bad', hidden: true });
  const tiles = h('div', { class: 'tpls' });
  const draw = () => tiles.replaceChildren(...templatesHere().map(([id, t, s]) => h('button', { class: chosen === id ? 'tpl on' : 'tpl', 'aria-pressed': chosen === id ? 'true' : 'false', onclick: () => { chosen = id; draw(); } }, h('b', {}, t), h('span', {}, s))));
  draw();
  const close = modal([h('h3', {}, 'New project'),
    h('div', { class: 'field' }, h('label', {}, 'Name'), name), h('div', { class: 'field' }, h('label', {}, 'Start from'), tiles),
    h('p', { class: 'small muted' }, (templatesHere().some(([id]) => id === 'rails') ? 'Laravel, Next.js, Django and Rails come from their makers\' own starters (composer, npx, pip, gem)' : 'Laravel, Next.js and Django come from their makers\' own starters (composer, npx, pip)') + ', WordPress from wordpress.org, Venturi from its own releases; what they need is installed first.'),
    err,
    h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: () => close() }, 'Cancel'), h('button', { class: 'btn primary', onclick: async () => {
      const n = name.value.trim();
      try {
        if (['php', 'html', ''].includes(chosen)) {
          await api('POST', '/api/projects', { name: n, starter: chosen });
          close(); toast('Project made'); refresh();
        } else {
          const started = api('POST', '/api/projects/template', { name: n, template: chosen });
          await started;
          close();
          task(started, `Making ${n}`, `${n} is made and running`);
        }
      } catch (e) { err.textContent = e.message; err.hidden = false; }
    } }, 'Make it'))]);
  name.focus();
}

// ------------------------------------------------------------ the sheet

function openSheet(name, tab) {
  S.sel = name; S.tab = tab || 'run'; S.log = null; S.share = null;
  drawSheet(); loadSheet();
}
function closeSheet() { S.sel = null; drawSheet(); }

async function loadSheet() {
  const name = S.sel;
  if (!name) return;
  try {
    if (S.tab === 'run') S.log = await api('GET', `/api/projects/${encodeURIComponent(name)}/log`);
    if (S.tab === 'share') S.share = await api('GET', `/api/projects/${encodeURIComponent(name)}/share`);
  } catch (_) { /* gone */ }
  if (S.sel === name) drawSheet();
}

function drawSheet() {
  document.querySelectorAll('.scrim.sheet-scrim, .sheet').forEach((e) => e.remove());
  const p = S.projects.find((x) => x.name === S.sel);
  if (!p) return;
  const [dot, label] = stateOf(p);
  // A PHP or static project is ready whenever Caddy runs (it serves them
  // all), so once it is there's nothing to start or stop: Open is its
  // action. A project with dev servers runs, and stops, with them.
  const running = p.state.running && p.state.procs.length;
  const ready = p.state.running && !p.state.procs.length;
  const runBtn = ready ? null : p.state.procs.length || p.serve || (p.dev && p.dev.length)
    ? (running ? h('button',{ class: 'btn', onclick: () => act(api('POST', '/api/projects/stop', { name: p.name }), `${p.name} stopped`) }, ico('stop', 15), 'Stop')
      : h('button', { class: 'btn primary', disabled: p.busy, onclick: () => run(p) }, ico('play', 15), p.state.pending && p.state.pending.length ? 'Set up and run' : 'Run'))
    : null;
  const sheet = h('aside', { class: 'sheet', 'aria-label': p.name },
    h('div', { class: 'sheet-head' },
      h('div', { class: 'name' }, h('b', {}, p.name), h('span', { class: 'pill' }, h('span', { class: dot }), label),
        h('button', { class: 'btn icon', 'aria-label': 'Close', onclick: closeSheet }, ico('x'))),
      h('div', { class: 'row' }, runBtn,
        p.url ? h('button', { class: 'btn', onclick: () => act(api('POST', '/api/open', { what: 'browser', name: p.name })) }, ico('globe', 15), 'Open') : null,
        h('button', { class: 'btn', onclick: () => act(api('POST', '/api/open', { what: 'code', name: p.name })) }, ico('code', 15), editorTitle()),
        h('button', { class: 'btn', onclick: () => act(api('POST', '/api/terminal', { name: p.name })) }, ico('terminal', 15), 'Terminal'),
        h('button', { class: 'btn icon', title: 'Folder', 'aria-label': 'Open its folder', onclick: () => act(api('POST', '/api/open', { what: 'project', name: p.name })) }, ico('folder', 15))),
      h('div', { class: 'tabs', role: 'tablist' }, [['run', 'Run'], ['share', 'Share'], ['publish', 'Publish'], ['history', 'History']].map(([id, t]) =>
        h('button', { class: S.tab === id ? 'tab on' : 'tab', role: 'tab', 'aria-selected': S.tab === id ? 'true' : 'false', onclick: () => { S.tab = id; if (id === 'publish') delete B.pub[p.name]; if (id === 'history') loadBackups(); drawSheet(); loadSheet(); } }, t)))),
    h('div', { class: 'sheet-body' }, { run: runTab, share: shareTab, publish: publishTab, history: historyTab }[S.tab](p)));
  document.body.append(h('div', { class: 'scrim sheet-scrim', onclick: closeSheet }), sheet);
}

function runTab(p) {
  const out = [];
  const needs = (p.needs || []).map((n) => {
    const t = tool(n.tool) || { title: n.tool };
    const v = (p.versions || {})[n.tool];
    return h('span', { class: 'chip' }, v ? `${t.title} ${v}` : t.service ? t.title : `${t.title}${n.min ? ' ' + n.min + '+' : ''} (to install)`);
  });
  out.push(h('p', { class: 'small muted', style: { margin: 0 } }, describe(p)));
  if (needs.length) out.push(h('div', { class: 'chips' }, needs));
  if (p.database) {
    const db = tool(p.dbTool) || { title: p.dbTool };
    out.push(h('div', { class: 'box proc' }, h('span', { class: db.state && db.state.running ? 'dot ok' : 'dot' }),
      h('div', { class: 'what' }, h('code', {}, p.database), h('span', { class: 'small muted' }, `its database, in ${db.title}`)),
      h('div', { class: 'row' }, dbButtons(p.dbTool, p.database), h('button', { class: 'btn sm', onclick: () => importSQL(p) }, 'Import .sql…'))));
    if (p.state.cut) out.push(h('div', { class: 'notice' }, 'Pulling this database from the server was cut short, so it may not be whole. Pull it again (under Publish), or import it as it was before: ', h('code', {}, p.state.cut)));
  }
  if (p.serve === 'php') out.push(debugRow(p));
  if (p.state.pending && p.state.pending.length) out.push(h('div', { class: 'notice soft' }, 'The first run sets it up: ', h('code', {}, p.state.pending.join(' · '))));
  for (const pr of p.state.procs) {
    out.push(h('div', { class: 'box proc' }, h('span', { class: pr.running ? 'dot ok' : 'dot' }),
      h('div', { class: 'what' }, h('code', {}, pr.show), h('span', { class: 'small muted' }, pr.running ? (pr.serves ? `${p.url} forwards to it (port ${p.state.port})` : 'running') : 'stopped'))));
  }
  if (!p.state.procs.length && p.serve) out.push(h('div', { class: 'box proc' }, h('span', { class: p.state.running ? 'dot ok' : 'dot' }),
    h('div', { class: 'what' }, h('code', {}, p.url), h('span', { class: 'small muted' }, p.serve === 'php' ? (S.d.phpServer === 'apache' ? `Apache with PHP ${(p.versions || {}).php || ''}, behind Caddy: its .htaccess works` : `Caddy with PHP ${(p.versions || {}).php || ''}`) : 'Caddy, its files as they are'))));
  for (const n of p.notes || []) out.push(h('p', { class: 'small muted', style: { margin: 0 } }, n));
  const logs = S.log ? Object.entries(S.log).filter(([, v]) => v && v.trim()) : [];
  for (const [k, v] of logs) {
    const box = h('div', { class: 'log' }, v.trim().split('\n').slice(-60).join('\n'));
    out.push(h('div', { class: 'small dim' }, k === 'setup' ? 'Setup' : k), box);
    requestAnimationFrame(() => { box.scrollTop = box.scrollHeight; });
  }
  return out;
}

function describe(p) {
  if (p.kind === 'empty') return 'An empty folder: put a project in it, or start one from a template.';
  if (p.twin) return `${p.title}.`;
  if (p.kind === 'folder') return 'A folder OWN DevKit doesn\'t recognise: Caddy serves its files as they are.';
  const how = p.serve === 'proxy' ? `Its dev server runs in the background, and ${p.url} forwards to it.` : p.serve ? `Caddy serves it at ${p.url}.` : 'There\'s nothing to open: it has no dev server.';
  return `${p.title}, read from its own files. ${how}`;
}

function shareTab(p) {
  const sh = S.share;
  if (!sh) return [h('p', { class: 'muted small' }, 'Loading…')];
  const set = (k, v) => task(api('POST', '/api/projects/share', { name: p.name, [k]: v }), v ? (k === 'public' ? 'Getting a public link' : 'Sharing on your networks') : 'Turning it off', null).then(loadSheet);
  const out = [h('p', { class: 'small muted', style: { margin: 0 } }, 'Show it to someone. Each way stays on until you turn it off.')];
  out.push(h('div', { class: 'box share' },
    h('div', { class: 'head' }, h('div', {}, h('b', {}, 'Your networks'), h('span', { class: 'small muted' }, 'Phones and laptops on the same Wi-Fi, and your Tailscale devices')),
      toggle(sh.network, '', (on) => set('network', on), 'Share on your networks')),
    sh.network ? [(sh.lan || []).map((u) => h('span', { class: 'addr' }, u)), sh.tailnet ? h('span', { class: 'addr' }, sh.tailnet) : null,
      !(sh.lan || []).length ? h('span', { class: 'small muted' }, `This ${pc()} isn't on a network right now.`) : null,
      h('span', { class: 'small dim' }, onMac() ? 'If the Mac\'s firewall is on, it may ask once whether Caddy may accept connections: allow it.' : 'Windows may ask once whether Caddy may accept connections: allow it on private networks.')] : null,
    !sh.tailscale ? h('span', { class: 'small dim' }, `With Tailscale on this ${pc()}, your own devices reach it from anywhere too.`) : null));
  out.push(h('div', { class: 'box share' },
    h('div', { class: 'head' }, h('div', {}, h('b', {}, 'A public link'), h('span', { class: 'small muted' }, 'Anyone with the link, anywhere, through a Cloudflare tunnel: no account, no router settings.')),
      toggle(sh.public, '', (on) => set('public', on), 'A public link')),
    sh.public ? (sh.publicUrl ? h('span', { class: 'addr' }, sh.publicUrl) : h('span', { class: 'small muted' }, sh.publicDown ? 'Not running. It starts again with the web server; or turn it off and on for a new link.' : 'Getting it ready: a new link takes up to 20 seconds until anyone can open it…')) : null));
  if (sh.qr) {
    const code = h('div', { class: 'code', role: 'img', 'aria-label': `QR code for ${sh.qrFor}` });
    code.innerHTML = sh.qr; // our own SVG, drawn from the address
    out.push(h('div', { class: 'box qr' }, code, h('div', { style: { display: 'grid', gap: '6px' } }, h('b', {}, 'Open it on your phone'),
      h('span', { class: 'small muted' }, sh.publicUrl ? 'The public link works on any network.' : 'The phone must be on the same Wi-Fi.'), h('span', { class: 'addr' }, sh.qrFor))));
  }
  return out;
}

// ------------------------------------------------------------ pulse

function evRow(e) {
  const cls = e.kind === 'mail' ? 'ev mail' : `ev ${e.level}`;
  return h('div', { class: cls }, h('span', { class: 't' }, e.t), h('span', { class: 'k' }, e.kind), h('span', { class: 'a' }, e.app), h('span', { class: 'x', title: e.text }, e.text), h('span', { class: 'r' }, e.tail || ''));
}

function pulsePage() {
  const visits = S.pulse.filter((e) => /^[A-Z]+$/.test(e.kind));
  const d = new Date(), nowS = d.getHours() * 3600 + d.getMinutes() * 60 + d.getSeconds();
  const secs = (t) => { const [a, b, c] = t.split(':').map(Number); return a * 3600 + b * 60 + c; };
  const lastMin = visits.filter((e) => nowS - secs(e.t) >= 0 && nowS - secs(e.t) < 60).length;
  let slow = null;
  for (const e of visits) { const m = /(\d+) ms/.exec(e.tail || ''); if (m && (!slow || +m[1] > slow.ms)) slow = { ms: +m[1], e }; }
  const mails = S.pulse.filter((e) => e.kind === 'mail').length;
  const warns = S.pulse.filter((e) => e.level === 'warn' || e.level === 'error').length;
  return [h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, 'Pulse'), h('p', {}, 'What your projects do, as it happens: visits, emails caught, PHP warnings, dev servers\' output.'))),
    h('div', { class: 'stats' },
      h('div', { class: 'stat' }, h('span', {}, 'Visits, last minute'), h('b', {}, lastMin)),
      h('div', { class: 'stat' }, h('span', {}, 'Slowest page'), h('b', {}, slow ? `${slow.ms} ms` : '–'), slow ? h('small', {}, `${slow.e.app} ${slow.e.text}`) : null),
      h('div', { class: 'stat' }, h('span', {}, 'Emails caught'), h('b', {}, mails)),
      h('div', { class: warns ? 'stat warn' : 'stat' }, h('span', {}, 'Warnings and errors'), h('b', {}, warns))),
    h('div', { class: 'feed', id: 'feed', role: 'log' }, feedRows(100))];
}

function feedRows(n) {
  const list = S.pulse.slice(-n).reverse();
  return list.length ? list.map(evRow) : [h('p', { class: 'small muted', style: { margin: '10px 16px' } }, 'Quiet so far. Open a project in the browser: visits, emails and errors show up here as they happen.')];
}

function dock() {
  return h('div', { class: 'dock' }, h('div', { class: 'dockbar' }, h('span', { class: S.pulse.length ? 'dot ok' : 'dot' }), 'Pulse', h('span', { style: { flex: 1 } }),
    h('button', { class: 'link', onclick: () => go('pulse') }, 'Open')), h('div', { id: 'dock-feed' }, dockRows()));
}
function dockRows() { const l = S.pulse.slice(-3).reverse(); return l.length ? l.map(evRow) : [h('div', { class: 'ev' }, h('span', { class: 't' }, ''), h('span', { class: 'k' }, ''), h('span', { class: 'a' }, ''), h('span', { class: 'x dim' }, 'Nothing yet.'))]; }

function drawFeeds() {
  if (S.view === 'pulse') {
    const a = document.activeElement;
    if (!(a && a.tagName === 'INPUT') && !pal) render();
    return;
  }
  const d = document.getElementById('dock-feed');
  if (d) d.replaceChildren(...dockRows());
}

// ------------------------------------------------------------ my kit

function kitPage() {
  const tabs = [['editors', 'Editors'], ['tools', 'Tools'], ['stacks', 'Stacks'], ['you', 'You']];
  return [h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, 'My kit'),
    h('p', {}, onMac() ? (S.d.portable ? 'Your tools, databases, Git identity and projects, all in this folder. Plug its drive into another Mac and open OWN DevKit there. ' : 'Your tools, editors and identity. ') + 'Official builds, each checked against a SHA-256 pinned in this release; PHP and MariaDB, which have none for Macs, are built from their own source.'
      : S.d.portable ? 'Your editors with their extensions, your tools, your Git identity and your projects, all in this folder. Plug it into any Windows PC and open OWN DevKit: nothing to install, nothing left behind.'
      : 'Your editors, tools and identity. Official builds, each checked against a SHA-256 pinned in this release.'))),
  h('div', { class: 'tabs', role: 'tablist', style: { marginBottom: '16px' } }, tabs.map(([id, t]) => h('button', { class: S.kit === id ? 'tab on' : 'tab', role: 'tab', 'aria-selected': S.kit === id ? 'true' : 'false', onclick: () => { S.kit = id; render(); } }, t))),
  { editors: editorsTab, tools: toolsTab, stacks: stacksTab, you: youTab }[S.kit]()];
}

// editorCtl opens projects in an editor from now on, or says it does.
const editorCtl = (t) => h('div', { class: 'ctl' }, t.name === S.d.editor ? h('span', { class: 'chip accent' }, 'Opens projects')
  : h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/settings', { editor: t.name }), `Projects open in ${t.title}`) }, 'Open projects in it'));

// foundEditors are the ones the PC or the Mac has, found by themselves.
const foundEditors = () => h('div', { class: 'list' }, apps().map((t) => h('div', { class: 'trow' }, h('span', { class: 'mark k-editor' }, MARK[t.name.replace(/^pc-/, '')] || t.title.slice(0, 2)),
  h('div', { class: 'nm' }, h('b', {}, t.title), h('span', {}, t.name === S.d.editor ? 'projects open in it' : onMac() ? 'in Applications' : 'with its own settings')), h('span'), editorCtl(t))));

function macEditorsTab() {
  return [apps().length ? foundEditors()
    : h('div', { class: 'notice soft' }, 'No editor found in Applications. Get the one you like, and OWN DevKit finds it by itself.'),
  h('p', { class: 'small muted' }, 'The editors in your Applications folder: VS Code, VSCodium, Cursor, Windsurf, Antigravity IDE, Zed, Sublime Text, Nova, BBEdit, Xcode, the JetBrains ones and more. A project opened from here has your kit\'s tools in the editor\'s own terminal.')];
}

function editorsTab() {
  if (onMac()) return macEditorsTab();
  const eds = S.d.tools.filter((t) => t.kind === 'editor');
  const have = eds.filter((t) => t.active), rest = eds.filter((t) => !t.active);
  return [
    have.length ? h('div', { class: 'list' }, have.map((t) => h('div', { class: 'trow' }, h('span', { class: 'mark k-editor' }, MARK[t.name] || t.name.slice(0, 2)),
      h('div', { class: 'nm' }, h('b', {}, t.title), h('span', {}, `${t.active} · ${t.name === S.d.editor ? 'projects open in it' : 'kept portable'}`)),
      h('span', { class: 'small muted' }, t.license), editorCtl(t))))
      : h('div', { class: 'notice soft' }, apps().length ? 'No editor in the kit yet: projects open in one this PC has. One you add here travels with the kit, its extensions and settings too.'
        : 'No editor in the kit yet. Add one: its extensions and settings stay in the kit, the same on every PC.'),
    apps().length ? [h('h2', { class: 'sec' }, 'On this PC'), foundEditors()] : null,
    h('h2', { class: 'sec' }, 'Add an editor'),
    h('div', { class: 'addgrid' }, rest.map(addCard)),
    h('p', { class: 'small muted' }, 'Editors installed on this PC are found by themselves: VS Code, VSCodium, Cursor, Windsurf, Antigravity IDE, Zed, Sublime Text, Notepad++ and the JetBrains ones. They keep their own settings; a project opened from here has your kit\'s tools in the editor\'s own terminal.')];
}

function addCard(t) {
  const avail = t.versions.filter((v) => !v.installed && v.line);
  const sel = avail.length > 1 ? h('select', { 'aria-label': `${t.title} version` }, avail.map((v) => h('option', { value: v.version }, v.version))) : null;
  return h('div', { class: 'acard' }, h('div', { class: 'h' }, h('span', { class: `mark k-${t.kind}` }, MARK[t.name] || t.name.slice(0, 3)), h('b', {}, t.title),
    t.busy ? h('span', { class: 'pill' }, h('span', { class: 'dot warn' }), 'busy') : null),
    h('p', {}, t.description), h('div', { class: 'row' }, sel, h('button', { class: 'btn sm primary', disabled: t.busy, onclick: () => install(t, sel ? sel.value : (avail[0] || t.versions[0]).version) }, 'Add')));
}

function install(t, version) { task(api('POST', '/api/install', { tool: t.name, version }), `Getting ${t.title} ${version}`, `${t.title} ${version} is in your kit`); }

function toolsTab() {
  const tools = S.d.tools.filter((t) => t.kind !== 'editor' && t.name !== 'xdebug'); // Xdebug goes with PHP
  const have = tools.filter((t) => installedOf(t).length), rest = tools.filter((t) => !installedOf(t).length);
  return [have.length ? h('div', { class: 'list' }, have.map(toolRow)) : h('div', { class: 'notice soft' }, 'Nothing yet: running a project installs what it needs, or add tools below.'),
    h('h2', { class: 'sec' }, 'Add tools'), h('div', { class: 'addgrid' }, rest.map(addCard))];
}

function toolRow(t) {
  const inst = installedOf(t);
  const open = S.open === t.name;
  const sel = h('select', { 'aria-label': `${t.title} version in use`, disabled: t.busy || inst.length < 2 }, inst.map((v) => h('option', { value: v.version, selected: v.active }, v.version)));
  sel.addEventListener('change', () => use(t, sel.value));
  const svc = t.service ? [h('span', { class: 'pill' }, h('span', { class: t.state.running ? 'dot ok' : t.state.taken ? 'dot warn' : 'dot' }), t.state.running ? `running :${t.state.port}` : t.state.taken ? `port ${t.state.port} taken` : 'stopped'),
    h('button', { class: t.state.running ? 'btn sm' : 'btn sm primary', disabled: t.busy, onclick: () => task(() => api('POST', '/api/service', { tool: t.name, action: t.state.running ? 'stop' : 'start' }), `${t.state.running ? 'Stopping' : 'Starting'} ${t.title}`) }, t.state.running ? 'Stop' : 'Start')] : [];
  const row = h('div', { class: 'trow' }, h('span', { class: `mark k-${t.kind}` }, MARK[t.name] || t.name.slice(0, 3)),
    h('div', { class: 'nm' }, h('b', {}, t.title), h('span', {}, inst.length > 1 ? `${inst.length} versions` : t.license || '')),
    h('div', { class: 'row' }, svc),
    h('div', { class: 'ctl' }, sel, DBTOOLS.includes(t.name) ? h('button', { class: 'btn sm', onclick: () => openDB(t.name) }, 'Open')
      : (t.bin || []).length ? toggle(t.path, 'PATH', (on) => act(api('POST', '/api/path', { tool: t.name, on }), on ? `${t.title} is on PATH for new terminals` : `${t.title} is off PATH`), (t.pathDirs || []).join('\n')) : null,
      h('button', { class: 'btn sm icon', 'aria-expanded': open ? 'true' : 'false', 'aria-label': `More about ${t.title}`, onclick: () => { S.open = open ? null : t.name; render(); } }, open ? '−' : '+')));
  return open ? [row, h('div', { style: { padding: '4px 14px 14px 62px', borderTop: '1px solid var(--line)' } }, toolDetails(t))] : row;
}

function toolDetails(t) {
  const inst = installedOf(t), avail = t.versions.filter((v) => !v.installed && v.line);
  const out = [h('p', { class: 'small muted' }, t.description)];
  if (t.service) {
    out.push(h('div', { class: 'row', style: { margin: '6px 0' } }, h('code', { class: 'small' }, t.state.note || ''),
      t.service.ui && t.state.running ? h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/open', { what: 'url', name: t.name === 'caddy' ? 'http://localhost' + (t.state.port === 80 ? '' : ':' + t.state.port) : t.state.ui })) }, 'Open') : null,
      !t.state.running ? portEditor(t) : null,
      toggle(t.autostart, 'Start with OWN DevKit', (on) => act(api('POST', '/api/service', { tool: t.name, action: 'autostart', on })))));
    if (['mariadb', 'mysql', 'postgresql'].includes(t.name)) out.push(h('div', { class: 'row', style: { margin: '6px 0' } }, dbButtons(t.name, '')));
  }
  out.push(h('div', { class: 'chips', style: { margin: '6px 0' } }, inst.map((v) => h('span', { class: 'chip' }, v.version, v.sizeMb ? ` · ${v.sizeMb} MB` : '', v.active ? ' · in use' : '',
    !v.active ? h('button', { class: 'link', style: { marginLeft: '6px' }, 'aria-label': `Remove ${t.title} ${v.version}`, onclick: () => { if (confirm(`Remove ${t.title} ${v.version}?`)) actOrTask(api('POST', '/api/remove', { tool: t.name, version: v.version }), `Removing ${t.title} ${v.version}`, 'Removed'); } }, 'remove') : null))));
  if (avail.length) {
    const add = h('select', { 'aria-label': `${t.title} version to add` }, avail.map((v) => h('option', { value: v.version }, v.version)));
    out.push(h('div', { class: 'row' }, add, h('button', { class: 'btn sm', disabled: t.busy, onclick: () => install(t, add.value) }, 'Add this version'),
      t.takesOwn ? h('button', { class: 'link', onclick: () => ownBuild(t) }, 'or your own build') : null));
  } else if (t.takesOwn) out.push(h('button', { class: 'link', onclick: () => ownBuild(t) }, 'Add your own build'));
  if (t.name === 'php') out.push(h('div', { class: 'row', style: { margin: '6px 0' } }, h('b', { class: 'small' }, 'Step debugging (Xdebug)'),
    inst.map((v) => toggle(!!(S.d.xdebug || {})[v.version], `PHP ${v.version}`, (on) => setXdebug(v.version, on))),
    h('span', { class: 'small muted' }, 'listens on port 9003, as VS Code\'s PHP Debug does')));
  if (t.name === 'php' && t.active) out.push(extensionsBlock(t));
  return out;
}

function portEditor(t) {
  const port = h('input', { type: 'number', min: t.name === 'caddy' ? 80 : 1024, max: 65535, value: t.state.port, style: { width: '96px' }, 'aria-label': `${t.title} port` });
  return h('span', { class: 'row' }, port, h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/service', { tool: t.name, action: 'port', port: +port.value }), `${t.title} will use port ${port.value}`) }, 'Change port'));
}

function extensionsBlock(t) {
  const v = t.active, grid = h('div', { class: 'row', style: { margin: '6px 0' } });
  const filter = h('input', { type: 'search', placeholder: 'Find an extension', 'aria-label': 'Find an extension' });
  const draw = () => {
    const list = S.ext[v];
    if (!list) { grid.replaceChildren(h('span', { class: 'small muted' }, 'Loading…')); return; }
    const q = filter.value.trim().toLowerCase();
    const mine = list.filter((x) => !x.builtIn), always = list.filter((x) => x.builtIn && (!q || x.name.includes(q)));
    grid.replaceChildren(always.length ? h('span', { class: 'small muted' }, `Part of this PHP, always on: ${always.map((x) => x.name).join(', ')}`) : '', ...mine.filter((x) => q ? x.name.includes(q) : S.extAll || x.on).map((x) => toggle(x.on, x.name, (on) => { x.on = on; act(api('POST', '/api/php/extension', { version: v, name: x.name, on }), `${x.name} ${on ? 'on' : 'off'} (restart Caddy to use it in sites)`); })));
  };
  filter.addEventListener('input', draw);
  if (!S.ext[v]) api('GET', `/api/php/${encodeURIComponent(v)}/extensions`).then((l) => { S.ext[v] = l; draw(); }).catch(() => {});
  draw();
  return h('div', {}, h('div', { class: 'row' }, h('b', { class: 'small' }, `PHP ${v} extensions`), filter, onMac() ? null : h('button', { class: 'link', onclick: () => { S.extAll = !S.extAll; draw(); } }, S.extAll ? 'only the ones on' : 'all of them')), grid);
}

function ownBuild(t) {
  const version = h('input', { type: 'text', placeholder: '1.0.0-mine', 'aria-label': 'Version' });
  const path = h('input', { type: 'text', placeholder: folderExample(onMac() ? 'builds/' + t.name : 'Builds\\' + t.name), 'aria-label': 'Folder or archive' });
  const err = h('div', { class: 'notice bad', hidden: true });
  const close = modal([h('h3', {}, `Your own ${t.title}`), h('p', { class: 'small muted' }, 'A folder, or a .zip or .tar.gz with it inside. It becomes a version of its own.'),
    h('div', { class: 'field' }, h('label', {}, 'Folder or archive (full path)'), path), h('div', { class: 'field' }, h('label', {}, 'Call this version'), version), err,
    h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: () => close() }, 'Cancel'), h('button', { class: 'btn primary', onclick: async () => {
      try { const p = api('POST', '/api/local', { tool: t.name, version: version.value.trim(), path: path.value.trim() }); await p; close(); task(p, `Adding your ${t.title}`, 'Added'); }
      catch (e) { err.textContent = e.message; err.hidden = false; }
    } }, 'Add it'))]);
  path.focus();
}

function stacksTab() {
  const file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => {
    const f = file.files[0];
    if (f) task(api('POST', '/api/stackfile', { content: await f.text() }), `Setting up ${f.name}`, 'Stack set up');
  } });
  const save = async () => {
    try {
      const st = await api('GET', '/api/stackfile');
      const a = h('a', { href: URL.createObjectURL(new Blob([JSON.stringify(st, null, 2)], { type: 'application/json' })), download: 'own-stack.json' });
      document.body.append(a); a.click(); a.remove();
      toast('Saved own-stack.json: a teammate loads it here');
    } catch (e) { problem(e); }
  };
  return [h('div', { class: 'row', style: { marginBottom: '12px' } }, h('button', { class: 'btn', onclick: save }, 'Save my stack'), h('button', { class: 'btn', onclick: () => file.click() }, 'Load a stack file'), file),
    h('div', { class: 'list' }, (S.presets || []).map((p) => h('div', { class: 'trow', style: { gridTemplateColumns: 'minmax(0,1fr) auto' } },
      h('div', { class: 'nm' }, h('b', {}, p.title), h('span', {}, p.description)),
      h('button', { class: p.ready ? 'btn sm' : 'btn sm primary', onclick: () => task(() => api('POST', '/api/presets', { id: p.id }), `Setting up ${p.title}`, `${p.title} is ready`) }, p.ready ? 'Start its services' : 'Set it up'))))];
}

function youTab() {
  const name = h('input', { type: 'text', placeholder: 'Your name', 'aria-label': 'Name for Git' });
  const email = h('input', { type: 'text', placeholder: 'you@example.com', 'aria-label': 'Email for Git' });
  api('GET', '/api/git/identity').then((r) => { name.value = r.name || ''; email.value = r.email || ''; }).catch(() => {});
  return [h('div', { class: 'split' },
    h('section', { class: 'panel' }, h('h2', {}, 'Who you are, to Git'),
      h('p', { class: 'small muted' }, S.d.portable ? `Kept in the kit (${onMac() ? 'data/git/gitconfig' : 'data\\git\\gitconfig'}), so your commits are yours on any ${pc()}; the ${pc()}'s own Git settings are left alone.` : `Your Git name and email on this ${pc()}.`),
      h('div', { class: 'field' }, h('label', {}, 'Name'), name), h('div', { class: 'field' }, h('label', {}, 'Email'), email),
      h('button', { class: 'btn primary', onclick: () => act(api('POST', '/api/git/identity', { name: name.value, email: email.value }), 'Saved') }, 'Save')),
    h('section', { class: 'panel' }, h('h2', {}, 'Where it lives'), h('p', {}, h('code', {}, S.d.root)),
      h('p', { class: 'small muted' }, S.d.portable ? 'Portable: everything is in this folder. Terminals and editors opened from here get your tools, your Git identity and your editor\'s settings.' + (S.d.noLinks ? ' This drive can\'t hold folder links (exFAT or FAT32), so PATH names each version itself; that\'s fine.' : '')
          + (!S.d.onDrive ? '' : onMac() ? ' Eject the drive as you always do: OWN DevKit stops everything that runs from it, and quits.' : ' Before you unplug the drive, quit OWN DevKit in the menu of its tray icon: that stops everything that runs from it.')
        : onMac() ? 'Installed for you, no administrator needed: your tools, databases and settings are all in this folder. For a kit on a drive of its own, see the README.'
          : 'Installed for you, with no admin rights. For a portable kit, put OWN DevKit in a folder with an empty portable.txt beside it.'),
      h('div', { class: 'row' }, h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/open', { what: 'root' })) }, 'Open folder'), h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/open', { what: 'logs' })) }, 'Open logs'))))];
}

// ------------------------------------------------------------ settings

// ---- debugging

function setXdebug(version, on) {
  task(api('POST', '/api/xdebug', { version, on }), `${on ? 'Turning Xdebug on' : 'Turning Xdebug off'} for PHP ${version}`,
    on ? `Xdebug is on for PHP ${version}: start listening in your editor, then load a page` : `Xdebug is off for PHP ${version}`);
}

// debugRow: step debugging for a PHP project, on the PHP version it uses.
function debugRow(p) {
  const v = (p.versions || {}).php;
  if (!v) return null;
  const on = !!(S.d.xdebug || {})[v];
  return h('div', { class: 'box proc' }, h('span', { class: on ? 'dot ok' : 'dot' }),
    h('div', { class: 'what' }, h('b', { class: 'small' }, 'Step debugging'), h('span', { class: 'small muted' }, on ? `Xdebug is on for PHP ${v}: every page stops at your breakpoints while your editor listens on port 9003` : `Xdebug, for PHP ${v}`)),
    h('div', { class: 'row' }, toggle(on, 'Xdebug', (o) => setXdebug(v, o)),
      h('button', { class: 'btn sm', onclick: () => follow(api('POST', '/api/projects/vscode-debug', { name: p.name }), 'Setting VS Code up').then((j) => toast((j.result || {}).did || 'Done')).catch((e) => problem(e)) }, 'Set VS Code up')));
}

// importSQL loads a .sql file the person picks into a project's database.
function importSQL(p) {
  const input = h('input', { type: 'file', accept: '.sql,text/plain', style: { display: 'none' } });
  input.addEventListener('change', () => {
    const f = input.files[0];
    input.remove();
    if (!f || !confirm(`Load ${f.name} into ${p.database}? Tables it has replace the ones there now.`)) return;
    const up = fetch(`/api/db/import?project=${encodeURIComponent(p.name)}`, { method: 'POST', body: f, headers: { 'Content-Type': 'application/sql' } })
      .then(async (r) => { const d = await r.json().catch(() => ({})); if (!r.ok) throw new Error(d.error || r.statusText); return d; });
    task(up, `Loading ${f.name} into ${p.database}`, `${f.name} is in ${p.database}`);
  });
  document.body.append(input);
  input.click();
}

// ---- the database browsers, and HTTPS

const DBTOOLS = ['adminer', 'phpmyadmin'];

function openDB(name, dbTool, database) {
  act(api('POST', '/api/dbtool', { tool: name, dbTool: dbTool || '', database: database || '' }), 'Opening it in your browser');
}

// dbButtons open a kit database (and one of its databases) in each
// database browser that's in the kit, or offer to add Adminer.
function dbButtons(dbTool, database) {
  const out = [];
  for (const name of DBTOOLS) {
    const t = tool(name);
    if (!t || !installedOf(t).length || (name === 'phpmyadmin' && dbTool === 'postgresql')) continue;
    out.push(h('button', { class: 'btn sm', onclick: () => openDB(name, dbTool, database) }, `Open in ${t.title}`));
  }
  const a = tool('adminer');
  if (!out.length && a) out.push(h('button', { class: 'btn sm', disabled: a.busy, onclick: () => install(a, a.versions[0].version) }, 'Add Adminer to browse it'));
  return out;
}

function trustCA(on) {
  act(api('POST', '/api/https/trust', { on }), on ? `Trusted on this ${pc()}: reload your pages` : `No longer trusted on this ${pc()}`);
}

// httpsPanel: projects over HTTPS, with the web server's own certificate
// authority, which this user trusts once.
function httpsPanel(d) {
  const x = d.https || {}, ca = x.ca;
  const port = h('input', { type: 'number', min: 443, max: 65535, value: x.port || 443, style: { width: '110px' }, 'aria-label': 'HTTPS port' });
  const where = `https://NAME.localhost${x.port && x.port !== 443 ? ':' + x.port : ''}`;
  return h('section', { class: 'panel' }, h('h2', {}, 'HTTPS'),
    h('div', { class: 'row' }, toggle(!!x.on, 'Projects answer over HTTPS too', (on) => act(api('POST', '/api/https', { on, port: +port.value }), on ? `Projects answer at ${where}` : 'HTTPS is off')),
      h('span', { class: 'small muted' }, 'on port'), port,
      h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/https', { on: !!x.on, port: +port.value }), `HTTPS uses port ${port.value}`) }, 'Change port')),
    h('p', { class: 'small muted' }, `Each project also answers at ${where}, with a certificate from a certificate authority of OWN DevKit's own, made in the kit: secure cookies, sign-in callbacks and service workers work as they do online, and the project's links use HTTPS. If something else has port 443 (${onMac() ? '' : 'IIS, '}another web server), use 8443.`),
    x.on ? (ca ? [
      h('div', { class: 'row' }, h('span', { class: 'pill' }, h('span', { class: ca.trusted ? 'dot ok' : 'dot warn' }), ca.trusted ? `Trusted on this ${pc()}` : `Not trusted on this ${pc()} yet`),
        ca.trusted ? h('button', { class: 'btn sm', onclick: () => trustCA(false) }, 'Stop trusting it') : h('button', { class: 'btn sm primary', onclick: () => trustCA(true) }, `Trust it on this ${pc()}`)),
      h('p', { class: 'small muted', style: { marginBottom: 0 } }, `Trusting it is for ${onMac() ? 'you only, in your own keychain, and the Mac asks for your password. Safari' : 'this Windows user only, and Windows asks you to confirm. Edge'} and Chrome then show the padlock, and Node.js projects started from OWN DevKit trust it too. On another ${pc()}, a portable kit asks again. ${ca.name}, until ${new Date(ca.until).toLocaleDateString()}; SHA-256 fingerprint ${ca.fingerprint.match(/.{2}/g).join(':').toUpperCase()}.`)]
      : h('p', { class: 'small muted', style: { marginBottom: 0 } }, 'The web server makes the certificate authority when it next starts: start Caddy (or run a project), then trust it here.')) : null);
}

// desktopPanel: the tray icon (a Mac's menu bar), and starting at sign-in.
function desktopPanel(d) {
  const dk = d.desktop || {};
  if (!dk.supported) return null;
  return h('section', { class: 'panel' }, h('h2', {}, onMac() ? 'Menu bar and startup' : 'Tray and startup'),
    h('div', { class: 'row' }, toggle(!!dk.tray, `Keep running in the ${tray()} when the window is closed`, (on) => act(api('POST', '/api/desktop', { tray: on }), on ? `OWN DevKit stays in the ${tray()} when you close it` : 'Closing the window quits OWN DevKit'))),
    h('p', { class: 'small muted' }, onMac() ? 'In the menu bar, backups keep their schedule and what you run keeps running. Click its icon there, or open OWN DevKit again, to see the window; its menu backs up, stops everything or quits.'
      : 'In the tray, backups keep their schedule and what you run keeps running. Click the tray icon, or start OWN DevKit again, to open the window; its menu backs up, stops everything or quits.'),
    h('div', { class: 'row' }, toggle(!!dk.startWithWindows, onMac() ? 'Open when you sign in' : 'Start with Windows', (on) => act(api('POST', '/api/desktop', { startWithWindows: on }), on ? `OWN DevKit starts in the ${tray()} when you sign in` : onMac() ? 'OWN DevKit no longer opens when you sign in' : 'OWN DevKit no longer starts with Windows'))),
    h('p', { class: 'small muted', style: { marginBottom: 0 } }, `It starts in the ${tray()} when you sign in, with the services you set to start with it.${!d.portable ? '' : onMac() ? ' From an external drive, it opens only if the drive is there when you sign in.' : ' From a USB stick, it starts when the stick is in; on another drive letter, it finds itself again the next time you open it.'}${dk.other ? ` Turning it on replaces the other OWN DevKit set to ${onMac() ? 'open at sign-in' : 'start with Windows'} (${dk.other}).` : ''}`));
}

function settingsPage() {
  const d = S.d, u = d.update || {};
  const projects = h('input', { type: 'text', value: d.projectsDir, 'aria-label': 'Projects folder' });
  const port = h('input', { type: 'number', min: 80, max: 65535, value: d.webPort, style: { width: '110px' }, 'aria-label': 'Web port' });
  const when = u.checked ? new Date(u.checked).toLocaleString() : null;
  return [h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, 'Settings'))),
    h('section', { class: 'panel' }, h('h2', {}, 'Projects'),
      h('div', { class: 'field' }, h('label', {}, 'Projects folder: each folder in it is a project'), projects),
      h('div', { class: 'field' }, h('label', {}, 'Web port: 80 gives plain http://NAME.localhost; 8080 if something else has 80'), port),
      h('button', { class: 'btn primary', onclick: () => act(api('POST', '/api/settings', { projects: projects.value.trim(), webPort: +port.value }), 'Saved') }, 'Save'),
      h('div', { class: 'row', style: { marginTop: '16px' } }, toggle(d.phpServer === 'apache', 'Serve PHP projects with Apache, so their .htaccess rules work', (on) => task(() => api('POST', '/api/phpserver', { apache: on }),
        on ? 'Serving PHP with Apache' : 'Serving PHP with Caddy', on ? 'PHP projects are served by Apache' : 'PHP projects are served by Caddy'))),
      h('p', { class: 'small muted', style: { marginBottom: 0 } }, 'For WordPress permalinks and older PHP apps. Caddy stays in front (NAME.localhost, HTTPS, sharing) and hands PHP projects to Apache, which reads their .htaccess. ' + (d.apacheInKit ? 'Apache is added the first time, a 12 MB download. php_value lines in .htaccess are for mod_php, which Windows\' PHP doesn\'t have' : 'It\'s the Apache the Mac already has, so there\'s nothing to add. php_value lines in .htaccess are for mod_php, which this PHP doesn\'t have') + ': put those settings in php.ini.')),
    httpsPanel(d),
    desktopPanel(d),
    lookPanel(),
    h('section', { class: 'panel' }, h('h2', {}, 'Updates'),
      u.dev ? h('p', { class: 'small muted' }, 'A development build, which doesn\'t update itself.') : [
        h('p', {}, u.available ? `OWN DevKit ${u.available.version} is out.` : u.soon ? `${u.soon}.` : u.error ? `Couldn't check: ${u.error}` : when ? `Up to date (checked ${when}).` : 'Not checked yet.'),
        h('div', { class: 'row' }, h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/update/check', {})) }, 'Check now'),
          u.available && !u.via ? h('button', { class: 'btn sm primary', onclick: updateNow }, 'Update and restart') : null,
          toggle(u.auto, 'Check once a day', (on) => act(api('POST', '/api/settings', { updateCheck: on })))),
        u.via ? h('p', { class: 'small' }, 'Installed with a package manager, which updates it: ', h('code', {}, u.via), '.') : null,
        h('p', { class: 'small muted' }, `A check asks GitHub which release is the latest; nothing about you or this ${pc()} is sent. An update is checked against its SHA-256 list.`)],
      toolsRow(u.tools)),
    serversPanel(),
    h('section', { class: 'panel' }, h('h2', {}, 'About'),
      h('p', {}, `OWN DevKit ${d.version}, part of Project OWN (Open Web Node). Free and open source under the AGPL-3.0.`),
      h('p', { class: 'small muted' }, `Tools come from their makers' own downloads${onMac() ? ' (PHP and MariaDB, which have none for Macs, are built from their source on GitHub)' : ''}, each checked against a SHA-256 pinned in the tool list (of ${(d.catalog || '').slice(0, 10)}). Apart from those, the update check and the links you turn on, nothing is sent anywhere, and nothing runs as administrator.`))];
}

// toolsRow is the tool list's date, and a look for newer tool versions.
function toolsRow(t) {
  if (!t) return null;
  const date = new Date((t.date || '').length === 10 ? t.date + 'T00:00:00Z' : t.date).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
  const when = t.checked ? new Date(t.checked).toLocaleString() : null;
  return h('div', { style: { marginTop: '16px' } },
    h('p', {}, h('b', {}, 'Tool versions: '), t.updated ? `the signed list of ${date}, newer than the one this release came with.` : `the list this release came with, of ${date}.`),
    t.signing ? h('div', { class: 'row' },
      h('button', { class: 'btn sm', onclick: () => act(api('POST', '/api/tools/check', {}), 'Checked') }, 'Check for new tool versions'),
      h('span', { class: 'small muted' }, t.error ? `Couldn't check: ${t.error}` : when ? `Checked ${when}.` : '')) : null,
    h('p', { class: 'small muted' }, 'Once a day, with the update check, OWN DevKit fetches the tool list from GitHub. It takes newer versions of its tools from it only when the list\'s signature checks out with the key built into OWN DevKit, and each download is still checked against its SHA-256.'));
}

// ------------------------------------------------------------ Ctrl+K, ⌘K

let pal = null;

function commands() {
  const out = [];
  const add = (group, label, hint, run) => out.push({ group, label, hint, run });
  for (const p of S.projects) {
    if (p.state.running && p.state.procs.length) add('Stop', `Stop ${p.name}`, p.title, () => act(api('POST', '/api/projects/stop', { name: p.name }), `${p.name} stopped`));
    else if (p.serve || p.state.procs.length) add('Run', `Run ${p.name}`, p.title, () => run(p));
    if (p.url) add('Open', `Open ${p.name} in the browser`, p.url.replace(/^https?:\/\//, ''), () => act(api('POST', '/api/open', { what: 'browser', name: p.name })));
    if (p.database && ['mariadb', 'mysql', 'postgresql'].includes(p.dbTool)) for (const name of DBTOOLS) {
      const t = tool(name);
      if (t && installedOf(t).length && !(name === 'phpmyadmin' && p.dbTool === 'postgresql')) add('Open', `Open ${p.name}'s database in ${t.title}`, p.database, () => openDB(name, p.dbTool, p.database));
    }
    add('Open', `Open ${p.name} in ${editorTitle()}`, '', () => act(api('POST', '/api/open', { what: 'code', name: p.name })));
    add('Open', `Terminal in ${p.name}`, '', () => act(api('POST', '/api/terminal', { name: p.name })));
    if (p.url) add('Share', `Share ${p.name} to my phone`, 'QR', () => { openSheet(p.name, 'share'); if (!p.network) task(api('POST', '/api/projects/share', { name: p.name, network: true }), 'Sharing on your networks').then(loadSheet); });
    if (p.url) add('Share', `Public link for ${p.name}`, 'Cloudflare', () => { openSheet(p.name, 'share'); if (!p.public) task(api('POST', '/api/projects/share', { name: p.name, public: true }), 'Getting a public link').then(loadSheet); });
    if (p.publish) add('Publish', `Publish ${p.name}`, p.publish, () => { openSheet(p.name, 'publish'); publish(p.name); });
    add('Project', `History of ${p.name}`, 'backups', () => openSheet(p.name, 'history'));
    add('Project', `Show ${p.name}`, p.title, () => openSheet(p.name));
  }
  add('Backups', 'Back up now', 'every project and database', () => { go('backups'); backupNow(); });
  add('Stop', 'Stop everything', 'projects, their shares and services', () => task(() => api('POST', '/api/stop-all', {}), 'Stopping everything', 'Everything is stopped'));
  if (S.d.onDrive) add('Stop', leaving(), 'before you unplug the drive', leaveDrive);
  for (const [id, t] of templatesHere()) if (id) add('New', `New ${t} project`, '', () => newProject(id));
  add('New', 'Clone from Git…', '', () => { go('projects'); setTimeout(() => document.querySelector('.clone input')?.focus(), 30); });
  for (const t of S.d.tools) {
    if (t.service && t.active) add(t.state.running ? 'Stop' : 'Start', `${t.state.running ? 'Stop' : 'Start'} ${t.title}`, t.state.running ? `:${t.state.port}` : '', () => task(() => api('POST', '/api/service', { tool: t.name, action: t.state.running ? 'stop' : 'start' }), t.title));
    for (const v of installedOf(t)) if (!v.active) add('Switch', `Use ${t.title} ${v.version}`, '', () => use(t, v.version));
    if (!installedOf(t).length && t.name !== 'xdebug') add('Add', `Add ${t.title}`, t.kind, () => install(t, (t.versions.find((v) => v.line) || t.versions[0]).version));
    if (t.name === 'php') for (const v of installedOf(t)) add('Debug', `${(S.d.xdebug || {})[v.version] ? 'Turn Xdebug off' : 'Turn Xdebug on'} for PHP ${v.version}`, 'step debugging', () => setXdebug(v.version, !(S.d.xdebug || {})[v.version]));
    if (t.kind === 'editor' && t.active && t.name !== S.d.editor) add('Kit', `Open projects in ${t.title}`, '', () => act(api('POST', '/api/settings', { editor: t.name }), `Projects open in ${t.title}`));
  }
  for (const t of apps()) if (t.name !== S.d.editor) add('Kit', `Open projects in ${t.title}`, '', () => act(api('POST', '/api/settings', { editor: t.name }), `Projects open in ${t.title}`));
  for (const [v, t] of [['projects', 'Projects'], ['pulse', 'Pulse'], ['kit', 'My kit'], ['backups', 'Backups'], ['settings', 'Settings']]) add('Go', t, '', () => go(v));
  for (const [id, t] of looks()) add('Look', t, id ? '' : `as your ${pc()} is`, () => setLook(id));
  if (!(S.d.update || {}).dev) add('Go', 'Check for updates', '', () => act(api('POST', '/api/update/check', {}), 'Checked'));
  return out;
}

function openPalette() {
  if (pal || !S.d) return;
  const input = h('input', { type: 'text', placeholder: 'A project, a tool, or what to do', 'aria-label': 'Command', autocomplete: 'off' });
  const list = h('div', { class: 'list2', role: 'listbox' });
  let items = [], idx = 0;
  const all = commands();
  const runCmd = (c) => { closePalette(); c.run(); };
  const draw = () => {
    const words = input.value.toLowerCase().split(/\s+/).filter(Boolean);
    items = all.filter((c) => { const t = `${c.group} ${c.label} ${c.hint}`.toLowerCase(); return words.every((w) => t.includes(w)); }).slice(0, 60);
    idx = Math.min(idx, Math.max(0, items.length - 1));
    list.replaceChildren(...(items.length ? items.map((c, i) => h('button', { class: i === idx ? 'cmd on' : 'cmd', role: 'option', 'aria-selected': i === idx ? 'true' : 'false', onclick: () => runCmd(c), onmousemove: () => { if (idx !== i) { idx = i; draw(); } } },
      h('span', { class: 'g' }, c.group), h('span', { class: 'l' }, c.label), h('span', { class: 'h' }, c.hint))) : [h('p', { class: 'small muted', style: { margin: '12px' } }, 'Nothing matches. Try “run”, “php”, “share” or a project\'s name.')]));
    list.querySelector('.cmd.on')?.scrollIntoView({ block: 'nearest' });
  };
  input.addEventListener('input', () => { idx = 0; draw(); });
  input.addEventListener('keydown', (e) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); idx = Math.min(items.length - 1, idx + 1); draw(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); idx = Math.max(0, idx - 1); draw(); }
    else if (e.key === 'Enter' && items[idx]) { e.preventDefault(); runCmd(items[idx]); }
    else if (e.key === 'Escape') { e.preventDefault(); closePalette(); }
  });
  const scrim = h('div', { class: 'scrim', style: { zIndex: 30 }, onclick: closePalette });
  const box = h('div', { class: 'pal', role: 'dialog', 'aria-label': 'Run anything' }, h('div', { class: 'in' }, ico('search', 18), input, h('kbd', {}, 'Esc')), list);
  document.body.append(scrim, box);
  pal = [scrim, box];
  draw();
  input.focus();
}
function closePalette() { if (pal) { pal.forEach((e) => e.remove()); pal = null; } }

document.addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); if (pal) closePalette(); else openPalette(); }
  else if (e.key === 'Escape' && !pal && S.sel && !document.querySelector('.modal-bg')) closeSheet();
});

// ------------------------------------------------------------ start

refresh().then(() => api('POST', '/api/window', { dark: isDark() }).catch(() => {}));
setInterval(pollPulse, 1500);
// Refresh every few seconds, but never under someone's fingers.
setInterval(() => {
  const a = document.activeElement;
  const typing = a && (a.tagName === 'INPUT' || a.tagName === 'SELECT' || a.tagName === 'TEXTAREA');
  if (!document.hidden && !typing && !pal && !document.querySelector('.modal-bg')) {
    refresh(); if (S.sel) loadSheet();
    // backups: their list asks restic, so every half minute is plenty
    if ((S.view === 'backups' || S.tab === 'history') && Date.now() - (B.at || 0) > (B.state && B.state.busy ? 5000 : 30000)) loadBackups();
  }
}, 4000);
