// gastonlibc compiles picolibc and gaston libc sources into libgastonc.a.
//
// Usage:
//
//	go tool gastonlibc -go <path> -o build/libgastonc.a
//	go tool gastonlibc -go <path> -test   # just compile, don't archive
//
// The tool runs from the cmd/gaston directory (same as the tests).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// sourceGroup describes a directory of C sources to compile.
type sourceGroup struct {
	name     string
	dir      string
	includes []string
	defines  []string
	skip     map[string]bool
	// skipPrefix skips any .c file whose name starts with this prefix.
	skipPrefix string
	// perFile maps filename to extra defines.
	perFile map[string][]string
}

func main() {
	goPath := flag.String("go", "go", "path to Go binary")
	outPath := flag.String("o", "build/libgastonc.a", "output archive path")
	testOnly := flag.Bool("test", false, "compile only, don't archive (test mode)")
	flag.Parse()

	// Sources are relative to the project root.
	gastonDir := "."

	groups := buildGroups()

	var objPaths []string
	passed, failed := 0, 0

	// Gaston libc C sources (libc/).
	cmDir := filepath.Join(gastonDir, "libc")
	entries, err := os.ReadDir(cmDir)
	if err != nil {
		fatalf("read %s: %v", cmDir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		src := filepath.Join(cmDir, e.Name())
		obj := filepath.Join(os.TempDir(), fmt.Sprintf("gastonlibc-%s.o", strings.TrimSuffix(e.Name(), ".c")))
		if err := compile(*goPath, gastonDir, src, obj, nil, nil); err != nil {
			fmt.Fprintf(os.Stderr, "FAIL %s: %v\n", e.Name(), err)
			failed++
			continue
		}
		objPaths = append(objPaths, obj)
		passed++
	}

	// Picolibc source groups.
	for _, g := range groups {
		dir := filepath.Join(gastonDir, g.dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			fatalf("read %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
				continue
			}
			if g.skip[e.Name()] {
				continue
			}
			if g.skipPrefix != "" && strings.HasPrefix(e.Name(), g.skipPrefix) {
				continue
			}
			src := filepath.Join(dir, e.Name())
			obj := filepath.Join(os.TempDir(), fmt.Sprintf("gastonlibc-%s-%s.o", g.name, strings.TrimSuffix(e.Name(), ".c")))

			defines := append([]string{}, g.defines...)
			if extra, ok := g.perFile[e.Name()]; ok {
				defines = append(defines, extra...)
			}

			// Resolve include paths relative to gastonDir.
			includes := make([]string, len(g.includes))
			for i, inc := range g.includes {
				includes[i] = filepath.Join(gastonDir, inc)
			}

			if err := compile(*goPath, gastonDir, src, obj, includes, defines); err != nil {
				fmt.Fprintf(os.Stderr, "FAIL [%s] %s: %v\n", g.name, e.Name(), err)
				failed++
				continue
			}
			objPaths = append(objPaths, obj)
			passed++
		}
	}

	fmt.Fprintf(os.Stderr, "%d compiled, %d failed\n", passed, failed)

	if failed > 0 {
		os.Exit(1)
	}

	if *testOnly {
		// Clean up objects.
		for _, p := range objPaths {
			os.Remove(p)
		}
		return
	}

	// Archive.
	if err := archive(*goPath, *outPath, objPaths); err != nil {
		fatalf("archive: %v", err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d objects)\n", *outPath, len(objPaths))

	// Clean up objects.
	for _, p := range objPaths {
		os.Remove(p)
	}
}

func compile(goPath, gastonDir, src, obj string, includes []string, defines []string) error {
	args := []string{"tool", "gaston", "-c", "-o", obj}
	for _, inc := range includes {
		args = append(args, "-I", inc)
	}
	for _, d := range defines {
		args = append(args, "-D", d)
	}
	args = append(args, src)

	cmd := exec.Command(goPath, args...)
	cmd.Dir = "." // repo root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func archive(goPath, outPath string, objPaths []string) error {
	args := []string{"tool", "gaston", "-ar", "-o", outPath}
	args = append(args, objPaths...)
	cmd := exec.Command(goPath, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "gastonlibc: "+format+"\n", args...)
	os.Exit(1)
}

func buildGroups() []sourceGroup {
	return []sourceGroup{
		{
			name: "tinystdio",
			dir:  "picolibc/libc/tinystdio",
			includes: []string{
				"picolibc/libc/tinystdio",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"FORMAT_DEFAULT_DOUBLE=1"},
			skip: map[string]bool{
				"conv_flt.c":     true, // template file #include'd by vfscanf.c
				"ultoa_invert.c": true, // #include'd by vfprintf.c and others
				// stdlib's versions round correctly.
				"strtod.c":   true,
				"strtof.c":   true,
				"strtod_l.c": true,
				"strtold.c":  true, // libc/strtold.c
				// libc/printf.c and libc/sscanf.c define these.
				"printf.c":   true,
				"fprintf.c":  true,
				"sprintf.c":  true,
				"snprintf.c": true,
				"sscanf.c":   true,
				// dtoa_engine.c and its siblings define the same functions.
				"dtoa_ryu.c": true,
				"ftoa_ryu.c": true,
				"atod_ryu.c": true,
				"atof_ryu.c": true,
			},
			perFile: map[string][]string{
				"fdopen.c":   {"POSIX_IO"},
				"fmemopen.c": {"POSIX_IO"},
				"fopen.c":    {"POSIX_IO"},
				"freopen.c":  {"POSIX_IO"},
				"posixiob.c": {"POSIX_IO"},
				// tinystdio's stdio.h has no L_tmpnam; 8 holds "TXXXXXX".
				"tmpnam.c":   {"L_tmpnam=8"},
				"vfprintf.c": {"_WANT_IO_C99_FORMATS=1"},
				"vfscanf.c":  {"_WANT_IO_C99_FORMATS=1"},
				"vfscanff.c": {"_WANT_IO_C99_FORMATS=1"},
			},
		},
		{
			name: "string",
			dir:  "picolibc/libc/string",
			includes: []string{
				"picolibc/libc/string",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"},
			skip: map[string]bool{
				"strdup_r.c":       true, // calls _malloc_r
				"strndup_r.c":      true, // calls _malloc_r
				"strerror_r.c":     true, // calls _strerror_r
				"xpg_strerror_r.c": true, // calls _strerror_r
			},
		},
		{
			name: "ctype",
			dir:  "picolibc/libc/ctype",
			includes: []string{
				"picolibc/libc/ctype",
				"libm/include",
				"picolibc/libc/include",
				"picolibc/libc/locale",
			},
			defines: []string{"__PICOLIBC__=1", "_LIBC=1"},
		},
		{
			name: "search",
			dir:  "picolibc/libc/search",
			includes: []string{
				"picolibc/libc/search",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__PICOLIBC__=1", "_LIBC=1", "_SEARCH_PRIVATE=1"},
			skip: map[string]bool{
				"ndbm.c": true, // BSD db internals
			},
		},
		{
			name: "misc",
			dir:  "picolibc/libc/misc",
			includes: []string{
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__PICOLIBC__=1", "_LIBC=1"},
		},
		{
			name: "argz",
			dir:  "picolibc/libc/argz",
			includes: []string{
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__PICOLIBC__=1", "_LIBC=1"},
		},
		{
			name: "stdlib",
			dir:  "picolibc/libc/stdlib",
			includes: []string{
				"picolibc/libc/stdlib",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{
				"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1",
				"_LIBC=1", "__SINGLE_THREAD=1", "TINY_STDIO=1",
			},
			skip: map[string]bool{
				"calloc.c": true, // newlib reentrant wrapper; malloc-calloc.c provides calloc via mallocr.c
				"mtrim.c":  true, // newlib reentrant wrapper; malloc_trim provided by mallocr.c
				// libc/exit.c defines exit. atexit, on_exit and __cxa_atexit
				// come from the files of those names, not the pico- ones.
				"exit.c":            true,
				"pico-exit.c":       true,
				"pico-atexit.c":     true,
				"pico-onexit.c":     true,
				"pico-cxa-atexit.c": true,
				// libc/setenv.c and putenv.c define these: picolibc's
				// reallocate an array they did not allocate, fault on a null
				// environ and copy what putenv is given.
				"setenv.c": true,
				"putenv.c": true,
				// tinystdio's ecvt, fcvt and gcvt are the ones in use.
				"efgcvt.c": true,
			},
			skipPrefix: "nano-malloc", // exclude nano-malloc; we use dlmalloc (malloc-*.c / mallocr.c)
		},
		{
			name: "locale",
			dir:  "picolibc/libc/locale",
			includes: []string{
				"picolibc/libc/locale",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"},
		},
		{
			name: "posix",
			dir:  "picolibc/libc/posix",
			includes: []string{
				"picolibc/libc/posix",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"},
			skip: map[string]bool{
				"engine.c":  true, // template file
			},
		},
		{
			name: "signal",
			dir:  "picolibc/libc/signal",
			includes: []string{
				"picolibc/libc/signal",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"},
		},
		{
			name: "time",
			dir:  "picolibc/libc/time",
			includes: []string{
				"picolibc/libc/time",
				"libm/include",
				"picolibc/libc/include",
			},
			defines: []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"},
		},
		{
			name: "libm-math",
			dir:  "libm/math",
			includes: []string{
				"libm/common",
				"libm/include",
			},
			skip: map[string]bool{
				// Each only #includes the file of libm/common that is compiled.
				"s_exp.c": true, "s_exp2.c": true, "s_log.c": true, "s_pow.c": true,
				"sf_cos.c": true, "sf_exp.c": true, "sf_exp2.c": true, "sf_log.c": true,
				"sf_log2.c": true, "sf_pow.c": true, "sf_sin.c": true, "sf_sincos.c": true,
				// s_lgamma.c and sf_lgamma.c define gamma and gammaf too.
				"s_gamma.c": true, "sf_gamma.c": true,
			},
		},
		{
			name: "libm-common",
			dir:  "libm/common",
			includes: []string{
				"libm/common",
				"libm/include",
			},
			skip: map[string]bool{
				"s_log2.c": true, // only #includes log2.c
				"sf_fma.c": true, // libc/fma.c defines fmaf
				// long double is double here, so the double functions' files
				// define these names too.
				"copysignl.c": true,
				"exp10l.c":    true,
				"scalbnl.c":   true,
			},
		},
		{
			// <complex.h>: the functions, with their float and long double forms.
			name: "libm-complex",
			dir:  "libm/complex",
			includes: []string{
				"libm/complex",
				"libm/common",
				"libm/include",
				"picolibc/libc/include",
			},
			// Upstream's <sys/cdefs.h> defines it; the curated one does not.
			defines: []string{"__RCSID(s)=struct __hack"},
		},
		{
			// The long double error helpers that math_config.h refers to.
			name: "libm-ld",
			dir:  "libm/ld",
			includes: []string{
				"libm/ld",
				"libm/common",
				"libm/include",
			},
			// Upstream's math_config.h defines these; the patched one does not.
			defines: []string{"ALWAYS_INLINE=inline", "NOINLINE="},
		},
	}
}
