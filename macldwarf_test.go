package main

import (
	"bytes"
	"debug/macho"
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
			_, data := linkForTest(t, macLinkOptions{entry: "_main", warn: t.Errorf}, objs...)
			sameLines(t, "the debug information", machoDebugLines(t, data), want)
			f, err := macho.NewFile(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			seg := f.Segment(machoDwarfSegment)
			if seg == nil || seg.Prot != machoProtRead || seg.Maxprot != machoProtRead || seg.Filesz > seg.Memsz || seg.Addr+seg.Memsz != f.Segment("__LINKEDIT").Addr {
				t.Errorf("the segment %s: %+v", machoDwarfSegment, seg)
			}
			prog := filepath.Join(dir, "prog")
			if err := os.WriteFile(prog, data, 0o777); err != nil {
				t.Fatal(err)
			}
			if tool := llvmToolOrNone("llvm-dwarfdump"); tool != "" {
				if r := runIn(t, dir, tool, "--verify", prog); r.status != 0 {
					t.Errorf("llvm-dwarfdump --verify: status %d\n%s%s", r.status, r.stdout, r.stderr)
				}
			}
			for _, opts := range []macLinkOptions{{entry: "_main", strip: true}, {entry: "_main", stripDebug: true}} {
				_, data := linkForTest(t, opts, objs...)
				if bytes.Contains(data, []byte(machoDwarfSegment)) {
					t.Errorf("strip %v, stripDebug %v: the program has the segment %s", opts.strip, opts.stripDebug, machoDwarfSegment)
				}
			}
		})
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
	for _, victim := range o.sections {
		if !victim.debug() || !slices.Contains(macKeptDebug, victim.name) {
			continue
		}
		whole := victim.data
		read := func() error {
			_, err := dwarfOffsets(func(name string) []byte {
				for _, s := range o.sections {
					if s.name == name && s.debug() {
						return s.data
					}
				}
				return nil
			})
			return err
		}
		for i := range whole {
			victim.data = whole[:i]
			read()
			victim.data = slices.Clone(whole)
			for _, b := range []byte{0, 0x7f, 0xff} {
				victim.data[i] = b
				read()
			}
		}
		victim.data = whole
		if err := read(); err != nil {
			t.Fatalf("as it was: %v", err)
		}
	}
}

// lldbSays runs the commands in lldb on a program and returns what it prints.
func lldbSays(t *testing.T, prog string, commands ...string) string {
	t.Helper()
	args := []string{"--batch", "-o", "target create " + prog}
	for _, c := range commands {
		args = append(args, "-o", c)
	}
	r := runIn(t, filepath.Dir(prog), "lldb", args...)
	return r.stdout + r.stderr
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
	wantSaid(t, got, "(int) sum = 26", "x = 3", "y = 4", "two.c:10", "one.c:17", "(int) r = 25")
}
