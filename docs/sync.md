# Production and staging

```sh
benbow remote set shop --kind production --host example.com --user deploy \
  --path /var/www/shop --url https://shop.example.com            # SSH (default)
benbow remote set shop --kind staging --name stage --transport sftp --host … --password …
benbow remote show shop
benbow pull shop                  # from "production": database + uploads
benbow pull shop stage --dry-run  # what would change
benbow push shop stage            # staging only; asks first (--yes)
benbow remote remove shop stage
```

A **remote** is a copy of the site on a server: `production` (pull only) or
`staging` (pull and push). Benbow never pushes to production.

| Transport | Login | Files | Database |
|---|---|---|---|
| `ssh` | `/usr/bin/ssh`: your keys, ssh-agent and `~/.ssh/config` | `/usr/bin/rsync` (openrsync) | the server's `wp db export`/`wp db import` when it has wp-cli, else `mysqldump`/`mysql` with the credentials of the remote `wp-config.php` or `.env` |
| `sftp` | same, for hosts that give SFTP but no shell | SFTP (`ssh -s sftp`) | the PHP bridge |
| `ftps`, `ftp` | user and password | FTP (`ftp` is unencrypted: Benbow warns) | the PHP bridge |

Benbow never creates or changes `~/.ssh`. New host keys are accepted the first
time (`StrictHostKeyChecking=accept-new`), a changed one is refused. A
password (`--password`, asked on the terminal; any character) is kept in the login keychain
(`dev.benbow.remote`, removed by `benbow uninstall`); ssh gets it through `SSH_ASKPASS` = `benbow askpass`,
never as an argument. Database credentials read on the server are used for
that run only: over SSH they reach `mysqldump` on its stdin (or a private
file removed at once, when stdin carries the SQL).

## Pull

1. A snapshot of the site (`pre-pull`): restore it to undo the pull.
2. Files: only the synced folders (default `wp-content/uploads`,
   `storage/app/public`, or the whole project for other sites), never `.git`,
   `node_modules`, `.DS_Store`, `cache` (`--exclude`). Nothing local is
   deleted.
3. Database: the remote dump replaces the site's database (created if the site
   has none), streamed without touching the disk; `DEFINER` clauses removed.
   A dump that stops half way fails the pull (the snapshot restores).
4. WordPress: the remote address (the real `home` of the pulled database) is
   replaced with the local one by `wp search-replace` (serialized data safe).

## Push (staging only)

1. A snapshot of the local site.
2. Before anything changes on the server, Benbow reads its PHP version
   and refuses to push when it is older than the site's (a theme that needs
   PHP 8.2 breaks on 8.1); `--ignore-php` pushes anyway. Over SSH this is
   the command line PHP, which may differ from the web one, so it only
   warns.
3. Benbow saves the staging database to
   `data/backups/<site>/push-<remote>-<time>/database.sql.gz` and reads it
   back to the end. It keeps the last 5 pushes per remote.
4. Benbow uploads the synced folders (changed files only), after copying
   each remote file it is about to replace into the same folder, under
   `files/`. It reads back the size of every upload and stops when the
   server kept fewer bytes than it sent.
5. The database replaces the staging one, with the local address replaced
   by the staging one: `wp search-replace --export` writes the converted
   dump without changing the local database. Collations the server lacks
   are rewritten in table definitions only (`utf8mb4_0900_*` and
   `utf8mb4_unicode_520_ci` become `utf8mb4_unicode_ci`, `utf8mb3` becomes
   `utf8`); rows are sent as they are.
6. If the import fails, Benbow loads the saved database back and the error
   says so. It does not put files back: they are in `files/`.

FTPS stays on TLS 1.2: some shared hosts' FTP servers lose the end of an
upload sent over TLS 1.3 and still report success. FTP logins may contain
`@` (Aruba's look like `123456@aruba.it`).

## The PHP bridge (hosts without SSH)

Benbow uploads `benbow-bridge-<random>.php` into the remote web folder (`--path`,
plus `--webroot public` for Laravel) and calls it over HTTPS with a 256-bit
token in a header. It reads the database settings from `wp-config.php` or
`.env` next to it, answers only requests with the token, stops working 10
minutes after it was written and then deletes itself; Benbow deletes it as soon
as it is done, whatever happens. Dumps are streamed (gzip, 200 rows per
`INSERT`); imports are sent with their size. Some hosts block new PHP files
(WAF, mod_security): Benbow then says the bridge did not answer.

The remote's address must be `https://` (plain `http://` only for loopback
addresses): over HTTP the token and the whole database would cross the network
in clear. Benbow never follows a redirect from the bridge, which would carry the
token along; it reports the new address so the remote can be set to it.

`--dry-run` shows the files that would change and what would happen to the
database, changing nothing (no snapshot either). PostgreSQL sites cannot be
synced yet.

In the app: the site's Advanced section → Production and staging: remotes,
Pull… and Push… (each shows what will change first).

API: `GET /v1/sites/{name}/remotes`, `PUT`, `DELETE
/v1/sites/{name}/remotes/{remote}` (`kind`, `transport`, `host`, `port`,
`user`, `path`, `url`, `webroot`, `paths`, `excludes`, `password`),
`POST /v1/sites/{name}/remotes/{remote}/pull|push` (`dry_run`, `no_files`,
`no_database`).
