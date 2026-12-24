package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestParameterTags: gcc 13 warns by default of every struct, union and enum
// that a parameter list declares, where the list ends, the last one first.
// gaston said nothing.
func TestParameterTags(t *testing.T) {
	// Each line of the program with what is declared in its parameter lists.
	lines := []struct {
		src  string
		tags []string
	}{
		{"#include <sp.h>", nil},
		{"void f1(struct a *p);", []string{"'struct a'"}},
		{"void f2(struct b { int x; } *p);", []string{"'struct b'"}},
		{"void f3(union c *p, union c *q);", []string{"'union c'"}},
		{"void f4(enum d { D0 } e);", []string{"'enum d'"}},
		{"struct known; void f6(struct known *p);", nil},
		{"void f7(struct { int x; } *p);", []string{"anonymous struct"}},
		{"void f8(enum __attribute__((packed)) { AN } p);", []string{"anonymous enum"}},
		{"void f9(union { int x; } *p);", nil},
		{"void (*fp)(struct g *p); typedef void T(struct h *);", []string{"'struct g'", "'struct h'"}},
		{"struct m { void (*cb)(struct i *); int z; };", []string{"'struct i'"}},
		{"void f13(int (*cb)(struct j *), struct j2 *);", []string{"'struct j'", "'struct j2'"}},
		{"int f14(struct k *p) { struct k { int k; } v = { 1 }; struct in *q = 0; return v.k + (q == 0) + (p == 0); }", []string{"'struct k'"}},
		{"int f15(p) struct o { int k; } *p; { return p->k; }", nil},
		{"int f16(p) int (*p)(struct o2 *); { return p != 0; }", []string{"'struct o2'"}},
		{"void f17(SP p);", nil},
		{"__extension__ void f18(struct r *p);", []string{"'struct r'"}},
		{"void f19(char a[sizeof(struct s { int i; })]);", []string{"'struct s'"}},
		{"int f20(void) { extern void in(struct t *); return sizeof(void (*)(struct u *)) + (in == 0); }", []string{"'struct t'", "'struct u'"}},
		{"struct self { int (*op)(struct self *); };", nil},
		{"void f22(struct x *p, int (*f)(struct x *));", []string{"'struct x'"}},
		{"struct z *f23(struct z *p);", nil},
		{"void f24(const struct aa *p), f24b(struct ab *p);", []string{"'struct aa'", "'struct ab'"}},
		{"void f25(struct ac { struct ad *n; } *p, struct ae *q);", []string{"'struct ae'", "'struct ad'", "'struct ac'"}},
		{"extern void (*sig(int n, void (*h)(struct af *)))(struct ag *);", []string{"'struct af'", "'struct ag'"}},
		{"#if 0", nil},
		{"void f27(struct sk *);", nil},
		{"#endif", nil},
	}
	var src strings.Builder
	var want []string
	for i, line := range lines {
		src.WriteString(line.src + "\n")
		for _, tag := range line.tags {
			want = append(want, fmt.Sprintf("t.c:%d: %s%s", i+1, tag, paramTagInvisible))
		}
	}
	n := len(lines)
	src.WriteString("#define UM struct um *\nvoid g1(UM p);\nvoid g2(struct\n y1 *p,\n struct y2 *q);\n")
	want = append(want, fmt.Sprintf("t.c:%d: 'struct um'%s", n+1, paramTagInvisible),
		fmt.Sprintf("t.c:%d: 'struct y2'%s", n+5, paramTagInvisible), fmt.Sprintf("t.c:%d: 'struct y1'%s", n+4, paramTagInvisible))
	dir := tree(t, map[string]string{"t.c": src.String(), "sys/sp.h": "void sysf(struct sysonly *p);\n#define SP struct spm *\n"})
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, tt := range []struct {
		opts  string
		want  []string
		fails bool
	}{
		{"", want, false},
		{"-std=c89", want, false},
		{"-std=c2x", want, false},
		{"-Wno-all", want, false},
		{"-Werror", want, true},
		{"-w", nil, false},
	} {
		for _, cc := range compilers {
			r := runIn(t, dir, cc, append(strings.Fields(tt.opts), "-isystem", "sys", "-c", "-o", os.DevNull, "t.c")...)
			var got []string
			for _, line := range saidOf(r.stderr) {
				if strings.Contains(line, "declared inside") {
					got = append(got, line)
				}
			}
			if !slices.Equal(got, tt.want) || (r.status != 0) != tt.fails {
				t.Errorf("%s %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), tt.opts, r.status,
					strings.Join(got, "\n\t"), strings.Join(tt.want, "\n\t"))
			}
		}
	}
}
