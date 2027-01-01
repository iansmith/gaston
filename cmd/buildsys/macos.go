package main

// macos.go: the packages for macOS (GAST-157, GAST-159), run on a Mac with
// -macos.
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
// The reference is not held to the baseline, which is gaston's: where it
// fails a test that gaston passes, that is no news about gaston.
//
// The packages are those of the list for Linux that are ported, with the
// options that their rules for "darwin" need. A library is built with its
// static library alone and with its shared library, as there. What the list
// for Linux builds for a package to use is the Mac's own here: the zlib of
// the SDK, the m4 of the system.

import (
	"slices"
	"strings"
)

const macTarget = "--target=arm64-apple-macos"

// forMacOS makes the run one for macOS.
func forMacOS() {
	if target == macTarget {
		return
	}
	packages = macPackageList()
	baseline = "third-party/programs/buildsys-macos.txt"
	configBaseline = "third-party/programs/buildsys-config-macos.txt"
	configRefs = "build/buildsys-macos/config"
	hostTools = []string{"make", "sh", "cp", "cc", "otool", "nm", "perl", "m4", "patch"}
	target, work = macTarget, "buildsys-macos"
	referenceHeld = false
}

// macLibrary says "shared library" if the build made file a library of
// macOS that exports symbol and names the library of the system.
func macLibrary(file, symbol string) step {
	return step{name: "library", argv: []string{"sh", "-c", `h=$(otool -hv "$1") && l=$(otool -L "$1") && s=$(nm -gU "$1") || exit 1
case $h in *DYLIB*) ;; *) echo "$h"; exit 1;; esac
case $l in */usr/lib/libSystem.B.dylib*) ;; *) echo "$l"; exit 1;; esac
echo "$s" | grep -q " T _$2\$" && echo "shared library"`, "sh", file, symbol}, wants: "shared library\n"}
}

// ported is a package of the list for Linux that is built the same for
// macOS.
func ported(name string) pkg {
	i := slices.IndexFunc(packages, func(p pkg) bool { return p.name == name })
	if i < 0 {
		panic("no package " + name)
	}
	return packages[i]
}

// withoutStep leaves out a step.
func withoutStep(p pkg, name string) pkg {
	p.steps = slices.DeleteFunc(slices.Clone(p.steps), func(s step) bool { return s.name == name })
	return p
}

// changed is p with one step changed.
func changed(p pkg, name string, change func(*step)) pkg {
	p.steps = slices.Clone(p.steps)
	change(&p.steps[stepNamed(p, name)])
	return p
}

func stepNamed(p pkg, name string) int {
	i := slices.IndexFunc(p.steps, func(s step) bool { return s.name == name })
	if i < 0 {
		panic(p.name + " has no step " + name)
	}
	return i
}

// plainCC is p with the compiler alone as its CC. For Linux the programs of
// some packages are built as PIEs, or with a zlib that the list builds;
// those of macOS are as the system has them.
func plainCC(p pkg) pkg {
	return changed(p, "configure", func(s *step) { s.env = configureCC })
}

// macShared is a package of the list for Linux that builds a shared
// library, with the look at the library of macOS as its last step. For
// Linux the look of some comes before the tests, which fail there.
func macShared(p pkg, file, symbol string) pkg {
	return withStep(withoutStep(p, "library"), macLibrary(file, symbol))
}

// macInstalled is a package of the list for Linux that is installed in its
// own directory, as library (guile.go) has them.
func macInstalled(name, file, symbol string) pkg {
	return lookedAt(name, ported(name).dir, macLibrary("installed/lib/"+file, symbol))
}

// macLibffi is libffi, whose tests a script of workloads/ runs as for Linux.
// Its configure builds in a directory that has the version of the system in
// its name. As released, libffi lays a small structure out on the stack as
// GCC's port to Darwin does when the compiler says that it is GCC, as gaston
// does; with buildsys-libffi-darwin.patch its configure asks the compiler
// what it does (#180). The patch is the first step, before configure.
func macLibffi() pkg {
	p := macInstalled("libffi", "libffi.8.dylib", "ffi_call")
	p.config.dir = "aarch64-apple-darwin*"
	linux := ported("libffi")
	p = changed(p, "check", func(s *step) { *s = linux.steps[stepNamed(linux, "check")] })
	p.steps = slices.Insert(p.steps, 0, step{name: "patch", argv: []string{"patch", "-p1"}, input: "buildsys-libffi-darwin.patch"})
	return p
}

// macPython is CPython with the zlib of the SDK.
func macPython() pkg {
	p := plainCC(ported("python"))
	p.needs = nil
	return p
}

// macCurl is a curl of the list for Linux without the tests that curl marks
// as dependent on time: with three builds at once on the three processors of
// a Mac of the workflow, the one there is (2600) fails now and then,
// whatever the compiler.
func macCurl(name string) pkg {
	return changed(ported(name), "check", func(s *step) {
		s.argv = slices.Clone(s.argv)
		flags := slices.IndexFunc(s.argv, func(a string) bool { return strings.HasPrefix(a, "TFLAGS=") })
		s.argv[flags] += " !timing-dependent"
	})
}

// macPackageList is the packages for macOS, made of the list for Linux.
func macPackageList() []pkg {
	// libpng with the zlib of the system, which the SDK has the header and
	// the library of.
	libpng := pkg{name: "libpng", dir: ported("libpng").dir, steps: []step{
		{name: "configure", env: configureCC, argv: []string{"./configure", "--disable-shared"}},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "{j}", "check"}},
	}}
	libpngShared := byDefault(libpng)
	libpngShared.name = "libpng-shared"
	// The program of the shared build is one of macOS as it is: no -pie.
	// The extension that it loads while it runs is a plug-in.
	sqliteShared := plainCC(withoutStep(macShared(ported("sqlite-shared"), ".libs/libsqlite3.0.dylib", "sqlite3_open"), "extension"))
	sqliteShared = withStep(sqliteShared,
		step{name: "extension", argv: []string{"sh", "-s", "--", "{cc}", "-bundle -undefined dynamic_lookup", "answer.dylib"},
			input: "buildsys-sqlite-extension.sh", wants: "42|loaded\n"})
	return []pkg{
		ported("zlib"),
		macShared(ported("zlib-shared"), "libz.1.3.1.dylib", "deflate"),
		libpng,
		macShared(libpngShared, ".libs/libpng16.16.dylib", "png_create_read_struct"),
		ported("pcre2"),
		macShared(ported("pcre2-shared"), ".libs/libpcre2-8.0.dylib", "pcre2_compile_8"),
		ported("xz"),
		macShared(ported("xz-shared"), "src/liblzma/.libs/liblzma.5.dylib", "lzma_easy_encoder"),
		ported("sqlite"),
		sqliteShared,
		macCurl("curl"),
		macShared(macCurl("curl-shared"), "lib/.libs/libcurl.4.dylib", "curl_easy_init"),
		// With the assembly that each has for arm64 on macOS.
		macInstalled("gmp", "libgmp.10.dylib", "__gmpn_mul_1"),
		macLibffi(),
		plainCC(ported("openssl")),
		macPython(),
		plainCC(ported("perl")),
	}
}
