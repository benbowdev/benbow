# Decisions

Every architectural and product decision taken since the project started,
with the reason and the alternatives that were turned down. Newest topics
at the end of each section. When a decision changes, the old entry stays
with a line saying what replaced it.

Format: **decision** (date) — why. *Not chosen:* alternatives.

## Product

- **Benbow is a simple, modern MAMP PRO alternative for people who build PHP
  and WordPress sites for clients** (2026-10-29) — that audience wants the
  MAMP mental model (one window, sites on the left, detail on the right)
  without its age and lock-in. *Not chosen:* a generic runtime manager like
  FlyEnv (dozens of modules, harder to use).
- **Feature test: if most users will not use it weekly, it goes in
  Advanced or does not ship** (2026-10-29) — simplicity is the product.
  Detail shows only name, folder, PHP, HTTPS, database.
- **macOS only until the public beta** (2026-11-03) — one platform done
  well before spreading out. Windows and Linux maybe after the beta.
- **No Node, Python or other generic runtimes** (2026-11-03) — they belong
  to their own tools; adding them is the road to FlyEnv. Refined on
  2026-11-06 by the next entry.
- **Apps: Benbow runs your dev server, it does not manage runtimes**
  (2026-11-06) — a site can be a dev server in any language (Next.js, Vite,
  Django…) behind a Benbow domain with trusted HTTPS, started from the user's
  own command or only proxied (`docs/apps.md`). Benbow never installs or
  chooses Node, Python or packages: the command runs with the user's own
  version managers. It answers the common case of a PHP site with a
  frontend next to it without becoming a runtime manager. The website,
  README and announcements stay PHP-first. *Not chosen:* managing Node and
  Python versions (FlyEnv's road), Docker, production builds.
  Changed on 2026-11-09: the home page gets an Apps chapter (the hero stays
  PHP-first and names the front end only as "next door"), because apps are
  ready and the Benbow launch is the moment to say so.
- **Apps run through the login shell, are never restarted, stop as a
  whole tree** (2026-11-09) — each start runs `$SHELL -l -i -c` so every
  version manager works as in a terminal without Benbow knowing about any of
  them; a crashed dev server stays down with a clear message, because
  restarting a broken command in a loop hides the error and fills the log;
  stopping follows the process group, descendants and an environment
  marker, because dev servers leave workers behind. *Not chosen:* reading
  the PATH once and running the command directly (breaks per-folder
  versions), launchd `KeepAlive`, killing only the main process.
- **Vite next to Laravel gets a leaf certificate from Benbow's CA**
  (2026-11-09) — a companion of a Laravel site with laravel-vite-plugin
  gets a 90-day certificate for the site's names, signed with the
  intermediate Caddy already uses, so `@vite` scripts load over trusted
  HTTPS from the page's own domain. The CA and its name constraints do not
  change (the leaf can only name `.localhost`, `.test`, `.local`). *Not
  chosen:* proxying Vite through Caddy (a second public port per site and
  `server.hmr` settings in the project), plain HTTP Vite (mixed content),
  editing `vite.config.js` (no Benbow files in clients' projects).
- **Pre-beta block** (2026-11-03): Laravel, PostgreSQL/Redis, Open on
  phone, importers with assisted migration, snapshots, SSH/FTP sync, MCP
  agent safety, blueprints — moved before the beta because they are what
  clients' work needs every week (Laravel, staging/production sync) and
  what makes Benbow safer than MAMP (snapshots, agent safety).
- **Benbow is the safe workbench for AI agents, not an agent** (2026-11-04)
  — the user brings their agent (Claude Code, Codex, Gemini CLI, Cursor,
  Copilot CLI) and account; Benbow protects files and database together,
  which git alone does not. No chat, no API keys, no model calls in Benbow.
  See "AI agents" below.

## Golden rules

- **Never run or modify Homebrew** (2026-10-29) — many users' Homebrew is
  fragile and shared with other work; a dev tool that breaks it breaks the
  Mac. Benbow only reads Homebrew's MySQL when importing from Valet.
- **Nothing outside `~/Library/Application Support/benbow/` without an
  explicit, user-approved step** (2026-10-29) — uninstall must leave the
  Mac exactly as before (verified by an inventory before and after the e2e
  suite and on the real Mac). The listed exceptions: CA in the login
  keychain, `/etc/resolver/test`, Benbow's marked block in `/etc/hosts`, the
  helper's LaunchDaemon, pf rules in Benbow's own anchor.
- **Never touch services Benbow did not start** (MAMP, Valet, Herd,
  Postgres.app, other Redis/MySQL) (2026-10-29) — Benbow must coexist; users
  migrate gradually. Importers read other tools' data only.
- **Check every port before binding** (2026-10-29) — MAMP holds 80, 3306,
  8888 on typical Macs; default ports were chosen around them (8443, 3307,
  5433, 6380).
- **Every downloaded binary is verified against a pinned SHA-256**
  (2026-10-29) — Benbow runs third-party binaries as the user; nothing is
  extracted or executed before the hash matches.
- **Secrets only in the login keychain** (2026-10-29) — never in files,
  command lines, URLs or the clipboard (MySQL root, site DB users,
  PostgreSQL superuser, remote passwords, GitHub token).
  - *Exception (2026-11-09): an app's environment.* An app Benbow starts
    gets `DATABASE_URL` with its password, and the user's own variables,
    in its process environment: that is how Node, Python and Ruby
    frameworks read them, and the alternative (a `.env` file Benbow writes
    in the project) would put secrets in the client's repository. Values
    are read from the keychain at each start and go only to that process:
    never a plist, the app log, the API, `--json` (except `benbow site env
    --show`) or an agent. *Not chosen:* a `.env` file; a URL without the
    password (frameworks cannot connect); asking the user to copy it.

## Identity and licence

- **Name Covo, domain getcovo.dev, org `getcovo`, bundle `dev.getcovo.*`**
  (2026-10-29). Replaced by Benbow, below.
- **Renamed to Benbow: domain benbow.dev, org `benbowdev`, CLI `benbow`,
  bundle `dev.benbow.*`** (2026-11-09) — another product called getcovo
  appeared days before the announcement. The `getcovo` organization is kept
  empty, so GitHub keeps redirecting the old repository and release links;
  getcovo.dev redirects to benbow.dev for a year. The few installed copies
  (the author's and one tester's) move with `benbow migrate covo` instead
  of a bridge release: Sparkle cannot update an app whose name and bundle
  ID both change. *Not chosen:* renaming the organization (its old name
  would be free for anyone), keeping `covo` as a command alias, keeping the
  old bundle ID.
- **GPL-3.0-only, Copyright Andrea Casali** (2026-10-29) — keeps forks open;
  trademark rules in TRADEMARKS.md protect the name.
- **`benbowdev/benbow` private until the beta; binaries Benbow builds published
  from the public `benbowdev/benbow-binaries`** (2026-10-29) — Benbow must
  download them without a token. Releases are never replaced: a rebuild
  gets a new tag. *Not chosen:* making the main repo public early.

## Architecture

- **Go core, SwiftUI app** (2026-10-29) — Go gives a single static binary
  for core, CLI, MCP and helper; SwiftUI gives the native look the product
  needs. *Not chosen:* Electron/Tauri (not native), all-Swift (CLI and
  server code is easier in Go).
- **The core is the only source of truth; app, CLI and MCP are thin
  clients** (2026-10-29) — one behaviour everywhere, tested once, no logic
  in the GUI.
- **Local API: JSON over a Unix socket (0600 + peer UID check), daemon
  `dev.benbow.core` started by the app** (2026-11-02) — no TCP port to
  protect, only the user can talk to it. The CLI stays in-process (works
  without the daemon); the spike had no daemon at all.
- **The core never runs as root** (2026-10-29) — privileged work (hosts
  file, pf) goes through a minimal helper with a fixed set of operations.
- **launchd user agents `dev.benbow.*`, plists in the Benbow home,
  bootstrapped by Benbow, not at login** (2026-10-29) — nothing runs unless
  the user starts Benbow; opt-in "open at login" through SMAppService.
- **SQLite state with a pure-Go driver (modernc), numbered migrations**
  (2026-10-29) — no CGO, one file, easy to back up.
- **An older benbow refuses a database migrated by a newer one** (2026-11-04)
  — an older copy on PATH, or going back to an older app, would otherwise
  write rows without knowing what the newer columns mean; it answers
  `unsupported` and says to update. A test migrates a schema-0007 database
  with data to the current schema.
- **Every CLI command has `--json` with a stable envelope and error codes**
  (2026-10-29) — scripts and agents can rely on it.
- **Concurrent writers serialized by `flock` on `benbow.lock`** (2026-10-29).
- **Exported core methods that change things take the lock; unexported
  ones assume it is held** (2026-11-04) — the flock is not reentrant (a new
  file descriptor waits for the one already held), so a test reads the
  package's source and fails when code under the lock calls a method that
  takes it again. Restore, pull, push, blueprint apply and migration undo
  now hold it for their whole run; other commands wait up to 30 s and then
  answer `locked`. *Not chosen:* a reentrant lock (hides which code runs
  under it).
- **App built with SwiftPM and `app/build.sh`, no Xcode project**
  (2026-11-02) — reproducible from the command line.
- **User secrets go to the keychain hex-encoded** (2026-11-04) — remote
  passwords and the GitHub token are the user's, so any character must
  work; `security -i` takes them as `-X <hex>` on stdin and `-g` reads
  them back (`internal/keychain`). Passwords Benbow generates keep their
  quote-free alphabet, since they also go into option files and SQL.
  *Not chosen:* quoting for `security -i` (its escaping rules are not
  documented), the Security framework through cgo (Benbow builds without
  cgo).

## Web server and PHP

- **Caddy as the web server** (2026-10-29) — single static binary, local
  HTTPS built in, config reloads without dropping requests. *Not chosen:*
  Apache (heavy, `.htaccess` parity is the only gain — maybe v2), Nginx.
- **Static PHP-FPM builds from static-php-cli, one FPM per version, many
  versions in parallel** (2026-10-29) — self-contained binaries, no
  Homebrew, every extension WordPress needs built in. Trust on first use at
  pinning time because upstream publishes no checksums. *Not chosen:*
  building PHP ourselves (v2 pipeline).
- **Per-site php.ini through FastCGI `PHP_VALUE`, every setting sent on
  every request** (2026-11-02) — PHP-FPM keeps `PHP_VALUE` in the worker,
  so a value set by one site would leak into the next. *Not chosen:* one
  FPM pool per site (more processes, more memory).
- **PHP 7.4 MAMP sites mapped to 8.1 with a warning** (2026-10-29), later
  **legacy PHP 5.6–7.4 offered from shivammathur builds bundled in
  benbow-binaries** (2026-11-03) — real client sites still run old PHP;
  the support status and EOL warnings come from php.net.
- **Xdebug built in CI per exact PHP version** (2026-10-29) — static builds
  do not ship it; the toggle is per site in Advanced.
- **wp-cli, Composer, PHP_CodeSniffer run with the site's PHP CLI build and
  an empty `PHP_INI_SCAN_DIR`** (2026-11-02/03) — static builds look in a
  fixed `/usr/local/etc` folder that may hold someone else's config.
- **wp-cli launcher fix via a prepended `launch.php`** (2026-11-03) —
  wp-cli's child processes broke on paths with spaces ("Application
  Support"); fixed without patching wp-cli.

## Domains and the CA

- **`<site>.localhost` on a high HTTPS port (8443) by default**
  (2026-10-29) — resolves without any setup or privilege on macOS.
- **`.test` opt-in: `/etc/resolver/test` + Benbow's DNS on 127.0.0.1:53535**
  (2026-10-29) — one admin dialog, reserved TLD.
- **`.local` only as "MAMP compatibility mode" through `/etc/hosts`**
  (2026-10-29) — `.local` is mDNS; it works only via hosts and costs ~1 ms
  per lookup, so it is never the default. Always both 127.0.0.1 and ::1.
- **No non-reserved TLDs (`.benbow`) and no public domains** (2026-10-29) —
  they can collide with real names.
- **Own CA with Name Constraints (`.localhost`, `.test`, `.local` only, no
  IPs), constraints on root and intermediate, root key discarded after
  signing** (2026-10-29) — trusting a CA is powerful; Benbow's can only vouch
  for local names, and nobody can mint another intermediate. Never weakened
  without the user's explicit consent. *Not chosen:* Caddy's own
  unconstrained CA (used in the spike, migrated away).
- **Provisional privileged helper as a LaunchDaemon (one admin
  authorization)** (2026-10-29) — SMAppService needs a Developer ID-signed
  app, which comes with the beta; the helper only edits Benbow's marked
  block in `/etc/hosts` and Benbow's pf anchor.
- **Ports 443/80 through pf `rdr` rules in Benbow's own anchor, only while
  Benbow runs** (2026-11-03) — Caddy stays unprivileged; `pf.conf` is never
  edited; refused if another program has the port.

## Databases

- **MySQL 8.4 LTS from Oracle's archives on port 3307, Apple Silicon only**
  (2026-10-29) — LTS for stability; 3306 is usually MAMP's; Oracle has no
  Intel build after 8.4.11. *Not chosen:* MariaDB by default.
- **Site databases get their own user and keychain password; linked
  existing databases connect as root** (2026-11-02) — least privilege for
  new work, MAMP habit for imported sites.
- **Adminer behind `adminer.localhost`, opened already logged in through
  one-time 60 s tokens** (2026-11-02) — no password in URL, clipboard or
  file.
- **PostgreSQL 18 and Redis 8 built by Benbow in benbow-binaries, off by
  default, ports 5433/6380** (2026-11-03) — no official self-contained
  macOS builds; 5432/6379 are often taken. Redis 8 (AGPLv3 option) over
  Valkey by the user's choice.
- **Static PHP's PDO pgsql (Swoole's) used over the Unix socket**
  (2026-11-03) — it hangs over TCP; own PHP builds later.

## Updates

- **Signed manifest (ed25519) from benbow-binaries, merged with the embedded
  one; higher serial only; entries only added, never changed** (2026-11-02)
  — one trust root for every component; a stolen server cannot swap a
  known artifact or replay an old manifest. Private key only as a GitHub
  Actions secret.
- **The published manifest expires after 14 days** (2026-11-05) — the
  serial stops replays of older manifests, but not a server that keeps
  serving the last one (a freeze): Benbow would never hear of security
  fixes. Renewed weekly by the workflow. *Not chosen:* a short expiry (a
  day: one failed run would raise errors everywhere), no expiry.
- **Active users from the release download count, not telemetry**
  (2026-11-05) — the automatic update check downloads the signed manifest
  from a GitHub release asset at most once every 24 hours per Mac; the
  daily download count (public CSV in benbow-binaries) is the number of
  active Macs. No identifier, no new service, nothing beyond the request
  GitHub already serves. Manual checks use the raw copy so they do not
  count; the raw copy is also the fallback. *Not chosen:* our own
  telemetry endpoint (a server, personal data, a privacy policy to
  defend), a counter on benbow.dev or Plausible (the app never visits
  the site), the CSV in a private repository (a token in a public
  workflow; the live count is public through the API anyway).
- **Updates are a badge and a click, never automatic; versions pinned per
  installation** (2026-11-02) — a client site must not change under the
  user's feet; rollback keeps the previous version.

- **Two builds per component on disk** (2026-11-13) — after an update
  Benbow keeps the version in use and the previous one (rollback goes back
  one step) and deletes older builds and PHP patches. Before, every update
  left its old folder in `bin/` forever. MySQL 5.7 follows updates in its
  own series like 8.4. *Not chosen:* keeping every version (disk grows with
  each update), keeping only the current one (no rollback).

## App

- **One window, sidebar + detail, global Start/Stop, menu bar extra, badge
  for updates** (2026-10-29) — the MAMP PRO mental model, cleaner.
- **Groups are list-only folders, nested to 16 levels** (2026-11-03) — they
  never change how a site is served. A group switch turns its sites on or
  off (2026-11-04). The user orders each level by drag and drop
  (2026-11-04): a `position` per site and group, 0 = by name, so lists
  never ordered keep sorting alphabetically and new items go last only
  once a level was ordered. Groups and sites share the positions of a
  level and mix freely (the user's request). The app uses the
  list's own `.draggable` + `.onInsert` + `.dropDestination`: a custom
  `onDrag`/`DropDelegate` per row is ignored by macOS lists. *Not chosen:*
  `onMove` (no moves between levels).
- **"+" at the bottom of the sidebar, database and settings on the right
  of the toolbar** (2026-11-03) — like Tower; the user's preference.
- **Non-obvious operations are explained inline before the user acts
  (`ExplainBox`)** (2026-11-03) — migration, sync, restore and undo have
  side effects that a confirmation alert alone does not convey.
- **Site tools as tiles, Advanced holds settings only** (2026-11-04) —
  Advanced mixed settings (domain, php.ini, Xdebug) with features people
  look for (snapshots, phone, production sync, commands), which got lost.
  Tiles keep the detail short. *Not chosen:* two collapsed sections (tools
  stay hidden), a Tools menu in the header (no room for descriptions).

- **Services and disk space in the app** (2026-11-13) — a "N Services"
  button next to Start/Stop opens the list of what runs (web server, each
  PHP version with its sites, databases with version and port, mail) and
  what is off; Settings → General → Data shows the space Benbow takes by
  kind, snapshots counted by what deleting them gives back. Measured on
  demand (`GET /v1/disk`), never in the status the app polls. *Not
  chosen:* one coloured dot per service in the toolbar (hard to read).

## Import and migration

- **Importers read other tools' data only, from temporary copies**
  (2026-10-29) — MAMP and the others keep working untouched.
- **Assisted migration: database copied (source only read), wp-config.php
  or .env backed up in the Benbow home then changed (only the four DB
  defines), URLs replaced with `wp search-replace`, undo per site**
  (2026-11-03) — moving a real site by hand was the slow and risky part.
  The project folder stays shared with the old tool: that is explained
  before migrating.
- **Migration also points `WP_HOME`/`WP_SITEURL` at Benbow when
  wp-config.php sets them as plain strings** (2026-11-05) — they win over
  the database, so after a migration the site kept redirecting to the old
  `.local` address. `WP_SITEURL` keeps its path under the old home. Defines
  built by code, repeated, or pointing elsewhere are left alone with a
  warning. *Not chosen:* warning only (the fix is mechanical and the file
  is already backed up and being edited).
- **Duplicator backups read as Duplicator writes them** (2026-11-16,
  checked in Duplicator 5.1.1's source): since 1.5 the database is one
  gzip dump per table plus `schema.sql.gz`, so loading "the largest .sql"
  imported a single table; all of them are now loaded, schema first.
  `wp-config.php` comes back from the copy Duplicator keeps apart (its
  table prefix matters), and its installer files are left out of the web
  folder. *Not chosen:* running Duplicator's installer (it is a web app
  meant for the target host), `.daf` support (its own format; the zip
  engine is the default).
- **Old and new address replaced through a placeholder** (2026-11-04) — a
  MAMP address without a suffix (`http://site`) is the start of the new
  one, and replacing http and https variants in turn applied it twice.

## Snapshots and sync

- **Snapshot = whole project folder via APFS clonefile minus `.git` and
  `node_modules`, plus a database dump; restore snapshots first**
  (2026-11-03) — clones cost no space until files change; a restore never
  rewinds git or installed packages; every restore can be undone.
- **Keep 10 per site by default** (2026-11-03).
- **Snapshot sizes are APFS private bytes; prune by age only on request**
  (2026-11-13) — `du` showed 143 GB for snapshots that really took about
  0.9 GB, which scares people into deleting what they need. The real size
  comes from `getattrlist` `ATTR_CMNEXT_PRIVATESIZE` (a raw syscall: x/sys
  has no wrapper). Deleting by age is a button with a list of what goes,
  never automatic: the snapshot "before the disaster" is often the old one.
  *Not chosen:* automatic age-based pruning, comparing files with the live
  site (misses blocks shared between snapshots).
- **Snapshots record the PHP version and php.ini values; a restore brings
  them back only when asked** (2026-11-13) — feedback from a tweet: after a
  failed PHP upgrade the user wants the old version back with the files.
  Asking keeps the common case (undo a plugin update) from silently moving
  the site to another PHP version.
- **Production sync over the system's ssh/rsync; push only to staging;
  snapshot before pull** (2026-11-03) — never install tools; never let a
  click overwrite production.
- **Hosts without SSH: FTPS/FTP or SFTP for files, a temporary PHP bridge
  for the database (random name, 256-bit token, 10 min expiry, always
  removed)** (2026-11-03) — shared hosting is common among the users.
- **SSH passwords in the keychain, given to ssh through `benbow askpass`**
  (2026-11-03).
- **A push saves what it replaces and checks the server first**
  (2026-12-04) — the first real push to a shared host (Aruba, FTPS and
  the bridge) went wrong four ways: the FTP login `123456@aruba.it` was
  refused (the `@` rule is for ssh's `user@host`), the import stopped on
  `utf8mb4_unicode_520_ci` and left the database half replaced, the new
  theme needed PHP 8.2 on a PHP 8.1 server, and 77 files arrived empty or
  cut short while the server answered "226 Transfer complete". FTP logins
  may now contain `@`, and line breaks are refused for every transport.
  FTPS stays on TLS 1.2, since that server loses the end of uploads over
  TLS 1.3, and Benbow reads back the size of every upload (SIZE, SFTP
  stat). Before changing anything, the push reads the server's PHP version
  and refuses an older one unless `--ignore-php` is given. It saves the
  remote database (read back to the end) and the files it will replace
  into `data/backups/<site>/push-<remote>-<time>`, keeping the last 5. It
  rewrites table definitions for collations the server lacks
  (`mysql.Compat`, rows untouched) and, if the import still fails, loads
  the saved database back. Over SSH the PHP check only warns: the
  command line PHP may not be the web one. *Not chosen:* importing into
  temporary tables and swapping them (needs RENAME rights shared hosts
  may not give, and twice the space), a server-side backup folder (fills
  the client's hosting), rewriting collations everywhere (a modern server
  would lose utf8mb4_0900 ordering for nothing).
- **MySQL 5.7 as an optional second server, chosen per site like
  PostgreSQL** (2026-11-13) — Reddit feedback: old client sites are tested
  against the server they ran on. Oracle never shipped 5.7 for Apple
  Silicon, so benbow-binaries builds it from source (OpenSSL 3.0 static,
  system zlib, three fixes for today's SDK). Own port (3308), data folder,
  agent and keychain service; every site-database feature follows the
  site's engine. Tested end to end with a local build served by a signed
  test manifest (loopback HTTP allowed only in `benbowtest` builds).
  *Not chosen:* switching the one MySQL between 8.4 and 5.7 (data folders
  are not compatible both ways, sites on the other version would break),
  MariaDB as a stand-in (not what the sites ran on), Oracle's x86_64
  builds under Rosetta.
- **Site archives: any zip/tar.gz with the site's folder and a .sql
  anywhere, found by rules, not by format** (2026-11-13) — Reddit feedback:
  old ServerPress and Local "file open" any such zip, which covers Local,
  cPanel, host backups, Duplicator and hand-made zips at once; people keep
  years of them. tar.gz too because cPanel and most hosts make those.
  *Not chosen:* per-format importers (Duplicator's installer, All-in-One's
  .wpress) until someone asks, leaving the dump in the web folder.
- **Clone replaces Duplicate: whole folder as one APFS clone (`.git` and
  `node_modules` included), database into a new one with its own user,
  config and WordPress address rewritten in the copy only; "same folder"
  kept as an option** (2026-11-13) — Reddit feedback: cloning a reference
  site and debugging on a copy are weekly tasks for agencies, and the old
  Duplicate (same folder, nothing copied) surprised people. Unlike a
  snapshot, a clone is a working project, so nothing is left out.
  *Not chosen:* the snapshot exclusions (a clone without `node_modules`
  does not run), copying aliases (they would clash), a `wp-config.php`
  above the folder (shared between source and copy, refused).
- **A restore checks the snapshot first; a file list with sizes, not
  hashes; the journal is marked done before the old folder goes**
  (2026-11-16) — from a Reddit review of the restore: a damaged dump or a
  snapshot that lost files is refused before the site moves, the database
  server's version is recorded to explain a failed load, and a restore cut
  short while deleting the old folder is finished instead of rolled back
  onto a half-deleted folder (a real bug until then). *Not chosen:* hashing
  every file (slow on big sites, and the sizes catch a lost or truncated
  file), validating by a trial load of the dump (as slow as the restore).
- **Snapshot export = a zip `benbow import archive` reads: folder under
  `<site>/`, plain `<site>.sql`, `benbow-snapshot.json`** (2026-11-16) —
  asked on Reddit by a former ServerPress user who kept zipped snapshots
  as archives and moved sites with them. Plain SQL inside the zip so any
  host or phpMyAdmin takes it. The snapshot is cloned under the lock and
  zipped outside it, so a long export does not block other commands. From
  the app the daemon writes into Benbow's tmp and the app moves the file:
  a launchd agent writing to Desktop or Documents meets TCC. *Not chosen:*
  the snapshot folder as is (database.sql.gz and files.tsv mean nothing to
  other tools), tar.gz (Finder and hosts expect zip), holding the lock while
  zipping (minutes on a big site).

- **A migrated site never shares a database with another site**
  (2026-11-20, issue #1) — the migration kept the source's database name,
  right for MAMP (one server, unique names) but wrong for Local, whose sites
  all use `local`: the second Local site was linked to the first one's
  database, its data never loaded, and its address replacement rewrote the
  first site. Now the name is the site's whenever the source's is taken by
  another site, and always for Local; linking a database another site uses
  needs `--share`, deleting one is refused, and the MAMP import only links a
  database no other site has. *Not chosen:* asking for a name at every
  import (most imports have unique names); renaming the first site's
  database (it is in use and its `wp-config.php` points at it).

## Phone

- **Open on phone: one site, private IPv4 only, `<site>-<mac>.local` via
  dns-sd, auto-off, CA install page** (2026-11-03) — the CA's constraints
  already cover `.local`, so the CA does not change. URLs fixed through a
  Benbow-owned `auto_prepend_file` only for the phone's requests: no database
  or project change.
- **The phone opens a plain-HTTP address first** (2026-11-04) — installing
  a profile and turning on full trust on iPhone takes six taps in Settings
  that Apple does not let anyone shorten, and the user wanted to scan and
  see the site. The traffic stays on the private network for the chosen
  minutes; HTTPS with the certificate remains one click away for what needs
  a secure context. *Not chosen:* weakening or skipping the CA (never
  without asking), a public tunnel (sends the site outside the network).

- **Public link through a Cloudflare quick tunnel, with Benbow's own
  cloudflared** (2026-11-19) — asked for on r/WordPress to receive payment
  providers' webhooks; it also lets a client see a site. This revisits the
  public tunnel turned down for Open on phone: it is now a separate, opt-in
  feature, one site at a time, with an explicit explanation before the first
  link, auto-off (default 60 minutes, at most 8 hours), closed when Benbow
  stops, 404 for dotfiles/dumps/logs, `noindex`, and an optional password.
  cloudflared is pinned in the manifest and runs from Benbow's folder with
  its own config and HOME, so a user's own cloudflared or `~/.cloudflared`
  is never used or read (the user asked for this: Benbow keeps to its own
  space). It reaches Caddy over a Unix socket, and the public name arrives as
  Host, so Caddy needs no reload once Cloudflare assigns it. *Not chosen:*
  using the user's cloudflared or ngrok (depends on what is installed and
  how it is configured); ngrok as the default (closed source, needs an
  account); a named tunnel with a fixed address (needs a Cloudflare account
  and a domain: later, on the same binary); an MCP tool to open a link (an
  agent must not put a site on the internet).
- **No named tunnel for now** (2026-11-19) — a fixed address needs a domain
  whose DNS is on Cloudflare; the user has none to try it on, and the quick
  tunnel covers webhooks and client previews. If it comes back: a tunnel
  created from the dashboard with a token takes its ingress from Cloudflare
  and ignores the local config (every hostname and service set by hand in
  the dashboard), so the plan is a locally-managed tunnel instead:
  `cloudflared tunnel login` in Benbow's HOME (browser, one zone), then
  Benbow runs `tunnel create` and `tunnel route dns <site>.<domain>` itself
  (refusing existing records), local ingress hostname → socket, cert.pem in
  the keychain and written only for those commands. *Not chosen:* ngrok's
  free fixed domain (closed source binary, account, warning page).
- **The link is "ready" only once 1.1.1.1 resolves its name** (2026-11-19) —
  a new trycloudflare name takes seconds to reach DNS; a lookup through the
  Mac's resolver before that is cached as missing and the link would not
  open for a while.
- **The tunnel password is shown once and only its bcrypt hash is kept**
  (2026-11-19) — no plain-text secret in Benbow's database or the keychain
  for a link that lives at most 8 hours; more time on the same link keeps
  the password, a new one needs a new link.

## Laravel and blueprints

- **Laravel detected by `artisan` + `laravel/framework`, docroot
  `public/`; new projects use the site database by default; Composer
  pinned (2.x and 2.2 LTS)** (2026-11-03).
- **Blueprints: strict JSON, wordpress.org slugs pinned to a version,
  GitHub refs resolved to a commit, SHA-256 recorded per URL on first use
  and refused on change unless accepted; apply snapshots first**
  (2026-11-03) — blueprints install third-party code; trust on first use
  makes later tampering visible. System git only if the Command Line Tools
  exist (never installed).

## AI agents

- **MCP server over stdio with the official Go SDK; no delete tools, no
  push** (2026-11-03) — destructive and outward actions stay with the user.
- **Agents are read-only by default; writes need `benbow mcp allow <site|*>`;
  dry_run on every change; every call logged** (2026-11-03).
- **Agent sessions replace "a snapshot per call"** (2026-11-04) — with keep
  10 an agent making more than ten changes lost the starting state, full
  dumps per call were slow on big databases, and changes the agent made
  with its own tools had no checkpoint. Decisions:
  - a session opens when the agent connects from inside a site's folder
    (also for read-only sites) and at the first tool call naming a site it
    may write; the starting snapshot is never pruned while the session is
    open;
  - inside a session, checkpoints only before risky operations, at most 20
    per session, outside the keep limit;
  - the user closes it with Keep or Undo All (which also undoes their own
    edits during the session, never `.git`); after 24 h idle it closes
    keeping the changes;
  - the database dump runs in a detached process, because agents give an
    MCP server only 10–30 s to start.
- **"What changed": files by size/mtime then hash; database by
  performance_schema table I/O counters (minimal instrumentation) and
  `pg_stat_user_tables`** (2026-11-04) — instant on any database size.
  *Not chosen:* information_schema estimates only.
- **Secrets masked in what agents see; names only by default**
  (2026-11-04).
- **`query_database` through a dedicated read-only user per site, in a
  read-only transaction with time and row limits** (2026-11-04) — linked
  databases use root, and validation alone is not a guarantee.
- **`fetch_page` correlates PHP errors to one request through a probe
  header that sends that request's error log to its own file** (2026-11-04)
  — zero cost when unused; only Benbow sites, no external URLs.
- **"Work with an agent": MCP config passed per run where the agent allows
  it, otherwise a global entry with confirmation and backup; never files in
  client repositories; context through a system-prompt file outside the
  repo or a first prompt** (2026-11-04).
- **Supported agents: Claude Code, Codex, Gemini CLI, Cursor (app and CLI),
  GitHub Copilot CLI** (2026-11-04).
- **Claude Code plugin in the repo + an AGENTS.md snippet for the others**
  (2026-11-04) — the snippet is for the user to paste: Benbow never writes
  into client repositories.
- **Folder check on the agent's first request, not on `initialized`**
  (2026-11-04) — the 2026-07-28 MCP protocol replaced the initialize
  handshake with `server/discover`; roots are deprecated, so the server's
  working folder is the fallback.
- **Session database dump in a detached process; explicit opens wait for
  it** (2026-11-04) — agents give MCP servers 10–30 s to start; the CLI and
  Work with an Agent are not in a hurry, and waiting avoids a change
  slipping into the starting state.
- **Performance schema sized to ~30 MB** (2026-11-04) — the defaults cost
  ~400 MB; zero thread instances lose the table counters, so threads stay
  (300) and every other table is sized to zero.
- **fetch_page sends only GET/HEAD and follows redirects only to Benbow
  hosts** (2026-11-04) — checking must not change the site or reach the
  internet.

## Releases

- **Preliminary betas: Developer ID, notarized DMG sent by hand**
  (2026-11-04) — a collaborator tries Benbow before the public beta; a
  notarized app opens with a double click and keeps one identity across
  builds (keychain items, login item). Versions `0.1.0-beta.N`; Sparkle and
  a public download come with the public beta. *Not chosen:* ad-hoc
  signing ("Open Anyway" in Settings, keychain prompts after every build),
  a GitHub release (the repository stays private).

- **App updates: Sparkle 2, feed on benbow.dev, DMG on GitHub releases**
  (2026-11-05) — the standard for apps outside the App Store; EdDSA
  signature on top of Developer ID and notarization. Feed on the domain
  so moving off GitHub later needs no app update. Scheduled checks only
  show a toolbar badge (gentle reminders): Sparkle's window opens only on
  a click, like component updates. XPC services removed (Benbow is not
  sandboxed). Development builds have no feed. *Not chosen:* the feed as
  a GitHub release asset (ties every installed copy to GitHub), a
  self-written updater.
- **Public history rewritten before going public** (2026-11-05) — client
  site names and notes about the author's Mac replaced in all commits;
  the original history stays in the private `benbowdev/benbow-archive`, the
  rewritten one is a new `benbowdev/benbow` (a force push would leave old
  commits reachable by hash).

## Later (v2+), decided not now

- Own binary build pipeline (signed, reproducible, SBOM); Apache and Nginx;
  SMAppService helper once the app is signed; CVE warnings per site;
  Windows and Linux.
