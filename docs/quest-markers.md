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
