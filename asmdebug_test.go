package main

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The debug information of files of assembly (asmdebug.go).

// assembled is the object that gaston makes of a file in the directory dir.
func assembled(t *testing.T, dir, file string, flags ...string) []byte {
	t.Helper()
	obj := filepath.Join(t.TempDir(), "a.o")
	mustRun(t, dir, driverBin(t), append(flags, "-c", "-o", obj, file)...)
	data, err := os.ReadFile(obj)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// lineRows are the rows of the table of lines: the address, the file, the
// line, and what else a row says.
func lineRows(t *testing.T, data []byte) (rows []string) {
	t.Helper()
	d := objectDWARF(t, data)
	unit, err := d.Reader().Next()
	if err != nil || unit == nil {
		t.Fatalf("no unit: %v", err)
	}
	r, err := d.LineReader(unit)
	if err != nil || r == nil {
		t.Fatalf("no lines: %v", err)
	}
	for {
		var e dwarf.LineEntry
		if err := r.Next(&e); err == io.EOF {
			return rows
		} else if err != nil {
			t.Fatal(err)
		}
		if e.EndSequence {
			rows = append(rows, fmt.Sprintf("%x end", e.Address))
			continue
		}
		row := fmt.Sprintf("%x %s:%d", e.Address, filepath.Base(e.File.Name), e.Line)
		if e.Column != 0 {
			row += fmt.Sprint(":", e.Column)
		}
		for _, f := range []struct {
			is   bool
			name string
		}{{!e.IsStmt, " no"}, {e.PrologueEnd, " body"}, {e.EpilogueBegin, " leaves"}} {
			if f.is {
				row += f.name
			}
		}
		rows = append(rows, row)
	}
}

// debugEntries are the entries of the information: the tag, the name and the
// address of each.
func debugEntries(t *testing.T, data []byte) (out []string) {
	t.Helper()
	for r := objectDWARF(t, data).Reader(); ; {
		e, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if e == nil {
			return out
		}
		if e.Tag == 0 {
			continue
		}
		said := strings.TrimPrefix(e.Tag.String(), "Tag")
		if name, ok := e.Val(dwarf.AttrName).(string); ok {
			said += " " + name
		}
		if at, ok := e.Val(dwarf.AttrLowpc).(uint64); ok {
			said += fmt.Sprintf(" %x", at)
		}
		out = append(out, said)
	}
}

// TestDebugAssembly: each instruction is of its line, as with GNU as: one of a
// macro of the line that calls it, one of .rept and .irp of its own line there,
// and one of another file of a line of that.
func TestDebugAssembly(t *testing.T) {
	want := strings.Split("0 asm.S:23|4 asm.S:24|8 asm.S:25|c asm.S:30|10 asm.S:31|14 asm.S:32|18 asm.S:33|20 asm.S:35|24 asm.S:37|28 asm.S:35|2c asm.S:37|"+
		"30 asm.S:40|34 asm.S:41|38 asm.S:40|3c asm.S:41|40 asm.S:43|44 asm.h:1|48 asm.inc:2|4c asm.inc:3|50 asm.S:45|54 asm.S:46|58 asm.S:47|5c end", "|")
	const src = "testdata/debug/asm.S"
	for _, tt := range []struct {
		target  string
		entries []string
	}{
		{"--target=aarch64-linux", []string{"CompileUnit " + src + " 0", "Subprogram add 0", "Subprogram main c", "UnspecifiedType"}},
		{macTarget, []string{"CompileUnit " + src + " 0", "Label add 0", "Label main c"}},
	} {
		t.Run(tt.target, func(t *testing.T) {
			data := assembled(t, ".", src, tt.target, "-g")
			sameLines(t, "lines", lineRows(t, data), want)
			sameLines(t, "entries", debugEntries(t, data), tt.entries)
			sameLines(t, "the rest", contentLines(t, data), contentLines(t, assembled(t, ".", src, tt.target)))
			obj := filepath.Join(t.TempDir(), "a.o")
			if err := os.WriteFile(obj, data, 0o666); err != nil {
				t.Fatal(err)
			}
			llvmReads(t, obj, []string{"llvm-dwarfdump", "--verify"})
		})
	}
}

// TestDebugAssemblySequences: each section has its own part of the table of
// lines, in the order of the code and not of the text, and on macOS each part
// that the linker may move.
func TestDebugAssemblySequences(t *testing.T) {
	dir := tree(t, map[string]string{
		"linux.s": "nop\n.section .text.b,\"ax\"\nnop\n.text 1\nnop\n.text 0\nnop\n.data\n.word 5\n",
		"macos.s": "_a: nop\nnop\nL1: nop\n_b: .word 1\n_c: nop\n.section __TEXT,__b,regular,pure_instructions\n_d: nop\n.subsections_via_symbols\n",
		"whole.s": "_a: nop\n_b: nop\n",
		"data.s":  ".data\n.word 1\n",
		"subs.s":  ".text\n.file 1 \"a.c\"\n.loc 1 10\nnop\n.subsection 1\n.loc 1 50\nnop\nnop\n.previous\n.loc 1 11\nret\n.loc 1 12 view -0\n",
		"zero.s":  ".line 0; nop\nnop\n",
		"ltmp.s":  ".globl ltmp1\nltmp1: nop\n.data\n.long 1\n",
		"lines.s": " nop\n .line 400 ; nop\n nop\n .rept 2\n .line 100\n nop\n .endr\n .macro m\n nop\n .line 200\n nop\n .endm\n m\n",
	})
	for _, tt := range []struct{ file, target, want string }{
		{"linux.s", "--target=aarch64-linux", "0 linux.s:1|4 linux.s:7|8 linux.s:5|c end|0 linux.s:3|4 end"},
		{"macos.s", macTarget, "0 macos.s:1|4 macos.s:2|8 macos.s:3|c end|10 macos.s:5|14 end|14 macos.s:7|18 end"},
		{"subs.s", "--target=aarch64-linux", "0 a.c:10|4 a.c:11|8 a.c:12|8 a.c:50|10 end"},
		{"lines.s", "--target=aarch64-linux", "0 lines.s:1|4 lines.s:399|8 lines.s:400|c lines.s:100|14 lines.s:410|18 lines.s:200|1c end"},
		{"zero.s", "--target=aarch64-linux", "0 zero.s:0|4 zero.s:1|8 end"},
		{"whole.s", macTarget, "0 whole.s:1|4 whole.s:2|8 end"},
	} {
		got := strings.Join(lineRows(t, assembled(t, dir, tt.file, tt.target, "-g")), "|")
		if got != tt.want {
			t.Errorf("%s: the lines are\n%s, want\n%s", tt.file, got, tt.want)
		}
	}
	// The label that gaston gives a section itself has no entry.
	want := []string{"CompileUnit macos.s", "Label a 0", "Label b c", "Label c 10", "Label d 14"}
	if got := debugEntries(t, assembled(t, dir, "macos.s", macTarget, "-g")); !slices.Equal(got, want) {
		t.Errorf("the entries are %q, want %q", got, want)
	}
	if got := debugEntries(t, assembled(t, dir, "ltmp.s", macTarget, "-g")); !slices.Equal(got, []string{"CompileUnit ltmp.s 0", "Label ltmp1 0"}) {
		t.Errorf("the entries are %q", got)
	}
	if a, b := assembled(t, dir, "data.s", "-g"), assembled(t, dir, "data.s"); string(a) != string(b) {
		t.Error("a file without instructions has debug information")
	}
}

// TestDebugAssemblySame assembles the files of the tests with -g and without:
// the rest of the object is the same.
func TestDebugAssemblySame(t *testing.T) {
	for _, tt := range []struct {
		target string
		files  []string
		least  int
	}{
		{"--target=aarch64-linux", []string{"testdata/as/*.s", "testdata/*.[sS]", "testdata/debug/*.S"}, 6},
		{macTarget, []string{"testdata/mac/asm/*.[sS]", "testdata/mac/ld/*.s", "testdata/debug/*.S"}, 5},
	} {
		t.Run(tt.target, func(t *testing.T) {
			t.Parallel()
			dir, done := t.TempDir(), 0
			plain, debug := filepath.Join(dir, "plain.o"), filepath.Join(dir, "debug.o")
			for _, pattern := range tt.files {
				files, err := filepath.Glob(pattern)
				if err != nil {
					t.Fatal(err)
				}
				for _, file := range files {
					without := runIn(t, ".", driverBin(t), tt.target, "-c", file, "-o", plain)
					with := runIn(t, ".", driverBin(t), tt.target, "-g", "-c", file, "-o", debug)
					if without.status != with.status || without.stderr != with.stderr {
						t.Errorf("%s: with -g: status %d\n%s", file, with.status, with.stderr)
					}
					if without.status != 0 || with.status != 0 {
						continue
					}
					done++
					a, err := os.ReadFile(plain)
					if err != nil {
						t.Fatal(err)
					}
					b, err := os.ReadFile(debug)
					if err != nil {
						t.Fatal(err)
					}
					sameLines(t, file, contentLines(t, b), contentLines(t, a))
				}
			}
			if done < tt.least {
				t.Errorf("%d files", done)
			}
		})
	}
}

// TestDebugAssemblyLoc: a text that says in .file and .loc what its lines are
// has those and no others.
func TestDebugAssemblyLoc(t *testing.T) {
	dir := tree(t, map[string]string{
		"own.s": `	nop
	.file 0 "/work" "made.c"
	.file 1 "made.c"
	.file 3 "/include" "x.h" md5 0x00112233445566778899aabbccddeeff
	.loc 1 5 2
	nop
	nop
	.loc 1 6 is_stmt 1
	.loc 3 7 4 is_stmt 0 view .LVU1
	nop
	.loc 1 8 prologue_end
	.data
	.word 1
	.text
	nop
	.loc 1 9 1 is_stmt 1 epilogue_begin discriminator 2
	nop
	.loc 1 10
`,
		"none.s":  ".file 1 \"a.c\"\n.loc 2 1\nnop\n",
		"twice.s": ".file 1 \"a.c\"\n.file 1 \"a.c\"\n.file 1 \"b.c\"\nnop\n",
		"many.s":  ".file 99999999999 \"a.c\"\nnop\n",
		// What a compiler writes has sections of its own.
		"table.s":  "nop\n.section .debug_line,\"\",@progbits\n.word 1\n",
		"refers.s": "nop\n.file 1 \"a.c\"\n.loc 1 7\nnop\n.section .debug_info,\"\",@progbits\n.word .debug_line\n",
		"info.s":   "nop\n.section .debug_info,\"\",@progbits\n.word 1\n",
	})
	data := assembled(t, dir, "own.s", "-g")
	want := "4 made.c:5:2|c made.c:6|c x.h:7:4 no|10 made.c:8 no body|14 made.c:9:1 leaves|18 end"
	if got := strings.Join(lineRows(t, data), "|"); got != want {
		t.Errorf("the lines are\n%s, want\n%s", got, want)
	}
	d := objectDWARF(t, data)
	unit, err := d.Reader().Next()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := d.LineReader(unit)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range lines.Files() {
		names = append(names, f.Name)
	}
	if want := []string{"/work/made.c", "/work/made.c", "", "/include/x.h"}; !slices.Equal(names, want) {
		t.Errorf("the files are %q, want %q", names, want)
	}
	for file, want := range map[string]string{
		"none.s": "none.s:2: error: no .file gives the number 2", "twice.s": "twice.s:3: error: file number 1 is 'a.c' already",
		"many.s": "many.s:1: error: 99999999999 is no number for a file",
	} {
		if r := runIn(t, dir, driverBin(t), "-g", "-c", file); r.status == 0 || !strings.Contains(r.stderr, want) {
			t.Errorf("%s: status %d, %q, want %q", file, r.status, r.stderr, want)
		}
		mustRun(t, dir, driverBin(t), "-c", file) // nothing asks for the lines
	}
	refers, err := elf.NewFile(bytes.NewReader(assembled(t, dir, "refers.s", "-g")))
	if err != nil {
		t.Fatal(err)
	}
	syms, err := refers.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	if s := refers.Section(".debug_line"); s == nil || s.Size == 0 || slices.ContainsFunc(syms, func(s elf.Symbol) bool { return s.Name == ".debug_line" }) {
		t.Errorf("refers.s: .debug_line is not where it is referred to: %v, %v", s, syms)
	}
	for _, file := range []string{"table.s", "info.s"} {
		if a, b := assembled(t, dir, file, "-g"), assembled(t, dir, file); string(a) != string(b) {
			t.Errorf("%s: -g adds to the debug information that the text has", file)
		}
	}
}

// TestDebugAssemblyOfCompiler: what gcc and clang write with -g -S has the same
// lines and entries whether gaston assembles it or they do.
func TestDebugAssemblyOfCompiler(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "arm64" {
		t.Skip("needs the compilers of linux/arm64")
	}
	for _, cc := range [][]string{{"gcc"}, {"gcc", "-O2"}, {"clang", "-fno-addrsig"}, {"clang", "-O1", "-gdwarf-4", "-fno-addrsig"}} {
		t.Run(strings.Join(cc, " "), func(t *testing.T) {
			if _, err := exec.LookPath(cc[0]); err != nil {
				t.Skipf("needs %s", cc[0])
			}
			for _, src := range []string{"steps", "two"} {
				text, obj := filepath.Join(t.TempDir(), src+".s"), filepath.Join(t.TempDir(), src+".o")
				mustRun(t, ".", cc[0], append(cc[1:], "-w", "-g", "-S", "-o", text, "testdata/debug/"+src+".c")...)
				mustRun(t, ".", cc[0], append(cc[1:], "-w", "-c", "-o", obj, text)...)
				want, err := os.ReadFile(obj)
				if err != nil {
					t.Fatal(err)
				}
				got := assembled(t, ".", text, "-g")
				sameLines(t, src+": lines", lineRows(t, got), lineRows(t, want))
				sameLines(t, src+": entries", debugEntries(t, got), debugEntries(t, want))
			}
		})
	}
}

// TestAssemblerSectionNames: the name of a section is where it begins, which
// clang uses with -g -S, unless the text gives it to something else.
func TestAssemblerSectionNames(t *testing.T) {
	dir := tree(t, map[string]string{"a.s": `	.section .info,"",@progbits
	.word .abbrev
	.word .abbrev+4
	.word later-.abbrev
	.xword .mine
	.xword .elsewhere
	.xword .strings+3
	.xword .eh_frame
	.section .strings,"aMS",@progbits,1
	.string "ab"
	.string "cd"
	.text
	.cfi_startproc
	nop
	.cfi_endproc
	.section .abbrev,"",@progbits
	.word 1, 2, 3
later:
	.section .mine,"aw"
	.word 0
	.data
	.word 0
.mine:
	.section .elsewhere,"aw"
	.globl .elsewhere
`})
	f, err := elf.NewFile(bytes.NewReader(assembled(t, dir, "a.s")))
	if err != nil {
		t.Fatal(err)
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	data, err := f.Section(".rela.info").Data()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for ; len(data) >= 24; data = data[24:] {
		s := syms[binary.LittleEndian.Uint32(data[12:])-1]
		name := "symbol " + s.Name
		if elf.ST_TYPE(s.Info) == elf.STT_SECTION {
			name = "section " + f.Sections[s.Section].Name
		}
		got = append(got, fmt.Sprintf("%d: %s+%d", binary.LittleEndian.Uint64(data), name, binary.LittleEndian.Uint64(data[16:])))
	}
	want := []string{"0: section .abbrev+0", "4: section .abbrev+4", "12: section .data+4", "20: symbol .elsewhere+0", "28: section .strings+3", "36: section .eh_frame+0"}
	if !slices.Equal(got, want) {
		t.Errorf("the relocations are %q, want %q", got, want)
	}
	info, err := f.Section(".info").Data()
	if err != nil || binary.LittleEndian.Uint32(info[8:]) != 12 {
		t.Errorf("the distance from the beginning is %v, %v", info[8:12], err)
	}
}

// TestAssemblerSectionNamesRun: a place behind the name of a section whose
// strings and constants the linker merges is what was there.
func TestAssemblerSectionNamesRun(t *testing.T) {
	requireProgRunner(t)
	dir := tree(t, map[string]string{"a.c": `asm(".section .rodata.str1.1,\"aMS\",@progbits,1\n.string \"zz\"\n.string \"hello\"\n.string \"zz\"\n.string \"abcq\"\n"
    ".section .rodata.cst8,\"aM\",@progbits,8\n.xword 1, 1, 2\n"
    ".data\n.globl p\np: .xword .rodata.str1.1+12\n.globl q\nq: .xword .rodata.cst8+16\n.text\n");
extern const char *p;
extern long *q;
int main(void) { return !(p[0] == 'a' && p[3] == 'q' && *q == 2); }
`})
	mustRun(t, dir, driverBin(t), "-o", "prog", "a.c")
	mustRun(t, dir, filepath.Join(dir, "prog"))
	if _, err := exec.LookPath("gcc"); err == nil && runtime.GOARCH == "arm64" {
		mustRun(t, dir, driverBin(t), "-c", "a.c")
		mustRun(t, dir, "gcc", "-o", "prog", "a.o")
		mustRun(t, dir, filepath.Join(dir, "prog"))
	}
}

// TestDebugAssemblyOptions: what asks for debug information of assembly, and
// what the names of files are.
func TestDebugAssemblyOptions(t *testing.T) {
	dir := tree(t, map[string]string{"sub/a.s": "\tnop\n"})
	for flags, want := range map[string]bool{
		"": false, "-g": true, "-g1": true, "-g0": false, "-g -g0": false, "-Wa,-g": true, "-Wa,--gdwarf-5": true, "-g3": true, "-Wa,--warn": false,
	} {
		data := assembled(t, dir, "sub/a.s", strings.Fields(flags)...)
		if got := strings.Contains(string(data), ".debug_info"); got != want {
			t.Errorf("%q: debug information: %v", flags, got)
		}
	}
	data := assembled(t, dir, dir+"/sub/a.s", "-g", "-fdebug-prefix-map="+dir+"=/src")
	d := objectDWARF(t, data)
	unit, err := d.Reader().Next()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := d.LineReader(unit)
	if err != nil {
		t.Fatal(err)
	}
	if name, where, file := unit.Val(dwarf.AttrName), unit.Val(dwarf.AttrCompDir), lines.Files()[1].Name; name != "/src/sub/a.s" || where != "/src" || file != "/src/sub/a.s" {
		t.Errorf("the names are %v in %v, and %s", name, where, file)
	}
	if strings.Contains(string(data), dir) {
		t.Error("the object has the name of the directory")
	}
}

// TestAssemblerLines: a message has the line that .line and the marks of the
// preprocessor give, in whatever order they come.
func TestAssemblerLines(t *testing.T) {
	dir := tree(t, map[string]string{"a.s": "bad1\n# 10 \"b.h\"\nbad2\n.line 100\nbad3\n# 5 \"c.h\"\nbad4\n.rept 2\nbad5\n.endr\n.line 7\nbad6\n"})
	r := runIn(t, dir, driverBin(t), "-c", "a.s")
	var got []string
	for _, l := range strings.Split(strings.TrimSpace(r.stderr), "\n") {
		place, _, _ := strings.Cut(l, ": ")
		got = append(got, place)
	}
	if want := []string{"a.s:1", "b.h:10", "b.h:100", "c.h:5", "c.h:6", "c.h:6", "c.h:7"}; !slices.Equal(got, want) {
		t.Errorf("the messages are at %q, want %q:\n%s", got, want, r.stderr)
	}
}

// asmStops are the lines of testdata/debug/asm.S that a debugger stops at, from
// a breakpoint on main with "step" up to the end of add.
var asmStops = []int{31, 32, 33, 35, 37, 35, 37, 40, 41, 40, 41, 43, 23, 24, 25, 1}

// TestDebugGDBAssembly: gdb goes through assembly line by line, into a function
// and into another file.
func TestDebugGDBAssembly(t *testing.T) {
	gdbOrSkip(t)
	prog := filepath.Join(t.TempDir(), "prog")
	mustRun(t, ".", driverBin(t), "-g", "-o", prog, "testdata/debug/asm.S")
	commands := []string{"break asm.S:31", "run"}
	for range asmStops[1:] {
		commands = append(commands, "step")
	}
	got := gdbSays(t, prog, append(commands, "info source")...)
	if lines := stopLines(`(?m)^(\d+)\t`, got); !slices.Equal(lines, asmStops) {
		t.Errorf("gdb stops at\n%v, want\n%v:\n%s", lines, asmStops, got)
	}
	wantSaid(t, got, "main () at ", "add () at ", "asm.h:1", "Source language is asm")
	got = gdbSays(t, prog, "break add", "run", "backtrace", "finish")
	wantSaid(t, got, "asm.S, line 23.", "#1 ", "in main () at ", "asm.S:43", "asm.h:1")
}

func lldbAssembly(t *testing.T, prog string) {
	t.Helper()
	commands := []string{"breakpoint set --file asm.S --line 31", "run"}
	for range asmStops[1:] {
		commands = append(commands, "step")
	}
	r := lldbSays(t, prog, append(commands, "breakpoint set --file asm.S --line 46", "continue")...)
	// It takes the first line of a function for the prologue, and goes on to
	// the second.
	want := append(slices.DeleteFunc(slices.Clone(asmStops), func(n int) bool { return n == 23 }), 46)
	if lines := stopLines(`(?m)^ *frame #0: .* at asm\.[Sh]:(\d+)`, r.stdout); !slices.Equal(lines, want) {
		t.Errorf("lldb stops at\n%v, want\n%v:\n%s", lines, want, r.stdout)
	}
}

func TestDebugLLDBAssembly(t *testing.T) { lldbOnLinux(t, "asm.S", lldbAssembly) }

func TestMacOSRunDebugAssembly(t *testing.T) { lldbOnMac(t, "asm.S", lldbAssembly) }
