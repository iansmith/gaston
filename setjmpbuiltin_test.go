package main

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
)

// TestBuiltinSetjmp: __builtin_setjmp and __builtin_longjmp. jumps.c prints
// what gcc's program prints, on both runtimes: the two results, the stack
// pointer and the frame after the jump back, in frames with alloca, variable
// length arrays, larger alignment and arguments on the stack. It links only
// if what follows __builtin_longjmp is not compiled.
//
// set.c, jump.c and check.c make a program of which each compiler compiles
// one half: the buffer has gcc's layout. In check.c, compiled by gcc -O2, ten
// integers and eight doubles are live across the call in the registers that a
// function preserves, and gcc's jump.c changes them all before it jumps.
func TestBuiltinSetjmp(t *testing.T) {
	sameAsGcc(t, "testdata/setjmpbuiltin/jumps.c")

	dir := t.TempDir()
	object := func(cc, name string, flags ...string) string {
		t.Helper()
		src, obj := "testdata/setjmpbuiltin/"+name+".c", filepath.Join(dir, name+"-"+cc+".o")
		if cc == "gaston" {
			if err := compileObjPath(src, obj, nil); err != nil {
				t.Fatal(err)
			}
		} else if r := runIn(t, "", "gcc", append([]string{"-w", "-c", "-o", obj, src}, flags...)...); r.status != 0 {
			t.Fatalf("gcc: %s", r.stderr)
		}
		return obj
	}
	run := func(objs ...string) string {
		t.Helper()
		bin := filepath.Join(dir, "mixed")
		if r := runIn(t, "", "gcc", append([]string{"-o", bin}, objs...)...); r.status != 0 {
			t.Fatalf("gcc: %s", r.stderr)
		}
		return runOutput(t, bin)
	}
	// The test says something only if gcc's check.c keeps values in those
	// registers: it then saves them, with STP X19, X20 and STP D8, D9.
	check := object("gcc", "check", "-O2")
	code, err := loadObjFile(check)
	if err != nil {
		t.Fatal(err)
	}
	saves := map[uint32]bool{}
	for i := 0; i+4 <= len(code.textData); i += 4 {
		saves[binary.LittleEndian.Uint32(code.textData[i:])&0xFC407FFF] = true
	}
	if !saves[0xA80053F3] || !saves[0x6C0027E8] {
		t.Fatal("check.c: gcc's code does not use the registers that a function preserves")
	}
	set, jump := object("gcc", "set", "-O2"), object("gcc", "jump", "-O2", "-DCLOBBER")
	want := run(check, set, jump)
	if want != "1577.0\n" {
		t.Fatalf("gcc's program prints %q", want)
	}
	for _, tt := range []struct{ name, set, jump string }{
		{"gaston's setjmp, gcc's longjmp", object("gaston", "set"), jump},
		{"gcc's setjmp, gaston's longjmp", set, object("gaston", "jump")},
		{"gcc -O0's setjmp, gaston's longjmp", object("gcc", "set", "-O0"), object("gaston", "jump")},
		{"gaston's both", object("gaston", "set"), object("gaston", "jump")},
	} {
		if got := run(check, tt.set, tt.jump); got != want {
			t.Errorf("%s: got %q, want %q", tt.name, got, want)
		}
	}

	// What gcc requires of the arguments.
	for _, tt := range []struct{ src, want string }{
		{"void *b[5]; void f(void) { __builtin_longjmp(b, 2); }", "'__builtin_longjmp' second argument must be 1"},
		{"void *b[5]; void f(void) { __builtin_longjmp(b, 0); }", "'__builtin_longjmp' second argument must be 1"},
		{"void *b[5]; void f(int x) { __builtin_longjmp(b, x); }", "'__builtin_longjmp' second argument must be 1"},
		{"void *b[5]; void f(void) { __builtin_longjmp(b); }", "'__builtin_longjmp' expects 2 args, got 1"},
		{"void *b[5]; int f(void) { return __builtin_setjmp(); }", "'__builtin_setjmp' expects 1 args, got 0"},
		{"void *b[5]; int f(void) { return __builtin_setjmp(b, 1); }", "'__builtin_setjmp' expects 1 args, got 2"},
		{"void *b[5]; void f(void) { int x = __builtin_longjmp(b, 1); }", "void cannot be converted to a scalar"},
		{"struct s { int a; } v; int f(void) { return __builtin_setjmp(v); }", "a struct or union cannot be converted to a scalar"},
		{"void *b[5]; enum { one = 1 }; void f(void) { __builtin_longjmp(b, 1L); } void g(void) { __builtin_longjmp(b, 1.0); }" +
			" void h(void) { __builtin_longjmp(b, one); } long k(void) { return sizeof(__builtin_setjmp(b)); }" +
			" int b2[2]; int m(void) { return __builtin_setjmp(b2) + __builtin_setjmp(&b); }", ""},
	} {
		got := compileError(t, tt.src)
		if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
			t.Errorf("%s\n\tgot  %q\n\twant %q", tt.src, got, tt.want)
		}
	}
}
