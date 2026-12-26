package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The tests of vectors run a program as gcc and as gaston compiles it, both
// linked by gcc with the host's C library, and compare what the two print.

// hostRun compiles src with cc and returns the output of the program.
func hostRun(t *testing.T, cc abiCC, src string) string {
	t.Helper()
	dir, err := os.MkdirTemp(testTmp, "vector-")
	if err != nil {
		t.Fatal(err)
	}
	file, obj, bin := filepath.Join(dir, "t.c"), filepath.Join(dir, "t.o"), filepath.Join(dir, "t")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cc.compile(file, obj); err != nil {
		t.Fatalf("%s: %v", cc.name, err)
	}
	return linkRun(t, bin, obj)
}

// linkRun links the objects with gcc and returns the output of the program.
func linkRun(t *testing.T, bin string, objs ...string) string {
	t.Helper()
	if out, err := exec.Command("gcc", append(objs, "-o", bin, "-lm")...).CombinedOutput(); err != nil {
		t.Fatalf("link: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatalf("run %s: %v", bin, err)
	}
	return string(out)
}

// hostGcc is gcc without optimization, whose code does what the source says.
func hostGcc(flags ...string) abiCC {
	return abiCC{"gcc", func(src, obj string) error {
		out, err := exec.Command("gcc", append(append([]string{"-c", "-w", "-o", obj}, flags...), src)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%v\n%s", err, out)
		}
		return nil
	}}
}

// checkVectorProgram compares the output of src with that of gcc's program.
func checkVectorProgram(t *testing.T, src string, flags ...string) {
	t.Helper()
	requireInterop(t)
	want := hostRun(t, hostGcc(flags...), src)
	if got := hostRun(t, abiGaston(), src); got != want {
		t.Errorf("not as gcc's program:\n%s", firstDifference(got, want))
	}
}

// vectorElemC are the element types in C.
var vectorElemC = []string{
	"char", "signed char", "unsigned char", "short", "unsigned short", "int", "unsigned", "long", "unsigned long",
	"long long", "unsigned long long", "__int128", "unsigned __int128", "float", "double",
	"_Float16", "__fp16", "__bf16",
}

const vectorPrelude = `
int printf(const char *, ...);
void *memcpy(void *, const void *, unsigned long);
int memcmp(const void *, const void *, unsigned long);
static unsigned long seed = 88172645463325252UL;
static unsigned long rnd(void) { seed ^= seed << 13; seed ^= seed >> 7; seed ^= seed << 17; return seed; }
static unsigned long hash;
static void add(const void *p, unsigned long n) {
	const unsigned char *b = p;
	while (n--) hash = (hash ^ *b++) * 1099511628211UL;
}
static void show(const char *what) { printf("%s %016lx\n", what, hash); hash = 14695981039346656037UL; }
/* bytes with many zeros, ones and values at the ends of the ranges */
static void fill(void *p, unsigned long n, unsigned size) {
	unsigned char *b = p;
	for (unsigned long i = 0; i < n; i += size) {
		unsigned long r = rnd();
		for (unsigned k = 0; k < size; k++) {
			switch (r & 7) {
			case 0: b[i + k] = 0; break;
			case 1: b[i + k] = 0xff; break;
			case 2: b[i + k] = k == size - 1 ? 0x80 : 0; break;
			case 3: b[i + k] = k == size - 1 ? 0x7f : 0xff; break;
			case 4: b[i + k] = k == 0 ? r >> 8 & 3 : 0; break;
			default: b[i + k] = rnd() >> 11; break;
			}
		}
	}
}
`

// TestVectorOperators runs every operator on vectors of every element type
// and of every size from one element to 64 bytes.
func TestVectorOperators(t *testing.T) {
	size := func(elem string) int {
		switch {
		case strings.Contains(elem, "char"):
			return 1
		case strings.Contains(elem, "short"), strings.HasSuffix(elem, "16"):
			return 2
		case elem == "int", elem == "unsigned", elem == "float":
			return 4
		case strings.Contains(elem, "128"):
			return 16
		}
		return 8
	}
	for _, elem := range vectorElemC {
		t.Run(strings.ReplaceAll(elem, " ", "_"), func(t *testing.T) {
			t.Parallel()
			var b, calls strings.Builder
			b.WriteString(vectorPrelude)
			es := size(elem)
			isInt := elem != "float" && elem != "double" && !strings.HasSuffix(elem, "16")
			unsigned := strings.Contains(elem, "unsigned") || elem == "char"
			for bytes := es; bytes <= 64; bytes *= 2 {
				v := fmt.Sprintf("v%d", bytes)
				fmt.Fprintf(&b, "typedef %s %s __attribute__((vector_size(%d)));\n", elem, v, bytes)
				fmt.Fprintf(&b, "static void t%d(void) {\n\tfor (int round = 0; round < 40; round++) {\n", bytes)
				fmt.Fprintf(&b, "\t\t%s a, b, c, r; %s x;\n\t\tfill(&a, %d, %d); fill(&b, %d, %d); fill(&x, %d, %d);\n", v, elem, bytes, es, bytes, es, es, es)
				do := func(expr string) {
					fmt.Fprintf(&b, "\t\tr = %s; add(&r, sizeof r);\n", expr)
				}
				for _, op := range []string{"+", "-", "*"} {
					do("a " + op + " b")
					do("a " + op + " x")
					do("x " + op + " a")
					fmt.Fprintf(&b, "\t\tr = a; r %s= b; add(&r, sizeof r); r %s= x; add(&r, sizeof r);\n", op, op)
				}
				for _, op := range []string{"<", "<=", ">", ">=", "==", "!="} {
					fmt.Fprintf(&b, "\t\t{ __typeof__(a %s b) m = a %s b; add(&m, sizeof m); m = x %s a; add(&m, sizeof m); m = a %s a; add(&m, sizeof m); }\n", op, op, op, op)
				}
				do("-a")
				do("+a")
				do("a++")
				do("a")
				do("--a")
				if !isInt {
					do("a / b")
					do("x / a")
				} else {
					for _, op := range []string{"&", "|", "^"} {
						do("a " + op + " b")
						do("a " + op + " x")
					}
					do("~a")
					fmt.Fprintf(&b, "\t\tc = b & %d;\n", 8*es-1)
					do("a << c")
					do("a >> c")
					do("a << (round % 8)")
					do("a >> (round % 8)")
					do("x >> c")
					// No division by zero, nor of the least number by -1.
					if unsigned {
						fmt.Fprintf(&b, "\t\tc = b | 1;\n")
					} else {
						fmt.Fprintf(&b, "\t\tc = (b & 0x7f) | 1;\n")
					}
					do("a / c")
					do("a % c")
					do("a / 3")
				}
				fmt.Fprintf(&b, "\t\tfor (int i = 0; i < %d; i++) { r[i] = b[%d - i]; r[i] += a[i]; }\n\t\tadd(&r, sizeof r);\n", bytes/es, bytes/es-1)
				fmt.Fprintf(&b, "\t}\n\tshow(\"%s %d\");\n}\n", elem, bytes)
				fmt.Fprintf(&calls, "\tt%d();\n", bytes)
			}
			fmt.Fprintf(&b, "int main(void) {\n%s\treturn 0;\n}\n", calls.String())
			checkVectorProgram(t, b.String())
		})
	}
}

// vectorCallTypes are types that arguments and results have in
// TestVectorCalls: vectors of every size, and structures and unions that are,
// or just are not, homogeneous vector aggregates. None has padding.
const vectorCallTypes = `
#define V(name, elem, size) typedef elem name __attribute__((vector_size(size)));
V(c1, char, 1) V(c2, char, 2) V(c4, char, 4) V(c8, char, 8) V(c16, signed char, 16) V(c32, unsigned char, 32)
V(s2, short, 2) V(s4, short, 4) V(s8, short, 8) V(s16, short, 16)
V(i4, int, 4) V(i8, int, 8) V(i16, int, 16) V(i32, unsigned, 32) V(i64, int, 64)
V(l8, long, 8) V(l16, long, 16) V(l32, long, 32) V(x16, __int128, 16)
V(f4, float, 4) V(f8, float, 8) V(f16, float, 16) V(f32, float, 32)
V(d8, double, 8) V(d16, double, 16) V(d32, double, 32)
typedef struct { i16 a; } h1;
typedef struct { i16 a; f16 b; } h2;
typedef struct { c16 a[2]; x16 b; } h3;
typedef struct { d16 a[4]; } h4;
typedef struct { i16 a[5]; } h5;
typedef struct { i8 a; d8 b; } k2;
typedef struct { h2 a; h1 b; } hn;
typedef struct { f8 a; float b, c; } k3;
typedef struct { c8 a; double b; } kd;
typedef struct { i16 a; long b[2]; } m1;
typedef struct { i16 a; i8 b, c; } m2;
typedef struct { f4 a; } sf4;
typedef struct { f4 a, b; } sf44;
typedef struct { c4 a; int b; } sc4;
typedef struct { d32 a; } s32;
typedef union { i16 a; f16 b; } u1;
typedef union { i16 a; h3 b; } u3;
typedef union { i16 a; float b[4]; } um;
typedef union { f8 a; long b; } ul;
typedef struct { float a, b, c; } hf;
typedef struct { long a, b; } pl;
V(e2, _Float16, 2) V(e4, __fp16, 4) V(e8, _Float16, 8) V(e16, __fp16, 16) V(g8, __bf16, 8)
typedef struct { _Float16 a, b, c; } he;
typedef struct { __bf16 a, b; } hb;
`

// TestVectorCalls calls functions with random lists of parameters, named and
// unnamed, between every two of gaston, gcc -O0 and gcc -O1. (At -O2 gcc 13
// loses the parts of an aggregate of vectors that its own va_arg collects.)
func TestVectorCalls(t *testing.T) {
	requireInterop(t)
	names := strings.Fields("c1 c2 c4 c8 c16 c32 s2 s4 s8 s16 i4 i8 i16 i32 i64 l8 l16 l32 x16 f4 f8 f16 f32 d8 d16 d32 " +
		"h1 h2 h3 h4 h5 k2 hn k3 kd m1 m2 sf4 sf44 sc4 s32 u1 u3 um ul hf pl int float double long char __int128 " +
		"e2 e4 e8 e16 g8 he hb _Float16 __fp16 __bf16")
	seed := uint32(7)
	pick := func(n int) int { seed = seed*1103515245 + 12345; return int(seed>>16) % n }
	// A scalar gets no NaN: gaston holds it as a double, which quiets one.
	fillC := func(typ, name string) string {
		if slices.Contains([]string{"float", "_Float16", "__fp16", "__bf16"}, typ) {
			return name + " = (short)rnd();"
		}
		return fmt.Sprintf("fill(&%s, sizeof %s, 1);", name, name)
	}
	var protos, callee, caller strings.Builder
	for f := 0; f < 3*len(names); f++ {
		ret := names[f%len(names)]
		variadic := f%3 == 2
		var params, args, body, locals []string
		for p := 1 + pick(12); p > 0; p-- {
			i, typ := len(args), names[pick(len(names))]
			if i%3 == 1 {
				typ = ret // twice and more, to run out of registers
			}
			if variadic && i > 0 && slices.Contains([]string{"float", "char", "__fp16", "f4", "e2", "e4"}, typ) {
				typ = "double" // gcc's va_arg does not find a vector such as f4 where its call puts it
			}
			locals = append(locals, fmt.Sprintf("\t%s a%d; %s\n", typ, i, fillC(typ, fmt.Sprintf("a%d", i))))
			args = append(args, fmt.Sprintf("a%d", i))
			if variadic && i > 0 {
				body = append(body, fmt.Sprintf("\t{ %s a = __builtin_va_arg(ap, %s); add(&a, sizeof a); }\n", typ, typ))
			} else {
				params = append(params, fmt.Sprintf("%s a%d", typ, i))
				body = append(body, fmt.Sprintf("\tadd(&a%d, sizeof a%d);\n", i, i))
			}
		}
		start, end := "", ""
		if variadic {
			params = append(params, "...")
			start, end = "\t__builtin_va_list ap; __builtin_va_start(ap, a0);\n", "\t__builtin_va_end(ap);\n"
		}
		proto := fmt.Sprintf("%s fn%d(%s)", ret, f, strings.Join(params, ", "))
		protos.WriteString(proto + ";\n")
		fmt.Fprintf(&callee, "%s\n{\n%s%s%s\tshow(\"fn%d\"); %s r; %s return r;\n}\n", proto, start, strings.Join(body, ""), end, f, ret, fillC(ret, "r"))
		fmt.Fprintf(&caller, "static void t%d(void)\n{\n%s\t%s r = fn%d(%s); add(&r, sizeof r); show(\"result %d\");\n", f, strings.Join(locals, ""), ret, f, strings.Join(args, ", "), f)
		if !variadic {
			fmt.Fprintf(&caller, "\t__typeof__(fn%d) *p = fn%d; r = p(%s); add(&r, sizeof r); show(\"pointer %d\");\n", f, f, strings.Join(args, ", "), f)
		}
		caller.WriteString("}\n")
	}
	caller.WriteString("int main(void)\n{\n")
	for f := 0; f < 3*len(names); f++ {
		fmt.Fprintf(&caller, "\tt%d();\n", f)
	}
	caller.WriteString("\treturn 0;\n}\n")
	head := vectorPrelude + vectorCallTypes + protos.String()

	dir, err := os.MkdirTemp(testTmp, "vcalls-")
	if err != nil {
		t.Fatal(err)
	}
	ccs := []abiCC{hostGcc("-O0"), hostGcc("-O1"), abiGaston()}
	ccs[1].name = "gcc-O1"
	objs := make(map[string]string)
	for file, text := range map[string]string{"caller": caller.String(), "callee": callee.String()} {
		src := filepath.Join(dir, file+".c")
		if err := os.WriteFile(src, []byte(head+text), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, cc := range ccs {
			obj := filepath.Join(dir, file+cc.name+".o")
			if err := cc.compile(src, obj); err != nil {
				t.Fatalf("%s: %s: %v", cc.name, file, err)
			}
			objs[file+cc.name] = obj
		}
	}
	want := linkRun(t, filepath.Join(dir, "want"), objs["callergcc"], objs["calleegcc"])
	for _, a := range ccs {
		for _, b := range ccs {
			t.Run(a.name+"_calls_"+b.name, func(t *testing.T) {
				if got := linkRun(t, filepath.Join(dir, a.name+b.name), objs["caller"+a.name], objs["callee"+b.name]); got != want {
					t.Errorf("%s", firstDifference(got, want))
				}
			})
		}
	}
}

// TestVectorDiagnostics compares which of the lines of diagnostics.txt gcc and
// gaston refuse. Each is a file of its own.
func TestVectorDiagnostics(t *testing.T) {
	requireInterop(t)
	bin := driverBin(t)
	text, err := os.ReadFile("testdata/vector/diagnostics.txt")
	if err != nil {
		t.Fatal(err)
	}
	head := "typedef int v4 __attribute__((vector_size(16))), v2 __attribute__((vector_size(8)));\n" +
		"typedef unsigned u4 __attribute__((vector_size(16)));\n" +
		"typedef float f4 __attribute__((vector_size(16)));\n" +
		"typedef long l2 __attribute__((vector_size(16)));\n"
	const include = "#include <arm_neon.h>"
	for i, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		if line == include {
			head += include + "\n"
			continue
		}
		t.Run(fmt.Sprint(i+1), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.WriteFile(dir+"/a.c", []byte(head+line+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var refused [2]bool
			var messages string
			for i, name := range []string{"gcc", bin} {
				cmd := exec.Command(name, "-w", "-c", "a.c", "-o", "a.o")
				cmd.Dir = dir
				out, err := cmd.CombinedOutput()
				refused[i] = err != nil
				messages += string(out)
				if err != nil && !strings.Contains(string(out), "a.c:") {
					t.Errorf("%s of %s: %v\n%s", line, name, err, out)
				}
			}
			if refused[0] != refused[1] {
				t.Errorf("%s: refused %v, by gcc %v\n%s", line, refused[1], refused[0], messages)
			}
		})
	}
}
