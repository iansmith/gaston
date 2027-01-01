package main

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	if got, want := said(made), []string{again, "from.c", again + "/from.c", again + "/from.c"}; !slices.Equal(got, want) {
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
	wantSaid(t, got, "steps.c, line 21.", "steps.h, line 3.", "steps.c, line 13.", "push () at ", "#1 ", "in main () at ", "steps.c:28",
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
	wantSaid(t, r.stdout+r.stderr, "nothing + ", "at steps.c:21", "half + ", "steps.h:3", "push at steps.c:13", "main at steps.c:28")
}

// TestDebugLLDBSteps: lldb on Linux stops at the same lines as gdb.
func TestDebugLLDBSteps(t *testing.T) {
	requireProgRunner(t)
	if _, err := exec.LookPath("lldb"); err != nil {
		t.Skip("needs lldb")
	}
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-o", prog, "testdata/debug/steps.c")
	lldbSteps(t, prog)
}

// TestMacOSRunDebugSteps: lldb does the same on a Mac, with a program linked by
// gaston and by Apple's linker.
func TestMacOSRunDebugSteps(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	gastonLinks(t, filepath.Join(dir, "gaston"), "-g", "testdata/debug/steps.c")
	gastonLinks(t, filepath.Join(dir, "steps.o"), "-g", "-c", "testdata/debug/steps.c")
	mustRun(t, dir, "cc", "-o", "apple", "steps.o")
	for _, name := range []string{"gaston", "apple"} {
		t.Run(name, func(t *testing.T) { lldbSteps(t, filepath.Join(dir, name)) })
	}
}
