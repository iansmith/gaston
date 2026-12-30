package main

// macos.go: the programs for macOS (GAST-159), run on a Mac with -macos.
//
// The reference is the cc of the Mac, which is Apple's clang, and gaston is
// given --target=arm64-apple-macos13. The rule is the one for Linux: both
// builds run the workload, and standard output, standard error, exit status
// and the files written are the same bytes. Nothing is static and no C
// library is built: both builds link with the library of the system.
//
// The programs are those of the list for Linux that are ported, each with
// what it needs for macOS. One that is left out is in macLeftOut with the
// reason. The baseline is a file of its own, results-macos.txt.

import "slices"

const (
	macTarget = "--target=arm64-apple-macos13"
	macCC     = "/usr/bin/cc"
)

// forMacOS makes the run one for macOS.
func forMacOS() {
	macos = true
	refName, baseline = "cc", "results-macos.txt"
	refFlags = slices.DeleteFunc(slices.Clone(refFlags), func(f string) bool { return f == "-static" })
	toolFlags = []string{"-w"}
}

// macLeftOut is the programs of the list for Linux that are not run for
// macOS, and why.
var macLeftOut = map[string]string{
	"tcc":                "TinyCC 0.9.27 writes ELF and has no target for arm64 macOS",
	"tcc-no-clear-cache": "TinyCC",
	"tcc-self":           "TinyCC",
	"tcc-tests2":         "TinyCC",
}

// macPrograms is the programs for macOS, made of the list for Linux.
func macPrograms() []program {
	var out []program
	for _, p := range programs() {
		if _, left := macLeftOut[p.name]; !left {
			out = append(out, p)
		}
	}
	return out
}
