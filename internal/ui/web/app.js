'use strict';
// OWN DevKit's window. Everything goes through the app's own API on 127.0.0.1.

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const k of kids.flat(Infinity)) if (k !== null && k !== undefined && k !== false) el.append(k.nodeType ? k : String(k));
  return el;
}

async function api(method, path, body) {
  const r = await fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
  const d = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(d.error || r.statusText);
  return d;
}

function toast(msg) {
  const t = h('div', { class: 'toast', role: 'status' }, msg);
  document.body.append(t);
  setTimeout(() => t.remove(), 3500);
}

function modal(kids) {
  const bg = h('div', { class: 'modal-bg' }, h('div', { class: 'modal', role: 'dialog', 'aria-modal': 'true' }, kids));
  document.body.append(bg);
  return () => bg.remove();
}

const fmtMB = (b) => b >= 1 << 20 ? `${(b / (1 << 20)).toFixed(1)} MB` : `${Math.round(b / 1024)} KB`;

// runJob follows a background job in a window with a progress bar.
function runJob(id, title) {
  return new Promise((resolve, reject) => {
    const bar = h('div'), step = h('p', { class: 'small muted' }, 'Starting…');
    const close = modal([h('h3', {}, title), h('div', { class: 'bar' }, bar), step]);
    const poll = async () => {
      let j;
      try { j = await api('GET', `/api/jobs/${id}`); } catch (e) { close(); reject(e); return; }
      if (j.total > 0) { bar.style.width = `${Math.min(100, (100 * j.done) / j.total)}%`; step.textContent = `${j.step || 'Working'}: ${fmtMB(j.done)} of ${fmtMB(j.total)}`; }
      else if (j.done > 0) step.textContent = `${j.step || 'Working'}: ${fmtMB(j.done)}`;
      else if (j.step) step.textContent = j.step;
      if (j.status === 'running') { setTimeout(poll, 400); return; }
      close();
      if (j.status === 'done') resolve(j); else reject(new Error(j.error || 'It failed'));
    };
    poll();
  });
}

const state = { tab: 'stack', data: null };
const KINDS = [['language', 'Languages'], ['tool', 'Tools'], ['database', 'Databases'], ['server', 'Servers']];

async function load() {
  [state.data, state.presets] = await Promise.all([api('GET', '/api/state'), api('GET', '/api/presets')]);
  render();
}

// runAndReload follows a job, then says how it went.
async function runAndReload(promise, title, done) {
  try { const r = await promise; await runJob(r.job, title); toast(done); } catch (e) { toast(e.message); }
  load();
}

function act(promise, done) {
  promise.then((r) => { if (done) toast(done); load(); return r; }).catch((e) => { toast(e.message); load(); });
}

function render() {
  const d = state.data;
  const app = document.getElementById('app');
  const tabs = [['stack', 'Stack'], ['projects', 'Projects'], ['settings', 'Settings']];
  app.replaceChildren(
    h('header', {},
      h('div', { class: 'brand' }, h('img', { src: 'icon.svg', alt: '' }), 'OWN DevKit'),
      h('span', { class: 'where', title: d.root }, d.portable ? `Portable · ${d.root}` : `Installed for you · ${d.root}`),
      h('span', { class: 'grow' }),
      h('button', { onclick: () => act(api('POST', '/api/terminal', {}), 'Terminal opened') }, 'Terminal'),
      h('button', { title: 'Light or dark', 'aria-label': 'Light or dark', onclick: () => {
        const cur = document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
        document.documentElement.dataset.theme = cur === 'dark' ? 'light' : 'dark';
        try { localStorage.setItem('theme', document.documentElement.dataset.theme); } catch (_) { /* fine */ }
      } }, '◐')),
    h('nav', { class: 'tabs', role: 'tablist' }, tabs.map(([k, t]) => h('button', { role: 'tab', class: state.tab === k ? 'on' : '', 'aria-selected': state.tab === k ? 'true' : 'false', onclick: () => { state.tab = k; render(); } }, t))),
    h('main', {}, state.tab === 'stack' ? stackView(d) : state.tab === 'projects' ? projectsView(d) : settingsView(d)));
}

// ---------------------------------------------------------------- stack

function stackView(d) {
  return [presetsView(), KINDS.map(([kind, title]) => {
    const tools = d.tools.filter((t) => t.kind === kind);
    return tools.length ? [h('h2', {}, title), h('div', { class: 'grid' }, tools.map(toolCard))] : null;
  })];
}

// presetsView: ready-made stacks, and saving or loading your own as a file.
function presetsView() {
  const file = h('input', { type: 'file', accept: '.json,application/json', hidden: true, onchange: async () => {
    const f = file.files[0];
    if (!f) return;
    runAndReload(api('POST', '/api/stackfile', { content: await f.text() }), 'Setting up the stack from ' + f.name, 'The stack from ' + f.name + ' is set up');
  } });
  const save = async () => {
    try {
      const st = await api('GET', '/api/stackfile');
      const a = h('a', { href: URL.createObjectURL(new Blob([JSON.stringify(st, null, 2)], { type: 'application/json' })), download: 'own-stack.json' });
      document.body.append(a); a.click(); a.remove();
      toast('Saved own-stack.json: send it to a teammate, who loads it here');
    } catch (e) { toast(e.message); }
  };
  return [h('div', { class: 'spread' }, h('h2', {}, 'Ready-made stacks'),
      h('div', { class: 'row' }, h('button', { onclick: save }, 'Save my stack'), h('button', { onclick: () => file.click() }, 'Load a stack file'), file)),
    h('div', { class: 'grid' }, (state.presets || []).map((p) => h('div', { class: 'card' },
      h('div', { class: 'spread' }, h('h3', {}, p.title), p.ready ? h('span', { class: 'badge good' }, 'Installed') : null),
      h('p', { class: 'desc' }, p.description),
      h('div', { class: 'row' }, p.tools.map((x) => h('span', { class: 'badge' }, x.line ? x.name + ' ' + x.line : x.name))),
      h('div', { class: 'line' }, h('button', { class: p.ready ? '' : 'primary', onclick: () => runAndReload(api('POST', '/api/presets', { id: p.id }), 'Setting up ' + p.title, p.title + ' is ready') },
        p.ready ? 'Start its services' : 'Set it up')))))];
}

// ownBuild asks for a folder or a zip of your own build of a tool.
function ownBuild(t) {
  const version = h('input', { type: 'text', placeholder: t.name === 'php' ? '8.4.14-mine' : '1.0.0-mine', 'aria-label': 'Version' });
  const path = h('input', { type: 'text', placeholder: 'D:\\Builds\\' + t.name, 'aria-label': 'Folder or zip' });
  const err = h('div', { class: 'notice bad', hidden: true });
  const close = modal([h('h3', {}, 'Add your own ' + t.title + ' build'),
    h('p', { class: 'small muted' }, 'A folder or a .zip with ' + t.title + ' in it: a build with extra extensions, a nightly. It becomes a version of its own, to switch to like any other.'),
    h('div', { class: 'field' }, h('label', {}, 'Folder or zip (full path)'), path),
    h('div', { class: 'field' }, h('label', {}, 'Call this version'), version),
    err,
    h('div', { class: 'actions' }, h('button', { onclick: () => close() }, 'Cancel'), h('button', { class: 'primary', onclick: async () => {
      try {
        const r = await api('POST', '/api/local', { tool: t.name, version: version.value.trim(), path: path.value.trim() });
        close();
        await runJob(r.job, 'Adding your ' + t.title);
        toast('Your ' + t.title + ' ' + version.value.trim() + ' is added');
        load();
      } catch (e) { err.textContent = e.message; err.hidden = false; }
    } }, 'Add it'))]);
  path.focus();
}

// extensionsView lists the PHP in use's extensions, with switches.
function extensionsView(t) {
  const body = h('div', { class: 'row', style: 'margin-top:8px' }, h('span', { class: 'small muted' }, 'Loading...'));
  const box = h('details', {}, h('summary', {}, 'Extensions (PHP ' + t.active + ')'), body);
  box.addEventListener('toggle', async () => {
    if (!box.open) return;
    try {
      const exts = await api('GET', '/api/php/' + encodeURIComponent(t.active) + '/extensions');
      body.replaceChildren(...exts.map((x) => {
        const on = h('input', { type: 'checkbox', checked: x.on });
        on.addEventListener('change', () => act(api('POST', '/api/php/extension', { version: t.active, name: x.name, on: on.checked }), x.name + (on.checked ? ' on' : ' off') + ' (restart Caddy to use it in sites)'));
        return h('label', { class: 'switch', style: 'min-width:9rem' }, on, x.name);
      }));
    } catch (e) { body.replaceChildren(h('span', { class: 'small muted' }, e.message)); }
  });
  return box;
}

function toolCard(t) {
  const installed = t.versions.filter((v) => v.installed);
  const available = t.versions.filter((v) => !v.installed && v.line);
  const card = h('div', { class: 'card' });
  const status = t.service ? (t.state.running ? h('span', { class: 'badge good' }, h('span', { class: 'dot' }), 'Running') : installed.length ? h('span', { class: 'badge' }, 'Stopped') : null) : null;
  card.append(h('div', { class: 'spread' }, h('h3', {}, t.title, t.active ? h('span', { class: 'badge' }, t.active) : null), status),
    h('p', { class: 'desc' }, t.description));

  if (installed.length) {
    const sel = h('select', { 'aria-label': `${t.title} version in use`, disabled: t.busy || installed.length < 2 }, installed.map((v) => h('option', { value: v.version, selected: v.active }, v.version)));
    sel.addEventListener('change', () => act(api('POST', '/api/use', { tool: t.name, version: sel.value }), `Now using ${t.title} ${sel.value}`));
    card.append(h('div', { class: 'line' }, h('span', { class: 'label' }, 'In use'), sel));
  }
  if (available.length) {
    const add = h('select', { 'aria-label': `${t.title} version to add` }, available.map((v) => h('option', { value: v.version }, `${v.version}${v.line ? ` (${t.name === 'php' || t.name === 'python' || t.name === 'go' ? v.line : v.line + '.x'})` : ''}`)));
    card.append(h('div', { class: 'line' }, h('span', { class: 'label' }, installed.length ? 'Add' : 'Install'), add,
      h('button', { class: installed.length ? '' : 'primary', disabled: t.busy, onclick: async () => {
        try {
          const r = await api('POST', '/api/install', { tool: t.name, version: add.value });
          await runJob(r.job, `Installing ${t.title} ${add.value}`);
          toast(`${t.title} ${add.value} is installed`);
        } catch (e) { toast(e.message); }
        load();
      } }, installed.length ? 'Add' : 'Install')));
  }
  if (t.needs && t.needs.length) {
    const missing = t.needs.filter((n) => !state.data.tools.find((x) => x.name === n && x.active));
    if (missing.length) card.append(h('div', { class: 'notice' }, `Needs ${missing.join(', ')} to run.`));
  }
  if (installed.length) {
    const path = h('input', { type: 'checkbox', checked: t.path });
    path.addEventListener('change', () => act(api('POST', '/api/path', { tool: t.name, on: path.checked }),
      path.checked ? `${t.title} is on PATH for new terminals` : `${t.title} is off PATH`));
    card.append(h('div', { class: 'line' }, h('label', { class: 'switch', title: t.pathDirs.join('\n') }, path, h('span', {}, 'On PATH', h('span', { class: 'muted small' }, ' (every new terminal)')))));
  }
  if (t.service && installed.length) {
    const svc = (action, label, primary) => h('button', { class: primary ? 'primary' : '', disabled: t.busy, onclick: async () => {
      try { const r = await api('POST', '/api/service', { tool: t.name, action }); await runJob(r.job, `${label} ${t.title}`); } catch (e) { toast(e.message); }
      load();
    } }, label);
    const auto = h('input', { type: 'checkbox', checked: t.autostart });
    auto.addEventListener('change', () => act(api('POST', '/api/service', { tool: t.name, action: 'autostart', on: auto.checked })));
    // (DOM append writes null as the text "null": leave the missing parts out)
    card.append(...[h('div', { class: 'line' },
      t.state.running ? [svc('stop', 'Stop'), svc('restart', 'Restart')] : svc('start', 'Start', true),
      h('label', { class: 'switch' }, auto, h('span', {}, 'Start with OWN DevKit'))),
      h('div', { class: 'note' }, t.state.note || '', t.service.ui && t.state.running ? [' · ', h('a', { href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'url', name: serviceURL(t) })); } }, 'Open')] : null),
      t.state.taken ? h('div', { class: 'notice' }, t.name === 'mailpit' ? `Another program on this PC already uses port ${t.state.port} or ${t.state.port + 7000} (another Mailpit, say). Give Mailpit another port below (its inbox moves with it), or stop that program.` : `Another program on this PC already uses port ${t.state.port} (MySQL, XAMPP or Herd, say). Give ${t.title} another port below, or stop that program.`) : null,
      t.state.running ? null : portEditor(t)].filter(Boolean));
  }
  if (installed.length > 1 || (installed.length === 1 && !t.state.running)) {
    card.append(h('details', {}, h('summary', {}, 'Installed versions'),
      h('div', { class: 'row', style: 'margin-top:8px' }, installed.map((v) => h('span', { class: `chip${v.active ? ' on' : ''}` }, `${v.version} · ${v.sizeMb} MB`,
        h('button', { 'aria-label': `Remove ${t.title} ${v.version}`, title: 'Remove', onclick: () => {
          if (confirm(`Remove ${t.title} ${v.version}? Its files are deleted (a database's data folder stays).`)) act(api('POST', '/api/remove', { tool: t.name, version: v.version }), `${t.title} ${v.version} removed`);
        } }, '×'))))));
  }
  if (t.name === 'php' && t.active) card.append(extensionsView(t));
  card.append(h('div', { style: 'margin-top:6px' }, h('button', { class: 'link', onclick: () => ownBuild(t) }, 'Add your own build...')));
  return card;
}

// serviceURL is a service's own page, on the port it really has.
function serviceURL(t) {
  if (t.name === 'caddy') return t.state.port === 80 ? 'http://localhost' : `http://localhost:${t.state.port}`;
  return t.state.ui || t.service.ui;
}

function portEditor(t) {
  const port = h('input', { type: 'number', min: t.name === 'caddy' ? 80 : 1024, max: 65535, value: t.state.port, style: 'max-width:7rem', 'aria-label': `${t.title} port` });
  return h('details', { open: t.state.taken }, h('summary', {}, `Port: ${t.state.port}`),
    h('div', { class: 'line' }, port, h('button', { onclick: () => act(api('POST', '/api/service', { tool: t.name, action: 'port', port: +port.value }), `${t.title} will use port ${port.value}`) }, 'Change')));
}

// ---------------------------------------------------------------- projects

function projectsView(d) {
  const caddy = d.tools.find((t) => t.name === 'caddy');
  const web = caddy && caddy.state.running;
  const head = h('div', { class: 'spread' },
    h('div', {}, h('div', { class: 'small muted' }, 'Projects folder'), h('div', { class: 'mono' }, d.projectsDir)),
    h('div', { class: 'row' }, h('button', { onclick: () => act(api('POST', '/api/open', { what: 'projects' })) }, 'Open folder'), h('button', { class: 'primary', onclick: newProject }, 'New project')));
  const tip = !caddy || !caddy.active ? h('div', { class: 'notice' }, 'Projects can open at http://NAME.localhost: install Caddy on the Stack tab and start it. Or run each framework\'s own dev server from a terminal.')
    : !web ? h('div', { class: 'notice' }, 'Start Caddy on the Stack tab to open projects at their .localhost addresses.') : null;
  if (!d.projects || !d.projects.length) return [head, tip, h('div', { class: 'empty' }, 'No projects yet. Make one, or put a folder in the projects folder.')];
  return [head, tip, h('div', { class: 'card', style: 'margin-top:14px;padding:6px 10px' }, h('table', {},
    h('thead', {}, h('tr', {}, h('th', {}, 'Project'), h('th', {}, 'Address'), h('th', {}, 'Versions (own.toml)'), h('th', {}))),
    h('tbody', {}, d.projects.map((p) => h('tr', {},
      h('td', {}, h('strong', {}, p.name)),
      h('td', {}, web ? h('a', { href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'browser', name: p.name })); } }, p.url) : h('span', { class: 'muted small' }, p.url)),
      h('td', {}, Object.keys(p.versions || {}).length ? Object.entries(p.versions).map(([k, v]) => h('span', { class: 'badge', style: 'margin-right:4px' }, `${k} ${v}`)) : h('span', { class: 'muted small' }, 'the ones in use')),
      h('td', { style: 'text-align:right;white-space:nowrap' },
        h('button', { onclick: () => act(api('POST', '/api/terminal', { name: p.name })) }, 'Terminal'), ' ',
        h('button', { onclick: () => act(api('POST', '/api/open', { what: 'project', name: p.name })) }, 'Folder'), ' ',
        h('button', { onclick: () => act(api('POST', '/api/open', { what: 'code', name: p.name })) }, 'VS Code')))))))];
}

function newProject() {
  const d = state.data;
  const name = h('input', { type: 'text', placeholder: 'my-shop', 'aria-label': 'Project name' });
  const starter = h('select', { 'aria-label': 'Starts with' }, h('option', { value: '' }, 'An empty folder'), h('option', { value: 'php' }, 'A PHP hello page'), h('option', { value: 'html' }, 'An HTML hello page'));
  const langs = d.tools.filter((t) => t.kind === 'language' && t.active);
  const pins = langs.map((t) => ({ t, box: h('input', { type: 'checkbox' }) }));
  const err = h('div', { class: 'notice bad', hidden: true });
  const close = modal([h('h3', {}, 'New project'),
    h('div', { class: 'field' }, h('label', {}, 'Name'), name),
    h('div', { class: 'field' }, h('label', {}, 'Starts with'), starter),
    langs.length ? h('div', { class: 'field' }, h('label', {}, 'Keep these versions for it (own.toml)'),
      pins.map(({ t, box }) => h('label', { class: 'switch', style: 'margin-right:14px' }, box, `${t.title} ${t.active.split('.').slice(0, t.name === 'node' ? 1 : 2).join('.')}`))) : null,
    err,
    h('div', { class: 'actions' }, h('button', { onclick: () => close() }, 'Cancel'), h('button', { class: 'primary', onclick: async () => {
      const pin = {};
      for (const { t, box } of pins) if (box.checked) pin[t.name] = t.active.split('.').slice(0, t.name === 'node' ? 1 : 2).join('.');
      try { await api('POST', '/api/projects', { name: name.value.trim(), starter: starter.value, pin }); close(); toast('Project made'); state.tab = 'projects'; load(); }
      catch (e) { err.textContent = e.message; err.hidden = false; }
    } }, 'Make it'))]);
  name.focus();
}

// ---------------------------------------------------------------- settings

function settingsView(d) {
  const projects = h('input', { type: 'text', value: d.projectsDir, 'aria-label': 'Projects folder' });
  const port = h('input', { type: 'number', min: 80, max: 65535, value: d.webPort, style: 'max-width:8rem', 'aria-label': 'Web server port' });
  return [
    h('h2', {}, 'Projects'),
    h('div', { class: 'card' },
      h('div', { class: 'field' }, h('label', {}, 'Projects folder: each folder in it is a project'), projects),
      h('div', { class: 'field' }, h('label', {}, 'Web server port (80 gives plain http://NAME.localhost; pick 8080 if something else uses 80)'), port),
      h('div', { class: 'actions' }, h('button', { class: 'primary', onclick: () => act(api('POST', '/api/settings', { projects: projects.value.trim(), webPort: +port.value }), 'Saved. Restart Caddy for a new port.') }, 'Save'))),
    h('h2', {}, 'Where everything lives'),
    h('div', { class: 'card' },
      h('p', { class: 'mono', style: 'margin-top:0' }, d.root),
      h('p', { class: 'small muted' }, d.portable ? 'Portable: everything is in this folder, next to the program. Copy the folder to another PC or a USB stick and it comes along (tools on PATH are only on PATH on the PC that turned them on).'
        : 'Installed for you: in your own AppData, with no admin rights. For a portable copy, put the program in a folder of its own with an empty file called portable.txt next to it.'),
      h('div', { class: 'row' }, h('button', { onclick: () => act(api('POST', '/api/open', { what: 'root' })) }, 'Open folder'), h('button', { onclick: () => act(api('POST', '/api/open', { what: 'logs' })) }, 'Open logs'))),
    h('h2', {}, 'About'),
    h('div', { class: 'card small' },
      h('p', { style: 'margin-top:0' }, `OWN DevKit ${d.version}: part of Project OWN (Open Web Node). Free and open source under the AGPL-3.0.`),
      h('p', { class: 'muted' }, `Every tool is downloaded from its makers' own site and checked against a SHA-256 pinned in this release (list of ${d.catalog}). Nothing is sent anywhere else, and nothing runs as administrator.`),
      h('p', {}, h('a', { href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'url', name: 'http://localhost' })); } }, 'Your projects page'), ' · ', 'own help, in a terminal, for the command line')),
  ];
}

try { const th = localStorage.getItem('theme'); if (th) document.documentElement.dataset.theme = th; } catch (_) { /* fine */ }
load().catch((e) => { document.getElementById('app').replaceChildren(h('p', { class: 'loading' }, e.message)); });
setInterval(() => { if (!document.hidden && !document.querySelector('.modal-bg')) load().catch(() => {}); }, 4000);
