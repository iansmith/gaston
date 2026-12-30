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

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	macTarget = "--target=arm64-apple-macos13"
	macCC     = "/usr/bin/cc"
	// macMin has cc compile for the system that gaston's target names:
	// by default it compiles for the one it runs on, and the headers of the
	// SDK declare by that.
	macMin = "-mmacosx-version-min=13.0"
)

// forMacOS makes the run one for macOS.
func forMacOS() {
	macos = true
	refName, baseline = "cc", "results-macos.txt"
	refFlags = append(slices.DeleteFunc(slices.Clone(refFlags), func(f string) bool { return f == "-static" }), macMin)
	toolFlags = []string{"-w"}
}

// macLeftOut is the programs of the list for Linux that are not run for
// macOS, and why.
var macLeftOut = map[string]string{
	"tcc":                "TinyCC 0.9.27 writes ELF and has no target for arm64 macOS",
	"tcc-no-clear-cache": "TinyCC",
	"tcc-self":           "TinyCC",
	"tcc-tests2":         "TinyCC",
	// test_utf8 and test_back print __LINE__ in a macro call that takes
	// more than one line. clang has the line where the call begins and gcc,
	// as gaston, the one where it ends. onig-no-ucn is the other six tests.
	"onig": "two tests print the line of a macro call of several lines, which clang and gcc count differently",
}

// The members of struct stat for the times of a file: POSIX's names are not
// in the headers of macOS, which has these under _DARWIN_C_SOURCE.
var macStatTimes = []string{"-D_DARWIN_C_SOURCE", "-Dst_atim=st_atimespec", "-Dst_mtim=st_mtimespec", "-Dst_ctim=st_ctimespec"}

// ltmUnused is the four functions that LibTomMath calls for random bytes on
// other systems. Each call is behind a condition that is constant and false:
// gcc and gaston leave it out, and clang without optimization keeps it, so
// the linker of the reference build asks for the functions.
const ltmUnused = "ours/ltm-unused.c"

// ltmIEEE has both builds of LibTomMath take a double apart by its bits. The
// package does that where __STDC_IEC_559__ or __GCC_IEC_559 is defined, and
// has no mp_set_double otherwise. gaston predefines the second, as gcc does;
// clang predefines neither.
const ltmIEEE = "-D__STDC_IEC_559__=1"

// macChanges is what a program of the list for Linux needs for macOS: what
// its configure script answers there, where the harness has the answers for
// Linux with musl.
var macChanges = map[string]func(p *program){
	"sbase": func(p *program) {
		p.cflags = append(p.cflags, macStatTimes...)
		// POSIX took chroot out, and with _XOPEN_SOURCE=700 the headers of
		// macOS do not declare it.
		p.bins = slices.DeleteFunc(p.bins, func(b binary) bool { return b.name == "chroot" })
		// Three tools do what is undefined, and the program of cc is stopped
		// for it on a Mac: ed copies the name of its file onto itself with
		// strcpy, which the C library checks, and sha224sum and
		// sha512-224sum write a longer digest into their buffer on the stack,
		// which clang guards.
		stopped := []string{"./ed", "./sha224sum", "./sha512-224sum"}
		p.steps = slices.DeleteFunc(p.steps, func(s step) bool { return slices.Contains(stopped, s.argv[0]) })
	},
	"pdpmake": func(p *program) {
		p.cflags = append(p.cflags, macStatTimes...)
		// A make that another make starts reads its options twice, from
		// MAKEFLAGS and from its arguments, and make.h starts getopt again
		// in between as GNU's wants it: with the getopt of macOS the second
		// reading finds nothing, and the make has no makefile.
		p.steps = slices.DeleteFunc(p.steps, func(s step) bool { return slices.Contains(s.argv, "sub") })
	},
	"oksh": func(p *program) {
		p.cflags = []string{"-DEMACS", "-DVI"}
		p.gen = map[string]string{"pconfig.h": "ours/oksh-pconfig-macos.h"}
	},
	"dash": func(p *program) {
		p.gen = map[string]string{"config.h": "ours/dash-config-macos.h", "config-linux.h": "ours/dash-config.h"}
	},
	"bmake": func(p *program) {
		// "missing" has a <sys/cdefs.h> for a system without one, which the
		// headers of the SDK must not find in place of their own.
		p.incs = []string{"gen", "."}
		p.gen = map[string]string{"config.h": "ours/bmake-config-macos.h", "config-linux.h": "ours/bmake-config.h"}
		for i, f := range p.cflags {
			if strings.HasPrefix(f, "-DMACHINE=") {
				p.cflags[i] = `-DMACHINE="arm64"`
			} else if strings.HasPrefix(f, "-DMACHINE_ARCH=") {
				p.cflags[i] = `-DMACHINE_ARCH="arm"`
			}
		}
	},
	"jq": func(p *program) {
		no := []string{"-DHAVE_DREM=1", "-DHAVE_EXP10=1", "-DHAVE_POW10=1", "-DHAVE_SIGNIFICAND=1", "-DHAVE_TM___TM_GMT_OFF=1"}
		p.cflags = slices.DeleteFunc(p.cflags, func(f string) bool { return slices.Contains(no, f) })
		// configure has -pthread among the flags there, with which clang
		// defines _REENTRANT: <math.h> declares lgamma_r under it.
		p.cflags = append(p.cflags, "-DHAVE___EXP10=1", "-D_DARWIN_C_SOURCE=1", "-D_REENTRANT")
		// jq-run.jq calls every function of libm that jq has with musl, and
		// jq stops at one that it was built without. lgamma_r it has, but
		// at 0 the one of macOS does not write the sign, and jq prints the
		// int it never set: what was on the stack, another number in each
		// build.
		setup := p.setup
		p.setup = func(src, workloads, work string) error {
			if err := setup(src, workloads, work); err != nil {
				return err
			}
			return cut(filepath.Join(work, "jq-run.jq"), " pow10: [$xs[] | pow10],", " significand: [$xs[] | significand],",
				` "drem",`, " drem($a; $b),", " lgamma_r: [$xs[] | lgamma_r],")
		}
	},
	"ltm":       ltmForMac,
	"ltm-32bit": ltmForMac,
	"ltc":       ltmForMac,
}

func ltmForMac(p *program) {
	p.cflags = append(p.cflags, ltmIEEE)
	for i := range p.bins {
		p.bins[i].sources = append(slices.Clone(p.bins[i].sources), ltmUnused)
	}
}

// cut takes each of the texts out of a file, once, and fails for one that is
// not there.
func cut(path string, texts ...string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, t := range texts {
		if bytes.Count(data, []byte(t)) != 1 {
			return fmt.Errorf("%s: not once in the file: %q", path, t)
		}
		data = bytes.Replace(data, []byte(t), nil, 1)
	}
	return os.WriteFile(path, data, 0o644)
}

// macPrograms is the programs for macOS, made of the list for Linux.
func macPrograms() []program {
	var out []program
	for _, p := range programs() {
		if _, left := macLeftOut[p.name]; left {
			continue
		}
		if change := macChanges[p.name]; change != nil {
			p.cflags, p.bins, p.steps = slices.Clone(p.cflags), slices.Clone(p.bins), slices.Clone(p.steps)
			change(&p)
		}
		out = append(out, p)
	}
	return out
}
