package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
		case strings.Contains(elem, "short"):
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
			isInt := elem != "float" && elem != "double"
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
