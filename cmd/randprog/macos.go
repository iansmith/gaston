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
	cfg.refFlags = nil
	cfg.gastonFlags = []string{macTarget}
	cfg.link = []string{macTarget, "-o", "gaston", "p.o"}
}
