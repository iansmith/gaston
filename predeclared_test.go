package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestUndeclaredNames: a type or function that no header declared is unknown,
// except the few names that GCC predefines too. GASTON_CHECK_GCC=1 checks that
// gcc agrees.
func TestUndeclaredNames(t *testing.T) {
	noStdInc = true
	defer func() { noStdInc = false }()
	check := func(src string, known bool) {
		t.Helper()
		if msg := compileError(t, src); (msg == "") != known {
			t.Errorf("%s\n\tgot %q", src, msg)
		}
		if os.Getenv("GASTON_CHECK_GCC") != "" {
			checkGCCAccepts(t, src, src, known)
		}
	}
	for _, name := range strings.Fields(`_Bool __int128_t __uint128_t __builtin_va_list`) {
		check(name+" x;", true)
	}
	for _, name := range strings.Fields(`bool wchar_t wint_t size_t ssize_t ptrdiff_t intptr_t uintptr_t
		off_t off64_t uint8_t uint16_t uint32_t uint64_t int8_t int16_t int32_t int64_t intmax_t uintmax_t
		__uint8_t __uint16_t __uint32_t __uint64_t __int8_t __int16_t __int32_t __int64_t
		__ssize_t __blkcnt_t __clockid_t __timer_t __pid_t __uid_t __gid_t __dev_t __ino_t __mode_t
		__nlink_t __off_t __off64_t __blksize_t __time_t __suseconds_t __useconds_t __socklen_t
		__float64 __float32 ultoa_unsigned_t __FILE va_list __gnuc_va_list locale_t uint`) {
		check(name+" x;", false)
		check("char "+name+"; int f(void) { return sizeof "+name+"; }", true) // free for the program
	}
	for _, call := range []string{"input()", "output(1)", "print_char(1)", "print_string(\"\")", "print_double(1)",
		"malloc(1)", "free(0)", "realloc(0, 1)", "calloc(1, 1)", "fflush(0)", "alloca(1)"} {
		// The call declares the function, as in gcc 13, which warns too; both
		// reject it with -pedantic-errors (TestImplicitFunctions).
		src := "void f(void) { " + call + "; }"
		diags, err := quietly(t, func() error { return compileSource(t, src) })
		if err != nil || !strings.Contains(diags, "warning: implicit declaration") {
			t.Errorf("%s: got %q, %v", call, diags, err)
		}
		pedanticErrors = true
		if msg := compileError(t, src); !strings.Contains(msg, "implicit declaration") {
			t.Errorf("%s with -pedantic-errors: got %q", call, msg)
		}
		pedanticErrors = false
	}
}

// TestBuiltinHeadersStandAlone: each built-in header declares what it uses.
func TestBuiltinHeadersStandAlone(t *testing.T) {
	for name := range allBuiltinHeaders() {
		file := filepath.Join(t.TempDir(), "t.c")
		if err := os.WriteFile(file, []byte(fmt.Sprintf("#include <%s>\nint x;\n", name)), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(file, filepath.Join(t.TempDir(), "t.o"), nil); err != nil {
			t.Errorf("<%s>: %v", name, err)
		}
	}
}

// TestPredefinedMacroNames: every predefined macro has a reserved name, except
// those that GCC defines too. The rest of the names is the program's.
func TestPredefinedMacroNames(t *testing.T) {
	for name := range newPreprocessor(nil, nil).defines {
		reserved := len(name) > 1 && name[0] == '_' && (name[1] == '_' || name[1] >= 'A' && name[1] <= 'Z')
		if !reserved && name != "linux" && name != "unix" {
			t.Errorf("%s is predefined", name)
		}
	}
}
