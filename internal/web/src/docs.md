## Overview

Campfire tracks a team's work on a kanban board. This page covers the basics first, then everyday
use, then connecting your own tools.

| Term | Meaning |
|---|---|
| Team | A group of people with its own board, backlog, work states and saved views. You can be in several. |
| Ticket | One piece of work: a title, a description, an assignee, a priority and a state. |
| Bucket | A milestone that groups tickets from any team, such as *Release 1.0*. |
| Item | A ticket or a bucket. Both have an identifier and move through work states. |
| Work state | A stage of work, such as *To Do* or *In Review*. Each team sets its own. |
| Board | The team's work in progress, one column per work state. |
| Backlog | New work, not yet accepted. |
| Identifier | An item's permanent ID, such as `SOL-42`: the team's short code and a number. |

## Getting started

1. **Pick or create a team.** Click the team name at the top of the sidebar to switch teams. An
   instance administrator can create one with **New team** in the same menu; otherwise, an
   administrator adds you to teams.
2. **Create a ticket.** Click **Create** in the top right corner of the page, type a title and click
   **Create**. Tick **Mark as accepted** to put it straight on the board. Otherwise it lands in the
   backlog, and you accept it later: open it and click **State** to pick a column.
3. **Move it along.** Drag the card from column to column on the board until it reaches *Done*.

## Tickets

### Creating

**Create**, in the top right corner of the page, opens the form. Only the title is required.

| Field | Notes |
|---|---|
| Title | Up to 300 characters. |
| Description | Markdown, images and videos. See [Text formatting](#text-formatting). |
| Priority | `P1` (highest) to `P4`. Default `P3`. |
| Planned end | Optional due date. |
| Assignee | One person, or nobody. **(Me!)** assigns it to you. |
| Bucket | (Optional) The [Bucket](#buckets) it belongs to. Click the box for the list; type to narrow it by identifier or title. The ones you pick most come first. |
| Labels | Free text. Enter adds a label; Backspace in the empty box removes the last one. |
| Relations | (Optional) Pick a kind and search by title or identifier. Click a match or select it with the arrow keys and press Enter. See *Comments, history and relations* below. |
| Mark as accepted | Puts the ticket on the board instead of in the backlog. |

### Editing

- **Click a card** to open it in the preview beside the board, and edit any field there.
- **Click the identifier** in the preview to open the full page, where every field is edited the
  same way. Click the title or the description to change it; Enter saves the title, and the save
  button below each saves it. Each item also has its own
  link: Campfire's address, a slash and the identifier, such as
  `https://campfire.example.com/SOL-42`. Open or share it to go straight to the item.
- **Actual start** is set when an item first leaves the backlog. **Actual end** is set when it is
  done or rejected, and cleared if it moves back.

### Comments, history and relations

- **Comments** use Markdown. Anyone signed in can comment on any item.
- **History** lists every change to the item: who, when, and the old and new value.
- An item with many comments or changes opens with the newest. **Load older** brings in the rest.
- **Relations** link two items: *blocks* or *blocked by*, *follows up* or *followed up by*,
  *duplicates* or *duplicated by*, and *relates to*. Each shows on both items, the right way round,
  and in the preview. They are for reference and don't block any move.
- **Pull requests** show when your instance is connected to GitHub, GitLab, Codeberg, Forgejo or Gitea. Start or end a pull request's
  title with the identifier, as in `DEV-12: fix it` or `fix it [DEV-12]`, and it is listed on the
  item and in the preview with its state: open, draft, merged or closed. Rename it to link a different ticket. It
  never moves the ticket for you.

### Clone and split

- **Clone** opens the create form with the ticket's priority, assignee, bucket and labels. Enter a
  title and a description, change anything else, and create. The new ticket isn't related to the
  original.
- **Split** shows the ticket beside a copy of it, and both can be edited. **Split** saves the
  changes to the ticket and creates the copy, marked as a follow-up of the original. Nothing is
  saved until then.

## Buckets

A bucket is a milestone. Create one with **Create** → **Bucket**. It has an icon and an optional
colour, picked together from one field, and its tickets show both on their cards. An instance
administrator chooses which icons and colours are offered under **Administration** → *Appearance*,
may allow any hex colour, and may add icon sets of the instance's own: SVGs
uploaded under a prefix, offered as `prefix.name`. Only their stroked shapes are kept.

- **Add a ticket** by setting the ticket's *Bucket* field. A bucket takes tickets from any team.
- **The bucket's page** lists its tickets by team, with progress as finished over total (`37 / 50`).
  Done and rejected tickets count as finished.
- **Buckets** in the sidebar lists the buckets your team takes part in, the ones it owns, or every
  bucket. Rejected buckets, and buckets done for more than three days, are left out unless
  **Show finished** is on. The *Bucket* field and the search suggestions leave them out too; a
  filter or a link still reaches them. The search box finds buckets by title, description or
  identifier.
- A bucket has its own state. It doesn't complete when its tickets do.
- Buckets are not shown on the board. In the backlog they are hidden unless **Show buckets** is on.
- To close a bucket without finishing it, reject it as *cancelled*. Only an instance administrator
  can delete one. Its tickets stay, without a bucket.

## Board and backlog

Each team defines its work states in **Team settings**. Four of them have a role:

| Role | Example | Meaning |
|---|---|---|
| default | Backlog | New items land here. These make up the backlog. |
| accepted | To Do | Agreed, not started. |
| final | Done | Finished. |
| rejected | Rejected | Won't be done. Needs a reason: *cancelled* or *duplicate*. |

The **board** shows every state except default and rejected. The **backlog** lists the default state
as a table. Rejected items appear in neither; find them with a filter or by identifier.

A long column on the board loads more cards as you scroll down.

### Moving cards

- **Drag** a card to another column, or within one to reorder it. A line shows where it will land.
  Hold it near the edge of the screen to scroll. Escape cancels.
- **Drag** a row in the backlog to reorder it.
- **Without a mouse,** reach a card or row with Tab and press Alt+↑ or Alt+↓ (Option on a Mac) to
  move it one place. A selection moves together. To change its state, open the card menu with the
  menu key.
- Any item can move to any state at any time. The log records every move.
- Items done for more than three days are hidden unless **Show old done** is on.

### Selecting cards

- **Ctrl-click** (**⌘-click** on a Mac) selects cards; dragging one moves them all. In the backlog,
  use the checkboxes.
- The **selection bar** replaces the filter bar and changes every selected item at once: *Move to…*,
  *Reject…*, *Assignee*, *Priority* and *Bucket*. The selection stays once a change goes through,
  minus any that left the screen, so the next change can follow. To empty a field, choose
  *Remove assignee* or *Remove from bucket*. *Clear* ends the selection.

### Card menu

**Right-click** a card, or a row in the backlog, for the same actions. One outside the selection is
selected first.

| Action | Does |
|---|---|
| Move to, Assignee, Priority, Bucket | Opens a list of values; a click applies one. For one card, its current value is marked. |
| Reject… | Asks for a reason, then rejects. |
| Clone, Split… | See *Clone and split* under [Tickets](#tickets). One ticket only. |
| Open | Opens the full page. One ticket only. |

## Text formatting

Descriptions and comments are written in Markdown ([CommonMark](https://commonmark.org) with
GitHub's extensions) and can include pictures. Click a description to edit it; Escape discards
the edit.

### Inline

| Type | Result |
|---|---|
| `**bold**` | **bold** |
| `*italic*` | *italic* |
| `~~strikethrough~~` | ~~strikethrough~~ |
| `` `code` `` | `code` |
| `[text](https://example.com)` | [text](https://example.com) |
| `https://example.com` | https://example.com |
| An identifier, such as `SOL-42` | A link to that item |

### Blocks

| Type | Result |
|---|---|
| `# Title`, `## Title`, `### Title` | Headings, three levels |
| `- item` or `1. item` | Bulleted or numbered list |
| `- [ ] to do` and `- [x] done` | Task list |
| `> text` | Quote |
| ```` ``` ```` on the lines before and after | Code block |
| `\| a \| b \|` rows, with `\|---\|---\|` under the first | Table |

- A line break you type is kept.
- HTML is shown as plain text.
- Identifiers inside code are not linked.

### Media

- **Paste** or **drop** a file into a description or comment. Saving starts the upload and
  stores a link such as `![demo](/SOL-42/media/demo.webm)`. Keep the tab open. You can hide
  the progress panel or retry a failed upload without submitting the text again.
- **Gallery** on a ticket, bucket or preview lists uploads, including files from comments.
  Choose a replacement file for an incomplete upload. The saved links continue to work.
  Editors can also upload directly. The default limits are 10 MB per PNG, JPEG, GIF or WebP
  and 500 MB per MP4 or WebM. Download the file if the browser cannot play its codec.
- Removing the last reference offers to delete the file. **Keep files** leaves it under
  **Unused**. Only the uploader and instance administrators can delete a file. Deleting a
  referenced file leaves its links in place. Copies in retained backups are preserved.
- **Account → Unassigned media** lists older uploads without an item. External media stays
  linked and is never loaded automatically.

## Filtering

The filter bar narrows the board and the backlog. Each **chip** filters one field: *Assignee*,
*State*, *Label*, *Bucket*, *Priority*, and more under *+ More*. Click a value to cycle it through
`[+]` (must match), `[−]` (must not match) and off. The filter applies when the list closes; Escape
cancels.

Chips write a query in **CSQL**, Campfire's query language. **`</>`** shows the query, where you can
also type one: Tab takes a suggestion, Enter runs it, and errors are underlined. **?** beside the box
shows a summary.

The search box in the header is a shortcut for `text ~`, with matches shown as you type.

### Fields

| Field | Values | Operators |
|---|---|---|
| `assignee`, `reporter` | a username; `me`; `none` (assignee only) | `=` `!=` `in` `not in` |
| `label` | a label; `none` | `=` `!=` `in` `not in` |
| `bucket` | an identifier such as `SOL-6`, or a title in quotes; `none` | `=` `!=` `in` `not in` |
| `priority` | `1` to `4`, or `P1` to `P4`; 1 is highest | `=` `!=` `in` `not in` `<` `<=` `>` `>=` |
| `state` | a work state's name, in any team | `=` `!=` `in` `not in` |
| `team` | a short code or a team's name | `=` `!=` `in` `not in` |
| `kind` | `ticket` or `bucket` | `=` `!=` `in` `not in` |
| `created`, `started`, `completed`, `due` | a day: `2026-09-01`, `today`, `-7d`, `+2w`; `none` (not `created`) | `=` `!=` `<` `<=` `>` `>=` |
| `text` | a phrase, searched in titles and descriptions | `~` contains, `!~` does not |

### Syntax

- Combine conditions with `and`, `or`, `not` and parentheses. `and` binds tighter than `or`.
- `in (a, b)` matches any of the values; `not in (a, b)` matches none of them.
- `!=` means `not =`, so `assignee != marta` includes unassigned items.
- `label = a and label = b` needs both labels.
- Quote values with spaces: `state = "In Review"`. Field names and keywords ignore case.
- Days are whole days in your time zone. `created >= -7d` is the last seven days and today. A
  relative day stays relative in a saved view.
- `text` ignores case in every language.
- `#12` refers to a label, user, bucket, team or state by its ID.
- A query has at most 1,000 conditions, counting each value in a list.

### Examples

| Query | Finds |
|---|---|
| `assignee in (marta, me) and state != Done` | Open work of yours and Marta's |
| `label = api or label = none` | Labelled *api*, or not labelled |
| `due < today and completed = none` | Overdue work |
| `bucket = SOL-6 and not priority = 4` | The milestone's work, except P4 |
| `created >= -7d and kind = ticket` | Tickets from the last week |
| `text ~ "boiler"` | Anything that mentions the boiler |

## Saved views

A **view** is a saved filter. Views are listed under *Views* in the sidebar of the team that owns
them. Click a view to turn it on or off.

- Every view that is on, and the filter bar, are combined with `and`. *All off* turns them all off.
- **Save as view** saves the current filter. **+** beside *Views* starts an empty one.
- **Pin** a view to the board, the backlog, or both. Turning it on elsewhere opens the board, or
  the backlog if pinned only there.
- **⋯** beside a view, or a right-click, edits or deletes it. Anyone in the team can, and the change
  applies to everyone.
- A view marked **!** refers to something since deleted. That condition matches nothing until the
  view is edited.

## Keyboard and mouse

Press **Ctrl+K** (**⌘K** on macOS) to open the quick menu. It opens pages, tickets and buckets,
or starts a new item in the current team. Use the arrow keys to choose a result and Enter to open it.

| Where | Input | Does |
|---|---|---|
| Anywhere | Escape | Closes the top dialog, menu or list; cancels a drag |
| A dialog | Enter in a single-line box | Presses the main button |
| A dialog | A click outside | Closes it, unless you changed something |
| A card or backlog row | Click, or Enter | Opens it in the preview, or closes it |
| A card, backlog row or work state | Alt+↑ / Alt+↓ | Moves it one place up or down |
| A card | Ctrl-click / ⌘-click | Adds it to or removes it from the selection |
| The board or backlog | Escape, or a click on empty space | Clears the selection |
| A card or backlog row | Right-click, or the menu key | Opens the card menu |
| The card menu | → / ← | Opens a submenu / goes back |
| A backlog row | Double-click | Opens the item |
| A view | **⋯**, right-click, or the menu key | *Edit…* and *Delete…* |
| The search box | ↑ ↓, Enter | Picks a match and opens it; Enter with none picked searches |
| The query box | Tab, ↑ ↓, Enter | Takes a suggestion, moves between them, runs the query |
| A filter chip's list | ↑ ↓, Space, Enter | Moves, cycles a value, applies |
| Labels | Enter, Backspace, ↑ ↓ | Adds a label, removes the last, picks a suggestion |
| The preview's title | Enter, Escape | Saves, discards |
| The preview's description | Click, then Escape | Edits, discards |

## Activity log

**Log** in the sidebar lists every change in your team, newest first: who changed which field, from
what to what. Filter by *Actor*, *Field* or *Item*. Turn on *Agent* to see only changes made
with a token. An item's own changes are on its
*History* tab. **Export** copies every row that matches the filters as tab-separated text, or saves
`campfire-log.tsv` when there are more than 5,000.

The board updates live as others work. The flame at the top of the sidebar shows the connection: lit
while connected, dimming while disconnected. After a disconnect the board catches up on its own.

## Teams and accounts

### Roles

| Role | Can |
|---|---|
| Member | Create and edit items in their teams; comment on any item. |
| Team administrator | Also manage the team: members, work states, name, picture and description. |
| Instance administrator | Also create and deactivate accounts, create teams, send invitations and password resets, reset 2FA, manage backups, see when a newer release is out, connect forges, choose which bucket icons and colours are offered, set the browser tab's title and icon under *Appearance*, and read the log of every team. |

Your role can differ from team to team.

### Your account

Click your name at the foot of the sidebar to open your profile: picture, contact and bio. The
contact is any text that tells people how to reach you, such as an email address or a chat username.
Everyone signed in can read your profile; only you and instance administrators see whether you use
2FA. Its **Settings** opens *Account*: your password, 2FA (an authenticator app code at sign-in) and
access tokens. Each 2FA code works once. To sign in again right away, wait for the next one. Changing
your password signs you out in other browsers and ends any unused password reset links. Access
tokens keep working.

To turn on 2FA, scan the QR code with an authenticator app, or type in the secret below it, and enter
the 2FA code the app shows.

Campfire then shows ten recovery codes, once. Each one signs you in once in place of a 2FA code, so
keep them somewhere you can reach without your authenticator app. *Account* shows how many are left.
**New recovery codes** replaces them with a new set, and also creates the first set if you turned on
2FA before Campfire had recovery codes.

### Locked out

| You have lost | What to do |
|---|---|
| Your authenticator app | Enter a recovery code instead of the 2FA code. Then turn 2FA off under *Account* and set it up again. |
| The app and the recovery codes | Ask an instance administrator to select **Reset 2FA** next to your name in *Administration → People*. You then sign in with only your password. |
| Your password | Ask an instance administrator for a reset link. It sets a new password and signs you in. With 2FA on, you also need a 2FA code or a recovery code. If you have lost those too, they reset 2FA first and then send the link. |
| Nothing, but sign-in says *too many attempts* | Wait 15 minutes, or use a browser you have signed in with before: other people's wrong guesses don't block it. A reset link also gets you in. |
| Access to the only administrator account | On the machine Campfire runs on, run `campfire reset-account <username>`. It prints a new password and turns 2FA off. |

**Reset 2FA** and `reset-account` sign the person out everywhere and end their unused password reset
links. Access tokens keep working. Each reset is in the log of all teams.

### When someone leaves

Accounts can't be deleted. An instance administrator selects **Deactivate** next to the name in
*Administration → People* instead. The person is signed out everywhere and can't sign in. Their access
tokens are revoked, and invitations and reset links they created or were sent stop working. Their
tickets, comments and history stay, but they can't be assigned to anything new or added to a team.

**Show deactivated** lists these accounts again. **Reactivate** lets the person sign in with the same
password. They then need new access tokens.

### Team settings

**Team** in the sidebar opens the team's page: its members and recent activity. Team administrators
can change the picture and description on that page. **Settings** has *Work states*, *Members*,
*Identity* and *Archive*. Under *Identity* you can change the name and see the permanent short code.
Members see the same screens without the controls.

Drag a work state to change its place on the board. A new one starts after your last state for work in
progress.

An archived team is hidden from the team switcher. Its tickets and buckets stay and can be edited, but
new ones are refused until an instance administrator restores the team.

The sidebar follows the team of what is open: opening another team's ticket switches Board and
Backlog to that team. A fresh page load starts on the team you last had open.

## Agents (MCP)

Campfire has a built-in [MCP](https://modelcontextprotocol.io) server, so an AI agent such as Claude
Code can read and update your tickets. The agent acts as you, with your permissions.

### Connect an agent

1. **Enable it.** An instance administrator sets `"mcp": { "enabled": true }` in `campfire.json`
   and restarts Campfire. The server is then at `/mcp` on the same address as the app.
2. **Issue a token.** Open your profile, then **Settings** → **Access tokens** → **Issue a token**.
   Name it after where it will be used, such as *laptop*. The token is shown once.
3. **Add it to the agent.** The token dialog shows the command for Claude Code:

```sh
claude mcp add --scope user --transport http campfire \
  https://campfire.example.com/mcp --header "Authorization: Bearer <token>"
```

Other clients take the same address and header as JSON:

```json
{
  "mcpServers": {
    "campfire": {
      "type": "http",
      "url": "https://campfire.example.com/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

A client that only supports stdio can connect through a bridge:

```sh
npx -y mcp-remote https://campfire.example.com/mcp --header "Authorization: Bearer <token>"
```

### What an agent can do

| Area | Tools |
|---|---|
| Items | `create_item`, `update_item`, `move_item`, `rank_item`, `clone_item`, `split_item`, `bulk_edit_items` |
| Reading | `get_board`, `get_backlog`, `list_items`, `get_item`, `lookup_item`, `list_buckets`, `get_bucket_contents`, `get_item_impact` |
| Labels and relations | `add_label`, `remove_label`, `list_labels`, `add_relation`, `remove_relation` |
| Comments | `add_comment`, `update_comment`, `list_comments` |
| Saved views | `list_saved_views`, `create_saved_view`, `update_saved_view`, `delete_saved_view` |
| Teams and people | `list_teams`, `get_team`, `list_work_states`, `list_team_members`, `list_users` |
| Changes | `get_log` |

An agent can't create accounts, change teams or membership, delete items, manage backups or issue
tokens.

- `update_item` takes the `version` the agent read. If someone has changed the item since, the edit is
  refused instead of overwriting theirs.
- `list_comments` returns 50 comments at a time and says when there are more. With `newest` it starts
  from the latest.
- `get_log` with `after` returns everything since the last change the agent saw, oldest first.
- Each tool says whether it only reads or can replace or remove something, so your client can ask you
  first.

### Tracking agent changes

Every change an agent makes is logged under your name and the token's, as *marta (agent: laptop)*.
A script's changes are marked the same way. The *Agent* chip in **Log** shows only these changes.
Revoke a token in **Settings** at any time; an instance administrator can revoke any token.

## HTTP API

The app itself runs on a JSON API under `/api`, and your own scripts and services can use it too.
The full definition is [`api/openapi.yaml`](https://github.com/33313/campfire/blob/main/api/openapi.yaml)
(OpenAPI 3.1).

### Authentication

Send an access token with every request. Open your profile, then **Settings** → **Access tokens** →
**Issue a token**. It works whether MCP is on or off, and you can revoke it at any time.

```sh
curl https://campfire.example.com/api/teams -H "Authorization: Bearer $TOKEN"
```

A script acts as you, and can do what [an agent can do](#agents-mcp) and nothing else: the
operations marked `x-agent: true` in the definition. Other requests are refused with 403, and a wrong
or revoked token with 401.

### Examples

Create a ticket in team 1:

```sh
curl https://campfire.example.com/api/items \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"kind": "ticket", "teamId": 1, "title": "Renew the certificate", "priority": 2}'
```

List unfinished P1 items with a CSQL query:

```sh
curl -G https://campfire.example.com/api/items \
  -H "Authorization: Bearer $TOKEN" \
  --data-urlencode 'csql=priority = 1 and completed = none'
```

### Common endpoints

| Request | Does |
|---|---|
| `GET /api/teams` | Lists teams |
| `GET /api/teams/{id}/board` | A team's board |
| `GET /api/teams/{id}/backlog` | A team's backlog |
| `GET /api/items?csql=…` | Items matching a query |
| `GET /api/lookup/{identifier}` | An item by identifier, such as `SOL-42` |
| `POST /api/items` | Creates a ticket or a bucket |
| `PATCH /api/items/{id}` | Edits an item's fields |
| `POST /api/items/{id}/move` | Moves an item to a work state: `{"stateId": 4}` |
| `POST /api/items/{id}/comments` | Adds a comment |
| `GET /api/log?team=1` | A team's activity log, newest first |

Any release can change this API, so check the change log before you update Campfire.

A refused request returns a 4xx or 5xx status and an error body. `code` is for programs, such as
`invalid`, `forbidden`, `not_found` or `conflict`; `message` is for people.

```json
{ "error": { "code": "forbidden", "message": "…" } }
```

## Source code

Campfire is free software under the GNU Affero General Public License, version 3. Its source is at
[github.com/33313/campfire](https://github.com/33313/campfire).
