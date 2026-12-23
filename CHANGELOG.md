# Changelog

## v0.22.0 (2026-12-23)

**OWN DevKit for your Mac, and a light or a dark window.**

- **OWN DevKit runs on Macs** with Apple silicon (M1 or newer) and macOS 14 or newer: a window, an icon in the menu bar, and `own` in Terminal. In Terminal:

  ```sh
  curl -fsSL https://zaimzamzuri.my/own-devkit/mac | sh
  ```

  - It asks for no administrator's password and needs none of Apple's developer tools. Projects live in `~/Sites`, at `NAME.localhost`, and everything else in one folder, `~/.own-devkit`.
  - 21 tools for Apple silicon. PHP and MariaDB have no official builds for Macs, so this repository builds them from their makers' source, on GitHub's own Macs, with a signed statement of where each file was built. New versions arrive by themselves.
  - Projects open in the editors you have, and `.htaccess` files work through the Apache that comes with macOS.
  - It updates itself with one click, and `--portable=FOLDER` puts a whole kit on a drive or a USB stick (APFS or exFAT).
  - What's different from Windows: [On a Mac](https://github.com/zaimzamzuri/own-devkit#on-a-mac).
- **Automatic, light or dark.** The window follows your PC or Mac, or stays light or dark: the button at the top right, or Settings. Your choice is kept now; before, the window was dark again at every start. **If your Windows is light, OWN DevKit opens light from now on.**

**Better on Windows too**

Projects:

- **A shared WordPress works.** Opened on a phone, by a public link, on another port, or as the copy of a live site, its pages and links name the address you opened, with Yoast, Elementor or a page cache in it too. Before, WordPress sent the visitor to the address in its database; that stays as it is. Other PHP projects' links follow as well, and know when a visitor came over HTTPS.
- **A PHP page can always ask its own site for something.** On Windows, about one such page in four waited until it gave up, because it was sent back to the very PHP it was running in. WordPress does this for its scheduled jobs and its Site Health, and so does an app that calls its own API. Now whichever PHP is free takes the next page, and six pages run at once, not four.
- **A page that crashes PHP takes nothing else along.** On Windows, each visit to it ended one of the four PHPs that serve pages: after the first, other pages failed now and then, and after the fourth all of them, until the web server started again. Now another takes its place at once.
- **A project's folder can have any name.** `Café`, `shop (1)` and `商店` couldn't be run or opened from the window; they work now, and a name with no letter an address can have gets an address made for it. Two folders whose names make the same address (`My Shop` and `my-shop`) stopped the web server for every project: now one has the address, and the other says so.
- **A project that isn't running says so** at its address, and opens there by itself once you press Run. Before, that was the browser's error page.
- **"It's running" means that it answers.** Run waits for the project's own server. When that ended instead, you're told, with its log open beside it; before, it was said to run. A server that answers on another port than its project's is told, too.
- **Quitting in the middle of something leaves nothing broken.** A database that's being pulled or imported is finished first; before, it stayed half filled. An `npm install` or `composer install` that was cut short is done again at the next Run, and so is a database server's first start; before, what they had left passed for whole.
- **The first page after Run no longer shows an error.** Pages wait until PHP is there. A PHP that doesn't start is said so, and the other projects run.
- **Switch PHP and your running projects go on with it**, from the window or with `own use php 8.3`. Before, they kept the old version until the web server started again.
- **pnpm and Yarn projects** run on Node.js 25 and newer, which no longer brings Corepack, and with pnpm 11 and newer.
- **A new Laravel project knows its own address,** so the links in its emails are right, and its mail goes to Mailpit from the start.
- **What a page prints bit by bit shows as it comes** (a long job's progress), with Apache too.
- **With Apache on,** PHP gets the `Authorization` header (REST APIs, WordPress application passwords), and a WordPress without a `.htaccess` has its permalinks.
- **A plain website in `public/`** (only an `index.html` there) is a project too.
- **An address with no project** (`typo.localhost`) says so and lists your projects, instead of an empty page.
- **A public link only ever leads to its own project.** It ends when you stop the web server, and starts again with it. Before, it went on leading to the same port, whatever answered there next. Ending one project's link no longer ends another's whose name begins the same.
- **A public link is shown once it opens,** up to 20 seconds after you turn it on. Before, it was shown at once, and whoever opened it too early got "not found", for a minute or more.
- **A WordPress database sent to a server can't give the live site a wrong address.** The copy is checked before it goes, and a phone's or a link's address that a plugin kept is changed along with the project's own. Before, a PHP warning ahead of WordPress's answer, or an address set in `wp-config.php`, could lead it astray.

Ports and services:

- **When a port is taken, you're told by which program, and one press solves it.** Before, OWN DevKit only guessed ("another MySQL or MariaDB server, perhaps…"); now it says `mysqld.exe on this PC already uses port 3306: stop it, or give MariaDB another port`, with a button that takes a free port and goes on. A port that Windows keeps back for Hyper-V, WSL or Docker is named as that.
- **Give a database another port and your projects follow.** The ones that use it get the new port in their `.env`, `wp-config.php` or `config.php`, and you're told which.
- **Nothing stands in the way of the web server.** Its own parts (PHP, Apache) take ports that are free at each start. A project or a shared address whose port another program took meanwhile gets the next free one. Two kits run side by side.
- **A program that ends as it starts is told at once,** with its own last words. Before, OWN DevKit waited half a minute, or took another program's answer for its own.
- **The web server starts again three times as fast,** and always finds its port free.
- **Run and Stop never end another program.** After the computer was restarted, an old process number could belong to something else by then.
- **`own start`, `stop` and `restart`** take several names: `own start mariadb caddy`. One that runs already is fine, and when one can't start, the others still do. `own stop all` stops everything, projects too. `own port mariadb` says which port it has.

Versions and tools:

- **The window and `own` in a terminal share one set of settings.** Before, an open window didn't see what a terminal changed, and undid it the next time it saved something itself. Services start and stop one at a time across both, too.
- **Removing a version takes all of it.** Removing a PHP that was serving projects stopped halfway on Windows ("Access is denied"); now the web server lets go of it first and goes on with the version in use.
- **New MariaDB versions arrive between releases**, like the other tools' (since 22 December).
- **A version its makers have taken away is no dead end.** Many keep only their newest for download. OWN DevKit gets the newest signed tool list then, and adds the version that took its place (not if you've turned the daily look at GitHub off).
- **Two projects that need the same tool** wait for one download, not two in each other's way.
- **Ruby on Rails can be set up on every PC.** Where a `HOME` is set, as many developers have it and Git Bash always does, the compilers that Rails' parts need (MSYS2) stopped with "key … is unknown". With `MSYS_NO_PATHCONV` set, for Docker, those parts didn't compile: "ruby.h: No such file".
- **A tool counts as installed once it's whole.** One whose setup was cut short, by a power cut, say, is set up again. Before, it passed for ready.
- **`wp`** works in the kit's terminals once WP-CLI is in the kit.

Editors:

- **Projects open in the editors your PC has, too.** VS Code, VSCodium, Cursor, Windsurf, Antigravity IDE, Zed, Sublime Text, Notepad++ and the JetBrains ones are found by themselves; pick yours in My kit, Editors. They keep their own settings and extensions. (The advice to add such an editor "as your own build" never worked, and is gone.)
- **A second project in VS Code gets its own versions.** Opened while VS Code was open already, its terminal had the first project's PHP and Node.js.
- **Notepad++ opens a project as a folder,** not every file in it.

Portable kits:

- **A drive with a kit on it can be taken out without a thought.** Quitting stops everything that runs from it (databases end properly), and there's a button for that in the window. On a Mac, ejecting the drive is enough: OWN DevKit does the rest. Before, Quit left the databases and the web server running from the drive, so it couldn't be ejected.
- **A kit works in a folder called `own-devkit (1)`**, as a second download is, or `R&D`. npm, Composer and WP-CLI didn't start there. In one with `{braces}`, the web server didn't.
- **What npm, Composer, pip, Go and the others download stays in the kit,** not on the computer.
- **`npx` and `npm create` work on a stick formatted FAT32.** They stopped with "Lock compromised".
- **Its terminals know `own`**, and the `own` in its `bin` folder works on that kit, not on an installed one.

The window:

- **A backup that failed shows in the menu,** with a red dot beside Backups, and where the pointer rests on the tray icon. Before, only the Backups page said so.
- **A message about a problem stays until you've read it.** It was gone after four seconds, whatever its length. In a light window on Windows 11, those messages were dark on dark, too.
- **An update leaves nothing behind.** Its download is deleted once it's in, and so are those of earlier updates. It goes in while an `own` still runs in a terminal, too, also the second time.

**Tested**

- On a Mac mini (M1) with macOS 27: every kind of project it knows, run, stopped and run again (WordPress with WooCommerce, Laravel, Symfony, Venturi, Django, Flask, FastAPI, Express, Fastify, Next.js, Nuxt, Astro, SvelteKit, Vite, Go and plain sites); Xdebug stopping at a breakpoint; backups and restores; sharing on the network and by public link; `.htaccess` through Apache; publishing a PHP project and a WordPress to a Project OWN (Open Web Node) server, with the database sent and brought back; a copy of that server's backups, and the WordPress opened from it; the installer, an update, and portable kits on drives formatted APFS, exFAT and FAT32, one moved to another folder and one on a full drive.
- There, in the middle of a database's import, an `npm install`, a database server's first start, a backup and a change of the backups' password: OWN DevKit quit, ended by force, or its drive ejected. What was cut short goes on or is done again.
- On GitHub's Macs with macOS 15 and 26: a kit with PHP, MariaDB, PostgreSQL, Node.js and Python, on drives formatted exFAT and FAT32.
- On Windows 11: the same kinds of projects, and Sinatra and Ruby on Rails; every version of PostgreSQL, MySQL and MariaDB started for the first time, also with that start cut short; a WordPress and a plain PHP project at their own and at shared addresses, with and without Apache; pages that ask their own site, one that crashes PHP, and every PHP version (8.1 to 8.6) replacing a worker that ended; npm, pnpm and Yarn projects on Node.js 24 and 26; ports taken by other programs and kept back by Windows; kits and projects in folders with difficult names; kits of v0.21.1 and v0.21.3 that get this version while they run.
- On GitHub's Windows: the window itself, light and dark; and a kit on a drive, quit and taken out (a virtual disk stood in for a USB stick).

## v0.21.3 (2026-12-23)

**Backups go on after one was cut short. Update if you use backups.**

- **A backup cut short at the wrong moment stopped all the later ones.** Once a day OWN DevKit tidies old backups, and keeps them locked for those seconds. If the PC was switched off just then, or the drive with the backups pulled out, the lock stayed, and from then on every backup failed with "repository is already locked", and so did the list and getting files back. Now a lock that nobody holds any more is taken away, and one that's in use is waited for. **If this happened to yours, they go on by themselves after the update**; nothing in them was lost.
- **The list of backups is there while old ones are tidied.** Before, it could show the same message for a moment.

Tested on Windows 11: restic ended in the middle of its work, as when a PC is switched off; then the list, a backup, and files brought back, with v0.21.2 (none of them worked) and with this version (all did).

## v0.21.2 (2026-12-23)

**PostgreSQL starts, and OWN DevKit goes on. Update if a project of yours uses PostgreSQL.**

- **Starting PostgreSQL never came to an end.** The server ran, but the window stayed at "Starting PostgreSQL": a project that uses it never got to run, services set to start with OWN DevKit after it (the web server, say) didn't, and `own start postgresql` didn't come back. Now PostgreSQL 18 and 19 are up in a few seconds, and everything after them goes on. Databases you already have stay as they are.

Tested on Windows 11: each version of PostgreSQL, MySQL and MariaDB started for the first time, used, started again and stopped, Garnet and Mailpit too; and a Laravel project on PostgreSQL run from nothing.

## v0.21.1 (2026-12-23)

**Hidden files stay hidden, and WordPress keeps its letters when you publish it. Update if you share projects by a public link, or publish WordPress sites.**

- **Hidden files are never served.** `.env`, `.git` and other names that begin with a dot answer "not found" in every project, on this PC, on your network and through a public link. Before, a project without a `public` folder could show them. **If you've shared such a project by a public link, change the passwords in its `.env`.** (`.well-known` is still served, and a dev server such as Vite still answers for its own files.)
- **PHP's source is never shown.** A `.php` file that no PHP runs (in a kit without PHP, or in a folder of plain files) used to be sent as text, passwords in it too. Now the page says it needs PHP. `.phtml` files, which the kit's PHP doesn't run, aren't shown either.
- Both hold with Apache on too, and for every way Windows lets a name be written: `ENV~1` is the same file as `.env`.
- **Letters outside English, curly quotes and emoji arrive right with a WordPress site's database.** Sent to a Project OWN (Open Web Node) server, `Größe` turned into `GrÃ¶ÃŸe` there. If a site you published shows such letters, send its database again (it replaces the one on the server).
- **Publishing to a repository at an `ssh://` address** (`ssh://git@server:2222/shop.git`) works. Its user name was left out, so the server refused it.
- **When Git can't push or clone, you see its real reason,** not only its last line.
- **Adding a tool no longer stops at "Access is denied".** A virus scanner looks at new files for a moment, and Windows doesn't let them be moved meanwhile; OWN DevKit waits for it now.
- The tool list inside has the versions of 22 December. As always, a newer signed list arrives every day.

Tested on Windows 11: 44 ways to ask for a hidden file or for PHP's source, in a PHP project and in a plain folder, with and without Apache; and a WordPress database sent to a Project OWN server and brought back, compared table by table.

## v0.21.0 (2026-12-05)

**A Venturi shop in one click.**

- **New template: Venturi** (sales funnels and checkout, in plain PHP). OWN DevKit gets the newest release from Venturi's GitHub releases, checks it against the SHA-256 list published with it, and installs it with Venturi's own installer: the kit's MariaDB, the project's address, a store named after the project, and an owner account with a password made for it.
- **Sign in straight away.** The project's notes say how: `/studio/login`, `owner@example.com` and the password. The note is kept in the project's `storage/` folder, which Venturi never serves. Change both under Account in Studio.
- **Its worker runs beside it** (emails, ad events, webhooks) whenever the project runs.
- **A Venturi folder you drop in** is read as a Venturi project too: served from `public/`, with PHP 8.3 or newer and its database from its `config.php`.
- **An earlier shop's data is never touched.** If a project of the same name left its database behind with tables in it, the new shop takes the next free name (`vt_shop_2`).
- Tested on this PC with a portable kit:
  - A new shop made from the template (Venturi 0.8.0): signed in to Studio with the password from its notes, with its worker running.
  - In a browser: a product with a picture, cash on delivery, a published order form and an order placed, with the worker's emails caught by Mailpit.
  - Venturi's own checks (949, with a database) pass on Windows with the kit's PHP 8.4 and MariaDB 11.8.
- Building this template found a Venturi bug on Windows (links began with a backslash), fixed in Venturi 0.7.1.

## v0.20.1 (2026-12-03)

**HTTPS from PHP works again, and plain words when a port is taken.**

- **Fixed: a PHP put in after curl.se published a new list of trusted certificates couldn't make HTTPS requests** ("unable to get local issuer certificate"); the latest new list came out on 3 December 2026. The tool list pinned `https://curl.se/ca/cacert.pem` by its SHA-256, but that address gets each new list, so the download stopped matching and PHP was put in without one, with no word about it. Now:
  - the tool list pins the dated copy (`cacert-2026-12-03.pem`), which never changes, and the daily tool list takes each new one;
  - a PHP whose list can't be fetched says so instead of going on without it;
  - a PHP put in without one gets it the next time the web server starts.
  - Tested on this release: a fresh PHP 8.4, and a PHP 8.3 put in that morning without the list, which got it when the web server started. HTTPS from PHP works in both.
- When something else on the PC already listens on a service's port, OWN DevKit says so in general terms ("another MySQL or MariaDB server, perhaps one that came with another program") and how to fix it, instead of naming other programs. A new test holds a port itself and checks the message word for word.
- The README's "A minute with it" was run again with this version, on a new portable copy: `own add` says how to put a tool on PATH (`own path php on`), and nothing goes there until you ask. The `own-stack.json` example is the one `own stack save` wrote there.
- The README's privacy note now says what the daily update check is: one request to GitHub for a newer OWN DevKit and tool list, with no ID, which Settings, Updates turns off.
- New screenshots of a running project, Pulse (with a caught email and a PHP warning) and Ctrl+K, in light and dark; the README and the website show the one that matches your theme.

## v0.20.0 (2026-12-02)

**Open a server's backup here.**

- **Open** on a copy of a Project OWN server's backups (Backups, Copies of your servers' backups), then pick the server's recovery kit: the .json file from its Backups page. Pick a site or app, one of its backups, and browse it folder by folder, its databases listed with its files.
- **Bring back all of it, or what you pick.** Its files come back as a new project in your projects folder (`shop.example.com`, or `-2` beside it), so it opens in your editor and runs here. Its databases are loaded into MariaDB (or PostgreSQL) here, with their users and passwords as on the server, so the site's own settings (`wp-config.php`, `.env`) work unchanged; their dumps are kept too. Untick **Load its databases here** to only get the dumps.
- Nothing is replaced, and nothing is written into the copy (restic reads it without locks). The recovery kit is held only while OWN DevKit runs, never saved next to the copy it opens; **Forget the recovery kit** lets go of it sooner.
- On Windows, links from the Linux server (such as a Git deploy's `current`) need Developer Mode to be made; the rest comes back, and it says so.
- Tested with a store laid out as a server's backup (a wrong kit refused, a wrong key told apart, folders and the database listed, all of it and one folder brought back, nothing outside it taken, no locks left in the copy), and with a real Project OWN server's copy, its site and database brought back and loaded.
- The website's release list had v0.19.0 out of place; fixed.

## v0.19.0 (2026-12-02)

**Copies of your servers' backups, here.**

- **Keep a copy of a Project OWN server's backups on this PC**, a drive or a NAS share. On the Backups page, **Copies of your servers' backups**: pick a connected server and a folder. Every 6 hours (12, or once a day) while OWN DevKit runs, in the tray too, it asks the server for its backup stores and fetches only what's new, carrying on where a broken download stopped. Every file is checked: each is named after the SHA-256 of its contents. A file the server's keep rule removed stays here 30 more days.
- **Why here:** your PC asks and the server answers, so it works behind a home router with nothing to open, and the server holds no key to this copy, so a break-in there can't delete it. The files stay encrypted as on the server: its recovery kit opens them, and a site comes back from them on a new server (put its folder in `/var/backups/own` there). A README in the folder says how.
- Needs Project OWN v0.29.0 or newer, connected with a token of an owner or admin (read-only is enough).
- Tested against a stand-in panel (a broken download carried on, a spoiled file fetched again, a file the server removed kept and then let go, a wrong token refused) and a real Project OWN server.

## v0.18.0 (2026-12-02)

**Publish to a staging copy.**

- **Try it on a staging copy first.** On the Publish tab of a project linked to a site, **Or try it on a staging copy first** has the server copy the site (its files and its databases) to another domain (`staging.` and the site's, by default), and links the project to the copy (for a private repository it shows the copy's own deploy key to add first: sites keep their own keys). Publish then deploys there, from whatever branch the project is on: a staging copy deploys the branch you publish (it says so), while a live site still refuses a branch it doesn't deploy.
- **Push to the live site.** On a project linked to a staging copy, **Push to** the live site sends the copy's files, databases or both; the server keeps a safety snapshot of the live site first, and puts it back if the push fails. When the copy deploys another branch than the live site, it says to merge it, as the live site's next deploy would go back to its own. The site list marks staging copies. Needs Project OWN v0.25.0 or newer.
- **A new branch is pushed for you.** Publish on a branch that isn't on the remote yet pushes it, with its upstream set, instead of skipping the push; the Publish tab says it's a new branch.

## v0.17.1 (2026-12-01)

**Downloads that get there on slow, lossy routes.**

- **A download that breaks off carries on where it stopped.** Some download servers have no copy near you (wordpress.org's, from much of Asia, comes over a long route that drops packets, at tens of KB/s), and on such a route a big download often breaks. OWN DevKit now tries again, asking the server for the rest only (where it allows it, as wordpress.org does), instead of starting over or giving up. It gives up after three tries that bring nothing new, or twenty in all, and the finished file is still checked against its SHA-256.
- **A download that goes silent is noticed** after a minute and tried again, instead of waiting for ever. A slow one that keeps moving is left to finish, however long it takes.

## v0.17.0 (2026-12-01)

**Publish with PostgreSQL.**

- **A PostgreSQL project gets a PostgreSQL database on the server.** Making a project's site from the Publish tab gives it a database on the same engine it uses here: PostgreSQL for a Rails, Laravel or other app on the kit's PostgreSQL (Project OWN v0.24.0 or newer makes them), MariaDB as before. A Rails, Django or Node.js app gets `DATABASE_URL` as `postgresql://...@127.0.0.1:5432/...`; a Laravel app's `.env` gets `DB_CONNECTION=pgsql` and port 5432. An older server says to update rather than make the site without its database. The plan names the engine.
- **Pull and push a PostgreSQL database.** Database sync works for PostgreSQL projects: Pull brings the site's database here (this project's saved first), Push sends this one there (the server keeps its own first). The dump goes as plain SQL without owners, grants or statistics, so it loads into the server's older PostgreSQL and belongs to the site's own database user there. A project and a site on different engines are told so, not synced.

## v0.16.0 (2026-12-01)

**Backups off this PC.**

- **S3-compatible storage.** Backups, **Where they go**, now has three choices: a folder (as before), **S3-compatible storage** or **an SFTP server**. For S3 (AWS S3, Backblaze B2, Cloudflare R2, Wasabi, MinIO and others), give the endpoint, the bucket, a folder in it, the region if the storage needs one, and an access key. The first backup makes the bucket if it isn't there.
- **An SFTP server.** Give the user, the server, the port and a folder (in that user's home folder, or a full path). OWN DevKit signs in with an SSH key of its own, made in the kit, and shows its public half with **Copy**, to add to that user's `authorized_keys` on the server, so no password is kept. The server's own key is pinned the first time it connects, and shown; a server that answers with another key gets nothing, with **Forget it** for a server you know was set up again. A Project OWN (Open Web Node) site's SFTP takes the key too (**Sign in with an SSH key instead**, then **Add key**): give a folder beside `public`, such as `backups`, so the backups are never on the web. It uses Windows' own OpenSSH, or the one that comes with Git in My kit.
- **Test it** reaches where the backups go and opens them there, or makes them the first time, and says plainly what's wrong when it can't: a key the storage refused, the kit's key missing on the server, or a server whose key changed.
- **Secrets stay in the kit.** The access key's secret is kept in the kit's `data\backup`, like the backups' password: never in `settings.json`, never shown again, and never on a command line, where other programs could read it (restic gets it in its environment). The kit's SSH key, the pinned server key and the ssh settings OWN DevKit uses are kept there too, so your own ssh config isn't used or changed.
- **Everything else works the same wherever they go:** the schedule, how long they're kept, browsing and restoring, the password or none. How much room the backups take is asked of restic for remote ones. Folder backups set up before keep working as they are.
- Scheduled backups to a server that's out of reach try again after a while (at most every 15 minutes), not every minute.
- The README and the website's privacy list name the new places backups can go.

## v0.15.0 (2026-12-01)

**New tool versions without waiting for OWN DevKit.**

- **A signed tool list, every day.** A workflow on GitHub makes the tool list again each day (every build from its makers' own downloads, pinned to its SHA-256), signs it with a key only the workflow holds, and publishes it when a tool has a new version. With its daily look at GitHub, OWN DevKit fetches it and takes newer versions of its tools from it, so a PHP, Node.js or Python security release reaches you the day it's out, not with the next OWN DevKit.
- **Taken only when it checks out.** The list's signature is checked with the public key built into OWN DevKit, and a list that isn't newer than the one in use is refused, so an old list can't be played back to hold you on old versions. Only versions of tools this OWN DevKit already knows are taken, in kinds of download it can unpack; how each tool is set up stays as this OWN DevKit knows it. Every download is still checked against its SHA-256 before it's unpacked, as always.
- The list in use is kept in the kit, checked again each time it opens, and shared by the window and `own`. Settings, **Updates** shows its date and **Check for new tool versions**; `own catalog` shows it and `own catalog update` fetches the newest. Turning the daily check off turns this off too.
- The README says how to check the list's signature by hand.
- `catalog-gen` reuses the SHA-256 of any download it has pinned before (`-prev`), so a daily run downloads only what's new; with `-tolerant`, a tool whose download site is down keeps its last versions instead of holding back every other tool. Lists are dated to the second.
- The code signing section of the README and the website also points to the signed tool list.

## v0.14.0 (2026-12-01)

**From here to a live site, database included.**

- **Publish makes the site on your server.** A project's **Publish** tab, **Or make its site on your server**: give it a domain, see what it makes, and **Make it**. On your Project OWN (Open Web Node) server, OWN DevKit makes the site the project needs:
  - **the kind and version** it runs on: PHP (the nearest version the server has), or a Ruby, Node.js, Python or Go app, or static files;
  - **its own MariaDB database**, when the project uses one;
  - **its repository**, connected with the build its framework needs (Laravel, WordPress, Symfony, Rails, Sinatra and Rack, Next.js, Nuxt, SvelteKit, Express, Django, Flask, FastAPI, Go, Vite and Astro builds);
  - **the files a deploy keeps, written for the server**: a Laravel app's `.env` (this one's settings, made for production: the server's database, its address, a new app key, the kit's local mail and cache taken out), WordPress's `wp-config.php` (the server's database and new secret keys), or an app's `DATABASE_URL`.

  Then it publishes. A public GitHub repository is fetched as it is; for a private one, OWN DevKit shows the key the server reads it with, and opens GitHub's page for adding it. Needs a token with your own access ("Same access as me"), and Project OWN v0.23.0 or newer on the server.
- **The database, both ways.** Once a project publishes to a site with a database, its Publish tab has **Pull from the server** and **Push to the server** (MariaDB and MySQL projects):
  - **Pull** saves this project's database first (the last three, in the kit's `data\db-sync`), then brings the live one here.
  - **Push** sends this one there; the server keeps its database as it was first, and puts it back if the dump doesn't load.
  - **WordPress keeps its address right**: the site's address is stored inside its database, so it's changed on the way, everywhere, PHP's serialized settings included, with WP-CLI (added to the kit the first time, from its GitHub releases, pinned to its SHA-256). A push leaves this database as it is.
- **WP-CLI** is in the catalogue, for this and for your own use.

## v0.13.1 (2026-12-01)

- **The Rails template keeps Rails' own production settings** (its SQLite databases in `storage`), so a new app is ready to publish; v0.12.0 left them commented out. Rails' Kamal setup step still reports an error on Windows with Ruby 4.0 (net-ssh wants `fiddle`): `rails new` carries on past it and the app runs.
- Installed with winget too, OWN DevKit leaves its updates to the package manager, and says the command (`winget upgrade zaimzamzuri.OWNDevKit`).

## v0.13.0 (2026-12-01)

**Laravel's workers, and Scoop.**

- **A Laravel project runs its queue and its scheduler**, as Laravel's own dev script does, beside the site and Vite: `php artisan queue:listen --tries=1` (it picks up code changes as you make them) unless the queue is `sync`, and `php artisan schedule:work` when the app schedules something (`Schedule::` in `routes/console.php`, `->withSchedule(` in `bootstrap/app.php`, or a Console Kernel with tasks in it). Their output is in Pulse, and they stop with the project.
- **Install with Scoop**: `scoop bucket add own https://github.com/zaimzamzuri/scoop-bucket`, then `scoop install own/own-devkit`. Scoop keeps the programs; your tools, databases and settings stay in `%LOCALAPPDATA%\OWN DevKit`, so `scoop update own-devkit` changes nothing else. Installed this way, OWN DevKit still says when a new release is out, and leaves the update to Scoop.

## v0.12.1 (2026-12-01)

- **Two projects run at once start one web server.** Running several projects together (or one while a database browser opened) could start the web server twice: the second copy failed on the port, but its process ID was the one kept, so OWN DevKit took its own web server for another program's ("port taken") and left extra PHP workers behind. Services now start and stop one at a time, and a project's run uses the one that's already up.
- Fresh screenshots of the Projects page and a new picture for when the website is shared, from the demo kit on v0.12.0.

## v0.12.0 (2026-12-01)

**Rails, out of the box.**

- **Ruby's gems compile, with nothing to set up.** Gems with C code in them (Rails' puma, bootsnap, debug and many more) are compiled when they're installed, and on Windows that takes MSYS2's compilers. OWN DevKit now keeps **MSYS2** in the kit and sets it up as RubyInstaller's `ridk install` does: MSYS2's own base system from its GitHub releases (pinned to its SHA-256, unpacked by OWN DevKit itself), a system update, then the UCRT64 GCC toolchain, make and the usual build tools, every package checked against MSYS2's signatures by pacman. Ruby finds it through `MSYS2_PATH`, in projects, terminals and editors opened from OWN DevKit; it's never put on PATH, so its programs don't shadow Windows' or the kit's. It takes about 900 MB, once.
- **It comes when it's needed.** A Rails app, or a Ruby project whose `Gemfile.lock` lists a gem that compiles (or that has no `Gemfile.lock` yet), gets MSYS2 when you press **Run**, before `bundle install`. A small Sinatra app on WEBrick doesn't. MSYS2 is in My kit too.
- **A Rails template.** New project, **Rails**: Ruby, MSYS2 and Git if the kit lacks them, `gem install rails`, then `rails new`, Rails' own way (SQLite, Git with its `.gitignore`, so `config/master.key` stays out of the repository), and it runs at `NAME.localhost`. Gems that bring their own MSYS2 packages (`image_processing` brings libvips) get them through the kit's MSYS2 too.
- OWN DevKit unpacks `.tar.xz` downloads itself, and refuses any file in one that would land outside its folder.

## v0.11.0 (2026-12-01)

**Step debugging, WordPress, and your data in.**

- **Xdebug, with one switch.** A PHP version's details in My kit: **Step debugging (Xdebug)**, or Ctrl+K, **Turn Xdebug on for PHP 8.4**. OWN DevKit adds xdebug.org's own build for that PHP (PHP 8.5 to 8.1; Xdebug has none for 8.6 yet), pinned to its SHA-256 like everything else, and sets it up for step debugging: every request tries your editor on 127.0.0.1:9003, and gives up within 20 ms when nothing listens, so pages stay quick while you aren't debugging. The web server restarts by itself to pick it up. Off turns it off in php.ini again.
- **VS Code, ready to debug.** A PHP project's Run tab, **Step debugging**: the same switch, and **Set VS Code up**, which writes the project's `.vscode/launch.json` ("Listen for Xdebug" on 9003; one that's there already is left as it is) and adds the PHP Debug extension to the kit's VS Code or VSCodium. Then F5, a breakpoint, and reload the page.
- **Import a .sql file.** A project's Run tab: **Import .sql…** loads a dump (from phpMyAdmin, mysqldump, pg_dump, or a backup's `.sql`) into the project's own database on MariaDB, MySQL or PostgreSQL, starting the server and making the database first if need be.
- **A WordPress template.** New project, **WordPress**: the latest WordPress from wordpress.org, checked against the SHA-1 wordpress.org publishes for it, with its database made on the kit's MariaDB (or MySQL) and `wp-config.php` written with fresh keys and salts. Open `NAME.localhost` and WordPress's five-minute install is next.
- Adminer no longer leaves PHP session warnings in Pulse.
- **Ready for code signing.** The release workflow can sign both programs with SignPath Foundation's free code signing for open-source projects, once OWN DevKit is accepted and it's set up; until then, releases are built as before. The README and the website have the code signing policy, and say plainly what OWN DevKit connects to (GitHub for updates, the tools' makers for downloads, and only when you ask: Cloudflare, your Project OWN servers, wordpress.org, your editor's marketplace): no account, no analytics, no telemetry.
- A new picture for when the website is shared.

## v0.10.0 (2026-12-01)

**.htaccess, when you need it.**

- **Apache for PHP projects.** Settings, Projects: **Serve PHP projects with Apache, so their .htaccess rules work**. Caddy stays in front: `NAME.localhost`, HTTPS, sharing and Pulse are as before, and Caddy hands each PHP project to Apache, which serves it on a port of its own on 127.0.0.1 with its `.htaccess` read (WordPress permalinks, rewrite rules, older PHP apps), through the kit's PHP workers, each project on the PHP version it uses. PHP is told when a visit came over HTTPS. Apache is Apache Lounge's Windows build (the one the Apache project points Windows people to), added the first time, pinned to its published SHA-256; like PHP, it needs Microsoft's Visual C++ runtime, and OWN DevKit says so if the PC lacks it. `php_value` lines in `.htaccess` are for mod_php, which Windows' PHP doesn't have: put those settings in php.ini.
- A project's Run tab says which server serves its PHP.

## v0.9.0 (2026-12-01)

**Ruby, and MySQL.**

- **Ruby** 4.0 and 3.4, RubyInstaller's builds (the Windows Ruby the Ruby community uses), with gem and Bundler, side by side like every other language, and on PATH if you want. They come as .7z archives, so the kit fetches 7-Zip's own small extractor (`7zr`) the first time, pinned like everything else.
- **Ruby projects** run from their own files: a **Rails** app (`bundle install`, `bin/rails db:prepare`, then `bin/rails server` behind `NAME.localhost`), pointed at the kit's MariaDB, MySQL or PostgreSQL through `DATABASE_URL` when its `config/database.yml` uses one, its database made for it; a **Sinatra** or any **Rack** app (`bundle exec rackup`); the Ruby version from `.ruby-version` or the Gemfile. Gems that need compiling want RubyInstaller's MSYS2 toolchain: if `bundle install` stops at one, `ridk install` in the project's terminal gets it.
- **MySQL** 9.7 and 8.4, Oracle's own Windows builds, as a service like MariaDB: root with no password, on 127.0.0.1 only, each version line with its own data folder. It's on 3306 like MariaDB, so give one of them another port to run both (the window says so when the port's taken). With MySQL and no MariaDB, projects that want MariaDB use MySQL. Adminer and phpMyAdmin open it too (phpMyAdmin lists MariaDB and MySQL as its two servers), and backups save its databases.
- The database browsers always sign in to the kit's databases as they are now, a database added since the web server started included.

## v0.8.0 (2026-12-01)

**HTTPS, and your databases in the browser.**

- **HTTPS for projects.** Settings, **HTTPS**: every project also answers at `https://NAME.localhost` (on 443, or a port of your choice, such as 8443 when something else has 443), with a certificate from a certificate authority of the kit's own, made in the kit. **Trust it on this PC** once (it's for your Windows user only, and Windows asks you to confirm), and Edge and Chrome show the padlock; Node.js projects started from OWN DevKit trust it too. Secure cookies, sign-in callbacks and service workers work as they do online, and the projects' links use HTTPS. A portable kit on another PC asks again; **Stop trusting it** takes it back out.
- **Adminer and phpMyAdmin.** Add either (or both) in My kit, and they open at `adminer.localhost` and `phpmyadmin.localhost`, already signed in to the kit's databases: Adminer for MariaDB and PostgreSQL, phpMyAdmin for MariaDB. A project's database opens from its **Run** tab, or with Ctrl+K, and the database server and web server start if they weren't running. They answer this PC only, and refuse requests other websites send that would change something; phpMyAdmin's setup pages and internals are never served, and it checks for updates or sends reports nowhere. phpMyAdmin 5.2 runs on PHP 8.3 at the newest, so the kit adds PHP 8.3 beside your others if you don't have it, and uses it for phpMyAdmin alone.
- **Garnet**, Microsoft's Redis-compatible cache store, as a service on 127.0.0.1:6379: Redis clients, and Laravel's cache, queues and sessions (Lua scripts included), talk to it as to Redis, and new Laravel projects are pointed at it. It runs on Microsoft's **.NET runtime**, which the kit adds with it and keeps in the kit: nothing is installed on the PC.
- **SQLite**'s command line, `sqlite3`, from sqlite.org.
- A tool's needs are added with it even when the tool was there already (adding Garnet again brings the .NET runtime).
- The catalogue gains these five without moving any other tool's version: `catalog-gen -only` fetches just the tools it's given.

## v0.7.0 (2026-12-01)

**In the tray, and with Windows.**

- **A tray icon.** Close the window and OWN DevKit stays in the tray: backups keep their schedule and what you run keeps running, while the window's browser engine is let go, so OWN DevKit takes about 20 MB there. Click the icon, or start OWN DevKit again, to open the window. Its menu backs up, stops everything (projects, their shares and the services), starts OWN DevKit with Windows, or quits. The first time, a note says it's still there. Settings, **Tray and startup**, turns it off: closing the window then quits, as before.
- **Start with Windows.** OWN DevKit starts in the tray when you sign in, with the services you set to start with it, and with no admin rights (it's your own sign-in entry). A portable kit on another drive letter points Windows at itself again the next time it's opened. One OWN DevKit starts with Windows: turning it on for a kit replaces another kit's.
- Starting OWN DevKit while it runs opens its window, from the tray too.
- The Projects page leads with your projects: cards no longer say "not in Git", and cloning from a repository is the second way in.
- The README and the website say what OWN DevKit is: a portable local web development environment for Windows, free, and you own it.

## v0.6.0 (2026-12-01)

**Backups your way.**

- **How often, and for how long.** Back up automatically every 15 or 30 minutes, every 1, 2, 3, 6 or 12 hours, or once a day, while OWN DevKit is open (or only when you press **Back up now**). Keep every backup for as many hours as you like, then one a day, one a week, one a month and one a year for as long as you say, or keep every backup forever. A change takes effect with the next backup.
- **Restore only what you need.** **Restore** now opens the backup: browse its folders, or see just **what changed** in it since the backup before (new, changed, gone), and pick files and folders, or nothing for the whole project. Bring them back into a new folder beside the project, or **put them back** where they were: the project is backed up first, so what's replaced stays in History, and files made since stay. A project's database can be picked too, and comes back as a `.sql` file.
- **A password, or not.** The backups can do without a password: then anyone who has their drive can open them, and there's no password to lose. Switch either way whenever you like; restic changes the key that opens them, so the backups already made stay, and nothing is copied again.
- **Each backup is complete, yet only changes take space**, and the window now says so: History shows how much room all the backups take on the drive next to what full copies would (the demo kit: 144 KB, where full copies would take 912 KB), and each backup what it stored (`+16 KB stored`). The projects a backup found unchanged can be restored from it too.
- Tidying old backups no longer stalls on a lock left by a restic that was stopped halfway: such locks are cleared first, and one in use is waited for.
- Windows close with Esc. In the dark theme with Mica, faint text reads better over a bright desktop.
- The README and the website lead with what OWN DevKit is for: your own stack, your way, anywhere. They also say that OWN DevKit isn't Project OWN Desktop, which runs the Project OWN server in WSL.

## v0.5.1 (2026-12-01)

- **Each backup says what changed.** Backups works like Time Machine for your projects: every backup is every project as it was at that moment, and History now says, for each one, which projects had changed since the one before ("2 of 5 projects changed: landing, storefront", or "No changes"). Open one for the projects that changed, each with Restore; a project's own History tab shows how many of its files were new or changed each time.
- Backups are told apart exactly: every snapshot of one backup carries the backup's start time, so two backups minutes apart no longer show as one.
- Screenshots of Backups and Publish on the website and in the README.

## v0.5.0 (2026-12-01)

**Backups, and Publish to your server.**

- **Backups**: every project and every database, every hour while OWN DevKit is open, or when you press **Back up now**. Pick where they go (another drive, a USB stick, a shared folder); they're kept in a folder called `OWN DevKit backups` there. Only what changed is stored, deduplicated and encrypted by [restic](https://restic.net), so months of history stay small: a backup where nothing changed costs a few kilobytes and seconds. Each project is its own history, with its database (a MariaDB or PostgreSQL dump) saved beside it; the kit's settings, Git identity and all databases are kept too. node_modules, vendor, .venv and build caches are left out, since a project gets them back by itself. Kept: hourly for a day, daily for two weeks, weekly for two months, monthly for a year.
- **Restore** brings a project back as it was, **beside** the one you have (`shop-restored-2026-12-01-0900`), never over it; its database comes back as a `.sql` file to import when you want it. Every project's sheet has a **History** tab with its backups.
- The backups' password is made for you and kept in the kit; **The password** shows it, to write down somewhere else, because it's the only way to open them if the kit is lost. restic is fetched with the first backup, pinned to its SHA-256.
- **Publish**: connect a [Project OWN (Open Web Node)](https://github.com/zaimzamzuri/project-own) server with an API token that may deploy (made in the panel: Settings, API tokens), link a project to its site, and **Publish** pushes the commits you haven't pushed, has the server deploy them, and follows the deploy to its end, with the site's recent deploys in the project's **Publish** tab. It stops, and says why, when there are changes not committed, the server deploys another branch, or the remote has commits you don't. A panel with its own certificate is trusted once you've seen its fingerprint, and only that certificate is accepted from it after that.
- **Ctrl+K**: Back up now, Publish a project, a project's History.
- The window reads well whatever is behind it: with Mica, the desktop now shows only as a faint tint, so a bright wallpaper (or Windows' flat fill when transparency effects are off) no longer turns the window grey behind white text. The light theme's buttons are a little deeper, for contrast.

## v0.4.0 (2026-12-01)

**Projects first.** OWN DevKit is no longer a list of tools to start and stop: it's your projects, and the tools follow.

- **Every folder in the projects folder is a project**, read from its own files: Laravel, Symfony, WordPress or plain PHP; Next.js, Nuxt, Astro, SvelteKit, Vite (React, Vue, Svelte…), Express or Fastify; Django, Flask or FastAPI; a Go module; or a static site. Each card shows what it is, the versions it runs on, whether it's running, and its Git branch and changes.
- **Run** gets a project going: the PHP, Node.js, Python or Go version it asks for (`composer.json`, `engines`, `requires-python`, `go.mod`), installed if missing and kept for that project; its database server started and its database made; its setup steps (composer install, npm/pnpm/yarn/bun install, a Python `.venv`, a Laravel `.env` pointing at OWN DevKit's MariaDB or PostgreSQL and Mailpit, key generation, migrations); then its dev servers in the background, each on a port of its own, with `NAME.localhost` forwarding to them. PHP projects each get the PHP version they use, side by side.
- **Clone and run**: paste a Git address, and it's cloned (with the kit's Git), set up and running. **New project** starts from Laravel, Next.js, Django or Go, the way each framework's own docs do it.
- **Pulse**: what your projects do, live: each visit with its status and time, emails Mailpit caught, PHP warnings and errors with their file and line, and your dev servers' output.
- **Share a project**: on your networks (a phone on the same Wi-Fi, with a QR code to scan; your Tailscale devices too), or with anyone through a public link: a Cloudflare quick tunnel, no account and no router settings, gone when you turn it off. cloudflared is fetched the first time, pinned to its SHA-256.
- **Ctrl+K** runs anything: run or stop a project, open it in the browser, your editor or a terminal, share it, switch a version, start a service, add a tool.
- **A new window**: dark first (light too), with Windows 11's Mica behind it and a title bar that follows the theme. **My kit** holds your editors, tools, stacks and your Git name and email.
- Projects with no packages to install no longer look set up halfway.

## v0.3.0 (2026-12-01)

Your editor in the kit, a kit that works from any USB stick, and OWN DevKit keeping itself up to date.

- **Editors and IDEs, kept portable.** A new kind under Add tools: **VS Code**, **VSCodium**, **Sublime Text**, **Notepad++**, **Neovim**, and JetBrains' **PhpStorm**, **WebStorm**, **PyCharm**, **IntelliJ IDEA** and **GoLand**, each an official build pinned to its SHA-256. Whatever an editor saves (extensions, settings, keyboard shortcuts, plugins) stays in OWN DevKit's folder: VS Code, VSCodium and Sublime Text run in their portable mode, and their settings move along when you change version and are kept if you remove the last one; JetBrains IDEs are pointed at the kit by a path from their own folder, so a changed drive letter doesn't matter; Neovim finds its config in the kit. Any other editor (Cursor, Zed) can come in as your own build.
- **Projects open in your editor**, with your tools on its PATH, so its own terminal has them too. Pick which one in Settings, or from a terminal: `own code .`.
- **Git**, from Git for Windows. In a portable kit, your Git name, email and settings live in the kit (`data\git\gitconfig`), not on the PC, so commits are yours on any PC, and the PC's own Git settings are left alone.
- **`own run`** runs one command with the kit's tools and settings: `own run php artisan migrate`, `own run git push`.
- **USB sticks formatted exFAT or FAT32** (most of them) work. Switching versions used folder junctions, which those drives can't hold, so installing a tool failed there; on such a drive OWN DevKit now points PATH at each version itself.
- **OWN DevKit updates itself.** Once a day it asks GitHub which release is the latest (Settings can turn that off, and nothing else is sent); when there's a newer one, a banner offers **Update and restart**. The release's zip is checked against its SHA-256 list, the program files are swapped (the old ones are kept aside until the next start), and the new version opens. Your tools, projects, services and settings stay as they are. Development builds never update.
- The catalogue moves to the newest versions: PHP 8.6.0, 8.5.13 and 8.4.28; Node.js 26.13, 24.22 and 22.23; Python 3.15.2; Go 1.27.4; MariaDB 12.3.4 and 11.8.10; PostgreSQL 19.0 and 18.7; Mailpit 1.34.1; Caddy 2.11.9; Composer 2.11.3; Bun 1.4.5; Deno 2.9.8.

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
