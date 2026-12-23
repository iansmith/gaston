package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestAtomicEncodings: the exclusive and ordered accesses of each size are
// the words GNU as gives for rt = x3, rn = x19 and the status in w16.
func TestAtomicEncodings(t *testing.T) {
	const rt, rn, rs = regX3, 19, 16
	for i, size := range []int{1, 2, 4, 8} {
		for _, tt := range []struct {
			name      string
			got, want uint32
		}{
			{"ldaxr", encLDAXRn(size, rt, rn), []uint32{0x085FFE63, 0x485FFE63, 0x885FFE63, 0xC85FFE63}[i]},
			{"stlxr", encSTLXRn(size, rs, rt, rn), []uint32{0x0810FE63, 0x4810FE63, 0x8810FE63, 0xC810FE63}[i]},
			{"ldar", encLDARn(size, rt, rn), []uint32{0x08DFFE63, 0x48DFFE63, 0x88DFFE63, 0xC8DFFE63}[i]},
			{"stlr", encSTLRn(size, rt, rn), []uint32{0x089FFE63, 0x489FFE63, 0x889FFE63, 0xC89FFE63}[i]},
		} {
			if tt.got != tt.want {
				t.Errorf("%s of %d bytes: %#08x, want %#08x", tt.name, size, tt.got, tt.want)
			}
		}
	}
	// The 4 and 8 byte forms are those the musl primitives use.
	if encLDAXRn(4, 8, 0) != encLDAXRW(8, 0) || encLDAXRn(8, 8, 0) != encLDAXR(8, 0) ||
		encSTLXRn(4, 9, 2, 0) != encSTLXRW(9, 2, 0) || encSTLXRn(8, 9, 2, 0) != encSTLXR(9, 2, 0) {
		t.Error("the sized encoders differ from encLDAXR and encSTLXR")
	}
	for name, enc := range map[string]func() uint32{
		"3 bytes":          func() uint32 { return encLDAXRn(3, 0, 1) },
		"16 bytes":         func() uint32 { return encSTLRn(16, 0, 1) },
		"status is source": func() uint32 { return encSTLXRn(4, 2, 2, 1) },
		"status is base":   func() uint32 { return encSTLXRn(4, 1, 2, 1) },
		"register 32":      func() uint32 { return encLDARn(8, 32, 1) },
	} {
		func() {
			defer func() {
				if _, ok := recover().(encError); !ok {
					t.Errorf("%s: the encoder did not refuse", name)
				}
			}()
			enc()
		}()
	}
}

// gccOutput returns what the program gcc makes of src prints.
func gccOutput(t *testing.T, src string, flags ...string) string {
	t.Helper()
	ref := filepath.Join(t.TempDir(), "ref")
	args := append([]string{"-O0", "-w", "-o", ref, src}, flags...)
	if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	return runOutput(t, ref)
}

// TestAtomicBuiltins: the __sync_ and __atomic_ builtins and <stdatomic.h>
// give the values gcc's give: every family on every integer type and on
// pointers, _Bool and objects that are not integers, the names with a size,
// and the lock-free queries; the operators on _Atomic objects and their
// layout; and in sync16.c the __sync_ forms on __int128.
func TestAtomicBuiltins(t *testing.T) {
	requireInterop(t)
	libPath := buildLibgastonc(t)
	for _, name := range []string{"values", "stdatomic", "atomic_ops", "atomic_layout", "atomic_complex", "atomic_generic", "atomic_gnu", "atomic_oldc", "sync16"} {
		// Not in parallel: a program written while another subtest starts
		// gcc can fail to start ("text file busy").
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			src, obj, bin := "testdata/atomics/"+name+".c", filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
			// gcc calls libatomic to keep the floating-point exception flags
			// of a compound assignment that it has to repeat.
			want := gccOutput(t, src, "-latomic")
			if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
				t.Fatal(err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatal(err)
			}
			if got := runOutput(t, bin); got != want {
				t.Errorf("got:\n%swant:\n%s", got, want)
			}
		})
	}
}

// TestAtomicThreads: eight threads of a program linked with musl work on
// shared objects of 1, 2, 4 and 8 bytes. In threads.c they use the builtins
// and <stdatomic.h>: adding, exchanging, compare-and-swap loops and locks. In
// atomic_threads.c the objects are _Atomic and the threads use ++, --, the
// compound assignments and assignment. In sync16_threads.c the objects are
// __int128 and the threads use the __sync_ builtins. Every total is exact, and
// equal to that of gcc's program.
func TestAtomicThreads(t *testing.T) {
	requireInterop(t)
	for name, total := range map[string]string{
		"threads":        "sync 160000 atomic 480000 narrow 0 44288\n",
		"atomic_threads": "widths 0 21248 320000 -320000 560000\n",
		"sync16_threads": "added 0000000000000270fffffffffffd8f00\n",
	} {
		t.Run(name, func(t *testing.T) {
			src := "testdata/atomics/" + name + ".c"
			// The programs include <stdatomic.h>, which musl does not have: it is
			// the compiler's, on the include path of every program for musl.
			bin := linkMusl(t, compileForMusl(t, src))
			want := gccOutput(t, src, "-pthread", "-latomic")
			if !strings.Contains(want, total) || !strings.Contains(want, "torn 0\n") {
				t.Fatalf("gcc's program prints\n%s", want)
			}
			for round := 0; round < 3; round++ {
				if got := runOutput(t, bin); got != want {
					t.Fatalf("round %d: got\n%swant\n%s", round, got, want)
				}
			}
		})
	}
}

// TestAtomicLockFreeSize: __atomic_is_lock_free with a size known only when
// the program runs. gcc calls libatomic for it, so the values are gaston's
// own: the sizes it handles inline.
func TestAtomicLockFreeSize(t *testing.T) {
	requireInterop(t)
	dir := t.TempDir()
	src, obj, bin := filepath.Join(dir, "p.c"), filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	prog := `#include <stdio.h>
int main(void) {
	volatile unsigned long n;
	volatile signed char small = -1;
	for (n = 0; n < 18; n++)
		printf("%d", __atomic_is_lock_free(n, 0));
	n = 1UL << 63;
	printf(" %d %d %d\n", __atomic_is_lock_free(n, 0), __atomic_is_lock_free(small, 0), __atomic_is_lock_free(small + 5, 0));
	return 0;
}
`
	if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got, want := runOutput(t, bin), "011010001000000000 0 0 1\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAtomicErrors: what the builtins cannot do is a compile error. With
// GASTON_CHECK_GCC set, gcc must fail to build each program too, be it in the
// compiler or for want of libatomic, except where gccBuilds says that it has
// code of its own.
func TestAtomicErrors(t *testing.T) {
	const decls = "struct three { char c[3]; }; struct big { long a, b; };\n" +
		"int i; long l; _Bool b; double d; __int128 w; struct three s3; struct big s16; void *vp; int f(void);\n"
	for _, tt := range []struct {
		name, body, want string
		gccBuilds        bool
	}{
		// Of the builtins on 16 bytes gcc has the __sync_ forms alone without
		// libatomic, and so does gaston (TestAtomicInt128).
		{"int128 load", "return __atomic_load_n(&w, 5) != 0;", "'__atomic_load_n': an object of 16 bytes needs the locks of libatomic, which is not provided; 1, 2, 4 and 8 bytes are done inline (the __sync_ builtins work on __int128)", false},
		{"int128 add", "__atomic_fetch_add(&w, 1, 5);", "'__atomic_fetch_add': an object of 16 bytes needs the locks of libatomic, which is not provided", false},
		{"int128 swap", "__int128 e = 0; __atomic_compare_exchange_n(&w, &e, 1, 0, 5, 5);", "'__atomic_compare_exchange_n': an object of 16 bytes needs the locks of libatomic, which is not provided", false},
		// gcc compiles these to calls of libatomic's functions of the same names.
		{"sized load", "return __atomic_load_16(&w, 5) != 0;", "'__atomic_load_16': an object of 16 bytes needs the locks of libatomic, which is not provided", false},
		{"sized add", "__atomic_fetch_add_16(&w, 1, 5);", "'__atomic_fetch_add_16': an object of 16 bytes needs the locks of libatomic, which is not provided", false},
		{"sized swap", "__int128 e = 0; __atomic_compare_exchange_16(&w, &e, 1, 0, 5, 5);", "'__atomic_compare_exchange_16': an object of 16 bytes needs the locks of libatomic, which is not provided", false},
		{"struct of 16", "struct big r; __atomic_load(&s16, &r, 5);", "'__atomic_load': an object of 16 bytes needs the locks of libatomic, which is not provided", false},
		{"struct of 16, sync", "__sync_fetch_and_add(&s16, 1);", "'__sync_fetch_and_add': argument 1 points to neither an integer nor a pointer", false},
		{"struct of 3", "struct three r; __atomic_exchange(&s3, &s3, &r, 5);", "'__atomic_exchange': an object of 3 bytes needs the locks of libatomic, which is not provided; 1, 2, 4 and 8 bytes are done inline", false},
		{"double", "__atomic_fetch_add(&d, 1, 5);", "'__atomic_fetch_add': argument 1 points to neither an integer nor a pointer", false},
		{"struct by value", "__atomic_store_n(&s3, 0, 5);", "'__atomic_store_n': argument 1 points to neither an integer nor a pointer", false},
		{"bool arithmetic", "__atomic_fetch_add(&b, 1, 5);", "'__atomic_fetch_add': argument 1 points to a _Bool, which has no arithmetic", false},
		{"not a pointer", "__sync_fetch_and_add(i, 1);", "'__sync_fetch_and_add': argument 1 is not a pointer to an object", false},
		{"void pointer", "__atomic_load_n(vp, 5);", "'__atomic_load_n': argument 1 points to a type without a size", false},
		{"function", "__sync_lock_release(f);", "'__sync_lock_release': argument 1 is not a pointer to an object", false},
		{"too few", "__atomic_load_n(&i);", "'__atomic_load_n': expects 2 arguments, has 1", false},
		{"too many", "__sync_synchronize(1);", "'__sync_synchronize': expects 0 arguments, has 1", false},
		{"size mismatch", "__atomic_load(&i, &l, 5);", "'__atomic_load': size mismatch in argument 2", false},
		{"order", "__atomic_load_n(&i, s3);", "'__atomic_load_n': argument 2 is not a number", false},
		{"value", "__atomic_store_n(&i, s3, 5);", "'__atomic_store_n': argument 2 is not a scalar", false},
		{"lock free size", "return __atomic_always_lock_free(i, 0);", "'__atomic_always_lock_free': the size is not a constant", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := decls + "int main(void) { " + tt.body + " return 0; }\n"
			if got := compileError(t, src); !strings.Contains(got, tt.want) {
				t.Errorf("got error %q, want %q", got, tt.want)
			}
			if os.Getenv("GASTON_CHECK_GCC") != "" {
				dir := t.TempDir()
				file := filepath.Join(dir, "p.c")
				if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command("gcc", "-w", "-o", filepath.Join(dir, "p"), file).CombinedOutput()
				if (err == nil) != tt.gccBuilds {
					t.Errorf("gcc: %v, want success: %v\n%s", err, tt.gccBuilds, out)
				}
			}
		})
	}
}

// TestAtomicMacros: the predefined macros say what the builtins do.
func TestAtomicMacros(t *testing.T) {
	src := "#include <stdatomic.h>\n" +
		"#if __GCC_HAVE_SYNC_COMPARE_AND_SWAP_1 + __GCC_HAVE_SYNC_COMPARE_AND_SWAP_2 + __GCC_HAVE_SYNC_COMPARE_AND_SWAP_4 + __GCC_HAVE_SYNC_COMPARE_AND_SWAP_8 == 4\nint small;\n#endif\n" +
		"#ifdef __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16\nint sixteen;\n#endif\n" +
		"#if ATOMIC_INT_LOCK_FREE == 2 && ATOMIC_LLONG_LOCK_FREE == 2 && ATOMIC_POINTER_LOCK_FREE == 2 && ATOMIC_CHAR_LOCK_FREE == 2\nint lockfree;\n#endif\n"
	out, err := newPreprocessor(nil, nil).Preprocess(src, "a.c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "int small;") || !strings.Contains(out, "int lockfree;") || !strings.Contains(out, "int sixteen;") {
		t.Errorf("got:\n%s", out)
	}
}

// TestAtomicPlan9: the Plan 9 backend has no atomic operations and says so.
func TestAtomicPlan9(t *testing.T) {
	lex := newLexer("int i; int main(void) { return __sync_fetch_and_add(&i, 1); }\n", "test.c")
	yyParse(lex)
	if lex.errors > 0 {
		t.Fatal(lex.firstError)
	}
	if err := semCheck(lex.result, false); err != nil {
		t.Fatal(err)
	}
	err := checkPlan9(genIR(lex.result))
	if err == nil || !strings.Contains(err.Error(), "-asm: main: the atomic builtins are not supported") {
		t.Errorf("got error %v", err)
	}
}

// atomicFarProgram is a function of more than 1 MiB with atomic operations at
// both ends and inside: the branches of their loops take the far form.
func atomicFarProgram() string {
	var b strings.Builder
	b.WriteString(`#include <stdio.h>
unsigned long big(int n, int *p, long *shared, unsigned char *b) {
	unsigned long s = 0;
	int i;
	long e;
	for (i = 0; i < n; i++) {
		s += __sync_fetch_and_add(shared, i);
		e = *shared;
		if (!__atomic_compare_exchange_n(shared, &e, e * 3, 0, 5, 5))
			s += 1000;
`)
	for k := 0; k < 9000; k++ {
		fmt.Fprintf(&b, "\t\ts += p[%d] + (s << %d) + i;\n", k&7, 1+k%3)
		if k%1500 == 0 {
			b.WriteString("\t\ts += __atomic_fetch_xor(b, (unsigned char)s, 5); e = 77;\n" +
				"\t\ts += __atomic_compare_exchange_n(shared, &e, 5, 0, 5, 5) + e;\n")
		}
	}
	b.WriteString(`		s ^= __sync_val_compare_and_swap(b, *b, i);
	}
	return s;
}
int main(void) {
	int v[8] = {3, 1, 4, 1, 5, 9, 2, 6};
	long sh = 7;
	unsigned char b = 200;
	unsigned long r = big(3, v, &sh, &b);
	printf("%lu %ld %d\n", r, sh, b);
	return 0;
}
`)
	return b.String()
}

// TestAtomicFarFunction: the loops of the atomic operations in a function
// that is larger than their branches reach.
func TestAtomicFarFunction(t *testing.T) {
	requireInterop(t)
	dir := t.TempDir()
	src, obj, bin := filepath.Join(dir, "p.c"), filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
	if err := os.WriteFile(src, []byte(atomicFarProgram()), 0o644); err != nil {
		t.Fatal(err)
	}
	want := gccOutput(t, src)
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	if _, largest := textSizes(t, obj); largest < 1<<20 {
		t.Fatalf("the function has %d bytes", largest)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, bin); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
