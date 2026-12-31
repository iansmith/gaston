package main

// macos.go: random programs for macOS (GAST-159), run on a Mac with -macos.
//
// The reference is the cc of the Mac, which is Apple's clang, and gaston is
// given --target=arm64-apple-macos13 and links its own object file. Both
// programs have the C library of the system, so nothing is static and no
// library is built. csmith is Homebrew's there, and its headers are where
// -headers says.

const (
	macTarget = "--target=arm64-apple-macos13"
	macCC     = "/usr/bin/cc"
)

// forMacOS makes the two builds of a seed those for macOS.
func (cfg *config) forMacOS() {
	// cc compiles for the system that gaston's target names, where its
	// default is the system it runs on. And it does not join a multiplication
	// and an addition into one instruction, which clang does without
	// optimization: gcc does not, and nor does gaston.
	cfg.refFlags = []string{"-mmacosx-version-min=13.0", "-ffp-contract=off"}
	cfg.gastonFlags = []string{macTarget}
	cfg.link = []string{macTarget, "-o", "gaston", "p.o"}
}
