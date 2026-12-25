package scenario

import (
	"fmt"
	"syscall"
	"time"
)

// The runaway gate (TUI-137, seq-design D290: a busy machine is normal). A
// scenario is no longer held to a wall-clock limit: the same scenario took 1.3 s
// alone and 2.3 s on a loaded host, so a wall limit tested the host, not the
// code. Each scenario's wall time and CPU time are printed; it fails only when
// the CPU time the process used while it ran passes RunawayCPU, which a busy
// host does not stretch the way it stretches a wall clock. The measure is the
// whole process's (the few scenarios beside it count too), so the limit is far
// above what any of them uses: it stops a runaway, not a slow host. A scenario
// that blocks rather than spins is the package's -timeout to stop, as before.
const (
	// RunawayCPU is the CPU time a scenario (or a step of one) may see the
	// process use before it fails as a runaway.
	RunawayCPU = 60 * time.Second
	// RunawaySuiteCPU is the same for the whole scenario suite.
	RunawaySuiteCPU = 10 * time.Minute
)

// Runaway says how a run that used cpu of CPU time, against limit, fails; "" if
// it is within it. wall is only reported.
func Runaway(what string, wall, cpu, limit time.Duration) string {
	if cpu <= limit {
		return ""
	}
	return fmt.Sprintf("%s used %v of CPU time (%v of wall time); the runaway limit is %v of CPU", what, cpu.Round(time.Millisecond), wall.Round(time.Millisecond), limit)
}

// spin burns d of CPU time: SEQ_SCENARIO_SLOW's scenario made slow on purpose,
// to show the runaway gate failing it.
func spin(d time.Duration) {
	for from := cpuTime(); cpuTime()-from < d; {
		for i := 0; i < 1_000_000; i++ {
			sink++
		}
	}
}

var sink int

// HangCPU is the CPU time a wait may burn before the scenario calls it a hang
// (TUI-099). A wait is on the condition itself, an event or the program's turn;
// the only limit it takes is against a spin that never ends, and that is CPU
// time, which a busy host does not stretch the way it stretches a wall clock:
// the same wait takes the same CPU on a quiet machine and on one at a load of 70.
// It counts the whole process (the scenarios beside this one too), so it is
// generous.
const HangCPU = 60 * time.Second

// cpuTime is the CPU time this process has used, user and system.
func cpuTime() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// hang is the start of a wait's CPU budget.
type hang struct{ from time.Duration }

func startHang() hang { return hang{cpuTime()} }

// over says the process has used more than HangCPU since the wait began.
func (h hang) over() bool { return cpuTime()-h.from > HangCPU }
