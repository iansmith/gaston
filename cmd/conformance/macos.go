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

const (
	macTarget = "--target=arm64-apple-macos13"
	macMin    = "-mmacosx-version-min=13.0"
)

// macRefFlags is what cc is given besides the flags of every test, so that it
// is to a Mac what gcc is to Linux. It compiles for the system that gaston's
// target names, where its default is the system it runs on. It does not join
// a multiplication and an addition into one instruction, which clang does
// without optimization and gcc does not. And it takes what the gcc of the
// reference for Linux takes with a warning and clang refuses: about half of
// gcc's tests have a function without a type or call one without a
// declaration.
var macRefFlags = []string{macMin, "-ffp-contract=off",
	"-Wno-implicit-int", "-Wno-implicit-function-declaration", "-Wno-int-conversion",
	"-Wno-incompatible-pointer-types", "-Wno-incompatible-function-pointer-types", "-Wno-return-mismatch"}

// useMacOS sets cfg to build programs for macOS, linked by gaston or by the
// linker of the Mac.
func (cfg *config) useMacOS(ld string) {
	cfg.ref, cfg.refFlags = "/usr/bin/cc", macRefFlags
	cfg.headers = []string{macTarget}
	switch ld {
	case "gaston":
		cfg.linkMode = []string{macTarget}
	case "apple":
		cfg.linker, cfg.linkMode = cfg.ref, []string{macMin}
	default:
		fatalf("unknown -ld %q", ld)
	}
}
