package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

// TestCompilerHeadersForMusl: a program for musl is compiled with -nostdinc
// and the directories of muslsrc.UserIncludeDirs. The headers that belong to
// the compiler are among them, after musl's own, and are the built-in ones.
func TestCompilerHeadersForMusl(t *testing.T) {
	if _, err := os.Stat("musl/include"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	dir := muslsrc.CompilerIncludeDir("third-party/musl/overlay")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		text, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if allBuiltinHeaders()[e.Name()] != string(text) {
			t.Errorf("%s is not the built-in header of that name", e.Name())
		}
		// musl's own header of a name would be found first.
		if _, err := os.Stat(filepath.Join("musl/include", e.Name())); err == nil {
			t.Errorf("%s: musl has this header", e.Name())
		}
	}
	if len(entries) == 0 {
		t.Fatal("no compiler headers")
	}

	user := muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay")
	src := "#include <stdatomic.h>\n#include <stdint.h>\n#include <stddef.h>\n" +
		"#if __has_include(<stdatomic.h>)\natomic_int has; atomic_flag flag = ATOMIC_FLAG_INIT;\n#endif\n"
	out, err := newPreprocessorStdInc(user, nil, true).Preprocess(src, "a.c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "has;") || !strings.Contains(out, "memory_order_seq_cst") {
		t.Errorf("<stdatomic.h> was not read:\n%s", out)
	}
	// The musl build itself sees none of the compiler's headers.
	if _, err := newPreprocessorStdInc(muslsrc.IncludeDirs("musl", "third-party/musl/overlay"), nil, true).Preprocess(src, "a.c"); err == nil {
		t.Error("the musl build finds <stdatomic.h>")
	}
}

// TestUnsupportedCompilerHeaders: a header that gcc supplies and gaston
// cannot honour is an error that says so, not only "file not found", unless
// the include path has a file of that name; __has_include does not find it.
// With GASTON_CHECK_GCC set, every header of gcc's own directory is accounted
// for: musl has it, gaston supplies it, or it is one of the unsupported ones.
func TestUnsupportedCompilerHeaders(t *testing.T) {
	_, lines := ppFiles(t, map[string]string{"a.c": "#include <arm_sve.h>\n#include <omp.h>\n#include \"unwind.h\"\n#include <nosuch.h>\n"})
	for _, want := range []string{
		"#include <arm_sve.h>: gaston does not have this compiler header: SVE intrinsics are not supported",
		"#include <omp.h>: gaston does not have this compiler header: OpenMP is not supported",
		"#include \"unwind.h\": file not found",
		"#include \"nosuch.h\": file not found",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("no error %q in:\n%s", want, lines)
		}
	}
	out, err := newPreprocessor(nil, nil).Preprocess("#if __has_include(<arm_sve.h>) || __has_include(<unwind.h>)\nint found;\n#else\nint absent;\n#endif\n", "a.c")
	if err != nil || !strings.Contains(out, "int absent;") {
		t.Errorf("__has_include: %v\n%s", err, out)
	}
	// A file of the name on the include path is the program's own.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "omp.h"), []byte("int own_omp;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = newPreprocessor([]string{dir}, nil).Preprocess("#include <omp.h>\n", "a.c")
	if err != nil || !strings.Contains(out, "own_omp") {
		t.Errorf("own omp.h: %v\n%s", err, out)
	}

	if os.Getenv("GASTON_CHECK_GCC") == "" {
		return
	}
	if _, err := os.Stat("musl/include"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	gccDir, err := exec.Command("gcc", "-print-file-name=include").Output()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(strings.TrimSpace(string(gccDir)))
	if err != nil {
		t.Fatal(err)
	}
	// Headers that only other headers of gcc include, and a directory of
	// interfaces to the sanitizer runtime.
	internal := map[string]bool{"stdint-gcc.h": true, "syslimits.h": true, "sanitizer": true}
	compiler := muslsrc.CompilerIncludeDir("third-party/musl/overlay")
	for _, e := range entries {
		name := e.Name()
		_, inMusl := os.Stat(filepath.Join("musl/include", name))
		_, supplied := os.Stat(filepath.Join(compiler, name))
		_, unsupported := allUnsupportedHeaders()[name]
		if n := b2n(inMusl == nil) + b2n(supplied == nil) + b2n(unsupported) + b2n(internal[name]); n != 1 {
			t.Errorf("%s of gcc: in musl %v, supplied %v, unsupported %v, internal %v", name, inMusl == nil, supplied == nil, unsupported, internal[name])
		}
	}
}

func b2n(b bool) int {
	if b {
		return 1
	}
	return 0
}

// allBuiltinHeaders and allUnsupportedHeaders have those of the target too.
func allBuiltinHeaders() map[string]string {
	all, _ := tgt.front.headers()
	all = maps.Clone(all)
	maps.Copy(all, builtinHeaders)
	return all
}

func allUnsupportedHeaders() map[string]string {
	_, all := tgt.front.headers()
	all = maps.Clone(all)
	maps.Copy(all, unsupportedHeaders)
	return all
}
