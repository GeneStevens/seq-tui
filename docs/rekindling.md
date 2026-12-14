# Rekindling in the terminal client

A character at its zone's level cap that has been credited with a kill of one of the
pack's gate mobs may start again at level 1, keeping itself, a **count** and a **title**
(a title only: no power, no head start). The server owns every rule. The terminal client
shows what the server sends and sends the two steps; it decides nothing.

## Titles

A title comes beside a name, `Aria <the Kindled>`, as an NPC's title does:

- the **who** list (`/who`) and the **whois** card (`/whois NAME`, or a click on a name);
- the **Party** panel, for you and every member;
- the **look** card (L) and the hover label of a character in view.

A character that has not Rekindled has no title, and nothing is drawn for it. The
**character sheet** (C, the stats tab) says `Rekindled 3 times: the Thrice-Kindled` for
your own count and title, and nothing at count 0. The server's whois reply carries the
title only, so another character's count is not shown.

## The two steps at the binder

Stand by the binder (the NPC the pack names) and type:

| Command | What it does |
|---|---|
| `/rekindle` | Step 1. Asks the NPC what a Rekindling would do and opens the **Rekindling** screen with the server's preview: what starts over, what stays, how many items go to the bank and how many crowns to the held purse, the count and title you would have, and the classes to choose from. The preview's token lasts about two minutes. |
| `/rekindle confirm CLASS [VOW ...] [echo=CLASS:ABILITY]` | Step 2. Makes the Rekindling in the class (an id or its name, any case) with the preview's token. Where the preview offers them, the words after the class are the vows to take (the preview lists them; its text gives each one's break condition) and `echo=` the Echo to take, as the preview lists it. A word the preview does not offer is sent as typed and the server refuses it. |

**Doing nothing cancels.** Esc leaves the screen and sends nothing; the offer lapses by
itself, and the server says so (`expired`). A second `/rekindle` replaces the offer.

Refusals (not eligible yet, out of range, in combat, on an expedition, no preview asked,
a lapsed or wrong token, an unknown class) are shown on the status line **in the words
the server sends**; the client's own words stand in only for a refusal that came with
none. A `confirm` with no preview, or after the preview lapsed, is still sent (with no
token or the old one) and the server refuses it, so its ruling is what the player reads.
The nearest binder is asked; with none in view, the nearest NPC is asked and says it
cannot Rekindle you.

## The locked bank and held purse

A Rekindling puts what you wore and carried into the bank and your crowns into a **held
purse**, both locked (deposits only) until you next meet the gate. In the banker's window:

- a `LOCKED: deposits only.` row marks the lock, with the reason (the server's words once
  it has refused a withdrawal, else the client's plain fallback);
- the held purse is shown apart: `Held purse: 340 crowns (kept apart from the 12 crowns
  you carry)`, and wherever the crowns you carry are named they read `12 crowns (+340
  held)`: held crowns are never added in;
- the bank's list is headed `locked: Enter is refused`; Enter on an item sends the
  withdrawal and the server's refusal is shown as it words it. Deposits work as always.

The `unlocked` event from the server opens the bank again.

## Rewards: embers, boons, vows, the Echo, the Roll and the news

Where the world's pack has them (D235), the server sends the rewards of a Rekindling, and
the client shows them and sends the player's choices. Nothing is shown, and no command
does anything but say so, where the server sends none. Every number, rule and line is the
server's; each page below is the Rekindling screen on another page (Esc leaves it, `/`
opens the command line).

| Command | What it does |
|---|---|
| `/embers` | The **Embers and boons** page, read from what the server last sent (nothing is sent): embers earned, spent and unspent, how many may still buy boons, each boon with its ranks and effect, the run's vows (holding, kept or broken) and their totals, and a notice while `set public off` keeps you off the Roll. |
| `/boon ID` | Step 1. Asks the binder what an ember would buy of the boon (id or name) and shows the server's preview on the Embers page. |
| `/boon confirm ID` | Step 2. Spends the ember with the preview's token. **A spent ember is final**: the preview and the status line say so plainly, and nothing is sent without the typed `confirm`. |
| `/echo` | The **Your Echo** page: the Echo in slot 9, or the Echoes you may choose at the NPC. |
| `/echo CLASS:ABILITY` | Step 1. Asks the NPC to show that Echo (a bare ability id or name works when it names one Echo on offer). |
| `/echo confirm CLASS:ABILITY` | Step 2. Takes the Echo with the preview's token. It changes only at a Rekindling. |
| `/roll [all\|season\|recent\|vows]` | Reads the **Roll of the Hearth** at its board (a talk to the board's NPC, which the server answers with the Roll) and shows the server's lists: most Rekindlings all-time (`all`), this season (`season`), the most recent Rekindlings (`recent`) and the keepers of each vow (`vows`); no word shows every list. The season's number and end are at the top, or that the world keeps none. The board is the NPC the server marks (`NpcInfo.roll_board`): the nearest marked one known here. Nothing else names it: an NPC called "roll", or with a role that says so, is not used without the mark, and the nearest NPC is never tried. With no marked board known, the client says "There is no Roll board here." and sends nothing; where the server refuses the talk (out of reach, say) its answer is shown. |
| `/set headgear on\|off` | Sets whether the look of your head slot is drawn for others (on by default; the item stays worn, with its stats). The server answers `show_headgear_changed`; the log says so and the character sheet (Stats tab) shows `Headgear: shown` or `hidden`. A server that does not know the setting refuses the intent as unknown, and the command says it is not supported. |
| `/set public on\|off` | Sets whether you are on the Roll of the Hearth and in the world's news lines (on by default); the server's line is shown. Your title still shows beside your name either way. |

The same steps' refusals (no ember, the boon at its maximum, a lapsed token, an Echo you
have not earned, and so on) are shown in the server's words, as for `/rekindle`.

- **The sheet** (the character screen's Stats tab) lists the boons you hold with their
  ranks (their numbers are already in the stats the server sent), the vows of the run, and
  the Echo.
- **The Echo** is slot 9. It is on the ability bar (a row of its own, `9 Bash ready`, or
  `9 Bash silent` when the server says your class cannot use it now) and in the slot
  screen, and key `9` uses it like keys `1`-`8`, on the target. It is not a slot to set.
  A character with no Echo has no `9`.
- **News lines** the server tells the world (a gate kill at the level cap, a Rekindling, a
  vow kept) are lines in the message pane under their own `~` mark and a `News:` prefix,
  and raise no banner. The operators' announcements keep their `#` mark, `Server:` prefix
  and banner.
- **Vow lines**: the server's break and keep lines (`vow_broken`, `vow_kept`) are in the
  message pane, and the sheet's vow list changes with them.

`testdata/rewards/` holds the server's own messages for each of these (copied from its
protocol fixtures); the model, screen and app tests read them.

## Where it is in the code

`model/rekindle.go` (the record, the offer, the events), `screen/rekindle.go` (the
preview screen), `app/rekindle.go` (the command and the screen's key), and the title in
`screen/social.go`, `screen/look.go`, `screen/person.go` and `screen/sidebar.go`.

The rewards: `model/rewards.go` (the boon and Echo previews, the Roll, the changes to the
record the events tell, the Echo's slot in `model/combat.go`, news in `model/gm.go`),
`screen/rewards.go` (the Embers, Echo and Roll pages and the sheet's lines),
`app/rewards.go` (the commands) and `client/commands.go` (the intents).
