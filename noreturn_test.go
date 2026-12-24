package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoReturn: what follows a call of a function that is declared not to
// return is not compiled. calls.c calls a function that does not exist in
// every such place, and prints what gcc's program prints, on both runtimes.
func TestNoReturn(t *testing.T) {
	sameAsGcc(t, "testdata/noreturn/calls.c")
}

// noReturnRow is one declaration and a function that calls what it declares
// and then a function of its own, a@. In the texts @ stands for the number of
// the row.
type noReturnRow struct {
	decl string
	// The function, "" for one that calls d@(0) and then a@(); or only the
	// expression that calls, in place of d@(0).
	fn, call string
	after    string // follows the function in the file
	dropped  bool   // the call of a@ is not compiled
	differs  bool   // gcc has it the other way
}

// noReturnRows: which declarations say that a function does not return, with
// gcc 13's answers. Rows that conflict with an attribute follow in
// noReturnConflicts, and those for <stdnoreturn.h> come last in the file.
var noReturnRows = []noReturnRow{
	// GNU's attribute, by position.
	{decl: "__attribute__((noreturn)) void d@(int);", dropped: true},
	{decl: "void d@(int) __attribute__((noreturn));", dropped: true},
	{decl: "void __attribute__((__noreturn__)) d@(int);", dropped: true},
	{decl: "extern int *__attribute__((noreturn)) d@(int);", dropped: true},
	{decl: "int sym@(int); extern __typeof(sym@) __attribute__((noreturn)) d@;", dropped: true},
	{decl: "extern void other@(int), d@(int) __attribute__((noreturn));", dropped: true},
	{decl: "extern void d@(int), other@(int) __attribute__((noreturn));"},
	{decl: "__attribute__((noreturn)) void other@(int), d@(int);", dropped: true},
	{decl: "typedef void fn@(int); fn@ d@ __attribute__((noreturn));", dropped: true},
	{decl: "__attribute__((unused, noreturn, cold)) void d@(int);", dropped: true},
	// The keyword.
	{decl: "_Noreturn void d@(int);", dropped: true},
	{decl: "void _Noreturn d@(int);", dropped: true},
	{decl: "extern _Noreturn void other@(int), d@(int);", dropped: true},
	// The standard syntax: at the start of the declaration or after the
	// name. After a type or after the parameters gcc ignores it.
	{decl: "[[noreturn]] void d@(int);", dropped: true},
	{decl: "[[__noreturn__]] void d@(int);", dropped: true},
	{decl: "[[_Noreturn]] void d@(int);", dropped: true},
	{decl: "[[gnu::noreturn]] void d@(int);", dropped: true},
	{decl: "[[gnu::__noreturn__]] void d@(int);", dropped: true},
	{decl: "[[__gnu__::noreturn]] void d@(int);", dropped: true},
	{decl: "[[ gnu :: noreturn ]] void d@(int);", dropped: true},
	{decl: "[[ noreturn ]] void d@(int);", dropped: true},
	{decl: "[[noreturn] ] void d@(int);", dropped: true},
	{decl: "[[deprecated(\"a]]b\"), noreturn]] void d@(int);", dropped: true},
	{decl: "[[nodiscard, gnu::cold]] int d@(int);"},
	{decl: "void d@ [[noreturn]] (int);", dropped: true},
	{decl: "void d@(int) [[noreturn]];"},
	{decl: "void [[noreturn]] d@(int);"},
	{decl: "typedef unsigned long size@; size@ [[noreturn]] d@(int);"},
	{decl: "struct s@ { int x; } [[noreturn]] *d@(int);"},
	{decl: "[[noreturn]] void other@(int), d@(int);", dropped: true},
	{decl: "void other@(int), d@ [[noreturn]] (int);", dropped: true},
	{decl: "void other@ [[noreturn]] (int), d@(int);"},
	{decl: "typedef void fn@(int); [[noreturn]] fn@ d@;", dropped: true},
	{decl: "typedef void fn@(int); fn@ d@ [[noreturn]];", dropped: true},
	// Any declaration of the function in the file says it, for every call.
	{decl: "void d@(int);", after: "_Noreturn void d@(int);", dropped: true},
	{decl: "void d@(int);", after: "void d@(int) __attribute__((noreturn));", dropped: true},
	{decl: "_Noreturn void d@(int); void d@(int);", dropped: true},
	{decl: "void d@(int); void blk@(void) { extern void d@(int) __attribute__((noreturn)); }", dropped: true},
	{decl: "void d@(int);", fn: "void t@(void) { void d@(int) __attribute__((noreturn)); d@(0); a@(); }", dropped: true},
	// The name in parentheses is the function still.
	{decl: "_Noreturn void d@(int);", call: "(d@)(0)", dropped: true},
	// An object of the name is not the function.
	{decl: "_Noreturn void d@(int);", fn: "void t@(void (*d@)(int)) { d@(0); a@(); }"},
	{decl: "_Noreturn void d@(int);", fn: "void t@(void (*p)(int)) { { void (*d@)(int) = p; d@(0); } a@(); }"},
	{decl: "_Noreturn void d@(int);", fn: "void t@(void (*p)(int)) { { void (*d@)(int) = p; (*d@)(0); } a@(); }"},
	// On the type of a typedef name gcc ignores the attribute, and typeof
	// does not carry it over.
	{decl: "typedef void fn@(int) __attribute__((noreturn)); fn@ d@;"},
	{decl: "__attribute__((noreturn)) void nr@(int); __typeof__(nr@) d@;"},
	{decl: "__attribute__((noreturn)) void nr@(int); void (*d@)(int) = nr@;"},

	// What gaston leaves: a call through a pointer whose type says it, a
	// call of the function through an operator, the attribute inside the
	// parentheses of a declarator, and the rest of an expression after the
	// call. These return as far as gaston knows, and the call of a@ stays.
	{decl: "void (*d@)(int) __attribute__((noreturn));", differs: true},
	{decl: "struct { void (*die)(int) __attribute__((noreturn)); } s@;", call: "s@.die(0)", differs: true},
	{decl: "", fn: "void t@(void (*d@)(int) __attribute__((noreturn))) { d@(0); a@(); }", differs: true},
	{decl: "_Noreturn void d@(int);", call: "(*d@)(0)", differs: true},
	{decl: "_Noreturn void d@(int);", call: "(&d@)(0)", differs: true},
	{decl: "int (__attribute__((noreturn)) d@)(int);", dropped: true},
	{decl: "_Noreturn int d@(int);", fn: "int t@(void) { return d@(1) + a@(); }", differs: true},
	{decl: "_Noreturn int d@(int);", fn: "int t@(void) { return (d@(1), a@()); }", differs: true},
}

// noReturnConflicts: the attributes that gcc does not accept together with
// GNU's noreturn. The one that it comes to first stays: on a declaration it
// takes those of the declarator before those in front. Neither the keyword
// nor the standard attribute gives way.
func noReturnConflicts() []noReturnRow {
	var rows []noReturnRow
	for _, x := range []string{"alloc_align(1)", "alloc_size(1)", "const", "malloc", "pure", "returns_twice", "warn_unused_result"} {
		for _, r := range []noReturnRow{
			{decl: "void *d@(int, ...) __attribute__((X, noreturn));"},
			{decl: "void *d@(int, ...) __attribute__((noreturn, X));", dropped: true},
			{decl: "__attribute__((X)) __attribute__((noreturn)) void *d@(int, ...);"},
			{decl: "void *d@(int, ...) __attribute__((X)); void *d@(int, ...) __attribute__((noreturn));"},
			{decl: "void *d@(int, ...) __attribute__((noreturn)); void *d@(int, ...) __attribute__((X));", dropped: true},
			{decl: "__attribute__((X)) void *d@(int, ...) __attribute__((noreturn));", dropped: true},
			{decl: "__attribute__((noreturn)) void *d@(int, ...) __attribute__((X));"},
			{decl: "void blk@(void) { extern void *d@(int, ...) __attribute__((X)); } void *d@(int, ...) __attribute__((noreturn));"},
			{decl: "[[gnu::X, gnu::noreturn]] void *d@(int, ...);"},
			{decl: "void *d@(int, ...) __attribute__((X)); [[gnu::noreturn]] void *d@(int, ...);"},
			{decl: "__attribute__((X)) _Noreturn void *d@(int, ...);", dropped: true},
			{decl: "_Noreturn void *d@(int, ...) __attribute__((X));", dropped: true},
			{decl: "void *d@(int, ...) __attribute__((X)); _Noreturn void *d@(int, ...);", dropped: true},
			{decl: "[[noreturn]] void *d@(int, ...) __attribute__((X));", dropped: true},
			{decl: "void *d@(int, ...) __attribute__((X)); [[noreturn]] void *d@(int, ...);", dropped: true},
			{decl: "[[gnu::X]] [[noreturn]] void *d@(int, ...);", dropped: true},
			{decl: "[[gnu::X, noreturn]] void *d@(int, ...);", dropped: true},
		} {
			r.decl = strings.ReplaceAll(r.decl, "X", x)
			rows = append(rows, r)
		}
	}
	return rows
}

// TestNoReturnDeclarations compiles one file of all the rows and looks which
// of the functions a@ the object file still refers to.
func TestNoReturnDeclarations(t *testing.T) {
	rows := append(append([]noReturnRow(nil), noReturnRows...), noReturnConflicts()...)
	// <stdnoreturn.h> makes the word the keyword, in the attribute as well,
	// where it is then no attribute.
	rows = append(rows,
		noReturnRow{decl: "#include <stdnoreturn.h>\nnoreturn void d@(int);", dropped: true},
		noReturnRow{decl: "__attribute__((noreturn)) void d@(int);"},
		noReturnRow{decl: "void d@(int) __attribute__((__noreturn__));", dropped: true},
		noReturnRow{decl: "[[noreturn]] void d@(int);", dropped: true},
	)
	var b strings.Builder
	for i, r := range rows {
		fn := r.fn
		if fn == "" {
			call := r.call
			if call == "" {
				call = "d@(0)"
			}
			fn = "void t@(void) { " + call + "; a@(); }"
		}
		text := "int a@(void);\n" + r.decl + "\n" + fn + "\n" + r.after + "\n"
		b.WriteString(strings.ReplaceAll(text, "@", fmt.Sprint(i)))
	}
	dir := t.TempDir()
	src, obj := filepath.Join(dir, "rows.c"), filepath.Join(dir, "rows.o")
	if err := os.WriteFile(src, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	// kept returns the rows of which the object file calls a@.
	kept := func(obj string) map[int]bool {
		t.Helper()
		ef, err := elf.Open(obj)
		if err != nil {
			t.Fatal(err)
		}
		defer ef.Close()
		syms, err := ef.Symbols()
		if err != nil {
			t.Fatal(err)
		}
		rows := map[int]bool{}
		for _, s := range syms {
			var i int
			if _, err := fmt.Sscanf(s.Name, "a%d", &i); err == nil && s.Section == elf.SHN_UNDEF {
				rows[i] = true
			}
		}
		return rows
	}
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatal(err)
	}
	got := kept(obj)
	for i, r := range rows {
		if got[i] == r.dropped {
			t.Errorf("%s %s: the call that follows is dropped: %v, want %v", r.decl, r.fn+r.call, !got[i], r.dropped)
		}
	}
	if !checkGcc() {
		return
	}
	gccObj := filepath.Join(dir, "gcc.o")
	if r := runIn(t, "", "gcc", "-w", "-O0", "-c", "-o", gccObj, src); r.status != 0 {
		t.Fatalf("gcc: %s", r.stderr)
	}
	gcc := kept(gccObj)
	for i, r := range rows {
		if want := r.dropped != r.differs; gcc[i] == want {
			t.Errorf("%s %s: gcc drops the call that follows: %v, the row says %v", r.decl, r.fn+r.call, !gcc[i], want)
		}
	}
}

// TestUnreachedJumps: a jump or a return that nothing reaches is not compiled:
// the jump past the else arm after an arm that does not end, the jump back
// after the body of a loop that does not end, and the return at the end of a
// function that does not end. So a function that is declared not to return
// and returns all the same goes on where it does under gcc -O0: returns.c.
func TestUnreachedJumps(t *testing.T) {
	const ret, branch = 0xD65F03C0, 0x14000000 // RET; B, in the bits of 0xFC000000
	dir := t.TempDir()
	for _, tt := range []struct {
		src            string
		rets, branches int
	}{
		{"int f(int x) { return x + 1; }", 1, 0},
		{"int f(int x) { if (x) return 1; else return 2; }", 2, 0},
		{"int f(int x) { if (x) { x++; return 1; } x--; return x; }", 2, 0},
		{"void g(void); void f(int x) { if (x) g(); else g(); }", 1, 1},
		{"void f(int x) { while (x) { return; } }", 2, 0},
		{"int f(int x) { for (;;) { if (x) return x; x++; } }", 1, 1},
		{"int f(int x) { switch (x) { case 1: return 2; default: return 3; } }", 2, 1},
		{"void f(void) { for (;;) ; }", 0, 1},
		{"_Noreturn void g(void); void f(void) { g(); }", 0, 0},
		{"void g(void); void f(void) { g(); }", 1, 0},
	} {
		src, obj := filepath.Join(dir, "f.c"), filepath.Join(dir, "f.o")
		if err := os.WriteFile(src, []byte(tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(src, obj, nil); err != nil {
			t.Fatal(err)
		}
		code, err := loadObjFile(obj)
		if err != nil {
			t.Fatal(err)
		}
		rets, branches := 0, 0
		for i := 0; i+4 <= len(code.textData); i += 4 {
			switch w := binary.LittleEndian.Uint32(code.textData[i:]); {
			case w == ret:
				rets++
			case w&0xFC000000 == branch:
				branches++
			}
		}
		if rets != tt.rets || branches != tt.branches {
			t.Errorf("%s: %d returns and %d jumps, want %d and %d", tt.src, rets, branches, tt.rets, tt.branches)
		}
	}
	checkGccProgram(t, "testdata/noreturn/returns.want", "testdata/noreturn/returns.c", "testdata/noreturn/back.c")
}
