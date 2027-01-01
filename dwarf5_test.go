package main

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The debug information that gaston writes (debugline.go, dwarf5.go): it
// changes nothing else, every reader takes it, and a debugger stops where a
// person expects it to.

// holdsAddresses are the sections of an object for macOS whose contents change
// if a section comes before them.
var holdsAddresses = regexp.MustCompile(`^(section (?:__LD,__compact_unwind|__TEXT,__eh_frame) .*) sha256 .*`)

// contentLines says what an object file has for the program, a line for each
// section, symbol and relocation, and not where in the file it is.
func contentLines(t *testing.T, data []byte) []string {
	t.Helper()
	lines, err := macAsmDump(data)
	if bytes.HasPrefix(data, []byte(elf.ELFMAG)) {
		lines, err = objectText(data)
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range lines {
		if !strings.Contains(l, ".debug_") && !strings.Contains(l, machoDwarfSegment+",") {
			out = append(out, holdsAddresses.ReplaceAllString(l, "$1"))
		}
	}
	return out
}

// TestDebugSameCode compiles the files of testdata with -g and without, for
// each target: what the program has of them is the same. Every entry and line
// can be read.
func TestDebugSameCode(t *testing.T) {
	sources, err := filepath.Glob("testdata/*.c")
	if err != nil || len(sources) < 100 {
		t.Fatalf("%d sources, %v", len(sources), err)
	}
	gaston := driverBin(t)
	const parts = 4 // at a time, of each target
	for _, target := range [][]string{{"--target=aarch64-linux"}, {macTarget, "-nostdinc"}} {
		for part := range parts {
			t.Run(fmt.Sprint(target[0], "/", part), func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				plain, debug := filepath.Join(dir, "plain.o"), filepath.Join(dir, "debug.o")
				compiled := 0
				for i := part; i < len(sources); i += parts {
					src := sources[i]
					args := append(slices.Clone(target), "-w", "-c", src, "-o")
					if runIn(t, ".", gaston, append(args, plain)...).status != 0 {
						continue
					}
					compiled++
					if r := runIn(t, ".", gaston, append(args, debug, "-g")...); r.status != 0 {
						t.Errorf("%s: with -g: status %d\n%s", src, r.status, r.stderr)
						continue
					}
					a, err := os.ReadFile(plain)
					if err != nil {
						t.Fatal(err)
					}
					b, err := os.ReadFile(debug)
					if err != nil {
						t.Fatal(err)
					}
					if bytes.Contains(a, []byte("debug_info")) {
						t.Errorf("%s: without -g: debug information", src)
					}
					sameLines(t, src, contentLines(t, b), contentLines(t, a))
					checkDebugLines(t, src, b)
				}
				if compiled < 100/parts {
					t.Errorf("%d files compile", compiled)
				}
			})
		}
	}
}

// objectDWARF is the debug information of an object file of either system.
func objectDWARF(t *testing.T, data []byte) *dwarf.Data {
	t.Helper()
	var d *dwarf.Data
	if f, err := macho.NewFile(bytes.NewReader(data)); err == nil {
		if d, err = f.DWARF(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if d, err = f.DWARF(); err != nil {
		t.Fatal(err)
	}
	return d
}

// checkDebugLines reads the debug information of an object file: one unit,
// each function with the line of its definition at its first instruction, and
// no line outside of a function.
func checkDebugLines(t *testing.T, src string, data []byte) {
	t.Helper()
	d := objectDWARF(t, data)
	r := d.Reader()
	unit, err := r.Next()
	if err != nil || unit == nil || unit.Val(dwarf.AttrName) != src {
		t.Fatalf("%s: the unit is %v, %v", src, unit, err)
	}
	lines, err := d.LineReader(unit)
	if err != nil || lines == nil {
		t.Fatalf("%s: lines: %v, %v", src, lines, err)
	}
	type place struct {
		line int64
		file string
	}
	starts := map[uint64][]place{}
	bodies := 0
	for begin := true; ; {
		var l dwarf.LineEntry
		if err := lines.Next(&l); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("%s: lines: %v", src, err)
		}
		if begin {
			starts[l.Address] = append(starts[l.Address], place{int64(l.Line), l.File.Name})
		}
		if begin = l.EndSequence; l.PrologueEnd {
			bodies++
		}
	}
	functions := 0
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if e == nil {
			break
		}
		if low, ok := e.Val(dwarf.AttrLowpc).(uint64); ok && e.Tag == dwarf.TagSubprogram {
			functions++
			file := lines.Files()[e.Val(dwarf.AttrDeclFile).(int64)].Name
			if want := (place{e.Val(dwarf.AttrDeclLine).(int64), file}); !slices.Contains(starts[low], want) {
				t.Errorf("%s: function %v is at %v, and its code begins with %v", src, e.Val(dwarf.AttrName), want, starts[low])
			}
		}
	}
	if functions != bodies {
		t.Errorf("%s: %d functions, and %d lines where one has its first statement", src, functions, bodies)
	}
}

// TestDebugVerify: LLVM's checker takes the objects, of one section of code and
// of several, with assembly in them, and after gaston -r.
func TestDebugVerify(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "many.c")
	text := `#line 7 "other/name.h"
int first(void) { return 1; }
#line 3 "many.c"
__attribute__((section("SECTION"))) int second(void) { return 2; }
__attribute__((section("SECTION"))) int third(void) { __asm__("nop\n\tnop"); return 3; }
__asm__(".globl fourth\nfourth: ret");
int fifth(void) { __asm__(".if 1\nnop\nnop\n.endif"); return first() + second(); }
`
	gaston := driverBin(t)
	for _, tt := range []struct{ name, section, target string }{{"linux", ".text.cold", "-g"}, {"macos", "__TEXT,__cold", macTarget}} {
		t.Run(tt.name, func(t *testing.T) {
			if err := os.WriteFile(src, []byte(strings.ReplaceAll(text, "SECTION", tt.section)), 0o666); err != nil {
				t.Fatal(err)
			}
			obj := filepath.Join(dir, tt.name+".o")
			mustRun(t, dir, gaston, tt.target, "-g", "-c", "many.c", "-o", obj)
			objs := []string{obj}
			if tt.name == "linux" {
				mustRun(t, dir, gaston, "-r", "-o", "again.o", obj)
				objs = append(objs, filepath.Join(dir, "again.o"))
			}
			for _, obj := range objs {
				data, err := os.ReadFile(obj)
				if err != nil {
					t.Fatal(err)
				}
				checkDebugLines(t, "many.c", data)
				d := objectDWARF(t, data)
				unit, err := d.Reader().Next()
				if err != nil {
					t.Fatal(err)
				}
				if ranges, err := d.Ranges(unit); err != nil || len(ranges) != 2 && tt.name == "linux" {
					t.Errorf("%s: the ranges of the unit: %v, %v", obj, ranges, err)
				}
				if _, ok := unit.Val(dwarf.AttrRanges).(int64); !ok {
					t.Errorf("%s: the unit has no list of ranges: %v", obj, unit)
				}
				llvmReads(t, obj, []string{"llvm-dwarfdump", "--verify"})
			}
		})
	}
}

// TestDebugPaths: the names of files are those of the command, and the options
// that map them make two builds in two directories the same.
func TestDebugPaths(t *testing.T) {
	gaston := driverBin(t)
	build := func(flags ...string) ([]byte, string) {
		dir := tree(t, map[string]string{
			"src/a.c":     "#include \"b.h\"\nconst char *file = __FILE__;\nint main(void) { return b(); }\n",
			"include/b.h": "static int b(void) { return 0; }\n",
		})
		args := []string{"-g", "-c", "-I" + dir + "/include", "-o", "a.o"}
		for _, f := range flags {
			args = append(args, strings.ReplaceAll(f, "DIR", dir))
		}
		mustRun(t, dir, gaston, append(args, dir+"/src/a.c")...)
		data, err := os.ReadFile(filepath.Join(dir, "a.o"))
		if err != nil {
			t.Fatal(err)
		}
		return data, dir
	}
	said := func(data []byte) []string {
		d := objectDWARF(t, data)
		unit, err := d.Reader().Next()
		if err != nil {
			t.Fatal(err)
		}
		lines, err := d.LineReader(unit)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{unit.Val(dwarf.AttrCompDir).(string), unit.Val(dwarf.AttrName).(string)}
		for _, f := range lines.Files() {
			out = append(out, f.Name)
		}
		return out
	}
	data, dir := build()
	if got, want := said(data), []string{dir, dir + "/src/a.c", dir + "/src/a.c", dir + "/src/a.c", dir + "/include/b.h"}; !slices.Equal(got, want) {
		t.Errorf("the names are %q, want %q", got, want)
	}
	for _, tt := range []struct {
		flags []string
		file  string // __FILE__, if it does not depend on the directory
	}{
		{[]string{"-fdebug-prefix-map=DIR=/src", "-fmacro-prefix-map=DIR=/m"}, "/m/src/a.c"},
		{[]string{"-ffile-prefix-map=DIR=/src"}, "/src/src/a.c"},
		{[]string{"-ffile-prefix-map=DIR=/other", "-ffile-prefix-map=DIR=/src"}, "/src/src/a.c"},
	} {
		one, _ := build(tt.flags...)
		two, _ := build(tt.flags...)
		if !bytes.Equal(one, two) {
			t.Errorf("%q: two directories give two objects", tt.flags)
		}
		if got, want := said(one), []string{"/src", "/src/src/a.c", "/src/src/a.c", "/src/src/a.c", "/src/include/b.h"}; !slices.Equal(got, want) {
			t.Errorf("%q: the names are %q, want %q", tt.flags, got, want)
		}
		if !bytes.Contains(one, []byte(tt.file+"\x00")) {
			t.Errorf("%q: __FILE__ is not %s", tt.flags, tt.file)
		}
	}
	// In a directive __FILE__ is a file to open. Preprocessed text is of the
	// file that it was made from.
	again := tree(t, map[string]string{
		"self.c": "#ifndef ONCE\n#define ONCE\n#include __FILE__\n#else\nint main(void) { return 0; }\n#endif\n",
		"made.i": "# 0 \"from.c\"\n# 1 \"b.h\" 1\nint x;\n# 2 \"from.c\" 2\nint main(void) { return x; }\n",
	})
	mustRun(t, again, gaston, "-ffile-prefix-map="+again+"=/src", "-c", again+"/self.c")
	mustRun(t, again, gaston, "-g", "-c", "made.i", "-o", "made.o")
	made, err := os.ReadFile(filepath.Join(again, "made.o"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := said(made), []string{again, "from.c", again + "/from.c", again + "/from.c", again + "/b.h"}; !slices.Equal(got, want) {
		t.Errorf("preprocessed text: the names are %q, want %q", got, want)
	}
	if r := runIn(t, dir, gaston, "-ffile-prefix-map=x", "-c", "src/a.c"); r.status == 0 || !strings.Contains(r.stderr, "invalid argument 'x' to '-ffile-prefix-map'") {
		t.Errorf("a map without '=': status %d\n%s", r.status, r.stderr)
	}
}

// TestDebugNames: a function has the name that the program gives it, and the
// name of its symbol if an asm label gives that. What gaston adds has no entry.
func TestDebugNames(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": `inline int copied(int x) { return x; }
int plain(void) { return copied(1); }
int labelled(void) __asm__("other");
int labelled(void) { return 0; }
__attribute__((destructor)) static void last(void) {}
_Complex double product(_Complex double a, _Complex double b) { return a / b; }
`})
	for target, want := range map[string][]string{
		"--target=aarch64-linux": {"copied", "labelled other", "last", "plain", "product"},
		macTarget:                {"copied", "labelled other", "last", "plain", "product"},
	} {
		mustRun(t, dir, driverBin(t), target, "-nostdinc", "-g", "-c", "a.c")
		data, err := os.ReadFile(filepath.Join(dir, "a.o"))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for r := objectDWARF(t, data).Reader(); ; {
			e, err := r.Next()
			if err != nil {
				t.Fatal(err)
			}
			if e == nil {
				break
			}
			if e.Tag == dwarf.TagSubprogram {
				symbol, _ := e.Val(dwarf.AttrLinkageName).(string)
				got = append(got, strings.TrimSpace(e.Val(dwarf.AttrName).(string)+" "+symbol))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: the functions are %q, want %q", target, got, want)
		}
	}
}

// TestDebugLevels: the last -g option counts.
func TestDebugLevels(t *testing.T) {
	dir := t.TempDir()
	src, err := filepath.Abs("testdata/debug/two.c")
	if err != nil {
		t.Fatal(err)
	}
	for flags, want := range map[string]bool{
		"": false, "-g": true, "-g0": false, "-g -g0": false, "-g0 -g": true, "-g3 -O2": true, "-ggdb": true, "-ggdb0": false, "-gdwarf-5": true,
		"-gz": false, "-gstrict-dwarf": false, "-g -gno-column-info": true, "-g1": true,
	} {
		mustRun(t, dir, driverBin(t), append(strings.Fields(flags), "-c", "-o", "two.o", src)...)
		if got := hasSection(t, filepath.Join(dir, "two.o"), ".debug_info"); got != want {
			t.Errorf("%q: debug information: %v", flags, got)
		}
	}
}

// TestDebugBrief: with -g1 there are the lines, every function and the names of
// the variables of the file, and the lines are those of -g.
func TestDebugBrief(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": `int g = 4; extern int ex; enum e { A, B } ev = B; struct s { int a; } sv; static double hidden = 1;
static int f(int a) { int b = a + g; int in(int c) { static int kept; return c + b + kept++; } return in(b); }
int main(void) { extern int ex; return f(g) + ex + sv.a + hidden; }
`})
	brief, full := assembled(t, dir, "a.c", "-g3", "-g1"), assembled(t, dir, "a.c", "-g")
	want := []string{"CompileUnit a.c", "Variable g", "Variable ex", "Variable ev", "Variable sv", "Subprogram f", "Subprogram main", "Subprogram in"}
	got := debugEntries(t, brief)
	for i, e := range got {
		if f := strings.Fields(e); len(f) > 2 {
			got[i] = strings.Join(f[:2], " ") // without the address
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	sameLines(t, "entries", got, want)
	sameLines(t, "lines", lineRows(t, brief), lineRows(t, full))
	sameLines(t, "the rest", contentLines(t, brief), contentLines(t, full))
	if a, b := full, assembled(t, dir, "a.c", "-g1", "-ggdb3"); !bytes.Equal(a, b) {
		t.Error("-g3 is not -g")
	}
}

// stepsWanted are the lines that a debugger stops at, from a breakpoint on main
// of testdata/debug/steps.c with "next" up to the end of main.
var stepsWanted = []int{25, 27, 28, 29, 27, 28, 29, 27, 28, 29, 27, 31, 32, 35, 36, 31, 32, 33, 36, 31, 32, 35, 36, 31, 38, 39, 41, 42, 47, 48, 47, 48, 49, 50, 51}

// stopLines are the numbers that pattern finds in what a debugger says.
func stopLines(pattern, said string) (lines []int) {
	for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(said, -1) {
		n, _ := strconv.Atoi(m[1])
		lines = append(lines, n)
	}
	return lines
}

// TestDebugGDBSteps: gdb goes through a program line by line, stops at the
// lines it is told to, and knows a line of a header.
func TestDebugGDBSteps(t *testing.T) {
	gdbOrSkip(t)
	dir := t.TempDir()
	src, err := filepath.Abs("testdata/debug/steps.c")
	if err != nil {
		t.Fatal(err)
	}
	mustRun(t, dir, driverBin(t), "-g", "-o", "prog", src)
	prog := filepath.Join(dir, "prog")
	commands := []string{"break main", "run"}
	for range stepsWanted {
		commands = append(commands, "next")
	}
	got := gdbSays(t, prog, commands...)
	if lines := stopLines(`(?m)^(\d+)\t`, got); !slices.Equal(lines, stepsWanted) {
		t.Errorf("gdb stops at\n%v, want\n%v:\n%s", lines, stepsWanted, got)
	}
	got = gdbSays(t, prog, "break steps.c:21", "break steps.h:3", "break push", "run", "backtrace", "delete 3", "continue", "info line steps.c:34")
	wantSaid(t, got, "steps.c, line 21.", "steps.h, line 3.", "steps.c, line 13.", "push (list=0x0, v=0) at ", "#1 ", "in main () at ", "steps.c:28",
		"nothing () at ", "but contains no code")
	// The local copy of an inline function has the name of the function, and a
	// line of its own for the brace; a return in a loop takes the rest of the
	// loop nowhere else.
	got = gdbSays(t, prog, "break find", "run", "next", "next", "next", "next", "next", "next", "backtrace 1", "info line steps.h:15")
	if lines := stopLines(`(?m)^(\d+)\t`, got); !slices.Equal(lines, []int{9, 10, 12, 9, 10, 11, 15}) || !strings.Contains(got, "find (") {
		t.Errorf("in find, gdb stops at %v:\n%s", lines, got)
	}
	got = gdbSays(t, prog, "break both", "run", "next", "next", "next", "next", "next", "next", "next", "next")
	if lines := stopLines(`(?m)^(\d+)\t`, got); !slices.Equal(lines, []int{19, 20, 24, 26, 27, 26, 27, 28, 29}) {
		t.Errorf("in both, gdb stops at %v:\n%s", lines, got)
	}
}

// TestDebugGDBFrames: at every instruction of functions with each kind of frame
// gdb finds the caller, its stack pointer and the registers that are kept for
// it.
func TestDebugGDBFrames(t *testing.T) {
	gdbOrSkip(t)
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-o", prog, "testdata/debug/frames.c")
	script, err := filepath.Abs("testdata/debug/frames.py")
	if err != nil {
		t.Fatal(err)
	}
	functions := strings.Fields("plain large moving aligned saves saves_aligned jumps jumps jumps variadic elsewhere divided __gaston_divdc3")
	got := gdbSays(t, prog, "set args "+strings.Join(functions, " "), "source "+script)
	if strings.Contains(got, "Python scripting is not supported") {
		t.Skip("gdb has no Python")
	}
	var through []string
	for _, m := range regexp.MustCompile(`(?m)^(\w+) from (\w+): \d\d+ instructions, 0 wrong$`).FindAllStringSubmatch(got, -1) {
		if m[2] != "main" && m[1] != "__gaston_divdc3" {
			t.Errorf("gdb says that %s calls %s", m[2], m[1])
		}
		through = append(through, m[1])
	}
	if !slices.Equal(through, functions) {
		t.Errorf("gdb gets through %q, want %q:\n%s", through, functions, got)
	}
	llvmReads(t, prog, []string{"llvm-dwarfdump", "--debug-frame"})
}

// TestDebugFrameTable: each function has an entry, also one that gaston adds,
// and there is none without -g.
func TestDebugFrameTable(t *testing.T) {
	dir := t.TempDir()
	obj := filepath.Join(dir, "a.o")
	mustRun(t, ".", driverBin(t), "-g", "-c", "testdata/debug/frames.c", "-o", obj)
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := f.Section(".debug_frame")
	if s == nil {
		t.Fatal("no .debug_frame")
	}
	data, err := s.Data() // with the relocations not applied
	if err != nil {
		t.Fatal(err)
	}
	entries := 0
	for at := 0; at < len(data); entries++ {
		length := binary.LittleEndian.Uint32(data[at:])
		if length%8 != 4 {
			t.Errorf("the entry at %#x has %d bytes", at, length)
		}
		at += 4 + int(length)
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	functions := 0
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC && s.Section != elf.SHN_UNDEF {
			functions++
		}
	}
	if entries != functions+1 || functions < 10 {
		t.Errorf("%d entries for %d functions", entries, functions)
	}
	mustRun(t, ".", driverBin(t), "-c", "testdata/debug/frames.c", "-o", obj)
	if hasSection(t, obj, ".debug_frame") {
		t.Error("without -g: .debug_frame")
	}
}

// lldbSteps goes through a program made of testdata/debug/steps.c with lldb.
func lldbSteps(t *testing.T, prog string) {
	t.Helper()
	commands := []string{"breakpoint set --name main", "run"}
	for range stepsWanted[1:] {
		commands = append(commands, "next")
	}
	// The answer to "breakpoint set" has a line too, and is no stop.
	r := lldbSays(t, prog, commands...)
	if lines := stopLines(`(?m)^ *frame #0: .* at steps\.c:(\d+)`, r.stdout); !slices.Equal(lines, stepsWanted) {
		t.Errorf("lldb stops at\n%v, want\n%v:\n%s", lines, stepsWanted, r.stdout)
	}
	// The libraries of a Mac have a push of their own.
	r = lldbSays(t, prog, "breakpoint set --file steps.c --line 21", "breakpoint set --file steps.h --line 3",
		"breakpoint set --shlib "+filepath.Base(prog)+" --name push", "run", "thread backtrace")
	wantSaid(t, r.stdout+r.stderr, "nothing + ", "at steps.c:21", "half + ", "steps.h:3", "push(list=0x0000000000000000, v=0) at steps.c:13", "main at steps.c:28")
}

// TestDebugLLDBSteps: lldb on Linux stops at the same lines as gdb.
func TestDebugLLDBSteps(t *testing.T) {
	lldbOnLinux(t, "steps", lldbSteps)
}

// debugSource is a file of testdata/debug, one of C if it is not said.
func debugSource(name string) string {
	if filepath.Ext(name) == "" {
		name += ".c"
	}
	return "testdata/debug/" + name
}

func lldbOnLinux(t *testing.T, source string, check func(t *testing.T, prog string)) {
	requireProgRunner(t)
	if _, err := exec.LookPath("lldb"); err != nil {
		t.Skip("needs lldb")
	}
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-o", prog, debugSource(source))
	check(t, prog)
}

// TestMacOSRunDebugSteps: lldb does the same on a Mac, with a program linked by
// gaston and by Apple's linker.
func TestMacOSRunDebugSteps(t *testing.T) {
	lldbOnMac(t, "steps", lldbSteps)
}

func lldbOnMac(t *testing.T, source string, check func(t *testing.T, prog string), forApple ...string) {
	needMac(t)
	dir := t.TempDir()
	src := debugSource(source)
	gastonLinks(t, filepath.Join(dir, "gaston"), "-g", src)
	gastonLinks(t, filepath.Join(dir, source+".o"), append(forApple, "-g", "-c", src)...)
	mustRun(t, dir, "cc", "-o", "apple", source+".o")
	for _, name := range []string{"gaston", "apple"} {
		t.Run(name, func(t *testing.T) { check(t, filepath.Join(dir, name)) })
	}
}

// lldbOfApple is what lldb says of testdata/debug/control.c as the clang and
// the linker of this Mac make it.
func lldbOfApple(t *testing.T, commands ...string) string {
	t.Helper()
	dir := t.TempDir()
	mustRun(t, ".", "cc", "-g", "-c", "-o", filepath.Join(dir, "control.o"), "testdata/debug/control.c")
	mustRun(t, dir, "cc", "-o", "control", "control.o")
	args := []string{"--batch", "-o", "target create " + filepath.Join(dir, "control")}
	for _, c := range commands {
		args = append(args, "-o", c)
	}
	r := runIn(t, dir, "lldb", args...) // which may fail
	return r.stdout + r.stderr
}

// valueStop is a place in testdata/debug/values.c and what a debugger says
// there: gdb of "info args" and "info locals", lldb of "frame variable".
type valueStop struct {
	line      int
	gdb, lldb string // a line each
	no        string // the names that are not in scope
}

var valueStops = []valueStop{
	{40, `t = true
c = 120 'x'
s = -2
us = 65535
f = 1.5
d = 2.5
col = BLUE
w = OFF
many = 9
shared = 7
huge = -5
z = 1 + 2i
vec = {1, 2, 3, 4}`, `(char) c = 'x'
(short) s = -2
(unsigned short) us = 65535
(float) f = 1.5
(double) d = 2.5
(color) col = BLUE
(power) w = OFF
(volatile count) many = 9
(__int128) huge = -5
(four) vec = (1, 2, 3, 4)`, "x"},
	{51, `w = {a = {1, 2, 3, 0, 0, 0, 0, 0, 0}}
n = 2
line = {7, 8}
plane = {{0, 0, 0}, {0, 0, 11}}`, `(int) n = 2
(int[]) line = ([0] = 7, [1] = 8)`, "x"},
	{67, `n = 3
x = 10
i = 0
x = 1`, `(int) n = 3
(int) x = 1
(int) i = 0
(long) x = 10
  [0] = 7`, "text kept inner"},
	{63, `n = 20
x = 11
i = 1
x = 1`, `(int) n = 20
(int) i = 1
(long) x = 11`, "other kept inner"},
	{75, `n = 386
kept = 389
x = 1`, `(int) n = 386
(int) x = 1`, "i text other inner"},
	{77, `n = 775
x = 1`, `(int) n = 775
(int) x = 1`, "i kept inner"},
	{85, `c = 98 'b'
f = 1.5`, `(char) c = 'b'
(float) f = 1.5`, "x #arg.c"},
}

// stopCommands tells a debugger to stop at each of valueStops, with the line
// behind breakAt, and to say there what show asks for.
func stopCommands(breakAt string, show ...string) []string {
	var breaks, shows []string
	for _, stop := range valueStops {
		breaks = append(breaks, breakAt+strconv.Itoa(stop.line))
		shows = append(append(shows, "continue"), show...)
	}
	shows[0] = "run"
	return append(breaks, shows...)
}

// checkStops looks in what a debugger said, which marker divides into the
// stops, for the lines of each stop.
func checkStops(t *testing.T, said, marker string, want func(valueStop) string) {
	t.Helper()
	parts := strings.Split(said, marker)
	if len(parts) != len(valueStops)+1 {
		t.Fatalf("%d stops, want %d:\n%s", len(parts)-1, len(valueStops), said)
	}
	for i, stop := range valueStops {
		lines := strings.Split(parts[i+1], "\n")
		for _, l := range strings.Split(want(stop), "\n") {
			if !slices.Contains(lines, l) {
				t.Errorf("line %d: the debugger does not say %q:\n%s", stop.line, l, parts[i+1])
			}
		}
		for _, name := range strings.Fields(stop.no) {
			if regexp.MustCompile(`(?m)^(\(.*\) )?` + regexp.QuoteMeta(name) + ` = `).MatchString(parts[i+1]) {
				t.Errorf("line %d: %s is in scope:\n%s", stop.line, name, parts[i+1])
			}
		}
	}
}

// TestDebugGDBValues: gdb knows the variables that are in scope, their values
// and their types.
func TestDebugGDBValues(t *testing.T) {
	gdbOrSkip(t)
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-o", prog, "testdata/debug/values.c")
	got := gdbSays(t, prog, append(stopCommands("break values.c:", `printf "STOP\n"`, "info args", "info locals"), "finish")...)
	checkStops(t, got, "STOP\n", func(s valueStop) string { return s.gdb })
	wantSaid(t, got, "scalars (t=true, c=120 'x', sc=-4", "col=BLUE, w=OFF) at ", "Value returned is $1 = 99")

	got = gdbSays(t, prog, "break values.c:40", "run", "p first", "ptype first", "p *reads", "p tentative", "p table", "p weak", "p renamed", "p/d LIMIT",
		"p GREEN", "p unknown", "ptype unknown", "whatis many", "whatis reads", "whatis alone", "whatis shared", "whatis scalars", "p $_siginfo.si_signo == 5 && first.grid[1][2] == 6",
		"p blocks(3)", "break oldstyle", "continue")
	wantSaid(t, got,
		"{v = 1, next = 0x0, low = 5, high = -3, {f = 1.5, i = 1069547520}, name = \"abc\", grid = {{1, 2, 3}, {4, 5, 6}}, call = 0x0}",
		"    node *next;\n    unsigned int low : 3;\n    int high : 7;\n    union {\n        float f;\n        int i;\n    };\n    char name[4];\n    double grid[2][3];\n    int (*call)(node *, const char *, ...);\n",
		"= {0, 0, 0}", "= {1, -2, 3}", "= 6", "= 12", "= 77", "= GREEN", "= (struct hidden *) 0x0", "<incomplete type>", "type = volatile count", "type = const volatile int *",
		"type = int * restrict", "type = _Atomic int", "type = long (_Bool, char, signed char, short, unsigned short, float, double, enum color, power)")
}

// lldbValues is the same for lldb.
func lldbValues(t *testing.T, prog string) {
	t.Helper()
	r := lldbSays(t, prog, stopCommands("breakpoint set --file values.c --line ", "frame variable")...)
	checkStops(t, r.stdout, "(lldb) frame variable\n", func(s valueStop) string { return s.lldb })

	r = lldbSays(t, prog, "breakpoint set --file values.c --line 75", "run", "p first.grid[1][2]", "p first.high", "p first.f", "p table[1]", "p weak",
		"p renamed", "p kept", "p &first", "p unknown")
	wantSaid(t, r.stdout, "(double) 6", ") -3\n", "(float) 1.5", "(const short) -2", "(int) 6", "(int) 12", "(int) 389", "(node *) ", "(hidden *) ")
	if runtime.GOOS != "darwin" {
		return // no relocation is for the place of a thread-local variable
	}
	ask := []string{"breakpoint set --file values.c --line 75", "run", "p each"}
	if said := lldbOfApple(t, "breakpoint set --file control.c --line 12", "run", "p each"); !strings.Contains(said, "(int) 4") {
		t.Logf("a limit of lldb: it does not know a thread-local variable of clang's program:\n%s", said)
		return
	}
	wantSaid(t, lldbSays(t, prog, ask...).stdout, "(int) 4")
}

func TestDebugLLDBValues(t *testing.T) {
	lldbOnLinux(t, "values", lldbValues)
}

func TestMacOSRunDebugValues(t *testing.T) {
	lldbOnMac(t, "values", lldbValues)
}

// TestDebugTypes reads the entries without a debugger, for both systems: the
// name, the place and the type of each variable, and every type once.
func TestDebugTypes(t *testing.T) {
	want := []string{
		"alone: restrict *int", "line: [-1]int", "c: char", "first: node", "given: *int", "huge: __int128", "i: int", "n: int", "plane: [-1][0]long int",
		"reads: *const volatile int", "renamed: int", "s: short int", "t: _Bool", "table: [3]const short int", "tentative: [3]int",
		"to: *[-1]int", "unknown: *struct hidden", "us: short unsigned int", "w: power", "weak: int", "z: complex double",
	}
	for _, target := range [][]string{{"--target=aarch64-linux"}, {macTarget, "-nostdinc"}} {
		obj := filepath.Join(t.TempDir(), "a.o")
		mustRun(t, ".", driverBin(t), append(target, "-g", "-c", "testdata/debug/values.c", "-o", obj)...)
		data, err := os.ReadFile(obj)
		if err != nil {
			t.Fatal(err)
		}
		d := objectDWARF(t, data)
		has, types := map[string]bool{}, map[string]int{}
		for r := d.Reader(); ; {
			e, err := r.Next()
			if err != nil {
				t.Fatal(err)
			}
			if e == nil {
				break
			}
			name, _ := e.Val(dwarf.AttrName).(string)
			switch e.Tag {
			case dwarf.TagVariable, dwarf.TagFormalParameter:
				off, ok := e.Val(dwarf.AttrType).(dwarf.Offset)
				if !ok {
					t.Errorf("%s: %q has no type", target[0], name)
					continue
				}
				typ, err := d.Type(off)
				if err != nil {
					t.Errorf("%s: the type of %q: %v", target[0], name, err)
					continue
				}
				has[name+": "+typ.String()] = true
				if place := e.Val(dwarf.AttrLocation); name != "" && place == nil && (name != "each" || target[0] == macTarget) {
					t.Errorf("%s: %q has no place", target[0], name)
				}
			case dwarf.TagTypedef, dwarf.TagStructType, dwarf.TagEnumerationType, dwarf.TagBaseType:
				if name != "" {
					types[name]++
				}
			}
		}
		for _, w := range want {
			if !has[w] {
				t.Errorf("%s: no variable %q", target[0], w)
			}
		}
		if t.Failed() {
			t.Logf("%v", has)
		}
		for name, n := range types {
			if n != 1 && name != "node" { // a struct and a typedef
				t.Errorf("%s: %d types have the name %q", target[0], n, name)
			}
		}
	}
}

// scopeAsk is what a debugger is asked at the call of stop with the number
// place in testdata/debug/scopes.c, and the lines that it says: each command
// and its answer.
type scopeAsk struct {
	place     int
	gdb, lldb [][2]string
}

var scopeAsks = []scopeAsk{
	// The constants of an enum are those of the innermost block, and a
	// function's are not known outside. (lldb knows none of a function, with
	// clang's programs either.)
	{1, [][2]string{{"p/d LIMIT", "= 2"}, {"p/d count", "= 77"}}, nil},
	{2, [][2]string{{"p/d LIMIT", "= 1"}}, nil},
	// So are typedef names and tags.
	{3, [][2]string{{"whatis letter", "type = item"}, {"ptype item", "type = char"}, {"ptype both", "type = union op {"}},
		[][2]string{{"frame variable letter", "(item) letter = 'q'"}, {"frame variable both", "(op) both = (a = 3, b = "}}},
	{4, [][2]string{{"p own", "= {a = 122 'z', b = 2.5}"}, {"p *never", "= <incomplete type>"}, {"ptype never", "type = struct op {\n    <incomplete type>\n} *"}},
		[][2]string{{"frame variable own", "(op) own = (a = 'z', b = 2.5)"}}},
	// A struct whose size only the program knows is not another one of its tag.
	{5, [][2]string{{"p x", "= <incomplete type>"}, {"p sized", "= {d = 1.5, k = 2}"}}, [][2]string{{"target variable sized", "(sized) sized = (d = 1.5, k = 2)"}}},
	// An extern declaration in a block hides the parameter.
	{6, [][2]string{{"p shared", "= 8"}}, [][2]string{{"frame variable shared", "(int) shared = 8"}}},
	{7, [][2]string{{"p shared", "= 20"}}, [][2]string{{"frame variable shared", "(int) shared = 20"}}},
	// Also a local variable that comes later, and a constant.
	{16, [][2]string{{"p shared", "= 8"}}, [][2]string{{"frame variable shared", "(int) shared = 8"}}},
	{17, [][2]string{{"p shared", "= 8"}}, [][2]string{{"frame variable shared", "(int) shared = 8"}}},
	// The parameters of an old-style definition, in a function with another in
	// it, or with an extern declaration of the same name.
	{9, [][2]string{{"info args", "n = 3\nc = 99 'c'\nf = 2.5\n"}}, [][2]string{{"frame variable c", "(char) c = 'c'"}, {"frame variable f", "(float) f = 2.5"}}},
	// A nested function sees the variables of the one around it. (lldb does
	// not look there.)
	{8, [][2]string{{"p v", "= 3"}, {"p count", "= 101"}, {"p total", "= 44"}, {"p c", "= 99 'c'"}, {"p f", "= 2.5"}}, [][2]string{{"frame variable v", "(int) v = 3"}}},
	{10, [][2]string{{"p c", "= 12"}}, [][2]string{{"p c", "12"}}},
	{11, [][2]string{{"p c", "= 107 'k'"}}, [][2]string{{"frame variable c", "(char) c = 'k'"}}},
	// The length of an array is known also if a nested function that does not
	// know it comes first.
	{12, [][2]string{{"p a", "= {1, 2, 3}"}, {"ptype a", "type = int [3]"}}, [][2]string{{"frame variable a", "(row) a = ([0] = 1, [1] = 2, [2] = 3)"}}},
	// And in a nested function, where it is in the frame of another.
	{14, [][2]string{{"p *own", "= {1, 2, 3}"}, {"ptype own", "type = int (*)[3]"}}, [][2]string{{"frame variable *own", "(row) *own = ([0] = 1, [1] = 2, [2] = 3)"}}},
	{15, [][2]string{{"p *far", "= {1, 2, 3}"}, {"ptype far", "type = int (*)[3]"}}, [][2]string{{"frame variable *far", "(row) *far = ([0] = 1, [1] = 2, [2] = 3)"}}},
	{13, [][2]string{{"p count", "= 5"}, {"p/d LIMIT", "= 10"}, {"p item", "= 6"}, {"p alias", "= 9"},
		{"p speed", "= FAST"}, {"ptype speed", "type = enum mode {SLOW = 1, FAST}"}, {"p answer", "= YES"}, {"whatis answer", "type = reply"},
		{"ptype number", "type = int"}, {"whatis constant", "type = const number"}, {"whatis variable", "type = number"}, {"p twin", "= {1, 2}"}},
		[][2]string{{"target variable count", "(int) count = 5"}, {"target variable item", "(int) item = 6"}, {"target variable alias", "(int) alias = 9"},
			{"target variable speed", "(small) speed = FAST"}, {"target variable answer", "(reply) answer = YES"},
			{"target variable constant", "(const number) constant = 4"}, {"target variable variable", "(number) variable = 5"}}},
}

// askScopes has a debugger stop at each of scopeAsks, and looks for what it is
// to say between one stop and the next. say makes it print a line.
func askScopes(t *testing.T, breakAt string, say func(string) string, asks func(scopeAsk) [][2]string, run func(...string) string) {
	t.Helper()
	source, err := os.ReadFile("testdata/debug/scopes.c")
	if err != nil {
		t.Fatal(err)
	}
	var breaks, shows []string
	for _, a := range scopeAsks {
		before, _, ok := strings.Cut(string(source), fmt.Sprintf("stop(%d);", a.place))
		if !ok {
			t.Fatalf("scopes.c has no stop(%d)", a.place)
		}
		breaks = append(breaks, breakAt+strconv.Itoa(strings.Count(before, "\n")+1))
		shows = append(shows, "continue", say(fmt.Sprintf("STOP %d.", a.place)))
		for _, ask := range asks(a) {
			shows = append(shows, ask[0])
		}
	}
	shows[0] = "run"
	said := run(append(breaks, shows...)...)
	for _, a := range scopeAsks {
		_, part, ok := strings.Cut(said, fmt.Sprintf("\nSTOP %d.", a.place))
		if !ok {
			t.Fatalf("no stop %d:\n%s", a.place, said)
		}
		part, _, _ = strings.Cut(part, "\nSTOP ")
		for _, ask := range asks(a) {
			if !strings.Contains(part, ask[1]) {
				t.Errorf("stop %d: the debugger does not answer %q with %q:\n%s", a.place, ask[0], ask[1], part)
			}
		}
	}
}

// TestDebugGDBScopes: a name means to gdb what it means to the program where
// that has stopped.
func TestDebugGDBScopes(t *testing.T) {
	gdbOrSkip(t)
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-w", "-o", prog, "testdata/debug/scopes.c")
	askScopes(t, "break scopes.c:", func(s string) string { return `printf "\n` + s + `\n"` }, func(a scopeAsk) [][2]string { return a.gdb },
		func(commands ...string) string { return gdbSays(t, prog, commands...) })
}

func lldbScopes(t *testing.T, prog string) {
	t.Helper()
	askScopes(t, "breakpoint set --file scopes.c --line ", func(s string) string { return "script print('\\n" + s + "')" }, func(a scopeAsk) [][2]string { return a.lldb },
		func(commands ...string) string { return lldbSays(t, prog, commands...).stdout })
}

func TestDebugLLDBScopes(t *testing.T) {
	lldbOnLinux(t, "scopes", lldbScopes)
}

func TestMacOSRunDebugScopes(t *testing.T) {
	needMac(t)
	var forApple []string
	if said := lldbOfApple(t, "breakpoint set --file control.c --line 7", "run"); !strings.Contains(said, "frame #0:") {
		t.Logf("a limit of lldb: it does not find a function outside of __TEXT,__text that Apple's linker has linked:\n%s", said)
		forApple = []string{"-DLAST="}
	}
	lldbOnMac(t, "scopes", lldbScopes, forApple...)
}

// TestDebugScopedEntries reads what TestDebugGDBScopes asks for without a
// debugger, for both systems: which entry each type and variable is in.
func TestDebugScopedEntries(t *testing.T) {
	// The path of names from the file inwards; "{}" is a block.
	want := []string{
		"enum mode", "enumerator LIMIT", "constants/enumerator LIMIT", "constants/enumerator count", "constants/{}/enumerator LIMIT",
		"names/typedef item", "names/union op", "struct op", "tags/struct op", "struct sized", "runtime/struct ",
		"hides/parameter shared", "hides/{}/variable shared", "nests/parameter c", "nests/parameter f", "nests/twice/parameter v", "nests/variable total",
		"linked/parameter c", "linked/{}/variable c", "order/in/parameter b", "variable alias", "typedef number", "typedef nullptr_t", "typedef small",
		"shares/struct part", "shares/{}/variable one", "shares/{}/variable two", "before/{}/variable shared",
	}
	not := []string{"typedef item", "union op", "enumerator count", "runtime/struct sized", "twice", "in", "nests/variable c", "linked/variable c",
		"shares/{}/struct part", "shares/{}/struct "}
	dir := t.TempDir()
	null := filepath.Join(dir, "null.c")
	if err := os.WriteFile(null, []byte("nullptr_t none;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range [][]string{{"--target=aarch64-linux"}, {macTarget, "-nostdinc"}} {
		has := map[string]bool{}
		for _, src := range [][]string{{"testdata/debug/scopes.c"}, {"-std=c23", null}} {
			obj := filepath.Join(dir, "a.o")
			mustRun(t, ".", driverBin(t), append(append(target, "-g", "-w", "-c", "-o", obj), src...)...)
			data, err := os.ReadFile(obj)
			if err != nil {
				t.Fatal(err)
			}
			var path []string // "" is no scope
			for r := objectDWARF(t, data).Reader(); ; {
				e, err := r.Next()
				if err != nil {
					t.Fatal(err)
				}
				if e == nil {
					break
				}
				if e.Tag == 0 {
					path = path[:len(path)-1]
					continue
				}
				name, _ := e.Val(dwarf.AttrName).(string)
				kinds := map[dwarf.Tag]string{dwarf.TagStructType: "struct ", dwarf.TagUnionType: "union ", dwarf.TagEnumerationType: "enum ",
					dwarf.TagTypedef: "typedef ", dwarf.TagEnumerator: "enumerator ", dwarf.TagVariable: "variable ", dwarf.TagFormalParameter: "parameter "}
				in := slices.DeleteFunc(slices.Clone(path), func(s string) bool { return s == "" })
				has[strings.Join(append(in, kinds[e.Tag]+name), "/")] = true
				if e.Children {
					switch e.Tag {
					case dwarf.TagCompileUnit, dwarf.TagEnumerationType: // what is in it belongs to the scope around it
						name = ""
					case dwarf.TagLexDwarfBlock:
						name = "{}"
					}
					path = append(path, name)
				}
			}
		}
		for _, w := range want {
			if !has[w] {
				t.Errorf("%s: no entry %q", target[0], w)
			}
		}
		for _, n := range not {
			if has[n] {
				t.Errorf("%s: an entry %q", target[0], n)
			}
		}
		if t.Failed() {
			t.Log(slices.Sorted(maps.Keys(has)))
		}
	}
}

// TestDebugGDBActivation: gdb shows the variables of the activation that a
// nested function belongs to, which its static link says.
func TestDebugGDBActivation(t *testing.T) {
	gdbOrSkip(t)
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-w", "-o", prog, "testdata/debug/activation.c")
	wantSaid(t, gdbSays(t, prog, "break stop", "run", "up", "p n", "p mine", "p k", "ptype line", "p (*whole)[2]", "ptype whole"),
		"= 2\n", "= 200\n", "= 7\n", "type = int [3]", "= 2\n", "type = int (*)[3]")
}

// TestDebugBlocks: -g changes neither the code of blocks that declare what only
// a debugger asks for, nor a warning or an error.
func TestDebugBlocks(t *testing.T) {
	dir := t.TempDir()
	compile := func(status int, args ...string) string {
		t.Helper()
		with, without := runIn(t, ".", driverBin(t), append([]string{"-g"}, args...)...), runIn(t, ".", driverBin(t), args...)
		if with.status != status || without.status != status || with.stderr != without.stderr {
			t.Fatalf("%q with -g: status %d\n%s\nwithout: status %d\n%s", args, with.status, with.stderr, without.status, without.stderr)
		}
		return with.stderr
	}
	said := compile(0, "-c", "-o", filepath.Join(dir, "a.o"), "testdata/debug/blocks.c")
	wantSaid(t, said, "blocks.c:12: warning: function returns address of local variable", "blocks.c:32: warning: ignoring return value of 'want'")
	if n := strings.Count(said, "warning: "); n != 2 {
		t.Errorf("%d warnings, want 2:\n%s", n, said)
	}
	said = compile(1, macTarget, "-nostdinc", "-w", "-c", "-o", filepath.Join(dir, "a.o"), "testdata/debug/activation.c")
	wantSaid(t, said, "activation.c:21: the address of the nested function 'self' is taken")
	requireProgRunner(t)
	for _, g := range []string{"-g0", "-g"} {
		prog := filepath.Join(dir, "prog")
		mustRun(t, ".", driverBin(t), g, "-w", "-o", prog, "testdata/debug/blocks.c")
		mustRun(t, ".", prog)
	}
}
