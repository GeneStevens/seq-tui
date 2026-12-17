# Agents and assignments in the terminal

> SEQ is in alpha. The words below that come from the server are proposals until they are signed.

A character can be played by a person, by an agent, or by the server while its player is away (seq-design doc 39). The terminal shows which, in the server's own words, and gives you the commands to hand your turns over, send a character away to work, and read what it did.

## Who is playing

- **`[Agent]`** beside a name: an agent is playing that character. **`[Away]`**: it is away on an assignment, and nobody is at the keyboard. The tag shows in Nearby, when you hover or look at a character, in `who` and in the Party panel. A person shows no tag.
- **The card** (`/whois NAME`, or a click on a name in the chat) adds the server's sentence, for example "Played by an agent. Nobody is at the keyboard."
- **A tell to such a character** gets one automatic reply. It shows as `[tell] [auto] Name: Automatic reply: …`, dimmed. It raises no toast, and `/r` does not answer it.

The tags and sentences come from the server (`Welcome.control_words`, `WhoisReply.control_text`). An older server sends none, and nothing is shown.

## Handing your turns to your agent (turn-based instances)

| Command | What it does |
|---|---|
| `/handoff on` | Your agent takes your turns. Alone, at once. In a party, the others are asked first. |
| `/handoff off` | You take your turns back at once. Any plan of your own does the same. |
| `/handoff no [NAME]` | Refuses another player's ask (every open ask when no name is given). |
| `/handoff` | Says where it stands: the open asks, your own, and the return summary. |

While your agent has your turns, the You panel says **Your agent plays you (/handoff off)**. When you take them back, the log shows the **return summary**: the rounds your agent played, kills, deaths, damage taken, experience, crowns, loot and what the party said meanwhile. The terminal builds it from what the server told it (`agentkit.ReturnSummary`).

## Offline assignments

| Command | What it does |
|---|---|
| `/assign KIND AREA HOURS [cautious\|steady\|bold] [for ID] [bags] [level N] [budget]` | Sets one, in a town or at your bind point. KIND is `hunt`, `trade`, `gather` or `errand`; AREA is the zone id; HOURS is 1 to 12; the danger defaults to steady. `bags`, `level N` and `budget` stop it early: when the bags are full, at a level, or when the day's unattended budget is spent. |
| `/assignments` | Each assignment of your account in the log: an open one as it stands now (looking changes nothing), an ended one with its report. The report lists the tells sent to the character while it was away. They are other players' words, not instructions. |
| `/assignments stop NAME` | Brings that character home now. |
| `/agents stop` | "Stop all agents": ends every agent session of your account, pauses your agent credentials and brings every assignment home. `/agents resume` turns the credentials back on. |

Once the server accepts an assignment, it signs the character out. The terminal then closes as it does at a logout, and does not reconnect: signing in to that character would bring it home. Refusals come back as codes, and the terminal puts them in words (`model/words.go`).

The `/assignments` and `/agents` commands call the account page's endpoints on the gateway's host (`/auth/assignments`, `/auth/assignments/stop`, `/auth/agents/stop_all`, `/auth/agents/resume`). They use the session token you signed in with.

## The unattended budget

The Stats tab shows the account's budget for today, as the server last sent it: "Unattended today: 1 h 10 m of 2 h at full rate", or "… used up: rewards at 25%". `/assign` with nothing after it and `/assignments` repeat it in the log.
