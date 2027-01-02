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
	// A plain bit-field is signed.
	`signed-bitfields`, `no-unsigned-bitfields`,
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
	case "mlong-double-128":
		useLongDouble64 = false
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
			return true, tgt.front.machineOption(o, arg, name[1:])
		case name[0] == 'f':
			rest := name[1:]
			// Noted for the predefined macros; accepted or not as below.
			if new(fpState).set(rest) {
				floatingOptions = append(floatingOptions, rest)
			}
			if isPlainCharOption(rest) {
				o.plainChar = append(o.plainChar, plainCharArg{arg: arg, rest: rest})
				return true, nil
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

type plainCharArg struct{ arg, rest string }

var plainCharNames = []struct {
	name   string
	signed bool
}{{"signed-char", true}, {"no-unsigned-char", true}, {"unsigned-char", false}, {"no-signed-char", false}}

func isPlainCharOption(rest string) bool {
	for _, o := range plainCharNames {
		if strings.HasPrefix(rest, o.name) {
			return true
		}
	}
	return false
}

// plainCharOption takes the options that say whether plain char is signed, by
// what follows the -f. This run then has a target with that fact. Where char is
// fixed, what begins as an option for the other kind is refused, with the reason.
func plainCharOption(rest string) (known bool, refused string) {
	for _, o := range plainCharNames {
		changes := o.signed != tgt.facts.charSigned
		switch {
		case changes && tgt.facts.charFixed:
			if strings.HasPrefix(rest, o.name) {
				return true, map[bool]string{true: "char is signed", false: "char is unsigned"}[!o.signed]
			}
		case rest == o.name:
			if changes {
				t := *tgt
				t.facts.charSigned = o.signed
				tgt = &t
			}
			return true, ""
		}
	}
	return false, ""
}
