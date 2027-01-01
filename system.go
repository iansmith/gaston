package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
)

// system.go describes the operating system, ABI and object format selected
// for this command. The processor and its backends are defined in target.go.
//
// Which system a command means is chosen here too (chooseTarget): the one it
// names, and without a name the system that gaston runs on, if it is a Mac
// (GAST-161), and Linux anywhere else.

// objectFormat is how an object file or a program is written.
type objectFormat int

const (
	formatELF objectFormat = iota
	formatMachO
)

// system describes a target. Both targets are AArch64, little-endian and LP64;
// what is here is what the systems do differently with that.
type system struct {
	name   string // for messages
	macos  bool   // the types, the macros and the calling convention are those of macOS
	format objectFormat
	// symbolPrefix is put before the name of a C function or object in an
	// object file: main is _main on macOS.
	symbolPrefix string

	// The types.
	charSigned   bool     // plain char has the values of signed char
	wchar        TypeKind // wchar_t, and the elements of L"..."
	longDouble64 bool     // long double is double, in 8 bytes
	// unnamedBitsNoAlign: a bit-field without a name does not raise the
	// alignment of its structure, as it does by AAPCS64 (layout.go).
	unnamedBitsNoAlign bool
	// overAlignedBitsFit: clang tests fit from the original position,
	// even for over-aligned types. gcc handles naturally positioned
	// integer widths specially and tests after the field's alignment.
	overAlignedBitsFit bool
	// packDropsBitAlign: under #pragma pack a bit-field's own aligned
	// attribute that asks for more than the limit does not move the field;
	// gcc's rule moves it to the limit. clang's again.
	packDropsBitAlign bool
	// msBitfields: #pragma ms_struct and the attribute of that name ask for
	// the Microsoft layout of bit-fields, which clang has for this target.
	// gcc for AArch64 Linux ignores them, and so does gaston there.
	msBitfields bool

	// The calling convention where it leaves AAPCS64 (GAST-148; abi.go has
	// what each means for an argument).
	variadicOnStack bool // the unnamed arguments of a variadic function are all on the stack
	vaListPointer   bool // va_list is a pointer to the next of them, not AAPCS64's structure
	packedStackArgs bool // an argument on the stack takes its own size and alignment, not 8 bytes
	callerExtends   bool // the caller extends an argument that is narrower than int to 32 bits; gaston does for any target
	x18Reserved     bool // X18 is the system's and holds nothing of the program's
	wideInOddReg    bool // an argument of 16-byte alignment may start in an odd register
	noTrampolines   bool // the stack is never executable, so no code can be put on it

	// threadDescriptors: a thread-local variable is reached by a call through
	// its descriptor (emitThreadAddrTLV), not at a distance from a thread
	// pointer. It goes with the object file that has such descriptors.
	threadDescriptors bool

	// atexitDestructors: the system runs no list of destructors, so a
	// constructor registers them for the end of the program (macinit.go).
	atexitDestructors bool

	// inlineAtomics: every processor that the system runs on has the single
	// instructions for exchange, fetch-and-modify and compare-and-swap
	// (LSE), so the code has them and calls no helper that chooses at run
	// time (lseatomics.go).
	inlineAtomics bool

	// What the system lets a program be.
	hasStatic bool // it can be linked without a dynamic linker
	alwaysPIC bool // all code is position independent, whatever -fno-pic says
}

var linuxSystem = &system{name: "Linux", format: formatELF, wchar: TypeUnsignedInt, hasStatic: true}

var macosSystem = &system{
	name: "macOS", macos: true, format: formatMachO, symbolPrefix: "_",
	charSigned: true, wchar: TypeInt, longDouble64: true, unnamedBitsNoAlign: true, overAlignedBitsFit: true, packDropsBitAlign: true, msBitfields: true,
	variadicOnStack: true, vaListPointer: true, packedStackArgs: true, callerExtends: true, x18Reserved: true,
	wideInOddReg: true, noTrampolines: true, threadDescriptors: true, atexitDestructors: true, inlineAtomics: true,
	alwaysPIC: true,
}

// macosELFSystem is the target for macOS in the object files of Linux: the
// types, the macros and the calling convention of macOS, in ELF, with the
// symbol names and the linker of Linux. clang has it under the same name,
// arm64-apple-macos-elf. No system runs such a program as its own; Linux runs
// one that calls nothing of a C library with a char, a variadic function or
// arguments on the stack. It is for the tests of the calling convention
// (maccall_test.go), which on Linux link gaston's functions with clang's and
// run them.
var macosELFSystem = func() *system {
	s := *macosSystem
	s.name, s.format, s.symbolPrefix, s.hasStatic, s.alwaysPIC = "macOS in ELF", formatELF, "", true, false
	s.threadDescriptors, s.atexitDestructors, s.inlineAtomics = false, false, false
	return &s
}()

// targetSystem is the target of the command. parseArgs sets it.
var targetSystem = linuxSystem

// targetVariable is the environment variable that names the target of a
// command that names none.
const targetVariable = "GASTON_TARGET"

// defaultTarget is the name of the target of a command that names none, ""
// for Linux: what $GASTON_TARGET names, or on a Mac the Mac, as the cc of the
// Mac makes programs for it (GAST-161). The variable is for whoever has
// gaston make Linux programs on a Mac, as it did before it made programs for
// macOS, with a build system that takes a compiler and no options.
func defaultTarget() string {
	if name := os.Getenv(targetVariable); name != "" {
		return name
	}
	if runtime.GOOS == "darwin" {
		return macosTargetName
	}
	return ""
}

// appleArch describes a processor supported by the macOS backend.
type appleArch struct {
	name, cpu string   // spelling for -arch and the default processor
	defines   []string // additional predefined macros
}

// macosTargetName is how the target for macOS is asked for.
var macosTargetName = targets[0].apple.name + "-apple-macos"

// osVersion is a version of macOS, as 13.4.1.
type osVersion struct{ major, minor, patch int }

// macosOldest is the oldest macOS that programs are made for: the linker writes
// the chained fix-ups that came with it, and not what was before them.
var macosOldest = osVersion{13, 0, 0}

// macosMin is the oldest macOS that the program of this command is to run on:
// -mmacos-version-min or the version in the name of the target.
var macosMin = macosOldest

func (v osVersion) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

// number is the version as Apple's headers compare it: 130401 for 13.4.1.
func (v osVersion) number() int { return v.major*10000 + v.minor*100 + v.patch }

// darwin is the major version of the Darwin kernel of a macOS. It was 9 more
// than the number of the macOS until Apple took the year for that: macOS 26
// came after macOS 15, with Darwin 25.
func (v osVersion) darwin() int {
	if v.major >= 26 {
		return v.major - 1
	}
	return v.major + 9
}

// parseOSVersion reads a version of one to three numbers.
func parseOSVersion(s string) (osVersion, error) {
	var v osVersion
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return v, fmt.Errorf("'%s' is not a version", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || i > 0 && n > 99 || p[0] == '+' {
			return v, fmt.Errorf("'%s' is not a version", s)
		}
		*[]*int{&v.major, &v.minor, &v.patch}[i] = n
	}
	return v, nil
}

// supportedMacOS refuses the versions that gaston makes no programs for.
func supportedMacOS(v osVersion) error {
	switch {
	case v.major < macosOldest.major:
		return fmt.Errorf("macOS %d is not supported: the oldest is macOS %d", v.major, macosOldest.major)
	case v.major > 15 && v.major < 26:
		return fmt.Errorf("there is no macOS %d: macOS 26 came after macOS 15", v.major)
	}
	return nil
}

// parseSystemName reads the name of a target, as --target takes it: the triple of
// clang or of GCC's configure. For macOS it returns the version in the name,
// if it has one; for Linux, whether the name asks for musl.
func parseSystemName(name string) (sys *system, version *osVersion, musl bool, err error) {
	unknown := func() (*system, *osVersion, bool, error) {
		return nil, nil, false, fmt.Errorf("unknown target '%s': gaston makes programs for %s, "+
			"%s and %s", name, tgt.triple(false), tgt.triple(true), macosTargetName)
	}
	if name == tgt.name || name == tgt.triple(true) || name == tgt.triple(false) {
		return linuxSystem, nil, name == tgt.triple(true), nil
	}
	parts := strings.Split(name, "-")
	if len(parts) < 2 {
		return unknown()
	}
	if !tgt.matchesArch(parts[0]) {
		return nil, nil, false, fmt.Errorf("target '%s': gaston makes code for %s only", name, targets[0].apple.name)
	}
	rest := parts[1:]
	if rest[0] == "apple" {
		if tgt.apple == nil {
			return unknown()
		}
		apple := macosSystem
		if len(rest) == 3 && rest[2] == "elf" {
			apple, rest = macosELFSystem, rest[:2]
		}
		if len(rest) != 2 {
			return unknown() // arm64-apple-ios-simulator and the like
		}
		os, darwin := rest[1], false
		if v, ok := strings.CutPrefix(os, "macosx"); ok {
			os = v
		} else if v, ok := strings.CutPrefix(os, "macos"); ok {
			os = v
		} else if v, ok := strings.CutPrefix(os, "darwin"); ok {
			os, darwin = v, true
		} else {
			return unknown()
		}
		if os == "" {
			return apple, nil, false, nil
		}
		v, err := parseOSVersion(os)
		if err != nil {
			return nil, nil, false, fmt.Errorf("target '%s': %w", name, err)
		}
		if darwin {
			// The kernel's version says which macOS, and no more than that.
			switch {
			case v.major >= 25:
				v = osVersion{major: v.major + 1}
			case v.major >= 20:
				v = osVersion{major: v.major - 9}
			default:
				return nil, nil, false, fmt.Errorf("target '%s': Darwin %d is not supported: the oldest is Darwin %d, of macOS %d",
					name, v.major, macosOldest.darwin(), macosOldest.major)
			}
		}
		if err := supportedMacOS(v); err != nil {
			return nil, nil, false, fmt.Errorf("target '%s': %w", name, err)
		}
		return apple, &v, false, nil
	}
	if rest[0] == "unknown" || rest[0] == "pc" || rest[0] == "none" {
		rest = rest[1:]
	}
	switch strings.Join(rest, "-") {
	case "linux-gnu", "linux":
		return linuxSystem, nil, false, nil
	case "linux-musl":
		return linuxSystem, nil, true, nil
	}
	return unknown()
}

// targetOptions is what the command says about the target, as it was written.
type targetOptions struct {
	target string // --target=, -target
	arch   string // -arch
	minArg string // -mmacos-version-min=13.0, the whole option
	min    osVersion

	// Where the headers of macOS are (sdk.go).
	isysroot   string   // -isysroot
	frameworks []string // -F, -iframework
	// sdkArg is the last option that is for macOS only, for a message:
	// one of those, of the linker's (macldrive.go), or -mcpu=apple-m1.
	sdkArg string
}

// targetOption takes the options that choose the target. take returns the
// argument after arg.
func (o *options) targetOption(arg string, take func() (string, error)) (bool, error) {
	t := &o.target
	var err error
	switch {
	case strings.HasPrefix(arg, "--target="):
		t.target = strings.TrimPrefix(arg, "--target=")
	case arg == "-target" || arg == "--target":
		t.target, err = take()
	case arg == "-arch":
		t.arch, err = take()
	case strings.HasPrefix(arg, "-mmacos-version-min="), strings.HasPrefix(arg, "-mmacosx-version-min="):
		_, value, _ := strings.Cut(arg, "=")
		t.minArg = arg
		if t.min, err = parseOSVersion(value); err != nil {
			err = fmt.Errorf("%s: %w", arg, err)
		}
	default:
		return o.sdkOption(arg, take)
	}
	if err == nil && (arg == "-target" || arg == "--target" || strings.HasPrefix(arg, "--target=")) && t.target == "" {
		err = fmt.Errorf("%s: no target named", arg)
	}
	return true, err
}

// chooseTarget sets the target from the options, after all of them are read:
// what one of them means depends on the others.
func (o *options) chooseTarget() error {
	targetSystem, macosMin, macHeaders = linuxSystem, macosOldest, macSDK{}
	t := &o.target
	// A command that names no target has the default one. -musl asks for
	// Linux whatever that is, as it did before gaston made programs for
	// macOS: musl is a C library for Linux, and "gaston -musl" is how a
	// Linux program was always asked for.
	name, byDefault := t.target, false
	if name == "" && !o.musl {
		name, byDefault = defaultTarget(), true
	}
	var named *osVersion
	if name != "" {
		sys, version, musl, err := parseSystemName(name)
		if err != nil {
			if byDefault {
				return fmt.Errorf("%s: %w", targetVariable, err)
			}
			return err
		}
		targetSystem, named = sys, version
		if musl {
			o.musl = true
		}
	}
	if !targetSystem.macos {
		// Apple's options say nothing to another system.
		switch {
		case t.arch != "":
			return fmt.Errorf("-arch %s: only with the target for macOS, --target=%s", t.arch, macosTargetName)
		case t.minArg != "":
			return fmt.Errorf("%s: only with the target for macOS, --target=%s", t.minArg, macosTargetName)
		case t.sdkArg != "":
			return fmt.Errorf("%s: only with the target for macOS, --target=%s", t.sdkArg, macosTargetName)
		}
		return nil
	}
	tgt = tgt.forSystem(targetSystem)
	if t.arch != "" && t.arch != tgt.apple.name {
		return fmt.Errorf("-arch %s: gaston makes code for %s only", t.arch, tgt.apple.name)
	}
	switch {
	case named != nil:
		macosMin = *named
		if t.minArg != "" && t.min != *named {
			// As clang does: the name of the target has the last word.
			o.note("%s ignored: the target '%s' names the version", t.minArg, name)
		}
	case t.minArg != "":
		if err := supportedMacOS(t.min); err != nil {
			return fmt.Errorf("%s: %w", t.minArg, err)
		}
		macosMin = t.min
	}
	// Apple headers use feature macros for the baseline processor.
	if !o.archGiven && !o.cpuGiven {
		cpu := "cpu=" + tgt.apple.cpu
		if err := tgt.front.machineOption(o, "-m"+cpu, cpu); err != nil {
			return err
		}
	}
	// What is for Linux only.
	if o.asmMode {
		return errors.New("-asm: the text for the Plan 9 assembler is written for Linux only")
	}
	if o.musl {
		return errors.New("-musl: musl is a C library for Linux; a program for macOS uses the library of macOS")
	}
	for _, kind := range []struct {
		asked bool
		name  string
	}{{o.link.static, "-static"}, {o.link.staticPIE, "-static-pie"}} {
		if kind.asked && !targetSystem.hasStatic {
			return fmt.Errorf("%s: %s has no static executables: every program is linked with its dynamic linker",
				kind.name, targetSystem.name)
		}
	}
	// The options that the description of the target stands for.
	if targetSystem.longDouble64 {
		useLongDouble64 = true // as with -mlong-double-64
	}
	if targetSystem.alwaysPIC && picMode == picNone {
		picMode, picLevel = picPIC, 2
	}
	// The headers of gaston's own C libraries are not for macOS: -nostdinc
	// is how the rest of the compiler knows. A program for macOS has the
	// headers that gaston gives it and those of the SDK (sdk.go), unless the
	// command itself said -nostdinc.
	own := !noStdInc
	noStdInc = true
	if own {
		sdk, err := findMacSDK(t.isysroot)
		if err != nil {
			return err
		}
		macHeaders = sdk
	}
	macHeaders.own, macHeaders.frameworks = own, t.frameworks
	return nil
}

// notWrittenForMacOS is the error of a command that needs what gaston does not
// make for macOS yet. It preprocesses and checks a file, writes its object
// file (-c), assembles (asmmacho.go) and links a program (macldout.go); -S is
// what it is for Linux (assemblyProbe).
// For macOS in ELF, which is for tests, nothing is linked: the C libraries
// that it would link are for Linux, and a program would call their printf
// with the arguments where macOS has them.
func (o *options) notWrittenForMacOS() error {
	if !targetSystem.macos || o.preprocStdout || o.preprocFile || o.syntaxOnly || o.deps.only || o.deps.onlyUser {
		return nil
	}
	if targetSystem.format == formatMachO {
		return nil
	}
	if !o.compileOnly && !o.assemblyOnly {
		return fmt.Errorf("--target=%s-elf is for the tests of the calling convention: it writes object files (-c) "+
			"and links no program, since the C libraries of gaston are for Linux", macosTargetName)
	}
	return nil
}

// machine is the name of the target for -dumpmachine.
func (s *system) machine(musl bool) string {
	switch {
	case s == macosELFSystem:
		return fmt.Sprintf("%s-apple-darwin%d-elf", tgt.apple.name, macosMin.darwin())
	case s.macos:
		return fmt.Sprintf("%s-apple-darwin%d", tgt.apple.name, macosMin.darwin())
	}
	return tgt.triple(musl)
}

// describe is the target in a sentence of --version.
func (s *system) describe() string {
	switch {
	case s == macosELFSystem:
		return "C compiler for " + tgt.apple.name + " macOS; this target is for tests, the code of macOS in ELF"
	case s.macos:
		return "C compiler for " + tgt.apple.name + " macOS"
	}
	return "C compiler for " + tgt.title + " Linux"
}

// macros are the predefined macros of the target where they are not those of
// Linux, as directives to read after those. For macOS they are clang's there,
// for what gaston has (mac_test.go compares the two).
func (s *system) macros() string {
	if !s.macos {
		return ""
	}
	var b strings.Builder
	undef := func(names ...string) {
		for _, n := range names {
			b.WriteString("#undef " + n + "\n")
		}
	}
	define := func(name, value string) {
		undef(strings.SplitN(name, "(", 2)[0])
		b.WriteString("#define " + name + " " + value + "\n")
	}
	// The system.
	undef("__linux__", "__linux", "linux", "__unix__", "__unix", "unix", "__gnu_linux__", "__ELF__")
	for _, n := range []string{"__APPLE__", "__MACH__", "__DYNAMIC__"} {
		define(n, "1")
	}
	for _, n := range tgt.apple.defines {
		define(n, "1")
	}
	// Apple's own compiler, by the number that clang gives: the headers ask
	// for it beside __GNUC__ to know a compiler for macOS that is not
	// clang (<TargetConditionals.h>).
	define("__APPLE_CC__", "6000")
	min := strconv.Itoa(macosMin.number())
	define("__ENVIRONMENT_MAC_OS_X_VERSION_MIN_REQUIRED__", min)
	define("__ENVIRONMENT_OS_VERSION_MIN_REQUIRED__", min)
	define("__USER_LABEL_PREFIX__", s.symbolPrefix)
	// No type is aligned to more than 8 bytes without being told to.
	define("__BIGGEST_ALIGNMENT__", "8")

	// char is signed.
	undef("__CHAR_UNSIGNED__")

	// wchar_t and wint_t are int.
	define("__WCHAR_TYPE__", "int")
	define("__WINT_TYPE__", "int")
	define("__WCHAR_MAX__", "0x7fffffff")
	define("__WCHAR_MIN__", "(-__WCHAR_MAX__ - 1)")
	define("__WINT_MAX__", "0x7fffffff")
	define("__WINT_MIN__", "(-__WINT_MAX__ - 1)")

	// The 64-bit types are long long: int64_t, and with it the smallest and
	// the fastest of 64 bits. intmax_t, intptr_t and size_t stay long.
	for _, kind := range []string{"", "_LEAST", "_FAST"} {
		define("__INT"+kind+"64_TYPE__", "long long int")
		define("__UINT"+kind+"64_TYPE__", "long long unsigned int")
		define("__INT"+kind+"64_MAX__", "0x7fffffffffffffffLL")
		define("__UINT"+kind+"64_MAX__", "0xffffffffffffffffULL")
		for _, c := range "di" {
			define("__INT"+kind+"64_FMT"+string(c)+"__", `"ll`+string(c)+`"`)
		}
		for _, c := range "ouxX" {
			define("__UINT"+kind+"64_FMT"+string(c)+"__", `"ll`+string(c)+`"`)
		}
	}
	define("__INT64_C_SUFFIX__", "LL")
	define("__UINT64_C_SUFFIX__", "ULL")
	define("__INT64_C(c)", "c##LL")
	define("__UINT64_C(c)", "c##ULL")

	// What the headers of macOS write that only clang has as a word. The
	// words about pointers that may be null say nothing to the code; gaston
	// does not claim the feature (__has_feature(nullability) is 0), and the
	// headers then define them so themselves, where they are not defined yet.
	for _, n := range []string{"_Nullable", "_Nonnull", "_Null_unspecified", "_Nullable_result"} {
		define(n, "")
	}
	// A symbol that the other files of the program see and no other program.
	define("__private_extern__", `extern __attribute__((visibility("hidden")))`)

	// The fastest types of 16 and 32 bits are those of that size, where GCC
	// for Linux takes long.
	define("__INT_FAST16_TYPE__", "short int")
	define("__UINT_FAST16_TYPE__", "short unsigned int")
	define("__INT_FAST16_MAX__", "0x7fff")
	define("__UINT_FAST16_MAX__", "0xffff")
	define("__INT_FAST16_WIDTH__", "16")
	define("__INT_FAST32_TYPE__", "int")
	define("__UINT_FAST32_TYPE__", "unsigned int")
	define("__INT_FAST32_MAX__", "0x7fffffff")
	define("__UINT_FAST32_MAX__", "0xffffffffU")
	define("__INT_FAST32_WIDTH__", "32")

	// What the headers of picolibc ask the compiler.
	undef("_HAVE_LONG_DOUBLE_MATH", "__HAVE_LONG_DOUBLE_MATH", "_HAVE_BUILTIN_COPYSIGNL", "__HAVE_BUILTIN_COPYSIGNL",
		"_HAVE_FAST_FMA", "__HAVE_FAST_FMA", "_HAVE_ATTRIBUTE_NOINLINE", "__HAVE_ATTRIBUTE_NOINLINE",
		"_HAVE_BUILTIN_EXPECT", "__HAVE_BUILTIN_EXPECT", "__PICOLIBC_FALLTHROUGH", "__GNUCLIKE_PRAGMA_DIAGNOSTIC",
		"_ATTRIBUTE")
	return b.String()
}

// forSystem overlays the system ABI on a private copy of the processor facts.
func (t *target) forSystem(sys *system) *target {
	if !sys.macos {
		return t
	}
	mac := *t
	mac.facts.charSigned = sys.charSigned
	mac.facts.wcharSigned = sys.wchar == TypeInt
	mac.facts.unnamedBits = !sys.unnamedBitsNoAlign
	return &mac
}
