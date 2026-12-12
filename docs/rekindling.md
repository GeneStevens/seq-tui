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
| `/rekindle confirm CLASS` | Step 2. Makes the Rekindling in the class (an id or its name, any case) with the preview's token. |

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

## Where it is in the code

`model/rekindle.go` (the record, the offer, the events), `screen/rekindle.go` (the
preview screen), `app/rekindle.go` (the command and the screen's key), and the title in
`screen/social.go`, `screen/look.go`, `screen/person.go` and `screen/sidebar.go`.
