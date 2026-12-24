package rundir

import (
	"sync"
	"syscall"
)

// NoCoreDumps keeps the programs that a harness runs from dumping core; they
// inherit it from the harness. Where core_pattern pipes into a program (apport,
// on Ubuntu), a process that dies of a signal cannot be waited for until that
// program has taken its memory, and apport takes one crash at a time, about a
// second each: a crash that queued behind others outlived its time limit and
// was classed TIMEOUT, and every crash test paid for the dump. RLIMIT_CORE at 0
// does not stop a pipe; the kernel takes exactly 1 to mean that there is no
// dump. A hard limit of 0 cannot be raised, and is left alone.
var NoCoreDumps = sync.OnceValue(func() error {
	var lim syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &lim); err != nil || lim.Max == 0 {
		return err
	}
	lim.Cur = 1
	return syscall.Setrlimit(syscall.RLIMIT_CORE, &lim)
})
