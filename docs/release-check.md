# Release check: the terminal client against the 2026-12-12/13 features

The checks play the terminal client (the real program, driven by key presses as a
terminal sends them, on the scenario runner) against a real seq server running
seq-world's Thornwick packs, and write a transcript of each: what was typed, the
status line after it, and the screen at the points that matter. The transcripts are
compared with the files in `testdata/release-check` on every run, so a change in
what the player sees fails the check.

**What it ran on.** seq at `e022e667` (main: SEQ-430 Show headgear, SEQ-431 hair
after five minutes, SEQ-429 standing coverage), the pin in `go.mod`; seq-world at
`4d1caa1` (main: WLD-164/166 standing lines, WLD-161 the Rekindling's rewards and the
Roll), `v0.0.0-20261214063149-4d1caa1ea1bc`, fetched into the module cache by the
test itself. The server is seq's in-process `testserver` (the packages `seqd` is
built from, on a manual clock), not the `seqd` binary on PostgreSQL.

**Run it** (the end-to-end lane; it is not in `make verify`, whose scenarios run on
the same world: `go.mod` pins seq-world at `4d1caa1`, as the check does):

    go test -tags e2e ./app -run TestRelease -count=1

`SEQ_GOLDEN=1` rewrites the transcripts (review the diff); `SEQ_WORLD_PACKS=DIR`
plays on a checkout of seq-world instead. The test is `app/release_check_test.go`.

## The checks

| # | Check | Result | Transcript |
|---|---|---|---|
| 1 | Ormond Quill and a level 1 **warrior**: his words send the warrior to Gorran Stoutarm's yard; the server's standing for his train offer is `elsewhere`; the conversation lists no actions (no Train) | pass | `testdata/release-check/01-ormond-warrior.txt` |
| 2 | Ormond Quill and a level 1 **wizard**: his not-yet words ("Something grander? Not yet, I'm afraid..."); standing `not_yet`; no Train in the conversation; N, then Enter on a lesson of the traders' screen says "Ormond Quill won't teach you yet: you need level 3." and sends nothing | pass | `testdata/release-check/02-ormond-wizard.txt` |
| 3 | **Rekindling and its rewards**, at Isolde Fenn's hearth, a level 12 warrior credited with the Chief: `/rekindle` previews (what starts over, what stays, the bank stays open, "Embers unspent after it: 1", the classes); `/rekindle confirm warrior unbroken` makes it (level 1, count 1, title "the Rekindled", 1 ember, the vow `unbroken` holding, the news line); `/embers` shows the ember, the vow and its totals; `/boon vigor` previews ("A spent ember is final"); `/boon confirm vigor` spends it and `/embers` shows vigor at rank 1 with its effect | pass (after fix 1) | `testdata/release-check/03-rekindle-rewards-roll.txt` |
| 4 | **The Roll** at its board (the board the server marks, TUI-103), after the Rekindling: `/roll` lists Hale under most Rekindlings and most recent | pass | same file |
| 5 | `/set public off`: the server's line is the status line, `/embers` says the character is off the Roll, and `/roll` no longer lists it | pass | same file |
| 6 | **Hair after five minutes** (SEQ-431): a character plays and logs out, the clock moves 6 minutes, its hair is changed from the character list, the list says "Hair changed" and names the new hair; on rejoin another player's look card names the new hair, and the list still names it after the character leaves again | pass (after fix 2) | `testdata/release-check/04-hair-after-five-minutes.txt` |
| 7 | **Show headgear**: a worn wool hood is in another player's look; `/set headgear off` says so, the sheet's Stats tab says "Headgear: hidden from others", the hood leaves the other player's look; `/set headgear on` brings it back and the sheet says "shown" | pass | `testdata/release-check/05-set-headgear.txt` |

## Failures

None open: no check failed at the end. The play found two faults in the client, both
small and both fixed here (each is in the checks above as "after fix"):

1. **A boon bought in play read "+0%" until the next login** (client, `model/rewards.go`).
   The `ember_spent` event carries only the boon and its ranks, and the client
   made the record from it alone, leaving the stat and the percent empty, so the
   Embers page said `vigor  rank 1  +0%`. It now takes the stat and the percent
   from the boon preview it had held (`+1% max hp`). Steps: confirm a boon, then
   `/embers`. Expected: the boon's effect. Actual before: `+0%` and no stat.
   Test: `model/rewards_test.go` (`TestFirstRankOfABoonJoinsTheRecord`).
2. **The client never named another player's hair or body** (client, `model/model.go`).
   `cloneEntity` copied an entity without `body_type`, `hair_style` and
   `hair_colour`, so the look card said `Wears: plain clothes; ...` however the
   hair was chosen (SW-056). It now copies them. Steps: a second player looks at a
   character with chosen hair. Expected: `Wears: male, chestnut hair, short crop; ...`.
   Actual before: `Wears: plain clothes; ...`, no body and no hair. The party target's "Wears" line in the unit lane's golden `party_target_f2` now starts with the body (`Wears: male; plain clothes; ...`) for the same reason. Test: `model/look_test.go`
   (`TestAFiguresBodyAndHairAreKept`); check 6 holds the whole path.

## Things the checks cannot say

- **The Roll's season and dates.** The Roll read "This world keeps no seasons" and
  dated the Rekindling "1 Jan 00:00". The pack's seasons start on 2026-12-25 and the
  test server's manual clock stands before that, so this is what the clock gives, not
  a client fault; a look at the live Roll after 2026-12-25 would show the season.
- **`/train`.** The client has no `/train` command: training is the traders' screen
  (N, Enter on a lesson) and the conversation's Train action. Check 2 uses them.
- **After a Rekindling the character stands at the town's arrival point**, some
  metres from the binder (the server's rule), so `/boon` first answers "You're too
  far away to do that" (the server's words, shown as it says them) until the
  character walks back to the hearth. Check 3 walks back.
- **The seqd binary and PostgreSQL** were not run: a restart of the server between
  the hair change and the rejoin is not covered.
- **seq-world's pin.** `go.mod` still pins seq-world at 2026-11-01. The unit lane's
  scenarios and goldens are of that world; moving the pin to main failed about
  twenty of them (the world's streets, vendors and lines have moved: for example,
  no trader called "Odalys Penn" in view), so the pin was not moved and the release
  checks fetch main's packs themselves.
