# Standing (D236)

The server tells the client how the character stands toward each thing an NPC
offers: `NpcInfo.standing` with the NPC, and `Dialogue.standing` with its answer
to a talk. One entry per offer: a `kind` (`train`, `quest`, `service`, `shop`),
the `id` of what is offered, a `standing` (`welcome`, `not_yet`, `elsewhere`,
`outgrown`) and a machine `reason` (`level:6`, `quest:<chain>`, `condition:<x>`,
`gate`, `known:all`, `class:<x>`).

The client holds no rule about it (`model/standing.go` keeps what the server
said):

| Standing | Talk screen | When the command is tried |
|---|---|---|
| `welcome` | listed (Train, Bind here, Rekindle, a quest chain as new) | sent; the server answers |
| `not_yet` | not listed | the reason is said on the status line in words ("Brenna Ironhand won't teach you yet: you need level 6."); nothing is sent |
| `elsewhere`, `outgrown` | not listed | sent, if reachable at all (the trainer screen); the server answers in its own words |
| no standing told | listed as always | sent as always |

"Tried" is: Enter on a lesson of the trainer screen, Enter on a binder's bind,
`/rekindle` at a binder, and G on a talk when no quest chain the NPC holds is
welcome (the talk is still made, and the reason follows its answer on the status
line). Only the train, bind and Rekindling actions and the quest chains follow
standing; buying, banking, boards, the ferry and directions never do. Speech is
the server's and is shown as it comes.

Fixtures: `testdata/standing` (a snapshot of NPCs in every standing and the
dialogues that go with them).
