package main

import "gaston/internal/muslsrc"

// probe_front2_test.go: what the second review of the front end asked for: more
// of the target's facts, and programs that show a neutral file which goes past them.

// With "turbo" the probe has a compare-and-swap of 16 bytes too, as x86-64 has with
// -mcx16.
func (f probeFeatures) atomics() (cas, lockFree int) {
	if f.turbo {
		return 31, 15
	}
	return 15, 15
}

// The attribute of the probe has no meaning, unless a case gives it one.
func (probeFront) attribute(string, string) (attrSites, string) { return 0, "" }

func (probeFront) libc() *muslsrc.Port { return probePort }

var probePort = &muslsrc.Port{Arch: "probe"}
