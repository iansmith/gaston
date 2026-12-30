package main

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// mac_test.go: the tests of the target for macOS (GAST-144), and what they
// stand on (GAST-146).
//
// They are of two kinds. Most of them look at what gaston writes and need no
// Mac: they run wherever the tests run, and on Linux first. A test that needs
// Apple's compiler, its SDK, or a machine that runs the program calls needMac
// and is skipped elsewhere; the workflow "macOS target" runs both kinds on one
// of GitHub's Macs, with clang there as the reference, as gcc is for Linux.
//
// Every one of them is named TestMacOS..., which is how the workflow and a
// person choose them:
//
//	go test -run '^TestMacOS' .

// macTarget is the option that asks for the target, with the oldest macOS, so
// that what the tests see does not depend on the defaults.
const macTarget = "--target=arm64-apple-macos13"

// clangMacTarget is the same for clang.
var clangMacTarget = []string{"-target", "arm64-apple-macos13"}

// checkMac reports whether this is a Mac with Apple silicon, where programs for
// macOS run and Apple's tools are: the counterpart of checkGcc.
func checkMac() bool { return runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" }

// needMac skips a test that only a Mac can run. With GASTON_REQUIRE_MAC set, as
// the workflow sets it, the test fails instead: a run that was meant to check
// something on a Mac must not pass by checking nothing.
func needMac(t *testing.T) {
	t.Helper()
	if checkMac() {
		return
	}
	if os.Getenv("GASTON_REQUIRE_MAC") != "" {
		t.Fatalf("GASTON_REQUIRE_MAC is set and this is %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	t.Skip("needs a Mac with Apple silicon")
}

// TestMacOSTargetOptions: the options that choose the target, what they print
// and what they refuse.
func TestMacOSTargetOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"a.c":     "int main(void) { return 0; }\n",
		"stdio.c": "#include <stdio.h>\nint main(void) { return 0; }\n",
	})
	const mac = "--target=arm64-apple-macos"
	for _, tt := range []struct {
		args   string
		status int
		stdout string // all of it, if not ""
		stderr string // a part of it; "" is that nothing is said
	}{
		// The name of the target, as -dumpmachine gives it: Darwin's version.
		{"-dumpmachine", 0, "aarch64-linux-gnu\n", ""},
		{"-musl -dumpmachine", 0, "aarch64-linux-musl\n", ""},
		{mac + " -dumpmachine", 0, "arm64-apple-darwin22\n", ""},
		{mac + " -print-multiarch", 0, "arm64-apple-darwin22\n", ""},
		{"-target arm64-apple-macos14.2 -dumpmachine", 0, "arm64-apple-darwin23\n", ""},
		{"--target arm64-apple-macosx15.0 -dumpmachine", 0, "arm64-apple-darwin24\n", ""},
		{"--target=arm64-apple-macos26 -dumpmachine", 0, "arm64-apple-darwin25\n", ""},
		{"--target=aarch64-apple-darwin24 -dumpmachine", 0, "arm64-apple-darwin24\n", ""},
		{"--target=arm64-apple-darwin25.1.0 -dumpmachine", 0, "arm64-apple-darwin25\n", ""},
		{"--target=arm64-apple-darwin -dumpmachine", 0, "arm64-apple-darwin22\n", ""},
		{mac + " -mmacos-version-min=14.0 -dumpmachine", 0, "arm64-apple-darwin23\n", ""},
		{"-mmacosx-version-min=15 " + mac + " -arch arm64 -dumpmachine", 0, "arm64-apple-darwin24\n", ""},
		// The names of the Linux target are taken too.
		{"--target=aarch64-linux-gnu -dumpmachine", 0, "aarch64-linux-gnu\n", ""},
		{"--target=aarch64-unknown-linux-gnu -dumpmachine", 0, "aarch64-linux-gnu\n", ""},
		{"--target=aarch64-linux-musl -dumpmachine", 0, "aarch64-linux-musl\n", ""},
		{"-target aarch64-unknown-linux-musl -dumpmachine", 0, "aarch64-linux-musl\n", ""},

		// What works for macOS today.
		{mac + " -E a.c -o out.i", 0, "", ""},
		{mac + " -fsyntax-only a.c", 0, "", ""},
		{mac + " -M a.c", 0, "a.o: a.c\n", ""},
		{mac + " -fsyntax-only -fPIE -fno-pic -O2 -g -Wall a.c", 0, "", ""},
		{mac + "15 -mmacos-version-min=14.1 -fsyntax-only a.c", 0, "", "-mmacos-version-min=14.1 ignored"},
		{mac + "15 -mmacos-version-min=15.0 -fsyntax-only a.c", 0, "", ""},
		// An object file (macho_test.go has what is in it).
		{mac + " -c a.c -o mac.o", 0, "", ""},
		// A program (macldout_test.go has what is in it). -nostdlib: this
		// one needs no library, and where there is no Mac there is no SDK
		// that has one.
		{mac + " -nostdlib a.c -o prog", 0, "", ""},
		{mac + " -nostdlib mac.o -o prog2", 0, "", ""},
		// A library (macdyn_test.go has what is in it).
		{mac + " -nostdlib -shared -o liba.dylib a.c", 0, "", ""},
		// -S is what it is for Linux: a probe of the options if the output
		// is thrown away (asmmacho_test.go has the assembler).
		{mac + " -S -o /dev/null a.c", 0, "", ""},
		// And what does not work: an object file made of others.
		{mac + " -asm a.c", 1, "", "-asm: the text for the Plan 9 assembler is written for Linux only"},
		{mac + " -nostdlib -r -o both.o a.c", 1, "", "-r: an object file is not made from others for macOS"},
		// macOS in ELF, the target of the tests of the calling convention,
		// writes object files and links nothing.
		{mac + "-elf -dumpmachine", 0, "arm64-apple-darwin22-elf\n", ""},
		{mac + "14-elf -dumpmachine", 0, "arm64-apple-darwin23-elf\n", ""},
		{mac + "13-elf -c a.c -o elf.o", 0, "", ""},
		{mac + "-elf -S -o /dev/null a.c", 0, "", ""},
		{mac + "-elf -fsyntax-only a.c", 0, "", ""},
		{mac + "-elf a.c", 1, "", "links no program"},
		{mac + "-elf elf.o", 1, "", "links no program"},
		{mac + "-elf -asm a.c", 1, "", "-asm"},
		{mac + "-elf -musl -c a.c", 1, "", "-musl"},
		// The headers of gaston's C libraries are not those of macOS.
		{mac + " -nostdinc -E stdio.c", 1, "", "stdio.h"},

		// What is for Linux only.
		{mac + " -musl -E a.c", 1, "", "-musl: musl is a C library for Linux"},
		{mac + " -static -E a.c", 1, "", "-static: macOS has no static executables"},
		{mac + " -static-pie -E a.c", 1, "", "-static-pie: macOS has no static executables"},
		{"--target=arm64-apple-macos -musl -dumpmachine", 1, "", "-musl"},
		// What is for macOS only.
		{"-arch arm64 -E a.c", 1, "", "-arch arm64: only with the target for macOS"},
		{"-mmacos-version-min=13.0 -E a.c", 1, "", "-mmacos-version-min=13.0: only with the target for macOS"},
		{"--target=aarch64-linux-gnu -mmacosx-version-min=13.0 -E a.c", 1, "", "only with the target for macOS"},
		// Targets and versions that there are none of.
		{mac + " -arch x86_64 -E a.c", 1, "", "-arch x86_64: gaston makes code for arm64 only"},
		{mac + " -arch arm64e -E a.c", 1, "", "-arch arm64e"},
		{"--target=x86_64-apple-macos13 -E a.c", 1, "", "gaston makes code for arm64 only"},
		{"--target=x86_64-linux-gnu -E a.c", 1, "", "gaston makes code for arm64 only"},
		{"--target=arm64-apple-ios17 -E a.c", 1, "", "unknown target 'arm64-apple-ios17'"},
		{"--target=arm64-apple-ios-simulator -E a.c", 1, "", "unknown target"},
		{"--target=aarch64-none-elf -E a.c", 1, "", "unknown target 'aarch64-none-elf'"},
		{"--target=arm64 -E a.c", 1, "", "unknown target"},
		{"--target= -E a.c", 1, "", "no target named"},
		{"-E a.c -target", 1, "", "missing argument to '-target'"},
		{"-E a.c -arch", 1, "", "missing argument to '-arch'"},
		{mac + "12 -E a.c", 1, "", "macOS 12 is not supported: the oldest is macOS 13"},
		{mac + "12.7 -E a.c", 1, "", "macOS 12 is not supported"},
		{"--target=arm64-apple-darwin21 -E a.c", 1, "", "macOS 12 is not supported"},
		{"--target=arm64-apple-darwin9 -E a.c", 1, "", "Darwin 9 is not supported"},
		{mac + " -mmacos-version-min=11.0 -E a.c", 1, "", "-mmacos-version-min=11.0: macOS 11 is not supported"},
		{mac + "16 -E a.c", 1, "", "there is no macOS 16"},
		{mac + "13.x -E a.c", 1, "", "'13.x' is not a version"},
		{mac + "13.0.0.1 -E a.c", 1, "", "is not a version"},
		{mac + " -mmacos-version-min= -E a.c", 1, "", "is not a version"},
	} {
		r := runIn(t, dir, bin, strings.Fields(tt.args)...)
		switch {
		case r.status != tt.status:
			t.Errorf("gaston %s: status %d, want %d\n%s", tt.args, r.status, tt.status, r.stderr)
		case tt.stdout != "" && r.stdout != tt.stdout:
			t.Errorf("gaston %s: printed %q, want %q", tt.args, r.stdout, tt.stdout)
		case tt.stderr == "" && r.stderr != "":
			t.Errorf("gaston %s: said %q, want nothing", tt.args, r.stderr)
		case !strings.Contains(r.stderr, tt.stderr):
			t.Errorf("gaston %s: said %q, want %q in it", tt.args, r.stderr, tt.stderr)
		}
	}
	// A command that is refused writes nothing.
	for _, name := range []string{"a.o", "a.out", "both.o", "a.s"} {
		if fileExists(filepath.Join(dir, name)) {
			t.Errorf("%s was written for macOS", name)
		}
	}

	// And the object file of macOS in ELF is one of Linux.
	if f, err := elf.Open(filepath.Join(dir, "elf.o")); err != nil {
		t.Errorf("the object file of %s-elf: %v", mac, err)
	} else {
		if f.Machine != elf.EM_AARCH64 || f.Type != elf.ET_REL {
			t.Errorf("the object file of %s-elf is %v, %v", mac, f.Machine, f.Type)
		}
		f.Close()
	}

	// --version says which target.
	if r := runIn(t, dir, bin, "--version"); !strings.Contains(r.stdout, "(C compiler for AArch64 Linux)\nTarget: aarch64-linux-gnu\n") {
		t.Errorf("--version:\n%s", r.stdout)
	}
	r := runIn(t, dir, bin, mac, "--version")
	for _, want := range []string{"(C compiler for arm64 macOS)\n", "Target: arm64-apple-darwin22\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("%s --version has no %q:\n%s", mac, want, r.stdout)
		}
	}
}

// TestMacOSDefaultTarget: the target of a command that names none (GAST-161).
// It is what $GASTON_TARGET names, and without that the system gaston runs
// on if it is a Mac, where the last part of the test runs: "gaston hello.c"
// makes a program of the Mac there, as the cc of the Mac does. -musl asks for
// Linux whatever the default is.
func TestMacOSDefaultTarget(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int main(void) { return 0; }\n"})
	hello, err := filepath.Abs("testdata/mac/hello.c")
	if err != nil {
		t.Fatal(err)
	}
	// run is runIn with the variable set to that, or not set for "".
	run := func(variable string, args ...string) ran {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Env = slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, targetVariable+"=") })
		cmd.Env = append(cmd.Env, "LC_ALL=C")
		if variable != "" {
			cmd.Env = append(cmd.Env, targetVariable+"="+variable)
		}
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
			t.Fatal(err)
		}
		return ran{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
	}
	const mac = "arm64-apple-macos"
	for _, tt := range []struct {
		variable, args string
		status         int
		stdout         string // all of it, if not ""
		stderr         string // a part of it; "" is that nothing is said
	}{
		{mac, "-dumpmachine", 0, "arm64-apple-darwin22\n", ""},
		{mac + "14.2", "-dumpmachine", 0, "arm64-apple-darwin23\n", ""},
		{"aarch64-linux-gnu", "-dumpmachine", 0, "aarch64-linux-gnu\n", ""},
		{"aarch64-linux-musl", "-dumpmachine", 0, "aarch64-linux-musl\n", ""},
		// What the command says comes first.
		{mac, "--target=aarch64-linux-gnu -dumpmachine", 0, "aarch64-linux-gnu\n", ""},
		{mac, "--target=" + mac + "15 -dumpmachine", 0, "arm64-apple-darwin24\n", ""},
		{"aarch64-linux-gnu", "--target=" + mac + " -dumpmachine", 0, "arm64-apple-darwin22\n", ""},
		{mac, "-musl -dumpmachine", 0, "aarch64-linux-musl\n", ""},
		// The options of macOS go with the default as with the name.
		{mac, "-mmacos-version-min=15.0 -arch arm64 -dumpmachine", 0, "arm64-apple-darwin24\n", ""},
		{mac + "15", "-mmacos-version-min=14.1 -fsyntax-only a.c", 0, "", "-mmacos-version-min=14.1 ignored: the target 'arm64-apple-macos15' names the version"},
		{"aarch64-linux-gnu", "-arch arm64 -dumpmachine", 1, "", "-arch arm64: only with the target for macOS"},
		{mac, "-musl -arch arm64 -dumpmachine", 1, "", "-arch arm64: only with the target for macOS"},
		// And what macOS has not is refused as with the name.
		{mac, "-static a.c", 1, "", "-static: macOS has no static executables"},
		{mac, "-nostdlib a.c -o prog", 0, "", ""},
		{mac, "-c a.c -o mac.o", 0, "", ""},
		{mac, "--target=aarch64-linux-gnu -c a.c -o linux.o", 0, "", ""},
		// A name that is no target is the variable's mistake.
		{"x86_64-linux-gnu", "-dumpmachine", 1, "", "GASTON_TARGET: target 'x86_64-linux-gnu': gaston makes code for arm64 only"},
		{"macos", "-c a.c", 1, "", "GASTON_TARGET: unknown target 'macos'"},
	} {
		r := run(tt.variable, strings.Fields(tt.args)...)
		if r.status != tt.status || tt.stdout != "" && r.stdout != tt.stdout ||
			(tt.stderr == "") != (r.stderr == "") || !strings.Contains(r.stderr, tt.stderr) {
			t.Errorf("%s=%s gaston %s: status %d, stdout %q, stderr %q", targetVariable, tt.variable, tt.args, r.status, r.stdout, r.stderr)
		}
	}
	for name, want := range map[string]string{"mac.o": "\xcf\xfa\xed\xfe", "prog": "\xcf\xfa\xed\xfe", "linux.o": "\x7fELF"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !strings.HasPrefix(string(data), want) {
			t.Errorf("%s does not start with %q (%v)", name, want, err)
		}
	}
	// Without the variable the target is Linux here and anywhere but on a
	// Mac.
	if !checkMac() {
		if r := run("", "-dumpmachine"); r.stdout != "aarch64-linux-gnu\n" {
			t.Errorf("gaston -dumpmachine: %q %q", r.stdout, r.stderr)
		}
	}

	needMac(t)
	if r := run("", "-dumpmachine"); r.stdout != "arm64-apple-darwin22\n" {
		t.Errorf("on a Mac, gaston -dumpmachine: %q %q", r.stdout, r.stderr)
	}
	if r := run("", "-musl", "-dumpmachine"); r.stdout != "aarch64-linux-musl\n" {
		t.Errorf("on a Mac, gaston -musl -dumpmachine: %q %q", r.stdout, r.stderr)
	}
	if r := run("", hello, "-o", "hello"); r.status != 0 || r.stderr != "" {
		t.Fatalf("on a Mac, gaston hello.c -o hello: status %d, %q", r.status, r.stderr)
	}
	out, err := exec.Command(filepath.Join(dir, "hello")).CombinedOutput()
	if want := "hello\nhello from gaston on macOS: 42 1.5 alone\n"; err != nil || string(out) != want {
		t.Errorf("on a Mac, the hello of gaston with no option: %v, %q, not %q", err, out, want)
	}
}

// macros returns what a compiler's -E -dM printed, by name; the name of a macro
// with parameters has them, as __INT64_C(c).
func macros(text string) map[string]string {
	defined := map[string]string{}
	line := regexp.MustCompile(`^#define (\w+(?:\([^)]*\))?) ?(.*)$`)
	for _, l := range strings.Split(text, "\n") {
		if m := line.FindStringSubmatch(strings.TrimRight(l, " \r")); m != nil {
			defined[m[1]] = strings.TrimSpace(m[2])
		}
	}
	return defined
}

// gastonMacMacros returns the predefined macros of the target for macOS.
func gastonMacMacros(t *testing.T, opts ...string) map[string]string {
	t.Helper()
	args := append([]string{macTarget, "-std=gnu17", "-E", "-dM", "-x", "c"}, opts...)
	r := runIn(t, t.TempDir(), driverBin(t), append(args, os.DevNull)...)
	if r.status != 0 || r.stderr != "" {
		t.Fatalf("gaston %s: status %d\n%s", strings.Join(args, " "), r.status, r.stderr)
	}
	return macros(r.stdout)
}

// TestMacOSMacros: the macros that say which system it is, and those of the
// types that macOS has differently.
func TestMacOSMacros(t *testing.T) {
	got := gastonMacMacros(t)
	for name, want := range map[string]string{
		"__APPLE__": "1", "__MACH__": "1", "__arm64__": "1", "__aarch64__": "1", "__LP64__": "1",
		"__LITTLE_ENDIAN__": "1", "__DYNAMIC__": "1", "__PIC__": "2", "__pic__": "2",
		"__ENVIRONMENT_MAC_OS_X_VERSION_MIN_REQUIRED__": "130000",
		"__ENVIRONMENT_OS_VERSION_MIN_REQUIRED__":       "130000",
		"__USER_LABEL_PREFIX__":                         "_",
		"__STDC_NO_THREADS__":                           "1",
		"__WCHAR_TYPE__":                                "int",
		"__WINT_TYPE__":                                 "int",
		"__SIZEOF_LONG_DOUBLE__":                        "8",
		"__LDBL_MANT_DIG__":                             "53",
		"__INT64_TYPE__":                                "long long int",
		"__UINT64_TYPE__":                               "long long unsigned int",
		"__INT64_C(c)":                                  "c ## LL",
		"__UINT64_C(c)":                                 "c ## ULL",
		"__INT64_C_SUFFIX__":                            "LL",
		"__INT64_FMTd__":                                `"lld"`,
		"__INTMAX_TYPE__":                               "long int",
		"__SIZE_TYPE__":                                 "long unsigned int",
		// It is GCC 13 to the headers, on macOS too.
		"__GNUC__": "13", "__GASTON__": "1",
	} {
		if v, ok := got[name]; !ok || v != want {
			t.Errorf("%s is %q (defined: %v), want %q", name, v, ok, want)
		}
	}
	for _, name := range []string{"__linux__", "__linux", "linux", "__gnu_linux__", "__unix__", "__unix", "unix",
		"__ELF__", "__CHAR_UNSIGNED__", "__clang__", "__PIE__", "_HAVE_LONG_DOUBLE_MATH", "__PICOLIBC_FALLTHROUGH"} {
		if v, ok := got[name]; ok {
			t.Errorf("%s is defined for macOS, as %q", name, v)
		}
	}

	// The version of the command, and position independent code.
	for _, tt := range []struct {
		opts, name, want string
	}{
		{"-mmacos-version-min=14.2", "__ENVIRONMENT_MAC_OS_X_VERSION_MIN_REQUIRED__", "140200"},
		{"-mmacosx-version-min=15.3.1", "__ENVIRONMENT_OS_VERSION_MIN_REQUIRED__", "150301"},
		{"--target=arm64-apple-macos26", "__ENVIRONMENT_MAC_OS_X_VERSION_MIN_REQUIRED__", "260000"},
		{"-fPIE", "__PIE__", "2"},
		{"-fPIE", "__PIC__", "2"},
		{"-fno-pic", "__PIC__", "2"},
		{"-U__APPLE__", "__APPLE__", ""},
	} {
		args := strings.Fields(tt.opts)
		if strings.HasPrefix(tt.opts, "-m") {
			args = append([]string{"--target=arm64-apple-macos"}, args...) // the name without a version
		}
		r := runIn(t, t.TempDir(), driverBin(t), append(append([]string{macTarget}, args...), "-E", "-dM", "-x", "c", os.DevNull)...)
		if v := macros(r.stdout)[tt.name]; r.status != 0 || v != tt.want {
			t.Errorf("%s: %s is %q, want %q (status %d)\n%s", tt.opts, tt.name, v, tt.want, r.status, r.stderr)
		}
	}

	// The target for Linux has none of this.
	r := runIn(t, t.TempDir(), driverBin(t), "-E", "-dM", "-x", "c", os.DevNull)
	linux := macros(r.stdout)
	for name := range linux {
		if strings.Contains(name, "APPLE") || strings.Contains(name, "MACH") || strings.Contains(name, "ENVIRONMENT") {
			t.Errorf("%s is defined for Linux", name)
		}
	}
	for name, want := range map[string]string{"__linux__": "1", "__ELF__": "1", "__CHAR_UNSIGNED__": "1",
		"__INT64_TYPE__": "long int", "__WCHAR_TYPE__": "unsigned int", "__SIZEOF_LONG_DOUBLE__": "16", "__USER_LABEL_PREFIX__": ""} {
		if v, ok := linux[name]; !ok || v != want {
			t.Errorf("for Linux %s is %q (defined: %v), want %q", name, v, ok, want)
		}
	}
}

// macDiffers are the macros that gaston defines for macOS with another value
// than clang does, and why.
var macDiffers = map[string]string{
	// Apple's headers see GCC 13, which is what gaston's own tests and the
	// headers of Linux see (GAST-144: no __clang__). clang says it is GCC 4.2.
	"__GNUC__": "GCC 13", "__GNUC_MINOR__": "GCC 13", "__GNUC_PATCHLEVEL__": "GCC 13",
	"__VERSION__": "GCC 13", "__GXX_ABI_VERSION": "GCC 13",
	// The largest alignment of an object on the stack that gaston keeps.
	"__ARM_ALIGN_MAX_STACK_PWR": "gaston's own limit",
	// C23's BOOL_WIDTH is 1; clang said 8 before its version 19.
	"__BOOL_WIDTH__": "C23",
}

// macOnlyGaston are the patterns of the macros that gaston defines for macOS
// and clang does not: those of GCC 13, which gaston has for every target, and
// its own.
var macOnlyGaston = regexp.MustCompile(`^(` +
	// GCC's.
	`__BFLT16_\w+__|__FLT16_(IS_IEC_60559|NORM_MAX)__|__(FLT|DBL|LDBL)_(IS_IEC_60559|NORM_MAX)__|` +
	`__FLT_EVAL_METHOD(_C99|_TS_18661_3)?__|__GCC_IEC_559(_COMPLEX)?|__FLOAT_WORD_ORDER__|` +
	`__U?INT(8|16|32|64|MAX)_C\(c\)|__(LONG_LONG|SCHAR)_WIDTH__|__SIG_ATOMIC_(MIN|TYPE)__|` +
	`__(WCHAR|WINT)_MIN__|__ARM_ARCH_8A|__ARM_ALIGN_MAX_PWR|` +
	// gaston's: its name, the types of 128 bits, and two functions that are macros.
	`__GASTON__|__U?INT128_TYPE__|__builtin_copysignl\(x,y\)|__builtin_issignalingl\(x\)|` +
	// What is a word of the language to clang (target.go).
	`_Nullable|_Nonnull|_Null_unspecified|_Nullable_result|__private_extern__` +
	`)$`)

var (
	cInteger = regexp.MustCompile(`^(0[xX][0-9a-fA-F]+|[0-9]+)([uUlL]*)$`)
	cFloat   = regexp.MustCompile(`^([0-9.]+(?:[eE][-+]?[0-9]+)?)([fFlL]|[fF]16)?$`)
	cChar    = regexp.MustCompile(`^'(.)'$`)
	cName    = regexp.MustCompile(`^[A-Za-z_]\w*$`)
)

// macroValue is the value of a predefined macro without how a compiler chose
// to write it: 0x7fff and 32767 are one, as are "short unsigned int" and
// "unsigned short", 'A' and 65, and a number with more digits than its type
// holds. defined are the other macros, for one whose value is the name of
// another.
func macroValue(name, v string, defined map[string]string) string {
	for range 4 {
		other, ok := defined[v]
		if !ok || !cName.MatchString(v) {
			break
		}
		v = other
	}
	if strings.HasSuffix(name, "_TYPE__") {
		words := strings.Fields(v)
		if len(words) > 1 {
			words = slices.DeleteFunc(words, func(w string) bool { return w == "int" })
		}
		slices.Sort(words)
		return strings.Join(words, " ")
	}
	if m := cInteger.FindStringSubmatch(v); m != nil {
		if n, err := strconv.ParseUint(m[1], 0, 64); err == nil {
			return strconv.FormatUint(n, 10) + strings.ToUpper(m[2])
		}
	}
	if m := cChar.FindStringSubmatch(v); m != nil {
		return strconv.Itoa(int(m[1][0]))
	}
	if m := cFloat.FindStringSubmatch(v); m != nil && strings.ContainsAny(m[1], ".eE") {
		bits := 64
		switch strings.ToUpper(m[2]) {
		case "F", "F16": // a value of 16 bits is one of 32 too
			bits = 32
		}
		if f, err := strconv.ParseFloat(m[1], bits); err == nil {
			return strconv.FormatFloat(f, 'g', -1, bits) + strings.ToUpper(m[2])
		}
	}
	return strings.Join(strings.Fields(v), " ")
}

// compareMacMacros requires of the macros that gaston predefines for macOS
// that clang, the compiler of macOS, predefines them with the same value. What
// is on the two lists above is the exception. The macros that only clang has
// are not looked at: they are of its own extensions, or of what later tickets
// bring.
func compareMacMacros(t *testing.T, gaston, clang map[string]string, reference string) {
	t.Helper()
	if len(clang) < 200 {
		t.Fatalf("%s: %d macros, which is not what clang predefines", reference, len(clang))
	}
	same := 0
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range gaston {
			if !yield(name) {
				return
			}
		}
	}) {
		want, ok := clang[name]
		switch {
		case !ok && macOnlyGaston.MatchString(name):
		case !ok:
			t.Errorf("%s is %q for macOS and %s does not define it", name, gaston[name], reference)
		case macroValue(name, gaston[name], gaston) == macroValue(name, want, clang):
			same++
		case macDiffers[name] == "":
			t.Errorf("%s is %q for macOS; %s has %q", name, gaston[name], reference, want)
		}
	}
	t.Logf("%d of gaston's %d macros for macOS have the value of %s; %d of that one's are not gaston's",
		same, len(gaston), reference, len(clang)-same)
	if same < 250 {
		t.Errorf("only %d macros were compared with %s", same, reference)
	}
}

// TestMacOSMacrosAsClang: the macros of the target are those of clang on a Mac,
// from the list that one printed there (testdata/mac/README.md says how it is
// made). TestMacOSLiveMacros asks the clang of the Mac that it runs on.
func TestMacOSMacrosAsClang(t *testing.T) {
	data, err := os.ReadFile("testdata/mac/clang-macros.txt")
	if err != nil {
		t.Fatal(err)
	}
	compareMacMacros(t, gastonMacMacros(t), macros(string(data)), "testdata/mac/clang-macros.txt")
}

// clangOnMac runs the clang of this Mac for the target of the tests.
func clangOnMac(t *testing.T, dir string, args ...string) ran {
	t.Helper()
	path, err := exec.LookPath("clang")
	if err != nil {
		t.Fatalf("no clang on this Mac: %v", err)
	}
	return runIn(t, dir, path, append(slices.Clone(clangMacTarget), args...)...)
}

// TestMacOSLiveMacros: the same against the clang of this Mac, so that a list
// that has grown old is noticed.
func TestMacOSLiveMacros(t *testing.T) {
	needMac(t)
	r := clangOnMac(t, t.TempDir(), "-std=gnu17", "-E", "-dM", "-x", "c", os.DevNull)
	if r.status != 0 {
		t.Fatalf("clang: status %d\n%s", r.status, r.stderr)
	}
	compareMacMacros(t, gastonMacMacros(t), macros(r.stdout), "the clang of this Mac")
}

// TestMacOSTypes: the types that macOS has differently, in a file of
// assertions that is right for both targets. gaston checks it for both; gcc
// agrees about Linux where GASTON_CHECK_GCC asks, and clang about macOS on a
// Mac.
func TestMacOSTypes(t *testing.T) {
	src, err := filepath.Abs("testdata/mac/types.c")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	quiet := func(what string, r ran) {
		t.Helper()
		if r.status != 0 || r.stderr != "" {
			t.Errorf("%s: status %d\n%s", what, r.status, r.stderr)
		}
	}
	quiet("gaston for macOS", runIn(t, dir, driverBin(t), macTarget, "-fsyntax-only", "-Wall", src))
	quiet("gaston for Linux", runIn(t, dir, driverBin(t), "-fsyntax-only", "-Wall", src))
	if checkGcc() && runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
		quiet("gcc", runIn(t, dir, "gcc", "-fsyntax-only", "-Wall", src))
	}
	if checkMac() {
		quiet("clang on this Mac", clangOnMac(t, dir, "-fsyntax-only", "-Wall", src))
	}

	// The assertions are not empty: taking the target away fails them.
	if r := runIn(t, dir, driverBin(t), macTarget, "-fsyntax-only", "-U__APPLE__", src); r.status == 0 {
		t.Error("the file passes for macOS when it is checked as for Linux")
	}
	if r := runIn(t, dir, driverBin(t), "-fsyntax-only", "-D__APPLE__", src); r.status == 0 {
		t.Error("the file passes for Linux when it is checked as for macOS")
	}
}

// TestMacOSLiveTypes makes sure on a Mac that the clang there was asked: the
// file is what says how macOS has its types.
func TestMacOSLiveTypes(t *testing.T) {
	needMac(t)
	src, err := filepath.Abs("testdata/mac/types.c")
	if err != nil {
		t.Fatal(err)
	}
	if r := clangOnMac(t, t.TempDir(), "-fsyntax-only", "-Wall", src); r.status != 0 || r.stderr != "" {
		t.Errorf("clang on this Mac: status %d\n%s", r.status, r.stderr)
	}
}
