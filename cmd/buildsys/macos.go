package main

// macos.go: the packages for macOS (GAST-157), run on a Mac with -macos.
//
// CC is "gaston --target=arm64-apple-macos", and the reference is the cc of
// the Mac, which is Apple's clang. The rule is the one for Linux: a package
// builds with its own configure and make and passes its own tests, and what
// its configure answered gaston is what it answered the reference. The
// reference is on the same machine here, so its answers are not tracked: a
// run with -cc /usr/bin/cc -refresh writes them, into the directory of the
// builds, and the run with gaston reads them there. What is tracked are the
// two baselines: buildsys-macos.txt, the results, and
// buildsys-config-macos.txt, the answers that differ, each with its cause.
//
// The packages are those of the list for Linux that are ported, with the
// options that their rules for "darwin" need. Each is built with its static
// library alone and with its shared library, as there.

const macTarget = "--target=arm64-apple-macos"

// forMacOS makes the run one for macOS.
func forMacOS() {
	packages = macPackages
	baseline = "third-party/programs/buildsys-macos.txt"
	configBaseline = "third-party/programs/buildsys-config-macos.txt"
	configRefs = "build/buildsys-macos/config"
	hostTools = []string{"make", "sh", "cp", "cc", "otool", "nm"}
	target, work = macTarget, "buildsys-macos"
}

// macLibrary says "shared library" if the build made file a library of
// macOS that exports symbol and names the library of the system.
func macLibrary(file, symbol string) step {
	return step{name: "library", argv: []string{"sh", "-c", `h=$(otool -hv "$1") && l=$(otool -L "$1") && s=$(nm -gU "$1") || exit 1
case $h in *DYLIB*) ;; *) echo "$h"; exit 1;; esac
case $l in */usr/lib/libSystem.B.dylib*) ;; *) echo "$l"; exit 1;; esac
echo "$s" | grep -q " T _$2\$" && echo "shared library"`, "sh", file, symbol}, wants: "shared library\n"}
}

var macPackages = []pkg{
	{name: "zlib", dir: "zlib-1.3.1", config: configSource{headers: []string{"zconf.h"},
		makefile: "Makefile", makeVars: []string{"CFLAGS", "SFLAGS"}, log: "configure.log"}, steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--static"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "test"}},
	}},
	{name: "zlib-shared", dir: "zlib-1.3.1", config: configSource{headers: []string{"zconf.h"},
		makefile: "Makefile", makeVars: []string{"CFLAGS", "SFLAGS", "LDSHARED"}, log: "configure.log"}, steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "test"}, wants: "*** zlib shared test OK ***"},
		macLibrary("libz.1.3.1.dylib", "deflate"),
	}},
	// libpng with the zlib of the system, which the SDK has the header and
	// the library of.
	{name: "libpng", dir: "libpng-1.6.43", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
	}},
	{name: "libpng-shared", dir: "libpng-1.6.43", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
		macLibrary(".libs/libpng16.16.dylib", "png_create_read_struct"),
	}},
	{name: "pcre2", dir: "pcre2-10.43", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
	}, failsAt: map[string]bool{"RunTest": true, "RunGrepTest": false}},
	{name: "pcre2-shared", dir: "pcre2-10.43", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
		macLibrary(".libs/libpcre2-8.0.dylib", "pcre2_compile_8"),
	}, failsAt: map[string]bool{"RunTest": true, "RunGrepTest": false}},
	gnu("xz", "xz-5.4.7", "--disable-shared"),
	func() pkg {
		p := gnu("xz-shared", "xz-5.4.7")
		p.steps = append(p.steps, macLibrary("src/liblzma/.libs/liblzma.5.dylib", "lzma_easy_encoder"))
		return p
	}(),
	{name: "sqlite", dir: "sqlite-autoconf-3460100", steps: []step{
		// Line editing needs a library that is not built here.
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared",
			"--disable-readline", "--disable-editline", "--disable-dynamic-extensions"}},
		{name: "make", argv: []string{"make", "{j}"}},
		// The amalgamation has no tests.
		{name: "run", argv: []string{"./sqlite3", ":memory:"},
			input: "buildsys-sqlite.sql", output: "buildsys-sqlite.out"},
	}},
	{name: "sqlite-shared", dir: "sqlite-autoconf-3460100", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-readline", "--disable-editline"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "run", argv: []string{"./sqlite3", ":memory:"},
			input: "buildsys-sqlite.sql", output: "buildsys-sqlite.out"},
		macLibrary(".libs/libsqlite3.0.dylib", "sqlite3_open"),
		// An extension that the program loads while it runs: a plug-in.
		{name: "extension", argv: []string{"sh", "-s", "--", "{cc}"}, input: "buildsys-sqlite-extension-macos.sh", wants: "42|loaded\n"},
	}},
}
