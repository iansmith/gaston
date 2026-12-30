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

import "slices"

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
	hostTools = []string{"make", "sh", "cp", "cc", "otool", "nm", "perl", "m4"}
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

// withEnv gives the step of that name another environment.
func withEnv(p pkg, name string, env ...string) pkg {
	p.steps = slices.Clone(p.steps)
	for i, s := range p.steps {
		if s.name == name {
			p.steps[i].env = env
		}
	}
	return p
}

// macInstalled is a package of the list for Linux that is installed in its
// own directory, as library (guile.go) has them, with the look at its
// shared library before the tests.
func macInstalled(name, file, symbol string) pkg {
	p := installed(autoconf(name, ported(name).dir))
	p.steps = slices.Insert(p.steps, 3, macLibrary("installed/lib/"+file, symbol))
	return p
}

// macLibffi is libffi, whose tests a script of workloads/ runs as for Linux.
// Its configure builds in a directory that has the version of the system in
// its name.
func macLibffi() pkg {
	p := macInstalled("libffi", "libffi.8.dylib", "ffi_call")
	p.config.dir = "aarch64-apple-darwin*"
	linux := ported("libffi")
	at := slices.IndexFunc(linux.steps, func(s step) bool { return s.name == "check" })
	p.steps[len(p.steps)-1] = linux.steps[at]
	return p
}

// macPython is CPython with the zlib of the SDK. Its programs are those of
// macOS as they are, so CC is the compiler alone; the same for OpenSSL and
// Perl below.
func macPython() pkg {
	p := withEnv(ported("python"), "configure", configureCC...)
	p.needs = nil
	return p
}

// macCurl is a curl of the list for Linux without the tests that curl marks
// as dependent on time: with three builds at once on the three processors of
// a Mac of the workflow, the one there is (2600) fails now and then,
// whatever the compiler.
func macCurl(name string) pkg {
	p := ported(name)
	p.steps = slices.Clone(p.steps)
	for i, s := range p.steps {
		if s.name == "check" {
			last := len(s.argv) - 1
			p.steps[i].argv = append(slices.Clone(s.argv[:last]), s.argv[last]+" !timing-dependent")
		}
	}
	return p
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
	sqliteShared := withoutStep(withoutStep(ported("sqlite-shared"), "library"), "extension")
	sqliteShared.steps[0].env = configureCC
	sqliteShared = withStep(withStep(sqliteShared, macLibrary(".libs/libsqlite3.0.dylib", "sqlite3_open")),
		step{name: "extension", argv: []string{"sh", "-s", "--", "{cc}", "-bundle -undefined dynamic_lookup", "answer.dylib"},
			input: "buildsys-sqlite-extension.sh", wants: "42|loaded\n"})
	return []pkg{
		ported("zlib"),
		withStep(ported("zlib-shared"), macLibrary("libz.1.3.1.dylib", "deflate")),
		libpng,
		withStep(libpngShared, macLibrary(".libs/libpng16.16.dylib", "png_create_read_struct")),
		ported("pcre2"),
		// For Linux the step that looks at the library comes before the
		// tests, which fail there.
		withStep(withoutStep(ported("pcre2-shared"), "library"), macLibrary(".libs/libpcre2-8.0.dylib", "pcre2_compile_8")),
		ported("xz"),
		withStep(withoutStep(ported("xz-shared"), "library"), macLibrary("src/liblzma/.libs/liblzma.5.dylib", "lzma_easy_encoder")),
		ported("sqlite"),
		sqliteShared,
		macCurl("curl"),
		withStep(withoutStep(macCurl("curl-shared"), "library"), macLibrary("lib/.libs/libcurl.4.dylib", "curl_easy_init")),
		// With the assembly that each has for arm64 on macOS.
		macInstalled("gmp", "libgmp.10.dylib", "__gmpn_mul_1"),
		macLibffi(),
		withEnv(ported("openssl"), "configure", configureCC...),
		macPython(),
		withEnv(ported("perl"), "configure", configureCC...),
	}
}
