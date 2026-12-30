<p align="center"><img src="docs/banner.svg" alt="Campfire. A place to plan and organize your work." width="100%"></p>

Campfire is a self-hosted kanban work tracker for individuals and small teams.
Prioritize your backlog, see who’s working on what, and track progress toward milestones.

You can [export your Campfire data](#backup-and-restore) as a single ZIP file and import it
on another server, all from your browser.

![See everyone’s work on one board. A team board with tickets in four columns.](docs/cards/board.png)

<p align="center">
<img src="docs/cards/ticket.png" width="49%" alt="Keep the details in one place. A ticket with a checklist, a picture and comments.">
<img src="docs/cards/buckets.png" width="49%" alt="Track progress toward a goal. Buckets with progress bars.">
<img src="docs/cards/backlog.png" width="49%" alt="Decide what comes next. A backlog in priority order.">
<img src="docs/cards/views.png" width="49%" alt="Find the work you need. A board filtered by assignee and priority.">
<img src="docs/cards/agents.png" width="49%" alt="Work with an AI assistant. A request to an assistant and the tickets it created, in the log.">
<img src="docs/cards/pull-requests.png" width="49%" alt="Link pull requests to tickets. A ticket with a merged, an open and a draft pull request.">
<img src="docs/cards/themes.png" width="49%" alt="Pick a theme. The same column in the Campfire, Dracula and Tokyo Night themes.">
<img src="docs/cards/backups.png" width="49%" alt="Keep your own copy. A list of snapshots, each with an export button.">
</p>

<details>
<summary><b>Full screenshots</b></summary>

**Board**
![Team board](docs/screenshots/board.png)

**Creating a ticket**
![The create dialog](docs/screenshots/create-ticket.png)

**Ticket page**
![Ticket page](docs/screenshots/item.png)

**Saving a filter as a view**
![The save-as-view dialog with two filters set](docs/screenshots/create-view.png)

**Backlog**
![Backlog](docs/screenshots/backlog.png)

**Buckets**
![Buckets and their progress](docs/screenshots/buckets.png)

**User profile**
![User profile](docs/screenshots/profile.png)
</details>

### What it offers
- Task boards, backlog, filters
- Milestones (buckets)
- Live collaboration
- MCP & API for AI agents and third-party integrations
- Customizable work states
- Audit log
- Synced PR state from various forges (GitHub, GitLab, Codeberg, Forgejo, Gitea)
- Automatic backups & point-in-time restore
- Self-hosted, copyleft, free forever

### What it won't do
- Per-item access control
- Workflow rules
- Subtasks
- Native clients (desktop, mobile)

How to use it is documented in the app, at `/docs` on your instance, and in
[`internal/web/src/docs.md`](internal/web/src/docs.md). This file covers running it.

## Install

Download the binary for your platform from the [latest release](https://github.com/33313/campfire/releases/latest):

```
curl -fLo campfire https://github.com/33313/campfire/releases/latest/download/campfire-linux-amd64
chmod +x campfire
./campfire
```

| Platform | File |
|---|---|
| Linux | `campfire-linux-amd64`, `campfire-linux-arm64` |
| macOS | `campfire-darwin-arm64` (Apple silicon), `campfire-darwin-amd64` (Intel) |
| Windows | `campfire-windows-amd64.exe`, `campfire-windows-arm64.exe` |

Linux is the primary platform. Releases are tested on Linux and Windows, not on macOS. The binaries are
not signed for macOS or Windows: on macOS, download with `curl` as above or run
`xattr -d com.apple.quarantine campfire` once; on Windows, SmartScreen needs *More info*, then
*Run anyway*.

### Check a release

`SHA256SUMS` lists the checksum of each file in a release, and `SHA256SUMS.sig` is this project's
signature of that list. **Update now** and automatic updates check both. To check a download yourself,
keep the file name it has in the release, and run this in the same directory with OpenSSL 3 or newer:

```
curl -fLO https://github.com/33313/campfire/releases/latest/download/SHA256SUMS
curl -fLO https://github.com/33313/campfire/releases/latest/download/SHA256SUMS.sig
curl -fLO https://raw.githubusercontent.com/33313/campfire/main/internal/updates/release-key.pem
openssl pkeyutl -verify -rawin -pubin -inkey release-key.pem -in SHA256SUMS -sigfile SHA256SUMS.sig
sha256sum --ignore-missing -c SHA256SUMS
```

The last two commands should print `Signature Verified Successfully` and `campfire-linux-amd64: OK`. On
macOS, use `shasum -a 256` instead of `sha256sum`, and OpenSSL from Homebrew. The key rarely changes, so
keep your copy for the next release. The container image isn't signed.

Releases up to v1.10.0 aren't signed. Those versions still update themselves as before, checking only
the checksum. Later versions refuse a release without a valid signature.

### Docker

The image is for `linux/amd64` and `linux/arm64`:

```
docker run -p 8080:8080 -v campfire-data:/data ghcr.io/33313/campfire
```

It listens on `0.0.0.0:8080` and keeps the live database and snapshots, including their
media directories, in `/data/campfire`. To change
other settings, mount your own configuration file over the built-in one. It must set `addr`, since
the default is loopback, which nothing outside the container can reach:

```
docker run -p 8080:8080 -v campfire-data:/data \
  -v ./campfire.json:/home/campfire/campfire.json:ro ghcr.io/33313/campfire
```

### As a service

A minimal systemd unit for Linux, with the data in `/var/lib/campfire`:

```ini
# /etc/systemd/system/campfire.service
[Unit]
Description=Campfire
After=network.target

[Service]
User=campfire
ExecStart=/usr/local/bin/campfire -data /var/lib/campfire
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

```
sudo install campfire /usr/local/bin/
sudo useradd --system --home-dir /var/lib/campfire --create-home campfire
sudo systemctl enable --now campfire
```

Run other commands as the same user, with the same `-data`:
`sudo -u campfire campfire -data /var/lib/campfire snapshot`.

## First run

Campfire prints the address it listens on. Open it and create the first account, which becomes an
instance administrator. There is no setup wizard and no open registration: afterwards, an
administrator creates accounts, or hands out invitation and password-reset links, in
*Administration → People*. Campfire sends no email.

Until that first account exists, anyone who can reach the server can create it. Create it before
the server is reachable from other machines.

## Commands

```
campfire                      # run the server (default)
campfire init                 # write a configuration file with every setting in it
campfire check                # verify the database's integrity and exit
campfire snapshot             # take a snapshot now, print its path and exit
campfire restore <snapshot>   # restore records and media from a snapshot
campfire restore -allow-missing-media <snapshot>   # restore records and all available media
campfire restore -at <time>   # rebuild the database as it was at a moment, from the replica
campfire reset-account <username>   # for someone locked out: set a new password, print it, turn 2FA off
campfire version              # print the version and exit
```

`-data <dir>` sets the data directory, which holds the configuration file, the database and the
snapshots. `-config <path>` points at a configuration file elsewhere. Except for `init`, which writes
it, that file must exist. Options can come before or after the command and its arguments.

### Locked out

`campfire reset-account <username>` gives an account a new password and turns its 2FA off, with the
server running or stopped. It also works for the only administrator. The password is printed on a line
of its own. The account's browser sessions and password reset links end, and the audit log records the
reset. For the service or container above:

```
sudo -u campfire campfire reset-account -data /var/lib/campfire <username>
docker exec <container> campfire reset-account -config /home/campfire/campfire.json <username>
```

Recovery codes and resets by an administrator are covered under *Locked out* in the
[docs](internal/web/src/docs.md).

## Configuration

Campfire runs without a configuration file, on the defaults below. `campfire init` writes one with
every setting in it, to `campfire.json` in the data directory:

| OS | Default data directory |
|---|---|
| Linux | `$XDG_DATA_HOME/campfire`, or `~/.local/share/campfire` |
| macOS | `~/Library/Application Support/Campfire` |
| Windows | `%LocalAppData%\Campfire` |

```json
{
  "addr": "127.0.0.1:8080",
  "database": "/home/you/.local/share/campfire/campfire.db",
  "snapshots": {
    "enabled": true,
    "dir": "/home/you/.local/share/campfire/snapshots",
    "interval": "6h",
    "keep": 14,
    "replica": ""
  },
  "mcp": { "enabled": false },
  "liveUpdates": { "hiddenTabGrace": "1m" },
  "images": { "maxMB": 10 },
  "videos": { "maxMB": 500 },
  "updates": { "check": true }
}
```

The file is read at startup; restart after editing it.

- `addr` binds to loopback, so only the same machine can reach it. To serve a network, change it and
  put a reverse proxy in front (see [Behind a proxy](#behind-a-proxy)).
- `snapshots` are on by default. See [Backup and restore](#backup-and-restore).
- `mcp.enabled` turns on the agent interface. See [Agents (MCP)](#agents-mcp).
- `liveUpdates.hiddenTabGrace` is how long a hidden browser tab keeps its live-update connection.
  The tab catches up when it is shown again.
- `images.maxMB` and `videos.maxMB` limit each image and video upload, respectively. Set either
  to `0` to disable those uploads. Live uploads are stored in SQLite. Snapshots store them separately. If you limit request sizes
  at a proxy, allow for the largest upload. Administration shows the last 30 server upload errors
  since startup, including storage failures.
- `updates.check` asks GitHub every three hours whether a newer release exists, and the
  administration screen says so. `false` turns it off. **Check now** in *Administration → Instance*
  asks once, whatever the setting.
- **Update now** in *Administration → Instance* installs the latest GitHub release for a standalone
  Linux, macOS or Windows binary. The running account needs write access to the binary directory.
  **Automatic updates** on the same screen installs a new release after a check; it needs
  `updates.check`. The deprecated `updates.automatic` applies until the switch is first set.
  Installation [checks the release's signature](#check-a-release) and checksum, keeps the old binary as
  `<binary>.previous`, and restarts the server. If a release migrated the database, restore the pre-migration snapshot before
  running an older binary. For Docker, pull the new image and recreate the container instead.

**Unexpected errors** are written to the server's log. The message people and agents see has a
reference, such as `E-1798582392959768` (`U-` for uploads). Search the log for it.

**The database must be on local disk.** SQLite corrupts on network filesystems (NFS, SMB) and in
cloud-synchronised folders (Dropbox, iCloud Drive, OneDrive, Google Drive). To keep a copy
elsewhere, use `snapshots.replica`.

Only the account that runs Campfire can read the database. If the file's permissions allow other
users, the next start removes that.

To move the data to another directory, enter it in *Administration → Instance*. The database,
and the snapshots if they are in the data directory, are copied there, the configuration file is
updated, and the server restarts. The old files are kept until you delete them. In the container
image, mount a different volume instead.

**Deleting uploads doesn't shrink `campfire.db`.** Campfire uses the space again for new uploads
and records. To give it back to the disk, do one of these, both of which write a compact copy:

- Move the data to another directory as above, then delete the old files.
- Stop the server, run `campfire snapshot`, then `campfire restore <snapshot>` with the path it
  printed, and start the server. Nobody has to sign in again. Then delete
  `campfire.db.replaced-<time>`, the old database.

Leave room for the copy, and for the new snapshot. Snapshots keep a deleted upload until they are
rotated out.

## Backup and restore

- **Snapshots** are taken every `snapshots.interval` into `snapshots.dir`, and the newest
  `snapshots.keep` are kept. A snapshot contains a `.db` file for records and, when there are
  uploads, a matching `.db.media` directory. **Keep both together** when copying a snapshot.
  Older single-file snapshots still work. Unchanged files share space through hard links where
  the filesystem supports them. Otherwise each snapshot needs its own copy. Never edit files
  inside a snapshot: changing a linked file affects every snapshot that shares it.
  If a media export fails, Campfire keeps the records and available files, reports the missing
  IDs and keeps the newest partial snapshot alongside the complete ones. The next complete
  snapshot clears the partial one. Check available disk space and take a new snapshot.
- **Replica.** Set `snapshots.replica` to a directory, ideally a mount of another machine, and the
  write-ahead log is copied there within a second of each write, by
  [Litestream](https://litestream.io) running inside the server. You can then restore to any moment
  in the last `interval × keep` (3.5 days by default), even if the machine is lost.
- **Move an instance** under *Administration → Backup and restore*. Create a snapshot on the
  source and select **Export ZIP**. Keep the ZIP private. It contains accounts, credentials,
  integration secrets and media. On the new installation, create a temporary administrator,
  sign in and choose **Import snapshot…**. Select the ZIP as downloaded or an older single-file
  `.db` backup. Only import backups from a trusted source. Campfire checks the records and
  media and offers to restore. Cancel to keep the imported snapshot without changing live data.
  Confirm to replace the destination data, then sign in with an account from the source.
  Server configuration, other snapshots and replica history stay on their respective servers.
  Allow the full upload size at your proxy. A ZIP needs twice its size in free disk space while it is
  imported. Campfire refuses an import that would leave less than 256MB free.
- **Restore a snapshot** in *Administration → Backup and restore*. Select **Verify files** to check
  the records and media contents without changing live data. **Restore** checks the snapshot,
  lists missing or damaged files and asks you to type `RESTORE`. Campfire prepares the replacement
  alongside the live database, so leave enough space for both. It restarts the service and keeps
  the old database beside the new one as `campfire.db.replaced-<time>`. These copies are outside
  snapshot rotation. Remove them when no longer needed.
  Everyone signs in again with their credentials from the snapshot. Browser restore invalidates
  access tokens, invitations and password reset links. Create fresh ones as needed.
- **Restore from the command line** if the server is down or you need a point in time from
  the replica. Stop the server, run `campfire restore <snapshot>` or
  `campfire restore -at "2026-10-03 14:05"` (`-at latest` for the newest), then start it.
  If media is missing or damaged,
  a normal snapshot restore stops before replacing the database. To recover the records and
  remaining files, run `campfire restore -allow-missing-media <snapshot>`. The command reports
  the IDs it could not recover. It still requires a valid records database.
- **Integrity.** Records are checked at startup and every hour. If they are corrupt at startup, the
  server doesn't start and names the snapshot to restore. Uploads are read in parts, 256MB an hour,
  so the check stays quick however many there are. Problems are written to the log.
  `campfire check` checks the whole database at once.

## Upgrading

Replace the binary, or pull the image, and restart. [`CHANGELOG.md`](CHANGELOG.md) lists what each
release changes. Image tags are the version (`0.18.1`), its minor (`0.18`) and `latest`; from v1,
also its major (`1`).

A newer binary migrates an older database when it opens it. It first takes a snapshot,
`before-migration-<time>.db` in the snapshot directory, which is never pruned. There is no
downgrade: an older binary refuses a migrated file and names that snapshot, which
`campfire restore` with the older binary brings back, losing what changed since.

Versions follow [Semantic Versioning](https://semver.org). From v1, a release that isn't a major
one keeps databases, snapshots, the configuration file, command line, MCP tools and permalinks compatible; see
[CONTRIBUTING.md](CONTRIBUTING.md#releases).

## Agents (MCP)

The server includes an MCP server at `/mcp`, on the same address as the app. It is off by default;
while off, `/mcp` is not served. Access tokens also work for the HTTP API, whether MCP is on or off.

1. Set `"mcp": { "enabled": true }` and restart. The log says
   `agent interface (MCP) on /mcp, authenticated by access token`.
2. Each person issues a token under their profile's *Settings → Access tokens*. The dialog shows the
   command that adds it to Claude Code.

An agent acts as the person who issued the token, with their permissions. Tokens can be revoked
there at any time, and an administrator can revoke any token. Connecting other clients, and what
an agent can and can't do: the *Agents (MCP)* section of the [docs](internal/web/src/docs.md).
Scripts have the same limits; the docs' *HTTP API* section has examples.

## Pull requests

A pull request whose title starts or ends with an item's identifier (`DEV-12: fix it`,
`[DEV-12] fix it`, `fix it DEV-12`) is listed on that item, with its state. Campfire reads them from
GitHub (and GitHub Enterprise), GitLab, Forgejo and Gitea, private repositories included.

1. **Make a read-only token** on the forge. It sees what its user sees, so a bot account limited to
   a few repositories limits Campfire to those.
   - GitHub: a fine-grained token that can read pull requests, or a classic one with `repo`.
   - GitLab: a personal, group or project token with `read_api`.
   - Forgejo or Gitea: `read:repository` and `read:user`.
2. **Add it** in *Administration → Integrations*: pick the forge (GitHub, GitLab, Codeberg, or a
   self-hosted one by address) and give the token. Campfire reads the last 90 days of pull requests;
   *Sync* does it again. A pull request that names a ticket you create later is linked at the next such
   read.
3. **Choose how it stays current.** GitHub and GitLab can be polled: Campfire checks every 5 minutes
   by default, and nothing is set up on the forge. A check asks each repository only for what changed,
   and once a day it reads the 90 days again. Otherwise, and always for Forgejo and Gitea, the
   forge sends a webhook: add the address and secret the screen shows, with Pull request events
   (Merge request events on GitLab). A webhook needs the forge to reach Campfire, and GitHub can't
   send one for a personal account.

Tokens and webhook secrets are stored in the database, so snapshots contain them.

## Behind a proxy

The app updates live over server-sent events on `/api/stream`. Behind a proxy:

1. **Turn response buffering off** for `/api/stream`. The server sends `X-Accel-Buffering: no`,
   which nginx honours; other proxies need it configured.
2. **Set the idle read timeout above 20 seconds**, the heartbeat interval.
3. **Allow one open connection per active browser tab**, plus headroom. The default limit of 1024
   file descriptors gets tight at a few hundred.
4. **Pass on the client's address** in `X-Forwarded-For`. Campfire uses the last address in it to
   limit wrong passwords per address. Without it, everyone behind the proxy shares one limit, and
   someone else's guesses can block a person who signs in from a new browser.
5. **Allow large uploads.** The nginx example allows 512 MB per request, enough for the default
   video limit of 500 MB. Raise `client_max_body_size` if you import larger snapshots or increase
   the upload limits.

```nginx
location /api/stream {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_cache off;
    proxy_read_timeout 1h;
}

location / {
    client_max_body_size 512m;
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

Campfire doesn't serve TLS itself. Terminate it at the proxy and set `X-Forwarded-Proto`, so the
session cookie is marked `Secure`. The server compresses its own responses.

## Contributing

```
npm run dev
```

With Go 1.27 and Node 22.13+ installed, this installs missing or outdated packages, builds the current
checkout and prints a local board URL and login. Each run gets a free port and a fresh sample
team. Ctrl+C removes the temporary binary and data. Restart to pick up code changes.

See [Contributing](CONTRIBUTING.md#readme-previews) to regenerate README images.

To build a standalone binary, run `./build.sh`.

`build.sh` installs the packages in `package-lock.json` if they aren't already, compiles the Svelte
client into `internal/web/app`, then builds the binary that embeds it. Node is needed for the client only. `./build.sh release <version>` builds every released platform
into `dist/`.

- `go test ./...` tests the server.
- `npm test` runs all `*.test.js` files under `internal/web/src`, including the shared CSQL corpus.
- `npx playwright test` drives the built binary in a browser.
- `npm run lint` runs [ast-grep](https://ast-grep.github.io) with the rules in `lint/`. It fails on
  any comment in Go, JS, Svelte, CSS, HTML, SQL, shell, YAML and Dockerfile files. Directives and
  tool config are allowed (`//go:embed`, `svelte-ignore`, `eslint-disable`, a shebang), and so is a
  comment on the line after an `ast-grep-ignore` comment.
- `npm run vulnerabilities` lists the known vulnerabilities in the client's packages (`npm audit`) and in
  the Go server, its modules and the installed Go version (`govulncheck`). It needs a network connection.

`npm ci` points git at `.githooks`: a commit runs gofmt, the comment lint, vet and the unit tests,
except for a change to words alone. A commit message that credits Claude as a co-author is rejected.
`--no-verify` skips these checks once.

A schema change appends an entry to `migrations` in `internal/store/store.go`. `migrations[i]` takes
a file from schema version i+1 to i+2. Entries are append-only: one that has shipped is never edited.
Before adding one, copy `schema.sql` to `testdata/v<from version>.sql`, then change `schema.sql` to
match. The queries to update are in `internal/store`. Two other packages name tables and columns:
`internal/csql` compiles filters to conditions on items, and `internal/backup` moves files in and
out of snapshots.

| Path | What is there |
|---|---|
| `main.go`, `backup.go`, `restarts.go`, `restart_*.go` | The command: serve, init, check, snapshot, restore, version, and the restart after an update. |
| `internal/store` | The schema, migrations, event names and every query the application runs. One SQLite file behind a single writer and a read pool. |
| `internal/csql` | CSQL, the filter language: parser, printer and compiler to SQL. `testdata/corpus.json` is what it and the client's parser must both say. |
| `internal/core` | The application. Every operation exists here once, behind one permission check and one validation. |
| `internal/api` | The HTTP interface described by [`api/openapi.yaml`](api/openapi.yaml), plus the event stream. |
| `internal/mcp` | The agent interface: a second interface over the same operations. |
| `internal/forge` | Pull requests read from GitHub, GitLab, Forgejo and Gitea. |
| `internal/web` | The client: Svelte, built by Vite into `app/`, embedded and served by the server. Each build empties `app/` and copies `static/` into it. |
| `internal/auth`, `internal/backup`, `internal/config`, `internal/stream`, `internal/updates` | Credentials, snapshots and the replica, the configuration file, the live-update hub, and the release check. |
| `e2e` | The Playwright suite. It runs the real binary against a throwaway data directory. |
| `lint`, `sgconfig.yml` | The ast-grep rules `npm run lint` checks, and their configuration. |
| `.changes` | Release notes: unreleased change files, and one file per release. |

### Finding a change

| Task | Start here | Focused check |
|---|---|---|
| HTTP or MCP operation | Search the OpenAPI `operationId` (e.g. `createItem`) in `internal/api/routes.go`, `internal/mcp/tools.go` and the client’s `lib/api.js`. Follow the handler to `core`. | `go test ./api ./internal/api ./internal/mcp` |
| Permission or item behaviour | `internal/core/perm.go` and the operation in `items.go`, `lifecycle.go` or `bulk.go`. `Service.write` sends notifications after commit. | `go test ./internal/core` |
| Database change | Follow the migration steps above. Reproduce one starting version with the subtest on the right. | `go test ./internal/store -run 'TestEveryPastVersionMigrates/v7$'` |
| Filter syntax | Add a case to `internal/csql/testdata/corpus.json`. Error offsets are UTF-8 bytes. The client’s `spanOf` converts them to browser offsets. | `go test ./internal/csql ./internal/core` and `npm test` |

Client paths below are relative to [internal/web/src](internal/web/src).

- `App.svelte` boots the session and selects a screen in `routes/`. Navigation and team context
  live in `lib/router.svelte.js` and `lib/state.svelte.js`. For live refreshes follow
  `lib/stream.svelte.js` to `onNotify` subscribers and `lib/catalog.svelte.js`.
- Each Administration tab in `routes/admin/` loads its own data with `liveData` and lists the
  changes that refresh it. Tabs stay mounted while closed, so drafts are component state.
- `lib/api.js` handles HTTP and caching. For item and comment writes use `mediaWrites` in
  `lib/uploads.svelte.js` so drafts, retries and unused files are handled.
- The board and backlog share loading, filtering and selection in `lib/listing.svelte.js`, paging in
  `lib/pages.js`, and dragging in `lib/drag.svelte.js`. The ticket page and the preview share comments
  and history in `lib/activity.js`.
- Reusable controls live in `components/`, modal bodies in `dialogs/`. `main.js` loads fonts,
  then `base.css` for tokens and shared controls, `board.css` for columns, cards and dragging
  on the board and backlog, then `style.css` for other screens, animations and overrides.
  Theme colours are in `internal/core/themes.json`, which the server and the client share, and the
  server writes the reader's into the page. The in-app guide is `docs.md`.
- `lib/lazy.js` loads parts that most visits don't need: the guide, Administration, the gallery and
  2FA setup. It also handles a tab left open over an update, whose parts are gone from the server.
- Run one unit file with `node --test internal/web/src/lib/api.test.js`. For a browser flow
  use a title from `e2e/campfire.spec.js`, e.g. `npx playwright test -g 'a new ticket lands'`.

[`SPEC.md`](SPEC.md) fixes behaviour and [`DESIGN.md`](DESIGN.md) the rules of appearance.
[CONTRIBUTING.md](CONTRIBUTING.md) covers change files and releases.

## License

Copyright (C) 2026 33313

Campfire is free software: you can redistribute it and/or modify it under the terms of the GNU
Affero General Public License, version 3 or (at your option) any later version. It comes with no
warranty. If you run a modified Campfire for others over a network, offer them its source. See
[`LICENSE`](LICENSE).

The sign-in page and the last section of the documentation link to the source. A modified Campfire
run for others complies by pointing [`internal/web/src/routes/SignIn.svelte`](internal/web/src/routes/SignIn.svelte)
and the *Source code* section of [`internal/web/src/docs.md`](internal/web/src/docs.md) at its own.

The bundled IBM Plex and Source Serif 4 fonts are under the SIL Open Font License 1.1; see
[`internal/web/static/fonts/OFL.txt`](internal/web/static/fonts/OFL.txt). The wordmark and
the README images use Manrope, which has the same license; the font itself is not bundled.
