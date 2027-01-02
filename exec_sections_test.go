package main

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// checkExecSections checks that the sections of an executable say what its
// segments do: every loaded byte after the headers is in one section, of the
// kind of its segment, and the thread-local sections are the PT_TLS segment.
// One segment has all that is written: valgrind reads the symbols of a file
// only when it has seen a mapping of the file for each writable segment.
// tlsInPlace is how the runtime of picolibc uses that segment: where it is,
// so that all of it is in the file, though PT_TLS says only what is not zero.
func checkExecSections(t *testing.T, bin string, tlsInPlace bool) {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if len(f.Sections) < 3 || f.Section(".text") == nil || f.Section(".shstrtab") == nil {
		t.Fatalf("sections: %v", f.Sections)
	}
	if text := f.Section(".text"); f.Entry < text.Addr || f.Entry >= text.Addr+text.Size {
		t.Errorf("the entry %#x is not in .text (%#x, %#x bytes)", f.Entry, text.Addr, text.Size)
	}
	// The code follows the headers as the linker wrote them: strip leaves
	// out the program header of a segment that has nothing, and moves nothing.
	headers := f.Section(".text").Offset
	if headers < uint64(64+56*len(f.Progs)) {
		t.Errorf(".text is at %#x of the file, in %d program headers", headers, len(f.Progs))
	}
	writable := 0
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Flags&elf.PF_W != 0 {
			writable++
		}
	}
	if writable > 1 {
		t.Errorf("%d writable segments", writable)
	}
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD && p.Type != elf.PT_TLS {
			continue
		}
		var file, mem uint64
		next := p.Vaddr
		if p.Type == elf.PT_LOAD && p.Off == 0 && p.Filesz > 0 {
			file, mem, next = headers, headers, p.Vaddr+headers
		}
		for _, s := range f.Sections {
			tls := s.Flags&elf.SHF_TLS != 0
			if s.Flags&elf.SHF_ALLOC == 0 || s.Addr < p.Vaddr || s.Addr+s.Size > p.Vaddr+p.Memsz ||
				p.Type == elf.PT_TLS && !tls || s.Type == elf.SHT_NOBITS && tls != (p.Type == elf.PT_TLS) {
				continue
			}
			if s.Type == elf.SHT_NOBITS && p.Type == elf.PT_LOAD && s.Addr > next && s.Addr%tgt.staticPage == 0 && s.Addr-next < tgt.staticPage {
				// The memory that starts as zeros begins on a page of its
				// own, in the segment of the data.
				mem += s.Addr - next
			} else if s.Addr != next {
				t.Errorf("%s is at %#x, after a section that ends at %#x", s.Name, s.Addr, next)
			}
			if s.Addr%s.Addralign != 0 || p.Type == elf.PT_TLS && s.Addralign > p.Align {
				t.Errorf("%s: address %#x, alignment %d, in a segment aligned to %d", s.Name, s.Addr, s.Addralign, p.Align)
			}
			if want := (p.Flags&elf.PF_W != 0) || p.Type == elf.PT_TLS; (s.Flags&elf.SHF_WRITE != 0) != want {
				t.Errorf("%s: flags %v in a segment with %v", s.Name, s.Flags, p.Flags)
			}
			if (s.Flags&elf.SHF_EXECINSTR != 0) != (p.Flags&elf.PF_X != 0) {
				t.Errorf("%s: flags %v in a segment with %v", s.Name, s.Flags, p.Flags)
			}
			next = s.Addr + s.Size
			mem += s.Size
			if s.Type != elf.SHT_NOBITS {
				file += s.Size
				if s.Offset-p.Off != s.Addr-p.Vaddr {
					t.Errorf("%s: at %#x of the file, its segment has address %#x at %#x", s.Name, s.Offset, p.Vaddr, p.Off)
				}
			}
		}
		if p.Type == elf.PT_TLS && tlsInPlace && file == p.Memsz {
			file = p.Filesz
		}
		if file != p.Filesz || mem != p.Memsz {
			t.Errorf("segment %v at %#x: %#x bytes of the file and %#x of memory, its sections have %#x and %#x",
				p.Type, p.Vaddr, p.Filesz, p.Memsz, file, mem)
		}
	}
}

// stripped returns the program as the host's strip writes it, with the
// options of BusyBox's Makefile. Without strip the test goes on without it.
func stripped(t *testing.T, bin string) string {
	t.Helper()
	if _, err := exec.LookPath("strip"); err != nil {
		t.Log("no strip")
		return ""
	}
	out := bin + ".stripped"
	if msg, err := exec.Command("strip", "-s", "--remove-section=.note", "--remove-section=.comment", bin, "-o", out).CombinedOutput(); err != nil {
		t.Fatalf("strip: %v\n%s", err, msg)
	}
	return out
}

// samePrograms checks that two executables have the same program headers.
func samePrograms(t *testing.T, a, b string) {
	t.Helper()
	var progs [2][]elf.ProgHeader
	for i, path := range []string{a, b} {
		f, err := elf.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range f.Progs {
			h := p.ProgHeader
			if h.Filesz == 0 {
				h.Off = 0 // where nothing is
			}
			progs[i] = append(progs[i], h)
		}
		f.Close()
	}
	if len(progs[0]) != len(progs[1]) {
		t.Fatalf("%d and %d program headers", len(progs[0]), len(progs[1]))
	}
	for i := range progs[0] {
		if progs[0][i] != progs[1][i] {
			t.Errorf("program header %d: %+v became %+v", i, progs[0][i], progs[1][i])
		}
	}
}

// TestExecutableSections: an executable has section headers, which GNU strip
// asks for ("the input file has no sections" otherwise, and BusyBox's make
// stops there), and the stripped program is the same program.
func TestExecutableSections(t *testing.T) {
	requireProgRunner(t)
	lib := buildLibgastonc(t)
	dir := tree(t, map[string]string{
		"plain.c": "#include <stdio.h>\nint main(void) { puts(\"plain\"); return 0; }\n",
		// Only code: no data, and nothing from the library.
		"code.c": "int main(void) { return 0; }\n",
	})
	for _, src := range []string{filepath.Join(dir, "plain.c"), filepath.Join(dir, "code.c"), "testdata/tls/single.c"} {
		t.Run(filepath.Base(src), func(t *testing.T) {
			obj, bin := filepath.Join(t.TempDir(), "p.o"), filepath.Join(t.TempDir(), "prog")
			if err := compileObjPath(src, obj, nil); err != nil {
				t.Fatal(err)
			}
			if err := link(bin, []string{obj, lib}); err != nil {
				t.Fatal(err)
			}
			checkExecSections(t, bin, true)
			want := runOutput(t, bin)
			if s := stripped(t, bin); s != "" {
				checkExecSections(t, s, true)
				if got := runOutput(t, s); got != want {
					t.Errorf("stripped: got\n%swant\n%s", got, want)
				}
			}
		})
	}
}

// TestExecutableSectionsMusl is the same with musl, whose start code reads
// PT_TLS: the stripped file has the program headers of the linked one.
func TestExecutableSectionsMusl(t *testing.T) {
	requireProgRunner(t)
	for _, name := range []string{"single", "align", "objects"} {
		t.Run(name, func(t *testing.T) {
			obj := filepath.Join(t.TempDir(), name+".o")
			if err := compileObjPath("testdata/tls/"+name+".c", obj, nil); err != nil {
				t.Fatal(err)
			}
			bin := linkMusl(t, obj)
			checkExecSections(t, bin, false)
			want := runOutput(t, bin)
			if s := stripped(t, bin); s != "" {
				checkExecSections(t, s, false)
				samePrograms(t, bin, s)
				if got := runOutput(t, s); got != want {
					t.Errorf("stripped: got\n%swant\n%s", got, want)
				}
				os.Remove(s)
			}
		})
	}
}
