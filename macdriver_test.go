package main

// macdriver_test.go — the command for macOS as build systems use it
// (GAST-157): the options that their rules for "darwin" pass to cc, what
// they ask the compiler about itself, and Apple's tools around it.
//
// What needs no Mac runs everywhere, with the SDK of the tests. On a Mac the
// table of options is also given to clang, the tools of the Mac work on what
// gaston wrote, and CMake and Meson build a project with gaston as the
// compiler.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// macAnyVersion is the target without a version, as a build names it: the
// options of the command say the version then.
const macAnyVersion = "--target=" + macosTargetName

// macBuildCommandIn is macCommandIn for the target without a version.
func macBuildCommandIn(t *testing.T, dir string) func(args ...string) ran {
	t.Helper()
	return macCommandFor(t, dir, macAnyVersion, macLinkSDKPath(t))
}

// TestMacOSDriverOptions: the rule of TestDriverOptions for the target for
// macOS. Every option is obeyed, has nothing to do, is warned about once or
// is an error. The options are those that libtool, autoconf, CMake and Meson
// pass on a Mac, and those of a build for Linux that mean nothing there. On a
// Mac clang is asked too, where it does as gaston does.
func TestMacOSDriverOptions(t *testing.T) {
	dir := tree(t, map[string]string{
		"a.c":       "int main(void) { return 0; }\n",
		"x.c":       "int x_member(void) { return 1; }\n",
		"fw/.keep":  "",
		"a.map":     "{ global: main; local: *; };\n",
		"keep.list": "_main\n",
	})
	run := macBuildCommandIn(t, dir)
	ranClean(t, run("-c", "x.c"))
	ranClean(t, run("-ar", "-o", "libx.a", "x.o"))
	const (
		quiet   = iota // accepted, nothing said
		warns          // accepted with one warning
		refused        // an error
	)
	for _, tt := range []struct {
		args  string
		want  int
		clang bool // clang also takes it, or also refuses it
	}{
		// The target, as the rules for darwin name it.
		{"-arch arm64 -mmacos-version-min=13.0", quiet, true},
		{"-mmacosx-version-min=14.0 -pthread -fno-common -fPIC -DPIC", quiet, true},
		{"-iframework fw -F fw -Ffw", quiet, true},
		{"-O2 -g -Wall -std=gnu11 -fvisibility=hidden -pipe -MD -MF a.d", quiet, true},
		{"-Qunused-arguments -mcpu=apple-m1", quiet, true},
		{"-no-cpp-precomp", quiet, true},
		{"-mcpu=apple-m2 -mtune=apple-m3", quiet, true},
		{"-march=armv8.5-a", quiet, true},
		{"-arch x86_64", refused, false}, // clang makes code for it
		{"-mcpu=apple-m4", refused, false},
		{"-mcpu=pentium", refused, true},
		{"-musl", refused, false},
		{"-static", refused, true},
		{"-frobnicate", refused, true},
		// Objective-C.
		{"-ObjC", refused, false},
		{"-fobjc-arc", refused, false},
		{"-fno-objc-arc", refused, false},
		{"-Wl,-ObjC", refused, false},
		// What a link is told.
		{"-dead_strip -Wl,-dead_strip_dylibs -Wl,-search_paths_first -headerpad_max_install_names", quiet, true},
		{"-Wl,-rpath,@loader_path/../lib -Xlinker -rpath -Xlinker /usr/local/lib", quiet, true},
		{"-Wl,-x", quiet, true},
		{"-Wl,-S", quiet, true},
		{"-Wl,-undefined,error -twolevel_namespace", quiet, true},
		{"-undefined dynamic_lookup", quiet, true},
		{"-e _main -u _main -Wl,-stack_size,0x100000", quiet, true},
		{"-nostdlib -lSystem", quiet, true},
		{"-nodefaultlibs -lSystem", quiet, true},
		{"-Wl,-no_warn_duplicate_libraries -lSystem -lSystem", quiet, true},
		{"-all_load libx.a", quiet, true},
		{"-Wl,-force_load,libx.a", quiet, true},
		{"-Wl,-force_load,none.a", refused, true},
		// A library and a plug-in.
		{"-dynamiclib -install_name @rpath/liba.dylib -current_version 1.2.3 -compatibility_version 1.0 -single_module", quiet, true},
		{"-shared -Wl,-install_name,/usr/local/lib/liba.1.dylib -Wl,-exported_symbol,_main", quiet, true},
		{"-dynamiclib -exported_symbols_list keep.list", quiet, true},
		{"-bundle -undefined dynamic_lookup", quiet, true},
		{"-bundle -dynamiclib", refused, false},
		{"-install_name liba.dylib", refused, false},
		{"-r", refused, false},
		// What a libtool passes that does not know the versions of macOS
		// after 10: it is taken, and said not to be done.
		{"-flat_namespace -undefined suppress", warns, true},
		{"-Wl,-flat_namespace", warns, true},
		{"-force_flat_namespace", warns, true},
		{"-undefined suppress", refused, false},
		{"-undefined frob", refused, false}, // Apple's linker warns, and links
		// The options of a build for Linux.
		{"-Wl,-soname,liba.so.1", refused, true},
		{"-Wl,--version-script=a.map", refused, true},
		{"-Wl,-z,relro", refused, true},
		{"-Wl,--dynamic-linker=/lib/ld.so", refused, true},
		{"-Wl,--as-needed", refused, true},
		{"-Wl,--gc-sections", refused, true},
		{"-Wl,--no-undefined", refused, true},
		{"-Wl,--version", refused, true},
		{"-Wl,-frobnicate", refused, true},
	} {
		args := append(strings.Fields(tt.args), "-o", "prog", "a.c")
		got := run(args...)
		said := strings.Count(got.stderr, "gaston: warning:")
		switch {
		case tt.want == refused && got.status == 0:
			t.Errorf("%q: accepted", tt.args)
		case tt.want == refused && strings.Count(got.stderr, "\n") != 1:
			t.Errorf("%q: the error is not one line: %q", tt.args, got.stderr)
		case tt.want != refused && got.status != 0:
			t.Errorf("%q: status %d: %s", tt.args, got.status, got.stderr)
		case tt.want == quiet && got.stderr != "":
			t.Errorf("%q: said %q", tt.args, got.stderr)
		case tt.want == warns && said != 1:
			t.Errorf("%q: %d warnings: %s", tt.args, said, got.stderr)
		}
		if tt.want == warns {
			if got := run(append([]string{"-w"}, args...)...); got.stderr != "" {
				t.Errorf("-w %q: said %q", tt.args, got.stderr)
			}
		}
		if checkMac() && tt.clang {
			clang := runIn(t, dir, "clang", append([]string{"-target", "arm64-apple-macos"}, append(strings.Fields(tt.args), "-o", "prog-clang", "a.c")...)...)
			if (clang.status == 0) != (tt.want != refused) {
				t.Errorf("%q: clang status %d: %s", tt.args, clang.status, clang.stderr)
			}
		}
	}
	// An option of Apple's says nothing to the target for Linux.
	for _, arg := range []string{"-Qunused-arguments", "-no-cpp-precomp", "-mcpu=apple-m1", "-mtune=apple-m1", "-dynamiclib", "-headerpad_max_install_names"} {
		r := runIn(t, dir, driverBin(t), arg, "-c", "a.c")
		if r.status == 0 || !strings.Contains(r.stderr, arg+": only with the target for macOS") {
			t.Errorf("%s for Linux: status %d, said %q", arg, r.status, r.stderr)
		}
	}
	// The option for the linker of Linux is refused in the words of Apple's
	// linker, and with what a Mac has in its place.
	r := run("-Wl,-soname,liba.so.1", "-shared", "-o", "liba.so", "a.c")
	for _, want := range []string{"'-soname'", "ld: unknown option: -soname", "-install_name names a library"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("-Wl,-soname: the error has no %q: %s", want, r.stderr)
		}
	}
}

// TestMacOSDefaultProcessor: a command for macOS that names no processor is
// for the first one of Macs with arm64, as with clang, and the macros say
// what it has. -march= and -mcpu= say otherwise.
func TestMacOSDefaultProcessor(t *testing.T) {
	features := func(opts ...string) []string {
		var has []string
		for name := range gastonMacMacros(t, opts...) {
			if rest, ok := strings.CutPrefix(name, "__ARM_FEATURE_"); ok {
				has = append(has, rest)
			}
		}
		slices.Sort(has)
		return has
	}
	m1 := features()
	for _, want := range []string{"AES", "ATOMICS", "CRC32", "CRYPTO", "DOTPROD", "FP16_SCALAR_ARITHMETIC", "FRINT", "JCVT",
		"PAUTH", "RCPC", "SHA2", "SHA3", "SHA512"} {
		if !slices.Contains(m1, want) {
			t.Errorf("__ARM_FEATURE_%s is not defined for macOS", want)
		}
	}
	// Of the scalable vectors and of what later processors have, nothing.
	for _, not := range []string{"SVE", "MATMUL_INT8", "BF16", "SM4", "RNG"} {
		if slices.Contains(m1, not) {
			t.Errorf("__ARM_FEATURE_%s is defined for macOS", not)
		}
	}
	if got := features("-mcpu=apple-m1"); !slices.Equal(got, m1) {
		t.Errorf("-mcpu=apple-m1 has %v, and the default %v", got, m1)
	}
	if got := features("-mcpu=apple-m2"); !slices.Contains(got, "MATMUL_INT8") || !slices.Contains(got, "BF16") {
		t.Errorf("-mcpu=apple-m2 has %v", got)
	}
	if got := features("-march=armv8-a"); slices.Contains(got, "ATOMICS") || slices.Contains(got, "AES") {
		t.Errorf("-march=armv8-a has %v", got)
	}
	if got := features("-mcpu=cortex-a72"); slices.Contains(got, "ATOMICS") || !slices.Contains(got, "CRC32") {
		t.Errorf("-mcpu=cortex-a72 has %v", got)
	}
	if got := features("-mcpu=apple-m1+nocrypto"); slices.Contains(got, "AES") || !slices.Contains(got, "ATOMICS") {
		t.Errorf("-mcpu=apple-m1+nocrypto has %v", got)
	}
	// The processor of the machine is on a Mac no less than the first.
	if got := features("-mcpu=native"); runtime.GOOS == "darwin" && !slices.Equal(got, m1) {
		t.Errorf("-mcpu=native has %v, and the default %v", got, m1)
	}
	// A function takes the names that the command takes, for macOS.
	dir := tree(t, map[string]string{"f.c": "__attribute__((target(\"cpu=apple-m2\"))) int f(void) { return 1; }\n"})
	ranClean(t, macCommandIn(t, dir)("-c", "f.c"))
	if r := runIn(t, dir, driverBin(t), "-c", "f.c"); r.status == 0 || !strings.Contains(r.stderr, "invalid name 'apple-m2'") {
		t.Errorf("for Linux: status %d, said %q", r.status, r.stderr)
	}
}

// mesonAppleLinker is what Meson concludes from the two commands by which it
// asks what the linker is (guess_nix_linker of its linkers/detect.py): the
// version of a linker that takes Apple's options, or "" with why not.
func mesonAppleLinker(version, verbose ran) (string, string) {
	o, e := version.stdout, version.stderr
	switch {
	case strings.Contains(strings.SplitN(o, "\n", 2)[0], "LLD"):
		return "", "taken for lld"
	case strings.Contains(o, "GNU") || strings.Contains(e, "GNU"):
		// Meson asks this after the next, and a test should not depend on
		// the order of its questions.
		return "", "taken for GNU ld, if Meson asked in another order"
	case !strings.HasSuffix(e, "(use -v to see invocation)\n") && !strings.Contains(e, "macosx_version") &&
		!strings.Contains(e, "ld: unknown option:") && !strings.Contains(e, "ld: unknown options:"):
		return "", "-Wl,--version is not refused in the words of Apple's linker"
	}
	for _, line := range strings.Split(verbose.stderr, "\n") {
		if strings.Contains(line, "PROJECT:ld") || strings.Contains(line, "PROJECT:dyld") {
			parts := strings.Split(line, "-")
			if len(parts) < 2 {
				return "", "the line of -Wl,-v has no version"
			}
			return parts[1], ""
		}
	}
	return "", "-Wl,-v has no line that names the linker"
}

// TestMacOSProbes: what build systems ask the compiler about itself and its
// linker, for the target for macOS.
func TestMacOSProbes(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": "int main(void) { return 0; }\n", "v.c": "__GNUC__.__GNUC_MINOR__.__GNUC_PATCHLEVEL__ __VERSION__\n"})
	run := macBuildCommandIn(t, dir)
	sdk := macLinkSDKPath(t)

	// What the compiler is: one that takes GCC's options (Meson, by the
	// name of GCC's publisher; the configure of zlib, by "gcc" in -v), for
	// macOS, with threads (the configure of the Boehm collector).
	banner := run("--version")
	for _, want := range []string{"Free Software Foundation", "is not GCC", "macOS", "Target: arm64-apple-darwin22\n"} {
		if banner.status != 0 || !strings.Contains(banner.stdout, want) {
			t.Errorf("--version has no %q: %q", want, banner.stdout)
		}
	}
	if r := run("-v"); r.status != 0 || !strings.Contains(r.stderr, "gcc") || !strings.Contains(r.stderr, "Thread model: posix\n") {
		t.Errorf("-v: status %d, said %q", r.status, r.stderr)
	}
	if r := run("-E", "-dM", "-x", "c", os.DevNull); !strings.Contains(r.stdout, "#define __GNUC__ 13\n") ||
		!strings.Contains(r.stdout, "#define __APPLE__ 1\n") || strings.Contains(r.stdout, "__clang__") {
		t.Errorf("-E -dM: status %d, %q", r.status, r.stderr)
	}
	// The version is GCC's, by the option and in the macros.
	if r := run("-E", "-P", "v.c"); strings.TrimSpace(strings.ReplaceAll(r.stdout, " . ", ".")) != `13.3.0 "13.3.0 compatible gaston"` {
		t.Errorf("the version in the macros: %q", r.stdout)
	}
	for args, want := range map[string]string{
		"-dumpversion": "13.3.0\n", "-dumpfullversion": "13.3.0\n", "-dumpmachine": "arm64-apple-darwin22\n",
		"-mmacosx-version-min=14.0 -dumpmachine": "arm64-apple-darwin23\n",
		"-print-prog-name=ld":                    "ld\n", "-print-prog-name=ar": "ar\n",
		"-print-file-name=libSystem.tbd": filepath.Join(sdk, "usr/lib/libSystem.tbd") + "\n",
		"-print-file-name=libnone.a":     "libnone.a\n",
		// Where the linker looks without being told, as libtool reads it.
		"-print-search-dirs": "programs: =\nlibraries: =" + filepath.Join(sdk, "usr/lib") + ":" + filepath.Join(sdk, "usr/local/lib") + "\n",
		// The SDK of the tests is in no toolchain, and has no archive of clang's.
		"-print-libgcc-file-name": "\n",
	} {
		if r := run(strings.Fields(args)...); r.status != 0 || r.stdout != want || r.stderr != "" {
			t.Errorf("%s: status %d, printed %q and said %q, want %q", args, r.status, r.stdout, r.stderr, want)
		}
	}
	// CMake asks the help whether the compiler takes these.
	help := run("-v", "--help")
	for _, want := range []string{"isysroot", "mmacosx-version-min"} {
		if help.status != 0 || !strings.Contains(help.stdout+help.stderr, want) {
			t.Errorf("-v --help has no %q", want)
		}
	}

	// What the linker is: Meson asks as it asks GNU ld, is refused as
	// Apple's linker refuses, and asks again as that one is asked.
	version, verbose := run("-Wl,--version"), run("-Wl,-v")
	if version.status == 0 || verbose.status != 0 || verbose.stdout != "" {
		t.Errorf("-Wl,--version: status %d; -Wl,-v: status %d, printed %q", version.status, verbose.status, verbose.stdout)
	}
	got, why := mesonAppleLinker(version, verbose)
	if why != "" || !regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`).MatchString(got) {
		t.Errorf("Meson finds no linker for macOS (%s, version %q):\n-Wl,--version: %s-Wl,-v: %s", why, got, version.stderr, verbose.stderr)
	}
	if !strings.Contains(verbose.stderr, "is not Apple's ld") {
		t.Errorf("-Wl,-v does not say that the linker is not Apple's: %q", verbose.stderr)
	}
	// With a link it says so and links.
	if r := run("-Wl,-v", "a.c", "-o", "prog"); r.status != 0 || !strings.Contains(r.stderr, "PROJECT:ld-") || !fileExists(filepath.Join(dir, "prog")) {
		t.Errorf("-Wl,-v with a link: status %d, said %q", r.status, r.stderr)
	}
	// For Linux the answer is the other one.
	if r := runIn(t, dir, driverBin(t), "-Wl,--version"); r.status != 0 || !strings.Contains(r.stdout, "GNU") || strings.Contains(r.stdout+r.stderr, "PROJECT:") {
		t.Errorf("-Wl,--version for Linux: status %d, %q %q", r.status, r.stdout, r.stderr)
	}
}

// macSymbolNames are the names in the symbol table of a file that the linker
// wrote.
func macSymbolNames(t *testing.T, p *macProgram) []string {
	t.Helper()
	syms, err := machoSymtab(p.file, p.data)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range syms {
		names = append(names, s.Name)
	}
	return names
}

// macProgramAt reads the file at path, which the linker wrote.
func macProgramAt(t *testing.T, path string) *macProgram {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return readMacProgram(t, data)
}

// TestMacOSForceLoad: -force_load and -all_load take the members of an
// archive that nothing refers to, which is how libtool puts the object files
// of one library into another.
func TestMacOSForceLoad(t *testing.T) {
	dir := tree(t, map[string]string{
		"used.c":   "int used(void) { return 1; }\n",
		"unused.c": "int unused_member(void) { return 2; }\n",
		"other.c":  "int other_member(void) { return 3; }\n",
		"main.c":   "int used(void);\nint main(void) { return used() - 1; }\n",
	})
	run := macCommandIn(t, dir)
	ranClean(t, run("-c", "used.c", "unused.c", "other.c", "main.c"))
	ranClean(t, run("-ar", "-o", "libm.a", "used.o", "unused.o"))
	ranClean(t, run("-ar", "-o", "libo.a", "other.o"))
	for _, tt := range []struct {
		args          string
		unused, other bool
	}{
		{"main.o libm.a libo.a", false, false},
		{"main.o -Wl,-force_load,libm.a libo.a", true, false},
		{"main.o libm.a -Wl,-force_load,libo.a", false, true},
		{"main.o -all_load libm.a libo.a", true, true},
		{"main.o libm.a libo.a -Wl,-all_load", true, true},
		// Named twice, the members are taken once.
		{"main.o -Wl,-force_load,libm.a libm.a -L. -lm", true, false},
		{"main.o -Wl,-force_load,libm.a -Wl,-force_load,libm.a", true, false},
		{"main.o libm.a -Wl,-force_load,libm.a", true, false},
		{"main.o -all_load libm.a -L. -lm -lm ./libm.a", true, false},
		// A library is made of all of them, and exports them.
		{"-dynamiclib -Wl,-force_load,libm.a -Wl,-force_load,libo.a", true, true},
	} {
		ranClean(t, run(append(strings.Fields(tt.args), "-o", "out")...))
		names := macSymbolNames(t, macProgramAt(t, filepath.Join(dir, "out")))
		if got := slices.Contains(names, "_unused_member"); got != tt.unused {
			t.Errorf("%s: that the file has _unused_member is %v", tt.args, got)
		}
		if got := slices.Contains(names, "_other_member"); got != tt.other {
			t.Errorf("%s: that the file has _other_member is %v", tt.args, got)
		}
	}
	// A member that is taken whole and defines what another file does is
	// an error, as it is of two object files.
	if err := os.WriteFile(filepath.Join(dir, "again.c"), []byte("int used(void) { return 5; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ranClean(t, run("-c", "again.c"))
	if r := run("main.o", "again.o", "-Wl,-force_load,libm.a", "-o", "twice"); r.status == 0 || !strings.Contains(r.stderr, "_used") {
		t.Errorf("a symbol that is defined twice: status %d, said %q", r.status, r.stderr)
	}
	if r := run("main.o", "again.o", "libm.a", "-o", "once"); r.status != 0 {
		t.Errorf("without -force_load the member is not taken: %s", r.stderr)
	}
}

// TestMacOSRuntimeArchive: the archive of clang's own routines is found
// beside the SDK, in the toolchain that the SDK belongs to, and a link looks
// in it last, for what nothing else defines. It is not read for a program
// that needs nothing of it.
func TestMacOSRuntimeArchive(t *testing.T) {
	dir := tree(t, map[string]string{
		"rt.c":    "int only_in_runtime(void) { return 7; }\nint printf(const char *f, ...) { return -1; }\n",
		"extra.c": "int runtime_extra(void) { return 9; }\n",
		"main.c":  "int only_in_runtime(void);\nint printf(const char *, ...);\nint main(void) { return printf(\"%d\\n\", only_in_runtime()); }\n",
		"plain.c": "int main(void) { return 0; }\n",
	})
	sdk := macLinkSDKPath(t)
	// The command line tools: <tools>/SDKs/MacOSX.sdk, a link to the
	// directory of a version, and <tools>/usr/lib/clang/<version>.
	tools := filepath.Join(dir, "tools")
	versioned := filepath.Join(tools, "SDKs/MacOSX15.5.sdk")
	if err := os.CopyFS(versioned, os.DirFS(sdk)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("MacOSX15.5.sdk", filepath.Join(tools, "SDKs/MacOSX.sdk")); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(tools, "usr/lib/clang/17/lib/darwin/libclang_rt.osx.a")
	if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		t.Fatal(err)
	}
	run := macCommandFor(t, dir, macTarget, filepath.Join(tools, "SDKs/MacOSX.sdk"))
	ranClean(t, run("-c", "rt.c", "extra.c", "main.c"))
	ranClean(t, run("-ar", "-o", archive, "rt.o", "extra.o"))
	real, err := filepath.EvalSymlinks(archive)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"-print-libgcc-file-name", "-print-file-name=libclang_rt.osx.a"} {
		if r := run(q); r.status != 0 || strings.TrimSpace(r.stdout) != real {
			t.Errorf("%s: status %d, printed %q, want %s", q, r.status, r.stdout, real)
		}
	}
	// Apple's tools are in the toolchain too: the one that is there is
	// named with its path, as clang names it, and any other by its name.
	realTools, err := filepath.EvalSymlinks(tools)
	if err != nil {
		t.Fatal(err)
	}
	ld := filepath.Join(realTools, "usr/bin/ld")
	if err := os.MkdirAll(filepath.Dir(ld), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ld, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{"-print-prog-name=ld": ld, "-print-prog-name=nm": "nm", "-print-prog-name=../bin/ld": "../bin/ld"} {
		if r := run(q); r.status != 0 || strings.TrimSpace(r.stdout) != want {
			t.Errorf("%s: status %d, printed %q, want %s", q, r.status, r.stdout, want)
		}
	}
	// Of two versions of clang the archive is that of the later one, and
	// 9 is not later than 17.
	older := filepath.Join(realTools, "usr/lib/clang/9.0.0/lib/darwin/libclang_rt.osx.a")
	if err := os.MkdirAll(filepath.Dir(older), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(older, []byte("not an archive\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run("-print-libgcc-file-name"); strings.TrimSpace(r.stdout) != real {
		t.Errorf("with two versions of clang -print-libgcc-file-name prints %q, want %s", r.stdout, real)
	}
	// An SDK that is not in the directory SDKs of a toolchain has none:
	// what is two directories above it is anything.
	alone := filepath.Join(realTools, "usr/MacOSX.sdk")
	if err := os.CopyFS(alone, os.DirFS(sdk)); err != nil {
		t.Fatal(err)
	}
	elsewhere := macCommandFor(t, dir, macTarget, alone)
	for q, want := range map[string]string{"-print-prog-name=ld": "ld", "-print-libgcc-file-name": ""} {
		if r := elsewhere(q); r.status != 0 || strings.TrimSpace(r.stdout) != want {
			t.Errorf("an SDK by itself, %s: status %d, printed %q, want %q", q, r.status, r.stdout, want)
		}
	}
	// The answers are about the SDK of a link: -syslibroot names it, and
	// an -isysroot that is no directory is told.
	if r := elsewhere("-Wl,-syslibroot,"+filepath.Join(tools, "SDKs/MacOSX.sdk"), "-print-prog-name=ld"); strings.TrimSpace(r.stdout) != ld {
		t.Errorf("with -syslibroot -print-prog-name=ld prints %q, want %s", r.stdout, ld)
	}
	if r := macCommandFor(t, dir, macTarget, filepath.Join(dir, "none"))("-print-search-dirs"); r.status != 0 ||
		!strings.Contains(r.stderr, "there is no such directory") || r.stdout != "programs: =\nlibraries: =\n" {
		t.Errorf("an -isysroot that is not there: status %d, printed %q, said %q", r.status, r.stdout, r.stderr)
	}
	// The program finds the function there, and printf in the library of
	// the system, which comes first.
	ranClean(t, run("main.o", "-o", "prog"))
	p := macProgramAt(t, filepath.Join(dir, "prog"))
	if names := macSymbolNames(t, p); !slices.Contains(names, "_only_in_runtime") {
		t.Errorf("the program has no _only_in_runtime: %v", names)
	}
	if !slices.Equal(p.libs, []string{"/usr/lib/libSystem.B.dylib"}) {
		t.Errorf("the program names the libraries %v", p.libs)
	}
	// -all_load is about the archives of the command, and not about this
	// one: only the member that is needed is taken.
	ranClean(t, run("main.o", "-all_load", "-o", "all"))
	if names := macSymbolNames(t, macProgramAt(t, filepath.Join(dir, "all"))); !slices.Contains(names, "_only_in_runtime") || slices.Contains(names, "_runtime_extra") {
		t.Errorf("with -all_load the program has of clang's archive: %v", names)
	}
	// As with cc, a command that names its libraries itself does not get it.
	for _, opt := range []string{"-nostdlib", "-nodefaultlibs"} {
		if r := run("main.o", opt, "-lSystem", "-o", "bad"); r.status == 0 || !strings.Contains(r.stderr, "'_only_in_runtime'") {
			t.Errorf("%s: status %d, said %q", opt, r.status, r.stderr)
		}
	}
	// Xcode: <Developer>/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk
	// and <Developer>/Toolchains/XcodeDefault.xctoolchain.
	xcodeSDK := filepath.Join(dir, "Xcode/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk")
	xcodeArchive := filepath.Join(dir, "Xcode/Toolchains/XcodeDefault.xctoolchain/usr/lib/clang/17/lib/darwin/libclang_rt.osx.a")
	for _, d := range []string{filepath.Join(xcodeSDK, "usr/include"), filepath.Dir(xcodeArchive)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// What is not an archive, to show that a link which needs nothing of
	// it does not read it.
	if err := os.WriteFile(xcodeArchive, []byte("not an archive\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(xcodeSDK, "usr/lib"), os.DirFS(filepath.Join(sdk, "usr/lib"))); err != nil {
		t.Fatal(err)
	}
	xcode := macCommandFor(t, dir, macTarget, xcodeSDK)
	// The directory of the test may itself be behind a link, as on a Mac.
	if real, err = filepath.EvalSymlinks(xcodeArchive); err != nil {
		t.Fatal(err)
	}
	if r := xcode("-print-libgcc-file-name"); strings.TrimSpace(r.stdout) != real {
		t.Errorf("with the SDK of Xcode -print-libgcc-file-name prints %q, want %s", r.stdout, real)
	}
	ranClean(t, xcode("plain.c", "-o", "plain"))
	if r := xcode("main.o", "-o", "bad"); r.status == 0 || !strings.Contains(r.stderr, "libclang_rt.osx.a") {
		t.Errorf("an archive that cannot be read, and is needed: status %d, said %q", r.status, r.stderr)
	}
}

// needTool is needMac for a test that also needs a program of the Mac that
// the system does not come with.
func needTool(t *testing.T, name string) string {
	t.Helper()
	needMac(t)
	path, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv("GASTON_REQUIRE_MAC") != "" {
			t.Fatalf("GASTON_REQUIRE_MAC is set and this Mac has no %s", name)
		}
		t.Skipf("needs %s", name)
	}
	return path
}

// TestMacOSRunClangRuntime: on a Mac the archive that gaston finds is the one
// that clang names, and an object file of clang's that calls into it links
// with gaston's command as it does with cc, without naming the archive.
func TestMacOSRunClangRuntime(t *testing.T) {
	needMac(t)
	want := clangRuntimeArchive(t)
	if want == "" {
		t.Skip("this Mac has no archive of clang's routines")
	}
	dir := tree(t, map[string]string{
		"q.c": "#include <complex.h>\ndouble complex quotient(double complex a, double complex b) { return a / b; }\n",
		"main.c": "#include <complex.h>\n#include <stdio.h>\ndouble complex quotient(double complex, double complex);\n" +
			"int main(void) {\n\tdouble complex q = quotient(1.0 + 2.0 * I, 3.0 - 4.0 * I);\n" +
			"\tprintf(\"%.3f %.3f\\n\", creal(q), cimag(q));\n\treturn 0;\n}\n",
	})
	bin := driverBin(t)
	got := runIn(t, dir, bin, macTarget, "-print-libgcc-file-name")
	a, _ := filepath.EvalSymlinks(strings.TrimSpace(got.stdout))
	b, _ := filepath.EvalSymlinks(want)
	if got.status != 0 || a != b || a == "" {
		t.Errorf("-print-libgcc-file-name: status %d, %q; clang names %q", got.status, got.stdout, want)
	}
	// And the linker that libtool is to use by itself is the one that
	// clang names.
	for _, tool := range []string{"ld", "no-such-tool"} {
		mine := runIn(t, dir, bin, macTarget, "-print-prog-name="+tool)
		theirs := clangOnMac(t, dir, "-print-prog-name="+tool)
		a, _ := filepath.EvalSymlinks(strings.TrimSpace(mine.stdout))
		b, _ := filepath.EvalSymlinks(strings.TrimSpace(theirs.stdout))
		if mine.status != 0 || a != b || tool == "ld" && !filepath.IsAbs(a) {
			t.Errorf("-print-prog-name=%s: status %d, %q; clang names %q", tool, mine.status, mine.stdout, theirs.stdout)
		}
	}
	if r := clangOnMac(t, dir, "-O0", "-c", "q.c"); r.status != 0 {
		t.Fatalf("clang: %s", r.stderr)
	}
	if r := runIn(t, dir, "nm", "-u", "q.o"); !strings.Contains(r.stdout, "___divdc3") {
		t.Skipf("the object file of this clang does not call ___divdc3:\n%s", r.stdout)
	}
	if r := runIn(t, dir, bin, macTarget, "main.c", "q.o", "-o", "prog"); r.status != 0 || r.stderr != "" {
		t.Fatalf("gaston links clang's object file: status %d\n%s", r.status, r.stderr)
	}
	if got, want := runProgram(t, filepath.Join(dir, "prog")), "-0.200 0.400\n"; got != want {
		t.Errorf("the program prints %q, want %q", got, want)
	}
	if r := runIn(t, dir, bin, macTarget, "main.c", "q.o", "-nodefaultlibs", "-lSystem", "-o", "bad"); r.status == 0 || !strings.Contains(r.stderr, "___divdc3") {
		t.Errorf("-nodefaultlibs: status %d, said %q", r.status, r.stderr)
	}
}

// TestMacOSAppleTools: the tools that a build runs around the compiler are
// Apple's, and each works on what gaston wrote: ar, ranlib and libtool make
// archives of its object files, which it links; nm, otool and lipo read its
// files; strip and install_name_tool change them, and they still run.
func TestMacOSAppleTools(t *testing.T) {
	needMac(t)
	dir := tree(t, map[string]string{
		"one.c":  "static int helper(void) { return 1; }\nint one(void) { return helper(); }\n",
		"two.c":  "#include <stdio.h>\nint one(void);\nint two(void) { printf(\"two\\n\"); return one() + 1; }\n",
		"main.c": "#include <stdio.h>\nint two(void);\nint main(void) { printf(\"%d\\n\", two()); return 0; }\n",
	})
	const want = "two\n2\n"
	bin := driverBin(t)
	gaston := func(args ...string) {
		t.Helper()
		if r := runIn(t, dir, bin, append([]string{macTarget}, args...)...); r.status != 0 || r.stderr != "" {
			t.Fatalf("gaston %s: status %d\n%s", strings.Join(args, " "), r.status, r.stderr)
		}
	}
	// tool runs one of Apple's, which has to succeed without a word of
	// complaint, and returns what it printed.
	tool := func(name string, args ...string) string {
		t.Helper()
		r := runIn(t, dir, name, args...)
		if r.status != 0 || r.stderr != "" {
			t.Errorf("%s %s: status %d\n%s%s", name, strings.Join(args, " "), r.status, r.stdout, r.stderr)
		}
		return r.stdout
	}
	runs := func(prog string) {
		t.Helper()
		if got := runProgram(t, filepath.Join(dir, prog)); got != want {
			t.Errorf("%s prints %q, want %q", prog, got, want)
		}
	}
	copyOf := func(from, to string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, from))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, to), data, 0o755); err != nil {
			t.Fatal(err)
		}
		return to
	}
	gaston("-c", "one.c", "two.c", "main.c")

	// Archives: of ar, of ar and ranlib, of libtool, and gaston's own,
	// which cc links too and which ranlib writes again.
	tool("ar", "rc", "libar.a", "one.o", "two.o")
	tool("ar", "rc", "libranlib.a", "two.o", "one.o")
	tool("ranlib", "libranlib.a")
	tool("libtool", "-static", "-o", "liblibtool.a", "one.o", "two.o")
	gaston("-ar", "-o", "libgaston.a", "one.o", "two.o")
	if got := tool("ar", "t", "libgaston.a"); !strings.Contains(got, "one.o\n") || !strings.Contains(got, "two.o\n") {
		t.Errorf("ar t of gaston's archive:\n%s", got)
	}
	if r := runIn(t, dir, "cc", "main.o", "libgaston.a", "-o", "prog-cc"); r.status != 0 || r.stderr != "" {
		t.Errorf("cc links gaston's archive: status %d\n%s", r.status, r.stderr)
	} else {
		runs("prog-cc")
	}
	copyOf("libgaston.a", "libagain.a")
	tool("ranlib", "libagain.a")
	for _, lib := range []string{"ar", "ranlib", "libtool", "gaston", "again"} {
		gaston("main.o", "-L.", "-l"+lib, "-o", "prog-"+lib)
		runs("prog-" + lib)
		if got := tool("lipo", "-info", "lib"+lib+".a"); !strings.Contains(got, "arm64") {
			t.Errorf("lipo -info lib%s.a: %s", lib, got)
		}
	}

	// nm and otool read the object files and the program.
	if got := tool("nm", "one.o"); !strings.Contains(got, " T _one\n") || !strings.Contains(got, " t _helper\n") {
		t.Errorf("nm one.o:\n%s", got)
	}
	if got := tool("nm", "-u", "two.o"); !strings.Contains(got, "_one\n") || !strings.Contains(got, "_printf\n") {
		t.Errorf("nm -u two.o:\n%s", got)
	}
	if got := tool("nm", "-g", "prog-ar"); !strings.Contains(got, " T _main\n") || !strings.Contains(got, " U _printf\n") {
		t.Errorf("nm -g of the program:\n%s", got)
	}
	if got := tool("otool", "-hv", "prog-ar"); !strings.Contains(got, "EXECUTE") || !strings.Contains(got, "PIE") {
		t.Errorf("otool -hv of the program:\n%s", got)
	}
	if got := tool("otool", "-tV", "one.o"); !strings.Contains(got, "_one:\n") {
		t.Errorf("otool -tV one.o:\n%s", got)
	}
	if got := tool("otool", "-L", "prog-ar"); !strings.Contains(got, "/usr/lib/libSystem.B.dylib") {
		t.Errorf("otool -L of the program:\n%s", got)
	}

	// strip: the symbols that a file has for itself, of an object file,
	// which still links; and all that can go, of a program, which still
	// runs and still has a signature that the system takes.
	tool("strip", "-x", "-o", "one-x.o", "one.o")
	if got := tool("nm", "one-x.o"); strings.Contains(got, "_helper") || !strings.Contains(got, " T _one\n") {
		t.Errorf("nm of the object file after strip -x:\n%s", got)
	}
	gaston("main.o", "two.o", "one-x.o", "-o", "prog-x")
	runs("prog-x")
	tool("strip", copyOf("prog-ar", "prog-stripped"))
	if got := tool("nm", "prog-stripped"); strings.Contains(got, "_two") || !strings.Contains(got, "_printf") {
		t.Errorf("nm of the program after strip:\n%s", got)
	}
	runs("prog-stripped")
	if r := runIn(t, dir, "codesign", "--verify", "--verbose=4", "prog-stripped"); r.status != 0 {
		t.Errorf("codesign --verify after strip: status %d\n%s", r.status, r.stderr)
	}

	// lipo: what the file is for, a file of several machines with it as
	// the only one, which runs, and the file taken out of that again.
	if got := tool("lipo", "-info", "prog-ar"); !strings.Contains(got, "is architecture: arm64") {
		t.Errorf("lipo -info of the program: %s", got)
	}
	if got := tool("lipo", "-archs", "one.o"); strings.TrimSpace(got) != "arm64" {
		t.Errorf("lipo -archs one.o: %s", got)
	}
	tool("lipo", "-create", "prog-ar", "-output", "prog-fat")
	if got := tool("lipo", "-archs", "prog-fat"); strings.TrimSpace(got) != "arm64" {
		t.Errorf("lipo -archs of the file of several machines: %s", got)
	}
	runs("prog-fat")
	tool("lipo", "prog-fat", "-thin", "arm64", "-output", "prog-thin")
	fat, _ := os.ReadFile(filepath.Join(dir, "prog-thin"))
	thin, _ := os.ReadFile(filepath.Join(dir, "prog-ar"))
	if !bytes.Equal(fat, thin) {
		t.Errorf("what lipo takes out of its file is not the program that went in: %d and %d bytes", len(fat), len(thin))
	}

	// install_name_tool: a library gets the name of the file that it is,
	// the program is told the new name, and gets a directory to look in
	// more. The header has the room for that when the link was told so.
	gaston("-dynamiclib", "one.o", "-o", "libone.dylib", "-install_name", "@rpath/libone.dylib", "-headerpad_max_install_names")
	gaston("main.o", "two.o", "-L.", "-lone", "-o", "prog-lib", "-Wl,-rpath,@executable_path", "-headerpad_max_install_names")
	runs("prog-lib")
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	library := filepath.Join(real, "libone.dylib")
	tool("install_name_tool", "-id", library, "libone.dylib")
	tool("install_name_tool", "-change", "@rpath/libone.dylib", library, "-delete_rpath", "@executable_path",
		"-add_rpath", "/usr/local/lib/"+strings.Repeat("deep/", 40), "prog-lib")
	if got := tool("otool", "-L", "prog-lib"); !strings.Contains(got, "\t"+library+" ") {
		t.Errorf("otool -L after install_name_tool:\n%s", got)
	}
	if got := tool("otool", "-l", "prog-lib"); !strings.Contains(got, "deep/deep/") || strings.Contains(got, "path @executable_path ") {
		t.Errorf("otool -l after install_name_tool has not the new directory alone:\n%s", got)
	}
	runs("prog-lib")
	for _, file := range []string{"prog-lib", "libone.dylib"} {
		if r := runIn(t, dir, "codesign", "--verify", "--verbose=4", file); r.status != 0 {
			t.Errorf("codesign --verify %s after install_name_tool: status %d\n%s", file, r.status, r.stderr)
		}
	}
}

// buildSystemProject copies the project of testdata/mac/buildsys to a
// directory of its own, with a directory beside it to build in.
func buildSystemProject(t *testing.T) (src, build string) {
	t.Helper()
	from, err := filepath.Abs("testdata/mac/buildsys")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src, build = filepath.Join(dir, "src"), filepath.Join(dir, "build")
	if err := os.CopyFS(src, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	return src, build
}

// buildSystemRuns runs a command of a build system with gaston for macOS as
// the compiler, in the words by which a build is told so: CC.
func buildSystemRuns(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C", "CC="+driverBin(t)+" "+macAnyVersion)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

// builtProject looks at what a build system made of the project in build:
// the program prints what it is to print, and the three kinds of file are
// those kinds.
func builtProject(t *testing.T, build string) {
	t.Helper()
	const want = "greetings from a library, 3 + 4 = 7\n"
	if got := runProgram(t, filepath.Join(build, "hello")); got != want {
		t.Errorf("the program prints %q, want %q", got, want)
	}
	for file, kind := range map[string]string{"libgreet.dylib": "DYLIB", "plugin.so": "BUNDLE", "hello": "EXECUTE"} {
		if r := runIn(t, build, "otool", "-hv", file); !strings.Contains(r.stdout, kind) {
			t.Errorf("otool -hv %s has no %s:\n%s%s", file, kind, r.stdout, r.stderr)
		}
	}
}

// TestMacOSBuildCMake: a project of three files configures and builds with
// CMake and gaston as its compiler: a library, a plug-in, and a program that
// uses the first, which CMake's own test runs.
func TestMacOSBuildCMake(t *testing.T) {
	cmake := needTool(t, "cmake")
	src, build := buildSystemProject(t)
	said := buildSystemRuns(t, src, cmake, "-S", src, "-B", build, "-DCMAKE_BUILD_TYPE=Release")
	t.Logf("cmake:\n%s", said)
	if !strings.Contains(said, "The C compiler identification is GNU 13.3.0") {
		t.Errorf("CMake does not take gaston for a compiler with GCC's options")
	}
	cache, err := os.ReadFile(filepath.Join(build, "CMakeCache.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"HAVE_STDIO_H:INTERNAL=1", "HAVE_STRLCPY:INTERNAL=1", "HAVE_NO_SUCH_FUNCTION:INTERNAL=\n", "SIZEOF_LONG:INTERNAL=8"} {
		if !strings.Contains(string(cache), want) {
			t.Errorf("CMakeCache.txt has no %q", want)
		}
	}
	t.Logf("build:\n%s", buildSystemRuns(t, src, cmake, "--build", build, "--verbose"))
	t.Logf("ctest:\n%s", buildSystemRuns(t, build, needTool(t, "ctest"), "--output-on-failure"))
	builtProject(t, build)
}

// TestMacOSBuildMeson: the same with Meson, which finds out what the linker
// is before it writes a command.
func TestMacOSBuildMeson(t *testing.T) {
	meson := needTool(t, "meson")
	needTool(t, "ninja")
	src, build := buildSystemProject(t)
	said := buildSystemRuns(t, src, meson, "setup", build, src)
	t.Logf("meson setup:\n%s", said)
	if !regexp.MustCompile(`C linker for the host machine: .* ld64 ` + regexp.QuoteMeta(macLinkerLevel)).MatchString(said) {
		t.Errorf("Meson does not find a linker that takes Apple's options")
	}
	for _, want := range []string{`Checking for function "strlcpy" : YES`, `Checking for function "no_such_function" : NO`, `Has header "stdio.h" : YES`, `Checking for size of "long" : 8`} {
		if !strings.Contains(said, want) {
			t.Errorf("meson setup has no %q", want)
		}
	}
	t.Logf("meson compile:\n%s", buildSystemRuns(t, src, meson, "compile", "-C", build, "-v"))
	t.Logf("meson test:\n%s", buildSystemRuns(t, src, meson, "test", "-C", build))
	builtProject(t, build)
}

// TestMacOSMarkersOfOwnHeaders: in the text of -E, a header that is in gaston
// itself has the name that GCC gives what it has built in, and not a name of
// its own that is no file. Perl's makedepend takes every other name in a
// marker for a file that the object file is made of, and make then looks for
// it (GAST-159).
func TestMacOSMarkersOfOwnHeaders(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": "#include <float.h>\n#include <stdarg.h>\nint x = FLT_DIG;\nva_list v;\n"})
	r := runIn(t, dir, driverBin(t), macTarget, "-E", "a.c")
	if r.status != 0 || r.stderr != "" {
		t.Fatalf("status %d: %s", r.status, r.stderr)
	}
	builtIn := 0
	for _, line := range strings.Split(r.stdout, "\n") {
		rest, _ := strings.CutPrefix(line, "# ")
		pos, _, ok := cutPos(rest)
		switch {
		case !ok || rest == line:
		case pos.file == "<built-in>":
			builtIn++
		case strings.HasPrefix(pos.file, "<"):
			t.Errorf("a marker names %s, which is no file: %s", pos.file, line)
		}
	}
	if builtIn == 0 {
		t.Errorf("no marker names <built-in>:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, "int x = 6;") {
		t.Errorf("FLT_DIG is not that of <float.h>:\n%s", r.stdout)
	}
}
