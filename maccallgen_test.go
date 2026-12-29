package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// maccallgen_test.go: functions with signatures made at random, for the tests
// of a calling convention between two compilers (GAST-148).
//
// A program is two files. One defines functions; each adds every argument that
// it gets into a number, prints the number, and returns a value made of it. The
// other calls each function with values that the generator chose and prints
// what came back. So the output tells whether every argument and every result
// arrived, in both directions, and two programs from the same seed print the
// same if their compilers agree about where each one travels.

// leaf is a part of a value that is a number: the value itself, or a member of
// a structure at any depth.
type leaf struct {
	path string // what follows the name of the value: "", ".a", ".b[2]"
	kind byte   // 'i' an integer, 'f' a floating value, 'w' of 128 bits, 'b' a bool
	typ  string // its type
}

// callType is a type that an argument or a result can have.
type callType struct {
	name   string // as C names it
	leaves []leaf
	named  bool // only where a parameter is declared: "..." would promote it
}

func scalarCall(name string, kind byte, named bool) callType {
	return callType{name: name, leaves: []leaf{{"", kind, name}}, named: named}
}

// callStructs are the structures, in C. They are chosen for where they travel:
// in one or two general registers, in floating registers, by reference; with
// the alignment of 16 bytes; and for what is left over in their last word.
const callStructs = `
struct s1 { char a; };
struct s2 { short a; char b; };
struct s3 { char a[3]; };
struct s4 { int a; char b; };
struct s5 { int a, b, c; };
struct s6 { long a; char b; };
struct s7 { long a, b; int c; };
struct s8 { float a, b; };
struct s9 { float a, b, c; };
struct s10 { double a, b, c, d; };
struct s11 { double a; float b; };
struct s12 { __int128 a; };
struct s13 { char a; __int128 b; };
struct s14 { float a; int b; };
struct s15 { double a[2]; };
struct s16 { long double a, b; };
struct s17 { struct s8 a; float b; };
struct s18 { unsigned a : 3; int b : 12; long c : 40; };
struct __attribute__((packed)) s19 { char a; int b; };
struct s20 { float a[4]; };
struct s21 { double a; };
struct s22 { char a[16]; };
struct s23 { char a[17]; };
union u1 { long a; int b; };
`

// callTypes are the types that the generator takes from.
var callTypes = func() []callType {
	types := []callType{
		scalarCall("char", 'i', true), scalarCall("signed char", 'i', true), scalarCall("unsigned char", 'i', true),
		scalarCall("short", 'i', true), scalarCall("unsigned short", 'i', true), scalarCall("_Bool", 'b', true),
		scalarCall("float", 'f', true),
		scalarCall("int", 'i', false), scalarCall("unsigned", 'i', false), scalarCall("long", 'i', false),
		scalarCall("unsigned long", 'i', false), scalarCall("long long", 'i', false),
		scalarCall("double", 'f', false), scalarCall("long double", 'f', false),
		scalarCall("__int128", 'w', false), scalarCall("unsigned __int128", 'w', false),
	}
	structure := func(name string, leaves ...leaf) { types = append(types, callType{name: name, leaves: leaves}) }
	l := func(path string, kind byte, typ string) leaf { return leaf{path, kind, typ} }
	structure("struct s1", l(".a", 'i', "char"))
	structure("struct s2", l(".a", 'i', "short"), l(".b", 'i', "char"))
	structure("struct s3", l(".a[0]", 'i', "char"), l(".a[1]", 'i', "char"), l(".a[2]", 'i', "char"))
	structure("struct s4", l(".a", 'i', "int"), l(".b", 'i', "char"))
	structure("struct s5", l(".a", 'i', "int"), l(".b", 'i', "int"), l(".c", 'i', "int"))
	structure("struct s6", l(".a", 'i', "long"), l(".b", 'i', "char"))
	structure("struct s7", l(".a", 'i', "long"), l(".b", 'i', "long"), l(".c", 'i', "int"))
	structure("struct s8", l(".a", 'f', "float"), l(".b", 'f', "float"))
	structure("struct s9", l(".a", 'f', "float"), l(".b", 'f', "float"), l(".c", 'f', "float"))
	structure("struct s10", l(".a", 'f', "double"), l(".b", 'f', "double"), l(".c", 'f', "double"), l(".d", 'f', "double"))
	structure("struct s11", l(".a", 'f', "double"), l(".b", 'f', "float"))
	structure("struct s12", l(".a", 'w', "__int128"))
	structure("struct s13", l(".a", 'i', "char"), l(".b", 'w', "__int128"))
	structure("struct s14", l(".a", 'f', "float"), l(".b", 'i', "int"))
	structure("struct s15", l(".a[0]", 'f', "double"), l(".a[1]", 'f', "double"))
	structure("struct s16", l(".a", 'f', "long double"), l(".b", 'f', "long double"))
	structure("struct s17", l(".a.a", 'f', "float"), l(".a.b", 'f', "float"), l(".b", 'f', "float"))
	structure("struct s18", l(".a", 'i', "unsigned"), l(".b", 'i', "int"), l(".c", 'i', "long"))
	structure("struct s19", l(".a", 'i', "char"), l(".b", 'i', "int"))
	structure("struct s20", l(".a[0]", 'f', "float"), l(".a[1]", 'f', "float"), l(".a[2]", 'f', "float"), l(".a[3]", 'f', "float"))
	structure("struct s21", l(".a", 'f', "double"))
	structure("struct s22", l(".a[0]", 'i', "char"), l(".a[7]", 'i', "char"), l(".a[8]", 'i', "char"), l(".a[15]", 'i', "char"))
	structure("struct s23", l(".a[0]", 'i', "char"), l(".a[8]", 'i', "char"), l(".a[16]", 'i', "char"))
	structure("union u1", l(".a", 'i', "long"))
	return types
}()

// callMacros add a leaf into h.
const callMacros = `
void putl(long v);
#define I(x) (h = h * 31 + (unsigned long)(long)(x))
#define B(x) (h = h * 31 + ((x) ? 7 : 3))
#define F(x) (h = h * 31 + (unsigned long)(long)((x) * 8))
#define W(x) (I((unsigned long)((unsigned __int128)(x) >> 64)), I((unsigned long)(x)))
`

// fold is the statement that adds the leaves of the value named v into h.
func (ct callType) fold(v string) string {
	var b strings.Builder
	for _, l := range ct.leaves {
		macro := map[byte]string{'i': "I", 'b': "B", 'f': "F", 'w': "W"}[l.kind]
		fmt.Fprintf(&b, " %s(%s%s);", macro, v, l.path)
	}
	return b.String()
}

// assign is the statements that give the leaves of the variable v the values
// that value makes, one for each call of it.
func (ct callType) assign(v string, value func(l leaf) string) string {
	var b strings.Builder
	for _, l := range ct.leaves {
		fmt.Fprintf(&b, " %s%s = %s;", v, l.path, value(l))
	}
	return b.String()
}

// callProgram writes the two files of the program of a seed. Each function has
// up to 14 declared parameters, so that some travel on the stack; one in three
// is variadic, with up to 8 more arguments. Without longDouble no value is a
// long double or has one: gaston's for Linux without -musl is not gcc's.
func callProgram(seed int64, functions int, longDouble bool) (caller, callee string) {
	r := rand.New(rand.NewSource(seed))
	pick := func(unnamed bool) callType {
		for {
			ct := callTypes[r.Intn(len(callTypes))]
			if unnamed && ct.named || !longDouble && (ct.name == "long double" || ct.name == "struct s16") {
				continue
			}
			return ct
		}
	}
	// constant is a value of a leaf's type, as the caller writes it.
	constant := func(l leaf) string {
		switch l.kind {
		case 'b':
			return strconv.Itoa(r.Intn(2))
		case 'f':
			return fmt.Sprintf("(%s)%d / 8", l.typ, r.Intn(1<<14)-(1<<13))
		case 'w':
			return fmt.Sprintf("(%s)(((unsigned __int128)%#xUL << 64) | %#xUL)", l.typ, r.Uint64(), r.Uint64())
		}
		return fmt.Sprintf("(%s)%#xUL", l.typ, r.Uint64())
	}
	// result is a value of a leaf's type that the function makes of h.
	n := 0
	result := func(l leaf) string {
		n++
		switch l.kind {
		case 'b':
			return fmt.Sprintf("(h >> %d) & 1", n%16)
		case 'f':
			return fmt.Sprintf("(%s)((long)((h + %d) %% 4096) - 2048) / 8", l.typ, n)
		case 'w':
			return fmt.Sprintf("(%s)(((unsigned __int128)(h + %d) << 64) | (h ^ %d))", l.typ, n, n)
		}
		return fmt.Sprintf("(%s)(h + %d)", l.typ, n)
	}

	var defs, calls, protos strings.Builder
	for f := range functions {
		ret := pick(false)
		void := r.Intn(8) == 0
		retName := ret.name
		if void {
			retName = "void"
		}
		variadic := r.Intn(3) == 0
		params := make([]callType, r.Intn(15))
		if variadic && len(params) == 0 {
			params = make([]callType, 1)
		}
		for i := range params {
			params[i] = pick(false)
		}
		var extra []callType
		if variadic {
			extra = make([]callType, r.Intn(9))
			for i := range extra {
				extra[i] = pick(true)
			}
		}

		var decl []string
		for i, p := range params {
			decl = append(decl, fmt.Sprintf("%s a%d", p.name, i))
		}
		switch {
		case variadic:
			decl = append(decl, "...")
		case len(decl) == 0:
			decl = []string{"void"}
		}
		proto := fmt.Sprintf("%s f%d(%s)", retName, f, strings.Join(decl, ", "))
		protos.WriteString(proto + ";\n")

		// The function.
		fmt.Fprintf(&defs, "%s\n{\n\tunsigned long h = %d;\n", proto, f+1)
		for i, p := range params {
			fmt.Fprintf(&defs, "\t%s\n", strings.TrimSpace(p.fold(fmt.Sprintf("a%d", i))))
		}
		if variadic {
			fmt.Fprintf(&defs, "\t__builtin_va_list ap;\n\t__builtin_va_start(ap, a%d);\n", len(params)-1)
			for i, p := range extra {
				fmt.Fprintf(&defs, "\t{ %s v%d = __builtin_va_arg(ap, %s);%s }\n", p.name, i, p.name, p.fold(fmt.Sprintf("v%d", i)))
			}
			defs.WriteString("\t__builtin_va_end(ap);\n")
		}
		defs.WriteString("\tputl(h);\n")
		if !void {
			fmt.Fprintf(&defs, "\t{ %s r;%s return r; }\n", ret.name, ret.assign("r", result))
		}
		defs.WriteString("}\n\n")

		// Its call.
		fmt.Fprintf(&calls, "static void call%d(void)\n{\n\tunsigned long h = 0;\n", f)
		var args []string
		for i, p := range append(append([]callType{}, params...), extra...) {
			fmt.Fprintf(&calls, "\t%s x%d;%s\n", p.name, i, p.assign(fmt.Sprintf("x%d", i), constant))
			args = append(args, fmt.Sprintf("x%d", i))
		}
		if void {
			fmt.Fprintf(&calls, "\tf%d(%s);\n", f, strings.Join(args, ", "))
		} else {
			fmt.Fprintf(&calls, "\t{ %s r = f%d(%s);%s }\n", ret.name, f, strings.Join(args, ", "), ret.fold("r"))
		}
		calls.WriteString("\tputl(h);\n}\n\n")
	}
	head := callMacros + callStructs
	var main strings.Builder
	main.WriteString("int main(void)\n{\n")
	for f := range functions {
		fmt.Fprintf(&main, "\tcall%d();\n", f)
	}
	main.WriteString("\treturn 0;\n}\n")
	return head + protos.String() + "\n" + calls.String() + main.String(), head + defs.String()
}

// checkCallPrograms makes programs from the seeds and requires of every pair of
// the compilers that it prints what the first compiler prints with itself. run
// makes a program of two files and runs it.
func checkCallPrograms(t *testing.T, run func(*testing.T, []string, []abiCC) string, ccs []abiCC, seeds []int64, functions int, longDouble bool) {
	t.Helper()
	dir, err := os.MkdirTemp(testTmp, "callgen-")
	if err != nil {
		t.Fatal(err)
	}
	for _, seed := range seeds {
		t.Run(fmt.Sprint("seed", seed), func(t *testing.T) {
			caller, callee := callProgram(seed, functions, longDouble)
			srcs := []string{filepath.Join(dir, fmt.Sprintf("caller%d.c", seed)), filepath.Join(dir, fmt.Sprintf("callee%d.c", seed))}
			for i, text := range []string{caller, callee} {
				if err := os.WriteFile(srcs[i], []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := run(t, srcs, []abiCC{ccs[0], ccs[0]})
			if lines := strings.Count(want, "\n"); lines != 2*functions {
				t.Fatalf("%s with itself prints %d lines, want %d", ccs[0].name, lines, 2*functions)
			}
			for i, a := range ccs {
				for j, b := range ccs {
					if i == 0 && j == 0 {
						continue
					}
					if got := run(t, srcs, []abiCC{a, b}); got != want {
						t.Errorf("%s calls %s: not what %s prints with itself: %s\nThe line is of function %d; an odd line is what the function got, "+
							"an even one what came back. The files are kept: %s", a.name, b.name, ccs[0].name, firstDifference(got, want),
							firstDifferentLine(got, want)/2, strings.Join(srcs, " "))
						keepTestFiles(t, dir)
					}
				}
			}
		})
	}
}

// firstDifferentLine is the number of the first line that differs, from 0.
func firstDifferentLine(got, want string) int {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range g {
		if i >= len(w) || g[i] != w[i] {
			return i
		}
	}
	return len(g)
}

// keepTestFiles copies the directory out of the one that the tests remove.
func keepTestFiles(t *testing.T, dir string) {
	t.Helper()
	keep := filepath.Join(os.TempDir(), "gaston-callgen-failed")
	os.RemoveAll(keep)
	if err := os.CopyFS(keep, os.DirFS(dir)); err == nil {
		t.Logf("copied to %s", keep)
	}
}

// callSeeds are the seeds of a test: 1 to n, or as many as GASTON_CALL_SEEDS
// says, for a longer search.
func callSeeds(n int) []int64 {
	if more, err := strconv.Atoi(os.Getenv("GASTON_CALL_SEEDS")); err == nil && more > 0 {
		n = more
	}
	seeds := make([]int64, n)
	for i := range seeds {
		seeds[i] = int64(i + 1)
	}
	return seeds
}

// TestMacOSCallRandom: functions with random signatures between gaston and
// clang, for the calling convention of macOS.
func TestMacOSCallRandom(t *testing.T) {
	requireMacInterop(t)
	ccs := []abiCC{abiClangMac("-O0"), abiGastonMac(), abiClangMac("-O2")}
	checkCallPrograms(t, runABIPaths, ccs, callSeeds(12), 12, true)
}

// TestABICallRandom: the same between gaston and gcc, for AAPCS64, which the
// generator is as good for.
func TestABICallRandom(t *testing.T) {
	requireInterop(t)
	ccs := []abiCC{abiGcc("-O0"), abiGaston(), abiGcc("-O2")}
	checkCallPrograms(t, runABIPaths, ccs, callSeeds(12), 12, false)
}
