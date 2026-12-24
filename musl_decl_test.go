package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// muslDeclRunTests cover declarations. They are compiled, linked against the
// libc archive and run; the expected output in testdata/<name>.want was
// produced by gcc from the same source.
var muslDeclRunTests = []string{
	"decl_specifiers",
	"decl_members",
	"decl_params",
	"decl_lists",
	"decl_typedefs",
	"decl_arrays",
	"decl_layout",
	"decl_vla",
	"vla_release",
	"attr_typedef_align",
	"typeof_sizeof",
	"decl_merge",
	"storage_register",
	"stmt_scopes",
	"generic_select",
	"longlong_type",
	"proto_scope",
	"cond_one_void",
	"param_bounds",
	"flex_init",
	"distinct_ptr_cmp",
	"noreturn_extension",
	"volatile_values",
	"decl_bound",
	"decl_inline",
	"enum_type",
}

func TestMuslDeclRun(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)
	for _, name := range muslDeclRunTests {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/" + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			obj, bin := filepath.Join(dir, "t.o"), filepath.Join(dir, "t")
			if err := compileObjPath("testdata/"+name+".c", obj, nil); err != nil {
				t.Fatalf("compile: %v", err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatalf("link: %v", err)
			}
			out, err := progCmd(bin).Output()
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					t.Fatalf("run failed (exit %d), stdout:\n%s", ee.ExitCode(), out)
				}
				t.Fatalf("run: %v", err)
			}
			if string(out) != string(want) {
				t.Errorf("output mismatch:\n--- got\n%s--- want (gcc)\n%s", out, want)
			}
		})
	}
}

// TestDeclLinkage compares the symbols of testdata/decl_linkage.c with those of
// gcc -O0: every global or weak symbol, and every object with its size. inline
// means something else in C90.
func TestDeclLinkage(t *testing.T) {
	defer func() { cStd, gnu89Inline = gnu17, false }()
	for _, std := range []string{"gnu17", "gnu89", "gnu99 -fgnu89-inline"} {
		std, opt, _ := strings.Cut(std, " ")
		gnu89Inline = opt != ""
		wantStd := std
		if gnu89Inline {
			wantStd = "gnu89"
		}
		want, err := os.ReadFile("testdata/decl_linkage." + wantStd + ".want")
		if err != nil {
			t.Fatal(err)
		}
		if cStd, err = parseCStandard(std); err != nil {
			t.Fatal(err)
		}
		obj := filepath.Join(t.TempDir(), "t.o")
		if err := compileObjPath("testdata/decl_linkage.c", obj, nil); err != nil {
			t.Fatal(err)
		}
		f, err := elf.Open(obj)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		syms, err := f.Symbols()
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, s := range syms {
			bind, typ := elf.ST_BIND(s.Info), elf.ST_TYPE(s.Info)
			if s.Name == "" || bind == elf.STB_LOCAL && typ != elf.STT_OBJECT {
				continue
			}
			what := "function"
			switch {
			case s.Section == elf.SHN_UNDEF:
				what = "undefined"
			case typ == elf.STT_OBJECT:
				what = fmt.Sprint("object ", s.Size)
			}
			lines = append(lines, fmt.Sprintln(s.Name, strings.TrimPrefix(bind.String(), "STB_"), what))
		}
		sort.Strings(lines)
		if got := strings.Join(lines, ""); got != string(want) {
			t.Errorf("-std=%s %s:\n--- got\n%s--- want (gcc)\n%s", std, opt, got, want)
		}
	}
}

// compileDiags compiles src and returns everything the compiler reported, or
// "" if it was accepted.
func compileDiags(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "t.c")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	// Syntax errors go to stderr as they are found.
	log, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	saved := os.Stderr
	os.Stderr = log
	cerr := compileObjPath(file, filepath.Join(dir, "t.o"), nil)
	os.Stderr = saved
	if cerr == nil {
		return ""
	}
	diags, err := os.ReadFile(log.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(diags) + cerr.Error()
}

type rejectedProgram struct{ src, want string }

func checkRejected(t *testing.T, programs []rejectedProgram) {
	t.Helper()
	for _, p := range programs {
		got := compileDiags(t, p.src)
		if got == "" {
			t.Errorf("accepted: %s", p.src)
		} else if !strings.Contains(got, p.want) {
			t.Errorf("%s\ngot  %s\nwant %s", p.src, got, p.want)
		}
	}
}

func checkAccepted(t *testing.T, programs []string) {
	t.Helper()
	for _, src := range programs {
		if got := compileDiags(t, src); got != "" {
			t.Errorf("rejected: %s\n%s", src, got)
		}
	}
}

// TestMuslDeclErrors: gcc -std=c11 -pedantic-errors rejects each of these.
func TestMuslDeclErrors(t *testing.T) {
	checkRejected(t, []rejectedProgram{
		// array bounds
		{"int a[-1];", "size of array 'a' is negative"},
		{"typedef char check[sizeof(int) == 5 ? 1 : -1];", "size of array 'check' is negative"},
		{"struct s { int a[1-2]; };", "size of array 'a' is negative"},
		{"int f(void) { return sizeof(int[-2]); }", "size of array type name is negative"},
		{"int a[2][];", "elements of incomplete type"},
		{"int f(int a[][]);", "elements of incomplete type"},
		{"int a[static 3];", "outside a parameter"},
		{"int g(int n) { int a[n] = {1}; return 0; }", "cannot be initialized"},
		{"int g(int n) { static int a[n]; return 0; }", "is not constant"},
		{"int g(int n) { extern int (*p)[n]; return 0; }", "is not constant"},
		{"int n; int (*p)[n];", "known only at run time"},
		{"int g(int n) { int a[n][]; return 0; }", "elements of incomplete type"},
		{"int g(int n) { int a[][n] = {1}; return 0; }", "array type has no known size"},
		{"int g(int n) { int a[*]; return 0; }", "outside a parameter"},
		{"int g(int n) { goto l; int a[n]; l: return 0; }", "into the scope of a variable length array"},
		{"int g(int n) { { int a[n]; goto l; } { int b[n]; l:; } return 0; }", "into the scope of a variable length array"},
		{"int g(int n) { goto l; int (*a)[n]; l: return 0; }", "into the scope of a variable length array"},
		{"int g(int n) { switch (n) { int a[n]; case 1: return 0; } return 1; }", "into the scope of a variable length array"},
		// members
		{"struct s { char a; int a; };", "duplicate member 'a'"},
		{"struct s { int x, *x; };", "duplicate member 'x'"},
		{"struct s { int x; union { int y; int x; }; };", "duplicate member 'x'"},
		{"union u { int a; struct { int b, a; }; };", "duplicate member 'a'"},
		{"struct s { int a[]; int b; };", "not at the end"},
		{"struct s { int a[]; };", "without other members"},
		{"struct s { int f(int); };", "it is a function type"},
		{"struct s { int b : 33; };", "exceeds its type"},
		{"struct s { int b : -1; };", "negative width"},
		{"struct s { int b : 0; };", "zero width"},
		{"struct s { float b : 3; };", "invalid type"},
		{"struct s { int x; }; struct s { int y; };", "redefinition of struct or union 's'"},
		// incomplete types
		{"struct s; struct t { struct s m; };", "member 'm' has incomplete type"},
		{"struct t { struct t m; };", "member 'm' has incomplete type"},
		{"struct s { void v; };", "it is void"},
		{"struct s; struct s v;", "variable 'v' has incomplete type"},
		{"struct s; int g(void) { struct s x; return 0; }", "variable 'x' has incomplete type"},
		{"struct s; int g(void) { return sizeof(struct s); }", "sizeof of an incomplete type"},
		{"struct s; extern struct s v[2];", "elements of incomplete type"},
		{"struct s; int f(struct s x) { return 0; }", "parameter 'x' has incomplete type"},
		{"struct s; struct s f(void) { }", "returns an incomplete type"},
		{"int g(void) { int a[]; return 0; }", "the array size is missing"},
		{"void v;", "it is void"},
		// derivations
		{"int f(void)[3];", "function returning a function or an array"},
		{"int f(void)(int);", "function returning a function or an array"},
		{"int a[3](void);", "array of functions"},
		{"int f(void, int);", "parameter has type void"},
		{"int (*p)(int) { return 0; }", "not declared as a function"},
		{"typedef int f_t(void); f_t f { return 0; }", "not declared as a function"},
		// specifiers
		{"long char c;", "invalid combination"},
		{"unsigned signed x;", "invalid combination"},
		{"short long x;", "invalid combination"},
		{"long long long x;", "invalid combination"},
		{"int int x;", "invalid combination"},
		{"unsigned float x;", "invalid combination"},
		{"long float x;", "invalid combination"},
		{"signed double x;", "invalid combination"},
		{"int struct s { int x; } v;", "two or more data types"},
		{"int f(static int x);", "storage class specified for a parameter"},
		{"foo_t *g(void);", "syntax error"},
		// typedefs
		{"typedef int t = 3;", "typedef 't' is initialized"},
		{"typedef int t; typedef long t;", "conflicting types for typedef 't'"},
		{"typedef int t; long t;", "different kind of symbol"},
		{"enum { A,, B };", "syntax error"},
	})
}

// TestMuslDeclAccepted: valid programs that are easily taken for one of the
// above, or where a typedef name is hidden by the name being declared.
func TestMuslDeclAccepted(t *testing.T) {
	checkAccepted(t, []string{
		"struct s; struct s v; struct s { int x; };",
		// A declaration without a type specifier is an int: gcc 13 accepts it
		// with "warning: type defaults to 'int' in declaration of 'x'", and
		// rejects it only with -pedantic-errors (TestImplicitInt has the modes).
		"static x;",
		"struct s; extern struct s v; int f(struct s); struct s g(void); int h(struct s *p) { return p == 0; }",
		"int a[]; extern int x[]; int x[3]; int f(void) { return sizeof x; }",
		"int a[][2] = {{1}, {2}};",
		"struct t { struct t *m; } v;",
		"struct s { int : 0; int c;; };",
		"struct s { int a; _Static_assert(1, \"x\"); };",
		"struct s { struct t { int x; } a; }; struct t v;",
		"int f(int a[static 3], int b[const], int n, int c[n], int d[*]);",
		"typedef struct a *t; struct a { int x; }; typedef struct a *t;",
		"typedef int T; int f(T T) { return T; }",
		"typedef int T; int f(T (T)) { return 1; }",
		"typedef int T; int f(int (T)); int g(void) { return f(0); }",
		"typedef int T; struct s { T T; }; int f(struct s *s) { return s->T; }",
		"typedef int T; T (f)(T a) { return a; }",
		"typedef int T; int f(void) { unsigned T = 3; { typedef char T; T c = 1; return c; } }",
		"int f(void) { typedef int T; T (*p) = 0; T (q) = 3; return p == 0 ? q : 0; }",
		"int (*f(int a, ...))(char, ...);",
		"int g(int n) { static int (*p)[n]; int (*q)[3] = 0; return p == q; }",
		"int g(int n) { return _Alignof(int [n]); }",
		"int f(), g(void); int g(void) { return f(1, 2); } int f(int a, int b) { return a + b; }",
		"struct s { int n; } __attribute__((packed)) a, b;",
		"struct s; struct s { __const__ int a; } __attribute__((__aligned__(8))) const x[2];",
		"typedef struct __file __FILE; typedef struct __file FILE; typedef __FILE FILE;",
		"static __attribute__((aligned(8))) const char c[3]; int a __attribute__((aligned(16))), b;",
		"int f(void) { return _Generic((char *)0, char *: 1, int: 2, default: 3); }",
		// A type may be defined anywhere in an expression or statement.
		"int f(int n) { if (n) return sizeof(struct { int a, b; }); else return ((struct { int a; }){7}).a; }",
		"int f(void) { for (struct { int i; } s = {0}; s.i < 3; s.i++) ; return 0; }",
		"int f(int n) { switch (n) { case sizeof(struct { int i; }): ; } return 0; }",
		"int f(int n) { switch (n) { case 1: { enum { Q = 4 } q = Q; return q; } default: return sizeof(enum { R = 2 }) + R; } }",
	})
}

// TestStructAndVoidValues: a struct or void value is not converted to a scalar
// or to another struct type. gcc rejects each program of the first list.
func TestStructAndVoidValues(t *testing.T) {
	const decls = "struct s { int x; } v; struct t { int x; } w; union u { int i; } u; void f(void); int g(int); int h(struct s);\n"
	var rejected []rejectedProgram
	for _, p := range []rejectedProgram{
		{"int a = v; return a;", "initializer of 'a'"},
		{"int *a = v; return *a;", "initializer of 'a'"},
		{"int a = u; return a;", "initializer of 'a'"},
		{"int a[1] = {v}; return a[0];", "scalar initialized from a struct"},
		{"struct t a = v; return a.x;", "struct 'a' cannot have"},
		{"int a; a = v; return a;", "assignment"},
		{"v = w; return 0;", "different struct type"},
		{"v = 3; return 0;", "non-struct value to a struct"},
		{"return v;", "return value"},
		{"return g(v);", "argument 1"},
		{"return h(3);", "argument 1"},
		{"return h(w);", "argument 1"},
		{"int (*p)(int) = g; return p(v);", "argument 1"},
		{"return (int)v;", "operand of a cast"},
		{"return v + 1;", "operand of +"},
		{"return -v;", "operand of -"},
		{"return !v;", "operand of !"},
		{"return v && 1;", "operand of &&"},
		{"return v == v;", "operand of =="},
		{"v++; return 0;", "operand of ++"},
		{"int a = 0; a += v; return a;", "operand of +="},
		{"if (v) return 1; return 0;", "controlling expression"},
		{"while (v) ; return 0;", "controlling expression"},
		{"do ; while (v); return 0;", "controlling expression"},
		{"for (; v; ) ; return 0;", "controlling expression"},
		{"switch (v) { default: return 0; }", "controlling expression"},
		{"return v ? 1 : 2;", "condition"},
		{"int a = f(); return a;", "void cannot be converted"},
		{"int a; a = f(); return a;", "void cannot be converted"},
		{"return g(f());", "void cannot be converted"},
		{"return f() + 1;", "is void"},
		{"if (f()) return 1; return 0;", "is void"},
		{"return f();", "void cannot be converted"},
	} {
		rejected = append(rejected, rejectedProgram{decls + "int k(void) { " + p.src + " }", p.want})
	}
	rejected = append(rejected, rejectedProgram{decls + "struct s k(void) { return 1; }", "return value"})
	checkRejected(t, rejected)

	var accepted []string
	for _, body := range []string{
		"struct s a = v, b; b = a = v; return h(b) + h((v, a));",
		"(void)v; (void)f(); f(); v; return 0;",
		"int c = 1; c ? f() : (void)0; for (f(); c; f()) c = 0; return c;",
		"struct s a = g(1) ? v : v; return (f(), a).x;",
		"struct s *p = &v; return (*p).x + p[0].x + h(*p) + sizeof v;",
		"int (*p)(struct s) = h; return p(v) + (*p)(v);",
	} {
		accepted = append(accepted, decls+"int k(void) { "+body+" }")
	}
	accepted = append(accepted, decls+"void k(void) { return f(); }", decls+"struct s k(void) { return v; }")
	checkAccepted(t, accepted)
}

// TestImplicitFunctionDeclaration: C99 removed it. gcc -std=c99 -pedantic-errors
// rejects these; without -pedantic-errors gcc 13 declares the function, with a
// warning (TestImplicitFunctions has every mode).
func TestImplicitFunctionDeclaration(t *testing.T) {
	undeclared := []rejectedProgram{
		{"int g(void) { return undeclared(3); }", "implicit declaration of function 'undeclared'"},
		{"int g(void) { return later(); } int later(void) { return 1; }", "implicit declaration of function 'later'"},
	}
	pedanticErrors = true
	checkRejected(t, undeclared)
	pedanticErrors = false
	for _, p := range undeclared {
		diags, err := quietly(t, func() error { return compileSource(t, p.src) })
		if err != nil || !strings.Contains(diags, "warning: "+p.want) {
			t.Errorf("%s\ngot  %s%v\nwant a warning: %s", p.src, diags, err, p.want)
		}
	}
	checkAccepted(t, []string{
		"int later(); int g(void) { return later(3); }",
		"int g(void) { int later(int); return later(3); }",
		"int g(void) { char *p = __builtin_alloca(4); return __builtin_ffsl(8) + __builtin_ffs(p[0]); }",
	})
	permissive = true
	defer func() { permissive = false }()
	checkAccepted(t, []string{"int g(void) { return undeclared(3); }"})
}
