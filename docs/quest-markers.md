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
