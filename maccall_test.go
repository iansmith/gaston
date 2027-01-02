package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// maccall_test.go: the calling convention of macOS (GAST-148), tested on Linux.
//
// The tests of AAPCS64 (callconv_test.go) compile a file that calls and a file
// that is called with every pair of gaston and gcc, link the two and run them.
// These do the same for the convention of macOS with clang, which is its
// reference. clang writes the code of macOS into the object files of Linux when
// the target is named arm64-apple-macos13-elf, and gaston has the same target
// (macosELFSystem in target.go), so the pair links and runs on Linux. The
// files only call each other and testdata/abi/io.c, whose functions take one
// argument in a register: nothing of them needs the C library of a Mac.

// macELFTarget is the name of the target for clang.
const macELFTarget = "arm64-apple-macos13-elf"

// asSystem runs f with sys as the target.
func asSystem(sys *system, f func() error) error {
	defer func(sys *system, ld64 bool) { targetSystem, useLongDouble64 = sys, ld64 }(targetSystem, useLongDouble64)
	defer func(prev *target) { tgt = prev }(tgt)
	tgt = tgt.forSystem(sys)
	targetSystem, useLongDouble64 = sys, sys.longDouble64
	return f()
}

// abiGastonFor is gaston with sys as the target.
func abiGastonFor(sys *system) abiCC {
	return abiCC{"gaston", func(src, obj string) error {
		return asSystem(sys, func() error { return compileObjPath(src, obj, nil, "GASTON") })
	}}
}

// abiGastonMac is gaston for macOS in ELF.
func abiGastonMac() abiCC { return abiGastonFor(macosELFSystem) }

// abiClangMac compiles with clang for macOS in ELF.
func abiClangMac(opt string, defines ...string) abiCC {
	return abiCC{"clang" + opt, func(src, obj string) error {
		args := []string{"--target=" + macELFTarget, "-c", opt, "-w", "-ffreestanding", "-fno-builtin",
			"-fno-pic", "-fno-stack-protector", "-fno-asynchronous-unwind-tables",
			// A product of complex numbers in line, as gaston has it: the
			// function of clang's own library for it is not linked here.
			"-fcx-limited-range",
			// "edge" adds up in an int that overflows, and prints it.
			"-fwrapv",
			// What gcc takes with a warning and clang, by default, as an error.
			"-Wno-implicit-int", "-Wno-implicit-function-declaration", "-Wno-int-conversion"}
		for _, d := range defines {
			args = append(args, "-D"+d)
		}
		out, err := exec.Command("clang", append(args, "-o", obj, src)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("clang: %v\n%s", err, out)
		}
		return nil
	}}
}

// requireMacInterop skips unless a clang is here that writes the code of macOS
// into ELF, and this machine runs what is linked. With GASTON_REQUIRE_CLANG
// set, as the workflow of the tests sets it, the test fails instead: there
// clang is installed for these tests, and they must not pass by being skipped.
func requireMacInterop(t *testing.T) {
	t.Helper()
	missing := ""
	if !runsNatively() {
		missing = "a linux/arm64 host, or one that emulates it"
	} else if _, err := exec.LookPath("clang"); err != nil {
		missing = "clang in PATH"
	} else if err := exec.Command("clang", "--target="+macELFTarget, "-x", "c", "-c", "-o", os.DevNull, os.DevNull).Run(); err != nil {
		missing = "a clang that has the target " + macELFTarget
	}
	switch {
	case missing == "":
	case os.Getenv("GASTON_REQUIRE_CLANG") != "":
		t.Fatalf("GASTON_REQUIRE_CLANG is set, and the tests of the macOS calling convention need %s", missing)
	default:
		t.Skipf("the tests of the macOS calling convention need %s", missing)
	}
}

// TestMacOSCallInterop runs testdata/abi/<name>_caller.c against
// <name>_callee.c for every pair of gaston, clang -O0 and clang -O2, all for
// macOS. What clang -O0 prints with itself is what every pair must print.
func TestMacOSCallInterop(t *testing.T) {
	requireMacInterop(t)
	// GASTON is how a header knows that long double is the compiler's own and
	// not gcc's for Linux: on macOS that is so for clang as well.
	ccs := []abiCC{abiClangMac("-O0", "GASTON"), abiGastonMac(), abiClangMac("-O2", "GASTON")}
	for _, name := range []string{
		"scalar",
		"wide",
		"struct",
		"hfa",
		"va",
		"layout",
		"complex",
		"pack",
		"knr",
		"edge",
		// Not here, of callconv_test.go's: "unspec" passes arguments whose high
		// bits are not an extension of the low ones, which AAPCS64 lets a
		// caller do and macOS does not; "printf" calls the printf of gaston's
		// C library, which is for Linux; clang has neither the _Complex
		// __int128 of "complexint" nor gcc's conversions to the transparent
		// unions of "transparent".
	} {
		t.Run(name, func(t *testing.T) {
			macInterop(t, ccs, "testdata/abi/"+name+"_caller.c", "testdata/abi/"+name+"_callee.c")
		})
	}
	// The tests that are of macOS alone.
	for _, name := range []string{
		"extend", // who extends an argument and a result that is narrower than int
		"valist", // a va_list that one compiler starts and the other reads
		"odd",    // an argument of 16-byte alignment after an odd number of registers
		// And three of how a structure is laid out, which is the convention
		// too: both sides must find a member where the other put it.
		"nameless",  // bit-fields without a name
		"overalign", // bit-fields of a type that is aligned beyond its size
		"packalign", // bit-fields with an alignment of their own under #pragma pack
		"msstruct",  // the Microsoft layout of bit-fields
	} {
		t.Run(name, func(t *testing.T) {
			macInterop(t, ccs, "testdata/mac/"+name+"_caller.c", "testdata/mac/"+name+"_callee.c")
		})
	}
}

// macInterop links the two files for every pair of the compilers and requires
// what the first compiler prints with itself.
func macInterop(t *testing.T, ccs []abiCC, srcs ...string) {
	t.Helper()
	pairsAgree(t, runABIPaths, ccs, srcs)
}

// pairsAgree makes the program of srcs with every pair of the compilers, by
// run, and requires what the first compiler prints with itself.
func pairsAgree(t *testing.T, run func(*testing.T, []string, []abiCC) string, ccs []abiCC, srcs []string) {
	t.Helper()
	want := run(t, srcs, []abiCC{ccs[0], ccs[0]})
	if want == "" {
		t.Fatalf("the program of %s prints nothing", ccs[0].name)
	}
	for i, caller := range ccs {
		for j, callee := range ccs {
			if i == 0 && j == 0 {
				continue
			}
			t.Run(caller.name+"_calls_"+callee.name, func(t *testing.T) {
				if got := run(t, srcs, []abiCC{caller, callee}); got != want {
					t.Errorf("not what %s prints with itself: %s", ccs[0].name, firstDifference(got, want))
				}
			})
		}
	}
}

// TestMacOSNested: nested functions get the frame of the function around them
// in another register than X18, which a program for macOS never changes. The
// program says whether X18 kept a number through its calls; for Linux, whose
// chain is X18, the same program says that it did not, which is how this test
// knows that it would see the register change.
func TestMacOSNested(t *testing.T) {
	requireProgRunner(t)
	const src = "testdata/mac/nested.c"
	data, err := os.ReadFile("testdata/mac/nested.want")
	if err != nil {
		t.Fatal(err)
	}
	want := string(data)
	if !strings.HasSuffix(want, "\n1\n") {
		t.Fatal("nested.want does not end in the line that says X18 was kept")
	}
	if got := runABIPaths(t, []string{src}, []abiCC{abiGastonMac()}); got != want {
		t.Errorf("for macOS: %s", firstDifference(got, want))
	}
	linux := strings.TrimSuffix(want, "1\n") + "0\n"
	if got := runABIPaths(t, []string{src}, []abiCC{abiGaston()}); got != linux {
		t.Errorf("for Linux, where X18 is the chain: %s", firstDifference(got, linux))
	}
}

// TestMacOSNoTrampoline: a nested function that needs a trampoline is refused
// for macOS, whose stack is never executable, and one that needs none is not.
func TestMacOSNoTrampoline(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct{ name, src, want string }{
		{"chained", "int f(int n) { int g(void) { return n; } int (*p)(void) = g; return p(); }",
			"the address of the nested function 'g' is taken, which is not supported for macOS"},
		{"passed", "int call(int (*)(void)); int f(int n) { int g(void) { return n; } return call(g); }",
			"the address of the nested function 'g' is taken"},
		// It reads nothing of f, so its address is that of a plain function.
		{"alone", "int f(int n) { int g(void) { return 1; } int (*p)(void) = g; return p() + n; }", ""},
		{"called", "int f(int n) { int g(void) { return n; } return g(); }", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
			r := runIn(t, dir, bin, "--target="+macELFTarget, "-c", "a.c")
			switch {
			case tt.want == "" && r.status != 0:
				t.Errorf("for macOS: %s", r.stderr)
			case tt.want != "" && (r.status != 1 || !strings.Contains(r.stderr, tt.want)):
				t.Errorf("for macOS: status %d and %q, want an error with %q", r.status, r.stderr, tt.want)
			case tt.want != "" && fileExists(filepath.Join(dir, "a.o")):
				t.Error("the object file was written")
			}
			// For Linux each of them is a program.
			if r := runIn(t, dir, bin, "-c", "a.c", "-o", "linux.o"); r.status != 0 {
				t.Errorf("for Linux: %s", r.stderr)
			}
		})
	}
}

// TestMacOSCallTestsSeeEachRule: the tests above are worth what they would
// notice. Each rule of the convention is taken from gaston in turn, as if it
// had been forgotten, and the test that is there for the rule must then see
// that gaston and clang no longer agree, in one direction or the other.
func TestMacOSCallTestsSeeEachRule(t *testing.T) {
	requireMacInterop(t)
	clang := abiClangMac("-O0", "GASTON")
	for _, tt := range []struct {
		rule   string
		forget func(s *system)
		test   string // of testdata/mac
	}{
		{"the unnamed arguments are on the stack", func(s *system) { s.variadicOnStack, s.vaListPointer = false, false }, "valist"},
		{"an argument on the stack takes its own size", func(s *system) { s.packedStackArgs = false }, "extend"},
		{"an argument of 16-byte alignment starts in any register", func(s *system) { s.wideInOddReg = false }, "odd"},
		{"an unnamed bit-field does not align its structure", func(s *system) { s.unnamedBitsNoAlign = false }, "nameless"},
		{"a bit-field of an over-aligned type stays where it fits", func(s *system) { s.overAlignedBitsFit = false }, "overalign"},
		{"#pragma pack takes a bit-field's alignment beyond its limit away", func(s *system) { s.packDropsBitAlign = false }, "packalign"},
	} {
		t.Run(tt.test, func(t *testing.T) {
			without := *macosELFSystem
			tt.forget(&without)
			gaston := abiGastonFor(&without)
			srcs := []string{"testdata/mac/" + tt.test + "_caller.c", "testdata/mac/" + tt.test + "_callee.c"}
			want := runABIPaths(t, srcs, []abiCC{clang, clang})
			for _, pair := range [][]abiCC{{gaston, clang}, {clang, gaston}} {
				// The program may as well crash as print something else.
				if out, err := progCmd(buildABI(t, srcs, pair)).Output(); err != nil || string(out) != want {
					return
				}
			}
			t.Errorf("without the rule that %s, the test %q still passes", tt.rule, tt.test)
		})
	}
	// X18: the nested functions.
	t.Run("nested", func(t *testing.T) {
		without := *macosELFSystem
		without.x18Reserved = false
		data, err := os.ReadFile("testdata/mac/nested.want")
		if err != nil {
			t.Fatal(err)
		}
		if out, err := progCmd(buildABI(t, []string{"testdata/mac/nested.c"}, []abiCC{abiGastonFor(&without)})).Output(); err == nil && string(out) == string(data) {
			t.Error("with the chain of nested functions in X18, the test of them still passes")
		}
	})
}

// TestMacOSTypesInCode: the types that macOS has otherwise than Linux (char is
// signed, wchar_t is int, long double is double) in what the code generator and
// the folder of constants make of them. The program prints what clang's prints.
func TestMacOSTypesInCode(t *testing.T) {
	requireMacInterop(t)
	srcs := []string{"testdata/mac/chars.c"}
	want := runABIPaths(t, srcs, []abiCC{abiClangMac("-O0")})
	if got := runABIPaths(t, srcs, []abiCC{abiClangMac("-O2")}); got != want {
		t.Fatalf("clang -O2 and clang -O0 differ, so the program does not say one thing: %s", firstDifference(got, want))
	}
	got := runABIPaths(t, srcs, []abiCC{abiGastonMac()})
	if got != want {
		t.Errorf("not what clang prints: %s", firstDifference(got, want))
	}
	// And the program tells the systems apart: for Linux it prints otherwise.
	if linux := runABIPaths(t, srcs, []abiCC{abiGaston()}); linux == want {
		t.Error("the program prints the same for Linux")
	}
}

func TestMacOSVariableBitFields(t *testing.T) {
	requireProgRunner(t)
	for _, tt := range []struct {
		cc   abiCC
		want string
	}{
		{abiGastonMac(), "1\n5\n5\n32\n1\n9\n7\n32\n"},
		{abiGaston(), "4\n8\n6\n32\n4\n12\n8\n32\n"},
	} {
		if got := runABIPaths(t, []string{"testdata/mac/vmbits.c"}, []abiCC{tt.cc}); got != tt.want {
			t.Errorf("%s: %s", tt.cc.name, firstDifference(got, tt.want))
		}
	}
}

// TestMacOSRawVAStart: __va_start and FP va_arg when va_list is char * (macOS).
func TestMacOSRawVAStart(t *testing.T) {
	requireProgRunner(t)
	src := filepath.Join(t.TempDir(), "rawva.c")
	code := `
int puts(const char *);
static long sum_raw_int(int n, ...) {
    long *ap = __va_start();
    return __builtin_va_arg(ap, long) + n;
}
static long sum_raw_fp(int n, ...) {
    long *ap = __va_start();
    double d = __builtin_va_arg(ap, double);
    return (long)d + n;
}
int main(void) {
    if (sum_raw_int(2, 10L) == 12 && sum_raw_fp(10, 32.0) == 42)
        puts("ok");
    else
        puts("bad");
    return 0;
}
`
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := runABIPaths(t, []string{src}, []abiCC{abiGastonMac()}); got != "ok\n" {
		t.Errorf("got %q, want %q", got, "ok\n")
	}
}
