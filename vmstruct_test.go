package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTypeofEvaluated: gcc evaluates the operand of typeof if its type has a
// variable length array. gaston does not, and refuses an operand where that
// makes a difference: a side effect, or a cast that sets the size of its type.
func TestTypeofEvaluated(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		{"typeof(p++) q;", evaluatedTypeof},
		{"typeof(*p++) q;", evaluatedTypeof},
		{"typeof((p = 0)) q;", evaluatedTypeof},
		{"typeof((int (*)[n])v) q;", evaluatedTypeof},
		{"typeof(({ p; })) q;", evaluatedTypeof},
		{"struct { typeof(p++) m; } s;", evaluatedTypeof},
		{"void g(typeof(p++));", evaluatedTypeof},
		{"typeof(p) q; typeof(*p) r; typeof(&p[1]) s;", ""},
		{"typeof(n++) q; typeof(f(p)) r; typeof((*p)[n++]) s;", ""},
		{"__auto_type q = p++;", ""},
	} {
		src := "int f(void *);\nvoid g(int n, void *v) { int (*p)[n]; " + tt.stmt + " }\n"
		if err, _ := compileWarnings(t, src); tt.want == "" && err != "" || !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.stmt, err, tt.want)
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
		if file == "ast.go" || file == "layout.go" || strings.HasPrefix(file, "vm") {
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
	for _, tt := range []struct {
		want string
		f    func()
	}{
		{"the size of 'struct S'", func() { sizeofCT(ct, defs) }},
		{"the size of 'struct S'", func() { sd.mustSize() }},
		{"the size of 'struct S'", func() { abiTypeOf(TypeStruct, "S.1", defs) }},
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
