package main

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// identity.go: what gaston says it is. It is not GCC: it takes GCC's options
// and predefines __GNUC__ for the headers that ask.

// version is gaston's own, from the revision it was built from.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}

// gnuVersion is __GNUC__.__GNUC_MINOR__.__GNUC_PATCHLEVEL__.
func gnuVersion() string {
	pp := newPreprocessorStdInc(nil, nil, true)
	var parts []string
	for _, name := range []string{"__GNUC__", "__GNUC_MINOR__", "__GNUC_PATCHLEVEL__"} {
		parts = append(parts, pp.defines[name].body[0].text)
	}
	return strings.Join(parts, ".")
}

func machine(musl bool) string {
	if musl {
		return "aarch64-linux-musl"
	}
	return "aarch64-linux-gnu"
}

func banner(musl bool) string {
	return fmt.Sprintf("gaston version %s (C compiler for AArch64 Linux)\nTarget: %s\n", version(), machine(musl))
}

// answer prints what an option that only asks a question wants.
func (o *options) answer() {
	switch o.query {
	case "dumpversion", "dumpfullversion":
		fmt.Println(gnuVersion())
	case "dumpmachine":
		fmt.Println(machine(o.musl))
	case "print-libgcc-file-name":
		fmt.Println("")
	}
}
