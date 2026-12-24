package main

import (
	"fmt"
	"slices"
)

// The stages that do not depend on each other run side by side. What they
// share is either written atomically or under the locks of internal/rundir;
// where it is not, one stage names the other in after, or is alone.

// weight is how many jobs a stage runs at once.
func (s stage) weight() int { return max(s.jobs, 1) }

// startable picks the stage to start next, -1 for none now: one whose stages
// before it are done and that fits beside those that run. A stage that is
// alone waits for all the stages before it, and those after it for it. Of the
// rest the longest starts first, so that it is not left to run by itself at the
// end. A stage of more jobs than the total runs when nothing else does, so a
// total of 1 is one stage after the other, in their order.
func startable(stages []stage, started, done []bool, total int) int {
	used, running := 0, 0
	for i, s := range stages {
		if started[i] && !done[i] {
			used, running = used+s.weight(), running+1
		}
	}
	best := -1
	for i, s := range stages {
		if s.alone && !done[i] {
			if !started[i] && !slices.Contains(done[:i], false) {
				return i
			}
			break // and nothing after it
		}
		if started[i] {
			continue
		}
		waits := slices.ContainsFunc(s.after, func(name string) bool {
			j := slices.IndexFunc(stages, func(t stage) bool { return t.name == name })
			return j >= 0 && !done[j]
		})
		if waits || running > 0 && used+s.weight() > total {
			continue
		}
		if best < 0 || total > 1 && s.minutes > stages[best].minutes {
			best = i
		}
	}
	return best
}

// checkOrder is an error where a stage waits for one that is not before it in
// the plan, so that a plan can always be run to its end.
func checkOrder(stages []stage) error {
	for i, s := range stages {
		for _, name := range s.after {
			j := slices.IndexFunc(stages, func(t stage) bool { return t.name == name })
			if j >= i {
				return fmt.Errorf("stage %s is to run after %s, which comes later", s.name, name)
			}
		}
	}
	return nil
}
