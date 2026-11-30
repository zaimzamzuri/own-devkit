# Changelog

## v0.2.4 (2026-12-01)

- **A redesigned window.** A sidebar (Installed, Add tools, Stacks, Projects, Settings) and one page at a time. **Installed** is one quiet row per tool with only what you touch every day: the version in use, its PATH switch and, for a service, whether it's running with a Start or Stop button. Everything else opens under the row: how to connect, the port, Restart, starting with OWN DevKit, other versions, your own build, and PHP's extensions (the ones that are on, or all of them, with a search). **Add tools** has every tool on one page, filtered by kind. The window no longer refreshes while you're typing or picking from a menu.
- **Mailpit's inbox moves with its port.** It always listened on 8025, so with another Mailpit on the PC, giving Mailpit another port wasn't enough: it started, said it was running, then quit. The inbox is now 7000 above the mail port (8025 for 1025, 8035 for 1035), both are checked before starting, and the Open link uses the real one.
- Service cards showed "null" under their details; they don't.
- **A website**, at [zaimzamzuri.github.io/own-devkit](https://zaimzamzuri.github.io/own-devkit/), and a new README.

## v0.2.3 (2026-12-01)

- The `</>` in the icon is smaller and thinner, so the mark around it leads.

## v0.2.2 (2026-12-01)

- **A new icon**: Project OWN's new mark (the open O of OWN with a thin wireframe globe leaving it), with OWN DevKit's own `</>` inside the ring. It shows in the window, the taskbar, Explorer and the Start menu.

## v0.2.1 (2026-11-30)

- **Its own icon**: OWN DevKit and `own` carry the OWN mark (in the title bar, the taskbar, Explorer and the Start menu) and their version and description in Properties → Details, instead of Windows' plain program icon.
- **Sharp at any display scaling**: the window now draws at the screen's real resolution at 125%, 150% or 175%, instead of being stretched and blurred by Windows, and opens at the same size as before (kept within a small screen).

## v0.2.0 (2026-11-30)

- **Ready-made stacks**: Laravel, WordPress, Node.js and PostgreSQL, Python and PostgreSQL, Go and PostgreSQL. One click (or `own preset NAME`) installs what's missing and starts the services, which then start with OWN DevKit.
- **Stack files**: **Save my stack** (`own stack save`) writes `own-stack.json` with each tool's version and the services that run; **Load a stack file** (`own stack load`) installs the same versions, switches to them and starts the same services, so a team works on one stack.
- **Your own builds**: add a tool from a folder or a zip (`own add-local`): a PHP with extra extensions, a nightly Node.js. It's checked to be that tool, becomes a version of its own, and switches like any other.
- **PHP's extensions**: every extension a PHP version has, switched on and off from the PHP card or `own ext` (Zend extensions such as OPcache and Xdebug too).
- A preset tool with no version line (Mailpit, Caddy) is found when any version is installed.

## v0.1.0 (2026-11-30)

The first release.

- **Twelve tools to pick from:** PHP (8.1 to 8.6), Composer, Node.js (22, 24, 26), Bun, Deno, Python (3.13 to 3.15), Go, Java (Temurin 17, 21, 25), MariaDB (11.8, 12.3), PostgreSQL (18, 19), Mailpit and Caddy. Each version is its makers' official Windows build, checked against a SHA-256 pinned in this release.
- **Several versions side by side**, switched by re-pointing a folder link, so PATH never changes; **on PATH** per tool, only if you want, and put back exactly as it was when you turn it off.
- **Per-project versions** in `own.toml`, for `own shell` and the window's terminals.
- **Portable** (a `portable.txt` next to the program) **or installed** (in your AppData, no admin rights).
- **Services** with no window, on 127.0.0.1 only: MariaDB and PostgreSQL (each version line with its own data folder), Mailpit (PHP's `mail()` goes there) and Caddy (each project at `http://NAME.localhost`, with PHP). Each can have its own port; a port another program holds is spotted and explained.
- **PHP ready to use:** `php.ini` for development, the usual extensions on, Mozilla's CA list so HTTPS from PHP works, `pip` for Python, `composer` anywhere.
- **A window and a command line** (`own`), sharing one stack.
