package main

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// flags.go: the options about code generation and linking. gaston does not
// optimize and makes static non-PIC executables. Each option
// GCC takes either does what it says, has nothing to do here (listed with why),
// is ignored with a warning, or is an error.

// note records a warning about an option, once.
func (o *options) note(format string, args ...any) {
	if msg := fmt.Sprintf(format, args...); !slices.Contains(o.notes, msg) {
		o.notes = append(o.notes, msg)
	}
}

func (o *options) ignored(arg, why string) {
	o.note("%s ignored: %s", arg, why)
}

var (
	optLevel   = regexp.MustCompile(`^O([0-9]+|s|g|z|fast)?$`)
	debugLevel = regexp.MustCompile(`^g([0-3]|gdb[0-3]?|dwarf(32|64|-[2-5])?|z(=.*)?|no-.*|strict-dwarf|record-gcc-switches)?$`)
)

// debugAsked is a -g option that asks for debug information, with its level.
var debugAsked = regexp.MustCompile(`^g(?:gdb|dwarf(?:-5)?)?([0-3])?$`)

// pathMaps are the options that change the beginning of file names, and where
// what they say goes.
var pathMaps = map[string][]*[]prefixMap{
	"fdebug": {&debugPrefixes}, "fmacro": {&macroPrefixes}, "ffile": {&debugPrefixes, &macroPrefixes},
}

// prefixMapOption handles -ffile-prefix-map=OLD=NEW and the two like it.
func prefixMapOption(name string) (handled bool, err error) {
	what, value, _ := strings.Cut(name, "-prefix-map=")
	maps := pathMaps[what]
	if maps == nil || what == name {
		return false, nil
	}
	from, to, ok := strings.Cut(value, "=")
	if !ok {
		return true, fmt.Errorf("invalid argument '%s' to '-%s-prefix-map'", value, what)
	}
	for _, m := range maps {
		*m = append(*m, prefixMap{from, to})
	}
	return true, nil
}

// oldDwarf reports whether arg, -gdwarf-N or the assembler's --gdwarf-N, asks
// for a version of DWARF before 5, and which. Debug information of gaston is
// version 5 and no other, so that nothing is written in a form that was not
// asked for.
func oldDwarf(arg string) (version string, old bool) {
	v, ok := strings.CutPrefix(strings.TrimLeft(arg, "-"), "gdwarf-")
	return v, ok && (v == "2" || v == "3" || v == "4")
}

// harmlessF are the -f options with nothing to do, as regular expressions of
// what follows the f.
var harmlessF = regexp.MustCompile(`^(` + strings.Join([]string{
	// Only an optimization would make use of a definition that another library
	// cannot replace.
	`(no-)?semantic-interposition`, `(no-)?section-anchors`,
	// Optimizations, which gaston does not make, or permissions it does not
	// use. Most are named in gccOptimizerOptions.
	`(no-)?omit-frame-pointer`, `(no-)?optimize-sibling-calls`, `(no-)?align-(functions|loops|jumps|labels)(=.*)?`,
	`(no-)?strict-aliasing`, `(no-)?strict-overflow`, `wrapv`, `(no-)?delete-null-pointer-checks`,
	`(no-)?guess-branch-probability`,
	`(no-)?merge(-all)?-constants`, `(no-)?builtin(-.*)?`, `strict-flex-arrays(=.*)?`,
	`(no-)?(fast-math|unsafe-math-optimizations|finite-math-only|signed-zeros|trapping-math|math-errno|associative-math|reciprocal-math)`,
	// Floating point is computed as written: nothing is contracted or folded
	// across the rounding mode.
	`(no-)?rounding-math`, `(no-)?signaling-nans`, `fp-contract=.*`, `excess-precision=(fast|standard)`,
	// Sections per function only help --gc-sections make the output smaller.
	`(no-)?function-sections`, `(no-)?data-sections`,
	// Off is how gaston is.
	`no-stack-protector`, `no-stack-check`, `no-stack-clash-protection`, `no-exceptions`, `no-lto`,
	`no-sanitize.*`, `no-profile.*`, `no-test-coverage`, `no-analyzer.*`, `no-openmp`, `no-openacc`,
	`no-trapv`, `cf-protection=none`,
	// Unwind tables serve debuggers and C++ exceptions.
	`(no-)?(asynchronous-)?unwind-tables`, `(no-)?ident`,
	// char is unsigned already, and a plain bit-field is signed.
	`unsigned-char`, `no-signed-char`, `signed-bitfields`, `no-unsigned-bitfields`,
	// The form of diagnostics.
	`(no-)?diagnostics-.*`, `message-length=.*`, `max-errors=.*`, `(no-)?show-column`,
}, "|") + `)$`)

// ignoredF are the -f options that ask for something gaston does not do, and
// without which the program still does what its source says.
var ignoredF = []struct{ pattern, why string }{
	{`stack-(protector|clash-protection|check|usage)`, "no stack protection or stack report"},
	{`profile|test-coverage|coverage|branch-probabilities`, "no instrumentation for profiles or coverage"},
	{`lto|use-linker-plugin|whole-program|fat-lto-objects`, "objects are ordinary ones, which a later link takes"},
	{`use-ld=`, "gaston links with its own linker"},
	{`exceptions|non-call-exceptions|handle-exceptions`, "no unwind information"},
	{`trivial-auto-var-init=`, "variables are not initialized for you"},
	{`harden-`, "no hardening"},
	{`patchable-function-entry=`, "functions have no space to patch"},
	{`(no-)?(rtti|permissive)`, "an option of C++"},
	{`analyzer`, "there is no analyzer"},
}

// refusedF are the -f options that change what a program does.
var refusedF = []struct{ pattern, why string }{
	{`sanitize`, "there are no sanitizers"},
	{`signed-char|no-unsigned-char`, "char is unsigned"},
	{`unsigned-bitfields|no-signed-bitfields`, "a plain bit-field is signed"},
	{`single-precision-constant`, "an unsuffixed constant is a double"},
	{`short-(enums|wchar)|pack-struct`, "the ABI cannot be changed"},
	{`open(mp|acc)`, "OpenMP and OpenACC are not supported"},
	{`trapv`, "overflow does not trap"},
	// The other values: 16 is about _Float16.
	{`excess-precision=`, "there is no _Float16; only fast and standard are"},
}

// The spellings gcc 13.3 takes of its optimization and dump options, one a
// line; a name ending in "=" takes a value. gaston does not optimize and
// writes no dumps, so there is nothing to do for one. Those that change what a
// program does are refused above, which is looked at first.
//
//go:embed testdata/gccopts/f.txt
var gccFOptionList string

var gccFOptions = func() map[string]bool {
	m := map[string]bool{}
	for _, line := range strings.Split(gccFOptionList, "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			m[line] = true
		}
	}
	return m
}()

// optimizerOption reports whether a -f option, without the f, is one of them.
func optimizerOption(rest string) bool {
	if name, _, valued := strings.Cut(rest, "="); valued {
		return gccFOptions[name+"="]
	}
	return gccFOptions[rest]
}

// codeOption handles an option about code or linking; arg is as written and
// name without its dashes. It reports whether arg is one.
func (o *options) codeOption(arg, name string) (bool, error) {
	refuse := func(why string) (bool, error) {
		return true, fmt.Errorf("%s: not supported: %s", arg, why)
	}
	switch name {
	case "s":
		o.strip = true // no symbol table (execsymtab.go); a relocatable link refuses it
	case "pipe", "cpp", "static-libgcc":
		// -cpp asks for preprocessing, which every C file gets. There is no
		// libgcc to take a static one of: what gcc has there the linker
		// supplies.
	case "static", "no-pie", "pie", "shared", "static-pie", "rdynamic":
		o.link.option(name) // dynopt.go
	case "r":
		o.relocatable = true
	case "nostdlib":
		o.noStdLib, o.noStartFiles, o.noDefaultLibs = true, true, true
	case "nodefaultlibs":
		o.noDefaultLibs = true
	case "nostartfiles":
		o.noStartFiles = true
	case "v", "verbose":
		o.verbose = true
	case "pthread":
		o.defines = append(o.defines, "_REENTRANT")
	case "ansi":
		cStd, _ = parseCStandard("c90")
	case "H", "dD", "dN", "dI", "dU":
		o.ignored(arg, "not implemented")
	case "coverage":
		o.ignored(arg, "no instrumentation for profiles or coverage")
	case "gsplit-dwarf":
		o.ignored(arg, "the debug information is in the object file")
	case "fcommon", "fno-common":
		o.common = name == "fcommon"
	case "fno-gnu89-inline":
		gnu89Inline = false
	case "fdollars-in-identifiers", "fno-dollars-in-identifiers":
		noDollars = name == "fno-dollars-in-identifiers"
	default:
		if handled, err := o.picOption(name); handled {
			return true, err
		}
		if handled, err := prefixMapOption(name); handled {
			return true, err
		}
		switch {
		case name == "":
			return false, nil
		case name[0] == 'O':
			if !optLevel.MatchString(name) {
				return true, fmt.Errorf("unrecognized command-line option '%s'", arg)
			}
			ofast = name == "Ofast"
		case name[0] == 'g':
			if !debugLevel.MatchString(name) {
				return true, fmt.Errorf("unrecognized debug output level '%s'", arg)
			}
			if v, old := oldDwarf(arg); old {
				return true, fmt.Errorf("%s: DWARF version %s is not supported, only version 5", arg, v)
			}
			// The last level counts.
			if m := debugAsked.FindStringSubmatch(name); m != nil {
				debugInfo, debugBrief = m[1] != "0", m[1] == "1"
			}
		case name[0] == 'm':
			return true, o.machineOption(arg, name[1:])
		case name[0] == 'f':
			rest := name[1:]
			// Noted for the predefined macros; accepted or not as below.
			if new(fpState).set(rest) {
				floatingOptions = append(floatingOptions, rest)
			}
			if harmlessF.MatchString(rest) {
				return true, nil
			}
			for _, f := range refusedF {
				if regexp.MustCompile(`^(` + f.pattern + `)`).MatchString(rest) {
					return refuse(f.why)
				}
			}
			for _, f := range ignoredF {
				if regexp.MustCompile(`^(` + f.pattern + `)`).MatchString(rest) {
					o.ignored(arg, f.why)
					return true, nil
				}
			}
			return optimizerOption(rest), nil
		default:
			return false, nil
		}
	}
	return true, nil
}

// The values gcc 13.3 takes for -march, its extensions, and -mcpu and -mtune.
// All run code for ARMv8.0, which is what gaston emits.
const (
	gccArches = `armv8-a armv8.1-a armv8.2-a armv8.3-a armv8.4-a armv8.5-a
armv8.6-a armv8.7-a armv8.8-a armv8-r armv9-a armv9.1-a armv9.2-a armv9.3-a native`
	gccExtensions = `fp simd crc lse fp16 rcpc rdma dotprod aes sha2 crypto sha3
sm4 fp16fml sve profile rng memtag sb ssbs predres sve2 sve2-sm4 sve2-aes sve2-sha3
sve2-bitperm tme i8mm f32mm f64mm bf16 flagm pauth ls64 mops cssc`
	gccCPUs = `cortex-a34 cortex-a35 cortex-a53 cortex-a57 cortex-a72 cortex-a73
thunderx thunderxt88p1 thunderxt88 octeontx octeontx81 octeontx83 thunderxt81
thunderxt83 ampere1 ampere1a emag xgene1 falkor qdf24xx exynos-m1 phecda
thunderx2t99p1 vulcan thunderx2t99 cortex-a55 cortex-a75 cortex-a76 cortex-a76ae
cortex-a77 cortex-a78 cortex-a78ae cortex-a78c cortex-a65 cortex-a65ae cortex-x1
cortex-x1c neoverse-n1 ares neoverse-e1 octeontx2 octeontx2t98 octeontx2t96
octeontx2t93 octeontx2f95 octeontx2f95n octeontx2f95mm a64fx tsv110 thunderx3t110
neoverse-v1 zeus neoverse-512tvb saphira cortex-a57.cortex-a53
cortex-a72.cortex-a53 cortex-a73.cortex-a35 cortex-a73.cortex-a53
cortex-a75.cortex-a55 cortex-a76.cortex-a55 cortex-r82 cortex-a510 cortex-a710
cortex-a715 cortex-x2 cortex-x3 neoverse-n2 cobalt-100 neoverse-v2 grace demeter
generic native`
)

// needsFPRegisters refuses what keeps a program off the floating-point and
// SIMD registers: gaston saves them in every variadic function.
const needsFPRegisters = "not supported: gaston uses the floating-point registers"

var harmlessM = regexp.MustCompile(`^(little-endian|cmodel=(tiny|small|large)|branch-protection=none|` +
	`(no-)?outline-atomics|(no-)?pc-relative-literal-loads|no-fix-cortex-a53-835769|` +
	`(no-)?omit-leaf-frame-pointer|abi=lp64)$`)

func (o *options) machineOption(arg, rest string) error {
	if harmlessM.MatchString(rest) {
		return nil
	}
	name, value, _ := strings.Cut(rest, "=")
	switch name {
	case "arch", "cpu", "tune":
		parts := strings.Split(value, "+")
		list := gccCPUs
		if name == "arch" {
			list = gccArches
		}
		if _, apple := appleCPUs[parts[0]]; apple && name != "arch" {
			// A processor of Macs, which clang has a name for and gcc
			// has not: for macOS only (chooseTarget).
			o.target.sdkArg = arg
		} else if !slices.Contains(strings.Fields(list), parts[0]) {
			return fmt.Errorf("unknown value '%s' for '-m%s'", value, name)
		}
		if name == "tune" && len(parts) > 1 {
			return fmt.Errorf("unknown value '%s' for '-m%s'", value, name)
		}
		noFP := false
		for _, ext := range parts[1:] {
			if !slices.Contains(strings.Fields(gccExtensions), strings.TrimPrefix(ext, "no")) {
				return fmt.Errorf("invalid feature modifier '%s' in '%s'", ext, arg)
			}
			switch ext {
			case "nofp":
				noFP = true
			case "fp", "simd":
				noFP = false
			}
		}
		if noFP {
			return fmt.Errorf("%s: %s", arg, needsFPRegisters)
		}
		o.machineArch(name, value)
		return nil
	}
	switch {
	case rest == "general-regs-only":
		return fmt.Errorf("%s: %s", arg, needsFPRegisters)
	case rest == "long-double-128":
		useLongDouble64 = false
	case name == "branch-protection" || name == "tls-dialect":
		o.ignored(arg, "no effect on the code gaston emits")
	case rest == "fix-cortex-a53-843419" || rest == "no-fix-cortex-a53-843419":
		o.noA53Fix = strings.HasPrefix(rest, "no-") // the linker's (erratum.go)
	case rest == "fix-cortex-a53-835769":
		o.ignored(arg, "gaston has no workaround for this erratum")
	case rest == "strict-align":
		strictAlign = true
		o.note("%s: gaston still reads and writes members of packed structures unaligned, "+
			"and copies structures and unions several bytes at a time whatever their alignment", arg)
	case rest == "no-strict-align":
		strictAlign = false
	case name == "abi":
		return fmt.Errorf("%s: not supported: only the lp64 ABI is", arg)
	default:
		return fmt.Errorf("unrecognized command-line option '%s'", arg)
	}
	return nil
}
