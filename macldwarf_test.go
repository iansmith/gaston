package main

import (
	"bytes"
	"debug/macho"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Debug information in a program for macOS (macldwarf.go). On any host it is
// read from the program with Go's debug/dwarf, and by LLVM's tools where they
// are; on a Mac lldb stops in the program.

// machoDebugLines is dwarfLines of a program for macOS.
func machoDebugLines(t *testing.T, data []byte) []string {
	t.Helper()
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := f.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	addrs := map[string]uint64{}
	for _, s := range f.Symtab.Syms {
		if s.Type&machoNStab == 0 && s.Type&machoNTypeMask == machoNSect && !strings.HasPrefix(s.Name, "l") {
			addrs[strings.TrimPrefix(s.Name, "_")] = s.Value
		}
	}
	return dwarfLines(t, d, nearestSymbol(addrs))
}

// TestMacOSDebugSections links what clang compiled with debug information, of
// two files, and holds what the program says against what each object file
// says alone.
func TestMacOSDebugSections(t *testing.T) {
	llvmTool(t, "clang")
	for _, flags := range []string{"-gdwarf-5", "-gdwarf-4", "-gdwarf-5 -O2", "-gdwarf-4 -O2", "-gdwarf-3"} {
		t.Run(flags, func(t *testing.T) {
			dir := t.TempDir()
			var objs, want []string
			for _, name := range []string{"one", "two"} {
				obj := filepath.Join(dir, name+".o")
				clangMachO(t, "testdata/debug/"+name+".c", obj, append(strings.Fields(flags), "-ffreestanding")...)
				objs = append(objs, obj)
				data, err := os.ReadFile(obj)
				if err != nil {
					t.Fatal(err)
				}
				want = append(want, machoDebugLines(t, data)...)
			}
			if !slices.Contains(want, "unit two.c") {
				t.Fatalf("the object files have no such unit:\n%s", strings.Join(want, "\n"))
			}
			im, data := linkForTest(t, macLinkOptions{entry: "_main", warn: t.Errorf}, objs...)
			sameLines(t, "the debug information", machoDebugLines(t, data), want)
			f := checkMacProgram(t, im, data).file
			if seg := f.Segment(machoDwarfSegment); seg == nil || seg.Prot != machoProtRead || seg.Maxprot != machoProtRead || seg.Addr+seg.Memsz != f.Segment("__LINKEDIT").Addr {
				t.Errorf("the segment %s: %+v", machoDwarfSegment, seg)
			}
			for _, opts := range []macLinkOptions{{entry: "_main", strip: true}, {entry: "_main", stripDebug: true}} {
				_, data := linkForTest(t, opts, objs...)
				if bytes.Contains(data, []byte(machoDwarfSegment)) {
					t.Errorf("strip %v, stripDebug %v: the program has the segment %s", opts.strip, opts.stripDebug, machoDwarfSegment)
				}
			}
			prog := filepath.Join(dir, "prog")
			if err := os.WriteFile(prog, data, 0o777); err != nil {
				t.Fatal(err)
			}
			llvmReads(t, prog, []string{"llvm-dwarfdump", "--verify"})
		})
	}
}

// TestMacOSDebugWeak: of two definitions of a variable a debugger is shown the
// one that the program uses, in both files, and of two functions each.
func TestMacOSDebugWeak(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	var objs []string
	for name, src := range map[string]string{
		"a": "__attribute__((weak)) int first = 2, level = 1; __attribute__((weak)) int get(void) { return level + first; } int main(void) { return get() - 5; }",
		"b": "int level = 5; int get(void) { return level; }",
	} {
		c := filepath.Join(dir, name+".c")
		if err := os.WriteFile(c, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
		clangMachO(t, c, c+".o", "-gdwarf-4") // a later one has a table of addresses
		objs = append(objs, c+".o")
	}
	slices.Sort(objs)
	_, data := linkForTest(t, macLinkOptions{entry: "_main", warn: t.Errorf}, objs...)
	got := machoDebugLines(t, data)
	count := func(line string) (n int) {
		for _, s := range got {
			if strings.HasPrefix(s, line) {
				n++
			}
		}
		return n
	}
	if count("  variable level at level+0") != 2 || count("  variable first at first+0") != 1 || count("  function get at get+0") != 1 || count("  function get at ") != 2 {
		t.Errorf("the debug information is\n%s", strings.Join(got, "\n"))
	}
}

// TestMacOSDebugNoRoom: a file has up to 255 sections, and a program that
// needs them all is linked without debug information.
func TestMacOSDebugNoRoom(t *testing.T) {
	llvmTool(t, "clang")
	src := filepath.Join(t.TempDir(), "a.c")
	var b strings.Builder
	for i := range 245 {
		fmt.Fprintf(&b, "__attribute__((section(\"__DATA,__s%d\"))) int v%d = 1;\n", i, i)
	}
	b.WriteString("int main(void) { return 0; }\n")
	if err := os.WriteFile(src, []byte(b.String()), 0o666); err != nil {
		t.Fatal(err)
	}
	clangMachO(t, src, src+".o", "-g")
	var warned []string
	_, data := linkForTest(t, macLinkOptions{entry: "_main", warn: func(format string, args ...any) {
		warned = append(warned, fmt.Sprintf(format, args...))
	}}, src+".o")
	if want := []string{"the debug information is left out: the file has no room for it"}; !slices.Equal(warned, want) || bytes.Contains(data, []byte(machoDwarfSegment)) {
		t.Errorf("the link warns %q, want %q", warned, want)
	}
}

// TestMacOSDebugDamaged cuts and changes debug information at every byte: the
// link says that it leaves it out, or takes it, and never fails or panics.
func TestMacOSDebugDamaged(t *testing.T) {
	llvmTool(t, "clang")
	obj := filepath.Join(t.TempDir(), "one.o")
	clangMachO(t, "testdata/debug/one.c", obj, "-gdwarf-5", "-ffreestanding")
	o, err := loadMacObject(obj)
	if err != nil {
		t.Fatal(err)
	}
	var data [dwarfSecs][]byte
	for _, s := range o.sections {
		if i := slices.Index(dwarfSecNames[:], s.name); i > 0 {
			data[i] = s.data
		}
	}
	if refs, err := dwarfOffsets(data); err != nil || len(refs) == 0 {
		t.Fatalf("as it was: %d references, %v", len(refs), err)
	}
	for sec, whole := range data {
		for i := range whole {
			data[sec] = whole[:i]
			dwarfOffsets(data)
			data[sec] = slices.Clone(whole)
			for _, b := range []byte{0, 0x7f, 0xff} {
				data[sec][i] = b
				dwarfOffsets(data)
			}
		}
		data[sec] = whole
	}
}

// lldbSays runs the commands in lldb on a program.
func lldbSays(t *testing.T, prog string, commands ...string) ran {
	t.Helper()
	args := []string{"--batch", "-o", "target create " + prog}
	for _, c := range commands {
		args = append(args, "-o", c)
	}
	r := runIn(t, filepath.Dir(prog), "lldb", args...)
	if r.status != 0 {
		t.Fatalf("lldb %q: status %d\n%s%s", commands, r.status, r.stdout, r.stderr)
	}
	return r
}

// wantSaid is an error for each line that a debugger was to print and did not.
func wantSaid(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("the debugger does not say %q:\n%s", want, got)
		}
	}
}

// TestMacOSRunDebugClang: lldb stops at a line of a program that gaston linked
// from clang's object files, which are gone by then, and prints variables and
// the line of the caller.
func TestMacOSRunDebugClang(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	prog := filepath.Join(dir, "prog")
	var objs []string
	for _, name := range []string{"one", "two"} {
		obj := filepath.Join(dir, name+".o")
		clangMachO(t, "testdata/debug/"+name+".c", obj, "-g")
		objs = append(objs, obj)
	}
	gastonLinks(t, prog, objs...)
	for _, obj := range objs {
		os.Remove(obj)
	}
	if got := runProgram(t, prog); got != "" {
		t.Errorf("the program prints %q", got)
	}
	got := lldbSays(t, prog, "breakpoint set --file two.c --line 10", "run", "frame variable sum", "p *p", "p origin.y", "thread backtrace", "up", "frame variable r")
	wantSaid(t, got.stdout+got.stderr, "(int) sum = 26", "x = 3", "y = 4", "two.c:10", "one.c:17", "(int) r = 25")
}
