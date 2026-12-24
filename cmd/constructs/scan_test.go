package main

import (
	"reflect"
	"sort"
	"testing"
)

// names returns the constructs found in src, each once, sorted.
func names(src string) []string {
	toks, _ := tokenize([]byte(src))
	seen := map[string]bool{}
	var out []string
	for _, u := range scan(toks) {
		if !seen[u.name] {
			seen[u.name] = true
			out = append(out, u.name)
		}
	}
	sort.Strings(out)
	return out
}

func TestScan(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want []string
	}{
		{"int f(int a) { return a + 1; }", nil},
		{`char *s = "static const __attribute__((weak)) _Atomic"; int c = 'x';`, nil},

		// Attributes: one row for each name, with and without underscores;
		// the argument is part of the row where it changes the meaning.
		{"int f(void) __attribute__((__noreturn__, weak));",
			[]string{"__attribute__((noreturn))", "__attribute__((weak))"}},
		{`__attribute__((__visibility__("hidden"))) int v; int w __attribute__((visibility("default")));`,
			[]string{`__attribute__((visibility("default")))`, `__attribute__((visibility("hidden")))`}},
		{`int x __attribute__((aligned(16), section(".data.x"))); typedef int T __attribute__((__mode__(__DI__)));`,
			[]string{"__attribute__((aligned(...)))", "__attribute__((mode(DI)))", "__attribute__((section(...)))", "typedef"}},
		{"int printf(const char *, ...) __attribute__((format(printf, 1, 2)));",
			[]string{"__attribute__((format(printf)))", "const"}},
		{"struct __attribute__((packed)) s { char c; int i; };", []string{"__attribute__((packed))"}},
		{"__attribute__(()) int v;", nil},

		// Storage classes, by the place they stand in.
		{"static int a; extern int b; _Thread_local int c; __thread int d;",
			[]string{"_Thread_local at file scope", "extern at file scope", "static at file scope"}},
		{"int f(register int a) { static int s; extern int e; register int r = a; auto int n = r; return s + e + n; }",
			[]string{"auto in a block", "extern in a block", "register in a block", "register parameter", "static in a block"}},
		{"int f(int a) __attribute__((noinline)) { static int s; return s; }",
			[]string{"__attribute__((noinline))", "static in a block"}},
		{"struct s { int a; } v = { 1 }; static int g(void) { return 0; } extern int h;",
			[]string{"extern at file scope", "static at file scope"}},
		{"int f(void) { for (;;) { static int k; k++; } } static int after;",
			[]string{"static at file scope", "static in a block"}},

		// inline, with the specifier that decides what it means.
		{"static inline int f(void) { return 0; } inline static int g(void) { return 0; }",
			[]string{"static at file scope", "static inline"}},
		{"extern __inline__ int f(void) { return 0; }", []string{"extern at file scope", "extern inline"}},
		{"__inline int f(void) { return 0; }", []string{"inline"}},

		// Qualifiers and their other spellings.
		{"__const char *p; int *__restrict q; __volatile__ int v;", []string{"const", "restrict", "volatile"}},
		{"void f(int a[static 3], int b[const restrict], int c[*], int d[2]);",
			[]string{"[*]", "[const]", "[restrict]", "[static]", "const", "restrict"}},
		{"int a[3]; int f(int *p) { return p[0] * a[1]; }", nil},

		{"_Atomic int a; _Atomic(int) b;", []string{"_Atomic", "_Atomic(type)"}},
		{"typedef unsigned long T; _Alignas(16) int a; _Alignas(T) char b; _Alignas(double) char c;",
			[]string{"_Alignas(constant)", "_Alignas(type)", "typedef"}},
		{`_Static_assert(sizeof(int) == 4, "int"); int g = _Generic(1, int: 2, default: 3);`,
			[]string{"_Generic", "_Static_assert"}},
		{"_Noreturn void f(void); __extension__ long long v; __typeof__(v) w; int n = __alignof__(v);",
			[]string{"_Alignof", "_Noreturn", "__extension__", "typeof"}},

		// asm in its four places.
		{`int v __asm__("w"); int f(void) __asm("g");`, []string{`asm("name") on a declaration`}},
		{`long f(long n) { register long x8 __asm__("x8") = n; __asm__ __volatile__("svc 0" : "=r"(x8)); asm("nop"); return x8; }`,
			[]string{"asm statement", "asm statement volatile", "register ... asm(\"reg\")", "register in a block"}},
		{`__asm__(".text\n.global _start\n");`, []string{"asm at file scope"}},
		{`int f(int a) { if (a) __asm__("nop"); else __asm__("nop"); return a; }`, []string{"asm statement"}},

		{"int f(int a) { return __builtin_expect(a, 0) + __sync_fetch_and_add(&a, 1) + __atomic_load_n(&a, 5); }",
			[]string{"__atomic_load_n", "__builtin_expect", "__sync_fetch_and_add"}},
		{"double _Complex z; double r = __real__ z; __int128 w;", []string{"_Complex", "__int128", "__real__"}},
	} {
		if got := names(tc.src); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s\n got %q\nwant %q", tc.src, got, tc.want)
		}
	}
}

// The uses name the file and line the line markers give.
func TestScanPlaces(t *testing.T) {
	src := "# 1 \"a.c\"\nint a;\n# 1 \"inc/b.h\" 1\n\nstatic int b;\n#pragma weak b\nextern int c\n  __attribute__((weak));\n# 3 \"a.c\" 2\nvolatile int d;\n"
	toks, files := tokenize([]byte(src))
	if want := []string{"a.c", "inc/b.h"}; !reflect.DeepEqual(files, want) {
		t.Errorf("files %q, want %q", files, want)
	}
	want := []use{
		{"static at file scope", "inc/b.h", 2},
		{"extern at file scope", "inc/b.h", 4},
		{"__attribute__((weak))", "inc/b.h", 5},
		{"volatile", "a.c", 3},
	}
	if got := scan(toks); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestPragmas(t *testing.T) {
	src := "#pragma STDC FENV_ACCESS ON\n/* #pragma no */\n  #  pragma weak f\n// #pragma no\n" +
		"#pragma GCC diagnostic push\n#pragma pack(push, 1)\n#pragma once\nint x = \"s\"; _Pragma(\"omp parallel for\")\n"
	want := []use{
		{"#pragma STDC FENV_ACCESS", "f.c", 1},
		{"#pragma weak", "f.c", 3},
		{"#pragma GCC diagnostic", "f.c", 5},
		{"#pragma pack", "f.c", 6},
		{"#pragma once", "f.c", 7},
		{"_Pragma omp", "f.c", 8},
	}
	if got := pragmas("f.c", []byte(src)); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}
