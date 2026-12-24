package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestArrayQualifiers: pointers to arrays with different qualifiers go
// together in C2X, where gaston refused them with -pedantic-errors; before it
// gcc 13 names the use, in comparisons and ?: too. What an array loses is an
// error of -pedantic-errors in C2X only.
func TestArrayQualifiers(t *testing.T) {
	const (
		quals = "1: invalid use of pointers to arrays with different qualifiers in ISO C before C2X"
		lost  = "1: initialization discards 'const' qualifier from pointer target type"
		cond  = "1: pointer to array loses qualifier in conditional expression"
	)
	dir := tree(t, map[string]string{
		"add.c":  "void f(const int (*p)[3]); void g(int (*q)[3]) { f(q); }\n",
		"use.c":  "int g(int (*q)[3], const int (*p)[3], int c) { return (p == q) + ((c ? p : q) != 0) + (p < q) + (int)(p - q); }\n",
		"lose.c": "void g(const int (*q)[3]) { int (*p)[3] = q; }\n",
		"void.c": "void g(const int (*q)[3]) { void *w = q; }\n",
		"from.c": "void g(const void *v) { int (*r)[3] = v; }\n",
		"cond.c": "int g(const int (*q)[3], void *w, const void *v, int c) { return (c ? q : w) == 0 && (c ? q : v) && w == q; }\n",
	})
	checkSaid(t, dir, []saidRow{
		{"add.c", "-std=c2x -pedantic-errors", nil, false},
		{"add.c", "-std=gnu17", nil, false},
		{"add.c", "-std=gnu17 -pedantic", []string{quals}, false},
		{"add.c", "-std=c11 -pedantic-errors", []string{quals}, true},
		{"use.c", "-std=c2x -pedantic-errors", nil, false},
		{"use.c", "-std=gnu17 -pedantic", []string{quals, quals, quals, quals}, false},
		{"use.c", "-std=c11 -pedantic-errors", []string{quals, quals, quals, quals}, true},
		{"lose.c", "-std=c2x -pedantic-errors", []string{lost}, true},
		{"lose.c", "-std=gnu2x", []string{lost}, false},
		{"lose.c", "-std=gnu17 -pedantic", []string{quals, lost}, false},
		{"void.c", "-std=c2x -pedantic-errors", []string{lost}, true},
		{"void.c", "-std=c11 -pedantic-errors", []string{lost}, false},
		{"from.c", "-std=c11 -pedantic-errors", []string{lost}, true},
		{"cond.c", "-std=c2x -pedantic-errors", nil, false},
		{"cond.c", "-std=c11 -pedantic-errors", []string{cond}, false},
		{"cond.c", "-std=gnu17 -Wno-discarded-array-qualifiers", nil, false},
	})
	// The type of ?: is that of a pointer to a target with the qualifiers of
	// both, those of an array and void only in C2X.
	types := `typedef int A[3];
#define IS(e, T) _Static_assert(_Generic((e), T: 1, default: 0), #e)
void g(int c, const A *q, A *p, volatile A *u, void *w, volatile void *x) {
	IS(c ? p : q, const int (*)[3]); IS(c ? q : p, const int (*)[3]); IS(c ? q : u, const volatile int (*)[3]);
#if __STDC_VERSION__ > 201710L
	IS(c ? q : w, const void *); IS(c ? w : q, const void *); IS(c ? x : q, const volatile void *);
#else
	IS(c ? q : w, void *); IS(c ? w : q, void *); IS(c ? x : q, volatile void *);
#endif
}`
	checkForms(t, []struct{ src, want string }{{types, "...."}})
}

// TestArrayQualifierModes: the uses of such pointers in each mode, the ones
// without a word included. Each letter of want is an option of modes: "." no word, w a
// warning, E an error.
func TestArrayQualifierModes(t *testing.T) {
	bin := driverBin(t)
	modes := [][]string{{}, {"-pedantic"}, {"-pedantic-errors"}, {"-std=c2x", "-pedantic-errors"}, {"-pedantic", "-w"}}
	const decls = "extern int (*na)[3]; extern const int (*ka)[3], (*kb)[3]; int c; void g(const int (*)[3]); "
	for _, tt := range []struct{ src, want string }{
		{"void f(void) { ka = na; }", ".wE.."},
		{"void f(void) { g(na); }", ".wE.."},
		{"void f(void) { na = ka; }", "wwEE."},
		{"void f(const volatile int (*p)[3]) { ka = p; }", "wwEE."},
		{"void f(const volatile int (*p)[3]) { g(p); }", "wwEE."},
		{"void f(const void *v) { na = v; }", "wwEE."},
		{"void f(void *v) { v = ka; }", "wwwE."},
		{"void f(void *v) { c ? v : ka; }", "www.."},
		{"void f(const void *v) { c ? v : ka; }", "....."},
		{"void f(void) { ka = c ? na : ka; }", ".wE.."},
		{"int f(void) { return na == ka; }", ".wE.."},
		{"int f(void) { return ka < na; }", ".wE.."},
		{"long f(void) { return na - ka; }", ".wE.."},
		{"int f(void) { ka = c ? kb : ka; g(ka); return ka == kb; }", "....."},
		{"int f(const int *p, int *q) { return p == q; }", "....."},
	} {
		dir := tree(t, map[string]string{"a.c": decls + tt.src + "\n"})
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			got := ""
			for _, mode := range modes {
				r := runIn(t, dir, cc, append(mode, "-c", "-o", os.DevNull, "a.c")...)
				switch {
				case r.status != 0:
					got += "E"
				case r.stderr != "":
					got += "w"
				default:
					got += "."
				}
			}
			if got != tt.want {
				t.Errorf("%s: %s: got %s, want %s", filepath.Base(cc), tt.src, got, tt.want)
			}
		}
	}
}
