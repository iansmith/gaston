package main

import (
	"fmt"
	"slices"
	"sync"
)

// slowest are the packages that take longest, the longest first: with -shards
// they start before the others, so that none of them is left to run alone at
// the end. A name that is not here only makes a run longer.
var slowest = []string{"make", "perl", "openssl", "python", "coreutils", "git", "busybox", "tar"}

// startOrder is the order in which the selected packages are started: a
// package that others need comes with the slowest of those, then the slowest,
// then the list's order.
func startOrder(selected []pkg) []int {
	rank := make([]int, len(selected))
	order := make([]int, len(selected))
	// From the end: those that need a package come after it in the list.
	for i, p := range slices.Backward(selected) {
		order[i] = i
		rank[i] = len(slowest)
		if j := slices.Index(slowest, p.name); j >= 0 {
			rank[i] = j
		}
		for j, q := range selected[i+1:] {
			if slices.Contains(q.needs, p.name) {
				// Before all that nothing waits for.
				rank[i] = min(rank[i], rank[i+1+j]-len(slowest)-1)
			}
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return rank[a] - rank[b] })
	return order
}

// inShards calls build for each of the selected packages, up to n at a time
// and none before those it needs are done, and done with what build returned,
// one call at a time and in the order of the packages. With n = 1 the packages
// are built in their order too, each reported before the next one starts.
func inShards[T any](selected []pkg, n int, build func(pkg) T, done func(pkg, T)) {
	if n <= 1 {
		for _, p := range selected {
			done(p, build(p))
		}
		return
	}
	var (
		mu       sync.Mutex
		changed  = sync.NewCond(&mu)
		waiting  = startOrder(selected)
		unbuilt  = map[string]bool{}
		results  = make([]chan T, len(selected))
		buildsOn = func(p pkg) bool {
			return slices.ContainsFunc(p.needs, func(name string) bool { return unbuilt[name] })
		}
	)
	for i, p := range selected {
		unbuilt[p.name] = true
		results[i] = make(chan T, 1)
	}
	// next is the first package that waits for no other, or false when all
	// have been started.
	next := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		for len(waiting) > 0 {
			at := slices.IndexFunc(waiting, func(i int) bool { return !buildsOn(selected[i]) })
			if at >= 0 {
				i := waiting[at]
				waiting = slices.Delete(waiting, at, at+1)
				return i, true
			}
			changed.Wait()
		}
		return 0, false
	}
	var wg sync.WaitGroup
	for range min(n, len(selected)) {
		wg.Go(func() {
			for i, ok := next(); ok; i, ok = next() {
				results[i] <- build(selected[i])
				mu.Lock()
				delete(unbuilt, selected[i].name)
				mu.Unlock()
				changed.Broadcast()
			}
		})
	}
	for i, p := range selected {
		done(p, <-results[i])
	}
	wg.Wait()
}

// checkNeeds is an error where a package needs one that does not come before
// it in the list.
func checkNeeds(all []pkg) error {
	seen := map[string]bool{}
	for _, p := range all {
		for _, name := range p.needs {
			if !seen[name] {
				return fmt.Errorf("%s needs %s, which is no package before it", p.name, name)
			}
		}
		seen[p.name] = true
	}
	return nil
}
