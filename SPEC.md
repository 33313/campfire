# Campfire — Architectural Specification

**Version:** 1.1

This document defines product behaviour and implementation requirements. [DESIGN.md](DESIGN.md)
defines appearance. If the two disagree, this specification takes precedence.

## Conventions

- **WILL** and **WILL NOT** describe product behaviour.
- **MUST** and **MUST NOT** specify implementation requirements.
- **MAY** marks optional behaviour or data.
- Define Campfire-specific terms in [§2](#2-definitions).

## 1. Purpose

Campfire is a free, self-hosted work tracker. Each team shares a kanban board.

## 2. Definitions

| Term | Definition |
|---|---|
| Agent | A program acting on a user's behalf. |
| Access token | A revocable credential for an agent or script, which acts as the user who issued it. |
| Backlog | A team's default-state view. The web client shows tickets by default. |
| Board | A team's work grouped by accepted, intermediate and final states. The web client shows tickets. |
| Bucket | A milestone that can group tickets from multiple teams. |
| CSQL | Campfire Simple Query Language, used for [filtering](#92-filtering). |
| Event | An audit log entry recording a change and its actor. |
| Icon | A glyph that identifies a bucket visually. |
| Identifier | An item's permanent name, e.g. `SOL-42`. |
| Instance | One running copy of Campfire and its data. |
| Item | A ticket or a bucket. |
| Label | An instance-wide, free-text tag. |
| Local instance | An instance accessed on the machine running it. |
| Media | Images and videos uploaded to an item, including through its comments. |
| Rank | An item's position within a work state. |
| Relation | A directed link between two items. |
| Remote instance | An instance accessed over a network. |
| Saved view | A named CSQL query owned by one team. |
| Short code | A team's unique, immutable prefix. |
| State role | A work state's lifecycle meaning: `default`, `accepted`, `rejected` or `final`. |
| Team | A group with a short code, members, work states and ownership of items. |
| Terminal state | A state with the `final` or `rejected` role. |
| Ticket | A unit of work. |
| Work state | A stage in a team's workflow. |

## 3. Scope

### 3.1 In scope

- [x] Accounts, authentication, teams and permissions
- [x] Tickets, buckets, labels, relations, comments, media and pull request links
- [x] Per-team work states, transitions and manual ordering
- [x] Cloning, splitting, bulk moves and bulk edits
- [x] CSQL filters and saved views
- [x] Audit log and live updates
- [x] Agent access over the Model Context Protocol (MCP)
- [x] Backup and restore
- [ ] Inbox (watchers, tags)
- [ ] Sprints, iterations and time tracking
- [ ] Custom fields
- [ ] External authentication (SSO, OIDC or LDAP)
- [ ] Instance-wide read-only access, public or authenticated
- [ ] Import from other trackers
- [ ] Audit log retention and archival management

### 3.2 Out of scope

- Nested buckets, subtasks and ticket types
- Restricting board or item visibility by team
- Offline editing with later synchronisation
- Native desktop or mobile clients
- Per-column ticket limits
- General API rate limits. Sign-in attempts are limited separately.

## 4. Entities

`User`, `Team`, `Item`, `WorkState`, `Label`, `Relation`, `SavedView` and `Event` are the core
entities. A board is a view of one team's work. Tickets and buckets share `Item`, distinguished
by `kind`. A saved view has its own identity, name and owning team.

## 5. Accounts, teams and permissions

### 5.1 Accounts

The first account becomes an instance administrator. Afterwards, only instance administrators
can create accounts or issue invitations and password resets. No operation requires email delivery.

Accounts require a password and a unique username. A contact, an avatar and TOTP two-factor
authentication are optional. The contact is free text that every user can read, and two accounts can
have the same one. Only instance administrators can see whether another user has two-factor
authentication on.

The server limits failed sign-ins per account within 15 minutes: 10 from one network address and 50
from all addresses together. Neither count MUST affect a browser that has been signed in to the
account since its password was last set. That browser has its own limit of 10, so a stranger's
guesses can't lock it out. Known and unknown usernames have the same limits. Signing in and
completing a password reset clear the counts they were blocked by. Where a signed-in user has to
confirm their password, wrong ones are limited to 10 in 15 minutes per session, apart from sign-in.

Setting a password ends every outstanding reset link for that account in the same transaction.
A 2FA code MUST work only once. Accepting one also retires the codes before it. A code sent with a
wrong password stays usable, and the answer doesn't say whether it was used.

Using a reset link sets the password, ends the account's sessions and signs in, all in one
transaction. With 2FA on it MUST also take a 2FA or recovery code. A missing or refused code changes
nothing and leaves the link usable. Attempts with a code are limited per link, apart from sign-in.
Until the reset is done, the link's holder learns only that it is a reset link and whether a code is
needed, never the username. An invitation also signs in. Either replaces the session the browser had.

Turning on 2FA issues ten recovery codes, shown once and stored hashed. Each works once at sign-in
in place of a 2FA code, under the same attempt limit. The user can replace the set with their
password. While 2FA is on, changing the secret, turning it off and replacing the codes MUST require
the password. The codes end with the 2FA secret they were issued for.

An instance administrator can turn off another user's 2FA. Anyone with access to the host can do so
from the command line, which also sets a new password and needs no further proof of identity. Both
end the user's browser sessions and reset links: a link alone would be enough to take over an
account without 2FA. Record every reset in the audit log, with the administrator as actor or as done
from the command line.

Instance administrators can deactivate any account but their own, and reactivate it. Deactivating
MUST end the account's sessions, revoke its access tokens, and delete the invitations and reset links
it created or was sent, in one transaction. Every later write by that user is refused. Their work,
history, assignments and team membership stay visible. A deactivated user can't be assigned to
another item, added to a team or sent a reset link. Reactivating restores neither tokens nor links.
There MUST always be an active instance administrator. Accounts can't be deleted.

Everything that checks or sets a password shares one limit on how many are hashed at once. The rest
wait their turn for up to 5 seconds, shared fairly between network addresses, and are then asked to
try again. Known and unknown usernames MUST get the same treatment. Hashing happens outside write
transactions. What was checked before it is checked again in the transaction.

### 5.2 Roles

Every authenticated user can read boards and items and comment on any item, including outside
their teams. Only the author can edit a comment. The author or an instance administrator can
delete it.

| Role | Additional permissions |
|---|---|
| Member | Create and edit items and saved views in their teams. |
| Team administrator | Member permissions plus management of the team's membership, name, picture, description and work states. |
| Instance administrator | Team administrator permissions everywhere. Manage accounts, create and archive teams, reassign buckets, delete items, read the global log and manage instance settings, integrations and backups. Set the browser tab title and icon and manage bucket appearance. |

A user MAY belong to multiple teams with a different role in each.

The client asks before an action that the person may not be able to undo, or that changes what
someone can access. The question names the action and what it applies to, says what will happen, and
says whether it can be undone. Other actions happen at once.

### 5.3 Teams

Each team has a name, short code, members and [work states](#7-work-states-and-lifecycle).
The name and short code MUST each be unique. The short code MUST remain unchanged after creation.
A picture and description are optional. Team and work state names have at most 60 characters.

An archived team keeps its items, which can still be edited, and accepts no new ones.

## 6. Items

### 6.1 Fields

| Field | Rule |
|---|---|
| Identifier | Permanent [permalink](#63-identifiers). |
| Title | Required. |
| Description and comments | Markdown with [media](#66-media). HTML is displayed as text. |
| Reporter | Creating user; immutable. |
| Assignee | At most one user; initially empty unless specified. |
| Priority | `P1`–`P4`, default `P3`. |
| Icon and colour | [Buckets](#62-buckets) only. |
| Bucket | At most one per ticket. |
| Work state | One of the owning team's states. |
| Planned end | Optional. There is no planned start. |
| Actual start and end | Set by [state transitions](#73-transitions). |
| Labels and relations | Zero or more of each. |
| Rank | [Manual order](#93-ordering) within the state. |

### 6.2 Buckets

A bucket accepts tickets from any team and cannot belong to another bucket. Its assignee is
called the owner. Its contents are grouped by team. Progress counts tickets in terminal states
against the total and separately counts tickets outside the default and terminal states. The
bucket and its tickets change state independently.

Each bucket has an editable icon with a default and an optional colour. Neither affects filtering
or behaviour. Built-in keys MAY be added but MUST NOT be renamed or removed.

Instance administrators choose which icon groups and palette colours to offer and whether to
allow custom `#rrggbb` colours. Hidden keys remain valid. A custom colour below 3:1 contrast
against the card surface triggers a warning and can still be selected.

Administrators can add, hide and remove SVG icon sets. Custom keys use `prefix.name`, with an
administrator-selected prefix and a name from the filename. Built-in keys contain no dot.
The server MUST reconstruct icons from allowed stroked shapes and geometry attributes. It skips
metadata and non-drawing elements and rejects explicit fills and unsupported drawing elements.
Removing a set preserves stored keys. Missing icons use the default.

### 6.3 Identifiers

`<short code>-<number>` identifies an item at `/<identifier>`, e.g. `/SOL-42`. Each team shares
one counter across tickets and buckets. The prefix identifies the creating team. Read current
ownership from the stored team field.

Tickets stay with their creating team. An instance administrator can reassign a bucket without
changing its identifier.

### 6.4 Bucket membership

Anyone who can edit a ticket can assign it to any bucket or remove it. An administrator of the
bucket's team can also remove another team's ticket from that bucket. This exception permits
removal only. Record the change on the ticket.

The client uses the ordinary state picker to reject a bucket, with `cancelled` preselected.
Hard deletion is restricted to instance administrators. The client confirms deletion with counts
of affected tickets and teams. Deleting a bucket keeps its tickets and removes them from it.

### 6.5 Cloning, splitting and bulk edits

Cloning and splitting require ticket-edit permission. Each new ticket gets its own identifier,
reporter and creation event. Comments, history, planned and actual dates, and existing relations
are excluded from the copy.

**Clone in the web client.** Open a create form prefilled with priority, assignee, bucket and
labels. Title, description and relations start empty. A relation to the source is created only
if the user adds one. The ticket is created on submission and can be marked accepted in the form.

**Clone through HTTP or MCP.** `POST /api/items/{id}/clone` and the `clone_item` tool immediately
create a ticket in the default state. This operation copies the title and description as well as
priority, assignee, bucket and labels. Add a relation to the source separately if needed.

**Split in the web client.** Show the source and a new draft prefilled with its title, description,
priority, assignee, bucket and labels. Both sides are editable, including relations. Save source
edits before creating the new ticket in the default state. The new ticket `follows up` the source
and includes any additional draft relations. Source edits can remain saved if creation fails.

**Split through HTTP or MCP.** Create one ticket in the default state per supplied title. Each
copies the source description, priority, assignee, bucket and labels, `follows up` the source
and `relates to` its siblings. The same transaction can reject the source as `cancelled`.

A bulk edit applies one state, assignee, priority or bucket to at most 500 items. Assignee and
bucket can be cleared. In the client, nothing is chosen when a bulk edit dialog opens, clearing is a
choice of its own, and the edit can't be applied until a value is chosen. A rejection reason and note
apply to the whole selection. Each edit uses the single-item operation, checks permissions
independently and logs changes as that operation normally does. Report refusals individually and
continue with the other items.

### 6.6 Media

Every ticket and bucket has a gallery. Authenticated users can view and download its files.
Editors can upload directly or through descriptions. Anyone who can comment can attach media
to a comment. List each upload once with its filename, type, size, uploader and date. Show one
link per referencing item, including other items. Selecting an inline image opens the gallery
with that image selected.

- Use `/<identifier>/media/<filename>` and Markdown such as `![demo](/SOL-42/media/demo.webm)`.
  Assign safe, distinct names within the item. Never reuse an address, even after deletion.
  Copying a reference, cloning or splitting leaves ownership with the original item.
- Preserve existing `/api/images/<id>` links and uploader attribution. Include legacy images
  in each referencing gallery. Uploaders and instance administrators can manage unreferenced
  legacy files. Migration MUST NOT discard files or rewrite history.
- Accept PNG, JPEG, GIF, WebP, MP4 and WebM. Validate content and size on the server.
  `images.maxMB` defaults to 10. `videos.maxMB` defaults to 500. Zero disables the corresponding
  uploads. Display external media as links without fetching it. Preload video metadata for inline
  previews. Use native playback with controls and no autoplay. Offer downloads in the gallery.
- Paste and drop insert references at the caret. For new items, defer transfer until submission.
  Save the item and its text independently of upload completion. Show pending files, progress
  and failures. Allow retry without duplicating an item, comment or file or overwriting newer edits.
  An incomplete upload can be replaced at the same URL with another supported image or video of
  the same kind. Recovery of previously published media verifies the original bytes.
  Distinguish connection failures from server failures. Direct users to an administrator for server
  errors and show administrators actionable diagnostics without exposing sensitive data.
- Store media in bounded chunks in the live database. Support byte ranges. Upload and download
  memory MUST be bounded independently of file size. Publish complete files atomically, reclaim
  abandoned transfers and keep ordinary edits available during transfers.
- Removing a reference keeps the file. After a successful edit or comment deletion that removes
  the last references, offer one confirmation listing all newly unused files the user can delete.
  Recheck references and permissions before bulk deletion. The gallery also lists unused files.
- Only the uploader or an instance administrator can delete a file. Warn about remaining
  references before explicit deletion. Preserve referencing text and indicate missing media.
  Deleted files MUST no longer be served. Retained backups keep their historical contents.
- Log publication and deletion on the item and notify live clients. Do not log transfer progress.

## 7. Work states and lifecycle

### 7.1 Definition

Each team orders its own states. Exactly one state MUST hold each role. Any number of intermediate
states may have no role. A new state goes after the last accepted or intermediate one. Adding, moving
or deleting a state numbers the team's states from 1 without gaps.

| Role | Meaning |
|---|---|
| `default` | Backlog. |
| `accepted` | Agreed work awaiting execution. |
| `rejected` | Terminal: work declined. |
| `final` | Terminal: work completed. |

### 7.2 Board and backlog

The board shows states other than `default` and `rejected` and hides items whose actual end in
`final` is more than three days old unless all completed items are requested. The backlog shows
the `default` state. The web client adds `kind = ticket` to the board query and to the backlog
query unless buckets are enabled there. HTTP and MCP callers can pass their own kind filter.

The board opens with the first 100 cards of each column and loads the rest as the reader scrolls or
drags towards them. The backlog opens with the first 100 rows and loads the rest on request. On both,
a refresh, filter change or move keeps what is already loaded and the scroll position. If a page
cursor has expired, the client reloads the list once and continues.

Rejected items remain accessible through the general item query and permalinks.

### 7.3 Transitions

- New items enter `default` unless marked accepted at creation.
- An editor can move an item to any of its team's states at any time.
- Rejection requires `cancelled` or `duplicate` and permits a note. Add a `duplicates` relation
  separately to record which item it duplicates.
- Set actual start once, on first leaving `default` or on creation in `accepted`.
- Set actual end on a move to a terminal state or a change to an existing rejection. Clear it
  on return to a nonterminal state.

## 8. Labels and relations

### 8.1 Labels

Users create instance-wide labels by typing them. Labels are filterable and appear in item
details. Board cards omit them.

### 8.2 Relations

Store each relation once and display it from both ends. The following types are fixed:

| Forward | Inverse |
|---|---|
| blocks | blocked by |
| follows up | followed up by |
| duplicates | duplicated by |
| relates to | relates to |

Relations can cross teams and item kinds. Users can add them from either end. Relations supplied
at item creation MUST be written in the same transaction. Relations never restrict transitions.

### 8.3 Pull requests

Instance administrators can connect GitHub, Forgejo, Gitea and GitLab using an access token and
either scheduled polling or a webhook with an instance-generated secret. Reject deliveries from
unconfigured forges. Disconnecting a forge preserves existing links.

For accessible repositories, match item identifiers at either end of a pull request title. An
identifier can be bare, square-bracketed or parenthesized. Retitling updates automatic links.
Show open, draft, merged or closed status.

A poll reads each repository from the newest pull request already read there, by the forge's clock, so
downtime, a failed poll or a different clock misses nothing. GitHub repositories without changes MUST
NOT count against its rate limit. Read the last 90 days when a repository is new, once a day and on
request.

Item editors can add and remove manual HTTP(S) links. These survive title changes. Check status
only on supported public forges or configured connections. If unavailable, keep the link with
unknown status. Never fetch an unrecognised, unconfigured host.

Pull request changes trigger live updates without changing item state or writing audit events.

## 9. Views, filtering and ordering

### 9.1 Views

The [board and backlog](#72-board-and-backlog) support temporary multi-selection for
[bulk edits](#65-cloning-splitting-and-bulk-edits). Item details include comments and history.
Bucket details also include contents and progress.

The browser tab names the open screen or item before the instance's title. Going back or forward
returns to the scroll position, and on the board and backlog to the same filter and loaded items.

Item details and previews open with the newest 200 comments, oldest first, and the newest 100
history entries, newest first. Older ones load on request, without moving what the reader is looking
at. The tabs show the total of each. A refresh keeps the entries already loaded.

The bucket index defaults to participation: buckets the team owns or that contain its tickets.
It can also show owned buckets or the whole instance. By default, exclude rejected buckets and
those completed more than three days ago. The same exclusions apply to pickers and suggestions,
except for an item's current bucket. The full index, filters, permalinks and agent queries retain
access to those buckets.

### 9.2 Filtering

Filter chips, raw text, saved views and agents use CSQL. For example:

```text
assignee in (marta, me) and (bucket = SOL-6 or label = roses) and not priority = 4
```

| Field | Values | Operators |
|---|---|---|
| `assignee`, `reporter` | Username or `me` (the reader); `none` for assignee. | `=` `!=` `in` `not in` |
| `label` | Name or `none`. | `=` `!=` `in` `not in` |
| `bucket` | Identifier, unique quoted title or `none`. | `=` `!=` `in` `not in` |
| `priority` | `1`–`4` or `P1`–`P4`. | `=` `!=` `in` `not in` `<` `<=` `>` `>=` |
| `state` | State name across teams. | `=` `!=` `in` `not in` |
| `team` | Short code or name. | `=` `!=` `in` `not in` |
| `kind` | `ticket` or `bucket`. | `=` `!=` `in` `not in` |
| `created`, `started`, `completed`, `due` | Day or `none` except for `created`. | `=` `!=` `<` `<=` `>` `>=` |
| `text` | Phrase in the title or description. | `~` (contains) `!~` |

- Combine conditions with `and`, `or`, `not` and parentheses. `and` binds more tightly than
  `or`. `in` matches any listed value. `!=` negates equality, so `assignee != marta` includes
  unassigned items. Joining label equalities with `and` requires every named label.
- Field names and keywords are case-insensitive. Values may be quoted. `#12` refers to a user,
  label, bucket, team or state by ID.
- Usernames, labels, team names and short codes, and state names MUST NOT equal `and`, `or`,
  `not`, `in`, `none`, `me` or `today` in any case.
- Compare whole days in the reader's time zone, defaulting to UTC for agents. Accept dates
  (`2026-09-01`), `today` and relative dates (`-7d`, `+2w`). Saved relative dates stay relative.
- `text` ignores case in every script, not only ASCII. Search suggestions MUST fold titles and
  descriptions the same way.
- Refuse a query with more than 1,000 conditions, counting each value in a list, or with `not` and
  `(` nested more than 100 deep. A query and its saved views together have at most 5,000 conditions.
- CSQL excludes sorting, functions and traversal of relations.

The client parses locally for suggestions and errors. The server parses and resolves names on
application, reporting the span of an unknown name. Both parsers MUST pass the same corpus with
identical results, error messages and spans.

Typing a raw CSQL draft does not apply the filter. The board and backlog's title and description
search fetches suggestions as the user types and applies a text filter on submission without a
selected suggestion. Cancel superseded filter requests and ignore stale responses. A rejected
query leaves the last accepted query active.

Cache suggestions for users, labels, buckets, states and teams. Invalidate affected lists on
changes and all lists on stream reset or rejection of a suggested name. Refresh on next use.
Cached values MUST NOT determine query results.

### 9.3 Ordering

Dragging orders items within a board column or backlog. Dropping into a different board column
also changes the item's state. Assign the moved item a lexical rank between its neighbours.
Use `0-9A-Za-z`, binary collation and a unique `(state_id, rank)` pair. Retry rank conflicts.

Adding an item at either end MUST NOT lengthen ranks. When a rank would exceed 24 characters,
rewrite the state's ranks in the same order. This does not change item versions or the log. Refuse
page cursors issued before a rewrite.

### 9.4 Saved views

Each saved view belongs to one team. Members of that team can create, edit and delete it.
Any authenticated user can apply it. Ownership determines listing scope; queries can match other
teams. Names are unique within a team and sorted case-insensitively.

Views can be pinned to the board, backlog, both or neither. The server combines active stored
queries and the current filter with `and`, resolving `me` for the reader.

Store canonical references to labels, users, buckets and teams by ID, with a row per reference.
Preserve references after deletion of their targets. Show missing references as `#id`. An
equality against a deleted target matches nothing, and negation still applies. Retain labels
referenced by saved views during cleanup.
Deleting a view removes it permanently. Log creation, rename, query changes, pinning and deletion.

## 10. Audit log

One append-only event log supplies item history, team logs and the instance-wide administrator
log. Record the actor, time, affected entity and, where applicable, item, owning team, changed
field, old value and new value.

Log item creation and edits, transitions, comments, labels, relations, bucket membership, saved
views, media publication and deletion, and administrative changes. [Pull request changes](#83-pull-requests)
and a new [order](#93-ordering) within a state are excluded.

Events MUST NOT be edited or deleted. Filter on columns only. Paginate by monotonic sequence
number, which also serves as the [live update cursor](#122-resume). Commit order MUST preserve
sequence order: once a cursor is visible, no earlier event can become visible later.

## 11. API contract

The versioned [OpenAPI document](api/openapi.yaml) defines the internal HTTP API. The client
and server may change together. [Release compatibility](CONTRIBUTING.md#releases) covers
permalinks, media URLs, forge webhook addresses, `/mcp` and `/api/stream`.

[§12](#12-live-updates) defines the live stream separately.

Log every unexpected failure once, for the app and for agents, with the route pattern or tool, the
user's ID and the cause. Do not log refusals or requests the client abandoned. MUST NOT log request
bodies, query strings, paths, passwords, tokens or cookies. Show people a reference that is also in
the log line. Conflict and size errors name the field or the limit in plain words.

## 12. Live updates

### 12.1 Transport

Use same-origin server-sent events at `/api/stream`, authenticated by the session cookie.

### 12.2 Resume

The client opens the stream at sign-in and fetches page data through HTTP. The server subscribes
to live notifications before replaying history. On reconnect, resume from the last event
sequence number. Send an explicit reset if the cursor is more than 2,000 sequence numbers behind
or if the live subscriber's queue overflows. On reset, mark suggestion lists stale and schedule
refreshes for subscribers.

### 12.3 Payloads

Send the event kind, sequence number and, where applicable, the name of the changed field, the
identifiers of the item and its bucket, and the team ID. Omit entity contents. Filter both live
and replayed notifications. Authenticated users can receive events with a team ID. Events without
a team ID are administrator-only. Before sending, recheck the session and administrator status, at
most once per second per connection. Close the stream when its session has ended, at the latest on
the next heartbeat.

Pull request changes are live notifications with no sequence number. They are omitted from replay
and appear on the next fetch of the affected items if a client missed the notification.

A new order within a state is a live notification too, with no sequence number and no log entry. It
also carries the item's version, so that a screen already showing that version, such as the one the
card was dragged on, doesn't refresh. The board and backlog refresh after reconnecting.

For instance events, the field is the setting that changed. Snapshots, update checks, forge syncs,
upload errors and instance themes are announced to administrators as `instance.status`, with no
sequence number. Clients refresh this data after reconnecting.

### 12.4 Client refresh

- Screens MUST work without the stream. Fetch state through the HTTP API.
- Debounce refreshes and add jitter to reconnect attempts.
- Screens select which notifications trigger a refresh, including changes to referenced items
  from other teams.
- While hidden, defer refreshes and combine them on return. Close the stream after the configured
  grace period (one minute by default) and resume from the cursor when visible.
- Use content-based ETags for JSON GET responses and reuse the body on `304`. Compress eligible
  JSON responses when the client accepts gzip.
- When the session has ended, replace the screen with sign-in. Afterwards the same user returns to
  the same screen, with unsaved text, and the requests that were refused are sent again. For another
  user, load the page afresh.
- A revisited screen MAY display in-memory data while refreshing immediately. Clear cached data
  when the account changes.

### 12.5 Operational requirements

Document proxy buffering, idle timeouts and connection limits. Disable response buffering, allow
one connection per active tab and set idle read timeouts above the 20-second heartbeat interval.

## 13. Deployment and storage

### 13.1 Delivery

Ship one executable with the web client embedded, also available as a container image. Local
and shared installations use the same features, configuration and SQLite storage.
Snapshots can include a separate media directory.
Deployment is single-node, without failover or rolling upgrades.

Every page MUST have a content security policy that runs only the client's own script files, never
inline scripts or event handlers, and no response can be shown in a frame. Files that people upload
are served with a stricter policy that runs no scripts.

The executable defaults to loopback and the operating system's data directory. Other bind
addresses and data locations require configuration. Document that network filesystems and
cloud-synchronised folders are unsupported for the live database.

### 13.2 Implementation rules

- Require SQLite 3.37 or later for `STRICT` tables and `RETURNING`. Keep relational data in
  tables, including join tables for labels.
- Enforce invariants with atomic statements, constraints or versioned compare-and-swap with
  retry. Never rely on a separate read followed by an unconditional write.
- Increment and return the creating team's counter in the item insertion transaction. Allocate
  one number per item. Enforce uniqueness on `(origin_team_id, number)`. Never use `max + 1`,
  separate database sequences or reserved ranges.
- Generate timestamps in the application as 64-bit epoch microseconds.
- Normalise case-insensitive keys in the application and enforce uniqueness on stored normalised
  columns within the appropriate scope.
- Persist sessions and sign-in counters. Business rules MUST survive restarts without relying on
  process-local locks, caches or live notifications.
- Perform routine record cleanup lazily on writes. Scheduled maintenance, backups and integration
  polling run in the server process.
- Use keyset pagination for unbounded lists. Require measurements before introducing sharding,
  read replicas, a separate cache or a job queue.

### 13.3 Durability, backup and recovery

- Take consistent online snapshots by default without blocking normal writes or requiring an
  external tool. Verify each snapshot and retain the configured count in the configured directory.
  The interval is configurable. Keep the newest partial export in addition to the configured
  count until the next complete snapshot. Distinguish a quick check of records and file sizes
  from an on-demand check of media contents.
- Store item text, accounts, teams and other application records in one `.db` file. A snapshot
  with media has a matching `.db.media` directory. Copy both together. Use hard links for unchanged
  files where supported and copy the bytes otherwise. Each snapshot can be restored using its own
  files after other snapshots are pruned. Incomplete uploads are never restored as complete.
- Verify media integrity before restoring. Report missing or damaged files separately. Allow
  explicit recovery of application records and available media even when some files are lost.
  Never replace the live database with an unverified restore. Preserve support for older snapshots.
- Before migration, take a separate snapshot exempt from scheduled pruning. Refuse databases
  newer than the running binary.
- Optional continuous replication to `snapshots.replica` supports point-in-time recovery within
  retention. It runs in process and is disabled by default.
- Instance administrators can download one snapshot with its media as a standalone ZIP and
  import it or an older single-file backup on another instance. Stream large files. Refuse an
  import the disk has no room for. Check schema compatibility, records and media before offering
  restore. Import alone leaves live data intact.
- Instance administrators can verify or restore a listed snapshot from the browser. Confirm
  the recovery point and any missing files before replacing data. Prepare and validate the
  restored database separately, keep the previous database and restart the service. Invalidate
  browser sessions, one-time links and access tokens on browser restore.
- Provide a restore command for snapshots and replicas. Exercise restore in continuous integration.
- Check the integrity of records at startup and periodically. Refuse startup on corruption. Read
  uploads periodically in parts of a fixed size, so no check grows with them. Report recovery
  instructions with the latest snapshot when available.

## 14. Agents and scripts

Agents use MCP and scripts use the HTTP API. Both authenticate with an access token and have the same
limits.

### 14.1 Relationship to the HTTP API

Each tool MUST map to a documented OpenAPI operation marked `x-agent: true`. The MCP and HTTP
handlers call the same core service operations for validation and permissions. Tools MUST NOT
access storage directly. Return the operation's response without inline avatars. Preserve media
references in descriptions and comments. HTTP lists of items leave descriptions empty because the
client doesn't show them; the tools return them.

Mark each tool as read-only, destructive or idempotent. A tool is destructive when it replaces or
removes something. Send compact JSON. Every reply says what happened: a list is never `null`, and a
missing bucket is an error. An edit that names the version it was based on is refused if the item has
changed since. `list_comments` returns a JSON array; when there are more comments, a second text block
says how many and how to get them.

### 14.2 Transport and authentication

Serve stateless JSON-RPC requests over HTTP POST at `/mcp` on the same origin and process as the
client. Authenticate each request with an access token, sent as a bearer token.

The HTTP API takes a session cookie or an access token. A request that carries an access token MUST
be handled as that token's, even with a session cookie, and refused if the token is unknown or
revoked. A bearer value that doesn't have the form of an access token is ignored, because a proxy may
add its own.

Users issue and revoke their own named tokens. Instance administrators can revoke any token.
Store the token hash, name, creation time and last use. Resolve the user's current permissions
on each call. Revocation MUST take effect on the next call.

### 14.3 What is exposed

Over the HTTP API, an access token MUST work only for operations marked `x-agent: true`, so an agent
and a script can do the same things. They can:

- Read teams, members, users, work states, labels, boards, backlogs, buckets, items, impact and logs.
- Create, edit, move and rank items; clone and split tickets; apply bulk edits.
- Manage bucket membership, labels, relations and saved views.
- Read, write and edit comments.

Normal log permissions apply, including the administrator restriction on the global log.
No token exposes account, team or token administration, bucket reassignment, deletion of items
or comments, backup or restore.

### 14.4 Attribution

Record the user as actor. Store the access token ID in a separate event column that is empty
for session actions. The log can filter to agent actions, which include those of scripts. History
shows the token name alongside the user.

### 14.5 Live updates

MCP is request and response only, and access tokens don't open the live stream. Agents and scripts
read the audit log forward from their last sequence number.

### 14.6 Enabling and defaults

`mcp.enabled` defaults to false. While disabled, the server MUST NOT expose the MCP endpoint.
Access tokens work for the HTTP API either way.
