<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/readme/hero-dark.svg">
  <img src=".github/readme/hero-light.svg" width="830" alt="OWN DevKit. Portable. Free. And you own it. A portable local web development environment for Windows and Mac. Keycaps press O, W, N, A, D, D, P, H, P, 8, dot, 4 and Enter, and a PowerShell window shows real output from v0.20.1: own add php 8.4, then Installing PHP 8.4.28 from windows.php.net, a progress bar filling to 100%, 33.7 of 33.7 MB, then PHP 8.4.28 is installed. In use: 8.4.28. To use it in every terminal: own path php on.">
</picture>

<br>

**OWN DevKit is a portable local web development environment for Windows and Mac.**<br>
Free and open source, and you own it.

The PHP, Node.js, Python, Go and database versions you want, side by side, straight from their makers.<br>
Drop a project in and it runs at `NAME.localhost`. Carry the whole kit on a USB stick. No admin rights.

[![CI](https://github.com/zaimzamzuri/own-devkit/actions/workflows/ci.yml/badge.svg)](https://github.com/zaimzamzuri/own-devkit/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zaimzamzuri/own-devkit?label=release&color=e4572e)](https://github.com/zaimzamzuri/own-devkit/releases/latest)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-1f2328)](LICENSE)
![Windows 10 · 11, x64](https://img.shields.io/badge/Windows-10%20%C2%B7%2011%2C%20x64-1f2328)
![macOS 14 or newer, Apple silicon](https://img.shields.io/badge/macOS-14%20or%20newer%2C%20Apple%20silicon-1f2328)
![No admin rights](https://img.shields.io/badge/admin%20rights-none-1f2328)

[**Website**](https://zaimzamzuri.my/own-devkit/) · [**Download**](https://github.com/zaimzamzuri/own-devkit/releases/latest) · [Changelog](CHANGELOG.md) · [Project OWN (Open Web Node)](https://github.com/zaimzamzuri/project-own)

</div>

## Install

**On Windows**, in PowerShell:

```powershell
irm https://github.com/zaimzamzuri/own-devkit/releases/latest/download/install.ps1 | iex
```

**On a Mac** with Apple silicon, in Terminal:

```sh
curl -fsSL https://zaimzamzuri.my/own-devkit/mac | sh
```

Either line downloads the latest release, checks it against the release's SHA-256 list, installs it (in `%LOCALAPPDATA%\Programs\OWN DevKit` with a Start menu entry, or in your Mac's Applications folder) and opens it. **No admin rights.**

<details>
<summary><b>Or a kit you can carry on a USB stick, or with Scoop</b></summary>

<br>

**On a USB stick, for Windows:** take the `portable` zip from [Releases](https://github.com/zaimzamzuri/own-devkit/releases/latest) and unzip it onto the stick. It has a `portable.txt` beside the program, so everything stays in that folder. (`windows-x64` is the same program without that file, to unzip anywhere.)

**On a drive or a USB stick, for Macs:** give the installer a folder on it. The Mac's own format, APFS, is fine, and so is exFAT, as most sticks have it.

```sh
curl -fsSL https://zaimzamzuri.my/own-devkit/mac | sh -s -- --portable="/Volumes/My Drive/DevKit"
```

**With [Scoop](https://scoop.sh)**, on Windows:

```powershell
scoop bucket add own https://github.com/zaimzamzuri/scoop-bucket
scoop install own/own-devkit
```

Scoop keeps the programs and updates them (`scoop update own-devkit`); your tools, databases and settings stay in `%LOCALAPPDATA%\OWN DevKit` either way.

</details>

Needs Windows 10 or 11, 64-bit, or a Mac with Apple silicon (M1 or newer) and macOS 14 or newer. On Windows, the window uses WebView2 (built into Windows 11, and into Windows 10 with Microsoft Edge); without it, the window opens in your browser. What's different on a Mac: [On a Mac](#on-a-mac).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/app-projects-dark.webp">
  <img src="docs/img/app-projects-light.webp" width="830" alt="The OWN DevKit window, Projects: clinic (Django on Python 3.15), landing (a static site), shop (PHP 8.4) and storefront (Node.js 24.22), each at its .localhost address, with live visits in the Pulse strip.">
</picture>

<p align="center"><sub>The real window: four projects of four kinds, each at its own <code>.localhost</code> address.</sub></p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/readme/strip-dark.svg">
  <img src=".github/readme/strip-light.svg" width="830" alt="Drop a folder in. It runs. Step 1, drop a folder in: shop joins clinic and landing in the projects folder. Step 2, press Run: composer install, npm install, .env and migrations are ticked off one by one. Step 3, it runs: shop.localhost, running, on PHP 8.4, and at https://shop.localhost too.">
</picture>

## A minute with it

Real output, from a new portable copy on a PC that already runs MySQL on port 3306, so MariaDB gets another port:

```text
PS> own add php 8.4
Installing PHP 8.4.28 from windows.php.net
  [##############################] 100%  33.7 of 33.7 MB
PHP 8.4.28 is installed. In use: 8.4.28
To use it in every terminal: own path php on

PS> own add php 8.3
Installing PHP 8.3.37 from windows.php.net
  [##############################] 100%  32.6 of 32.6 MB
PHP 8.3.37 is installed. In use: 8.4.28
To use it in every terminal: own path php on

PS> own use php 8.3
Now using PHP 8.3.37

PS> own add mariadb 11.8
Installing MariaDB 11.8.10 from downloads.mariadb.org
  [##############################] 100%  94.4 of 94.4 MB
MariaDB 11.8.10 is installed. In use: 11.8.10
To use it in every terminal: own path mariadb on

PS> own port mariadb 3317
MariaDB will use port 3317 from its next start

PS> own start mariadb
MariaDB: running. Host 127.0.0.1, port 3317, user root, no password
```

The same commands work in a Mac's Terminal. Nothing goes on your PATH until you ask: `own add` says how (`own path php on`), and `own path php off` puts PATH back exactly as it was. And a service never fights for a port: started where another program already listens, it stops and says which one instead, `own: mysqld.exe on this PC already uses port 3306: stop it, or give MariaDB another port`.

And per project: an `own.toml` puts that project's versions first in its terminal (`own shell`, or the window's **Terminal** button).

```toml
# the versions this project uses
php = "8.4"
node = "24"
```

## Why developers use it

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/readme/facts-dark.svg">
  <img src=".github/readme/facts-light.svg" width="830" alt="In numbers, as keycaps: 34 tools on Windows and 21 on a Mac, every download checked. 6 PHP versions side by side, 8.1 to 8.6 (8.2 to 8.6 on a Mac). 17 kinds of project it reads and runs. 0 admin rights, accounts or telemetry. About 20 MB for OWN DevKit itself in the Windows tray, window closed.">
</picture>

### <kbd>F3</kbd> Projects

Drop a folder in and it runs: read from its own files, set up, and served at `NAME.localhost`.

| | |
|---|---|
| **Projects first** | Every folder is a project: Laravel, Symfony, WordPress, Venturi, Next.js, Nuxt, Vite, Astro, SvelteKit, Express, Django, Flask, FastAPI, Rails, Sinatra or any Rack app, Go, or a static site, read from its own files. Run installs what it needs, sets it up (composer install, npm install, `.env`, migrations) and starts its dev servers behind `NAME.localhost`, with a Laravel app's queue and scheduler. |
| **New or existing** | Drop a project folder in, or start from a template (Laravel, WordPress, Venturi, Next.js, Django, Rails, Go). |
| **Projects at `NAME.localhost`** | With Caddy, each folder in your projects folder is a site (from its `public` folder if it has one), with PHP. No hosts file to edit. |
| **HTTPS, locally** | Every project at `https://NAME.localhost` too, with a certificate from the kit's own authority, trusted on your PC or Mac with one click. |
| **.htaccess, when you need it** | Turn on Apache for PHP projects: Caddy stays in front, and Apache reads each project's `.htaccess` (WordPress permalinks, rewrite rules, older PHP apps). |

### <kbd>F4</kbd> Versions and tools

Exactly the versions you want, from their makers, side by side, switched without touching PATH.

| | |
|---|---|
| **Only what you pick** | Install PHP alone, Node alone, or a whole stack. No bundled web server you'll never use. |
| **Official builds, checked** | Every tool comes from its makers' own downloads and must match a SHA-256 pinned in the tool list before anything is unpacked. (Two have no official build for Macs, PHP and MariaDB: there they're [built from their makers' source](#on-a-mac), in the open.) |
| **Versions side by side** | Each version lives in its own folder. "In use" is a folder link; switching re-points it, so PATH never changes, and running PHP projects go on with the new version. |
| **Per-project versions** | `own.toml` in a project folder (`php = "8.3"`, `node = "22"`), and that project's terminal uses them, with `composer`, `npm`, `wp` and the rest beside them. |
| **PATH, only if you want** | Each tool has its own switch, off by default. Off puts your PATH back exactly as it was. |
| **Your own builds** | Add a PHP with extra extensions, or a nightly Node.js, from a folder or a zip. |
| **Up to date by itself** | A daily look at GitHub (switchable): new tool versions from a signed tool list, the day they're out, and one click to update OWN DevKit and restart. |
| **Stacks for the team** | Ready-made stacks (Laravel, WordPress, Node.js + PostgreSQL, Python + PostgreSQL, Go + PostgreSQL), and `own-stack.json` to share yours. |

### <kbd>F5</kbd> Portable, free and yours

One folder that is the whole kit: on your PC or Mac, or on a USB stick that works on any other.

| | |
|---|---|
| **Free, and yours** | A portable local web development environment, free and open source: no licence key, no account, no paid tier. Your stack, your way, anywhere: the kit is one folder, and it's yours. |
| **Portable or installed** | Installed: in your own user folder, no admin, ever. Portable: one folder on a USB stick (exFAT is fine), the same on every PC you plug it into; and one from a Mac, the same on every Mac. When you take it out, what runs from it is stopped properly first. |
| **Your editor, in the kit** | VS Code, VSCodium, Sublime Text, Notepad++, Neovim or a JetBrains IDE, with its extensions and settings kept in the kit. Or the editors your PC or Mac has already, found by themselves: VS Code, Cursor, Windsurf, Zed, Sublime Text, the JetBrains ones and more. Projects open with your tools on the editor's PATH. |
| **In the tray, from sign-in** | Close the window and OWN DevKit stays in the tray, at about 20 MB (in a Mac's menu bar, about 40 MB): backups keep their schedule, and what you run keeps running. It can open by itself when you sign in, too. |
| **Light and dark** | Automatic, as your system is, or always light or always dark. |

### <kbd>F6</kbd> Pulse, Ctrl+K and sharing

See what your projects are doing, do anything by typing, and show your work to a phone or the world.

<table>
<tr>
<td width="33%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-run-dark.webp"><img src="docs/img/app-run-light.webp" alt="The storefront project's sheet: npm run dev running on port 3100 behind storefront.localhost, its setup log and its output."></picture><br><sub><b>A project, running</b></sub></td>
<td width="33%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-pulse-dark.webp"><img src="docs/img/app-pulse-light.webp" alt="Pulse: visits in the last minute, the slowest page, emails caught, warnings and errors, and a live feed of visits, an order email Mailpit caught and a PHP warning with its file and line."></picture><br><sub><b>Pulse</b></sub></td>
<td width="33%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-palette-dark.webp"><img src="docs/img/app-palette-light.webp" alt="Ctrl+K with 'store' typed: stop storefront, open it in the browser or VS Code, a terminal in it, share it to a phone or with a public link, or see its backups."></picture><br><sub><b><kbd>Ctrl</kbd>+<kbd>K</kbd></b></sub></td>
</tr>
</table>

| | |
|---|---|
| **Pulse** | Visits with status and time, emails caught, PHP warnings with file and line, dev servers' output, live. |
| **Ctrl+K** | Run, stop, share, publish, back up, switch, open, anything, by typing (⌘K on a Mac). |
| **Share it** | To your phone on the same Wi-Fi (with a QR code), to your Tailscale devices, or to anyone with a public link through a Cloudflare tunnel: no account, no router settings. A WordPress site's links work there too, with nothing changed in its database. Hidden files, such as `.env` and `.git`, are never served. |
| **A window and a command line** | OWN DevKit's window for clicking, `own` for typing. Same stack. |

### <kbd>F7</kbd> Services, databases and debugging

Databases, mail, a cache and a debugger that run quietly on this computer only, and say which program has a port they need.

| | |
|---|---|
| **Services that stay quiet** | MariaDB, PostgreSQL, Mailpit and Caddy run with no window, on 127.0.0.1 only. A port another program holds is spotted and explained; give a database another one, and your projects' settings follow. |
| **Your databases, in the browser** | Adminer and phpMyAdmin at `adminer.localhost` and `phpmyadmin.localhost`, already signed in to the kit's MariaDB, MySQL and PostgreSQL; a project's database opens with one click, and a `.sql` dump imports into it. |
| **A Redis-compatible cache** | Garnet, Microsoft's Redis-compatible store, for caches, queues and sessions; new Laravel projects are pointed at it. |
| **Mail that never leaves** | PHP's `mail()` goes to Mailpit's inbox in your browser. |
| **Step debugging** | Xdebug for a PHP version with one switch, and VS Code set up for a project with one click: F5, a breakpoint, reload. No php.ini to edit. |

### <kbd>F9</kbd> Backups and <kbd>F10</kbd> Publish

Every project and its database on your schedule, and one click from a project to its site on your own server.

| | |
|---|---|
| **Backups, on your schedule** | Every project and its database to another drive, a USB stick, a shared folder, S3-compatible storage or an SFTP server, from every 15 minutes to once a day, kept as long as you say. Each backup is complete, yet a file that didn't change is never stored again. Restore a whole project or only the files you pick. |
| **Publish** | One click from a project to its site on your [Project OWN (Open Web Node)](https://github.com/zaimzamzuri/project-own) server, and you see the deploy through to its end. No site yet? OWN DevKit makes it, database, build and `.env` included. Pull the live database down, or push yours up. |

The whole story: [Backups](#backups) and [From your PC to your server](#from-your-pc-to-your-server).

## What's in it

On Windows, every tool comes from its makers' own downloads, pinned to a SHA-256 before it's unpacked. A Mac gets the same tools, made for Apple silicon, with a few differences: [On a Mac](#on-a-mac). Install only the ones you pick.

| Tool | Versions | From |
|---|---|---|
| **PHP** | 8.6 · 8.5 · 8.4 · 8.3 · 8.2 · 8.1 (non-thread-safe x64) | windows.php.net |
| **Node.js** | 26 · 24 · 22 | nodejs.org |
| **Python** | 3.15 · 3.14 · 3.13 | python.org's NuGet package |
| **Go** | 1.27 · 1.26 | go.dev |
| **Java** (Temurin JDK) | 25 · 21 · 17 | adoptium.net |
| **Ruby** | 4.0 · 3.4 | RubyInstaller (rubyinstaller.org), unpacked with 7-Zip's own `7zr` |
| **MSYS2** (Ruby's compilers) | 2026.11 | msys2.org's GitHub releases; its packages from MSYS2's own repositories, each signature-checked |
| **Bun** | 1 | github.com/oven-sh/bun |
| **Deno** | 2 | github.com/denoland/deno |
| **Composer** | 2 | getcomposer.org |
| **MariaDB** | 12.3 · 11.8 | mariadb.org |
| **PostgreSQL** | 19 · 18 | EnterpriseDB, postgresql.org's Windows builds |
| **MySQL** | 9.7 · 8.4 | dev.mysql.com |
| **Garnet** (Redis-compatible) | 2 | github.com/microsoft/garnet, on the .NET 10 runtime from dotnet.microsoft.com |
| **SQLite** (command line) | 3 | sqlite.org |
| **Adminer** | 6 | github.com/vrana/adminer |
| **phpMyAdmin** | 5.2 | phpmyadmin.net |
| **WP-CLI** | 2 | github.com/wp-cli/wp-cli |
| **Xdebug** | 3.5 (PHP 8.5 to 8.1) | xdebug.org |
| **Mailpit** | 1 | github.com/axllent/mailpit |
| **Caddy** | 2 | github.com/caddyserver/caddy |
| **Apache** (for `.htaccess`) | 2.4 | Apache Lounge (apachelounge.com), the build the Apache project points Windows users to |
| **Git** | 2 (MinGit) | gitforwindows.org |
| **restic** (for Backups) | 0.20 | github.com/restic/restic |
| **VS Code** | 1 | code.visualstudio.com |
| **VSCodium** | 1 | github.com/VSCodium/vscodium |
| **Sublime Text** | 4 | sublimetext.com |
| **Notepad++** | 8 | github.com/notepad-plus-plus |
| **Neovim** | 0.12 | github.com/neovim/neovim |
| **PhpStorm · WebStorm · PyCharm · IntelliJ IDEA · GoLand** | 2026.3 | jetbrains.com (their licences apply) |

The list is made by `tools/catalog-gen` from each project's own release list. Each OWN DevKit release pins what was current when it was made, and newer versions arrive every day through a signed tool list (see [New tool versions between releases](#new-tool-versions-between-releases)).

<details>
<summary><b>How each is set up for you</b></summary>

<br>

| Tool | Set up for you |
|---|---|
| PHP | `php.ini` from `php.ini-development`, with curl, fileinfo, gd, intl, mbstring, exif, mysqli, openssl, PDO (MySQL, PostgreSQL, SQLite), sqlite3, sodium and zip on; 512 MB memory, 64 MB uploads; Mozilla's CA list so HTTPS from PHP works; `mail()` to Mailpit |
| Xdebug | off until you switch it on for a PHP version; then step debugging on 127.0.0.1:9003 for every request, giving up within 20 ms when no debugger listens |
| Composer | `composer` works anywhere PHP is on PATH |
| MSYS2 | set up as RubyInstaller's `ridk install` does: a system update, then the UCRT64 GCC toolchain and build tools; Ruby finds it through `MSYS2_PATH`; never on PATH; added for the Ruby projects that compile gems |
| Node.js | npm and npx |
| Python | pip (`pip` works, and `python -m pip`) |
| MariaDB | its own data folder per version line; user root, no password, 127.0.0.1 only |
| PostgreSQL | its own data folder per major version; user postgres, no password, 127.0.0.1 only |
| Mailpit | SMTP on 127.0.0.1:1025, the inbox at http://127.0.0.1:8025 (given another port, the inbox moves with it: 1035 and 8035) |
| Caddy | `http://NAME.localhost` for each project; six PHP pages at once on Windows (`PHP_FCGI_CHILDREN` in the environment gives another number), up to 32 on a Mac |
| VS Code, VSCodium (on Windows) | portable mode: a `data` folder inside the version, moved to the new version when you switch |
| Sublime Text | its portable `Data` folder, moved along the same way |
| JetBrains IDEs | `bin\idea.properties` points settings, plugins, caches and logs at `data\NAME` in the kit |
| Neovim | its config and plugins in the kit (`XDG_CONFIG_HOME` and friends, in terminals and editors opened from OWN DevKit) |
| Git | in a portable kit, `GIT_CONFIG_GLOBAL` is `data\git\gitconfig` |

</details>

<details>
<summary><b>The command line</b></summary>

<br>

The first time OWN DevKit opens (installed, not portable), it puts the `own` command on your PATH, for new terminals. In a portable kit, the terminals you open from it have `own`.

```text
own list                    what's installed, in use and on PATH
own add php 8.4             install a version (the newest 8.4)
own use php 8.3             switch the version in use
own remove php 8.3.30       remove a version
own path php on             put PHP on PATH for every new terminal (off to undo)
own start mariadb caddy     start, stop or restart services
own stop all                stop everything: projects, their shares and services
own port mariadb 3307       give a service another port
own status                  which services are running
own shell                   a shell with this folder's own.toml versions first on PATH
own env                     the PATH own shell would use, for scripts
own run CMD [ARGS]          one command with the kit's tools and settings: own run php artisan migrate
own code [DIR]              open a folder in your editor
own preset laravel          a ready-made stack: installs what's missing, starts its services
own stack save              your stack to own-stack.json, to share
own stack load FILE         set up a stack someone saved
own add-local php 8.4.14-mine D:\Builds\php    your own build, from a folder or an archive
own ext                     the PHP in use's extensions (own ext on ldap, own ext off xdebug)
```

`own.toml` applies in its folder and every folder under it. A version like `8.3` means the newest 8.3 you have installed.

</details>

<details>
<summary><b>Stacks: ready-made, and your own</b></summary>

<br>

**Ready-made:** Laravel (PHP 8.4, Composer, Node.js 24 for Vite, MariaDB 11.8, Mailpit), WordPress (PHP 8.4, MariaDB 11.8, Caddy, Mailpit), Node.js + PostgreSQL, Python + PostgreSQL, Go + PostgreSQL. One click, or `own preset NAME`, installs what's missing and starts the services.

**Your own:** **Save my stack** (or `own stack save`) writes this, for a teammate to `own stack load`:

```json
{
  "kind": "own-devkit-stack",
  "version": 1,
  "tools": {
    "composer": "2.11.3",
    "mailpit": "1.34.1",
    "mariadb": "11.8.10",
    "node": "24.23.0",
    "php": "8.3.37"
  }
}
```

</details>

<details>
<summary><b>Where everything lives</b></summary>

<br>

```text
%LOCALAPPDATA%\OWN DevKit\     (or the program's folder, when portable)
  tools\NAME\VERSION\          each version, as unpacked from its official build
  current\NAME                 a link to the version in use (what PATH points at)
  data\                        databases and Mailpit's mail
  www\                         your projects (or a folder you choose)
  logs\                        each service's output
  bin\own.exe                  the command line
```

On a Mac:

```text
~/.own-devkit/                 (or the app's folder, when portable)
  tools/NAME/VERSION/          each version, as unpacked
  current/NAME                 a link to the version in use (what PATH points at)
  data/                        databases and Mailpit's mail
  logs/                        each service's output
  bin/own                      the command line
~/Sites/                       your projects (or a folder you choose; www/ in a portable kit)
```

Removing a version deletes its folder; a database's data stays in `data`.

**To take out a drive with a kit on it:** on a Mac, eject it as you always do, and OWN DevKit first stops everything that runs from it, and quits. On Windows, press **Stop everything and quit** at the bottom left of the window, or **Quit** in the menu of the tray icon; once that icon is gone, eject the drive.

A portable kit keeps all of this in its own folder, also what npm, Composer, pip and the others download. Two things still land on the computer it's plugged into: Go's own usage counters, and, from a stick formatted FAT32, npm's downloads, in the temporary folder.

**To remove OWN DevKit:** in Settings, stop trusting its HTTPS certificate and turn off starting when you sign in, if you had turned them on; turn its tools off PATH; choose **Stop everything** and then **Quit** in the menu of its icon; then delete that folder and the program (`%LOCALAPPDATA%\Programs\OWN DevKit`, or OWN DevKit in Applications). On Windows, your projects are in its `www` folder unless you chose another: move them out first. On a Mac they stay, in `~/Sites`.

</details>

<details>
<summary><b>Privacy and safety</b></summary>

<br>

- Downloads come only from each tool's makers, checked against SHA-256s pinned in the release. A file that doesn't match is deleted, never unpacked.
- Nothing about you or your computer is sent anywhere: no accounts, no telemetry. The one regular request is a daily look at GitHub for a newer OWN DevKit and tool list, which carries no ID (Settings, Updates, turns it off).
- Nothing runs as administrator. Services listen only on 127.0.0.1.
- The window is a small web page served by the app on 127.0.0.1, guarded by a random token, so other programs and web pages can't drive it.

</details>

<details>
<summary><b>Building it yourself</b></summary>

<br>

Go 1.26. On any system:

```sh
go test ./...
# the icon, manifest and version details (optional: without them it builds, with Windows' plain icon)
go run ./tools/icon-gen winres
for c in devkit own; do go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out cmd/$c/rsrc --arch amd64; done
GOOS=windows go build -ldflags "-H windowsgui" -o "OWN DevKit.exe" ./cmd/devkit
GOOS=windows go build -o own.exe ./cmd/own
go run ./tools/catalog-gen        # refresh the Windows tool list (pins each build)
go run ./tools/catalog-gen -mac   # and the Mac's
```

The Mac app, on a Mac with Go and Apple's command line tools: `sh mac/build.sh`. Its window is one Swift file, [`mac/DevKit.swift`](mac/DevKit.swift), around the same Go program.

`bash tools/catalog-key.sh` makes the tool list's signing key (once, or to replace one): the private half goes straight into the repository's `CATALOG_SIGNING_KEY` secret, the public half into `internal/catalog/catalog-key.pem`.

The website is in [`docs/`](docs/), published with GitHub Pages.

</details>

## On a Mac

The same OWN DevKit as a Mac app: a window, an icon in the menu bar, and `own` in Terminal. It asks for no administrator's password and needs none of Apple's developer tools.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/app-mac-dark.webp">
  <img src="docs/img/app-mac-light.webp" width="830" alt="The OWN DevKit window on a Mac, Projects: blog (WordPress on PHP 8.5 and MariaDB), clinic (Django on Python 3.15), landing (a static site), shop (PHP), storefront (Node.js) and studio (Laravel), each at its .localhost address, with live visits in the Pulse strip.">
</picture>

This is what's different from Windows:

| | On a Mac |
|---|---|
| **PHP** 8.6 · 8.5 · 8.4 · 8.3 · 8.2 | PHP has no official build for Macs, so [this repository builds it](.github/workflows/php-mac.yml), with Xdebug (8.6 gets it once Xdebug is ready for 8.6), from the source php.net publishes, on GitHub's own Macs. A new PHP is picked up within a day, and each build runs through its own checks before it's published. |
| **MariaDB** 12.3 · 11.8 | [Built the same way](.github/workflows/mariadb-mac.yml), from MariaDB's source. |
| **PostgreSQL**, **MySQL**, **Node.js**, **Go**, **Java**, **Bun**, **Deno**, **Garnet**, **SQLite**, **Mailpit**, **Caddy**, **restic** and the rest | Their makers' own builds for Apple silicon. |
| **Python** 3.15 · 3.14 · 3.13 | [python-build-standalone](https://github.com/astral-sh/python-build-standalone)'s builds: python.org's own needs an administrator to install. |
| **Git** | The build GitHub Desktop uses ([dugite-native](https://github.com/desktop/dugite-native)). It signs you in to GitHub and others in your browser, and keeps that in your keychain. |
| **Apache**, for `.htaccess` | The one that comes with macOS, run as you, once you turn it on. |
| **Editors** | The ones you have: VS Code, VSCodium, Cursor, Windsurf, Antigravity IDE, Zed, Sublime Text, Nova, the JetBrains IDEs, BBEdit, TextMate or Xcode. |
| **Ruby** | Not in the kit yet: a Ruby project runs with the Ruby you've installed. |
| **Trusting HTTPS** | The certificate goes in your own keychain, and the Mac asks for your password once. |
| **Your own network** | The first time something in OWN DevKit goes to another device at home or at work (a backup to a NAS, a server there), macOS asks whether it may. You can change the answer in System Settings, Privacy & Security, Local Network. |

To check that a PHP or MariaDB build was made by this repository's workflow, and from which commit: `gh attestation verify FILE --repo zaimzamzuri/own-devkit`, with a file from the [`php-mac`](https://github.com/zaimzamzuri/own-devkit/releases/tag/php-mac) or [`mariadb-mac`](https://github.com/zaimzamzuri/own-devkit/releases/tag/mariadb-mac) release.

## Backups

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/readme/backups-dark.svg">
  <img src=".github/readme/backups-light.svg" width="830" alt="Every backup complete. Only changes take space. A bar chart, an example from the demo kit in the screenshots: 5 full copies of its 5 projects would take 912 KB; 5 backups in OWN DevKit take 144 KB.">
</picture>

- **Every backup is complete, but only changes take space.** Each backup has every project as it was at that moment, so any one of them can bring everything back. A file that didn't change since the backup before isn't stored again: the new backup points to the copy already on the drive. In the demo kit above, 5 backups of 5 projects take 144 KB, where 5 full copies would take 912 KB, and a backup where nothing changed adds a few kilobytes. The Backups page shows both numbers for yours.
- **As often and as long as you like.** Every 15 minutes to once a day while OWN DevKit runs (in the tray too), or only when you press **Back up now**. Keep every backup for a number of hours, then one a day, one a week, one a month and one a year for as long as you say, or keep every backup forever.
- **Restore only what you need.** Open a backup and browse its folders, or see just what changed in it, and pick files and folders (or nothing, for the whole project). Bring them back into a new folder beside the project, or put them back where they were: the project is backed up first, so what's replaced stays in History. A database comes back as a `.sql` file, to import.
- **Off this PC, too.** Besides a folder, backups can go to **S3-compatible storage** (AWS S3, Backblaze B2, Cloudflare R2, Wasabi, MinIO and others: give the endpoint, the bucket, a folder in it, the region if it needs one, and an access key) or to **an SFTP server** (any server you reach with SSH: give the user, the server, the port and a folder). **Test it** reaches it and makes the backups there the first time. The access key's secret is kept in the kit, never in its settings and never on a command line: restic gets it in its environment. For SFTP, OWN DevKit makes an SSH key of its own in the kit and shows its public half, to add to that user's `authorized_keys` on the server, so no password is kept; the server's own key is pinned the first time it connects, and a server that answers with another key gets nothing. A [Project OWN](https://zaimzamzuri.my/project-own/) site's SFTP takes the key too (**Sign in with an SSH key instead**, then **Add key**): give a folder beside `public`, such as `backups`, so the backups are never on the web. Everything else, the schedule, how long they're kept, restoring and the password, works the same wherever they go.
- **A password, or not.** With one (the default), everything in the backups, databases too, is encrypted and only the password opens it. Without one, anyone who has the drive (or the bucket, or the server) can open them, and there's no password to lose. Switch either way whenever you like; the backups already made stay.
- Made by [restic](https://restic.net). `node_modules`, `vendor`, `.venv` and build caches are left out, since a project gets them back by itself.

<table>
<tr>
<td width="50%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-backups-dark.webp"><img src="docs/img/app-backups-light.webp" alt="The Backups page: back up automatically every hour; keep every backup for 24 hours, one a day for 14 days, one a week for 8 weeks, one a month for 12 months; the backups locked with a password; and History: 5 backups take 144 KB on the drive, where full copies would take 912 KB."></picture><br><sub><b>Backups, on your schedule</b></sub></td>
<td width="50%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-restore-dark.webp"><img src="docs/img/app-restore-light.webp" alt="The restore window for the shop project's latest backup, showing what changed: public/assets and public/assets/shop.js new, public/cart.php new, public/index.php changed; three picked, with Put back 3 and Restore 3 to a new folder."></picture><br><sub><b>Restore only what you pick</b></sub></td>
</tr>
</table>

## From your PC to your server

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/readme/publish-dark.svg">
  <img src=".github/readme/publish-light.svg" width="830" alt="Your server is one click away. On the left, OWN DevKit on your PC, with www\shop\ and its database; on the right, Project OWN on your own Linux server, with shop.example.com and its backups, encrypted. Publish and Push your database go to the server; Pull the live database and Copy its backups here come back to your PC.">
</picture>

OWN DevKit is part of [Project OWN (Open Web Node)](https://github.com/zaimzamzuri/project-own), a free control panel for your own Linux server. Build on your PC with OWN DevKit, then host the same PHP, Node.js, Python, Ruby and Go apps with Project OWN.

**Publish** joins the two. In the panel, make an API token (Settings, API tokens): one that may deploy the site, or one with your own access ("Same access as me") so OWN DevKit can make sites too. In OWN DevKit, Settings, Project OWN servers, **Connect a server** with the panel's address and that token; a panel with its own certificate shows its fingerprint first, to trust once. Then, in the project's **Publish** tab:

- **Pick its site** and press **Publish**: the server deploys what you've committed, and you see the deploy through to its end.
- **Or make its site on your server**: give it a domain, and OWN DevKit makes the site the project needs (the PHP or app version, its own database on the same engine as here, MariaDB or PostgreSQL, its repository with the build its framework needs, and its `.env`, `wp-config.php` or `DATABASE_URL` written for the server), then publishes. A PostgreSQL database needs Project OWN v0.24.0 or newer. A private repository needs the server's key added to it first; OWN DevKit shows it.
- **Pull from the server** brings the live database here; **Push to the server** sends yours there, MariaDB (or MySQL here) or PostgreSQL. Each side being replaced is saved first, and a WordPress site's address is changed on the way (with WP-CLI). A PostgreSQL dump goes without owners, grants or statistics, so it loads into the server's older PostgreSQL, as long as the database uses nothing that version lacks. Needs Project OWN v0.23.0 or newer (v0.24.0 for PostgreSQL).
- **Keep a copy of the server's backups here**: on the Backups page, under **Copies of your servers' backups**, pick a server and a folder (a drive, a NAS share). Every few hours while OWN DevKit runs, it fetches the server's backup stores, only what's new, checking every file against its SHA-256; files the server's keep rule removed stay 30 more days. Your PC asks and the server answers, so it works behind your router, and a break-in on the server can't reach the copy. The files stay encrypted, as on the server: its recovery kit opens them, and a site comes back from them on a new server. Needs Project OWN v0.29.0 or newer and a token of an owner or admin (read-only is enough).
- **Open a server's backup here**: **Open** on a copy, then pick the server's recovery kit (the .json from its Backups page). Pick a site, one of its backups, and browse it folder by folder; bring back all of it or what you pick. Its files come back as a new project in your projects folder, and its databases are loaded into MariaDB (or PostgreSQL) here, with their users and passwords as on the server, so the site's own settings work unchanged. Nothing is replaced, and nothing is written into the copy. The recovery kit is held only while OWN DevKit runs, never saved next to the copy.
- **Or try it on a staging copy first**: OWN DevKit has the server copy the site, its files and databases, to another domain, and the project then publishes there, from any branch (a new branch is pushed for you). When it's right, **Push to** the live site, files and/or databases; the server takes a safety snapshot of the live site first. Needs Project OWN v0.25.0 or newer.

<table>
<tr>
<td width="50%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-publish-dark.webp"><img src="docs/img/app-publish-light.webp" alt="The hub project's Publish tab: it publishes to hub.example.com on a Project OWN server, with a Publish button and the site's recent deploys."></picture><br><sub><b>Publish to your server</b></sub></td>
<td width="50%" valign="top"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/img/app-serveropen-dark.webp"><img src="docs/img/app-serveropen-light.webp" alt="Open a server's backup here: my-server.example.com:8443's backups, shop.example.com as it was on Dec 2, 2026, 2:15 PM, with public and the MariaDB database shop_k416.sql picked, Load its databases here, with their users, and Bring back 2."></picture><br><sub><b>Open a server's backup here</b></sub></td>
</tr>
</table>

OWN DevKit isn't **Project OWN Desktop**. That's a different program, from Project OWN: it runs the whole Project OWN server on your own computer, inside WSL on Windows or in a small Linux system on a Mac, to try the panel itself or to host sites from there. OWN DevKit doesn't use it or need it: its tools run on Windows or macOS itself, with no WSL and no virtual machine.

## New tool versions between releases

Each OWN DevKit release comes with a tool list, and a fresh one is published every day: [`.github/workflows/catalog.yml`](.github/workflows/catalog.yml) makes it again with `tools/catalog-gen` (each build from its makers' own downloads, pinned to its SHA-256), signs it with a key that only the workflow holds (the repository's `CATALOG_SIGNING_KEY` secret), and publishes it with its signature on the [`catalog` release](https://github.com/zaimzamzuri/own-devkit/releases/tag/catalog) when a tool has a new version: `catalog.json` for Windows, `catalog-mac.json` for Macs. That release is a prerelease, never "latest".

With its daily look at GitHub (Settings, Updates), OWN DevKit fetches the list and takes newer versions of the tools it knows from it, only if:

- its signature checks out with the public key built into OWN DevKit ([`internal/catalog/catalog-key.pem`](internal/catalog/catalog-key.pem));
- it's the list for this system, and newer than the one in use (an older one is refused, so it can't be played back);
- each build is a kind of download this OWN DevKit can unpack, from an `https://` address, with a SHA-256.

Every download is still checked against its SHA-256 before it's unpacked.

<details>
<summary><b>Check the list by hand</b></summary>

<br>

To check the list by hand (OpenSSL 3):

```sh
curl -LO https://github.com/zaimzamzuri/own-devkit/releases/download/catalog/catalog.json
curl -LO https://github.com/zaimzamzuri/own-devkit/releases/download/catalog/catalog.json.sig
openssl pkeyutl -verify -pubin -inkey internal/catalog/catalog-key.pem -rawin -in catalog.json -sigfile catalog.json.sig
```

The Mac's is `catalog-mac.json`, with `catalog-mac.json.sig`.

</details>

## Code signing

OWN DevKit's releases aren't code-signed yet, so Windows SmartScreen may warn the first time you start it ("Windows protected your PC": **More info**, then **Run anyway**). The Mac app isn't notarized by Apple either: installed with the line above it opens without a question, but macOS blocks one you downloaded with a browser until you allow it (System Settings, Privacy & Security, **Open Anyway**). What you can check instead:

- Every release is built by GitHub Actions on GitHub's own runners, from this repository's public source.
- Every release has a `SHA256SUMS` file. The installer and OWN DevKit's own updates check each download against it, and you can too: `Get-FileHash OWN-DevKit-VERSION-windows-x64.zip` in PowerShell, or `shasum -a 256 OWN-DevKit-VERSION-mac-arm64.zip` in a Mac's Terminal, gives the SHA-256 to compare.
- The tool list OWN DevKit takes newer tool versions from is signed, and checked with the key built into OWN DevKit (see [New tool versions between releases](#new-tool-versions-between-releases)).
- Committers and reviewers: [zaimzamzuri](https://github.com/zaimzamzuri). A change from anyone else comes as a pull request, reviewed before it's merged.

We'll apply for [SignPath Foundation](https://signpath.org)'s free code signing for open-source projects again once the project is better known.

### Privacy

OWN DevKit sends nothing about you or your computer anywhere. It reaches these places, and only these:
- **GitHub**, once a day, to see whether a newer OWN DevKit is out and to fetch the signed tool list (Settings, Updates turns both off), and to fetch OWN DevKit when you update.
- **The makers' own download sites** (windows.php.net, nodejs.org, python.org, mariadb.org and the rest in the list above; GitHub for the PHP and MariaDB builds for Macs), when you add a tool or a project needs one.
- Only when you turn them on or ask: **Cloudflare** (a project's public link), **your own Project OWN servers** (Publish), **wordpress.org** (a new WordPress site), **github.com** (a new Venturi shop), **your editor's extension marketplace** (Set VS Code up), and **where your backups go** (the folder you pick, or your own S3-compatible storage or SFTP server).

There's no account, no analytics and no telemetry.

## License

AGPL-3.0, like the rest of Project OWN. The fonts are under the SIL Open Font License; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Each tool OWN DevKit installs keeps its own licence.
