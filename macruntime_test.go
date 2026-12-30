package main

// macruntime_test.go: what a program for macOS has at run time without having
// written it (GAST-152).
//
// For Linux gaston's linker brings code of its own when a program needs it:
// the arithmetic of the 16-byte long double (quadrt.go), the helpers of the
// atomic operations (lseatomics.go), setjmp, the routine that clears the
// instruction cache. The code generator calls these by name. On macOS nothing
// may be linked in: every name that an object file refers to is the
// program's, the linker's or the system library's. The tests here go through
// what the code generator can refer to and say of each name whose it is.
//
// On Linux they read the object files; on a Mac the programs of
// testdata/mac/runtime_*.c are linked against the library and run, beside
// clang's.

import (
	"bytes"
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// macRuntimeNames is the inventory: the symbols that gaston refers to in an
// object file for macOS without the program having written the name, and
// whose each is. A function of the C library that the program calls as
// __builtin_ is not here: it is that function, by the name that a plain call
// of it has (memcpy is _memcpy).
var macRuntimeNames = map[string]bool{
	// libSystem (dyld): what the descriptor of a thread-local variable calls
	// the first time (GAST-150).
	"__tlv_bootstrap": true,
	// libSystem: registers the destructors of a file (GAST-151); and the
	// linker: says which image registers them.
	"___cxa_atexit": true,
	"___dso_handle": true,
	// libSystem (compiler-rt): __builtin___clear_cache, as clang has it.
	"___clear_cache": true,
	// The program: the hooks of -finstrument-functions.
	"___cyg_profile_func_enter": true,
	"___cyg_profile_func_exit":  true,
}

// notOnMacOS is what the linker for Linux supplies and no library of macOS
// has: no object file for macOS may refer to one. Of the two names of the
// routine that clears the instruction cache, libSystem has the first.
var notOnMacOS = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{"_" + lseFlagName: true, "_" + cacheNames[1]: true}
	for _, prims := range [][]muslPrim{lsePrims, quadPrims()} {
		for _, p := range prims {
			for _, name := range p.symbols() {
				names["_"+name] = true
			}
		}
	}
	return names
})

// machoUndefined is the symbols that the object file refers to and does not
// define, in order.
func machoUndefined(f *macho.File) []string {
	var names []string
	for _, s := range f.Symtab.Syms {
		if s.Type&0x0e == 0 && s.Type&0x01 != 0 && s.Value == 0 {
			names = append(names, s.Name)
		}
	}
	slices.Sort(names)
	return names
}

// checkRuntimeNames fails for a name among names, the undefined symbols of an
// object file for macOS, that nothing of macOS defines: one of the routines of
// the linker for Linux, or one that is neither in the inventory nor a name
// that the source src has ("_memcpy" for memcpy and for __builtin_memcpy).
func checkRuntimeNames(t *testing.T, names []string, src string) {
	t.Helper()
	for _, name := range names {
		switch {
		case notOnMacOS()[name]:
			t.Errorf("%s: the linker for Linux has it, macOS has not", name)
		case macRuntimeNames[name]:
		case !strings.Contains(src, strings.TrimPrefix(name, "_")):
			t.Errorf("%s: the program did not write it, and the inventory (macRuntimeNames) has not got it", name)
		}
	}
}

// hasWord reports whether the instructions of the object file have the word.
func hasWord(t *testing.T, f *macho.File, word uint32) bool {
	t.Helper()
	text, err := f.Section("__text").Data()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i+4 <= len(text); i += 4 {
		if f.ByteOrder.Uint32(text[i:]) == word {
			return true
		}
	}
	return false
}

// macRuntimeAtomics has every atomic operation in every size.
const macRuntimeAtomics = `
signed char c; short s; int i; long l; __int128 w;
long all(long by) {
	long seen = 1;
	__atomic_fetch_add(&c, by, 5); __atomic_fetch_sub(&s, by, 5); __atomic_fetch_or(&i, by, 5); __atomic_fetch_and(&l, by, 5);
	__atomic_fetch_xor(&c, by, 5); __atomic_fetch_nand(&s, by, 5); __atomic_exchange_n(&i, by, 5);
	__atomic_add_fetch(&l, by, 0); __atomic_sub_fetch(&c, by, 2); __atomic_or_fetch(&s, by, 3); __atomic_and_fetch(&i, by, 4);
	__atomic_compare_exchange_n(&l, &seen, by, 0, 5, 5); __atomic_compare_exchange_n(&c, (signed char *)&seen, by, 1, 5, 0);
	__atomic_test_and_set(&c, 5); __atomic_clear(&c, 5); __atomic_store_n(&s, by, 5);
	__sync_fetch_and_add(&i, by); __sync_sub_and_fetch(&l, by); __sync_bool_compare_and_swap(&s, 1, by);
	__sync_val_compare_and_swap(&i, 1, by); __sync_lock_test_and_set(&l, by); __sync_lock_release(&l); __sync_synchronize();
	__sync_bool_compare_and_swap(&w, 1, by); __sync_val_compare_and_swap(&w, 1, by);
	_Atomic long counter = 0; counter++; counter -= by; counter ^= 3;
	return __atomic_load_n(&l, 5) + counter;
}
`

// macRuntimeCases are programs that use what gaston's linker has code for on
// Linux, and what else a compiler asks a library for.
var macRuntimeCases = []struct {
	name string
	opts []string
	src  string
	want string // the undefined symbols
	// asClang: clang's object file refers to the same symbols.
	asClang bool
	// has: instructions that the code has.
	has []uint32
}{
	{name: "atomic operations", src: macRuntimeAtomics, asClang: true,
		// Every processor that runs macOS has the single instructions.
		has: []uint32{encLSEOp("ldadd", 1), encLSEOp("ldadd", 2), encLSEOp("ldset", 4), encLSEOp("ldclr", 8), encLSEOp("ldeor", 1),
			encLSEOp("swp", 4), encLSEOp("swp", 8), encLSEOp("cas", 8), encLSEOp("cas", 1), encLSEOp("cas", 2), encLSEOp("cas", 4), encCAS16()}},
	{name: "128 bits", src: `
typedef __int128 wide; typedef unsigned __int128 uwide;
wide quotient(wide a, wide b) { return a / b; } wide rest(wide a, wide b) { return a % b; }
uwide uquotient(uwide a, uwide b) { return a / b; } uwide urest(uwide a, uwide b) { return a % b; }
wide product(wide a, wide b) { return a * b; } wide shifted(wide a, int n) { return a << n >> 3; }
double d(wide a) { return a; } float f(uwide a) { return a; } long double ld(wide a) { return a; }
wide fromd(double a) { return a; } uwide fromf(float a) { return a; } uwide fromld(long double a) { return a; }
`}, // clang calls ___divti3 and the like, which libSystem has
	{name: "long double", src: `
long double mix(long double a, long double b) { return (a + b) * (a - b) / -b; }
int order(long double a, long double b) { return a < b || a == b || a >= b || a != b; }
long double from(int i, unsigned long u, double d, float f) { return (long double)i + u + d + f; }
long tol(long double a) { return a; } unsigned tou(long double a) { return a; } float tof(long double a) { return a; }
long double largest(long double a, long double b) { return __builtin_fabsl(a) > 2 ? __builtin_copysignl(a, b) : __builtin_infl(); }
int kind(long double a) { return __builtin_isnan(a) + __builtin_isinf(a) + __builtin_signbit(a); }
`, asClang: true},
	{name: "complex numbers", src: `
double _Complex m(double _Complex a, double _Complex b) { return a * b; }
double _Complex q(double _Complex a, double _Complex b) { return a / b; }
float _Complex mf(float _Complex a, float _Complex b) { return a * b; }
float _Complex qf(float _Complex a, float _Complex b) { return a / b; }
long double _Complex ml(long double _Complex a, long double _Complex b) { return a * b; }
long double _Complex ql(long double _Complex a, long double _Complex b) { return a / b; }
`}, // clang calls ___muldc3 and the like
	{name: "powers", src: `
double p(double x, int n) { return __builtin_powi(x, n); } float pf(float x, int n) { return __builtin_powif(x, n); }
long double pl(long double x, int n) { return __builtin_powil(x, n); }
`}, // clang calls ___powidf2 and ___powisf2
	{name: "what a compiler copies and clears itself", want: "_use", src: `
struct big { long a[400]; char text[33]; };
void use(void *);
void copy(struct big *to, struct big *from, int n) {
	struct big local = *from, zero = {{0}}; long some[n]; char many[70000] = "abc"; char *room = __builtin_alloca(n);
	*to = local; use(&zero); use(some); use(many); use(room);
}
struct big returned(struct big *from, ...) {
	__builtin_va_list more; __builtin_va_start(more, from); struct big next = __builtin_va_arg(more, struct big);
	__builtin_va_end(more); use(&next); return *from;
}
`},
	{name: "no call for these", src: `
int bits(unsigned long x) { return __builtin_popcountl(x) + __builtin_clzl(x) + __builtin_ctzl(x) + __builtin_ffsl(x) + __builtin_parityl(x); }
unsigned long turned(unsigned long x) { return __builtin_bswap64(x) + __builtin_bswap32(x) + __builtin_bswap16(x); }
int chosen(int x) { switch (x) { case 1: return 4; case 2: return 9; case 3: return 1; case 4: return 7; case 5: return 2; default: return 0; } }
int over(int a, int b, int *r) { return __builtin_add_overflow(a, b, r) | __builtin_mul_overflow(a, b, r); }
void *whence(void) { return __builtin_return_address(0) == __builtin_frame_address(0) ? 0 : __builtin_frame_address(0); }
float half(__fp16 x) { return x; } _Float16 halved(double x) { return x; }
void stop(void) { __builtin_trap(); }
`},
	{name: "setjmp", want: "_longjmp _setjmp", asClang: true, src: `
typedef long jmp_buf[64]; int setjmp(jmp_buf); void longjmp(jmp_buf, int);
jmp_buf out;
int f(void) { if (setjmp(out)) return 1; longjmp(out, 3); return 0; }
`},
	{name: "the compiler's own jump", src: `
void *out[5];
int f(void) { if (__builtin_setjmp(out)) return 1; __builtin_longjmp(out, 1); return 0; }
`}, // clang has it not for this processor
	{name: "the instruction cache", want: "___clear_cache", asClang: true,
		src: "void written(char *from, char *to) { __builtin___clear_cache(from, to); }\n"},
	{name: "hooks", opts: []string{"-finstrument-functions"}, want: "___cyg_profile_func_enter ___cyg_profile_func_exit", asClang: true,
		src: "int f(int x) { return x + 1; }\n"},
	{name: "a thread-local variable", want: "__tlv_bootstrap", asClang: true,
		src: "__thread int counter = 3; int f(void) { return counter++; }\n"},
	{name: "a destructor", want: "___cxa_atexit ___dso_handle", asClang: true,
		src: "__attribute__((destructor)) static void last(void) { }\n"},
	// A function of the library by its __builtin_ name is that function.
	{name: "functions of the library", want: "_abort _memcmp _memcpy _memmove _memset _printf _strlen", asClang: true, src: `
int f(char *to, const char *from, unsigned long n) {
	__builtin_memcpy(to, from, n); __builtin_memmove(to + 1, from, n); __builtin_memset(to, 7, n);
	__builtin_printf("%s", to);
	if (__builtin_strlen(from) > n) __builtin_abort();
	return __builtin_memcmp(to, from, n);
}
`},
	// Where it is not called too, which clang has not.
	{name: "the address of a function of the library", want: "_abort _strlen", src: `
void (*end)(void) = __builtin_abort;
unsigned long (*length(void))(const char *) { return __builtin_strlen; }
`},
	// The checked ones, which the headers of macOS make of the plain ones.
	{name: "checked functions of the library", want: "___memcpy_chk ___memset_chk ___snprintf_chk ___strcpy_chk", asClang: true, src: `
char buffer[40];
int f(const char *from, unsigned long n) {
	__builtin___memcpy_chk(buffer, from, n, __builtin_object_size(buffer, 0));
	__builtin___memset_chk(buffer + 8, 0, n, __builtin_object_size(buffer + 8, 0));
	__builtin___strcpy_chk(buffer, from, __builtin_object_size(buffer, 0));
	return __builtin___snprintf_chk(buffer, n, 0, __builtin_object_size(buffer, 1), "%s", from);
}
`},
	{name: "functions of the library that are instructions to clang", want: "_ceil _floor _fmin _lround _nearbyint _rint _round _sqrt _trunc", src: `
double f(double x) {
	return __builtin_sqrt(x) + __builtin_floor(x) + __builtin_ceil(x) + __builtin_trunc(x) + __builtin_round(x) + __builtin_rint(x) +
		__builtin_nearbyint(x) + __builtin_fmin(x, 2) + __builtin_fmax(x, 1) + __builtin_fabs(x) + __builtin_fma(x, x, x) +
		__builtin_copysign(x, -1.0) + __builtin_lround(x);
}
`},
	// With the symbol that the program gave the function, as it is.
	{name: "a function of the library by another name", want: "_copy_bytes", src: `
void *memcpy(void *, const void *, unsigned long) __asm("_copy_bytes");
void *f(void *to, const void *from, unsigned long n) { memcpy(to, from, 8); return __builtin_memcpy(to, from, n); }
`},
	{name: "the name of a function of the library for another one", want: "_memcpy _other", src: `
int memcpy(int) __asm("_other");
void *f(void *to, const void *from, unsigned long n) { memcpy(8); return __builtin_memcpy(to, from, n); }
`},
	// One symbol is one thing, by its name of C, by a label that spells the
	// symbol, and by the name of the built-in function.
	{name: "a function of the library that the program has", src: `
void *memcpy(void *to, const void *from, unsigned long n) { return to; }
void *copy(void *, const void *, unsigned long) __asm("_memcpy");
void *f(void *to, const void *from, unsigned long n) { copy(to, from, 8); return __builtin_memcpy(to, from, n); }
`},
	{name: "a variable by its name and by a label", src: `
extern int there __asm("_here");
int here = 1;
int f(void) { return there; }
`},
}

// TestMacOSRuntimeNames: what an object file for macOS refers to for each of
// them: nothing that only the linker for Linux has, and nothing that is not
// the program's or in the inventory.
func TestMacOSRuntimeNames(t *testing.T) {
	for _, c := range macRuntimeCases {
		t.Run(c.name, func(t *testing.T) {
			dir := tree(t, map[string]string{"a.c": c.src})
			f, _ := machoObject(t, dir, append([]string{"-w", "a.c"}, c.opts...)...)
			got := machoUndefined(f)
			if strings.Join(got, " ") != c.want {
				t.Errorf("the object file refers to\n   %s\nwant\n   %s", strings.Join(got, " "), c.want)
			}
			checkRuntimeNames(t, got, c.src)
			for _, word := range c.has {
				if !hasWord(t, f, word) {
					t.Errorf("the code has not the instruction %#08x", word)
				}
			}
			if !c.asClang || llvmToolOrNone("clang") == "" {
				return
			}
			cf := clangObject(t, dir, filepath.Join(dir, "a.c"), c.opts...)
			if theirs := machoUndefined(cf); !slices.Equal(got, theirs) {
				t.Errorf("clang's object file refers to\n   %s\ngaston's to\n   %s", strings.Join(theirs, " "), strings.Join(got, " "))
			}
		})
	}
}

// TestMacOSRuntimeLongDouble: the tests of long double and of complex numbers
// that Linux has, compiled for macOS, where a long double is a double: no file
// refers to the arithmetic of 16 bytes. They include no header.
func TestMacOSRuntimeLongDouble(t *testing.T) {
	// Not for macOS: the largest and smallest values of 16 bytes, in constant
	// expressions.
	skip := map[string]bool{"testdata/quad/constants.c": true}
	srcs := []string{"testdata/roundbuiltin.c", "testdata/int_fp_call_arg.c", "testdata/float_global_init.c", "testdata/longdouble_size.c"}
	for _, pattern := range []string{"testdata/quad/*.c", "testdata/complex/*.c"} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		srcs = append(srcs, found...)
	}
	compiled := 0
	for _, src := range srcs {
		text, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if skip[src] || bytes.Contains(text, []byte("#include")) || !bytes.Contains(text, []byte("long double")) {
			continue
		}
		compiled++
		t.Run(src, func(t *testing.T) {
			abs, err := filepath.Abs(src)
			if err != nil {
				t.Fatal(err)
			}
			f, _ := machoObject(t, t.TempDir(), "-w", abs)
			for _, name := range machoUndefined(f) {
				if notOnMacOS()[name] {
					t.Errorf("it refers to %s, which the linker for Linux has and macOS has not", name)
				}
			}
		})
	}
	if compiled < 10 {
		t.Errorf("%d files were compiled: the tests of long double are %d files and more", compiled, 10)
	}
}

// ── on a Mac ─────────────────────────────────────────────────────────────────

// macRuntimeSources is the program that uses all of it: runtime.want is what
// it prints, on Linux too.
var macRuntimeSources = []string{"testdata/mac/runtime_main.c", "testdata/mac/runtime_other.c"}

// runtimeClang is clang for macOS with no option but opt and more: what its
// code calls of the library is what it calls for any program.
func runtimeClang(opt string, more ...string) abiCC {
	return abiCC{"clang" + opt, func(src, obj string) error {
		return clangRuns(append([]string{macTarget, "-c", opt, "-w", "-o", obj, src}, more...)...)
	}}
}

// clangRuntimeArchive is the archive that clang links every program with
// after the libraries: what its code calls and libSystem has not, as the
// quotient of complex numbers. The cc of the Mac adds it by itself, and warns
// where it is named again; gaston is told (GAST-157 has the driver). It is ""
// where clang names none.
func clangRuntimeArchive(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("clang", macTarget, "-print-libgcc-file-name").Output()
	if err != nil {
		t.Fatalf("clang -print-libgcc-file-name: %v", err)
	}
	path := strings.TrimSpace(string(out))
	if _, err := os.Stat(path); err != nil {
		t.Logf("clang names %s, which is not there", path)
		return ""
	}
	return path
}

// TestMacOSRunRuntime: the program on a Mac, in every pairing of gaston's
// object files with clang's, linked by the cc of the Mac and by gaston. What
// gaston has instructions or code of its own for, clang calls libSystem for,
// or its own archive, and both print the same.
func TestMacOSRunRuntime(t *testing.T) {
	needMac(t)
	var forGaston []string
	if archive := clangRuntimeArchive(t); archive != "" {
		forGaston = append(forGaston, archive)
	}
	runPairingsOf(t, []abiCC{runtimeClang("-O0"), abiGastonMachO(t), runtimeClang("-O2")}, macRuntimeSources, "testdata/mac/runtime.want",
		forGaston...)
}

// TestMacOSRunHooks: -finstrument-functions on a Mac. The hooks are the
// program's, so nothing of a library is needed for them.
func TestMacOSRunHooks(t *testing.T) {
	needMac(t)
	const option = "-finstrument-functions"
	want, err := os.ReadFile("testdata/mac/runtime_hooks.want")
	if err != nil {
		t.Fatal(err)
	}
	runEach(t, []abiCC{runtimeClang("-O0", option), abiGastonMachO(t, option), runtimeClang("-O2", option)},
		"testdata/mac/runtime_hooks.c", string(want))
}
