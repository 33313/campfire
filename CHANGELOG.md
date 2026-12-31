# Changelog

Every release of Campfire, newest first. Versions follow [Semantic Versioning](https://semver.org).

This file is generated from `.changes/`; edit the release's file there, then run
`npm run changie -- merge`.

## v1.12.2 - 2026-12-31

### Fixed

- Item suggestions and saved filters do less work. Filters and saved views agree on the date when a search crosses midnight.

## v1.12.1 - 2026-12-30

### Fixed

- The bucket list, gallery, saved views and profiles load faster on larger instances.

## v1.12.0 - 2026-12-30

### Added

- You can edit and delete comments in the ticket preview, and it shows which comments were edited.

### Changed

- *Reject* goes straight to the reason, and dialogs that change tickets say what will happen instead of "1 event".
- Campfire now asks before you revoke an access token, delete a work state, add or remove a team member, change someone's role or reactivate an account. Every confirmation says what will happen and whether it can be undone.

### Fixed

- Clicking outside a dialog no longer discards what you typed in it, and a form the server refuses stays open with your text. Enter submits a dialog, except in a box for several lines.
- A checkbox now shows when it has keyboard focus. Screen readers are told about errors and confirmations, and about which filter, menu entry or suggestion is on.
- Dates look the same everywhere, and "yesterday" now means the previous calendar day in your time zone.
- The OpenAPI description lists the fields in requests, responses and live notifications.
- The guide and account page explain relation search, log filters, team settings and saved view permissions. The nginx example allows larger uploads.

### Security

- Releases are now signed. Update now and automatic updates refuse a release without a valid signature, and the README explains how to check a download yourself. Versions up to v1.10.0 still update as before.

## v1.11.0 - 2026-12-30

### Added

- Agents are told when an item has more comments than they received, and can ask for the newest ones first.
- Instance administrators can deactivate an account under Administration, People. The person is locked out at once, and their work and history stay. The account can be reactivated later.
- Preview and reorder without a mouse: backlog rows take keyboard focus, Enter opens the preview, and Alt+Up or Alt+Down moves a card, backlog row or work state.
- Saved views have a visible button in the sidebar to edit or delete them.
- Agent tokens are now access tokens, and scripts can use them for the HTTP API, whether MCP is on or off. A token acts as its user, with the same limits as an agent.
- Setting up 2FA shows a QR code to scan with an authenticator app. The secret is still shown as text.

### Changed

- The browser tab names the page or ticket you have open, before the title set under Administration.
- The board, the backlog and the app's other lists load without the items' descriptions, which they don't show. Agents still get descriptions in lists.
- Checking GitHub and GitLab for pull requests asks only for what changed, so many repositories no longer use up GitHub's hourly limit. After downtime or a failed check, the next one catches up.
- Agent tools: an edit can be refused if the item changed since the agent read it, the log can be read forward from the last change seen, every tool is marked as read-only or destructive, and replies are shorter and say what happened.
- A contact field replaces email: any text that tells people how to reach you, and two people can use the same one. Existing addresses are kept as contacts. Only instance administrators see whether someone else uses 2FA, in the app and through the agent tools.
- The first visit downloads less: the guide, Administration, the gallery and 2FA setup load when they are needed. Browsers keep the app's files between visits, and still get a new version on the next load after an update.
- The HTTP API's instance appearance uses "color" in every field name: `colorMode` and `hiddenColors` replace `colourMode` and `hiddenColours`. Settings are kept.

### Fixed

- Archived teams no longer accept new tickets or buckets, and a planned end must be a date that exists. Team and work state names are limited to 60 characters. Longer names that already exist keep working.
- Dropping a row on the backlog keeps the rows you had loaded and your place in the list. A long backlog now also updates live after you load more of it, instead of asking you to refresh.
- Dragging a row near the top or bottom of the backlog starts scrolling as early as it does on the board.
- Startup mistakes no longer look like lost data. A data path can contain `#`, `?` or `%`, a `-config` file that doesn't exist stops Campfire instead of starting it on the defaults, options work before or after the command's arguments, and a crash while saving the configuration file no longer damages it. If your data path already contains `#` or `?`, Campfire says at the next start where to move the database.
- Pressing Escape during a drag on the backlog keeps the rows selected, as it does on the board.
- Text filters ignore case in every language, as search suggestions do. A filter that is too long or too deeply nested is refused with a message that says so.
- Links to tickets work for team codes that start with a digit, such as 3DX.
- Going back to the board or backlog from a ticket returns to the same filter, loaded rows and scroll position, and a ticket opened from the backlog no longer reloads the whole app.
- Signing out, or a session that expires or is ended elsewhere, now stops live updates for it. The app then asks you to sign in and returns you to the same screen, with unsaved text.
- A new card order on the board or backlog appears for everyone viewing it, without a reload.
- In team settings, a new work state starts next to the states for work in progress, and a state can be dragged to the end. Members see the settings without controls they can't use.
- The list of snapshots opens quickly however many there are and however large they get. Each one is checked once in the background, and again if its files change. The integrity check at startup and every hour no longer slows down with uploads: it checks the records and reads uploads 256MB an hour. `campfire check` still checks everything.
- A bucket's page lists all of its tickets. It used to stop at 500 without saying so.
- The search and filters on the Buckets page cover every bucket, not only the ones already loaded, and the search also looks in descriptions.
- Two items show "relates to" once, even when it was added from both. Adding a label twice, removing one that isn't there, or archiving a team that is already archived no longer adds a line to the log, and a team or user that doesn't exist is reported as missing.
- Campfire stops and restarts right away when someone has it open in a browser. It used to wait 5 seconds, also for updates and restores. Saves in progress still finish, and open tabs reconnect by themselves.
- The audit log now records rotated webhook secrets, theme changes, snapshot actions, data moves and installed updates.
- The Buckets and Log pages reload only for changes that affect what they show, and switching filters quickly no longer leaves an earlier filter's results on screen.
- Exporting the log includes every row that matches the filters, not only the ones on screen. Exports of more than 5,000 rows are saved as a file instead of copied.
- Lists of people, profile pictures and the account count include everyone on instances with more than 200 accounts. The assignee, owner and actor lists can be searched.
- Pages open in your theme from the start. With any theme other than the default, the default colors used to show for a moment on every load, also on the sign-in page.
- Small text is easier to read. In the built-in themes, every text color now has a contrast of at least 4.5:1 on a panel, where hints, labels and placeholders in the default theme had as little as 1.8:1.

### Security

- Wrong passwords from a stranger no longer keep you out of your account. The limit counts per network address, and a browser you have signed in with before has its own.
- Changing your password, turning off 2FA and creating recovery codes now limit wrong passwords, so someone at a browser left signed in can't keep guessing.
- Only the account that runs Campfire can read the database file. It used to be readable by every user of the machine if the data folder was. A snapshot import that doesn't fit on the disk is refused before it uploads.
- Pages are sent with a content security policy, so a script injected through user content doesn't run, and other sites can't show Campfire inside a frame.

## v1.10.0 - 2026-12-29

### Added

- 2FA now comes with recovery codes, instance administrators can reset another user's 2FA, and `campfire reset-account` gets someone who is locked out back in. If you already use 2FA, create your recovery codes under Account.

### Fixed

- Deleting a bucket that still has tickets works. The tickets stay, without a bucket.
- "Copied" appears only when the text reached the clipboard. Copying also works over plain HTTP, and if the browser refuses, the text is shown selected so you can copy it yourself.
- Ticket sort keys no longer grow with every ticket added, which made lists larger and slower. Existing databases are converted on the first start and keep their order.
- Keyboard focus stays out of the page behind an open dialog and returns to where you were when it closes, and screen readers announce each dialog's name.
- The Administration page loads only the open tab's data and no longer reloads after unrelated changes, and a role or theme change the server refuses goes back to the real value.
- The board shows every card in a column. It used to stop at the first 100, with no way to reach the rest.
- Unexpected server errors are written to the log with a reference that the error message also shows. Conflict messages name the field in plain words, and a request over the size limit says so and gives the limit.
- A password reset link works with 2FA on and signs you in, and its page no longer asks for a username. An old link says so when you open it, and a link also opens in a browser that is signed in.
- All comments and history on a ticket or bucket can be reached, and the tabs count them all. The newest comments used to be hidden after the first 200, and history stopped at 100 entries.
- Changing the assignee or bucket of several tickets at once no longer starts with clearing it already chosen. Nothing is applied until you pick a value.

### Security

- A flood of sign-in attempts can no longer use up the server's memory, and creating an account or changing a password no longer makes other people's saves wait.
- Changing or resetting a password now ends the account's unused password reset links, and a 2FA code works only once.

## v1.9.2 - 2026-12-29

### Fixed

- Markdown links around external images keep their destination and show the image description.

## v1.9.1 - 2026-12-29

### Fixed

- Snapshots work again on Windows when the database path starts with a drive letter.

## v1.9.0 - 2026-12-29

### Changed

- The ticket and bucket pages show their fields in a box on the right. Dates and actions share one line under the title, Reject and Delete have icons, and the description uses the full width of its column. Edit and Delete sit under each comment, and the Comment button is available once there is text.

## v1.8.0 - 2026-12-28

### Added

- Tickets and buckets have image and video galleries. Uploads run after saving and can be retried. Snapshots store records in a .db file and uploads in a matching .db.media directory. Keep both together when copying backups.
- Instance administrators can verify and restore snapshots in the browser. Restoring keeps the previous database, signs everyone out and invalidates agent tokens, invitations and password reset links.
- Instance administrators can export a snapshot with its media as a ZIP and import it on another server. Import also accepts older single-file snapshots and checks records and media before offering to restore.

### Changed

- Campfire has a new logo in the sidebar, on the sign-in page, while loading and as the default tab icon.

### Fixed

- Cloning a ticket through HTTP or MCP leaves its relations empty, matching the web client.
- Track media references for team codes starting with digits. Keep only the newest partial backup alongside complete snapshots and distinguish quick checks from file verification.

## v1.7.0 - 2026-12-17

### Added

- The split form shows relations on both sides. Relations added to or removed from the ticket are saved on Split, and the new ticket is created with its follow-up relation plus any you add.
- Backlog rows can be dragged to reorder them. Dragging a selected row moves the whole selection.
- Administration → Instance has a Check now button that asks GitHub for the latest release at once, even when updates.check is off. The API gains POST /api/instance/updates/check.

### Changed

- The clone form no longer explains what it copies, and the split form's new side is headed New ticket. An empty description reads No description.
- A toast leaves the way it arrived, sliding down. Messages close after 4 seconds instead of 6; errors stay 6 seconds.
- Clicking outside the create, clone or split form no longer closes it while it has unsaved changes; the form shakes and a toast says Esc discards them. Esc still closes it.
- Buttons and avatars stand off the page. Primary and destructive buttons have a rim in a darker shade of their colour and a short contact shadow, and sink when pressed. Secondary buttons have a fill, and avatars a highlight and a shadow. Custom themes get the same, in their own colours.

### Fixed

- A board column no longer shows a scrollbar for a moment when a filter or view hides many of its cards.

## v1.6.0 - 2026-12-15

### Changed

- The log no longer shows the Seq and Team columns. When reads as "Dec 13, 18:54", and the actor links to their profile.
- The log scope chips read Current team and All teams.
- Profiles and the Administration user list show Last login, the time of the last sign-in, instead of Last seen. Users gain a lastLoginAt field.
- User and team profiles show the profile on the left and recent activity on the right.
- The board no longer shows buckets, and its Show buckets toggle is gone. Buckets are worked in the bucket index; the backlog keeps its toggle.
- A ticket page shows when the item was created and last updated, in place of "<user> reported this on <date>". The Reporter field links to the reporter's profile.
- A ticket page has no Edit mode. Click the title or the description to edit it, as in the preview; the planned end is a date field.
- An item page shows Copy link, Clone, Split, Reject and Delete under the title instead of at the top right.
- Clone opens the create form with the ticket's priority, assignee, bucket and labels, and an empty title and description. The new ticket is not related to the original.
- Split shows the ticket beside an editable copy of it. Confirming saves the changes to the ticket and creates the copy as a follow-up; nothing is saved before that. The clone and split operations of the API and the MCP tools are unchanged.

### Deprecated

- The lastSeenAt field of a user, in the API and the list_users MCP tool. Use lastLoginAt.

### Fixed

- The preview on the board and in the backlog stays in view and scrolls on its own, so a card far down a column no longer opens a preview at the top of the page.

## v1.5.0 - 2026-12-12

### Added

- Shift-click selects a range of items on the board and the backlog. Ctrl/⌘-click on a backlog row selects it instead of previewing it, and the whole checkbox cell toggles the checkbox.

### Changed

- The Version section in Administration → Instance lists Current, Latest, Last checked, then Automatic updates.
- The button that removes a custom browser tab icon in Administration → Appearance reads Reset icon.

## v1.4.0 - 2026-12-11

### Added

- Instance administrators can set the browser tab's title and upload its icon under Administration → Appearance.

## v1.3.0 - 2026-12-10

### Added

- Escape, or a click on empty space, clears the selection on the board and the backlog.
- Automatic updates are turned on and off in Administration → Instance.
- The hex colour field of a bucket has a colour picker.

### Changed

- The update check runs every three hours instead of once a day, so a failed check no longer hides a release for a day.
- A hex bucket colour with less than 3:1 contrast on a card is accepted with a warning instead of refused.

### Deprecated

- updates.automatic in the configuration file. It applies until automatic updates are first set in Administration → Instance.

### Fixed

- A primary button is the same height as the buttons beside it.

## v1.2.1 - 2026-11-27

### Fixed

- Bucket cards open the item menu on right-click, using their owning team’s states and omitting ticket-only actions.
- Show team pictures in Administration > People and use the shared team mark for inline avatars, including the sidebar.

## v1.2.0 - 2026-11-23

### Added

- Administration can install new GitHub releases on writable standalone Linux, macOS and Windows binaries. Set updates.automatic to true to install after an update check.
- Administration can add shared themes and set an instance default. Account settings can add personal themes and choose a palette that overrides the default. Dracula and Tokyo Night are included.
- Ctrl+K (Command+K on macOS) opens pages and items or creates a ticket or bucket. Typed suggestions put exact identifiers and stronger title matches first. Bucket pickers refresh when opened.
- Link a pull request directly from item detail without putting the item identifier in its title. Links stay visible with Unknown status when Campfire cannot read the forge.
- A ticket rejected from the board burns away in place. Reduced-motion settings turn off the effect.

### Fixed

- Right-click menus and their submenus fit the viewport and scroll when too tall.

## v1.1.0 - 2026-11-23

### Added

- Administration › Backup and restore shows each snapshot's schema version beside this version's, says when a snapshot is too new to restore, and can delete a snapshot. The API adds DELETE /api/snapshots/{name}, for instance administrators.
- A picture chosen for a person or a team opens a crop dialog: drag to place it, zoom with the slider or the wheel, then Use this. Before, it was always cropped from the centre.

### Changed

- The sidebar has one Team entry; team settings open from the team's page. The sidebar follows the team of the ticket or bucket open, and a fresh load starts on the team last used.
- Administration, team settings, team and personal profiles and Account use up to 1200px of a wide window, with the person or team, or the account's password and 2FA, in a side column.
- Administration has five sections instead of seven: Instance (version, updates, data directory and a status list), People (users and teams), Appearance, Backup and restore, and Integrations. An empty snapshot list says so, and the icon set upload uses Campfire's own file button.
- The bucket index, the Bucket field and the search suggestions leave out rejected buckets and buckets done for more than three days, as the board does with done tickets. Show finished on the bucket index brings them back. The list_buckets MCP tool still returns every bucket.
- A ticket's State field no longer repeats the state's role, and an empty Bucket field reads No bucket. Account is titled Account and says when it has no agent tokens.

### Fixed

- Administration writes snapshot, restore and update-check times like the rest of the app (5 Nov 2026, 12:21) instead of in the browser's locale, which in some wrote them with dots.

## v1.0.0 - 2026-10-25

### Breaking

- Version 1.0.0. From here on, a change that breaks the HTTP API, the MCP tools, the configuration file or the command line comes only in a new major version.

## v0.19.0 - 2026-10-25

### Changed

- MCP tool results leave out team and user pictures. The HTTP API still returns them.

## v0.18.1 - 2026-10-25

### Fixed

- A user's profile shows each of their teams' pictures, where the team has one

## v0.18.0 - 2026-10-25

### Added

- A newer binary migrates an older data file when it opens it, after taking a snapshot it never prunes; an older binary refuses a newer file and names that snapshot to restore. README "Upgrading" explains.

## v0.17.0 - 2026-10-24

### Added

- Move the data to another directory in *Administration → Preferences*. Snapshots in the data directory move with the database, and the server restarts. `-data <dir>` sets the data directory at startup.

## v0.16.0 - 2026-10-24

### Changed

- Shorter, plainer help text and error messages across the app. Two-factor sign-in is called 2FA throughout.

## v0.15.1 - 2026-10-24

### Fixed

- A bucket shows its owning team's picture, and each team's beside its share of the contents, where the team has one

## v0.15.0 - 2026-10-24

### Changed

- Pull requests come from GitHub, GitLab, Codeberg, Forgejo or Gitea: *Administration → Pull requests* takes a forge and an access token, and keeps up by polling (GitHub and GitLab, every 5 minutes by default) or by a webhook. This replaces the GitHub Apps; connect GitHub again with a token.

## v0.14.1 - 2026-10-17

### Fixed

- In Firefox and Safari the caret is the browser's own again, blinking at the desktop's pace; the drawn one jumped ahead where a line wrapped after a hyphen

## v0.14.0 - 2026-10-17

### Added

- Administration has an Appearance section: hide groups of bucket icons and palette colours from the pickers, and let buckets take any hex colour that reads on a card, or none
- An instance administrator can add bucket icon sets of their own as SVGs under a prefix they choose; only stroked shapes are kept, drawn at the built-in icons' weight, and a deleted set's buckets keep their keys

### Changed

- Buckets choose from 42 icons in four groups (planning, signals, work, places) and 16 colours, and the team's mono or colour icon switch is gone: an icon is drawn quiet, or in its bucket's colour
- A bucket's icon and colour are one field, which opens the icons in their groups with the colours along the foot, in the create form and on the bucket alike

## v0.13.0 - 2026-10-09

### Changed

- Labels are added through a quiet + beside the chips, which opens the box already focused, instead of an empty box always sitting there
- The create form sets the assignee on the row with priority and planned end, and Mark as accepted sits in the footer beside Create

### Fixed

- The preview leaves out labels and relations when there are none instead of drawing a dash, a bucket's preview no longer offers a bucket, and an empty bucket reads as one to pick
- In Firefox the caret stays where a password field's dots put it, and stays one crisp pixel wide instead of turning bold and thin as it moves

## v0.12.0 - 2026-10-06

### Added

- The administration screen says when a newer release is out, from a daily check of GitHub that updates.check turns off; its new Updates section names the running version
- A pull request whose title starts or ends with an identifier, such as DEV-12: or [DEV-12], is listed on that item and in its preview, with its state. Administration has a GitHub section that creates the instance's own GitHub Apps, private by default and one per organisation or account, installs and links them, private repositories included, and syncs them back 90 days

## v0.11.0 - 2026-10-05

### Added

- The sign-in card and a new last section of the documentation link to Campfire's source, as the AGPL-3.0 asks; a host running a modified copy points them at its own. Docs in the sidebar is now Documentation
- Relations are set on the create form and listed in the preview, in all seven kinds, blocked by and the other inverses included, and the other item is found by searching its title or identifier; the tickets a split makes relate to each other

### Changed

- A selection of several items stays selected after a change, so the next change can follow
- The backlog's columns sit beside the title instead of across the screen, Assignee shows the username, and right-clicking a row opens the card menu
- The bucket field is a box to type in: the buckets show under it on the first click, most-picked first, and narrow as you type

### Fixed

- A card picked up while it kindles in Done is held in the hand, not dropped into the page as a blank card

## v0.10.0 - 2026-10-05

### Added

- The create dialog's Assignee label carries a (Me!) shortcut that assigns the new item to you.
- The card menu's Move to, Assignee, Priority and Bucket open sub-menus of their values, applied in one click without a dialog.
- A card held near the top or bottom of the screen scrolls the board, and near its side scrolls it sideways, so a card can be dropped where the screen did not reach.
- Descriptions and comments are rendered as Markdown, GitHub's dialect: headings, lists, task lists, tables, code, quotes and links. An identifier such as SOL-42 links to its item.
- Paste or drop a picture into a description or a comment: it is uploaded, kept in the database, and shown inline. images.maxMB in the configuration bounds its size (10 by default; 0 turns pictures off). An existing database needs the images table from schema.sql.
- A Docs page, from the sidebar, covers getting started, tickets and buckets, the board, text formatting, filtering in CSQL, saved views, shortcuts, accounts, connecting an agent over MCP, and the HTTP API. The query box's cheat sheet links to it.

### Fixed

- The text caret blinks every half second in every browser, Firefox included, instead of at the desktop's slower rate, and stays lit while you type.

## v0.9.0 - 2026-10-03

### Changed

- A release is tagged on main again, so a build from main reports the version it follows. `go install` is no longer an install path: use a release binary or the image.

### Fixed

- The board fits five columns on a 1366px laptop screen without scrolling sideways.

## v0.8.0 - 2026-10-03

### Added

- Campfire installs with `go install github.com/33313/campfire@latest`: a release tag carries the built client.

### Changed

- The setting that turns on point-in-time recovery is `snapshots.replica`, not `snapshots.shipTo`: it names the directory the write-ahead log is replicated to. A configuration file that still says `shipTo` is refused at startup; rename the key. In the API, `GET /api/snapshots` returns `replica` as one object, `{directory, from, to}`, present when it is set.

### Fixed

- A long title in the preview beside the board or backlog wraps instead of being cut off.

## v0.7.0 - 2026-10-03

### Added

- Point-in-time recovery. With `snapshots.shipTo` set, the write-ahead log is copied there continuously by Litestream, running inside the server, and the database can be restored to any moment in the last interval × keep: `campfire restore -at "2026-10-03 14:05"`, or `-at latest`. The administration screen shows the span covered and writes the command. `shipTo` no longer receives copies of the scheduled snapshots. Flags may now follow the command: `campfire -config x restore -at latest`.

### Changed

- A filter is only CSQL. The API and agent tools drop their structured filter parameters and the board and backlog drop `buckets`; CSQL gains a `kind` field (`kind = ticket`, `kind = bucket`), which the Show buckets toggle now adds to the query. The backlog pages with its own `cursor`. Work state and bucket names in a query match case-insensitively beyond ASCII.
- The database has one schema and no migrations: a new data file gets the schema, and an existing one is opened as it is. A data file from before v0.6.0 is not upgraded.

### Fixed

- An agent passing an argument a tool does not take is told so instead of having it ignored, and the agent interface reports the real version.
- The log, history and pick dialogs name a bucket made after they were first opened, instead of showing its number or leaving it out. The board, backlog and bucket index open in a browser that blocks storage, rather than failing.

### Security

- The session cookie is marked Secure behind an HTTPS proxy that sends X-Forwarded-Proto, as the README always said; it never was. Taking a snapshot is refused from another site, like every other write, and a restore only verifies snapshots in the snapshot directory. The image is built on Alpine 3.24; 3.20 is past its end of life.

## v0.6.0 - 2026-10-02

### Changed

- Live updates cost far less. A change refetches only on screens that show something it touches, so another team's work costs your board nothing. A hidden tab refetches nothing, closes its connection after `liveUpdates.hiddenTabGrace` (a minute by default) and catches up once when shown. Responses are compressed and fingerprinted, so a refetch that finds nothing new is a 304 with no body, and a reload costs a few kilobytes instead of almost 400. A screen you come back to is drawn at once and checked behind it. After a network drop the stream reconnects as soon as the network or the tab is back, and a tab too far behind to catch up recovers without asking for a reload.

### Fixed

- A date chip's presets follow its field when the field changes.

## v0.5.0 - 2026-10-01

### Added

- Filters are CSQL, the Campfire Simple Query Language, edited two ways. Filter chips cover the common case without typing; each value cycles between not set, is and isn't, and Created, Started, Completed and Due take day presets or a range. Raw mode takes any query, with and, or, not and parentheses, offers what can come next as you type, and points at a mistake before anything is sent; nothing typed there ever blocks, as Discard puts back the filter in use; `none` is the value of an empty field and days are read in your time zone. Agents pass the same language as `query`, with `tz`. A card that stops matching the filter while on screen goes where it went — into Done, feeding the fire — and stays there, faded, until the filter changes. Suggestions match any part of a value: rev finds In Review. The words a query uses — and, or, not, in, none, me and today — can no longer be a username, label, team or work state name.

### Changed

- Saved views are switches in the sidebar. A click turns one on or off, several can be on at once, and right-clicking a view edits its name, query and pins, or deletes it. In the HTTP API and the MCP tools a saved view takes and returns a `query` in place of `clauses`, and existing views are rewritten as the query they meant; the item list's `view` parameter is and-ed with any other filter instead of replacing it.

### Fixed

- A filter change costs one request and typing costs none; a newer request cancels an older one, whose late reply no longer overwrites the board. A link to a saved view, another team's included, switches that view on, sidebar links no longer underline on hover, and the views list follows changes made elsewhere.

## v0.4.0 - 2026-09-30

### Added

- A campfire mark: lit while live updates are connected, it flares when a change arrives, and it is the loading screen. Screens, dialogs, menus, toasts and cards move instead of appearing, and a card that reaches the final state throws sparks. Reduced motion turns all of it off.
- A dragged card is held under the pointer, sways as it is carried, and settles into place when it is dropped.
- A card that reaches the final state feeds the fire. It kindles, throws embers that rise and cool, and sends one to the campfire in the sidebar, which roars up when it arrives.

### Changed

- Brighter accent, alert and ok colours.
- P1 is drawn in red, and blue no longer marks a priority. Bucket chips drop their fill, and the rust bucket colour is now brown.
- The interface no longer zooms itself on large displays. To make it bigger, use your desktop's display scaling or the browser's zoom. This fixes cards and menus landing in the wrong place when dragged, dropped or opened on those displays.

### Fixed

- A bucket name that wraps onto two lines keeps its border around the name instead of stretching to the width of the card.
- A card dragged between two others lands between them, not at the top of the column, and an amber line shows where it will land while it is held. Escape cancels a drag.

## v0.3.0 - 2026-09-25

### Added

- A sign-out button beside your name at the foot of the sidebar, on every screen.

## v0.2.0 - 2026-09-25

### Changed

- Agent actions in the log, and agent tokens in Administration, are marked with a robot instead of a terminal.
- The board hides items that have been done for more than three days. Turn on "Show old done" in the filter bar to see them again; the API and the get_board agent tool take allDone for the same.

## v0.1.0 - 2026-09-24

### Added

- First release. Download the binary for Linux, macOS or Windows from the GitHub release, or run the container image `ghcr.io/33313/campfire`.
- `campfire version` prints the version, and the server logs it when it starts.
