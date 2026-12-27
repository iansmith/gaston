package main

import (
	"debug/elf"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// builtinCalls are the calls of the builtins whose arguments a signature does
// not describe.
var builtinCalls = map[string]string{
	"va_start": "__builtin_va_start(ap, n)",
	"va_end":   "__builtin_va_end(ap)",
	"va_copy":  "__builtin_va_copy(ap2, ap)",

	"constant_p":         "__builtin_constant_p(n)",
	"classify_type":      "__builtin_classify_type(n)",
	"choose_expr":        "__builtin_choose_expr(1, n, x)",
	"types_compatible_p": "__builtin_types_compatible_p(int, typeof(n))",
	"has_attribute":      "__builtin_has_attribute(n, aligned)",
	"offsetof":           "__builtin_offsetof(struct s, b)",
	"expect":             "__builtin_expect(n, 0)",

	"object_size":         "__builtin_object_size(p, 0)",
	"dynamic_object_size": "__builtin_dynamic_object_size(p, 0)",
	"copysignl":           "__builtin_copysignl(x, x)",
	"issignalingl":        "__builtin_issignalingl(x)",

	"add_overflow":   "__builtin_add_overflow(w, w, &w)",
	"sub_overflow":   "__builtin_sub_overflow(w, w, &w)",
	"mul_overflow":   "__builtin_mul_overflow(w, w, &w)",
	"return_address": "__builtin_return_address(0)",
	"frame_address":  "__builtin_frame_address(0)",
	"prefetch":       "__builtin_prefetch(p)",
	"fpclassify":     "__builtin_fpclassify(0, 1, 2, 3, 4, x)",
	"longjmp":        "__builtin_longjmp(p, 1)", // the second argument is the constant 1
}

// libraryCallsInBoth are the library functions that a program may call by
// their __builtin_ name with either C library: both must have them. The other
// functions of libraryDecls are in a library or not, as the functions that a
// program calls by their own names are (TestLibraryBuiltinCalls).
const libraryCallsInBoth = `abort exit _Exit malloc calloc realloc free
	memcpy memmove memset memchr memcmp strlen strdup strcmp strncmp strcpy strncpy strcat strncat
	strchr strrchr strstr printf fprintf sprintf snprintf puts putchar copysignf
	__clear_cache
	cabs cabsf cabsl cacos cacosf cacosl cacosh cacoshf cacoshl casin casinf casinl
	casinh casinhf casinhl catan catanf catanl catanh catanhf catanhl ccos ccosf ccosl
	ccosh ccoshf ccoshl cexp cexpf cexpl clog clogf clogl cpow cpowf cpowl cproj cprojf cprojl
	csin csinf csinl csinh csinhf csinhl csqrt csqrtf csqrtl ctan ctanf ctanl ctanh ctanhf ctanhl`

// allBuiltins maps every __builtin_ name the compiler knows, without the
// prefix, to a call of it; of the library functions, those of
// libraryCallsInBoth.
func allBuiltins(t *testing.T) map[string]string {
	t.Helper()
	calls := map[string]string{}
	add := func(name string, params []TypeKind) {
		name = strings.TrimPrefix(name, builtinPrefix)
		var args []string
		for _, k := range params {
			switch {
			case isFPType(k):
				args = append(args, "x")
			case isPtrType(k):
				args = append(args, "p")
			default:
				args = append(args, "n")
			}
		}
		calls[name] = builtinPrefix + name + "(" + strings.Join(args, ", ") + ")"
	}

	for _, name := range strings.Fields(libraryCallsInBoth) {
		sig := libraryBuiltin(name)
		if sig == nil {
			t.Fatalf("%s is not in libraryDecls", name)
		}
		add(name, sig.Params)
	}
	for name, sig := range newSymTable().funcs {
		if strings.HasPrefix(name, builtinPrefix) {
			add(name, sig.Params)
		}
	}
	for name := range classifyBuiltins() {
		add(name, []TypeKind{TypeDouble})
	}
	// The typed overflow builtins store through a pointer to their type.
	for name, o := range overflowBuiltins {
		if typeName, ok := map[TypeKind]string{
			TypeInt: "int", TypeUnsignedInt: "unsigned", TypeLong: "long", TypeUnsignedLong: "unsigned long",
		}[o.argType]; ok {
			if o.longLong {
				typeName += " long"
			}
			calls[name] = builtinPrefix + name + "(n, n, (" + typeName + " *)p)"
		}
	}
	for _, suffix := range []string{"", "f", "l"} {
		add("inf"+suffix, nil)
		add("huge_val"+suffix, nil)
		for _, nan := range []string{"nan", "nans"} {
			calls[nan+suffix] = builtinPrefix + nan + suffix + `("")`
		}
	}
	// The names that are macros of the predefined header.
	src, err := os.ReadFile("preproc.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`#define __builtin_(\w+)`).FindAllStringSubmatch(string(src), -1) {
		if _, ok := calls[m[1]]; !ok {
			calls[m[1]] = ""
		}
	}
	for name, call := range builtinCalls {
		calls[name] = call
	}
	for name, call := range calls {
		if call == "" {
			t.Errorf("__builtin_%s: add a call of it to builtinCalls", name)
		}
	}
	return calls
}

// undefinedSymbols compiles a function that makes one call and returns the
// symbols its object refers to and does not define.
func undefinedSymbols(t *testing.T, name, call string) []string {
	t.Helper()
	code := "struct s { char a; int b; };\n" +
		"void f(int n, ...) {\n" +
		"\tchar buf[64]; char *p = buf; double x = n; long w = n;\n" +
		"\t__builtin_va_list ap, ap2;\n" +
		"\t" + call + ";\n}\n"
	return undefinedIn(t, "__builtin_"+name+": "+call, code)
}

// undefinedIn compiles the translation unit code and returns the symbols its
// object refers to and does not define.
func undefinedIn(t *testing.T, what, code string) []string {
	t.Helper()
	dir := t.TempDir()
	src, obj := filepath.Join(dir, "b.c"), filepath.Join(dir, "b.o")
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Errorf("%s: %v", what, err)
		return nil
	}
	return undefinedOf(t, obj)
}

// undefinedOf returns the symbols that the object file obj refers to and does
// not define.
func undefinedOf(t *testing.T, obj string) []string {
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
	var undef []string
	for _, s := range syms {
		if s.Section == elf.SHN_UNDEF && s.Name != "" {
			undef = append(undef, s.Name)
		}
	}
	return undef
}

// Whatever a builtin turns into a call to must be in both C libraries, or be
// a routine that the linker adds: in both link modes (clearcache.go, quadrt.go;
// TestClearCache and TestQuadLinks link and run such programs), or with musl,
// for a file of musl's that is not in the archive (muslprims.go;
// TestRoundBuiltins).
func TestBuiltinCallsResolve(t *testing.T) {
	calls := allBuiltins(t)
	linkers := map[string]bool{}
	for _, p := range slices.Concat(cachePrims, quadPrims()) {
		linkers[p.name] = true
	}
	for _, lib := range []struct {
		name    string
		archive string
		quad    bool
	}{
		{"libgastonc.a", buildLibgastonc(t), false},
		{"libmusl.a", requireMusl(t).archive, true},
	} {
		t.Run(lib.name, func(t *testing.T) {
			_, defined, err := archiveRead(lib.archive)
			if err != nil {
				t.Fatal(err)
			}
			defer func(old bool) { useQuad = old }(useQuad)
			useQuad = lib.quad
			for _, name := range slices.Sorted(maps.Keys(calls)) {
				if lib.quad && name == "issignalingl" {
					continue // a macro for the default runtime; gcc has no such builtin
				}
				for _, sym := range undefinedSymbols(t, name, calls[name]) {
					if _, ok := defined[sym]; !ok && !linkers[sym] && !(lib.quad && muslAdds(sym)) {
						t.Errorf("__builtin_%s calls %s, which is not in %s", name, sym, lib.name)
					}
				}
			}
		})
	}
}

// muslAdds reports whether the linker adds the function sym with musl.
func muslAdds(sym string) bool {
	return slices.ContainsFunc(muslPrims, func(p muslPrim) bool { return slices.Contains(p.routine().symbols(), sym) })
}

// libraryCall is a call of the library function name of libraryDecls by its
// __builtin_ name, in the function of undefinedSymbols.
func libraryCall(name string) string {
	var args []string
	for _, p := range libraryBuiltins()[name].Children {
		switch ct := typeOf(p); {
		case p.Name == "...":
		case isPtrType(ct.Kind):
			args = append(args, "(void *)p")
		case ctypeStructTag(ct) == vaListTag:
			args = append(args, "ap")
		case isFPType(ct.Kind) || ct.Kind == TypeStruct: // the complex types
			args = append(args, "x")
		default:
			args = append(args, "n")
		}
	}
	return builtinPrefix + name + "(" + strings.Join(args, ", ") + ")"
}

// TestLibraryBuiltinCalls: __builtin_NAME, for a library function NAME of
// gcc's list that gaston does not expand itself, is a call of NAME and refers
// to nothing else, whether a C library has NAME or not. Where the library has
// not, the link fails and says that NAME is undefined, as it does with gcc.
func TestLibraryBuiltinCalls(t *testing.T) {
	own := allBuiltins(t)
	inBoth := map[string]bool{}
	for _, name := range strings.Fields(libraryCallsInBoth) {
		inBoth[name] = true
	}
	var calls []string
	for _, name := range slices.Sorted(maps.Keys(libraryBuiltins())) {
		if _, expanded := own[name]; expanded && !inBoth[name] {
			continue // TestBuiltinCallsResolve has it
		}
		undef := undefinedSymbols(t, name, libraryCall(name))
		if fn, _ := complexBuiltin(name); fn != "" {
			// conj, creal and cimag are operators (complexbuiltin.go).
			if len(undef) > 0 {
				t.Errorf("__builtin_%s refers to %v, want nothing", name, undef)
			}
			continue
		}
		calls = append(calls, name)
		if !slices.Equal(undef, []string{name}) {
			t.Errorf("__builtin_%s refers to %v, want only %s", name, undef, name)
		}
	}
	// Of the 450 functions of the list, gaston expands 37 itself (alloca,
	// abs, fabs, isnan, nan, ...), and conj, creal and cimag in their three
	// forms.
	if len(calls) != 450-37-9 {
		t.Errorf("%d library functions are calls of their name", len(calls))
	}

	archive := buildLibgastonc(t)
	_, defined, err := archiveRead(archive)
	if err != nil {
		t.Fatal(err)
	}
	absent := 0
	for _, name := range calls {
		if _, ok := defined[name]; ok || absent == 3 || slices.ContainsFunc(cachePrims, func(p muslPrim) bool { return p.name == name }) {
			continue // in the library, or the linker's own (clearcache.go)
		}
		absent++
		dir := t.TempDir()
		src, obj := filepath.Join(dir, "m.c"), filepath.Join(dir, "m.o")
		code := "void f(int n, ...) {\n\tchar buf[64]; char *p = buf; double x = n;\n\t__builtin_va_list ap;\n\t" +
			libraryCall(name) + ";\n}\nint main(void) { f(0); return 0; }\n"
		if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(src, obj, nil); err != nil {
			t.Fatal(err)
		}
		err := link(filepath.Join(dir, "m"), []string{obj, archive})
		if err == nil || !strings.Contains(err.Error(), "undefined symbol") || !strings.Contains(err.Error(), "'"+name+"'") {
			t.Errorf("__builtin_%s, which libgastonc.a does not have: link error %v, want %s undefined", name, err, name)
		}
	}
	if absent == 0 {
		t.Error("libgastonc.a has every library function of gcc's list")
	}
}

// TestBuiltinAsmLabels: a library function called by its __builtin_ name is
// called by the asm label of the program's declaration of the function, if
// that declares gcc's function and not another one in its place: the types
// are compatible, or differ only in types of one representation and in the
// qualifiers of what a parameter points to. The symbols are the ones in the
// objects of gcc 13 -O0 on this host.
func TestBuiltinAsmLabels(t *testing.T) {
	for _, tt := range []struct{ decl, call, want string }{
		{`void *memcpy(void *, const void *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "my_memcpy"},
		{`void *memcpy(void *, void *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "my_memcpy"},
		{`void *memcpy(void *, const void *, long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "my_memcpy"},
		{`char *memcpy(void *, const void *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "my_memcpy"},
		{`void *memcpy() __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "my_memcpy"},
		{`void *memcpy(void *, const void *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n); memcpy(q, p, n)", "my_memcpy"},
		{`unsigned long strlen(const char *); unsigned long strlen(const char *) __asm__("my_strlen");`, "n = __builtin_strlen(p)", "my_strlen"},
		{`long strlen(const char *) __asm__("my_strlen");`, "n = __builtin_strlen(p)", "my_strlen"},
		{`unsigned long strlen(char *) __asm__("my_strlen");`, "n = __builtin_strlen(p)", "my_strlen"},
		{`int puts() __asm__("my_puts");`, "__builtin_puts(p)", "my_puts"},
		{`void *malloc(long) __asm__("my_malloc");`, "p = __builtin_malloc(n)", "my_malloc"},
		{`double sqrt(double) __asm__("my_sqrt");`, "n = __builtin_sqrt(n)", "my_sqrt"},
		{`void *memset(void *, unsigned, unsigned long) __asm__("my_memset");`, "__builtin_memset(p, 1, n)", "my_memset"},
		{`void *memset(void *, enum e, unsigned long) __asm__("my_memset");`, "__builtin_memset(p, 1, n)", "my_memset"},
		{`void abort(void) __asm__("my_abort");`, "__builtin_abort()", "my_abort"},
		{`void exit(int) __asm__("my_exit");`, "__builtin_exit(1)", "my_exit"},
		{`int printf(const char *, ...) __asm__("my_printf");`, "__builtin_printf(p, n); __builtin_puts(p)", "my_printf puts"},
		{`static int ffs(int) __asm__("my_ffs"); static int ffs(int x) { return x; }`, "n = __builtin_ffs(n)", ""},
		// FILE * and struct tm * are "void *" in the built-in function
		{`int fputs(const char *, struct file *) __asm__("my_fputs");`, "__builtin_fputs(p, fp)", "my_fputs"},
		{`int fputs(const char *, const struct file *) __asm__("my_fputs");`, "__builtin_fputs(p, fp)", "my_fputs"},
		{`int fputs(const char *, void *) __asm__("my_fputs");`, "__builtin_fputs(p, fp)", "my_fputs"},
		{`int fprintf(struct file *, const char *, ...) __asm__("my_fprintf");`, "__builtin_fprintf(fp, p)", "my_fprintf"},
		{`unsigned long strftime(char *, unsigned long, const char *, const struct tm *) __asm__("my_strftime");`, "__builtin_strftime(p, n, p, (void *)p)", "my_strftime"},

		// another function in its place: the built-in one keeps its name
		{`char *memcpy(char *, const char *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "memcpy"},
		{`void *memcpy(void *, const void *, unsigned) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "memcpy"},
		{`long memcpy(void *, const void *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "memcpy"},
		{`char *memcpy() __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "memcpy"},
		{`void *memcpy(void *, const void *, unsigned long, ...) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n)", "memcpy"},
		{`char *memcpy(char *, const char *, unsigned long) __asm__("my_memcpy");`, "__builtin_memcpy(p, q, n); memcpy(q, p, n)", "memcpy my_memcpy"},
		{`char *strcpy(char *, const char *, int) __asm__("my_strcpy");`, "__builtin_strcpy(p, q)", "strcpy"},
		{`int strlen(const char *) __asm__("my_strlen");`, "n = __builtin_strlen(p)", "strlen"},
		{`unsigned long strlen(const unsigned char *) __asm__("my_strlen");`, "n = __builtin_strlen(p)", "strlen"},
		{`float sqrt(float) __asm__("my_sqrt");`, "n = __builtin_sqrt(n)", "sqrt"},
		{`void *memset(void *, long, unsigned long) __asm__("my_memset");`, "__builtin_memset(p, 1, n)", "memset"},
		{`int exit(int) __asm__("my_exit");`, "__builtin_exit(1)", "exit"},
		{`int fputs(const char *, long) __asm__("my_fputs");`, "__builtin_fputs(p, fp)", "fputs"},
		{`int fprintf(struct file *, const char *) __asm__("my_fprintf");`, "__builtin_fprintf(fp, p)", "fprintf"},
	} {
		code := "struct file; enum e { E0 }; " + tt.decl + "\nvoid f(int n, char *p, char *q, struct file *fp) {\n" + tt.call + ";\n}\n"
		got := undefinedIn(t, tt.decl+" "+tt.call, code)
		slices.Sort(got)
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s %s\n\trefers to %v, want %s", tt.decl, tt.call, got, tt.want)
		}
	}
}

// TestBuiltinAddressSymbols: the address of a library function taken by its
// __builtin_ name is the address of the function, also for one whose calls are
// expanded in line, and of what an asm label names it. The operand of sizeof,
// _Alignof and typeof refers to nothing. The symbols are the ones in the
// objects of gcc 13 -O0 on this host.
func TestBuiltinAddressSymbols(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"void *g = __builtin_memcpy;", "memcpy"},
		{"void *g = &__builtin_strlen;", "strlen"},
		{"void (*g)(void *, void *) = __builtin___clear_cache;", "__clear_cache"},
		{"double (*g)(double) = __builtin_fabs;", "fabs"},
		{"void *g[] = { __builtin_alloca, __builtin_ffs, __builtin_abs, __builtin_copysign, __builtin_fma, __builtin_nan };", "abs alloca copysign ffs fma nan"},
		{`void *memcpy(void *, const void *, unsigned long) __asm__("my_memcpy"); void *g = __builtin_memcpy;`, "my_memcpy"},
		{`char *memcpy(char *, const char *, unsigned long) __asm__("my_memcpy"); void *g = __builtin_memcpy;`, "memcpy"},
		{`double fabs(double) __asm__("my_fabs"); void *g = __builtin_fabs;`, "my_fabs"},
		{"void *f(void) { return __builtin_malloc; }", "malloc"},
		{"int f(char *p) { return (*__builtin_strlen)(p) + (&__builtin_puts)(p); }", "puts strlen"},
		{"int f(void) { return sizeof(__builtin_memcpy) + _Alignof(__builtin_strlen); }", ""},
		{"void f(void) { __typeof__(__builtin_memcpy) *p; __typeof__(&__builtin_strlen) q; }", ""},
		{`static void *copy(void *a, const void *b, unsigned long n) __asm__("memcpy"); void *g = __builtin_memcpy;` +
			" static void *copy(void *a, const void *b, unsigned long n) { return a; }", ""},
	} {
		got := undefinedIn(t, tt.src, tt.src+"\n")
		slices.Sort(got)
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s\n\trefers to %v, want %s", tt.src, got, tt.want)
		}
	}
}

// TestAbsBuiltinSymbols: where the table of library builtins and the absolute
// value operations meet (absbuiltin.go). A call of abs is the operation, and
// refers to no function, when what is in scope declares gcc's built-in
// function: by __builtin_abs in any case, by the name with the library's type
// or one that differs from it only as gcc lets it. A declaration of another
// type is another function, which is called. The address of abs, by either
// name, is that of the library's function, under the name that the program's
// declaration gives it.
func TestAbsBuiltinSymbols(t *testing.T) {
	defer func(off bool, names map[string]bool) { noBuiltin, noBuiltinNames = off, names }(noBuiltin, noBuiltinNames)
	for _, tt := range []struct{ options, src, want string }{
		{"", "int f(int n) { return __builtin_abs(n); }", ""},
		{"", "long f(long n, double d) { return __builtin_labs(n) + __builtin_llabs(n) + __builtin_imaxabs(n) + __builtin_fabs(d) + __builtin_fabsf(d); }", ""},
		{"", "long double f(long double d) { return __builtin_fabsl(d); }", ""},
		{"-fno-builtin", "int f(int n) { return __builtin_abs(n); }", ""},
		{"", "int abs(int); int f(int n) { return abs(n); }", ""},
		{"-fno-builtin", "int abs(int); int f(int n) { return abs(n); }", "abs"},
		{"-fno-builtin-abs", "int abs(int); long labs(long); int f(int n) { return abs(n) + labs(n); }", "abs"},
		{"", "int (*p)(int) = &__builtin_abs; int (*q)(int) = __builtin_abs;", "abs"},
		{"", "int abs(int); int (*p)(int) = &abs; int f(int n) { return abs(n); }", "abs"},
		{"", "int abs(int); int f(int n) { int (*p)(int) = abs; return abs(n) + p(n); }", "abs"},
		{"", `int abs(int) __asm__("my_abs"); int f(int n) { return abs(n) + __builtin_abs(n); }`, ""},
		{"", `int abs(int) __asm__("my_abs"); int (*p)(int) = abs; int (*q)(int) = __builtin_abs;`, "my_abs"},
		{"", `double fabs(double) __asm__("my_fabs"); double f(double n) { return fabs(n) + __builtin_fabs(n); } double (*p)(double) = fabs;`, "my_fabs"},
		// another function of the name
		{"", "double abs(double); double f(double n) { return abs(n); }", "abs"},
		{"", "double abs(double); int f(int n) { return __builtin_abs(n); }", ""},
		{"", "double abs(double); double f(double n) { return abs(n) + __builtin_abs(n); }", "abs"},
		{"", "long abs(long); long f(long n) { return abs(n); }", "abs"},
		{"", "int abs(long); int f(long n) { return abs(n); }", "abs"},
		{"", "int abs(int, int); int f(int n) { return abs(n, n); }", "abs"},
		{"", "float fabs(float); float f(float n) { return fabs(n); }", "fabs"},
		// the same function to gcc: the types have the library's representation
		{"", "long long labs(long long); long long f(long long n) { return labs(n); }", ""},
		{"", "long llabs(long); long f(long n) { return llabs(n); }", ""},
		{"", "long long imaxabs(long long); long long f(long long n) { return imaxabs(n); }", ""},
		{"", "unsigned abs(unsigned); unsigned f(unsigned n) { return abs(n); }", ""},
		{"", "unsigned long labs(unsigned long); unsigned long f(unsigned long n) { return labs(n); }", ""},
		{"", "int abs(); int f(int n) { return abs(n); }", ""},
		{"", "static int abs(int x) { return 30; } int f(int n) { return abs(n); }", ""},
		{"", "int abs(int n) { return 30; } int f(int n) { return abs(n); } int (*p)(int) = abs;", ""},
	} {
		noBuiltin, noBuiltinNames = false, map[string]bool{}
		for _, o := range strings.Fields(tt.options) {
			if !builtinOption(o[1:]) {
				t.Fatalf("%s is not an option about builtins", o)
			}
		}
		what := strings.TrimSpace(tt.options + " " + tt.src)
		got := undefinedIn(t, what, tt.src+"\n")
		slices.Sort(got)
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s\n\trefers to %v, want %s", what, got, tt.want)
		}
		if !checkGcc() {
			continue
		}
		dir := t.TempDir()
		src, obj := filepath.Join(dir, "b.c"), filepath.Join(dir, "b.o")
		if err := os.WriteFile(src, []byte(tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		args := append(strings.Fields(tt.options), "-w", "-O0", "-c", "-o", obj, src)
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc %s: %v\n%s", what, err, out)
		}
		ref := undefinedOf(t, obj)
		slices.Sort(ref)
		if strings.Join(ref, " ") != tt.want {
			t.Errorf("%s\n\tgcc's object refers to %v, the test expects %s", what, ref, tt.want)
		}
	}
}
