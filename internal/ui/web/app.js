'use strict';
// OWN DevKit's window. Everything goes through the app's own API on 127.0.0.1.
//
// Layout: a sidebar (Installed, Add tools, Stacks, Projects, Settings) and one
// page at a time. "Installed" is a calm list, one row per tool with only what
// you use every day (version, PATH, a service's state); the rest of a tool
// (other versions, port, extensions, your own build) opens under its row.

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
  document.querySelectorAll('.toast').forEach((t) => t.remove());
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

const state = { view: 'installed', open: null, filter: 'all', data: null, presets: [], ext: {}, extAll: false };
const KINDS = [['editor', 'Editors'], ['language', 'Languages'], ['database', 'Databases'], ['server', 'Servers'], ['tool', 'Tools']];
// A short mark for each tool, in place of a logo.
const MARK = { php: 'php', node: 'js', python: 'py', go: 'go', java: 'jdk', bun: 'bun', deno: 'dno', composer: 'cmp', mariadb: 'mdb', postgresql: 'pg', mailpit: '@', caddy: 'web',
  git: 'git', vscode: 'VS', vscodium: 'Vo', sublime: 'ST', notepadpp: 'N++', neovim: 'nv', phpstorm: 'PS', webstorm: 'WS', pycharm: 'PC', intellij: 'IJ', goland: 'GO' };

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

const installedOf = (t) => t.versions.filter((v) => v.installed);
const lineLabel = (t, v) => v.line ? `${v.version} (${t.name === 'php' || t.name === 'python' || t.name === 'go' ? v.line : v.line + '.x'})` : v.version;

function go(view) { state.view = view; state.open = null; render(); document.querySelector('.content')?.scrollTo(0, 0); }

function render() {
  const d = state.data;
  const installed = d.tools.filter((t) => installedOf(t).length);
  const running = d.tools.filter((t) => t.service && t.state.running).length;
  const nav = [
    ['installed', 'Installed', installed.length],
    ['add', 'Add tools', null],
    ['stacks', 'Stacks', null],
    ['projects', 'Projects', (d.projects || []).length || null],
    ['settings', 'Settings', null],
  ];
  const view = { installed: installedView, add: addView, stacks: stacksView, projects: projectsView, settings: settingsView }[state.view];
  document.getElementById('app').replaceChildren(
    h('aside', {},
      h('div', { class: 'brand' }, h('img', { src: 'icon.svg', alt: '' }), h('div', {}, h('b', {}, 'OWN DevKit'), h('small', {}, d.version))),
      h('nav', { 'aria-label': 'Pages' }, nav.map(([k, t, n]) => h('button', { class: state.view === k ? 'on' : '', 'aria-current': state.view === k ? 'page' : null, onclick: () => go(k) },
        h('span', {}, t), n ? h('span', { class: 'count' }, n) : null))),
      h('div', { class: 'grow' }),
      running ? h('div', { class: 'svcsum' }, h('span', { class: 'dot ok' }), `${running} running`) : null,
      h('div', { class: 'where', title: d.root }, h('span', {}, d.portable ? 'Portable' : 'Installed for you'), h('code', {}, d.root)),
      h('div', { class: 'side-actions' },
        h('button', { class: 'primary', onclick: () => act(api('POST', '/api/terminal', {}), 'Terminal opened') }, 'Terminal'),
        h('button', { class: 'icon', title: 'Light or dark', 'aria-label': 'Light or dark', onclick: toggleTheme }, '◐'))),
    h('div', { class: 'content' }, updateBanner(d), view(d)));
}

// updateBanner says a newer OWN DevKit is out, and updates in one click.
function updateBanner(d) {
  const a = d.update && d.update.available;
  if (!a) return null;
  return h('div', { class: 'notice soft', role: 'status', style: 'display:flex;gap:12px;align-items:center;flex-wrap:wrap;margin-bottom:16px' },
    h('span', { style: 'flex:1' }, `OWN DevKit ${a.version} is out (you have ${d.version}).`),
    h('button', { class: 'link', onclick: () => act(api('POST', '/api/open', { what: 'release' })) }, "What's new"),
    h('button', { class: 'sm primary', onclick: updateNow }, 'Update and restart'));
}

async function updateNow() {
  try {
    const r = await api('POST', '/api/update', {});
    await runJob(r.job, 'Updating OWN DevKit');
    modal([h('h3', {}, 'Restarting'), h('p', { class: 'small muted' }, 'The new OWN DevKit opens in a moment. Your services keep running.')]);
  } catch (e) { toast(e.message); }
}

function toggleTheme() {
  const cur = document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  document.documentElement.dataset.theme = cur === 'dark' ? 'light' : 'dark';
  try { localStorage.setItem('theme', document.documentElement.dataset.theme); } catch (_) { /* fine */ }
}

function pageHead(title, sub, ...actions) {
  return h('div', { class: 'page-head' }, h('div', {}, h('h1', {}, title), sub ? h('p', {}, sub) : null), actions.length ? h('div', { class: 'row' }, actions) : null);
}

function mark(t) { return h('span', { class: `mark k-${t.kind}`, 'aria-hidden': 'true' }, MARK[t.name] || t.name.slice(0, 3)); }

function toggle(checked, label, onchange, title) {
  const box = h('input', { type: 'checkbox', checked, 'aria-label': label });
  box.addEventListener('change', () => onchange(box.checked));
  return h('label', { class: 'toggle', title: title || null }, box, h('span', { class: 'track' }), h('span', { class: 'tl' }, label));
}

// ---------------------------------------------------------------- installed

function installedView(d) {
  const tools = d.tools.filter((t) => installedOf(t).length);
  const head = pageHead('Installed', 'What you have, the version in use, and whether it\'s on PATH. Open a row for the rest.',
    h('button', { onclick: () => go('add') }, 'Add tools'));
  if (!tools.length) {
    return [head, h('div', { class: 'empty-state' },
      h('h2', {}, 'Nothing installed yet'),
      h('p', {}, 'Pick the tools you need, or set up a whole stack in one go.'),
      h('div', { class: 'row center' }, h('button', { class: 'primary', onclick: () => go('stacks') }, 'Ready-made stacks'), h('button', { onclick: () => go('add') }, 'Add tools')))];
  }
  return [head, KINDS.map(([kind, title]) => {
    const list = tools.filter((t) => t.kind === kind);
    return list.length ? h('section', { class: 'group' }, h('h2', {}, title), h('div', { class: 'list' }, list.map(toolRow))) : null;
  })];
}

function toolRow(t) {
  const installed = installedOf(t);
  const open = state.open === t.name;
  const sel = h('select', { 'aria-label': `${t.title} version in use`, disabled: t.busy || installed.length < 2 },
    installed.map((v) => h('option', { value: v.version, selected: v.active }, v.version)));
  sel.addEventListener('click', (e) => e.stopPropagation());
  sel.addEventListener('change', () => act(api('POST', '/api/use', { tool: t.name, version: sel.value }), `Now using ${t.title} ${sel.value}`));
  const others = installed.filter((v) => !v.active).map((v) => v.version);
  const sub = [t.active ? `in use ${t.active}` : 'none in use', others.length ? ` · also ${others.join(', ')}` : ''].join('');
  const status = t.service ? serviceStatus(t) : null;
  const path = toggle(t.path, 'PATH', (on) => act(api('POST', '/api/path', { tool: t.name, on }), on ? `${t.title} is on PATH for new terminals` : `${t.title} is off PATH`), (t.pathDirs || []).join('\n'));
  path.addEventListener('click', (e) => e.stopPropagation());
  const row = h('div', { class: `trow${open ? ' open' : ''}` },
    h('div', { class: 'tmain', role: 'button', tabindex: '0', 'aria-expanded': open ? 'true' : 'false',
      onclick: () => { state.open = open ? null : t.name; render(); },
      onkeydown: (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); state.open = open ? null : t.name; render(); } } },
      mark(t),
      h('div', { class: 'tname' }, h('b', {}, t.title), h('span', {}, sub)),
      status || h('span'),
      t.service ? serviceButton(t) : h('span'),
      sel, path,
      h('span', { class: 'chev', 'aria-hidden': 'true' }, '›')));
  if (open) row.append(toolDetails(t));
  return row;
}

function serviceStatus(t) {
  if (t.state.running) return h('span', { class: 'pill ok', title: t.state.note || '' }, h('span', { class: 'dot ok' }), `Running :${t.state.port}`);
  if (t.state.taken) return h('span', { class: 'pill warn' }, h('span', { class: 'dot warn' }), `Port ${t.state.port} in use`);
  return h('span', { class: 'pill' }, h('span', { class: 'dot' }), 'Stopped');
}

function serviceButton(t) {
  const run = (action, label) => async (e) => {
    e.stopPropagation();
    try { const r = await api('POST', '/api/service', { tool: t.name, action }); await runJob(r.job, `${label} ${t.title}`); } catch (err) { toast(err.message); }
    load();
  };
  return t.state.running ? h('button', { class: 'sm', disabled: t.busy, onclick: run('stop', 'Stopping') }, 'Stop')
    : h('button', { class: 'sm primary', disabled: t.busy, onclick: run('start', 'Starting') }, 'Start');
}

function toolDetails(t) {
  const installed = installedOf(t);
  const available = t.versions.filter((v) => !v.installed && v.line);
  const parts = [h('p', { class: 'desc' }, t.description),
    t.license || t.homepage ? h('p', { class: 'meta' }, t.license ? `Licence: ${t.license}` : null, t.license && t.homepage ? ' · ' : null,
      t.homepage ? h('a', { href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'homepage', name: t.name })); } }, t.homepage.replace(/^https?:\/\//, '')) : null) : null];

  if (t.needs && t.needs.length) {
    const missing = t.needs.filter((n) => !state.data.tools.find((x) => x.name === n && x.active));
    if (missing.length) parts.push(h('div', { class: 'notice' }, `Needs ${missing.join(', ')} to run.`));
  }
  if (t.service) {
    parts.push(h('div', { class: 'block' }, h('h3', {}, 'Connect'),
      h('div', { class: 'connect' }, h('code', {}, t.state.note || ''),
        t.service.ui && t.state.running ? h('button', { class: 'sm', onclick: () => act(api('POST', '/api/open', { what: 'url', name: serviceURL(t) })) }, 'Open') : null),
      t.state.taken ? h('div', { class: 'notice' }, t.name === 'mailpit'
        ? `Another program on this PC already uses port ${t.state.port} or ${t.state.port + 7000} (another Mailpit, say). Give Mailpit another port (its inbox moves with it), or stop that program.`
        : `Another program on this PC already uses port ${t.state.port} (MySQL, XAMPP or Herd, say). Give ${t.title} another port, or stop that program.`) : null,
      h('div', { class: 'row' },
        t.state.running ? h('button', { class: 'sm', disabled: t.busy, onclick: async () => {
          try { const r = await api('POST', '/api/service', { tool: t.name, action: 'restart' }); await runJob(r.job, `Restarting ${t.title}`); } catch (e) { toast(e.message); }
          load();
        } }, 'Restart') : portEditor(t),
        toggle(t.autostart, 'Start with OWN DevKit', (on) => act(api('POST', '/api/service', { tool: t.name, action: 'autostart', on }))))));
  }

  const versions = h('div', { class: 'block' }, h('h3', {}, 'Versions'),
    h('div', { class: 'chips' }, installed.map((v) => h('span', { class: `chip${v.active ? ' on' : ''}` },
      h('span', {}, v.version), v.sizeMb ? h('small', {}, `${v.sizeMb} MB`) : null,
      v.active ? h('small', { class: 'inuse' }, 'in use') : h('button', { 'aria-label': `Remove ${t.title} ${v.version}`, title: 'Remove', onclick: () => {
        if (confirm(`Remove ${t.title} ${v.version}? Its files are deleted (a database's data folder stays).`)) act(api('POST', '/api/remove', { tool: t.name, version: v.version }), `${t.title} ${v.version} removed`);
      } }, '×')))));
  if (available.length) {
    const add = h('select', { 'aria-label': `${t.title} version to add` }, available.map((v) => h('option', { value: v.version }, lineLabel(t, v))));
    versions.append(h('div', { class: 'row' }, add, h('button', { class: 'sm', disabled: t.busy, onclick: () => install(t, add.value) }, 'Add this version'),
      h('button', { class: 'link', onclick: () => ownBuild(t) }, 'or add your own build')));
  } else versions.append(h('div', { class: 'row' }, h('button', { class: 'link', onclick: () => ownBuild(t) }, 'Add your own build')));
  parts.push(versions);

  if (t.name === 'php' && t.active) parts.push(extensionsBlock(t));
  return h('div', { class: 'tdetails' }, parts);
}

async function install(t, version) {
  try {
    const r = await api('POST', '/api/install', { tool: t.name, version });
    await runJob(r.job, `Installing ${t.title} ${version}`);
    toast(`${t.title} ${version} is installed`);
  } catch (e) { toast(e.message); }
  load();
}

// extensionsBlock: the PHP in use's extensions, with a filter and switches.
function extensionsBlock(t) {
  const v = t.active;
  const grid = h('div', { class: 'exts' });
  const filter = h('input', { type: 'search', placeholder: 'Find an extension', 'aria-label': 'Find an extension' });
  const more = h('button', { class: 'link', onclick: () => { state.extAll = !state.extAll; draw(); } });
  const draw = () => {
    const list = state.ext[v];
    if (!list) { grid.replaceChildren(h('span', { class: 'small muted' }, 'Loading…')); return; }
    const q = filter.value.trim().toLowerCase();
    // the ones that are on, unless you ask for all (or filter)
    const shown = list.filter((x) => q ? x.name.includes(q) : state.extAll || x.on);
    more.textContent = state.extAll ? 'Show only the ones on' : `Show all ${list.length}`;
    more.hidden = !!q;
    grid.replaceChildren(...shown.map((x) => toggle(x.on, x.name, (on) => {
      x.on = on;
      act(api('POST', '/api/php/extension', { version: v, name: x.name, on }), `${x.name} ${on ? 'on' : 'off'} (restart Caddy to use it in sites)`);
    })));
  };
  filter.addEventListener('input', draw);
  if (!state.ext[v]) api('GET', '/api/php/' + encodeURIComponent(v) + '/extensions').then((list) => { state.ext[v] = list; draw(); }).catch((e) => grid.replaceChildren(h('span', { class: 'small muted' }, e.message)));
  draw();
  const on = state.ext[v] ? state.ext[v].filter((x) => x.on).length : null;
  return h('div', { class: 'block' }, h('div', { class: 'spread' }, h('h3', {}, `Extensions · PHP ${v}`, on !== null ? h('small', {}, ` ${on} on`) : null), h('div', { class: 'row' }, more, filter)), grid);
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

// serviceURL is a service's own page, on the port it really has.
function serviceURL(t) {
  if (t.name === 'caddy') return t.state.port === 80 ? 'http://localhost' : `http://localhost:${t.state.port}`;
  return t.state.ui || t.service.ui;
}

function portEditor(t) {
  const port = h('input', { type: 'number', min: t.name === 'caddy' ? 80 : 1024, max: 65535, value: t.state.port, class: 'port', 'aria-label': `${t.title} port` });
  return h('div', { class: 'row' }, h('span', { class: 'small muted' }, 'Port'), port,
    h('button', { class: 'sm', onclick: () => act(api('POST', '/api/service', { tool: t.name, action: 'port', port: +port.value }), `${t.title} will use port ${port.value}`) }, 'Change'));
}

// ---------------------------------------------------------------- add tools

function addView(d) {
  const kinds = [['all', 'All'], ...KINDS];
  const tools = d.tools.filter((t) => state.filter === 'all' || t.kind === state.filter);
  return [pageHead('Add tools', 'Official builds, each checked against a SHA-256 pinned in this release before it\'s unpacked. Install one, or several versions side by side.'),
    h('div', { class: 'filters', role: 'group', 'aria-label': 'Kind' }, kinds.map(([k, t]) => h('button', { class: state.filter === k ? 'on' : '', 'aria-pressed': state.filter === k ? 'true' : 'false', onclick: () => { state.filter = k; render(); } }, t))),
    h('div', { class: 'cards' }, tools.map(addCard))];
}

function addCard(t) {
  const installed = installedOf(t);
  const available = t.versions.filter((v) => !v.installed && v.line);
  const sel = available.length ? h('select', { 'aria-label': `${t.title} version` }, available.map((v) => h('option', { value: v.version }, lineLabel(t, v)))) : null;
  return h('div', { class: 'acard' },
    h('div', { class: 'ahead' }, mark(t), h('div', {}, h('b', {}, t.title), h('small', {}, KINDS.find(([k]) => k === t.kind)?.[1].replace(/s$/, '') || t.kind)),
      installed.length ? h('span', { class: 'pill ok' }, `${installed.length} installed`) : null),
    h('p', {}, t.description),
    h('div', { class: 'row' }, sel ? [sel, h('button', { class: installed.length ? 'sm' : 'sm primary', disabled: t.busy, onclick: () => install(t, sel.value) }, installed.length ? 'Add' : 'Install')]
      : h('span', { class: 'small muted' }, 'Every version is installed.')));
}

// ---------------------------------------------------------------- stacks

function stacksView() {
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
  return [pageHead('Stacks', 'Everything a kind of project needs, in one go: what\'s missing is installed and the services start. Save yours as own-stack.json for your team.',
      h('button', { onclick: save }, 'Save my stack'), h('button', { onclick: () => file.click() }, 'Load a stack file'), file),
    h('div', { class: 'list' }, (state.presets || []).map((p) => h('div', { class: 'srow' },
      h('div', { class: 'sinfo' }, h('div', { class: 'row' }, h('b', {}, p.title), p.ready ? h('span', { class: 'pill ok' }, 'Ready') : null),
        h('p', {}, p.description),
        h('div', { class: 'chips' }, p.tools.map((x) => h('span', { class: 'chip mini' }, x.line ? `${x.name} ${x.line}` : x.name)))),
      h('button', { class: p.ready ? '' : 'primary', onclick: () => runAndReload(api('POST', '/api/presets', { id: p.id }), 'Setting up ' + p.title, p.title + ' is ready') },
        p.ready ? 'Start its services' : 'Set it up'))))];
}

// ---------------------------------------------------------------- projects

function projectsView(d) {
  const caddy = d.tools.find((t) => t.name === 'caddy');
  const web = caddy && caddy.state.running;
  const head = pageHead('Projects', null, h('button', { onclick: () => act(api('POST', '/api/open', { what: 'projects' })) }, 'Open folder'), h('button', { class: 'primary', onclick: newProject }, 'New project'));
  const where = h('p', { class: 'lead-path' }, 'Each folder in ', h('code', {}, d.projectsDir), ' is a project.');
  const tip = !caddy || !caddy.active ? h('div', { class: 'notice soft' }, 'Projects can open at http://NAME.localhost: add Caddy (a server, under Add tools) and start it. Or run each framework\'s own dev server from a terminal.')
    : !web ? h('div', { class: 'notice soft' }, 'Start Caddy (under Installed) to open projects at their .localhost addresses.') : null;
  if (!d.projects || !d.projects.length) return [head, where, tip, h('div', { class: 'empty-state' }, h('h2', {}, 'No projects yet'), h('p', {}, 'Make one, or put a folder in the projects folder.'))];
  return [head, where, tip, h('div', { class: 'list' }, d.projects.map((p) => h('div', { class: 'prow' },
    h('div', { class: 'pinfo' }, h('b', {}, p.name),
      web ? h('a', { href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'browser', name: p.name })); } }, p.url) : h('span', { class: 'muted small' }, p.url)),
    h('div', { class: 'chips' }, Object.keys(p.versions || {}).length ? Object.entries(p.versions).map(([k, v]) => h('span', { class: 'chip mini' }, `${k} ${v}`)) : h('span', { class: 'muted small' }, 'the versions in use')),
    h('div', { class: 'row' },
      h('button', { class: 'sm', onclick: () => act(api('POST', '/api/terminal', { name: p.name })) }, 'Terminal'),
      h('button', { class: 'sm', onclick: () => act(api('POST', '/api/open', { what: 'project', name: p.name })) }, 'Folder'),
      h('button', { class: 'sm', onclick: () => act(api('POST', '/api/open', { what: 'code', name: p.name })) }, editorTitle(d))))))];
}

// editorTitle is the editor projects open in.
function editorTitle(d) {
  const t = d.tools.find((x) => x.name === d.editor);
  return t ? t.title : 'VS Code';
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
      h('div', { class: 'row' }, pins.map(({ t, box }) => h('label', { class: 'check' }, box, `${t.title} ${t.active.split('.').slice(0, t.name === 'node' ? 1 : 2).join('.')}`)))) : null,
    err,
    h('div', { class: 'actions' }, h('button', { onclick: () => close() }, 'Cancel'), h('button', { class: 'primary', onclick: async () => {
      const pin = {};
      for (const { t, box } of pins) if (box.checked) pin[t.name] = t.active.split('.').slice(0, t.name === 'node' ? 1 : 2).join('.');
      try { await api('POST', '/api/projects', { name: name.value.trim(), starter: starter.value, pin }); close(); toast('Project made'); state.view = 'projects'; load(); }
      catch (e) { err.textContent = e.message; err.hidden = false; }
    } }, 'Make it'))]);
  name.focus();
}

// ---------------------------------------------------------------- settings

function editorPanel(d) {
  const eds = d.tools.filter((t) => t.kind === 'editor' && t.active);
  if (!eds.length) {
    return h('section', { class: 'panel' }, h('h2', {}, 'Editor'),
      h('p', { class: 'small muted' }, 'Add an editor (Add tools, Editors) and projects open in it, with your tools on its PATH. Its extensions and settings stay in this folder, so a portable kit brings them along.'));
  }
  const sel = h('select', { 'aria-label': 'Editor projects open in' }, eds.map((t) => h('option', { value: t.name, selected: t.name === d.editor }, t.title)));
  sel.addEventListener('change', () => act(api('POST', '/api/settings', { editor: sel.value }), 'Projects open in ' + sel.selectedOptions[0].textContent));
  return h('section', { class: 'panel' }, h('h2', {}, 'Editor'),
    h('div', { class: 'field' }, h('label', {}, 'Projects open in'), sel),
    h('p', { class: 'small muted' }, 'Its extensions, settings and shortcuts stay in this folder (own code . opens a folder in it from a terminal).'));
}

function updatePanel(d) {
  const u = d.update || {};
  if (u.dev) return h('section', { class: 'panel' }, h('h2', {}, 'Updates'), h('p', { class: 'small muted' }, 'This is a development build, which doesn\'t update itself.'));
  const when = u.checked ? new Date(u.checked).toLocaleString() : null;
  const line = u.available ? `OWN DevKit ${u.available.version} is out.` : u.error ? `Couldn't check: ${u.error}` : when ? `Up to date (checked ${when}).` : 'Not checked yet.';
  return h('section', { class: 'panel' }, h('h2', {}, 'Updates'),
    h('p', {}, line),
    h('div', { class: 'row' },
      h('button', { class: 'sm', onclick: () => act(api('POST', '/api/update/check', {}), null) }, 'Check now'),
      u.available ? h('button', { class: 'sm primary', onclick: updateNow }, 'Update and restart') : null,
      toggle(u.auto, 'Check once a day', (on) => act(api('POST', '/api/settings', { updateCheck: on }), on ? 'OWN DevKit checks GitHub once a day' : 'Automatic checks are off'))),
    h('p', { class: 'small muted' }, 'A check asks GitHub which release is the latest; nothing about you or this PC is sent. An update is checked against the release\'s SHA-256 list, and your tools, projects and settings stay as they are.'));
}

function settingsView(d) {
  const projects = h('input', { type: 'text', value: d.projectsDir, 'aria-label': 'Projects folder' });
  const port = h('input', { type: 'number', min: 80, max: 65535, value: d.webPort, class: 'port', 'aria-label': 'Web server port' });
  return [pageHead('Settings'),
    h('section', { class: 'panel' }, h('h2', {}, 'Projects'),
      h('div', { class: 'field' }, h('label', {}, 'Projects folder: each folder in it is a project'), projects),
      h('div', { class: 'field' }, h('label', {}, 'Web server port: 80 gives plain http://NAME.localhost; pick 8080 if something else uses 80'), port),
      h('div', { class: 'actions' }, h('button', { class: 'primary', onclick: () => act(api('POST', '/api/settings', { projects: projects.value.trim(), webPort: +port.value }), 'Saved. Restart Caddy for a new port.') }, 'Save'))),
    editorPanel(d),
    updatePanel(d),
    h('section', { class: 'panel' }, h('h2', {}, 'Where everything lives'),
      h('p', {}, h('code', {}, d.root)),
      h('p', { class: 'small muted' }, d.portable ? 'Portable: everything is in this folder, next to the program: tools, projects, your editor\'s extensions and settings, and your Git name and email. Copy the folder to a USB stick and it works the same on any PC (tools on PATH are only on PATH on the PC that turned them on; terminals and editors opened from here always have them).' + (d.noLinks ? ' This drive has no junctions (exFAT or FAT32), so PATH names each version itself; that\'s fine.' : '')
        : 'Installed for you: in your own AppData, with no admin rights. For a portable copy, put the program in a folder of its own with an empty file called portable.txt next to it.'),
      h('div', { class: 'row' }, h('button', { class: 'sm', onclick: () => act(api('POST', '/api/open', { what: 'root' })) }, 'Open folder'), h('button', { class: 'sm', onclick: () => act(api('POST', '/api/open', { what: 'logs' })) }, 'Open logs'))),
    h('section', { class: 'panel' }, h('h2', {}, 'About'),
      h('p', {}, `OWN DevKit ${d.version}: part of Project OWN (Open Web Node). Free and open source under the AGPL-3.0.`),
      h('p', { class: 'small muted' }, `Every tool is downloaded from its makers' own site and checked against a SHA-256 pinned in this release (list of ${d.catalog}). Apart from those downloads and the update check, nothing is sent anywhere, and nothing runs as administrator.`),
      h('p', { class: 'small' }, h('a', { href: '#', onclick: (e) => { e.preventDefault(); act(api('POST', '/api/open', { what: 'url', name: 'http://localhost' })); } }, 'Your projects page'), ' · ', h('code', {}, 'own help'), ' in a terminal, for the command line')),
  ];
}

try { const th = localStorage.getItem('theme'); if (th) document.documentElement.dataset.theme = th; } catch (_) { /* fine */ }
load().catch((e) => { document.getElementById('app').replaceChildren(h('p', { class: 'loading' }, e.message)); });
// Refresh every few seconds, but never under someone's fingers.
setInterval(() => {
  const a = document.activeElement;
  const typing = a && (a.tagName === 'INPUT' || a.tagName === 'SELECT' || a.tagName === 'TEXTAREA');
  if (!document.hidden && !typing && !document.querySelector('.modal-bg')) load().catch(() => {});
}, 4000);
