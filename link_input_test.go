package main

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// objEditor changes fields of an object file.
type objEditor struct {
	t   *testing.T
	raw []byte
	f   *elf.File
}

func editObject(t *testing.T, path string) *objEditor {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return &objEditor{t, raw, f}
}

// section returns the section header of the named section.
func (e *objEditor) section(name string) []byte {
	e.t.Helper()
	for i, s := range e.f.Sections {
		if s.Name == name {
			return e.raw[binary.LittleEndian.Uint64(e.raw[40:])+uint64(i)*64:]
		}
	}
	e.t.Fatalf("no section %s", name)
	return nil
}

// symbol returns the symbol table entry of the named symbol.
func (e *objEditor) symbol(name string) []byte {
	e.t.Helper()
	syms, err := e.f.Symbols()
	if err != nil {
		e.t.Fatal(err)
	}
	for i, s := range syms {
		if s.Name == name {
			return e.raw[e.f.Section(".symtab").Offset+uint64(i+1)*24:]
		}
	}
	e.t.Fatalf("no symbol %s", name)
	return nil
}

// rela returns the first relocation of a section.
func (e *objEditor) rela(section string) []byte {
	return e.raw[e.f.Section(".rela"+section).Offset:]
}

const linkInputSrc = `
int data[2] = { 1, 2 };
int common;
int zero __attribute__((weak));
int *pointer = data;
int other(void) { return 3; }
void _start_c(long *sp) {}
int main(void) { return other() + data[0] + common + zero + *pointer; }
`

// TestLinkInputErrors: the linker reports input that it does not understand, in
// both modes, and never leaves it out silently.
func TestLinkInputErrors(t *testing.T) {
	useCommon(t)
	src := filepath.Join(t.TempDir(), "in.c")
	if err := os.WriteFile(src, []byte(linkInputSrc), 0644); err != nil {
		t.Fatal(err)
	}
	obj := strings.TrimSuffix(src, "c") + "o"
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	const (
		shType, shFlags, shSize, shInfo, shAlign = 4, 8, 32, 44, 48
		symInfo, symShndx, symValue, symSize     = 4, 6, 8, 16
	)
	for _, tt := range []struct {
		name string
		edit func(e *objEditor)
		want string
	}{
		{"machine", func(e *objEditor) { le.PutUint16(e.raw[18:], uint16(elf.EM_X86_64)) }, "is for another machine (EM_X86_64"},
		{"text relocation", func(e *objEditor) { le.PutUint32(e.rela(".text")[8:], 274) }, "in.o: unsupported relocation type R_AARCH64_ADR_PREL_LO21 against '"},
		{"data relocation", func(e *objEditor) { le.PutUint32(e.rela(".data")[8:], 258) }, "in.o: unsupported relocation type R_AARCH64_ABS32 against 'data' in .rela.data"},
		{"unknown relocation", func(e *objEditor) { le.PutUint32(e.rela(".data")[8:], 9999) }, "unsupported relocation type 9999 against 'data'"},
		{"unaligned relocation", func(e *objEditor) { e.rela(".text")[0] |= 2 }, "relocation at offset"},
		{"relocation outside", func(e *objEditor) { le.PutUint64(e.rela(".text"), 1<<20) }, "relocation at offset 1048576 of .text"},
		{"relocation outside data", func(e *objEditor) { le.PutUint64(e.rela(".data"), 1<<63) }, "relocation at offset 9223372036854775808 of .data"},
		{"partial relocation", func(e *objEditor) { h := e.section(".rela.text"); le.PutUint64(h[shSize:], le.Uint64(h[shSize:])-8) }, "not a multiple of 24"},
		{"relocated section", func(e *objEditor) { le.PutUint32(e.section(".rela.data")[shInfo:], 999) }, "relocation section .rela.data for section 999"},
		{"section type", func(e *objEditor) { le.PutUint32(e.section(".data")[shType:], uint32(elf.SHT_HASH)) }, "section .data of type SHT_HASH"},
		{"compact relocations", func(e *objEditor) { le.PutUint32(e.section(".rela.data")[shType:], 0x40000014) }, "section .rela.data of type"},
		{"section flags", func(e *objEditor) {
			le.PutUint64(e.section(".data")[shFlags:], uint64(elf.SHF_ALLOC|elf.SHF_WRITE|elf.SHF_OS_NONCONFORMING))
		}, "SHF_OS_NONCONFORMING"},
		{"section alignment", func(e *objEditor) { le.PutUint64(e.section(".data")[shAlign:], 24) }, "section .data with alignment 24"},
		{"section size", func(e *objEditor) { le.PutUint64(e.section(".bss")[shSize:], 1<<50) }, "section .bss with alignment"},
		{"common alignment", func(e *objEditor) { le.PutUint64(e.symbol("common")[symValue:], 12) }, "common symbol 'common' with alignment 12"},
		{"common size", func(e *objEditor) { le.PutUint64(e.symbol("common")[symSize:], 1<<62) }, "common symbol 'common' with alignment 4 and size 4611686018427387904"},
		{"weak common", func(e *objEditor) { e.symbol("common")[symInfo] = 2<<4 | 1 }, "common symbol 'common' of type STT_OBJECT and binding STB_WEAK"},
		{"thread-local common", func(e *objEditor) { e.symbol("common")[symInfo] = 1<<4 | 6 }, "common symbol 'common' of type STT_TLS"},
		{"ifunc", func(e *objEditor) { e.symbol("other")[symInfo] = 1<<4 | 10 }, "indirect function 'other'"},
		{"unique symbol", func(e *objEditor) { e.symbol("data")[symInfo] = 10<<4 | 1 }, "symbol 'data' of binding"},
		{"section index", func(e *objEditor) { le.PutUint16(e.symbol("data")[symShndx:], 0xff20) }, "symbol 'data' with section index 0xff20"},
		{"symbol name", func(e *objEditor) { le.PutUint32(e.symbol("data"), 1<<30) }, "is outside .strtab"},
		{"section not linked", func(e *objEditor) {
			le.PutUint16(e.symbol("data")[symShndx:], uint16(slices.IndexFunc(e.f.Sections, func(s *elf.Section) bool { return s.Name == ".strtab" })))
		}, "against 'data' in section .strtab, which is not linked"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := editObject(t, obj)
			tt.edit(e)
			bad := filepath.Join(t.TempDir(), "in.o")
			if err := os.WriteFile(bad, e.raw, 0644); err != nil {
				t.Fatal(err)
			}
			for _, musl := range []bool{false, true} {
				err := linkWithOptions(filepath.Join(t.TempDir(), "prog"), nil, []string{bad}, linkOptions{musl: musl})
				if err == nil || !strings.Contains(err.Error(), tt.want) {
					t.Errorf("musl %v: got error %v, want %s", musl, err, tt.want)
				}
			}
		})
	}
}

// gasObject assembles src with the host's gcc.
func gasObject(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".s")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	obj := strings.TrimSuffix(path, "s") + "o"
	if out, err := exec.Command("gcc", "-c", "-o", obj, path).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	return obj
}

// TestLinkForeignSections: sections that only other compilers and assemblers
// make are errors where the program would lose something.
func TestLinkForeignSections(t *testing.T) {
	requireInterop(t)
	for _, tt := range []struct{ name, src, want string }{
		{"ctors", `.section .ctors.00100,"aw"; .xword main`, "section .ctors.00100, which nothing runs"},
		{"init", `.section .init,"ax"; nop`, "section .init, which nothing runs"},
		{"execstack", `.section .note.GNU-stack,"x",@progbits`, "an executable stack"},
		{"writable code", `.section .wcode,"awx"; nop`, "section .wcode of type SHT_PROGBITS with flags"},
	} {
		obj := gasObject(t, tt.name, ".globl main; .text; main: ret\n"+tt.src+"\n")
		if err := link(filepath.Join(t.TempDir(), "prog"), []string{obj}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got error %v, want %s", tt.name, err, tt.want)
		}
	}
}

// TestLinkForeignObject: a gcc object with branches to other functions as tail
// calls, unwind tables, two sections of one name, absolute symbols and
// zero-initialized data in a named section links and runs as with gcc's linker.
func TestLinkForeignObject(t *testing.T) {
	requireInterop(t)
	const src = "testdata/link_foreign/"
	dir := t.TempDir()
	gcc := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
	}
	foreign := filepath.Join(dir, "foreign.o")
	gcc("-c", "-O2", "-w", "-ffreestanding", "-fno-builtin", "-fno-pic", "-mcmodel=large",
		"-mpc-relative-literal-loads", "-fno-stack-protector", "-fasynchronous-unwind-tables", "-o", foreign, src+"foreign.c")
	symbols := gasObject(t, "symbols", `.globl absolute, absolute_zero, second_data
absolute = 0x1234
absolute_zero = 0
.data
.xword 1
.section .data,"aw",@progbits,unique,1
second_data: .xword 77`)
	main := filepath.Join(dir, "main.o")
	if err := compileObjPath(src+"main.c", main, nil); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "ref")
	gcc("-static", "-o", ref, main, foreign, symbols)
	want := runOutput(t, ref)
	if want != "15 7 8 1234 0 77\n" {
		t.Errorf("linked by gcc: got %q", want)
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, []string{main, foreign, symbols, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, bin); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestArchiveInput: archives by GNU ar, with long member names, are read, and
// damaged ones are errors.
func TestArchiveInput(t *testing.T) {
	requireProgRunner(t)
	if _, err := exec.LookPath("ar"); err != nil {
		t.Skip("no ar")
	}
	var objs []string
	for _, src := range [][2]string{
		{"a_rather_long_member_name", "int helper(void) { return 4; }"},
		{"main", "int helper(void); int main(void) { return helper() - 4; }"},
	} {
		path := filepath.Join(t.TempDir(), src[0])
		if err := os.WriteFile(path+".c", []byte(src[1]), 0644); err != nil {
			t.Fatal(err)
		}
		if err := compileObjPath(path+".c", path+".o", nil); err != nil {
			t.Fatal(err)
		}
		objs = append(objs, path+".o")
	}
	lib := filepath.Join(t.TempDir(), "lib.a")
	if out, err := exec.Command("ar", "rcs", lib, objs[0]).CombinedOutput(); err != nil {
		t.Fatalf("ar: %v\n%s", err, out)
	}
	members, _, err := archiveRead(lib)
	if err != nil || len(members) != 1 || members[0].name != "a_rather_long_member_name.o" {
		t.Fatalf("got members %v, %v", members, err)
	}
	bin := filepath.Join(t.TempDir(), "prog")
	if err := link(bin, []string{objs[1], lib}); err != nil {
		t.Fatal(err)
	}
	runOutput(t, bin)

	good, err := os.ReadFile(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		raw  []byte
		want string
	}{
		{"size field", append([]byte(strings.Replace(string(good[:68]), "`", "x", 1)), good[68:]...), "bad member header at offset 8"},
		{"cut header", append(slices.Clone(good), "junk"...), "truncated member"},
	} {
		if err := os.WriteFile(lib, tt.raw, 0644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := archiveRead(lib); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v, want %s", tt.name, err, tt.want)
		}
	}
}
