# Third-party notices

OWN DevKit is AGPL-3.0. It includes or builds on:

| Component | Use | Licence |
|---|---|---|
| [go-webview2](https://github.com/jchv/go-webview2) | the window (Microsoft Edge WebView2) | MIT, Copyright (c) 2020 John Chadwick, portions (c) 2017 Serge Zaitsev |
| [go-winloader](https://github.com/jchv/go-winloader) | used by go-webview2 | MIT |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | Windows calls | BSD-3-Clause |
| [github.com/ulikunitz/xz](https://github.com/ulikunitz/xz) | unpacking .tar.xz downloads (MSYS2) | BSD-3-Clause, Copyright (c) 2014-2022 Ulrich Kunitz |
| [rsc.io/qr](https://pkg.go.dev/rsc.io/qr) | the QR code for sharing a project to a phone | BSD-3-Clause, Copyright (c) 2011 The Go Authors |
| [Geist](https://github.com/vercel/geist-font) | the window's and the website's font | SIL Open Font License 1.1 (`internal/ui/web/fonts/OFL-Geist.txt`, `docs/fonts/OFL-Geist.txt`) |
| [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) | the window's and the website's monospaced font | SIL Open Font License 1.1 (`internal/ui/web/fonts/OFL-JetBrainsMono.txt`, `docs/fonts/OFL-JetBrainsMono.txt`) |

The tools OWN DevKit downloads for you (PHP, Node.js, Python, Go, Java, Bun, Deno, MariaDB, PostgreSQL, Composer, Mailpit, Caddy, Git, cloudflared, restic, Garnet and the .NET runtime it runs on, SQLite, Adminer, phpMyAdmin, Ruby (RubyInstaller), MSYS2 and the packages it installs, MySQL, 7-Zip's extractor, Apache (Apache Lounge), Xdebug, WordPress (for a new WordPress site), WP-CLI, the editors and IDEs, and Mozilla's CA list from curl.se) aren't part of it: each comes from its makers under its own licence, shown in the app next to each tool.

## On a Mac

The window is part of OWN DevKit (`mac/DevKit.swift`), on macOS's own AppKit and WebKit. Two tools come from other makers than on Windows: Python from [python-build-standalone](https://github.com/astral-sh/python-build-standalone) (its own work MPL-2.0; Python itself PSF-2.0), and Git from [dugite-native](https://github.com/desktop/dugite-native) (Git GPL-2.0, with Git Credential Manager and Git LFS, both MIT).

PHP and MariaDB have no official builds for Macs, so this repository builds them from their makers' source:

- **PHP** (PHP License 3.01) with [StaticPHP](https://github.com/crazywhalecc/static-php-cli) (MIT), which makes the small changes that build it into one file, by [php-mac.yml](.github/workflows/php-mac.yml). `BUILT.txt` in each file lists every library in it, its version and its source; `licenses/` has the licence text of each. The sources of the ones under the LGPL (gettext, GMP, libidn2, libiconv, libunistring and QDBM) are on the [`php-mac` release](https://github.com/zaimzamzuri/own-devkit/releases/tag/php-mac), next to the builds.
- **MariaDB** (GPL-2.0), its source unchanged, with OpenSSL (Apache-2.0) in it, by [mariadb-mac.yml](.github/workflows/mariadb-mac.yml). The source of each build is on the [`mariadb-mac` release](https://github.com/zaimzamzuri/own-devkit/releases/tag/mariadb-mac), next to it.
