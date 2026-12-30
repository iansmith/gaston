package main

// macos.go: the execution tests for macOS (GAST-159), run on a Mac with
// -macos.
//
// For Linux the expectation is what gcc's program does with the C library of
// the host, and gaston's program has a library that is built for the run. A
// Mac has one C library, the system's, and its compiler is the reference
// there: the expectation is what the program of cc, Apple's clang, does, and
// gaston's program is compiled with the headers of the SDK and linked with
// the same library. Nothing is built for the run but gaston.
//
// gaston links its own object files. With -ld apple the cc of the Mac links
// them, which is Apple's ld: the same tests then say whether the object
// files are right for a linker that is not gaston's (GAST-149). The baseline
// is one for both, results-macos.txt.

const macTarget = "--target=arm64-apple-macos13"

// useMacOS sets cfg to build programs for macOS, linked by gaston or by the
// linker of the Mac.
func (cfg *config) useMacOS(ld string) {
	cfg.ref = "cc"
	cfg.headers = []string{macTarget}
	switch ld {
	case "gaston":
		cfg.linkMode = []string{macTarget}
	case "apple":
		cfg.linker, cfg.linkMode = cfg.ref, nil
	default:
		fatalf("unknown -ld %q", ld)
	}
}
