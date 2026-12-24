package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// markedLines returns "file:line: text" for each line of src that has mark.
func markedLines(file, src, mark, text string) (out []string) {
	for i, line := range strings.Split(src, "\n") {
		if strings.Contains(line, mark) {
			out = append(out, file+":"+strconv.Itoa(i+1)+": "+text)
		}
	}
	return out
}

// TestMixedDeclarations: C90 has the declarations of a block before its
// statements. gcc 13 says "ISO C90 forbids mixed declarations and code"
// [-Wdeclaration-after-statement] of each declaration that follows a statement
// of its own block, at the declaration's first token: a pedwarn of the C90
// modes with -pedantic, a warning of any mode with the option. A label is not
// a statement for this, an empty statement is one; __extension__ in front of
// the declaration changes nothing, around the block it leaves only what the
// option asks for; a system header gets none, the use of its macro does.
// gaston said nothing in any mode.
func TestMixedDeclarations(t *testing.T) {
	src := strings.Join([]string{
		"#include <sm.h>",
		"#define UDECL(x) int x /*M*/",
		"void g(int);",
		"struct late;",
		"void f(int n)",
		"{",
		"	int a;",
		"	typedef int T0;",
		"	a = n;",
		"	int b = a; /*M*/",
		"	typedef int T;",
		"	g(b);",
		"	T c; int d; /*M*/",
		"	{ int e; g(1); int h; (void)e; (void)h; } /*M*/",
		"	;",
		"	struct s { int x; }; /*M*/",
		"	g(2);",
		"	enum { E }; /*M*/",
		"	g(3);",
		"	extern int x1; /*M*/",
		"	g(4);",
		"	struct late; /*M*/",
		"	g(5);",
		"	__extension__ int k; /*M*/",
		"	g(6);",
		"	static int st; /*M*/",
		"	if (n) { g(7); int m; (void)m; } /*M*/",
		"	switch (n) { case 1: g(8); int p; (void)p; } /*M*/",
		"l1:	;",
		"	int q; /*M*/",
		"	g(9);",
		"	void local(void); /*M*/",
		"	for (;;) { g(1); int z; (void)z; break; } /*M*/",
		"	do { int w; g(w = 1); } while (0);",
		"	__attribute__((unused)) int at; /*M*/",
		"	g(10);",
		"	int",
		"	  multi /*M*/",
		"	  = 3;",
		"	g(11);",
		"	__extension__ ({ g(12); int y = 1; (void)y; }); /*X*/",
		"	int after; /*M*/",
		"	g(__extension__ ({ int y0; g(13); int y = 1; y0 = y; y0; })); /*X*/",
		"	SDECL(sd); /*M*/",
		"	g(14);",
		"	UDECL(ud);",
		"	(void)c; (void)d; (void)k; (void)st; (void)q; (void)multi; (void)after; (void)sd; (void)ud; (void)sm(1);",
		"	if (n) goto l1;",
		"}",
		"int k2(a, b) int a; int b; { int c; c = a; { int d; d = b; c += d; } return c; }",
	}, "\n") + "\n"
	// The declarator of "multi" is on the line after its first token.
	src = strings.Replace(src, "	int\n	  multi /*M*/", "	int /*M*/\n	  multi", 1)
	dir := tree(t, map[string]string{
		"t.c":      src,
		"sys/sm.h": "static __inline__ int sm(int n) { n++; int r = n; return r; }\n#define SDECL(x) int x\n",
	})
	pedantic := markedLines("t.c", src, "/*M*/", mixedDeclarations)
	asked := markedLines("t.c", strings.ReplaceAll(src, "/*X*/", "/*M*/"), "/*M*/", mixedDeclarations)
	// The macro's declaration is reported at the macro, when it is used: last.
	order := func(lines []string) []string {
		return append(slices.Clone(lines[1:]), lines[0])
	}
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts  string
		want  []string
		fails bool
	}{
		{"", nil, false},
		{"-std=c89", nil, false},
		{"-std=gnu89 -Wall -Wextra", nil, false},
		{"-std=c89 -pedantic", pedantic, false},
		{"-ansi -Wpedantic", pedantic, false},
		{"-std=gnu89 -pedantic", pedantic, false},
		{"-std=iso9899:199409 -pedantic", pedantic, false},
		{"-std=c89 -pedantic-errors", pedantic, true},
		{"-std=gnu89 -pedantic-errors", pedantic, true},
		{"-std=c99 -pedantic", nil, false},
		{"-std=c99 -pedantic-errors", nil, false},
		{"-pedantic-errors", nil, false},
		{"-Wdeclaration-after-statement", asked, false},
		{"-std=c89 -Wdeclaration-after-statement", asked, false},
		{"-std=c11 -pedantic-errors -Wdeclaration-after-statement", asked, false},
		{"-std=c89 -pedantic-errors -Wdeclaration-after-statement", asked, true},
		{"-Werror=declaration-after-statement", asked, true},
		{"-std=c89 -pedantic -Werror=pedantic", pedantic, false},
		{"-std=c89 -pedantic -Werror", pedantic, true},
		{"-std=c89 -pedantic -Werror -Wno-error=declaration-after-statement", pedantic, false},
		{"-std=c89 -pedantic-errors -Wno-error=declaration-after-statement", pedantic, false},
		{"-std=c89 -pedantic -Wno-declaration-after-statement", nil, false},
		{"-std=c89 -pedantic-errors -Wno-declaration-after-statement", nil, false},
		{"-Wdeclaration-after-statement -Wno-declaration-after-statement", nil, false},
		{"-std=c89 -pedantic -w", nil, false},
		{"-std=c89 -pedantic -Wno-pedantic", nil, false},
		{"-std=c89 -Wno-pedantic -pedantic-errors", pedantic, true},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, "t.c")...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				if strings.Contains(line, "mixed declarations") {
					got = append(got, line)
				}
			}
			want := tt.want
			if want != nil {
				want = order(want)
			}
			if !slices.Equal(got, want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
			}
		}
	}
}

// TestForDeclarationC90: "for (int i = 0; ...)" is C99's, and gcc 13 does not
// have it in the C90 modes: an error at the declaration, whatever the warning
// options are, in a system header too, with a note after the first one.
// gaston compiled the loops in every mode.
func TestForDeclarationC90(t *testing.T) {
	src := strings.Join([]string{
		"#include <sf.h>",
		"void g(int);",
		"void f(int n)",
		"{",
		"	int i;",
		"	for (i = 0; i < n; i++) g(i);",
		"	for (int j = 0; j < n; j++) g(j); /*F*/",
		"	for (struct { int a; } s = { 0 }; s.a < n; s.a++) ; /*F*/",
		"	for (__extension__ int k = 0; k < n; k++) g(k); /*F*/",
		"	for (int /*F*/",
		"	      m = 0; m < n; m++) g(m);",
		"	for (;;) { int o = 1; g(o); break; }",
		"	g(sf(1));",
		"}",
	}, "\n") + "\n"
	dir := tree(t, map[string]string{
		"t.c":      src,
		"sys/sf.h": "static __inline__ int sf(int n) { for (int i = 0; i < n; i++) ; return n; }\n",
	})
	c90 := []string{"sys/sf.h:1: " + forDeclarationC90, "sys/sf.h:1: note: " + forDeclarationNote}
	c90 = append(c90, markedLines("t.c", src, "/*F*/", forDeclarationC90)...)
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts string
		want []string
	}{
		{"", nil},
		{"-std=c99 -pedantic-errors", nil},
		{"-std=gnu99", nil},
		{"-std=c11 -Wall -Wextra -pedantic", nil},
		{"-std=c2x", nil},
		{"-std=c89", c90},
		{"-std=c90 -w", c90},
		{"-ansi", c90},
		{"-std=gnu89", c90},
		{"-std=gnu90 -pedantic", c90},
		{"-std=iso9899:199409", c90},
		{"-std=c89 -pedantic-errors -Wno-pedantic", c90},
		{"-std=gnu89 -fpermissive", c90},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, "t.c")...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				if strings.Contains(line, "'for' loop") || strings.Contains(line, "note: use option") {
					got = append(got, line)
				}
			}
			if !slices.Equal(got, tt.want) || (r.status != 0) != (tt.want != nil) {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
		}
	}
}
