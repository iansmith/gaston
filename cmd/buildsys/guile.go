package main

import "slices"

// Guile and what it is made of. Each package is configured for a prefix in its
// own directory and installed there, and the next one finds it through its .pc
// file, or where it has none through the option of its configure. The host's
// pkg-config, if it has one, would find the host's libraries.

// installed adds the prefix to the configure step of p and "make install" to
// the make step.
func installed(p pkg) pkg {
	for i, s := range p.steps {
		if s.name == "configure" {
			p.steps[i].argv = append(s.argv, "--prefix={here}/installed")
		}
		if s.name == "make" {
			p.steps = append(p.steps[:i+1:i+1], append([]step{{name: "install", argv: []string{"make", "install"}}}, p.steps[i+1:]...)...)
			break
		}
	}
	return p
}

// library is a package whose configure and "make check" need nothing special.
// The look at the shared library file, which exports symbol, comes before the
// tests, some of which fail whatever the compiler.
func library(name, dir, file, symbol string) pkg {
	return lookedAt(name, dir, step{name: "library", argv: sharedLibrary("installed/lib/"+file, symbol), wants: "shared library\n"})
}

// lookedAt is a package installed in its own directory, with the look at
// what is installed before the tests.
func lookedAt(name, dir string, look step) pkg {
	p := installed(autoconf(name, dir))
	p.steps = slices.Insert(p.steps, 3, look)
	return p
}

// autoconf is a package that is built as its INSTALL says.
func autoconf(name, dir string, options ...string) pkg {
	return pkg{name: name, dir: dir, steps: []step{
		{name: "configure", env: configureCC, argv: append([]string{"./configure"}, options...)},
		{name: "make", argv: []string{"make", "{j}"}},
		{name: "check", argv: []string{"make", "-k", "{j}", "check"}},
	}}
}

// withKernel gives a package that library made the kernel's headers.
func withKernel(p pkg) pkg {
	p.steps[0].env = append([]string{"CPPFLAGS=-I{here}/kernel"}, p.steps[0].env...)
	p.steps = append([]step{{name: "headers", argv: []string{"sh", "-s"}, input: "buildsys-kernel-headers.sh"}}, p.steps...)
	return p
}

// m4Package builds GNU m4, which GMP makes its assembly with, and runs "make
// check".
func m4Package() pkg { return withKernel(gnu("m4", "m4-1.4.21")) }

// pkgconfPackage builds pkgconf, the pkg-config of the packages below.
func pkgconfPackage() pkg {
	p := library("pkgconf", "pkgconf-3.0.11", "libpkgconf.so.8", "pkgconf_client_new")
	// Its makefile names the program that it tests by the shell's $PWD.
	p.steps[4].env = []string{"PWD={here}"}
	return p
}

// gmpPackage builds GMP with the assembly it has for this machine.
func gmpPackage() pkg {
	p := library("gmp", "gmp-6.3.0", "libgmp.so.10", "__gmpn_mul_1")
	p.needs = []string{"m4"}
	p.steps[0].env = []string{"CC={cc}", "M4={m4}/src/m4"}
	return p
}

func libunistringPackage() pkg {
	return library("libunistring", "libunistring-1.5", "libunistring.so.5", "u8_normalize")
}

// libffiPackage builds libffi. Its tests are DejaGnu's, which the host need
// not have: a script of workloads/ does what they say.
func libffiPackage() pkg {
	p := library("libffi", "libffi-3.8.3", "libffi.so.8", "ffi_call")
	p.config.dir = "aarch64-unknown-linux-musl" // its configure makes this and builds there
	p.steps[4] = step{name: "check", argv: []string{"perl", "-", "{j}", "{cc}"}, input: "buildsys-libffi-test.pl", wants: " tests\n"}
	return withKernel(p)
}

// gcPackage builds the Boehm-Demers-Weiser collector, with threads.
func gcPackage() pkg { return withKernel(library("gc", "gc-8.2.12", "libgc.so.1", "GC_malloc")) }

// guilePackage builds Guile, whose compiler, written in Scheme, then compiles
// itself and the rest from the object files that come with the release.
func guilePackage() pkg {
	p := installed(autoconf("guile", "guile-3.0.12", "--with-libgmp-prefix={gmp}/installed", "--with-libunistring-prefix={libunistring}/installed"))
	p.needs = []string{"pkgconf", "gmp", "libunistring", "libffi", "gc"}
	p.steps[0].env = []string{"CC={cc}", "PKG_CONFIG={pkgconf}/installed/bin/pkgconf",
		"PKG_CONFIG_LIBDIR={libffi}/installed/lib/pkgconfig:{gc}/installed/lib/pkgconfig",
		// For the programs that configure runs, as anyone needs it whose
		// libraries are not where the loader looks.
		"LDFLAGS=-Wl,-rpath,{gmp}/installed/lib -Wl,-rpath,{libunistring}/installed/lib -Wl,-rpath,{libffi}/installed/lib -Wl,-rpath,{gc}/installed/lib"}
	p.steps[1] = step{name: "make", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-guile-make.sh"}
	p.steps[3] = step{name: "test", argv: []string{"sh", "-s", "--", "{j}"}, input: "buildsys-guile-test.sh", wants: " files\n"}
	p.steps = append(p.steps, step{name: "compile", argv: []string{"sh", "-s", "--", "{j}", "{workloads}"},
		input: "buildsys-guile-compile.sh", wants: " files as the reference's\n"})
	p = withKernel(p)
	// In musl off64_t is a macro, there with _LARGEFILE64_SOURCE alone, which
	// some files of Guile define and its configure does not: it would find no
	// such type and make one of the macro's name, off_t.
	// And libguile/jit.c includes the prctl.h of the kernel and that of musl,
	// which define the same: this is the guard of the former.
	// Its code generator calls glibc's own name of getauxval.
	p.steps[1].env[0] += " -D_LARGEFILE64_SOURCE= -D_LINUX_PRCTL_H -D__getauxval=getauxval"
	return p
}

// makePackage builds GNU make, which can load libraries and has Guile built in,
// and runs "make check". Its configure looks for Guile with pkg-config alone.
func makePackage() pkg {
	p := gnu("make", "make-4.4.1")
	p.needs = []string{"pkgconf", "gmp", "gc", "guile"}
	p.steps[0].env = []string{"CC={cc}", "PKG_CONFIG={pkgconf}/installed/bin/pkgconf",
		"PKG_CONFIG_LIBDIR={guile}/installed/lib/pkgconfig:{gc}/installed/lib/pkgconfig",
		// <libguile.h> includes <gmp.h>, which guile-3.0.pc does not say.
		"CPPFLAGS=-I{gmp}/installed/include",
		"LDFLAGS=-Wl,-rpath,{guile}/installed/lib -Wl,-rpath,{gc}/installed/lib"}
	return p
}
