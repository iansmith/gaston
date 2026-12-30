// Command buildsys builds real packages with their own configure and make, with
// CC="gaston -musl", runs their tests and compares what passed with
// third-party/programs/buildsys.txt. It is the check that gaston works as the
// compiler of a build system; cmd/progtest, which compiles file by file and
// compares with gcc, does not see that.
//
// Run it from the repository root, after third-party/musl/fetch.sh and
// third-party/programs/fetch.sh:
//
//	go run ./cmd/buildsys              # exit 1 if anything is worse than the baseline
//	go run ./cmd/buildsys -run zstd     # -timeout 30m: the limit of one package
//	go run ./cmd/buildsys -shards 4 -j 3   # four packages at a time
//	go run ./cmd/buildsys -sysroot build/musl-sysroot
//	go run ./cmd/buildsys -expensive -run '^(coreutils|grep|sed)$' -timeout 2h
//	go run ./cmd/buildsys -cc "$PWD/build/musl-ref/sysroot/bin/musl-gcc -static"
//	go run ./cmd/buildsys -run shared -cc "$PWD/build/musl-shared-ref/sysroot/bin/musl-gcc -mno-outline-atomics"
//	go run ./cmd/buildsys -o third-party/programs/buildsys.txt   # new baseline
//
// Each run also compares what configure answered with the reference's answers,
// see config.go: -configure stops after configure, -nobuild reads the builds
// there are and -cc CC -refresh caches the reference's answers.
//
// -cc is the reference: what a test does with another compiler says whether its
// failure is gaston's. Those builds are in build/buildsys/ref, beside gaston's,
// so that the two config.h and config.status of a package can be compared.
//
// The host needs make, sh, cp, gcc (the host's compiler for BusyBox's build
// tools), readelf (the tests of zstd) and perl (the tests of GNU make). It
// does not need makeinfo.
package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"gaston/internal/rundir"
)

const (
	pass     = "PASS"
	failed   = "FAIL"
	timedOut = "TIMEOUT"
	notRun   = "NOT-RUN"

	sources = "third-party/programs/src"

	workloads = "third-party/programs/workloads"
)

// For macOS they are others (macos.go).
var (
	baseline  = "third-party/programs/buildsys.txt"
	hostTools = []string{"make", "sh", "cp", "gcc", "readelf", "perl"}
	// target is what CC has after gaston, and work the directory of the
	// builds.
	target = "-musl"
	work   = "buildsys"
	// referenceHeld is whether a run with -cc fails where the reference
	// does worse than the baseline.
	referenceHeld = true
)

// A step is one command of a package's build. In its arguments {cc} is the
// compiler, {j} the -j flag, {here} the directory of
// the build, {workloads} that of the scripts, and {zlib} the directory that the package zlib was
// built in, as {zlib-shared} is that of its build with a shared library.
type step struct {
	name string
	env  []string
	argv []string
	// wants, when not empty, must be in the output: the step has no tests of
	// its own that would fail.
	stdin, wants string
	// Files of third-party/programs/workloads: the step's input, and what its
	// output must be, byte for byte.
	input, output string
}

type pkg struct {
	name, dir string
	needs     []string // other packages, built first
	steps     []step
	// failsAt are tests whose log says where they stopped: the first or the
	// last "Test N" in it.
	failsAt map[string]bool // test name → the last one
	config  configSource
}

var configureCC = []string{"CC={cc}"}

// configurePIE is for a program that loads libraries while it runs: gaston's
// are static unless they are asked for or use a shared library. Where gcc is
// the compiler these options are its default.
var configurePIE = []string{"CC={cc} -fPIE -pie"}

// busybox builds BusyBox with its own Makefile, which is Kbuild, and runs its
// testsuite. The config step (a script of workloads/) is defconfig without tc,
// and what the build needs of the host; the test step gives the testsuite's
// lines the form that testResults reads. make's arguments come after CC.
func busybox(name string, makeArgs ...string) pkg {
	// bzip2 and the kernel's headers are in the directories of the config step.
	const withHost = `PATH=$PWD/host:$PATH exec make "$@" CONFIG_EXTRA_CFLAGS=-I$PWD/kernel`
	return pkg{name: name, dir: "busybox-1.36.1", steps: []step{
		{name: "config", argv: []string{"sh", "-s"}, input: "buildsys-busybox-config.sh"},
		{name: "make", argv: append([]string{"sh", "-c", withHost, "make", "{j}", "CC={cc}", "HOSTCC=gcc"}, makeArgs...)},
		{name: "test", argv: []string{"sh", "-s"}, input: "buildsys-busybox-test.sh", wants: " tests\n"},
	}}
}

// git builds git with its Makefile, which asks the host with uname and has
// no configure step, and runs its unit tests and a slice of its test suite (a
// script of workloads/, which says what the slice is). What it is built
// without needs a library that is not here (OpenSSL, curl, expat) or an
// interpreter for commands that the slice does not run; NO_REGEX gives it
// its own copy of glibc's regex, since musl's has no REG_STARTEND. CFLAGS
// replaces the Makefile's -g -O2 -Wall.
func gitPackage() pkg {
	return pkg{name: "git", dir: "git-2.45.2", needs: []string{"zlib"}, steps: []step{
		{name: "make", argv: []string{"make", "{j}", "CC={cc}", "CFLAGS=-I{zlib}", "LDFLAGS=-L{zlib}",
			"NO_OPENSSL=1", "NO_CURL=1", "NO_EXPAT=1", "NO_GETTEXT=1", "NO_PERL=1", "NO_PYTHON=1", "NO_TCLTK=1",
			"NO_REGEX=NeedsStartEnd", "NO_INSTALL_HARDLINKS=1"}},
		{name: "test", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-git-test.sh", wants: " scripts\n"},
	}}
}

// openssl builds OpenSSL with its assembly, which the compiler assembles from
// .S files, and runs a slice of its tests (a script of workloads/, which says
// what the slice is). Configure is a Perl program; the
// configure step (a script of workloads/ too) runs it and gives the build the
// kernel's headers.
func opensslPackage() pkg {
	return pkg{name: "openssl", dir: "openssl-3.0.15", steps: []step{
		{name: "configure", env: configurePIE, argv: []string{"sh", "-s"}, input: "buildsys-openssl-config.sh"},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "test", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-openssl-test.sh", wants: " recipes\n"},
	}}
}

// python builds CPython, which loads the C modules of its standard library,
// and runs a slice of its test suite (scripts of
// workloads/ for the configure and the test step).
func pythonPackage() pkg {
	return pkg{name: "python", dir: "Python-3.12.7", needs: []string{"zlib-shared"}, steps: []step{
		{name: "configure", env: []string{configurePIE[0], "ZLIB_CFLAGS=-I{zlib-shared}", "ZLIB_LIBS=-L{zlib-shared} -Wl,-rpath,{zlib-shared} -lz"},
			argv: []string{"sh", "-s"}, input: "buildsys-python-config.sh"},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "test", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-python-test.sh", wants: " modules\n"},
	}}
}

// curl builds curl and runs its unit tests, which need no server. They are
// built with --enable-debug only. The options without a library keep configure
// from finding the host's.
// -n is without valgrind, which the tests would use if the host has it: in a
// static program it does not know musl's malloc, and reports that function in
// test 2600, with gcc as the compiler too.
func curl(name string, options ...string) pkg {
	return pkg{name: name, dir: "curl-8.24.0", steps: []step{
		{name: "configure", env: configureCC, argv: append([]string{"./configure", "--without-ssl", "--disable-shared",
			"--enable-debug", "--without-zlib", "--without-libpsl", "--without-brotli", "--without-zstd",
			"--without-libidn2", "--without-nghttp2", "--disable-ldap"}, options...)},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "-C", "tests", "test", "TFLAGS=-n -a -am unittest"}},
	}}
}

// gnu is a package built with gnulib. --disable-nls leaves out libintl, which
// musl has only a part of; -k runs every directory of tests after one fails.
func gnu(name, dir string, options ...string) pkg {
	return pkg{name: name, dir: dir, steps: []step{
		{name: "configure", env: configureCC, argv: append([]string{"./configure", "--disable-nls"}, options...)},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "-k", "{j}", "check"}},
	}}
}

// sharedLibrary says "shared library" if the build made file one, which
// exports symbol, asks for musl's C library and leaves its code as it is.
func sharedLibrary(file, symbol string) []string {
	return []string{"sh", "-c", `d=$(readelf -dW "$1") && s=$(readelf -W --dyn-syms "$1") || exit 1
case $d in *TEXTREL*) echo "text relocations"; exit 1;; esac
case $d in *"Shared library: [libc.so]"*) ;; *) echo "$d"; exit 1;; esac
echo "$s" | grep -q " GLOBAL DEFAULT  *[0-9]* $2\(@@.*\)*\$" && echo "shared library"`, "sh", file, symbol}
}

// byDefault leaves out the option that a package without shared libraries has.
func byDefault(p pkg) pkg {
	p.steps = slices.Clone(p.steps)
	for i, s := range p.steps {
		p.steps[i].argv = slices.DeleteFunc(slices.Clone(s.argv), func(a string) bool { return a == "--disable-shared" })
	}
	return p
}

// withLibrary adds the look at a library as the last step.
func withLibrary(p pkg, file, symbol string) pkg {
	return withStep(p, step{name: "library", argv: sharedLibrary(file, symbol), wants: "shared library\n"})
}

// withStep adds a last step.
func withStep(p pkg, s step) pkg {
	p.steps = append(slices.Clone(p.steps), s)
	return p
}

var packages = []pkg{
	{name: "zlib", dir: "zlib-1.3.1", config: configSource{headers: []string{"zconf.h"},
		makefile: "Makefile", makeVars: []string{"CFLAGS", "SFLAGS"}, log: "configure.log"}, steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--static"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "test"}},
	}},
	// The -shared packages are built as their configure has it by default: a
	// shared library beside the static one, and programs that use it.
	{name: "zlib-shared", dir: "zlib-1.3.1", config: configSource{headers: []string{"zconf.h"},
		makefile: "Makefile", makeVars: []string{"CFLAGS", "SFLAGS", "LDSHARED"}, log: "configure.log"}, steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}"}},
		// "make test" passes by the static library alone, too.
		{name: "check", argv: []string{"make", "test"}, wants: "*** zlib shared test OK ***"},
	}},
	{name: "zstd", dir: "zstd-1.5.6", steps: []step{
		{name: "lib", argv: []string{"make", "{j}", "-C", "lib", "libzstd.a", "CC={cc}"}},
		{name: "programs", argv: []string{"make", "{j}", "-C", "programs", "zstd", "CC={cc}"}},
		{name: "check", argv: []string{"make", "{j}", "check", "CC={cc}"}},
	}},
	{name: "libpng", dir: "libpng-1.6.43", needs: []string{"zlib"}, steps: []step{
		{name: "configure", env: []string{"CC={cc}", "CPPFLAGS=-I{zlib}", "LDFLAGS=-L{zlib}"},
			argv: []string{"./configure", "--disable-shared"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
	}},
	{name: "libpng-shared", dir: "libpng-1.6.43", needs: []string{"zlib-shared"}, steps: []step{
		{name: "configure", env: []string{"CC={cc}", "CPPFLAGS=-I{zlib-shared}", "LDFLAGS=-L{zlib-shared} -Wl,-rpath,{zlib-shared}"},
			argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
		{name: "library", argv: sharedLibrary(".libs/libpng16.so.16", "png_create_read_struct"), wants: "shared library\n"},
	}},
	{name: "pcre2", dir: "pcre2-10.43", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
	}, failsAt: map[string]bool{"RunTest": true, "RunGrepTest": false}},
	{name: "pcre2-shared", dir: "pcre2-10.43", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "library", argv: sharedLibrary(".libs/libpcre2-8.so.0", "pcre2_compile_8"), wants: "shared library\n"},
		// Fails with musl whatever the compiler, as in pcre2.
		{name: "check", argv: []string{"make", "{j}", "check"}},
	}, failsAt: map[string]bool{"RunTest": true, "RunGrepTest": false}},
	{name: "bc", dir: "bc-1.07.1", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure"}},
		{name: "make", argv: []string{"make", "{j}", "MAKEINFO=true"}},
		{name: "check", argv: []string{"make", "{j}", "check", "MAKEINFO=true"}},
		// bc's "make check" tests nothing.
		{name: "run", argv: []string{"bc/bc", "-lq"}, stdin: "2^100\nscale=20\n4*a(1)\nquit\n",
			wants: "1267650600228229401496703205376\n3.14159265358979323844\n"},
	}},
	gnu("sed", "sed-4.9"),
	grepPackage(),
	gnu("diffutils", "diffutils-3.10"),
	gnu("gzip", "gzip-1.13"),
	gnu("xz", "xz-5.4.7", "--disable-shared"),
	withLibrary(gnu("xz-shared", "xz-5.4.7"), "src/liblzma/.libs/liblzma.so.5", "lzma_easy_encoder"),
	gnu("tar", "tar-1.35"),
	{name: "ncurses", dir: "ncurses-6.4", config: configSource{headers: []string{"include/ncurses_cfg.h"},
		makefile: "ncurses/Makefile", makeVars: []string{"CFLAGS"}}, steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--without-shared", "--without-debug",
			"--without-cxx", "--without-cxx-binding", "--without-ada", "--without-manpages"}},
		// The programs of test/ are built too. They are interactive.
		{name: "make", argv: []string{"make", "{j}"}},
		// What runs without a terminal: compile an entry and read it back.
		{name: "run", argv: []string{"sh", "-c", "progs/tic -o db -e vt100 misc/terminfo.src && " +
			"TERMINFO=db progs/tput -T vt100 cols"}, wants: "80\n"},
	}},
	{name: "expat", dir: "expat-2.6.2", steps: []step{
		// configure demands a C++ compiler for the tests, which only
		// runtests_cxx uses; the cache variable says there is one.
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared", "--without-docbook",
			"ax_cv_cxx_compile_cxx11__std_cpp11=yes"}},
		{name: "make", argv: []string{"make", "{j}"}},
		// runtests_cxx needs a C++ compiler.
		{name: "check", argv: []string{"make", "{j}", "check", "check_PROGRAMS=runtests", "TESTS=runtests"}},
	}},
	{name: "expat-shared", dir: "expat-2.6.2", steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--without-docbook",
			"ax_cv_cxx_compile_cxx11__std_cpp11=yes"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check", "check_PROGRAMS=runtests", "TESTS=runtests"}},
		{name: "library", argv: sharedLibrary("lib/.libs/libexpat.so.1", "XML_ParserCreate"), wants: "shared library\n"},
	}},
	{name: "sqlite", dir: "sqlite-autoconf-3460100", steps: []step{
		// Line editing and loadable extensions need libraries of the host's and dlopen.
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared",
			"--disable-readline", "--disable-editline", "--disable-dynamic-extensions"}},
		{name: "make", argv: []string{"make", "{j}"}},
		// The amalgamation has no tests.
		{name: "run", argv: []string{"./sqlite3", ":memory:"},
			input: "buildsys-sqlite.sql", output: "buildsys-sqlite.out"},
	}},
	{name: "sqlite-shared", dir: "sqlite-autoconf-3460100", steps: []step{
		// The program loads extensions, which a static one cannot; gaston's
		// are static unless they are asked for or use a shared library.
		{name: "configure", env: configurePIE, argv: []string{"./configure", "--disable-readline", "--disable-editline"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "run", argv: []string{"./sqlite3", ":memory:"},
			input: "buildsys-sqlite.sql", output: "buildsys-sqlite.out"},
		{name: "library", argv: sharedLibrary(".libs/libsqlite3.so.0", "sqlite3_open"), wants: "shared library\n"},
		// An extension that the program loads while it runs.
		{name: "extension", argv: []string{"sh", "-s", "--", "{cc}"}, input: "buildsys-sqlite-extension.sh", wants: "42|loaded\n"},
	}},
	gnu("coreutils", "coreutils-9.5"),
	// src/factor.c multiplies and adds with the inline asm of longlong.h, which
	// gaston did not compile before it had an assembler; "coreutils" above has
	// it now. This is the package's switch for portable code, kept so that
	// both ways of building it stay checked.
	gnu("coreutils-noasm", "coreutils-9.5", "CPPFLAGS=-DUSE_LONGLONG_H=0"),
	curl("curl"),
	withLibrary(byDefault(curl("curl-shared")), "lib/.libs/libcurl.so.4", "curl_easy_init"),
	// lib/easy_lock.h waits with inline asm where it has <stdatomic.h>, which
	// gaston did not compile before it had an assembler; "curl" above has it
	// now. Without the header libcurl uses a pthread mutex, and this entry
	// keeps that way of building it checked.
	curl("curl-mutex", "ac_cv_header_stdatomic_h=no"),
	// Kbuild links the objects of a directory into one with "$(LD) -r", and
	// LD is "$(CC) -nostdlib": gaston's relocatable link (relink.go).
	busybox("busybox"),
	gitPackage(),
	opensslPackage(),
	pythonPackage(),
	perlPackage(),
	gawkPackage(),
	findutilsPackage(),
	patchPackage(),
	m4Package(),
	pkgconfPackage(),
	gmpPackage(),
	libunistringPackage(),
	libffiPackage(),
	gcPackage(),
	guilePackage(),
	makePackage(),
}

// A result is one line of the baseline: a step, or one test of a step that
// names its tests, as automake's "make check" does.
type result struct{ pkg, step, class string }

func (r result) key() string { return r.pkg + " " + r.step }

type config struct {
	ctx           context.Context // ends when the run is interrupted; nil for never
	root, dir, cc string
	jobs          int
	timeout       time.Duration
	env           []string // of every step
}

// expensive is the environment in which the test suites made with gnulib
// (coreutils, grep, sed, ...) run the tests that they skip for the time or the
// memory that these take. Guile's steps go by it, too.
var expensive = []string{"RUN_EXPENSIVE_TESTS=yes", "RUN_VERY_EXPENSIVE_TESTS=yes"}

func main() {
	var (
		jobs    = flag.Int("j", 2, "the -j of each package's make")
		shards  = flag.Int("shards", 1, "packages to build at the same time, each with its own -j; the results are those of one at a time")
		runExpr = flag.String("run", "", "only packages whose name matches this regexp, and those they need")
		sysroot = flag.String("sysroot", "", "an installed sysroot of gaston -musl (default: make one with cmd/muslbuild)")
		cc      = flag.String("cc", "", "build with this compiler, not with gaston: the reference")
		out     = flag.String("o", "", "results file (default results.txt in the directory of the builds)")
		timeout = flag.Duration("timeout", 20*time.Minute, "time limit for one package, all its steps")
		refresh = flag.Bool("refresh", false, "with -cc: write the reference's configure answers, to "+configRefs+" or with -macos to the directory of the builds")
		only    = flag.Bool("configure", false, "stop after each package's configure, to compare what it answered")
		nobuild = flag.Bool("nobuild", false, "build nothing: compare the configure answers of the builds there are")
		costly  = flag.Bool("expensive", false, "run the tests, too, that GNU packages skip as expensive, and all of Guile's bootstrap, which the baseline has as skipped; use it with -run and a longer -timeout")
	)
	flag.BoolFunc("macos", "on a Mac: build for macOS, with CC=\"gaston "+macTarget+"\", the packages that are ported to it; the reference (-cc) is the cc of the Mac, and its answers are not tracked", func(value string) error {
		if on, err := strconv.ParseBool(value); err != nil || !on {
			return err
		}
		forMacOS()
		return nil
	})
	flag.Usage = func() {
		var names []string
		for _, p := range packages {
			names = append(names, p.name)
		}
		fmt.Fprintf(flag.CommandLine.Output(), "usage: go run ./cmd/buildsys [flags]\n\n"+
			"Builds %s with CC=\"gaston %s\" and compares with\n%s.\n"+
			"The host needs %s; not makeinfo.\n\n", strings.Join(names, ", "), target, baseline, strings.Join(hostTools, ", "))
		flag.PrintDefaults()
	}
	flag.Parse()
	if *refresh && *cc == "" {
		fatalf("-refresh takes the answers of a reference compiler: give -cc")
	}
	root, err := os.Getwd()
	check(err)
	if _, err := os.Stat(filepath.Join(root, "third-party/programs/fetch.sh")); err != nil {
		fatalf("run from the repository root: %v", err)
	}
	for _, tool := range hostTools {
		if _, err := exec.LookPath(tool); err != nil {
			fatalf("the host needs %s: %v", tool, err)
		}
	}
	selected, err := selectPackages(*runExpr)
	check(err)
	for _, p := range selected {
		if _, err := os.Stat(filepath.Join(root, sources, p.dir)); err != nil {
			fatalf("run third-party/programs/fetch.sh first: %v", err)
		}
	}
	// Read before the run, which -o may point at the same file.
	tracked, comments, err := readBaseline(filepath.Join(root, baseline))
	if err != nil && !(errors.Is(err, os.ErrNotExist) && *out != "") {
		fatalf("%v", err)
	}

	// A step runs in a process group of its own, so an interrupt has to be
	// passed on.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, abort = context.WithCancel(ctx)
	cfg := &config{ctx: ctx, root: root, dir: filepath.Join(root, "build", work), jobs: max(*jobs, 1), timeout: *timeout}
	if *costly {
		cfg.env = expensive
	}
	// The packages are copied here, and some carry Go files (git's contrib/): a
	// go.mod of its own keeps them out of gaston's module and so out of "./...".
	check(os.MkdirAll(cfg.dir, 0o755))
	check(os.WriteFile(filepath.Join(cfg.dir, "go.mod"), []byte("module buildsys-work\n"), 0o644))
	cfg.cc = filepath.Join(cfg.dir, "gaston") + " " + target
	if *cc != "" {
		cfg.cc = *cc
		cfg.dir = filepath.Join(cfg.dir, "ref")
	}
	check(os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755))
	// One run at a time in a directory: the packages are built in fixed places.
	// The reference has a directory and so a lock of its own.
	lock, err := os.OpenFile(filepath.Join(cfg.dir, "lock"), os.O_CREATE|os.O_RDWR, 0o644)
	check(err)
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fatalf("another run is using %s: %v", cfg.dir, err)
	}
	if *cc == "" && !*nobuild {
		gaston := filepath.Join(cfg.dir, "gaston")
		mustRun(root, "go", "build", "-o", gaston, ".")
		if target == macTarget {
			// The libraries are those of the SDK of the Mac.
		} else if *sysroot == "" {
			// Where gaston looks for it: beside itself.
			// Dynamic programs find the loader there, too.
			installed := filepath.Join(cfg.dir, "musl-sysroot")
			mustRun(root, "go", "run", "./cmd/muslbuild", "-gaston", gaston, "-out", filepath.Join(cfg.dir, "musl"),
				"-install", installed, "-syslibdir", filepath.Join(installed, "lib"), "-j", strconv.Itoa(cfg.jobs))
		} else {
			abs, err := filepath.Abs(*sysroot)
			check(err)
			cfg.cc += " --sysroot=" + abs
		}
	}

	trackedConfig, causes, err := readConfigBaseline(filepath.Join(root, configBaseline))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fatalf("%v", err)
	}
	var results []result
	var differ []difference
	compared := map[string]bool{}
	configWorse, unanswered := 0, 0
	type built struct {
		results []result
		took    time.Duration
	}
	inShards(selected, *shards, func(p pkg) built {
		if *nobuild {
			return built{}
		}
		start := time.Now()
		if *only && !needed(selected, p.name) {
			p.steps = throughConfigure(p.steps)
		}
		return built{cfg.build(filepath.Join(root, sources, p.dir), p), time.Since(start)}
	}, func(p pkg, b built) {
		if ctx.Err() != nil {
			fatalf("interrupted")
		}
		if !*nobuild {
			for _, r := range b.results {
				fmt.Printf("%s %s\n", r.key(), r.class)
			}
			fmt.Printf("(%s: %s)\n", p.name, wholeSeconds(b.took))
			results = append(results, b.results...)
		}
		got, err := cfg.answers(p)
		check(err)
		ref := filepath.Join(root, configRefs, p.name+".txt")
		switch {
		case *refresh && slices.ContainsFunc(b.results, func(r result) bool { return r.step == "configure" && r.class != pass }):
			// What a configure that did not end answered is not what
			// the reference answers.
			unanswered++
			fmt.Printf("worse: configure: %s did not pass with %s: its answers are not kept\n", p.name, *cc)
		case *refresh:
			// A package that has no configure has no file.
			if len(got) > 0 {
				check(os.MkdirAll(filepath.Dir(ref), 0o755))
				check(writeReference(ref, got))
			}
		case *cc == "":
			want, err := readReference(ref)
			switch {
			case errors.Is(err, os.ErrNotExist) && len(got) == 0:
			case errors.Is(err, os.ErrNotExist):
				configWorse++
				fmt.Printf("worse: configure: %s has no reference answers: run -cc CC -refresh\n", p.name)
			case len(got) == 0:
				configWorse++
				fmt.Printf("worse: configure: %s answered nothing\n", p.name)
			default:
				check(err)
				compared[p.name] = true
				differ = append(differ, differences(p.name, got, want)...)
			}
		}
	})
	if *cc == "" {
		check(os.WriteFile(filepath.Join(cfg.dir, "config.txt"), []byte(formatDifferences(differ, causes)), 0o644))
		configWorse += compareConfig(os.Stdout, trackedConfig, differ, compared)
	}
	if *nobuild || *only {
		if configWorse > 0 {
			os.Exit(1)
		}
		return
	}
	if *out == "" {
		*out = filepath.Join(cfg.dir, "results.txt")
	}
	check(os.WriteFile(*out, []byte(format(results, comments)), 0o644))
	fmt.Printf("results: %s\nlogs: %s\n", *out, filepath.Join(cfg.dir, "log"))
	worse := configWorse + unanswered
	if *cc == "" || referenceHeld {
		// With -run, a line of the baseline that the run did not give
		// is missed for the packages that ran.
		var ran map[string]bool
		if *runExpr != "" {
			ran = map[string]bool{}
			for _, p := range selected {
				ran[p.name] = true
			}
		}
		worse += compare(os.Stdout, tracked, results, ran)
	} else {
		fmt.Printf("%s is not held to %s, which is gaston's\n", *cc, baseline)
	}
	if worse > 0 {
		os.Exit(1)
	}
}

// needed reports whether another of the packages is built with name, which then
// is built to the end.
func needed(selected []pkg, name string) bool {
	return slices.ContainsFunc(selected, func(p pkg) bool { return slices.Contains(p.needs, name) })
}

// throughConfigure are the steps up to configure, none without one.
func throughConfigure(steps []step) []step {
	i := slices.IndexFunc(steps, func(s step) bool { return s.name == "configure" })
	return steps[:i+1]
}

// answers reads what configure answered where p was built.
func (cfg *config) answers(p pkg) (answers, error) {
	work := filepath.Join(cfg.dir, p.name)
	return readAnswers(work, p.config, strings.NewReplacer(work, "$SRC", cfg.dir, "$BUILD", cfg.root, "$ROOT"))
}

// wholeSeconds rounds up: a package that takes under half a second did not
// take none.
func wholeSeconds(d time.Duration) time.Duration {
	return (d + time.Second - 1).Truncate(time.Second)
}

func selectPackages(expr string) ([]pkg, error) {
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, fmt.Errorf("-run: %v", err)
	}
	want := map[string]bool{}
	// A needed package comes before the one that needs it in the list, so from
	// the end every package is seen after those that need it.
	for _, p := range slices.Backward(packages) {
		if want[p.name] || re.MatchString(p.name) {
			want[p.name] = true
			for _, name := range p.needs {
				want[name] = true
			}
		}
	}
	selected := slices.DeleteFunc(slices.Clone(packages), func(p pkg) bool { return !want[p.name] })
	if len(selected) == 0 {
		return nil, fmt.Errorf("no package matches %q", expr)
	}
	return selected, nil
}

// build copies a package's sources and runs its steps. A step that fails ends
// the package.
func (cfg *config) build(src string, p pkg) []result {
	work := filepath.Join(cfg.dir, p.name)
	check(os.RemoveAll(work))
	// With the times of the files, or make would regenerate configure.
	mustRun(cfg.dir, "cp", "-a", src, work)
	names := []string{"{cc}", cfg.cc, "{here}", work, "{workloads}", filepath.Join(cfg.root, workloads), "{j}", "-j" + strconv.Itoa(cfg.jobs)}
	for _, name := range p.needs {
		names = append(names, "{"+name+"}", filepath.Join(cfg.dir, name))
	}
	expand := strings.NewReplacer(names...).Replace
	var results []result
	broken := false
	ctx, cancel := context.WithTimeout(cmp.Or(cfg.ctx, context.Background()), cfg.timeout)
	defer cancel()
	for _, s := range p.steps {
		if broken {
			results = append(results, result{p.name, s.name, notRun})
			continue
		}
		log := filepath.Join(cfg.dir, "log", p.name+"-"+s.name+".log")
		env, argv := slices.Clone(cfg.env), []string(nil)
		for _, e := range s.env {
			env = append(env, expand(e))
		}
		for _, a := range s.argv {
			argv = append(argv, expand(a))
		}
		stdin := s.stdin
		if s.input != "" {
			stdin = cfg.workload(s.input)
		}
		class, output := execute(ctx, work, log, env, argv, stdin)
		if class == pass && (!strings.Contains(output, s.wants) || s.output != "" && output != cfg.workload(s.output)) {
			class = failed
		}
		results = append(results, result{p.name, s.name, class})
		for _, t := range testResults(output) {
			name, class := t[0], t[1]
			if _, ok := p.failsAt[name]; ok && class != pass {
				data, _ := os.ReadFile(filepath.Join(work, name+".log"))
				class += failedAt(string(data), p.failsAt[name])
			}
			results = append(results, result{p.name, s.name + ":" + name, class})
		}
		broken = class != pass
	}
	return results
}

// workload reads a file of third-party/programs/workloads.
func (cfg *config) workload(name string) string {
	data, err := os.ReadFile(filepath.Join(cfg.root, workloads, name))
	check(err)
	return string(data)
}

// execute runs a step in dir, in a process group of its own, and writes what it
// prints to log.
func execute(ctx context.Context, dir, log string, env, argv []string, stdin string) (string, string) {
	f, err := os.Create(log)
	check(err)
	defer f.Close()
	name := argv[0]
	if strings.Contains(name, "/") {
		name = filepath.Join(dir, name)
	}
	stepsRunning.Add(1)
	_, err = rundir.Run(func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, name, argv[1:]...)
		cmd.Dir = dir
		// The build must not depend on the caller's environment.
		cmd.Env = append([]string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + dir, "LANG=C", "LC_ALL=C", "TZ=UTC"}, env...)
		cmd.Stdin = strings.NewReader(stdin)
		cmd.Stdout, cmd.Stderr = f, f
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = time.Second
		return cmd
	})
	stepsRunning.Add(-1)
	if rundir.CannotStart(err) {
		fatalf("cannot start %s in %s: %v", name, dir, err)
	}
	class := pass
	switch {
	case ctx.Err() != nil:
		class = timedOut
	case err != nil:
		class = failed
		fmt.Fprintf(f, "buildsys: %v\n", err)
	}
	output, err := os.ReadFile(log)
	check(err)
	return class, string(output)
}

// curl's driver follows a test's number with its title.
var testLine = regexp.MustCompile(`(?m)^(PASS|FAIL|SKIP|XFAIL|XPASS|ERROR): (?:(\d+) - .*|(\S+))$`)

// categoryLine is how GNU make's own test driver reports a category of tests.
var categoryLine = regexp.MustCompile(`(?m)^([\w.+-]+/[\w.+-]+) \.{3,} (ok|FAILED|N/A)\b`)

var categoryClass = map[string]string{"ok": pass, "FAILED": failed, "N/A": "SKIP"}

// autotestLine is how an Autotest suite, such as GNU tar's, reports a test. The
// descriptions repeat, so a test is known by its number.
var autotestLine = regexp.MustCompile(`(?m)^ *(\d+): .* (ok|FAILED \([^)]*\)|skipped \([^)]*\)|expected failure \([^)]*\)|UNEXPECTED PASS)$`)

var autotestClass = map[string]string{"ok": pass, "FAILED": failed, "skipped": "SKIP", "expected": "XFAIL", "UNEXPECTED": "XPASS"}

// testResults are the tests that automake's test driver, GNU make's or an
// Autotest suite reports, by name.
func testResults(output string) [][2]string {
	var out [][2]string
	for _, m := range testLine.FindAllStringSubmatch(output, -1) {
		out = append(out, [2]string{m[2] + m[3], m[1]})
	}
	for _, m := range categoryLine.FindAllStringSubmatch(output, -1) {
		out = append(out, [2]string{m[1], categoryClass[m[2]]})
	}
	for _, m := range autotestLine.FindAllStringSubmatch(output, -1) {
		number, _ := strconv.Atoi(m[1])
		word, _, _ := strings.Cut(m[2], " ")
		out = append(out, [2]string{fmt.Sprintf("autotest-%03d", number), autotestClass[word]})
	}
	slices.SortStableFunc(out, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	// coreutils runs the tests of gnulib twice in one "make check".
	return slices.Compact(out)
}

var testNumber = regexp.MustCompile(`\bTest (\d+)\b`)

// failedAt is "@N" for the first or last "Test N" of a test's log.
func failedAt(log string, last bool) string {
	found := testNumber.FindAllStringSubmatch(log, -1)
	if len(found) == 0 {
		return ""
	}
	if last {
		return "@" + found[len(found)-1][1]
	}
	return "@" + found[0][1]
}

// readBaseline reads lines "package step CLASS # comment". Lines that start
// with # are about the file.
func readBaseline(path string) (classes, comments map[string]string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	classes, comments = map[string]string{}, map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		line, comment, _ := strings.Cut(s.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 {
			return nil, nil, fmt.Errorf("%s: not \"package step CLASS\": %q", path, s.Text())
		}
		key := fields[0] + " " + fields[1]
		classes[key] = fields[2]
		if comment != "" {
			comments[key] = strings.TrimSpace(comment)
		}
	}
	return classes, comments, s.Err()
}

// format writes results as a baseline, keeping the comments of the old one.
func format(results []result, comments map[string]string) string {
	var b strings.Builder
	b.WriteString("# The baseline of cmd/buildsys: package, step, class, and the cause of what\n# does not pass.\n")
	for _, r := range results {
		fmt.Fprintf(&b, "%s %s", r.key(), r.class)
		if c := comments[r.key()]; c != "" && r.class != pass {
			fmt.Fprintf(&b, "  # %s", c)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// compare prints how results differ from the baseline and returns how many
// lines got worse: any change but to PASS, anything new that does not pass,
// and anything that is gone of a package that ran. ran is the packages of a
// run with -run, and nil for a run of them all, which also misses the lines
// of a package that the list has no more.
func compare(w interface{ Write([]byte) (int, error) }, tracked map[string]string, results []result, ran map[string]bool) int {
	worse := 0
	seen := map[string]bool{}
	for _, r := range results {
		seen[r.key()] = true
		old, known := tracked[r.key()]
		switch {
		case known && old == r.class, !known && r.class == pass:
		case r.class == pass:
			fmt.Fprintf(w, "better: %s: %s -> %s\n", r.key(), old, r.class)
		default:
			worse++
			if !known {
				old = "new"
			}
			fmt.Fprintf(w, "worse: %s: %s -> %s\n", r.key(), old, r.class)
		}
	}
	var gone []string
	for key := range tracked {
		if name, _, _ := strings.Cut(key, " "); (ran == nil || ran[name]) && !seen[key] {
			gone = append(gone, key)
		}
	}
	slices.Sort(gone)
	for _, key := range gone {
		worse++
		fmt.Fprintf(w, "worse: %s: not run\n", key)
	}
	fmt.Fprintf(w, "against %s: %d worse\n", baseline, worse)
	return worse
}

func mustRun(dir, name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

func check(err error) {
	if err != nil {
		fatalf("%v", err)
	}
}

// abort kills the steps that run, of which there are stepsRunning.
var (
	abort        = func() {}
	stepsRunning atomic.Int32
)

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "buildsys: "+format+"\n", args...)
	// Those of the other shards would go on without this process.
	abort()
	for i := 0; i < 50 && stepsRunning.Load() > 0; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	os.Exit(2)
}
