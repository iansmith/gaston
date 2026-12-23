package main

import (
	"errors"
	"slices"
)

var (
	errPasses   = errors.New("the test passes with no object replaced")
	errNotFixed = errors.New("the test fails even with every object replaced")
)

// minimalFix returns a minimal set of units whose replacement makes the test
// pass, given an oracle that says whether it passes with a set replaced.
//
// It assumes that replacing more never breaks what replacing less fixed: then
// the smallest prefix of the candidates that, with the units already known to
// be needed, makes the test pass ends in another needed unit, found by binary
// search. Each needed unit costs about log2(len(units)) runs. The result is
// checked afterwards: a unit the test also passes without is dropped, so the
// set returned is minimal even when the assumption does not hold.
func minimalFix(units []string, passes func(replaced []string) (bool, error)) ([]string, error) {
	ok, err := passes(nil)
	if err != nil {
		return nil, err
	}
	if ok {
		return nil, errPasses
	}
	if ok, err = passes(units); err != nil {
		return nil, err
	} else if !ok {
		return nil, errNotFixed
	}

	var need []string
	candidates := units
	for {
		if ok, err = passes(need); err != nil {
			return nil, err
		} else if ok {
			break
		}
		// lo candidates are not enough, hi are.
		lo, hi := 0, len(candidates)
		for hi-lo > 1 {
			mid := (lo + hi) / 2
			ok, err = passes(append(slices.Clone(need), candidates[:mid]...))
			if err != nil {
				return nil, err
			}
			if ok {
				hi = mid
			} else {
				lo = mid
			}
		}
		if hi == 0 {
			return nil, errors.New("results are not repeatable: the candidates no longer make the test pass")
		}
		need = append(need, candidates[hi-1])
		candidates = candidates[:hi-1]
	}

	for i := 0; i < len(need) && len(need) > 1; {
		without := slices.Delete(slices.Clone(need), i, i+1)
		ok, err := passes(without)
		if err != nil {
			return nil, err
		}
		if ok {
			need, i = without, 0
		} else {
			i++
		}
	}
	slices.Sort(need)
	return need, nil
}
