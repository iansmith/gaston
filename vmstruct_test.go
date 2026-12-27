package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// pointedBoundForms define a structure or union with a member that points to
// an array of run-time bound, in places where the definition was once put in
// front of a declaration that its bound refers to.
var pointedBoundForms = []struct{ src, want string }{
	{"void f(void) { int n = 3, k = sizeof *((struct { int (*p)[n]; } *)0)->p; }", "...."},
	{"void f(void) { for (int n = 3; sizeof *((struct { int (*p)[n]; } *)0)->p < 9; n++) ; }", "...."},
	{"void f(void) { int n = 3; struct { int (*p)[n]; } a, *b = &a; }", "...."},
	// The attribute is applied to a union that has been defined already.
	{"void f(int n) { typedef union { int (*p)[n]; int *q; } T __attribute__((transparent_union)); }", "...."},
	// The size does not outlive the substatement.
	{"void f(int n) { goto l; if (n) n = sizeof *((struct { int (*p)[n]; } *)0)->p; l: ; }", "...."},
	{"void f(int n) { goto l; for (; sizeof *((struct { int (*p)[n]; } *)0)->p < 9; n++) l: ; }", "EEEE"},
}

func TestPointedBoundForms(t *testing.T) { checkForms(t, pointedBoundForms) }

// TestTagAfterSubstatement: in C90 a selection or iteration statement and its
// substatements are no blocks, so a tag that one defines is known after it.
func TestTagAfterSubstatement(t *testing.T) {
	src := `static long buf[9];
int f(int c) { if (c) (void)sizeof(struct S { int k; }); { struct S s; s.k = 1; } struct S s; while (c) c = sizeof(enum E { A = 3 }); return A + (s.k = 0); }
int g(int n) { if (n) n = sizeof *((struct T { int (*k)[n]; } *)buf)->k; struct T *s = (void *)buf; return sizeof *s->k; }
`
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	dir := tree(t, map[string]string{"t.c": src})
	for _, cc := range compilers {
		for std, refused := range map[string]bool{"gnu89": false, "c90": false, "gnu99": true, "gnu17": true} {
			r := runIn(t, dir, cc, "-std="+std, "-w", "-c", "-o", os.DevNull, "t.c")
			if got := r.status != 0; got != refused {
				t.Errorf("%s -std=%s: refused: %v\n%s", cc, std, got, r.stderr)
			}
		}
	}
}

// TestLayoutFieldsPrivate: the constant part of a layout is read through the
// accessors of vmlayout.go, which notice that there is more than a constant.
// The fields are declared in ast.go and set in layout.go.
func TestLayoutFieldsPrivate(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	field := regexp.MustCompile(`\bfixed(Size|Offset|Bytes)\b`)
	for _, file := range files {
		if file == "ast.go" || file == "layout.go" || file == "lvalue.go" || strings.HasPrefix(file, "vm") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if at := field.FindIndex(src); at != nil {
			t.Errorf("%s:%d: reads %s", file, 1+strings.Count(string(src[:at[0]]), "\n"), src[at[0]:at[1]])
		}
	}
}

// TestRunTimeLayoutRefused: whoever takes the size or an offset of a structure
// for a constant gets an error where only the running program knows it.
func TestRunTimeLayoutRefused(t *testing.T) {
	sd := &StructDef{Name: "S.1", SizeVar: "#size.1", fixedSize: runTimeLayout, Align: 8, Fields: []StructField{
		{Name: "a", Type: TypeInt, CT: leafCType(TypeInt), fixedBytes: 4},
		{Name: "v", Type: TypeIntArray, fixedOffset: 4, fixedBytes: runTimeLayout},
		{Name: "b", Type: TypeInt, CT: leafCType(TypeInt), OffsetVars: []string{"#size.2"}, fixedBytes: 4},
	}}
	defs := map[string]*StructDef{"S.1": sd}
	ct := structCType("S.1")
	const known = " is known only at run time, which is not supported here"
	size, align, err := layoutOf(ct, defs)
	if size != 0 || align != 8 || err == nil || err.Error() != "the size of 'struct S'"+known || !isRunTime(err) {
		t.Errorf("layoutOf: %d, %d, %v", size, align, err)
	}
	if _, _, err := layoutOf(arrayCType(ct, 3), defs); !isRunTime(err) {
		t.Errorf("layoutOf an array: %v", err)
	}
	if off, err := sd.FindField("v").constOffset(); off != 4 || err != nil {
		t.Errorf("offset of v: %d, %v", off, err)
	}
	if abi := abiTypeOf(TypeStruct, "S.1", defs); !abi.byRef {
		t.Errorf("not in memory: %+v", abi) // whatever its size turns out to be
	}
	for _, tt := range []struct {
		want string
		f    func()
	}{
		{"the size of 'struct S'", func() { sizeofCT(ct, defs) }},
		{"the size of 'struct S'", func() { sd.mustSize() }},
		{"the offset of member 'b'", func() { sd.FindFieldDeep("b", defs).mustOffset() }},
		{"the size of member 'v'", func() { sd.FindField("v").mustBytes() }},
		{"the number of bytes to copy", func() { Quad{Op: IRStructCopy, Src2: IRAddr{Kind: AddrLocal, Name: "n"}}.copyCount() }},
	} {
		func() {
			defer func() {
				if e, ok := recover().(layoutError); !ok || e.err.Error() != tt.want+known {
					t.Errorf("got %v, want %s", e, tt.want+known)
				}
			}()
			tt.f()
		}()
	}
}

// TestSizesAtEndOfBody: the parser reads the brace behind an if statement to
// see that no else follows. The sizes that its condition defines are those of
// the function all the same.
func TestSizesAtEndOfBody(t *testing.T) {
	for _, src := range []string{
		"void f(int n) { if (sizeof *((struct { char (*a)[n]; } *)0)->a) n = 1; }",
		"void f(int n) { if (n) if (sizeof(struct { char a[n]; })) n = 1; }",
		"int f(int n) { if (n) return 1; else if (sizeof(struct { char a[n]; })) return 2; }",
	} {
		if err := compileError(t, src+"\n"); err != "" {
			t.Errorf("%s\n%s", src, err)
		}
	}
}
