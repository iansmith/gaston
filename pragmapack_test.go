package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// packPrograms are the programs of testdata/pack; those marked run with musl
// too, where long double is not gcc's.
var packPrograms = []struct {
	name string
	musl bool
}{
	{"pack_matrix", false}, // sizeof, _Alignof and offsetof under every setting
	{"pack_stack", true},   // what each form of the pragma does to the limit
	{"pack_access", true},  // members read and written where the pragma put them
}

// TestPragmaPack: structures and unions laid out under #pragma pack have gcc's
// sizes, alignments and offsets, the forms of the pragma do to the limit what
// gcc's do, and members are read and written where they are.
func TestPragmaPack(t *testing.T) {
	requireInterop(t)
	libPath := buildLibgastonc(t)
	for _, p := range packPrograms {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			src, obj, bin := "testdata/pack/"+p.name+".c", filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
			want := gccOutput(t, src)
			if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
				t.Fatal(err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatal(err)
			}
			if got := runOutput(t, bin); got != want {
				t.Errorf("%s\n%s", p.name, firstDifference(got, want))
			}
			if !p.musl {
				return
			}
			if got := runOutput(t, linkMusl(t, compileForMusl(t, src))); got != want {
				t.Errorf("%s with musl\n%s", p.name, firstDifference(got, want))
			}
		})
	}
}

// packWarnings are pragmas gcc warns about, each with what it says. All but
// the first two and the one with junk at its end change nothing.
var packWarnings = []struct{ pragma, says string }{
	{"pack(3)", "alignment must be a small power of two, not 3"},
	{"pack(push, 32)", "alignment must be a small power of two, not 32"},
	{"pack(push, 1, 2, 3)", "malformed '#pragma pack(push[, id][, <n>])' - ignored"},
	{"pack(push", "malformed '#pragma pack(push[, id][, <n>])' - ignored"},
	{"pack(pop, 4)", "malformed '#pragma pack(pop[, id])' - ignored"},
	{"pack(pop, a, b)", "malformed '#pragma pack(pop[, id])' - ignored"},
	{"pack 4", "missing '(' after '#pragma pack' - ignored"},
	{"pack", "missing '(' after '#pragma pack' - ignored"},
	{"pack(foo)", "unknown action 'foo' for '#pragma pack' - ignored"},
	{"pack(1.0)", "invalid constant in '#pragma pack' - ignored"},
	{"pack(4,", "malformed '#pragma pack' - ignored"},
	{"pack(pop)", "'#pragma pack (pop)' encountered without matching '#pragma pack (push)'"},
	{"pack(pop, nosuch)", "'#pragma pack (pop)' encountered without matching '#pragma pack (push)'"},
	{"pack(2) junk", "junk at end of '#pragma pack'"},
}

// TestPragmaPackWarnings: a #pragma pack that gcc does not take is no error;
// gaston says of it what gcc says, in the class -Wpragmas. A pop with a name
// that no push gave says so, and the forms gcc takes say nothing.
func TestPragmaPackWarnings(t *testing.T) {
	bin := driverBin(t)
	files := map[string]string{
		"named.c": "#pragma pack(push, a, 1)\n#pragma pack(pop, b)\nint x;\n",
		"quiet.c": "#pragma pack(push, a, 1)\n#pragma pack(push, 2, b)\n#pragma pack(0x4)\n#pragma pack(8u)\n" +
			"#pragma pack(pop, a)\n#pragma pack(push)\n#pragma pack()\n#pragma pack(16)\n#pragma pack(0)\n#pragma pack(pop)\n" +
			"_Pragma(\"pack(push, 1)\") _Pragma(\"pack(pop)\") int x;\n",
	}
	want := map[string]string{
		"named.c": "'#pragma pack(pop, b)' encountered without matching '#pragma pack(push, b)'",
		"quiet.c": "",
	}
	for i, w := range packWarnings {
		name := "w" + strconv.Itoa(i) + ".c"
		files[name] = "#pragma " + w.pragma + "\nint x;\n"
		want[name] = w.says
	}
	dir := tree(t, files)
	for name, says := range want {
		for _, compiler := range []string{bin, "gcc"} {
			if compiler == "gcc" && !checkGcc() {
				continue
			}
			got := runIn(t, dir, compiler, "-c", "-o", os.DevNull, name)
			n := strings.Count(got.stderr, "warning: ")
			switch {
			case got.status != 0:
				t.Errorf("%s: %s %q fails\n%s", compiler, name, files[name], got.stderr)
			case says == "" && n != 0:
				t.Errorf("%s: %s %q\n%s", compiler, name, files[name], got.stderr)
			case says != "" && (n != 1 || !strings.Contains(got.stderr, "warning: "+says)):
				t.Errorf("%s: %s %q: want the one warning %q\n%s", compiler, name, files[name], says, got.stderr)
			}
			if says == "" {
				continue
			}
			if off := runIn(t, dir, compiler, "-Wno-pragmas", "-c", "-o", os.DevNull, name); off.status != 0 || off.stderr != "" {
				t.Errorf("%s -Wno-pragmas: %s %q\n%s", compiler, name, files[name], off.stderr)
			}
		}
	}
}

// packCpp is a source with pragmas in every place, and packCppWant what -E
// makes of it, after the lines that name the file.
const packCpp = `#define N 2
int a;
#pragma pack(N)
struct s { char c; int i; };
#pragma pack(push, 1)
#pragma pack(pop)
int b; _Pragma("pack(4)") int c;
#pragma pack()
int d;
_Pragma("pack(push, 2)") int e;
_Pragma("pack(pop)")
int f; _Pragma("pack(1)")
int g;
#define P _Pragma("pack(2)") int h; _Pragma("pack()")
P
int i;
`

const packCppWant = `
int a;
#pragma pack(N)
struct s { char c; int i; };
#pragma pack(push, 1)
#pragma pack(pop)
int b;
# 7 "p.c"
#pragma pack(4)
# 7 "p.c"
 int c;
#pragma pack()
int d;

# 10 "p.c"
#pragma pack(push, 2)
# 10 "p.c"
 int e;

# 11 "p.c"
#pragma pack(pop)
# 11 "p.c"

int f;
# 12 "p.c"
#pragma pack(1)
# 12 "p.c"

int g;


# 15 "p.c"
#pragma pack(2)
# 15 "p.c"
 int h;
# 15 "p.c"
#pragma pack()
# 15 "p.c"

int i;
`

const packCppBare = `int a;
#pragma pack(N)
struct s { char c; int i; };
#pragma pack(push, 1)
#pragma pack(pop)
int b;
#pragma pack(4)
 int c;
#pragma pack()
int d;

#pragma pack(push, 2)
 int e;

#pragma pack(pop)

int f;
#pragma pack(1)

int g;

#pragma pack(2)
 int h;
#pragma pack()

int i;
`

// TestPragmaPackPreprocessed: -E leaves the pragma for the compiler as it is
// written, without expanding macros in it, on a line of its own, and puts one
// that _Pragma made between two lines that say where it stands, as gcc does.
// What -E wrote compiles to the layout the source has.
func TestPragmaPackPreprocessed(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"p.c": packCpp})
	body := func(out string) string { // after the last line about the start of the file
		const first = "# 1 \"p.c\"\n"
		if i := strings.LastIndex(out, first); i >= 0 {
			return out[i+len(first):]
		}
		return out
	}
	for _, compiler := range []string{bin, "gcc"} {
		if compiler == "gcc" && !checkGcc() {
			continue
		}
		if got := runIn(t, dir, compiler, "-E", "p.c"); got.status != 0 || body(got.stdout) != packCppWant {
			t.Errorf("%s -E:\n%s%s", compiler, got.stdout, got.stderr)
		}
		if got := runIn(t, dir, compiler, "-E", "-P", "p.c"); got.status != 0 || got.stdout != packCppBare {
			t.Errorf("%s -E -P:\n%s%s", compiler, got.stdout, got.stderr)
		}
	}

	// Twice through the preprocessor is once.
	src := "testdata/pack/pack_stack.c"
	once := runIn(t, ".", bin, "-E", "-I", "third-party/picolibc/output/include", src)
	if once.status != 0 {
		t.Fatalf("-E %s\n%s", src, once.stderr)
	}
	again := filepath.Join(t.TempDir(), "again.c")
	if err := os.WriteFile(again, []byte(once.stdout), 0o644); err != nil {
		t.Fatal(err)
	}
	requireInterop(t)
	objs := [2]string{}
	for i, file := range []string{src, again} {
		objs[i] = filepath.Join(t.TempDir(), "p.o")
		if err := compileObjPath(file, objs[i], []string{"third-party/picolibc/output/include"}); err != nil {
			t.Fatal(err)
		}
	}
	libPath := buildLibgastonc(t)
	var outs [2]string
	for i, obj := range objs {
		prog := filepath.Join(t.TempDir(), "p")
		if err := link(prog, []string{obj, libPath}); err != nil {
			t.Fatal(err)
		}
		outs[i] = runOutput(t, prog)
	}
	if outs[0] != outs[1] || outs[0] == "" {
		t.Errorf("preprocessed first: %s", firstDifference(outs[1], outs[0]))
	}
}
