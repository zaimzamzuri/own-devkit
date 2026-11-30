# Third-party notices

OWN DevKit is AGPL-3.0. It includes or builds on:

| Component | Use | Licence |
|---|---|---|
| [go-webview2](https://github.com/jchv/go-webview2) | the window (Microsoft Edge WebView2) | MIT, Copyright (c) 2020 John Chadwick, portions (c) 2017 Serge Zaitsev |
| [go-winloader](https://github.com/jchv/go-winloader) | used by go-webview2 | MIT |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | Windows calls | BSD-3-Clause |
| [Geist](https://github.com/vercel/geist-font) | the window's and the website's font | SIL Open Font License 1.1 (`internal/ui/web/fonts/OFL-Geist.txt`, `docs/fonts/OFL-Geist.txt`) |
| [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) | the window's and the website's monospaced font | SIL Open Font License 1.1 (`internal/ui/web/fonts/OFL-JetBrainsMono.txt`, `docs/fonts/OFL-JetBrainsMono.txt`) |

The tools OWN DevKit downloads for you (PHP, Node.js, Python, Go, Java, Bun, Deno, MariaDB, PostgreSQL, Composer, Mailpit, Caddy, and Mozilla's CA list from curl.se) aren't part of it: each comes from its makers under its own licence, shown in the app next to each tool.
