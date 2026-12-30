# Campfire — Design rules

[SPEC.md](SPEC.md) defines behaviour and takes precedence. Edit this document only when a visual
rule changes. Theme colours are in [themes.json](internal/core/themes.json) and the other tokens in
[base.css](internal/web/src/base.css).

## 1. Tokens

Use theme tokens or `color-mix` for interface colours. The tables give the default values.
Highlights and shadows use translucent white or black. Bucket colours are defined in §4. A QR code is
black on white in every theme, with a margin of four modules, so that phones can scan it.

### Surfaces and lines

| Token | Hex | Used for |
|---|---|---|
| `page` | `#131110` | the deepest layer, behind everything |
| `sunk` | `#100e0d` | inputs, board columns, table bodies — anything recessed |
| `surface` | `#1a1715` | sidebar, headers, panels, cards, dialogs |
| `bar` | `#16130f` | filter bar, table header row, dialog footers |
| `border` | `#2c2621` | the default 1px line |
| `border-strong` | `#3a332c` | focused inputs, dialog edges, empty-avatar dashes |
| `rule-faint` | `#211d19` | between rows in a list — one step quieter than `border` |

### Text

| Token | Hex | Used for |
|---|---|---|
| `text` | `#d6cfc4` | body, card titles, table cells |
| `bright` | `#ece5d8` | headings, the selected row, emphasis |
| `muted` | `#998f82` | secondary text, labels, inactive nav |
| `muted-soft` | `#a89c8d` | avatar initials, mono values inside panels |
| `dim` | `#8f867b` | explanatory text under a heading |
| `faint` | `#878075` | column labels, timestamps, placeholders, P4 |
| `ghost` | `#877f76` | em-dashes for empty values, disabled marks |

In the built-in themes, text of every colour has a contrast of at least 4.5:1 on `surface`. Show
that something matters less by its size, weight or place, not by fading it.

### Accent and signal

| Token | Hex | Rule |
|---|---|---|
| `accent` | `#f0a84a` | amber. Active nav, P2, primary buttons, selection, focus, identifiers in context, a deadline three days away or less. |
| `accent-hover` | `#f7bf6e` | link hover only. |
| `accent-tint` | `rgba(240,168,74,0.18)` | selection, active nav, drop targets, the on-state of a toggle. |
| `accent-tint-weak` | `rgba(240,168,74,0.08)` | a selected table row, a drag placeholder. |
| `alert` | `#e5604d` | errors, destructive actions, rejection, overdue deadlines and P1 |
| `alert-tint` | `rgba(229,96,77,0.14)` | the count block in a destructive confirm. |
| `ok` | `#b2bd52` | completed work, progress fill, verified snapshots, the live dot |
| `pr-merged` | `#a58cc4` | a merged pull request only. |

`on-accent` is `#131110` — text on an amber or clay fill.

### Type

| Family | Stack | Used for |
|---|---|---|
| Sans | `"IBM Plex Sans", ui-sans-serif, system-ui, sans-serif` | all interface text |
| Mono | `"IBM Plex Mono", ui-monospace, Menlo, monospace` | identifiers, times, counts, column and field labels |
| Serif | `"Source Serif 4", Georgia, serif` | descriptions and comments — prose, and only prose |

| Role | Size / weight / tracking |
|---|---|
| Item and page title | Sans 23 / 600 / −0.014em |
| Section heading | Sans 17 / 600 / −0.008em; 14 / 600 for a section or tab in item detail |
| Screen title | Sans 15 / 600 |
| Body, card title, table cell | Sans 13 / 400, line-height 1.42 in a card |
| Control text | Sans 12.5 / 400 |
| Explanatory text | Sans 11.5 / 400, colour `dim` |
| Prose | Serif 16 / 1.62, max 66ch; 1.65 and the full main column in item detail |
| Comment prose | Serif 14.5 / 1.55, the full main column |
| Identifier, time, count | Mono 11 / 0.03em |
| Column and field label | Mono 9.5 / 0.13–0.14em / uppercase |
| Item detail byline, property label and value | Sans 12.5 / 400 |
| Section eyebrow | Mono 10 / 0.16em / uppercase |

### Geometry

Use `border-radius: 0` except for status indicators (§2).

| Metric | Value |
|---|---|
| Sidebar | 224px fixed |
| Screen header | 56px |
| Filter / scope bar | 46px |
| Preview aside | 320px fixed |
| Item detail | 1216px maximum, centred: a main column, a 40px gap and a 296px property box |
| Property row | 30px; 92px label on the left, value on the right |
| Board column | 280px drawn, 12px gutter; shares spare width up to 420px, gives way to 200px, then scrolls sideways |
| Card | 10px 11px padding, 9px internal gap, 8px between cards |
| Table row | 42px; header row 34px; 12px column gap; 14px side padding |
| Button | 30px tall, 26px small; 28px in a screen header. Primary or not, the same height |
| Chip / small control | 26px tall |
| Input | 30–34px tall, 0 11px |
| Avatar | 20px in lists and cards, 24px in the sidebar, 26px on a comment |
| Settings rail | 190px fixed |
| Icon | 15px nav, 13px inline with text, 11px on a card, 9–10px as a marker |

Icon strokes: 1.4 for outline glyphs, 1.5–1.8 for markers, 2 for priority and check marks.
`stroke-linecap="square"`, `stroke-linejoin="miter"`.

Use browser zoom and OS scaling. Do not apply `zoom` or scaling to `#app`.

---

## 2. Indicators

- Status dots use `border-radius: 50%`. Radio buttons and checkboxes stay square.
- Tickets have no type field or type marker. Board cards omit labels.
- Priority is identifiable by shape. Only P1 and P2 use signal colours.

---

## 3. Priority

Four levels, `viewBox="0 0 16 16"`, `stroke-width="2"`, 14px on cards and rows.

| Level | Colour | Glyph | Path |
|---|---|---|---|
| P1 Highest | `alert` | double chevron up | `M4 8.5 8 4.5l4 4` + `M4 12 8 8l4 4` |
| P2 High | `accent` | chevron up | `M3.8 10.2 8 6l4.2 4.2` |
| P3 Medium *(default)* | `muted` | bar | `M3.8 8h8.4` |
| P4 Low | `faint` | chevron down | `M3.8 5.8 8 10l4.2-4.2` |

Use strokes without fill or background.

---

## 4. Bucket icons and colours

A [bucket](SPEC.md#62-buckets) has one icon and an optional colour. Offer built-in icons in
the following order. Paths are in [icons.js](internal/web/src/lib/icons.js).

| Group | Keys |
|---|---|
| Planning | `flag` `bookmark` `milestone` `target` `rocket` `hourglass` `chart` `inbox` `archive` `trophy` |
| Signals | `lens` `bolt` `star` `sparkle` `bell` `heart` `chat` `bulb` `coin` `key` `lock` |
| Work | `check` `bug` `wrench` `pen` `page` `code` `terminal` `database` `beaker` `box` `layers` |
| Places | `flame` `tent` `mountain` `leaf` `sun` `moon` `globe` `map` `anchor` `home` |

- Strokes only, square caps, mitred joins, no fills, `viewBox="0 0 16 16"`. An instance's own sets
  keep their viewBox with the stroke scaled to it (1.5 at 16 units, 2.25 at 24).
- Reserve navigation glyphs for navigation, including the pail for the Buckets entry.
- Tint the icon, chip border and text. Leave the chip background untinted.
- Keep red and accent orange out of the built-in palette. Check custom colours against `surface`
  at 3:1 contrast.

| Key | Hex | Key | Hex |
|---|---|---|---|
| `amber` | `#d9a05b` | `dusk` | `#8a8fc9` |
| `straw` | `#c8b45e` | `plum` | `#9d82c2` |
| `olive` | `#a3a961` | `mauve` | `#b087a3` |
| `moss` | `#7fa86a` | `rose` | `#c48098` |
| `sage` | `#8aa8a0` | `rust` | `#a27459` |
| `teal` | `#5fa7a3` | `sand` | `#b7a587` |
| `sky` | `#6fa3c7` | `stone` | `#8f8578` |
| `steel` | `#7d94a8` | `slate` | `#737d87` |

---

## 5. Components

- **Selection:** reserve the `accent` border for selected items. Focused, unselected cards and
  rows use `border-strong` with an inset accent edge.
- **Focus:** use a 1px `accent` outline for `:focus-visible`. Focused inputs add a 3px
  `accent-tint-weak` halo.
- **Screen readers:** a control that looks on, chosen or open also reports it. Errors interrupt;
  other messages wait their turn.
- **Cards:** show only title, bucket chip, deadline, priority, identifier and assignee. Deadlines
  use `accent` within three days, `alert` when overdue and `dim` in the final state.
- **Dates:** write `3 Sep 2026`, or `3 Sep 2026, 06:05` with the time. How long ago something
  happened is `5 min`, `3 h` or `yesterday`, then the date. "Yesterday" is the reader's previous
  calendar day.
- **Avatars:** crop pictures square or show initials on `border`. Use a top highlight and a 1px
  shadow without a ring. Unassigned uses a dashed `border-strong` square.
- **Buttons:** primary and destructive buttons use a flat fill, a 1px rim mixed with 60% black,
  a faint top line, a 1px dark outline and a short contact shadow. Darken and lower on press.
  Mix `surface` and `border` for secondary buttons. Avoid gradients and glow.
- **Actions:** place one button per action where it applies. Show header actions directly.
  Dialog footer buttons are 30px tall.
- **Quiet actions:** in item detail, actions are an icon and a word without a box or fill. Delete on
  a bucket turns `alert` on hover. The Comment button takes the `accent` fill only once there is text
  to send, without moving.
- **Dialogs:** announce the title as the name. Keep keyboard focus out of the page behind and return
  it to the trigger on closing, or next to where the trigger was. The upload panel stays usable.
  A click outside closes a dialog only while nothing in it has changed. Escape always closes it.
  Enter in a single-line field presses the main button. The footer says what that button will do.
- **Confirmations:** follow the [rule on when to ask](SPEC.md#52-roles). Use a 1px `alert` edge. The
  title is a question, the body says what will happen, the footer says whether it can be undone and
  the button repeats the verb.
- **Menus and suggestions:** use `surface` with a 1px `border-strong` edge.

---

## 6. Screens

- Limit item details and documentation to the widths in §1.
- Use one sidebar, one screen header and at most one aside (preview, settings rail or the item's
  property box). Place optional filter or scope bars below the header.
- In item detail, the main column holds the title, dates and actions on one line, description,
  a bucket's tickets, relations, pull requests, then comments and history. The property box holds
  only fields and ends with its content.
- A plain click on a card or row, or Enter, opens an editable preview. The identifier opens the full
  item.
- Anything reordered by dragging also moves with Alt+↑ and Alt+↓. Keep focus on it and announce its
  new position.
- Document new shortcuts under *Keyboard and mouse* on the Docs page.

---

## 7. Bulk, clone and split

See [SPEC §6.5](SPEC.md#65-cloning-splitting-and-bulk-edits) for operation rules.

- On the board and backlog, ⌘/Ctrl-click selects individual items. Shift-click adds the range
  from the last selection in reading order, down each column in turn. Include the previewed
  item when starting a selection from a preview.
- The selection bar and card menu offer the same single-field actions.
- Place Clone and Split with the other actions beside the dates, under the item title. Reserve the
  item header for breadcrumbs.

---

## 8. Motion

Only the caret and the flame (§9) loop.

| Token | Value | Used for |
|---|---|---|
| `snap` | 90ms | colour, border and background answering the pointer |
| `quick` | 140ms | a drop-down, a dialog, a toast leaving, the selection bar, a toggle |
| `glide` | 220ms | a card travelling, the preview sliding in, a screen fading up, a toast arriving |
| `ease-out` | `cubic-bezier(0.33, 1, 0.68, 1)` | all easing |

- Exits are instant or `quick`.
- Animate column changes for both local and remote moves. Skip cards outside the window, and all
  animation when more than 100 cards leave a column at once.
- The largest shadow is under a card or backlog row held in a drag (`0 10px 24px` at 50% black).
  Buttons and avatars cast a contact shadow of 3px at most (§5); nothing else casts one.
- When open work finishes on the board, animate embers from the card to the sidebar mark.
  Rejected cards burn away in place without sending embers.
- Reduced motion disables all animations and transitions, including scripted ones.

---

## 9. The mark

A single flame with a flame-shaped opening at its base. The path is in
[mark.svg](internal/web/static/mark.svg). It is one flat colour: `brand` (`#ff8a2b`) when lit, `ghost`
when out. `brand` is not part of a theme, so the mark looks the same in all of them.

- Keep it to one shape and one colour, without a tile, outline or gradient behind it.
- The wordmark is "Campfire" in Manrope Bold, tracking −0.025em, drawn as a path in `bright`. Do not
  use Manrope for interface text.
- Use the mark only in the sidebar, during loading, on sign-in, as the default favicon and in the
  README banner.
- Light the sidebar flame while the stream is connected. Only the sign-in mark may glow.

---

## 10. Themes and layout

- Bundled palettes are dark.
- Below the minimum layout width, scroll horizontally. There is no separate mobile layout.
