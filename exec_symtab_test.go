package main

import (
	"bytes"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The symbol table of an executable and of a shared library (execsymtab.go).
// testdata/symtab/prog.c has one symbol of each kind.

// symWant is what the table says of one symbol of prog.c. sections are the
// names of the sections it may be in: where the zeros of the thread-local
// storage are in the file there is no .tbss.
type symWant struct {
	name     string
	bind     elf.SymBind
	typ      elf.SymType
	vis      elf.SymVis
	size     uint64 // 0 for a function, which has some
	sections []string
}

var symtabWant = []symWant{
	{"symtab_counter", elf.STB_LOCAL, elf.STT_OBJECT, elf.STV_DEFAULT, 4, []string{".bss"}},
	{"symtab_table", elf.STB_LOCAL, elf.STT_OBJECT, elf.STV_DEFAULT, 16, []string{".rodata"}},
	{"symtab_local", elf.STB_LOCAL, elf.STT_FUNC, elf.STV_DEFAULT, 0, []string{".text"}},
	{"symtab_shared", elf.STB_GLOBAL, elf.STT_OBJECT, elf.STV_DEFAULT, 4, []string{".data"}},
	{"symtab_zero", elf.STB_GLOBAL, elf.STT_OBJECT, elf.STV_DEFAULT, 12, []string{".bss"}},
	{"symtab_thread", elf.STB_GLOBAL, elf.STT_TLS, elf.STV_DEFAULT, 4, []string{".tdata"}},
	{"symtab_thread_zero", elf.STB_GLOBAL, elf.STT_TLS, elf.STV_DEFAULT, 4, []string{".tbss", ".tdata"}},
	{"symtab_weak", elf.STB_WEAK, elf.STT_FUNC, elf.STV_DEFAULT, 0, []string{".text"}},
	{"symtab_hidden", elf.STB_GLOBAL, elf.STT_FUNC, elf.STV_HIDDEN, 0, []string{".text"}},
	{"main", elf.STB_GLOBAL, elf.STT_FUNC, elf.STV_DEFAULT, 0, []string{".text"}},
}

// readSymtab returns the symbols of a file by their names, after it has checked
// what is true of every symbol table: the headers of the two sections, the
// local symbols first, each symbol in a loaded section and inside it, each
// function in the code, and no name twice among those that are not local.
func readSymtab(t *testing.T, path string) (*elf.File, map[string][]elf.Symbol) {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	table := f.Section(".symtab")
	if table == nil {
		t.Fatalf("%s has no .symtab", filepath.Base(path))
	}
	if table.Type != elf.SHT_SYMTAB || table.Entsize != 24 || table.Size%24 != 0 || table.Flags != 0 || table.Addr != 0 ||
		table.Offset%8 != 0 || int(table.Link) >= len(f.Sections) {
		t.Fatalf(".symtab: %+v", table.SectionHeader)
	}
	if names := f.Sections[table.Link]; names.Name != ".strtab" || names.Type != elf.SHT_STRTAB || names.Flags != 0 {
		t.Fatalf(".symtab names its strings in %+v", names.SectionHeader)
	}
	var tlsSize uint64
	for _, p := range f.Progs {
		if p.Type == elf.PT_TLS {
			tlsSize = p.Memsz
		}
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string][]elf.Symbol{}
	global := map[string]bool{}
	locals := true
	for i, s := range syms {
		bind, typ := elf.ST_BIND(s.Info), elf.ST_TYPE(s.Info)
		what := fmt.Sprintf("symbol %d, '%s' (%v %v, value %#x, size %d, section %d)", i+1, s.Name, bind, typ, s.Value, s.Size, s.Section)
		byName[s.Name] = append(byName[s.Name], s)
		if local := bind == elf.STB_LOCAL; local != (uint32(i+1) < table.Info) || local && !locals {
			t.Errorf("%s: sh_info is %d", what, table.Info)
		}
		locals = bind == elf.STB_LOCAL
		if s.Name == "" || strings.HasPrefix(s.Name, ".L") || typ == elf.STT_SECTION {
			t.Errorf("%s: not a symbol of the output", what)
		}
		if !locals && global[s.Name] {
			t.Errorf("%s: the name is there twice", what)
		}
		global[s.Name] = !locals
		if s.Section == elf.SHN_ABS {
			continue
		}
		if s.Section == elf.SHN_UNDEF || int(s.Section) >= len(f.Sections) {
			t.Errorf("%s: no such section", what)
			continue
		}
		sec := f.Sections[s.Section]
		switch {
		case sec.Flags&elf.SHF_ALLOC == 0:
			t.Errorf("%s: %s is not loaded", what, sec.Name)
		case typ == elf.STT_TLS:
			if sec.Flags&elf.SHF_TLS == 0 || s.Value+s.Size > tlsSize {
				t.Errorf("%s: in %s, of %d thread-local bytes", what, sec.Name, tlsSize)
			}
		case sec.Flags&elf.SHF_TLS != 0 && sec.Type == elf.SHT_NOBITS:
			t.Errorf("%s: in %s, which has no addresses of its own", what, sec.Name)
		case s.Value < sec.Addr || s.Value+s.Size > sec.Addr+sec.Size:
			// The name of a place of the layout may be before the first
			// section, or after the end of the one before it.
			if s.Size > 0 || typ != elf.STT_NOTYPE {
				t.Errorf("%s: outside %s (%#x, %#x bytes)", what, sec.Name, sec.Addr, sec.Size)
			}
		}
		if typ == elf.STT_FUNC && (sec.Flags&elf.SHF_EXECINSTR == 0 || s.Value%4 != 0 || s.Size == 0 || s.Size%4 != 0) {
			t.Errorf("%s: not a function in the code (%s)", what, sec.Name)
		}
	}
	return f, byName
}

// checkProgSymbols checks the symbols of prog.c in a file that it is linked
// into; local says whether those that are local to a file are there.
func checkProgSymbols(t *testing.T, path string, local bool) {
	t.Helper()
	f, byName := readSymtab(t, path)
	for _, w := range symtabWant {
		got := byName[w.name]
		if w.bind == elf.STB_LOCAL && !local {
			if len(got) != 0 {
				t.Errorf("%s is there, and is local", w.name)
			}
			continue
		}
		if len(got) != 1 {
			t.Errorf("%s: %d symbols", w.name, len(got))
			continue
		}
		s := got[0]
		section := "?"
		if int(s.Section) < len(f.Sections) {
			section = f.Sections[s.Section].Name
		}
		if elf.ST_BIND(s.Info) != w.bind || elf.ST_TYPE(s.Info) != w.typ || elf.ST_VISIBILITY(s.Other) != w.vis ||
			w.size != 0 && s.Size != w.size || !slices.Contains(w.sections, section) {
			t.Errorf("%s: %v %v %v, %d bytes, in %s; want %v %v %v, %d bytes, in %v", w.name,
				elf.ST_BIND(s.Info), elf.ST_TYPE(s.Info), elf.ST_VISIBILITY(s.Other), s.Size, section,
				w.bind, w.typ, w.vis, w.size, w.sections)
		}
	}
	// The address is where the object is: symtab_shared is 7.
	if s := byName["symtab_shared"]; len(s) == 1 && int(s[0].Section) < len(f.Sections) {
		sec := f.Sections[s[0].Section]
		data, err := sec.Data()
		if off := s[0].Value - sec.Addr; err != nil || off+4 > uint64(len(data)) || !bytes.Equal(data[off:off+4], []byte{7, 0, 0, 0}) {
			t.Errorf("symtab_shared at %#x of %s is not 7 (%v)", s[0].Value, sec.Name, err)
		}
	}
	// The entry point has its name, and that name is the linker's.
	if f.Type == elf.ET_DYN && f.Entry == 0 {
		return
	}
	start := byName[muslEntry]
	if len(start) != 1 || start[0].Value != f.Entry || elf.ST_BIND(start[0].Info) != elf.STB_GLOBAL || elf.ST_TYPE(start[0].Info) != elf.STT_FUNC {
		t.Errorf("_start: %+v, the entry is %#x", start, f.Entry)
	}
}

// hasSection reports whether a file has a section of a name.
func hasSection(t *testing.T, path, name string) bool {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	return f.Section(name) != nil
}

// TestExecutableSymbols: a static executable has a symbol table that says
// where each function and object of the program is, with the runtime of
// picolibc and with musl; the program runs, and what strip leaves of it too.
func TestExecutableSymbols(t *testing.T) {
	requireProgRunner(t)
	obj := filepath.Join(t.TempDir(), "prog.o")
	if err := compileObjPath("testdata/symtab/prog.c", obj, nil); err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, bin string, tlsInPlace bool) {
		checkExecSections(t, bin, tlsInPlace)
		checkProgSymbols(t, bin, true)
		runOutput(t, bin) // the status is 0
		if s := stripped(t, bin); s != "" {
			if hasSection(t, s, ".symtab") || hasSection(t, s, ".strtab") {
				t.Error("strip left the symbol table")
			}
			checkExecSections(t, s, tlsInPlace)
			runOutput(t, s)
		}
	}
	t.Run("picolibc", func(t *testing.T) {
		bin := filepath.Join(t.TempDir(), "prog")
		if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
			t.Fatal(err)
		}
		check(t, bin, true)
		// The routines of the runtime are functions, one after the other.
		// The library has its own write, and the linker's is local.
		_, byName := readSymtab(t, bin)
		for _, name := range []string{"__sys_write", "_exit", "setjmp", "longjmp"} {
			if s := byName[name]; len(s) != 1 || elf.ST_TYPE(s[0].Info) != elf.STT_FUNC || s[0].Size == 0 {
				t.Errorf("%s: %+v", name, s)
			}
		}
		if s := byName["write"]; len(s) != 2 || elf.ST_BIND(s[0].Info) != elf.STB_LOCAL || elf.ST_BIND(s[1].Info) != elf.STB_GLOBAL {
			t.Errorf("write: %+v", s)
		}
	})
	t.Run("musl", func(t *testing.T) {
		bin := linkMusl(t, obj)
		check(t, bin, false)
		// A function of the library that is local to its file, and the
		// routine that stands for musl's assembly.
		_, byName := readSymtab(t, bin)
		for _, name := range []string{"__libc_start_main", "libc_start_main_stage2", "__set_thread_area"} {
			if s := byName[name]; len(s) == 0 || elf.ST_TYPE(s[0].Info) != elf.STT_FUNC || s[0].Size == 0 {
				t.Errorf("%s: %+v", name, s)
			}
		}
	})
}

// TestExecutableSymbolsOptions: -s and -Wl,--strip-all leave the table out,
// -Wl,-x and -Wl,--discard-all the symbols that are local, and the same link
// writes the same file.
func TestExecutableSymbolsOptions(t *testing.T) {
	dir := t.TempDir()
	gaston := driverBin(t)
	for _, name := range []string{"prog", "start"} {
		src, _ := filepath.Abs("testdata/symtab/" + name + ".c")
		mustRun(t, dir, gaston, "-c", "-o", name+".o", src)
	}
	build := func(out string, flags ...string) []byte {
		t.Helper()
		mustRun(t, dir, gaston, append(append([]string{"-musl", "-nostdlib", "-o", out}, flags...), "prog.o", "start.o")...)
		data, err := os.ReadFile(filepath.Join(dir, out))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	all := build("all")
	checkProgSymbols(t, filepath.Join(dir, "all"), true)
	if _, byName := readSymtab(t, filepath.Join(dir, "all")); len(byName["__syscall1"]) != 1 || len(byName["_start_c"]) != 1 {
		t.Errorf("__syscall1 and _start_c: %v, %v", byName["__syscall1"], byName["_start_c"])
	}
	if !bytes.Equal(all, build("again")) {
		t.Error("the same link wrote another file")
	}
	for _, flag := range []string{"-Wl,-S", "-Wl,--strip-debug", "-Wl,-X", "-Wl,--discard-locals"} {
		if !bytes.Equal(all, build("same", flag)) {
			t.Errorf("%s: not the file of the link without it", flag)
		}
	}
	none := build("none", "-s")
	if hasSection(t, filepath.Join(dir, "none"), ".symtab") || hasSection(t, filepath.Join(dir, "none"), ".strtab") {
		t.Error("-s: there is a symbol table")
	}
	if len(none) >= len(all) {
		t.Errorf("-s: %d bytes, with the symbols %d", len(none), len(all))
	}
	for _, flag := range []string{"-Wl,-s", "-Wl,--strip-all"} {
		if !bytes.Equal(none, build("none2", flag)) {
			t.Errorf("%s: not the file of -s", flag)
		}
	}
	// What strip makes of the file with the symbols loads the same bytes.
	if _, err := exec.LookPath("strip"); err == nil {
		mustRun(t, dir, "strip", "-o", "stripped", "all")
		samePrograms(t, filepath.Join(dir, "none"), filepath.Join(dir, "stripped"))
	}
	global := build("global", "-Wl,-x")
	checkProgSymbols(t, filepath.Join(dir, "global"), false)
	if _, byName := readSymtab(t, filepath.Join(dir, "global")); len(byName["main"]) != 1 {
		t.Error("-Wl,-x: no main")
	}
	if !bytes.Equal(global, build("global2", "-Wl,--discard-all")) {
		t.Error("-Wl,--discard-all: not the file of -Wl,-x")
	}
}

// TestDynamicSymbols: an executable that the loader starts, at a fixed address
// or anywhere, and a shared library have the table too. With gcc, GNU ld says
// the same of each symbol of the program.
func TestDynamicSymbols(t *testing.T) {
	b := newDynBench(t)
	src, _ := filepath.Abs("testdata/symtab/prog.c")
	start := b.object(b.gaston, "start", "", "-fPIE")
	for _, kind := range []string{"-no-pie", "-pie", "-shared"} {
		t.Run(kind, func(t *testing.T) {
			obj, out := "symtab"+kind+".o", "symtab"+kind
			mode := map[string]string{"-no-pie": "-fno-pie", "-pie": "-fPIE", "-shared": "-fPIC"}[kind]
			b.must(b.gaston, "-c", mode, "-o", obj, src)
			args := []string{kind, "-o", out, obj}
			if kind != "-shared" {
				args = append(args, start, "-Wl,-dynamic-linker,"+b.loader)
			}
			args = append(args, b.libc)
			b.link(b.gaston, args...)
			path := filepath.Join(b.dir, out)
			checkProgSymbols(t, path, true)
			if kind != "-shared" {
				if got := runIn(t, b.dir, path); got.status != 0 {
					t.Errorf("status %d\n%s", got.status, got.stderr)
				}
			}
			b.link(b.gaston, append([]string{"-s"}, args...)...)
			if hasSection(t, path, ".symtab") {
				t.Error("-s: there is a symbol table")
			}
			if kind != "-shared" {
				if got := runIn(t, b.dir, path); got.status != 0 {
					t.Errorf("-s: status %d\n%s", got.status, got.stderr)
				}
			}
			if !b.gcc || kind != "-shared" {
				return
			}
			// GNU ld, of the same object.
			b.link(b.gaston, args...)
			b.link("gcc", "-shared", "-o", "ld"+kind, obj, b.libc)
			_, ours := readSymtab(t, path)
			ld, err := elf.Open(filepath.Join(b.dir, "ld"+kind))
			if err != nil {
				t.Fatal(err)
			}
			defer ld.Close()
			theirs, err := ld.Symbols()
			if err != nil {
				t.Fatal(err)
			}
			seen := 0
			for _, s := range theirs {
				if !strings.HasPrefix(s.Name, "symtab_") && s.Name != "main" {
					continue
				}
				seen++
				got := ours[s.Name]
				if len(got) != 1 {
					t.Errorf("%s: %d symbols, GNU ld has one", s.Name, len(got))
					continue
				}
				// GNU ld makes a hidden symbol of a library local.
				bind := elf.ST_BIND(got[0].Info)
				if elf.ST_VISIBILITY(got[0].Other) == elf.STV_HIDDEN && elf.ST_BIND(s.Info) == elf.STB_LOCAL {
					bind = elf.STB_LOCAL
				}
				if bind != elf.ST_BIND(s.Info) || elf.ST_TYPE(got[0].Info) != elf.ST_TYPE(s.Info) || got[0].Size != s.Size {
					t.Errorf("%s: %v %v, %d bytes; GNU ld: %v %v, %d bytes", s.Name, bind, elf.ST_TYPE(got[0].Info), got[0].Size,
						elf.ST_BIND(s.Info), elf.ST_TYPE(s.Info), s.Size)
				}
			}
			if seen != len(symtabWant) {
				t.Errorf("GNU ld has %d of the %d symbols", seen, len(symtabWant))
			}
		})
	}
}
