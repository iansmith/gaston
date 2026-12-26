package main

import (
	"fmt"
	"slices"
	"sync"
)

// slowest are the packages that take longest, the longest first: with -shards
// they start before the others, so that none of them is left to run alone at
// the end. A name that is not here only makes a run longer.
var slowest = []string{"perl", "openssl", "python", "coreutils", "git", "busybox", "make", "tar"}

// startOrder is the order in which the selected packages are started: a
// package that another one needs, then the slowest, then the list's order.
func startOrder(selected []pkg) []int {
	rank := func(p pkg) int {
		if needed(selected, p.name) {
			return -1
		}
		if i := slices.Index(slowest, p.name); i >= 0 {
			return i
		}
		return len(slowest)
	}
	order := make([]int, len(selected))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return rank(selected[a]) - rank(selected[b]) })
	return order
}

// inShards calls build for each of the selected packages, up to n at a time
// and none before the one it needs is done, and done with what build returned,
// one call at a time and in the order of the packages. With n = 1 the packages
// are built in their order too, each reported before the next one starts.
func inShards[T any](selected []pkg, n int, build func(pkg) T, done func(pkg, T)) {
	order := startOrder(selected)
	if n <= 1 {
		for _, p := range selected {
			done(p, build(p))
		}
		return
	}
	finished := map[string]chan struct{}{}
	results := make([]chan T, len(selected))
	for i, p := range selected {
		finished[p.name] = make(chan struct{})
		results[i] = make(chan T, 1)
	}
	next := make(chan int, len(order))
	for _, i := range order {
		next <- i
	}
	close(next)
	var wg sync.WaitGroup
	for range min(n, len(selected)) {
		wg.Go(func() {
			for i := range next {
				p := selected[i]
				// The needed ones were all started before: this cannot wait
				// for a package that has no shard.
				if c := finished[p.needs]; c != nil {
					<-c
				}
				results[i] <- build(p)
				close(finished[p.name])
			}
		})
	}
	for i, p := range selected {
		done(p, <-results[i])
	}
	wg.Wait()
}

// checkNeeds is an error where a package needs one that itself needs another,
// which startOrder does not order.
func checkNeeds(all []pkg) error {
	for _, p := range all {
		if p.needs == "" {
			continue
		}
		i := slices.IndexFunc(all, func(q pkg) bool { return q.name == p.needs })
		if i < 0 {
			return fmt.Errorf("%s needs %s, which is not a package", p.name, p.needs)
		}
		if all[i].needs != "" {
			return fmt.Errorf("%s needs %s, which needs %s", p.name, p.needs, all[i].needs)
		}
	}
	return nil
}
