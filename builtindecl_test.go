package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// builtinDeclCases are translation units that declare, define or call gcc's
// library builtins, each with the warnings of -Wbuiltin-declaration-mismatch
// that gcc 13 on this host gives it, in gcc's words and separated by "|":
// none where the declaration is the built-in function to gcc, although its
// type may not be compatible with the library's.
var builtinDeclCases = []struct{ src, want string }{
	{"int f(void) { return abs(1, 2, 3); }", "too many arguments to built-in function 'abs' expecting 1"},
	{"int f(void) { return abs(); }", "too few arguments to built-in function 'abs' expecting 1"},
	{"int f(void) { return strlen(\"a\", 2) != 0; }", "incompatible implicit declaration of built-in function 'strlen'"},
	{"int f(void) { return strlen() != 0; }", "incompatible implicit declaration of built-in function 'strlen'"},
	{"int f(void) { return strlen(5) != 0; }", "incompatible implicit declaration of built-in function 'strlen'"},
	{"int f(char *p) { return abs(p); }", ""},
	{"int abs(); int f(void) { return abs(1, 2, 3); }", "too many arguments to built-in function 'abs' expecting 1"},
	{"int abs(int); int f(void) { return abs(1, 2, 3); }", ""},
	{"int malloc(int);", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"char *malloc(unsigned long);", ""},
	{"void *malloc(unsigned);", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"void *malloc(long);", ""},
	{"void *malloc();", ""},
	{"int malloc();", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"void *malloc(unsigned long, int);", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"double abs(double);", "conflicting types for built-in function 'abs'; expected 'int(int)'"},
	{"long strlen(const char *);", ""},
	{"int strlen(const char *);", "conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"unsigned long strlen(char *);", ""},
	{"unsigned long strlen(const void *);", "conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"unsigned long strlen(const unsigned char *);", "conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"int printf(char *, ...);", ""},
	{"int printf(const char *);", "conflicting types for built-in function 'printf'; expected 'int(const char *, ...)'"},
	{"int printf();", "conflicting types for built-in function 'printf'; expected 'int(const char *, ...)'"},
	{"void exit();", ""},
	{"int exit(int);", "conflicting types for built-in function 'exit'; expected 'void(int)'"},
	{"void exit(long);", "conflicting types for built-in function 'exit'; expected 'void(int)'"},
	{"static int abs(int x) { return x; }", ""},
	{"int f(void) { extern int malloc(int); return malloc(1); }", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"int f(void) { int malloc(int); return 0; } void *malloc(unsigned long);", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"void *malloc(unsigned long); int malloc(int);", ""},
	{"int malloc(int); int malloc(int); void *g(void) { return malloc(1); }", "conflicting types for built-in function 'malloc'; expected 'void *(long unsigned int)'"},
	{"float sqrt(float);", "conflicting types for built-in function 'sqrt'; expected 'double(double)'"},
	{"double sqrt(double, double);", "conflicting types for built-in function 'sqrt'; expected 'double(double)'"},
	{"int memcpy;", "built-in function 'memcpy' declared as non-function"},
	{"typedef int malloc;", ""},
	{"int f(int malloc) { return malloc; }", ""},
	{"void *memcpy(void *, const void *, int);", "conflicting types for built-in function 'memcpy'; expected 'void *(void *, const void *, long unsigned int)'"},
	{"void *memcpy(char *, const char *, unsigned long);", "conflicting types for built-in function 'memcpy'; expected 'void *(void *, const void *, long unsigned int)'"},
	{"int fputs(const char *, int *);", ""},
	{"struct F; int fputs(const char *, struct F *);", ""},
	{"int f(void) { malloc(4); return 0; }", "incompatible implicit declaration of built-in function 'malloc'"},
	{"int f(void) { free(0); calloc(1, 1); realloc(0, 1); alloca(4); fflush(0); return 0; }", "incompatible implicit declaration of built-in function 'free'|incompatible implicit declaration of built-in function 'calloc'|incompatible implicit declaration of built-in function 'realloc'|incompatible implicit declaration of built-in function 'alloca'"},
	{"void *alloca(int);", "conflicting types for built-in function 'alloca'; expected 'void *(long unsigned int)'"},
	{"int isalpha(char);", "conflicting types for built-in function 'isalpha'; expected 'int(int)'"},
	{"int __builtin_abs(int);", ""},
	{"double fabs(float);", "conflicting types for built-in function 'fabs'; expected 'double(double)'"},
	{"void abort(int);", "conflicting types for built-in function 'abort'; expected 'void(void)'"},
	{"int abort(void);", "conflicting types for built-in function 'abort'; expected 'void(void)'"},
	{"char *strchr(char *, int);", ""},
	{"const char *strchr(const char *, int);", ""},
	{"void *calloc(unsigned, unsigned);", "conflicting types for built-in function 'calloc'; expected 'void *(long unsigned int,  long unsigned int)'"},
	{"int puts(char *);", ""},
	{"int toupper(char);", "conflicting types for built-in function 'toupper'; expected 'int(int)'"},
	{"int fputs(const char *, char *);", ""},
	{"int fputs(const char *, void *);", ""},
	{"int fputs(const char *, const void *);", ""},
	{"int fputs(const char *, double *);", ""},
	{"int fputs(const char *, void (*)(void));", "conflicting types for built-in function 'fputs'; expected 'int(const char *, void *)'"},
	{"int fputs(const char *, int **);", ""},
	{"int fputs(const char *, long);", "conflicting types for built-in function 'fputs'; expected 'int(const char *, void *)'"},
	{"union U; int fputs(const char *, union U *);", ""},
	{"enum E { A }; int fputs(const char *, enum E *);", ""},
	{"struct S; void *memcpy(struct S *, const void *, unsigned long);", "conflicting types for built-in function 'memcpy'; expected 'void *(void *, const void *, long unsigned int)'"},
	{"void *memcpy(int *, const void *, unsigned long);", "conflicting types for built-in function 'memcpy'; expected 'void *(void *, const void *, long unsigned int)'"},
	{"void *memcpy(void *, void *, unsigned long);", ""},
	{"void *memcpy(void *, const void *, long);", ""},
	{"char *memcpy(void *, const void *, unsigned long);", ""},
	{"struct S; struct S *memcpy(void *, const void *, unsigned long);", ""},
	{"struct tm; unsigned long strftime(char *, unsigned long, const char *, const struct tm *);", ""},
	{"struct tm; unsigned long strftime(char *, unsigned long, const char *, struct tm *);", ""},
	{"unsigned long strftime(char *, unsigned long, const char *, const int *);", ""},
	{"unsigned long strftime(char *, unsigned long, const char *, const void *);", ""},
	{"struct X; unsigned long strftime(char *, unsigned long, const char *, const struct X *);", ""},
	{"int fegetenv(int *);", ""},
	{"struct E; int fegetenv(struct E *);", ""},
	{"int fesetenv(const int *);", ""},
	{"int fesetenv(int *);", ""},
	{"int fprintf(int *, const char *, ...);", ""},
	{"int fprintf(char *, const char *, ...);", ""},
	{"unsigned long fwrite(const void *, unsigned long, unsigned long, int *);", ""},
	{"unsigned long fwrite(const char *, unsigned long, unsigned long, void *);", "conflicting types for built-in function 'fwrite'; expected 'long unsigned int(const void *, long unsigned int,  long unsigned int,  void *)'"},
	{"int puts(const void *);", "conflicting types for built-in function 'puts'; expected 'int(const char *)'"},
	{"int puts(const unsigned char *);", "conflicting types for built-in function 'puts'; expected 'int(const char *)'"},
	{"int puts(const signed char *);", "conflicting types for built-in function 'puts'; expected 'int(const char *)'"},
	{"unsigned long strlen(const signed char *);", "conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"void free(char *);", "conflicting types for built-in function 'free'; expected 'void(void *)'"},
	{"void free(const void *);", ""},
	{"void *realloc(char *, unsigned long);", "conflicting types for built-in function 'realloc'; expected 'void *(void *, long unsigned int)'"},
	{"int memcmp(const char *, const char *, unsigned long);", "conflicting types for built-in function 'memcmp'; expected 'int(const void *, const void *, long unsigned int)'"},
	{"void *memset(void *, int, unsigned);", "conflicting types for built-in function 'memset'; expected 'void *(void *, int,  long unsigned int)'"},
	{"void *memset(void *, unsigned, unsigned long);", ""},
	{"void *memset(void *, char, unsigned long);", "conflicting types for built-in function 'memset'; expected 'void *(void *, int,  long unsigned int)'"},
	{"void *memset(void *, long, unsigned long);", "conflicting types for built-in function 'memset'; expected 'void *(void *, int,  long unsigned int)'"},
	{"double frexp(double, unsigned *);", "conflicting types for built-in function 'frexp'; expected 'double(double,  int *)'"},
	{"double frexp(double, long *);", "conflicting types for built-in function 'frexp'; expected 'double(double,  int *)'"},
	{"double modf(double, float *);", "conflicting types for built-in function 'modf'; expected 'double(double,  double *)'"},
	{"int vprintf(const char *, void *);", "conflicting types for built-in function 'vprintf'; expected 'int(const char *, __va_list)'"},
	{"int vprintf(const char *, char *);", "conflicting types for built-in function 'vprintf'; expected 'int(const char *, __va_list)'"},
	{"int vprintf(const char *, __builtin_va_list);", ""},
	{"int vprintf(const char *, int);", "conflicting types for built-in function 'vprintf'; expected 'int(const char *, __va_list)'"},
	{"int f(void) { int memcpy = 1; return memcpy; }", ""},
	{"extern int memcpy;", "built-in function 'memcpy' declared as non-function"},
	{"static int memcpy;", ""},
	{"int memcpy = 3;", "built-in function 'memcpy' declared as non-function"},
	{"int f(void) { extern int memcpy; return memcpy; }", "built-in function 'memcpy' declared as non-function"},
	{"int f(void) { static int malloc; return malloc; }", ""},
	{"struct malloc { int x; }; enum { abs = 3 };", ""},
	{"static int abs(double x) { return 1; }", "conflicting types for built-in function 'abs'; expected 'int(int)'"},
	{"static double abs(double);  double f(void) { return abs(1.0); } static double abs(double x) { return x; }", "conflicting types for built-in function 'abs'; expected 'int(int)'"},
	{"static void *malloc(unsigned long n) { return 0; }", ""},
	{"int f(void) { int strlen(int); return strlen(1); }", "conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"int f(void) { int strlen(); return strlen(\"a\"); }", "conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"int f(void) { int abs(double); { int abs(double); } return 0; } int abs(double);", "conflicting types for built-in function 'abs'; expected 'int(int)'"},
	{"int g(void) { return strlen(\"a\") != 0; } int strlen(const char *);", "incompatible implicit declaration of built-in function 'strlen'|conflicting types for built-in function 'strlen'; expected 'long unsigned int(const char *)'"},
	{"int g(void) { return abs(1); } double abs(double);", "conflicting types for built-in function 'abs'; expected 'int(int)'"},
	{"int g(void) { return abs(1); } int abs(int);", ""},
	{"int g(void) { return strlen(\"a\") != 0; } unsigned long strlen(const char *);", "incompatible implicit declaration of built-in function 'strlen'"},
	{"__typeof__(sizeof 0) strlen(const char *); void *memcpy(void *restrict, const void *restrict, __typeof__(sizeof 0));", ""},
	{"int printf(const char *restrict, ...); int sprintf(char *restrict, const char *restrict, ...);", ""},
	{"typedef struct F FILE; int fprintf(FILE *restrict, const char *restrict, ...); int fputs(const char *restrict, FILE *restrict);", ""},
	{"void abort(void) __attribute__((noreturn)); _Noreturn void exit(int);", ""},
	{"double sqrt(double); float sqrtf(float); long double sqrtl(long double); long double fabsl(long double);", ""},
	{"long long llabs(long long); long long imaxabs(long long); long labs(long);", ""},
	{"int isalpha(int); int toupper(int); int putchar(int); int puts(const char *);", ""},
	{"char *strchr(const char *, int); char *index(const char *, int); int ffs(int);", ""},
	{"void *alloca(unsigned long); void bzero(void *, unsigned long);", ""},
	{"int abs(int x) { return x < 0 ? -x : x; }", ""},
	{"double fabs(x) double x; { return x; }", ""},
	{"int abs(x) long x; { return x; }", ""},
	{"int f(void) { return isalpha('a', 2) + toupper(); }", "too many arguments to built-in function 'isalpha' expecting 1|too few arguments to built-in function 'toupper' expecting 1"},
	{"int f(void) { return puts(); }", "too few arguments to built-in function 'puts' expecting 1"},
	{"int f(void) { return putchar(1, 2) + putchar(1, 2); }", "too many arguments to built-in function 'putchar' expecting 1|too many arguments to built-in function 'putchar' expecting 1"},
	{"void f(void) { exit(); } void g(void) { abort(1); }", "incompatible implicit declaration of built-in function 'exit'|incompatible implicit declaration of built-in function 'abort'"},
	{"int toupper(); int f(void) { return toupper(1) + toupper(1, 2); }", "too many arguments to built-in function 'toupper' expecting 1"},
	{"extern int toupper(); int f(void) { { int toupper(); return toupper(1, 2); } }", "too many arguments to built-in function 'toupper' expecting 1"},
	{"void *f(void) { return alloca(4); }", "incompatible implicit declaration of built-in function 'alloca'"},
	{"void *f(void) { return alloca(4, 5); }", "incompatible implicit declaration of built-in function 'alloca'"},
	{"void *alloca(unsigned long); void *f(void) { return alloca(4); }", ""},
	{"void *alloca(int); void *f(void) { return alloca(4); }", "conflicting types for built-in function 'alloca'; expected 'void *(long unsigned int)'"},
	{"char *alloca(); void *f(void) { return alloca(4); }", "conflicting types for built-in function 'alloca'; expected 'void *(long unsigned int)'"},
}

// builtinMismatches returns the warnings about built-in functions in the
// output of gaston.
func builtinMismatches(stderr string) []string {
	var w []string
	for _, line := range strings.Split(stderr, "\n") {
		if _, msg, ok := strings.Cut(line, ": warning: "); ok && strings.Contains(msg, "built-in function") {
			w = append(w, msg)
		}
	}
	return w
}

var gccMismatch = regexp.MustCompile(`(?m)^[^:]*:\d+:\d+: warning: (.*) \[-Wbuiltin-declaration-mismatch\]$`)

// gccBuiltinMismatches returns the warnings of -Wbuiltin-declaration-mismatch
// that gcc gives src under the options opts, with plain quotes.
func gccBuiltinMismatches(t *testing.T, src string, opts ...string) []string {
	t.Helper()
	cmd := exec.Command("gcc", append(opts, "-fsyntax-only", "-x", "c", "-")...)
	cmd.Stdin = strings.NewReader(src + "\n")
	out, _ := cmd.CombinedOutput()
	var w []string
	for _, m := range gccMismatch.FindAllStringSubmatch(string(out), -1) {
		w = append(w, strings.NewReplacer("\u2018", "'", "\u2019", "'").Replace(m[1]))
	}
	return w
}

// TestBuiltinDeclarations: a declaration of the name of a library builtin
// that is not that function to gcc gets "conflicting types for built-in
// function", once; an object of the name "declared as non-function"; and a
// call through a declaration without a prototype "too many arguments to
// built-in function". The cases and their warnings are gcc's
// (GASTON_CHECK_GCC=1 compares them again).
func TestBuiltinDeclarations(t *testing.T) {
	warned := 0
	for _, tt := range builtinDeclCases {
		var want []string
		if tt.want != "" {
			want = strings.Split(tt.want, "|")
			warned++
		}
		_, stderr := compileWarnings(t, tt.src+"\n")
		if got := builtinMismatches(stderr); !slices.Equal(got, want) {
			t.Errorf("%s\n\tgot  %q\n\twant %q", tt.src, got, want)
		}
		if checkGcc() {
			if gcc := gccBuiltinMismatches(t, tt.src); !slices.Equal(gcc, want) {
				t.Errorf("%s\n\tgcc  %q\n\twant %q", tt.src, gcc, want)
			}
		}
	}
	if len(builtinDeclCases) < 140 || warned < 60 {
		t.Errorf("%d cases, %d with a warning", len(builtinDeclCases), warned)
	}
}

// TestBuiltinTypeNames: gaston spells the type of every library builtin, for
// "expected '...'", and with GASTON_CHECK_GCC=1 as gcc spells it: each name is
// declared with a type that is no built-in function's, in one file for gcc.
func TestBuiltinTypeNames(t *testing.T) {
	names := slices.Sorted(maps.Keys(libraryBuiltins()))
	want := map[string]string{}
	var src strings.Builder
	src.WriteString("struct other;\n")
	for _, name := range names {
		typ := gccFuncTypeName(libraryBuiltins()[name].Fn)
		if strings.HasPrefix(typ, "(") || strings.Contains(typ, "()") && !libraryBuiltins()[name].Fn.NoProto ||
			strings.Contains(typ, "(,") || strings.Contains(typ, ", ,") || strings.Contains(typ, ",  ,") || strings.HasSuffix(typ, ", )") {
			t.Errorf("%s: a type without a name in %q", name, typ)
		}
		want[name] = typ
		src.WriteString("struct other " + name + "(struct other, struct other, struct other, struct other, struct other, struct other);\n")
	}
	if len(names) != 450 {
		t.Errorf("%d library builtins", len(names))
	}
	for name, typ := range map[string]string{
		"malloc": "void *(long unsigned int)", "calloc": "void *(long unsigned int,  long unsigned int)",
		"memcpy": "void *(void *, const void *, long unsigned int)", "printf": "int(const char *, ...)",
		"abort": "void(void)", "llabs": "long long int(long long int)", "cabsl": "long double(_Complex long double)",
		"vprintf": "int(const char *, __va_list)", "frexpf": "float(float,  int *)", "isnan": "int()",
		"fwrite": "long unsigned int(const void *, long unsigned int,  long unsigned int,  void *)",
		"execv":  "int(const char *, char * const*)", "posix_memalign": "int(void **, long unsigned int,  long unsigned int)",
	} {
		if want[name] != typ {
			t.Errorf("%s is %q, want %q", name, want[name], typ)
		}
	}
	if !checkGcc() {
		return
	}
	expected := regexp.MustCompile(`^conflicting types for built-in function '(\w+)'; expected '(.*)'$`)
	seen := 0
	for _, w := range gccBuiltinMismatches(t, src.String()) {
		m := expected.FindStringSubmatch(w)
		if m == nil {
			t.Errorf("gcc: %s", w)
			continue
		}
		seen++
		if want[m[1]] != m[2] {
			t.Errorf("%s is %q, in gcc %q", m[1], want[m[1]], m[2])
		}
	}
	if seen != len(names) {
		t.Errorf("gcc names the type of %d of the %d functions", seen, len(names))
	}
}

// TestBuiltinCallsWithoutPrototype: a call with the wrong number of arguments
// through a declaration without a prototype is a call of the function, also
// of one that gaston expands otherwise, and what it refers to is what gcc's
// object refers to.
func TestBuiltinCallsWithoutPrototype(t *testing.T) {
	defer func(off bool, names map[string]bool) { noBuiltin, noBuiltinNames = off, names }(noBuiltin, noBuiltinNames)
	for _, tt := range []struct{ options, src, warning, symbols string }{
		{"", "int f(void) { return abs(1, 2, 3); }", "too many arguments to built-in function 'abs' expecting 1", "abs"},
		{"", "int f(void) { return abs(); }", "too few arguments to built-in function 'abs' expecting 1", "abs"},
		{"", "int abs(); int f(int n) { return abs(n, n); }", "too many arguments to built-in function 'abs' expecting 1", "abs"},
		{"", "int abs(); int f(int n) { return abs(n); }", "", ""},
		{"", "int f(int n) { return abs(n); }", "", ""},
		{"", "int f(void) { return putchar(1, 2); }", "too many arguments to built-in function 'putchar' expecting 1", "putchar"},
		{"", "int f(void) { return memcmp(\"a\", \"b\"); }", "too few arguments to built-in function 'memcmp' expecting 3", "memcmp"},
		{"", "int strcmp(); int f(void) { return strcmp(\"a\"); }", "too few arguments to built-in function 'strcmp' expecting 2", "strcmp"},
		{"", "void exit(); void f(void) { exit(1, 2); }", "too many arguments to built-in function 'exit' expecting 1", "exit"},
		{"", "int toupper(); int f(void) { return toupper(1) + toupper(1, 2); }", "too many arguments to built-in function 'toupper' expecting 1", "toupper"},
		// not the built-in function: no warning
		{"", "static int abs(); int f(void) { return abs(1, 2, 3); } static int abs(int a, int b, int c) { return a; }", "", ""},
		{"-fno-builtin", "int f(void) { return abs(1, 2, 3); }", "", "abs"},
		// a definition in the old style that is the first declaration: gcc discards the built-in function
		{"", "int abs(a) { return a; } int f(void) { return abs(1, 2, 3); }", "", ""},
		{"", "int abs() { return 1; } int f(void) { return abs(); }", "", ""},
		{"", "void *alloca(n) unsigned long n; { return 0; } void *f(void) { return alloca(1, 2); }", "", ""},
		// but not if the name was declared before
		{"", "int abs(); int abs(a) { return a; } int f(void) { return abs(1, 2, 3); }", "too many arguments to built-in function 'abs' expecting 1", ""},
		{"-fno-builtin-abs", "int abs(); int f(void) { return abs(1, 2, 3) + putchar(1, 2); }", "too many arguments to built-in function 'putchar' expecting 1", "abs putchar"},
		// alloca, which no library has: the operation by its name too
		{"", "void *f(void) { return alloca(4); }", "incompatible implicit declaration of built-in function 'alloca'", ""},
		{"", "void *alloca(unsigned long); void *f(void) { return alloca(4); }", "", ""},
		{"", "void *alloca(); void *f(unsigned long n) { return alloca(n); }", "", ""},
		{"", "char *alloca(long); void *f(void) { return alloca(4); }", "", ""},
		{"", "void *alloca(int); void *f(void) { return alloca(4); }", "conflicting types for built-in function 'alloca'; expected 'void *(long unsigned int)'", "alloca"},
		{"-fno-builtin", "void *alloca(unsigned long); void *f(void) { return alloca(4); }", "", "alloca"},
		{"-fno-builtin", "void *f(void) { return __builtin_alloca(4); }", "", ""},
	} {
		noBuiltin, noBuiltinNames = false, map[string]bool{}
		options := strings.Fields(tt.options)
		for _, o := range options {
			if !builtinOption(o[1:]) {
				t.Fatalf("%s is not an option about builtins", o)
			}
		}
		what := strings.TrimSpace(tt.options + " " + tt.src)
		var want []string
		if tt.warning != "" {
			want = []string{tt.warning}
		}
		var symbols []string
		stderr, _ := quietly(t, func() error { symbols = undefinedIn(t, what, tt.src+"\n"); return nil })
		slices.Sort(symbols)
		if got := builtinMismatches(stderr); !slices.Equal(got, want) || strings.Join(symbols, " ") != tt.symbols {
			t.Errorf("%s\n\tgot  %q, symbols %v\n\twant %q, symbols %s", what, got, symbols, want, tt.symbols)
		}
		if !checkGcc() {
			continue
		}
		dir := t.TempDir()
		srcFile, obj := filepath.Join(dir, "b.c"), filepath.Join(dir, "b.o")
		if err := os.WriteFile(srcFile, []byte(tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Without the stack protector, which this gcc gives a function that calls alloca.
		if out, err := exec.Command("gcc", append(options, "-w", "-O0", "-fno-stack-protector", "-c", "-o", obj, srcFile)...).CombinedOutput(); err != nil {
			t.Fatalf("gcc %s: %v\n%s", what, err, out)
		}
		ref := undefinedOf(t, obj)
		slices.Sort(ref)
		// gcc says "incompatible implicit declaration" at each call, and has more to say of the types of arguments.
		gcc := slices.Compact(gccBuiltinMismatches(t, tt.src, options...))
		if !slices.Equal(gcc, want) || strings.Join(ref, " ") != tt.symbols {
			t.Errorf("%s\n\tgcc  %q, symbols %v\n\twant %q, symbols %s", what, gcc, ref, want, tt.symbols)
		}
	}
}

// TestRuntimeNamesNotPredeclared: malloc, free, realloc, calloc, fflush and
// alloca are declared by a header or by the call, as any library function is:
// gaston used to declare them itself, so that "malloc(4)" without a header
// was silent and "int malloc(int);" was accepted without a word. The types
// that a call gives them are gcc's, and its two warnings.
func TestRuntimeNamesNotPredeclared(t *testing.T) {
	const implicit, incompatible = "implicit declaration of function '%s'", "incompatible implicit declaration of built-in function '%s'"
	for _, tt := range []struct {
		name, call, typ string
		builtin         bool
	}{
		{"malloc", "malloc(4)", "void *", true},
		{"calloc", "calloc(2, 4)", "void *", true},
		{"realloc", "realloc(0, 4)", "void *", true},
		{"alloca", "alloca(4)", "void *", true},
		{"free", "(free(0), 1)", "int", true},
		{"fflush", "fflush(0)", "int", false},
	} {
		src := "int f(void) { return _Generic(" + tt.call + ", " + tt.typ + ": 1); }"
		errText, warnings := compileWarnings(t, src+"\n")
		want := []string{fmt.Sprintf(implicit, tt.name)}
		if tt.builtin {
			want = append(want, fmt.Sprintf(incompatible, tt.name))
		}
		var got []string
		for _, line := range strings.Split(strings.TrimSpace(warnings), "\n") {
			_, msg, _ := strings.Cut(line, ": warning: ")
			got = append(got, msg)
		}
		if errText != "" || !slices.Equal(got, want) {
			t.Errorf("%s\n\tgot error %q, warnings %q\n\twant %q", src, errText, got, want)
		}
		if !checkGcc() {
			continue
		}
		cmd := exec.Command("gcc", "-fsyntax-only", "-x", "c", "-")
		cmd.Stdin = strings.NewReader(src + "\n")
		out, err := cmd.CombinedOutput()
		for _, w := range want {
			w = strings.NewReplacer("'"+tt.name+"'", "\u2018"+tt.name+"\u2019").Replace(w)
			if !strings.Contains(string(out), "warning: "+w) {
				t.Errorf("gcc %s: no %q in\n%s", src, w, out)
			}
		}
		if err != nil || strings.Count(string(out), "warning: ") != len(want) {
			t.Errorf("gcc %s: %v\n%s\tthe test expects %d warnings", src, err, out, len(want))
		}
	}
}

// TestBuiltinMismatchOptions: the three warnings are those of
// -Wbuiltin-declaration-mismatch, which is on by default; -fno-builtin and a
// standard that does not have the name leave nothing to mismatch. With
// GASTON_CHECK_GCC gcc must agree on whether each compiles and warns.
func TestBuiltinMismatchOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"decl.c":   "int malloc(int);\n",
		"object.c": "int memcpy;\n",
		"count.c":  "int abs(); int f(void) { return abs(1, 2, 3); }\n",
		"c99.c":    "int llabs(int); float sqrtf(double);\n",
	})
	for _, tt := range []struct {
		file, opts     string
		fails, warning bool
	}{
		{"decl.c", "", false, true}, {"object.c", "", false, true}, {"count.c", "", false, true},
		{"decl.c", "-w", false, false}, {"decl.c", "-Wno-builtin-declaration-mismatch", false, false},
		{"object.c", "-Wno-builtin-declaration-mismatch", false, false}, {"count.c", "-Wno-builtin-declaration-mismatch", false, false},
		{"decl.c", "-Werror", true, false}, {"decl.c", "-Werror=builtin-declaration-mismatch", true, false},
		{"count.c", "-Werror=builtin-declaration-mismatch", true, false}, {"object.c", "-Werror=builtin-declaration-mismatch", true, false},
		{"decl.c", "-Werror -Wno-error=builtin-declaration-mismatch", false, true},
		{"decl.c", "-fno-builtin", false, false}, {"decl.c", "-ffreestanding", false, false}, {"decl.c", "-fno-builtin-malloc", false, false},
		{"decl.c", "-fno-builtin-free", false, true}, {"count.c", "-fno-builtin", false, false}, {"object.c", "-fno-builtin", false, false},
		{"c99.c", "", false, true}, {"c99.c", "-std=c99", false, true}, {"c99.c", "-std=c89", false, false}, {"c99.c", "-std=gnu89", false, true},
		{"decl.c", "-pedantic-errors", false, true},
	} {
		args := append(strings.Fields(tt.opts), "-c", "-o", "/dev/null", tt.file)
		got := runIn(t, dir, bin, args...)
		if (got.status != 0) != tt.fails || strings.Contains(got.stderr, "warning:") != tt.warning {
			t.Errorf("%s %q: status %d, want failure %v, warning %v\n%s", tt.file, tt.opts, got.status, tt.fails, tt.warning, got.stderr)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status != 0) != tt.fails || strings.Contains(gcc.stderr, "warning:") != tt.warning {
				t.Errorf("%s %q: gcc: status %d, want failure %v, warning %v\n%s", tt.file, tt.opts, gcc.status, tt.fails, tt.warning, gcc.stderr)
			}
		}
	}
}
