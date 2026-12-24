package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// bothForms are the headers that gaston has in libc/ and built in: which of the
// two a program gets depends on whether the gaston that compiles it has a
// libc/.
var bothForms = []string{"fenv.h", "float.h", "limits.h", "stdarg.h", "stddef.h", "stdint.h", "stdio.h", "wchar.h", "wctype.h"}

// TestHeaderFormsDeclareTheSame compares what the two forms declare. <float.h>
// is alone in having two texts: they differ on long double.
func TestHeaderFormsDeclareTheSame(t *testing.T) {
	bin := driverBin(t)
	libc, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range bothForms {
		dir := tree(t, map[string]string{"a.c": "#include <" + name + ">\n"})
		declared := func(args ...string) string {
			t.Helper()
			var keep []string
			for _, mode := range [][]string{{"-E", "-P"}, {"-E", "-dM"}} {
				got := runIn(t, dir, bin, append(append(args, mode...), "a.c")...)
				if got.status != 0 {
					t.Fatalf("<%s> %v: %s", name, args, got.stderr)
				}
				for _, line := range strings.Split(got.stdout, "\n") {
					// Include guards, and what is said of long double.
					if f := strings.Fields(line); len(f) == 0 || f[0] == "#define" &&
						(strings.Contains(f[1], "GASTON") || strings.HasSuffix(f[1], "_H") || name == "float.h" && strings.HasPrefix(f[1], "LDBL_")) {
						continue
					}
					keep = append(keep, strings.Join(strings.Fields(line), " "))
				}
			}
			return strings.Join(keep, "\n")
		}
		builtIn, onDisk := declared(), declared("--sysroot="+libc)
		for _, d := range [][3]string{{builtIn, onDisk, "the built-in form"}, {onDisk, builtIn, "libc/"}} {
			for _, line := range strings.Split(d[0], "\n") {
				if !strings.Contains("\n"+d[1]+"\n", "\n"+line+"\n") {
					t.Errorf("<%s>: only %s has %q", name, d[2], line)
				}
			}
		}
	}
}

// c11Probe prints, for the names that C11 requires of these headers, the type
// of each and the value of each macro.
func c11Probe() string {
	var b strings.Builder
	b.WriteString(`#include <stddef.h>
#include <stdint.h>
#include <limits.h>
#include <float.h>
#include <stdarg.h>
#include <stdio.h>
#define TYPE(x) _Generic((x), _Bool: "bool", char: "char", signed char: "schar", unsigned char: "uchar", \
    short: "short", unsigned short: "ushort", int: "int", unsigned: "uint", long: "long", unsigned long: "ulong", \
    long long: "llong", unsigned long long: "ullong", float: "float", double: "double", long double: "ldouble", default: "other")
int main(void) {
    typedef struct { char c; long l; } pair;
    printf("offsetof %d %s\n", (int)offsetof(pair, l), TYPE(offsetof(pair, l)));
`)
	types := []string{"ptrdiff_t", "size_t", "wchar_t", "intptr_t", "uintptr_t", "intmax_t", "uintmax_t"}
	ints := []string{"CHAR_BIT", "SCHAR_MIN", "SCHAR_MAX", "UCHAR_MAX", "CHAR_MIN", "CHAR_MAX", "MB_LEN_MAX",
		"SHRT_MIN", "SHRT_MAX", "USHRT_MAX", "INT_MIN", "INT_MAX", "UINT_MAX", "LONG_MIN", "LONG_MAX", "ULONG_MAX",
		"LLONG_MIN", "LLONG_MAX", "ULLONG_MAX", "PTRDIFF_MIN", "PTRDIFF_MAX", "SIG_ATOMIC_MIN", "SIG_ATOMIC_MAX",
		"SIZE_MAX", "WCHAR_MIN", "WCHAR_MAX", "WINT_MIN", "WINT_MAX", "INTPTR_MIN", "INTPTR_MAX", "UINTPTR_MAX",
		"INTMAX_MIN", "INTMAX_MAX", "UINTMAX_MAX", "INTMAX_C(1)", "UINTMAX_C(1)",
		"FLT_RADIX", "FLT_ROUNDS", "FLT_EVAL_METHOD", "DECIMAL_DIG"}
	for _, n := range []string{"8", "16", "32", "64"} {
		for _, kind := range []string{"", "_least", "_fast"} {
			types = append(types, "int"+kind+n+"_t", "uint"+kind+n+"_t")
			upper := strings.ToUpper(kind) + n
			ints = append(ints, "INT"+upper+"_MIN", "INT"+upper+"_MAX", "UINT"+upper+"_MAX")
		}
		ints = append(ints, "INT"+n+"_C(1)", "UINT"+n+"_C(1)")
	}
	var floats []string
	for _, p := range []string{"FLT", "DBL", "LDBL"} {
		for _, n := range []string{"MANT_DIG", "DECIMAL_DIG", "DIG", "MIN_EXP", "MIN_10_EXP", "MAX_EXP", "MAX_10_EXP",
			"MAX", "EPSILON", "MIN", "TRUE_MIN", "HAS_SUBNORM"} {
			floats = append(floats, p+"_"+n)
		}
	}
	for _, t := range types {
		fmt.Fprintf(&b, "    printf(\"%s %%d %%d %%s\\n\", (int)sizeof(%s), (int)_Alignof(%s), TYPE((%s)0));\n", t, t, t, t)
	}
	b.WriteString("    printf(\"max_align_t %d %d\\n\", (int)sizeof(max_align_t), (int)_Alignof(max_align_t));\n")
	for _, m := range append(ints, floats...) {
		name, _, _ := strings.Cut(m, "(")
		format, cast := "%lld", "(long long)"
		if strings.HasSuffix(name, "_MAX") && strings.HasPrefix(name, "DBL") || strings.HasSuffix(name, "_MIN") && strings.HasPrefix(name, "DBL") ||
			strings.HasSuffix(name, "EPSILON") || strings.HasPrefix(name, "FLT_") && (strings.HasSuffix(name, "_MAX") || strings.HasSuffix(name, "_MIN")) ||
			strings.HasPrefix(name, "LDBL_") && (name == "LDBL_MAX" || name == "LDBL_MIN" || name == "LDBL_TRUE_MIN") {
			format, cast = "%a", "(double)"
		}
		fmt.Fprintf(&b, "#ifdef %s\n    printf(\"%s %%s %s\\n\", TYPE(%s), %s(%s));\n#else\n    printf(\"%s missing\\n\");\n#endif\n", name, m, format, m, cast, m, m)
	}
	for _, m := range []string{"NULL", "offsetof", "EOF", "va_start", "va_arg", "va_end", "va_copy"} {
		fmt.Fprintf(&b, "#ifndef %s\n    printf(\"%s missing\\n\");\n#endif\n", m, m)
	}
	b.WriteString("    return 0;\n}\n")
	return b.String()
}

// TestHeadersAgainstGCC measures both forms against GCC's headers. What they
// say of long double is not compared: what it should be is not decided. Both
// forms say that it is as GCC has it (built in) or as double (libc/).
func TestHeadersAgainstGCC(t *testing.T) {
	requireProgRunner(t)
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("no gcc")
	}
	bin := driverBin(t)
	libc, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	dir := tree(t, map[string]string{"a.c": c11Probe()})
	printed := func(obj ...string) map[string]string {
		t.Helper()
		if got := runIn(t, dir, obj[0], append(obj[1:], "-c", "a.c", "-o", "a.o")...); got.status != 0 {
			t.Fatalf("%v: %s", obj, got.stderr)
		}
		if got := runIn(t, dir, gcc, "-static", "a.o", "-o", "a"); got.status != 0 {
			t.Fatalf("%v: link: %s", obj, got.stderr)
		}
		out, err := progCmd(filepath.Join(dir, "a")).Output()
		if err != nil {
			t.Fatalf("%v: %v", obj, err)
		}
		m := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			name, rest, _ := strings.Cut(line, " ")
			m[name] = rest
		}
		return m
	}
	want := printed(gcc)
	for _, form := range [][]string{{bin}, {bin, "--sysroot=" + libc}} {
		got := printed(form...)
		for name, w := range want {
			// DECIMAL_DIG is that of long double.
			if strings.HasPrefix(name, "LDBL_") || name == "DECIMAL_DIG" {
				continue
			}
			if got[name] != w {
				t.Errorf("%v: %s: %q, gcc has %q", form[1:], name, got[name], w)
			}
		}
		for name, g := range got {
			if _, ok := want[name]; !ok {
				t.Errorf("%v: %s %s, gcc says nothing", form[1:], name, g)
			}
		}
	}
}
