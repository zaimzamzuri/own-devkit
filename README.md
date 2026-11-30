# OWN DevKit

**Your web dev stack on Windows. Pick only what you need, portable or installed.**

OWN DevKit is a free, open-source alternative to Laragon and XAMPP, from [Project OWN (Open Web Node)](https://github.com/zaimzamzuri/project-own). Install PHP, Node.js, Python, Go, Java, Bun, Deno, MariaDB, PostgreSQL, Composer, Mailpit or Caddy: several versions side by side, switched in a click, each put on PATH only if you want. Nothing you didn't ask for.

- **Only what you pick.** No bundled web server you'll never use: install PHP alone, or Node alone, or a whole stack.
- **Official builds, checked.** Every tool comes from its makers' own site (windows.php.net, nodejs.org, python.org's NuGet package, go.dev, adoptium.net, mariadb.org, postgresql.org via EDB, getcomposer.org, GitHub releases) and is checked against a SHA-256 pinned in the release before anything is unpacked.
- **Several versions side by side.** PHP 8.1 to 8.6, Node.js 22 to 26, Python 3.13 to 3.15 and the rest. Switching re-points a folder link, so PATH never has to change.
- **Per-project versions.** An `own.toml` in a project folder (`php = "8.3"`, `node = "22"`) puts those versions first in that project's terminal, like mise or asdf.
- **On PATH, or not.** Each tool has its own switch. Off by default, and turning it off puts your PATH back exactly as it was.
- **Portable or installed.** Installed: in your own AppData, for your Windows user only, with **no admin rights** ever. Portable: put the program in a folder with an empty `portable.txt` next to it, and everything lives in that folder (copy it to a USB stick).
- **Services that stay out of the way.** MariaDB, PostgreSQL, Mailpit and Caddy run in the background with no window, listening only on 127.0.0.1, so they're never reachable from the network and Windows Firewall never asks. Each has its own port you can change (handy when MySQL, XAMPP or Herd already has 3306 or 80).
- **Projects at NAME.localhost.** With Caddy, each folder in your projects folder is a site at `http://NAME.localhost` (from its `public` folder if it has one, as Laravel does), with PHP. Browsers send `.localhost` to your own PC, so there's no hosts file to edit.
- **Email that never leaves your PC.** PHP's `mail()` goes to Mailpit, whose inbox shows every email your apps send.
- **Ready-made stacks.** Laravel, WordPress, Node.js and PostgreSQL, Python and PostgreSQL, Go and PostgreSQL: one click installs what's missing and starts the services.
- **Your stack, shared.** **Save my stack** writes `own-stack.json` (each tool's version, and which services run); a teammate loads it and gets the same.
- **Your own builds.** Add a PHP with extra extensions, or a nightly Node.js, from a folder or a zip: it becomes a version of its own, to switch to like any other.
- **PHP's extensions, switched per version**, from the PHP card or `own ext`.
- **A window and a command line.** `OWN DevKit.exe` for clicking, `own` for typing; they share the same stack.

## Install

Download the latest release from the [Releases page](https://github.com/zaimzamzuri/own-devkit/releases): `OWN-DevKit-VERSION-windows-x64.zip` holds `OWN DevKit.exe` and `own.exe`. Unzip it anywhere and open **OWN DevKit**.

Or, in PowerShell:

```powershell
irm https://github.com/zaimzamzuri/own-devkit/releases/latest/download/install.ps1 | iex
```

It downloads the release, checks it against the release's SHA-256 list, puts it in `%LOCALAPPDATA%\Programs\OWN DevKit`, adds a Start menu entry and opens it. No admin rights.

**Portable:** use `OWN-DevKit-VERSION-portable.zip`, which has `portable.txt` in it. Unzip it to a USB stick or any folder; everything stays in that folder.

Needs Windows 10 or 11 (64-bit), with WebView2, which Windows 11 has and Windows 10 gets with Microsoft Edge. Without it, the window opens in your browser instead.

## The command line

The first time OWN DevKit opens (installed, not portable), it puts the `own` command on your PATH.

```text
own list                    what's installed, in use and on PATH
own add php 8.4             install a version (the newest 8.4)
own use php 8.3             switch the version in use
own remove php 8.3.30       remove a version
own path php on             put PHP on PATH for every new terminal (off to undo)
own start mariadb           start, stop or restart a service
own port mariadb 3307       give a service another port
own status                  which services are running
own shell                   a shell with this folder's own.toml versions first on PATH
own env                     the PATH own shell would use, for scripts
own preset laravel          a ready-made stack: installs what's missing, starts its services
own stack save              your stack to own-stack.json, to share
own stack load FILE         set up a stack someone saved
own add-local php 8.4.14-mine D:\Builds\php    your own build, from a folder or a zip
own ext                     the PHP in use's extensions (own ext on ldap, own ext off xdebug)
```

### own.toml

```toml
# the versions this project uses
php = "8.3"
node = "22"
```

`own shell` in that folder (or any folder under it), and the window's **Terminal** button on the project, put those versions first on PATH. A version like `8.3` means the newest 8.3 you have installed.

## What's in it, and how it's set up

| Tool | Versions | Set up for you |
|---|---|---|
| PHP | 8.1 to 8.6 (non-thread-safe x64) | `php.ini` from `php.ini-development`, with curl, fileinfo, gd, intl, mbstring, exif, mysqli, openssl, PDO (MySQL, PostgreSQL, SQLite), sqlite3, sodium and zip on; 512 MB memory, 64 MB uploads; Mozilla's CA list so HTTPS from PHP works; `mail()` to Mailpit |
| Composer | 2 | `composer` works anywhere PHP is on PATH |
| Node.js | the long-term-support lines and the current one | npm and npx |
| Python | the three newest | pip (`pip` works, and `python -m pip`) |
| Go, Java (Temurin JDK), Bun, Deno | newest stable | |
| MariaDB | the two newest long-term-support lines | its own data folder per version line; user root, no password, 127.0.0.1 only |
| PostgreSQL | the two newest | its own data folder per major version; user postgres, no password, 127.0.0.1 only |
| Mailpit | newest | SMTP on 127.0.0.1:1025, the inbox at http://127.0.0.1:8025 (given another port, the inbox moves with it: 1035 and 8035) |
| Caddy | newest | `http://NAME.localhost` for each project, with 4 PHP workers |

The list is made by `tools/catalog-gen` from each project's own release list; each release of OWN DevKit pins what was current when it was made.

## Where everything lives

```text
%LOCALAPPDATA%\OWN DevKit\     (or the program's folder, when portable)
  tools\NAME\VERSION\          each version, as unpacked from its official build
  current\NAME                 a link to the version in use (what PATH points at)
  data\                        databases and Mailpit's mail
  www\                         your projects (or a folder you choose)
  logs\                        each service's output
  bin\own.exe                  the command line
```

Removing a version deletes its folder; a database's data stays in `data\`. To remove OWN DevKit, stop its services, turn its tools off PATH, and delete that folder.

## Privacy and safety

- Downloads come only from each tool's makers, checked against SHA-256s pinned in the release. A file that doesn't match is deleted, never unpacked.
- Nothing is sent anywhere else: no accounts, no telemetry, no update pings.
- Nothing runs as administrator. Services listen only on 127.0.0.1.
- The window is a small web page served by the app on 127.0.0.1, guarded by a random token, so other programs and web pages can't drive it.

## Building

Go 1.26. On any system:

```sh
go test ./...
# the icon, manifest and version details (optional: without them it builds, with Windows' plain icon)
go run ./tools/icon-gen winres
for c in devkit own; do go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out cmd/$c/rsrc --arch amd64; done
GOOS=windows go build -ldflags "-H windowsgui" -o "OWN DevKit.exe" ./cmd/devkit
GOOS=windows go build -o own.exe ./cmd/own
go run ./tools/catalog-gen        # refresh the catalogue (pins each build)
```

## License

AGPL-3.0, like the rest of Project OWN. The fonts are under the SIL Open Font License; see [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). Each tool OWN DevKit installs keeps its own licence.
