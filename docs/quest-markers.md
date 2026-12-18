# Quest markers

The server tells the client, for each NPC in view, a quest marker for the
character (`NpcInfo.mark`): `turn_in`, `offer`, `later`, `talk` or `none`. The
client only reads it.

| Marker | Map, beside the NPC's symbol | Nearby |
| --- | --- | --- |
| `turn_in` | gold `?` | ready to hand in |
| `offer` | gold `!` | has a task |
| `later` | dim `!` | not yet |
| `talk` | `…` | has something to say |

- The NPC keeps the glyph of its role (`T`, `$`, `Q`, …); the marker goes in the
  free cell to its right, else its left, else above it, and is left out when
  there is none (a crowded large map). The legend lists the marks the map shows.
- A server that does not send the marker (or sends `none`) keeps the older marks
  drawn from the objective hints, which replace the NPC's glyph.
- A terminal that cannot draw `…`: start with `SEQ_TUI_ASCII=1` and the speech
  mark is a quote mark (`"`).
- The character sidebar's Stats tab shows the active quest and its next step in
  plain words (`Quest: … (step 1 of 4)`, `Next: …`).
- The mouse: the label by the pointer over an NPC says its marker in words
  (`Barnaby Tuck <Baker>: has a task`), and its card (a click) says it as a line
  (`Ready for you to hand in`, `Has a task for you`, `Has a task for you later
  (not yet)`, `Has something to say to you`). With no marker from the server,
  both fall back to the hints' marks, as the map does.

## Quest news

What the server says about the character's quests goes in the log, and the last
of it stays in the sidebar's Stats tab, under the quest's next step, until the
quest moves on (a step done, or the chain dismissed):

- **Quest complete.** A finished chain (`QuestEvent` reason `done`): the
  server's line, `Quest complete: <name>: <pay>. You reached level <n>!`, in
  green. An older server sends no line; the client says `Quest complete: <name>
  (paid …).`
- **Credit lost while away.** `QuestEvent` reason `credit_away`: a kill did not
  count toward the quest because the character was AFK. The server's words
  (`You were away, so that one didn't count toward your quest.` unless the pack
  words it its own way), marked `!`.
- **Hands full.** A giver whose next chain waits on one the character holds
  unfinished says so as the last line of its talk (`You've your hands full. Come
  back when that business is done.` unless the pack words it its own way). The
  client knows it from the talk's standing (a quest offer `not_yet` for the
  chain the character is on), or by the default words; the sidebar shows it as
  `! <giver>: <line>`.

- **Notices.** `QuestEvent` reason `notice` (seq SEQ-495, D251): a line about
  a chain the character holds, in the pack's words, shown as it stands in the
  log and marked `!` in the sidebar. Two today:
  - a fight broke a timed watch step (`quest.watch_broken`: `The watch is
    broken: it starts over, from 0 of <n> seconds, once you are out of the
    fight.`). The server also makes it the objective (the status line's `→`)
    until the watch runs again; while the objective hints carry it, the
    sidebar keeps it and the quest box and quest screen show it under the
    step, and it goes as soon as the hints change;
  - a contract taken before the chain's board step (`quest.contract_later`:
    `<chain> still asks this of you first: <step>`), kept until the quest moves
    on.
  A notice with no words shows nothing.

## Troubles

A trouble is a zone's recurring situation (seq D246.3). The server runs its schedule and tells the client each moment; the client keeps only what it is told:

- **Posted, started, ended.** Each comes to everyone in the zone as a world event of kind `trouble_posted`, `trouble_started` or `trouble_ended`. Each carries its window's end (`ends_at_ms` in game time, `ends_in_ms` from the event's game time). The log says "Trouble coming, <name>: …", "Trouble on, <name>, until <hh:mm>: …" (from a server that sends no end: "Trouble, <name>, has begun: …") or "Trouble over, <name>: …", and the banner at the top shows it for 30 s of game time ("TROUBLE SOON", "TROUBLE", "TROUBLE OVER").
- **The news line.** A start's news line comes to every player online as a news announcement, so the log shows it as "News: …", like any news line of the world.
- **While it is on.** The You panel keeps "Now: <name>, <zone>, until <hh:mm>" (a posted one: "Soon: <name>, <zone>, posted <hh:mm>") until the server says it ended. The time is the local time the event arrived plus the `ends_in_ms` the server sent: the client works out no schedule. From a server that sends no end, the line reads "Now: <name>, <zone>, since <hh:mm>, until it is called over".
- **Arriving mid-window.** A character whose stream begins while a trouble is on (entering the world or the zone, or a reconnect the server cannot replay) is told it as its `trouble_started`, with its start words and end, so the log, the banner and the "Now" line show it as they would at the start.
- **What is dropped.** The line goes on leaving the zone or on a new connection: the end is told only to those in the zone, and the new zone or connection retells what is on.
- **Pin.** Until this client's seq pin carries the two fields, they are read from the event's unknown fields (`model.TroubleEnd`), which the binary decoder keeps; recordings (`record`, protojson) drop them.
