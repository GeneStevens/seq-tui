# Test lanes

`make verify` runs the **unit lane**: `gofmt`, `go vet ./...`, `go test ./...`
and the browser smoke and check. `make e2e` runs the **end-to-end lane**: the
tests that cannot meet the unit lane's caps (a test 100 ms of CPU, a package
10 s, and nothing that waits on the wall clock) with every assertion kept.

## How the tests wait

No test waits on the wall clock. A wait is on the condition itself:

- the scenarios (`scenario/runner.go`) wait on the session's own notice of a
  change (`Session.Changed`) and on the program's turn (`Eventually`,
  `DuoEventually`, `Drop`, `WaitScreen`); the server's clock moves only when a
  scenario moves it (`Advance`) or when the program has an intent that waits for
  a tick;
- the client's tests wait on the same notice (`untilModel`, `untilClosed`) and on
  the fake server's connection;
- the play scripts' tests (e2e lane) wait on seqd's own log lines.

The only limit a wait takes is against a spin that never ends, and it is CPU time,
never a clock (`scenario.HangCPU`): a busy machine does not stretch it. A wait that
blocks without spinning is stopped by `go test`'s own `-timeout`.

### What a scenario's screen depends on

A scenario's screens are a function of its steps and nothing else: the server runs
on a manual clock, and the scenario's barrier (`World.barrier`) makes sure every
answer the server has for what was sent is in the models before the clock moves
or a decision is made on what is pending. Two things the barrier covers:

- a result that arrives after one round of pings (under load the server's answer
  to an intent can trail the pong) made the program look as if it waited for the
  clock, and the clock was moved one tick for an answer that needed none, so a
  mob or the companion was drawn a cell off its golden. While an intent has no
  result the barrier makes the round once more;
- the replay screen counts the messages of a session's log, pongs included, so
  the number of rounds a barrier makes must be the same from run to run. It is
  decided by what is pending, never by a time. (`sessions_replay` was re-recorded
  once, 30 messages to 34, when the second round was added.)

## The end-to-end lane

| Test | Why it is not in the unit lane |
| ---- | ------------------------------ |
| `scripts/play_test.go` (build tag `e2e`): `TestPlayServesThornwickAndNewCharactersStartThere`, `TestPlayWorldHoldsNoDevTesters`, `TestPlayTestgroundsIsBehindItsFlag`, `TestPlayPicksNoCharacterUnlessAskedTo`, `TestPlayWorldPersistsAndResets` (also needs `SEQ_PLAY_DOCKER_TEST=1`), `TestPlayWebServesThePageAndTheGateway` | The package builds seqd with `go build` and runs it as a process, about 14 s whatever the machine does. |
| `third_party/bubbletea` (its own module, so `go test ./...` at the root never reached it) | An unmodified copy of upstream bubbletea v2.1.0 whose tests wait on timers and sleeps. It is not rewritten; it runs in this lane. |

Run the lane with `make e2e`.
