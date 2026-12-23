// The real window on Windows, in GitHub's tests (.github/workflows/ci.yml): light or dark as Windows
// is, changing with it; the owner's choice, kept when it opens again; the title bar along with the page.
//   node tools/wintest/window.mjs KITFOLDER [PICTURES]      KITFOLDER has OWN DevKit.exe and portable.txt
//   node tools/wintest/window.mjs --drive KITFOLDER         on a drive that can be taken out (drive.ps1): quitting there
import { execFileSync, spawn } from 'node:child_process';
import { mkdirSync, readFileSync, rmSync } from 'node:fs';
import { join, resolve } from 'node:path';

const args = process.argv.slice(2), onDrive = args[0] === '--drive' && !!args.shift();
const kit = resolve(args[0]), pics = args[1] && resolve(args[1]);
if (!process.env.CI) throw new Error("this changes Windows' own colours: it's for GitHub's machines");
if (pics) mkdirSync(pics, { recursive: true });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const win = (...a) => execFileSync('powershell', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', join(import.meta.dirname, 'window.ps1'), ...a], { encoding: 'utf8' }).trim();
const windowsLight = (on) => {
  execFileSync('reg', ['add', 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize', '/v', 'AppsUseLightTheme', '/t', 'REG_DWORD', '/d', on ? '1' : '0', '/f']);
  win('tell');
};
async function until(what, f, ms = 90000) {
  let last;
  for (const t = Date.now(); Date.now() - t < ms; await sleep(250)) {
    try { last = await f(); if (last) return last; } catch (e) { last = e.message; }
  }
  throw new Error(`${what}: ${last}`);
}
let bad = 0;
const is = (what, got, want) => { const ok = String(got) === String(want); if (!ok) bad++; console.log(`${ok ? 'ok  ' : 'BAD '} ${what}${ok ? '' : `: ${got}, not ${want}`}`); };

// open starts OWN DevKit and gives back a way to ask its page.
async function open() {
  const file = join(kit, 'url.txt');
  rmSync(file, { force: true });
  const p = spawn(join(kit, 'OWN DevKit.exe'), ['--url-file', file], { stdio: 'ignore' });
  const url = await until('the page has an address', () => readFileSync(file, 'utf8'));
  const page = await until('the window shows the page', async () => (await (await fetch('http://127.0.0.1:9333/json/list')).json()).find((t) => t.type === 'page' && t.url.startsWith(new URL(url).origin)));
  const ws = new WebSocket(page.webSocketDebuggerUrl);
  await new Promise((r, j) => { ws.onopen = r; ws.onerror = () => j(new Error("can't talk to the page")); });
  let n = 0; const waiting = new Map();
  ws.onmessage = (m) => { const d = JSON.parse(m.data); waiting.get(d.id)?.(d); waiting.delete(d.id); };
  const js = async (code) => {
    const id = ++n;
    const d = await new Promise((r) => { waiting.set(id, r); ws.send(JSON.stringify({ id, method: 'Runtime.evaluate', params: { expression: code, awaitPromise: true, returnByValue: true } })); });
    if (d.result?.exceptionDetails) throw new Error(d.result.exceptionDetails.exception?.description || 'an error in the page');
    return d.result?.result?.value;
  };
  await until('the page is ready', () => js("document.querySelectorAll('button').length > 5"));
  return { js, over: () => p.exitCode !== null, quit: async () => { ws.close(); p.kill(); await until('it ends', () => win('title') === 'none'); await sleep(1500); } };
}
// wears checks the page, its real colours and the title bar.
async function wears(app, what, look) {
  await until(`${what}: the page`, async () => (await app.js('document.documentElement.dataset.theme')) === look, 8000).catch(() => {});
  is(`${what}: the page is ${look}`, await app.js('document.documentElement.dataset.theme'), look);
  // the text's own colour: light on dark, or dark on light
  const sum = await app.js("getComputedStyle(document.querySelector('h1')).color.match(/\\d+/g).slice(0, 3).reduce((a, b) => a + +b, 0)");
  is(`${what}: its text reads on that`, sum > 382 ? 'dark' : 'light', look);
  // the little messages are the other way round: 4.5 to 1 at least, on Windows 11's see-through background too
  const ratio = await app.js(`(() => {
    problem(new Error('A message, to look at'));
    const t = document.querySelector('.toast'), rgb = (s) => s.match(/[\\d.]+/g).map(Number), bg = rgb(getComputedStyle(t).backgroundColor);
    const light = (c) => { const [r, g, b] = c.slice(0, 3).map((x) => (x / 255 <= 0.03928 ? x / 255 / 12.92 : ((x / 255 + 0.055) / 1.055) ** 2.4)); return 0.2126 * r + 0.7152 * g + 0.0722 * b + 0.05; };
    const of = (x) => { const f = rgb(getComputedStyle(x).color), a = f[3] ?? 1, m = light(f.slice(0, 3).map((v, i) => v * a + bg[i] * (1 - a))), n = light(bg); return Math.max(m, n) / Math.min(m, n); };
    const r = Math.min(...[...t.querySelectorAll('span, button')].map(of)); hush(); return r;
  })()`);
  is(`${what}: its messages read too (${ratio.toFixed(1)} to 1)`, ratio >= 4.5, true);
  await until('the title bar', () => win('title') === (look === 'dark' ? '1' : '0'), 6000).catch(() => {});
  is(`${what}: the title bar is ${look}`, win('title') === '1' ? 'dark' : 'light', look);
  if (pics) win('shot', join(pics, what.replace(/[^a-z]+/gi, '-') + '.png'));
}

// leaves quits it on a drive, and looks what's left: with the window's button,
// say, or by closing the window when it isn't to stay in the tray.
async function leaves(how, quit) {
  const services = ['caddy', 'mariadb', 'mailpit'];
  console.log(execFileSync(join(kit, 'own.exe'), ['start', ...services], { encoding: 'utf8' }).trim());
  is(`${how}: they run from the drive`, services.concat('php-cgi').filter((n) => win('from', kit).split(' ').some((p) => p.startsWith(n))).length, 4);
  const app = await open();
  is(`${how}: OWN DevKit knows it's on a drive that can be taken out`, await app.js('S.d.onDrive'), true);
  await quit(app);
  await until(`${how}: OWN DevKit quits`, app.over, 60000).then(() => is(`${how}: OWN DevKit quits`, 'yes', 'yes'), (e) => is(e.message, 'no', 'yes'));
  is(`${how}: nothing runs from the drive any more`, win('from', kit), '');
  await until('the drive is free', () => win('free', kit) === 'free', 15000).catch(() => {});
  is(`${how}: nothing holds the drive`, win('free', kit), 'free');
}

try {
  // the page answers questions on this port. (A policy: as an administrator, which GitHub's runner is, the window ignores the variable for it.)
  execFileSync('reg', ['add', 'HKLM\\SOFTWARE\\Policies\\Microsoft\\Edge\\WebView2\\AdditionalBrowserArguments', '/v', 'OWN DevKit.exe', '/t', 'REG_SZ', '/d', '--remote-debugging-port=9333', '/f']);
  if (onDrive) {
    await leaves('its button', (app) => app.js('void leaveDrive()'));
    await leaves('its X, with the tray off', async (app) => {
      await app.js("api('POST', '/api/desktop', { tray: false })");
      win('close');
    });
    // in the middle of loading a database: that's finished first
    const own = (...a) => execFileSync(join(kit, 'own.exe'), a, { encoding: 'utf8' }).trim();
    const rows = () => own('run', 'mariadb', '-u', 'root', '-h', '127.0.0.1', '-P', '3319', '-N', '-e', 'select group_concat(i) from wp_half.h');
    await leaves('while a database is loaded', async (app) => {
      own('run', 'mariadb', '-u', 'root', '-h', '127.0.0.1', '-P', '3319', '-e', 'create database wp_half');
      const sql = 'create table h (i int); insert into h values (1); do sleep(5); insert into h values (2); do sleep(5); insert into h values (3);';
      await app.js(`void fetch('/api/db/import?project=half', { method: 'POST', body: '${sql}', headers: { 'Content-Type': 'application/sql' } })`);
      await until('it begins', () => rows() === '1');
      await app.js('void leaveDrive()');
    });
    own('start', 'mariadb');
    is('all of it is in', rows(), '1,2,3');
    own('stop', 'mariadb');
    console.log(bad ? `${bad} BAD` : 'all right');
    process.exit(bad ? 1 : 0);
  }
  windowsLight(true);
  let app = await open();
  await wears(app, 'Automatic, Windows light', 'light');
  windowsLight(false);
  await wears(app, 'Automatic, Windows turned dark', 'dark');
  await app.js("setLook('light')");
  await wears(app, 'Light picked, Windows dark', 'light');
  await app.quit();
  app = await open();
  await wears(app, 'opened again, Light kept', 'light');
  await app.js("setLook('')");
  await wears(app, 'Automatic again, Windows dark', 'dark');
  windowsLight(true);
  await wears(app, 'Automatic, Windows turned light', 'light');
  await app.js("setLook('dark')");
  await wears(app, 'Dark picked, Windows light', 'dark');
  is('the choice is in the kit', JSON.parse(readFileSync(join(kit, 'settings.json'), 'utf8')).look, 'dark');
  win('close');
  await until('its X closes the window', () => win('title') === 'none', 10000).then(() => is('its X closes the window', 'yes', 'yes'), (e) => is(e.message, 'no', 'yes'));
  await app.quit();
} catch (e) {
  bad++; console.log('BAD  ' + e.message + '\n' + win('what'));
  if (pics) try { win('shot', join(pics, 'at-the-error.png')); } catch { /* no window */ }
}
console.log(bad ? `${bad} BAD` : 'all right');
process.exit(bad ? 1 : 0);
