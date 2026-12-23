package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// asmInsns assembles src and returns the .text words and relocation types.
func asmInsns(t *testing.T, src string) (obj string, words []uint32, types []uint32) {
	t.Helper()
	obj = gasObject(t, "in", src)
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	text, err := f.Section(".text").Data()
	if err != nil {
		t.Fatal(err)
	}
	words = make([]uint32, len(text)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(text[4*i:])
	}
	types = make([]uint32, len(words))
	if sec := f.Section(".rela.text"); sec != nil {
		rela, err := sec.Data()
		if err != nil {
			t.Fatal(err)
		}
		for ; len(rela) >= 24; rela = rela[24:] {
			types[binary.LittleEndian.Uint64(rela)/4] = binary.LittleEndian.Uint32(rela[8:])
		}
	}
	return obj, words, types
}

// ldText links obj with GNU ld, .text at place, and returns its words, or ld's
// error.
func ldText(t *testing.T, obj string, place, sym uint64) ([]uint32, error) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "out")
	out, err := exec.Command("ld", "-static", "-e", "0", "-Ttext", fmt.Sprintf("%#x", place),
		"--defsym", fmt.Sprintf("sym=%#x", sym), "-o", bin, obj).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%v: %s", err, out)
	}
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	text, err := f.Section(".text").Data()
	if err != nil {
		t.Fatal(err)
	}
	words := make([]uint32, len(text)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(text[4*i:])
	}
	return words, nil
}

// TestRelocInsn compares each relocation of code with what GNU ld makes of the
// same object, at the limits of its range, and beyond them wants an error.
func TestRelocInsn(t *testing.T) {
	requireInterop(t)
	if _, err := exec.LookPath("ld"); err != nil {
		t.Skip("no GNU ld")
	}
	const (
		text = 0x40000000
		mib  = 1 << 20
		gib  = 1 << 30
	)
	page := func(places ...uint64) []uint64 { return places }
	for _, tt := range []struct {
		typ   uint32
		insn  string // refers to sym
		as    string // what a relaxed instruction becomes, in GNU as syntax
		place uint64
		good  []uint64 // addresses of sym
		bad   []uint64
	}{
		{rAArch64AdrPrelPgHi21, "adrp x3, sym", "", 5 * gib, page(0x123456789, 5*gib, 5*gib-1, gib, 9*gib-1), page(gib-1, 9*gib)},
		{rAArch64AdrPrelPgHi21, "adrp x3, sym+0x1001", "", text, page(0, 0x40000fff, 0x12345678), nil},
		{rAArch64AdrPrelPgHi21NC, "adrp x30, :pg_hi21_nc:sym", "", 5 * gib, page(0x123456789, gib-1, 9*gib, 1<<46), nil},
		{rAArch64AddAbsLo12NC, "add x3, x4, :lo12:sym", "", text, page(0, 0x12345fff, 0x12345678, 0x123456789a), nil},
		{rAArch64Ldst8AbsLo12NC, "strb w3, [x4, :lo12:sym]", "", text, page(0, 0x12345fff, 0x12345678), nil},
		{rAArch64Ldst16AbsLo12NC, "ldrh w3, [x4, :lo12:sym]", "", text, page(0x12345ffe, 0x12345678), page(0x12345677)},
		{rAArch64Ldst32AbsLo12NC, "ldr w3, [x4, :lo12:sym]", "", text, page(0x12345ffc, 0x12345678), page(0x12345676)},
		{rAArch64Ldst64AbsLo12NC, "str x3, [x4, :lo12:sym]", "", text, page(0x12345ff8, 0x12345678), page(0x12345674)},
		{rAArch64Ldst64AbsLo12NC, "ldr d3, [x4, :lo12:sym+8]", "", text, page(0x12345ff8, 0x12345678), page(0x12345674)},
		{rAArch64Ldst128AbsLo12NC, "ldr q3, [x4, :lo12:sym]", "", text, page(0x12345ff0, 0x12345670), page(0x12345678)},
		{rAArch64Call26, "bl sym", "", text, page(text, text+128*mib-4, text-128*mib), page(text+128*mib, text-128*mib-4, text+2)},
		{rAArch64Jump26, "b sym", "", text, page(text, text+128*mib-4, text-128*mib), page(text+128*mib, text-128*mib-4, text+2)},
		{rAArch64CondBr19, "b.ne sym", "", text, page(text, text+mib-4, text-mib), page(text+mib, text-mib-4, text+2)},
		{rAArch64CondBr19, "cbz x7, sym", "", text, page(text+64, text-64), page(text + mib)},
		{rAArch64TstBr14, "tbnz x7, #45, sym", "", text, page(text, text+mib/32-4, text-mib/32), page(text+mib/32, text-mib/32-4, text+2)},
		{rAArch64AdrGotPage, "adrp x3, :got:sym", "adrp x3, sym", 5 * gib, page(0x123456789, gib), page(gib-1, 9*gib)},
		{rAArch64Ld64GotLo12NC, "ldr x3, [x4, :got_lo12:sym]", "add x3, x4, :lo12:sym", text, page(0, 0x12345fff, 0x12345678), nil},
	} {
		_, in, types := asmInsns(t, tt.insn+"\n")
		if types[0] != tt.typ {
			t.Errorf("%s: relocation %s, want %s", tt.insn, relocName(types[0]), relocName(tt.typ))
			continue
		}
		ref := tt.insn
		if tt.as != "" {
			ref = tt.as
		}
		obj, _, _ := asmInsns(t, ref+"\n")
		var addend uint64
		if _, a, ok := strings.Cut(tt.insn, "sym+"); ok {
			fmt.Sscan(strings.TrimSuffix(a, "]"), &addend)
		}
		for _, sym := range tt.good {
			want, err := ldText(t, obj, tt.place, sym)
			if err != nil {
				t.Errorf("%s, sym=%#x: %v", tt.insn, sym, err)
				continue
			}
			got, err := relocInsn(in[0], tt.typ, tt.place, sym+addend)
			if err != nil || got != want[0] {
				t.Errorf("%s, sym=%#x: got %#08x, %v, GNU ld gives %#08x", tt.insn, sym, got, err, want[0])
			}
		}
		for _, sym := range tt.bad {
			if got, err := relocInsn(in[0], tt.typ, tt.place, sym+addend); err == nil {
				t.Errorf("%s, sym=%#x: got %#08x, want an error", tt.insn, sym, got)
			}
		}
	}
}

// TestRelocInsnTLS does the same for thread-local storage. The variable is at
// offset at in the only TLS section, so 16+at bytes from the thread pointer.
func TestRelocInsnTLS(t *testing.T) {
	requireInterop(t)
	if _, err := exec.LookPath("ld"); err != nil {
		t.Skip("no GNU ld")
	}
	for _, at := range []uint64{0, 4095 - 16, 4096 - 16, 0x54321, 0xfedcba} {
		obj, in, types := asmInsns(t, fmt.Sprintf(`
add x3, x4, #:tprel_hi12:v
add x3, x3, #:tprel_lo12_nc:v
adrp x5, :gottprel:v
ldr x5, [x5, :gottprel_lo12:v]
.section .tbss,"awT",@nobits
.space %d
.globl v
v: .space 1`, at))
		want, err := ldText(t, obj, 0x400000, 0)
		if err != nil {
			t.Fatal(err)
		}
		for i, typ := range []uint32{rAArch64TLSLEAddHi12, rAArch64TLSLEAddLo12NC, rAArch64TLSIEAdrPage21, rAArch64TLSIELd64Lo12NC} {
			got, err := relocInsn(in[i], typ, 0x400000+4*uint64(i), 16+at)
			if types[i] != typ || err != nil || got != want[i] {
				t.Errorf("%s (have %s), offset %#x: got %#08x, %v, GNU ld gives %#08x", relocName(typ), relocName(types[i]), at, got, err, want[i])
			}
		}
	}
	const adrp, ldr, ldrOther, add = 0x90000005, 0xf94000a5, 0xf94000a6, 0x91000000
	for _, tt := range []struct {
		insn, typ uint32
		offset    uint64
	}{
		{add, rAArch64TLSLEAddHi12, 1 << 24},
		{adrp, rAArch64TLSIEAdrPage21, 1 << 32},
		{add, rAArch64TLSIEAdrPage21, 16},
		{add, rAArch64TLSIELd64Lo12NC, 16},
		{ldrOther, rAArch64TLSIELd64Lo12NC, 16},
		{add, rAArch64AdrGotPage, 16},
		{add, rAArch64Ld64GotLo12NC, 16},
		{ldr, 9999, 16},
	} {
		if got, err := relocInsn(tt.insn, tt.typ, 0, tt.offset); err == nil {
			t.Errorf("%s on %#08x with %#x: got %#08x, want an error", relocName(tt.typ), tt.insn, tt.offset, got)
		}
	}
}

// TestLinkGCCProgram: objects of gcc as it is normally used, at every level,
// link with gaston's linker and print what the host's program does.
func TestLinkGCCProgram(t *testing.T) {
	requireInterop(t)
	lib := buildLibgastonc(t)
	want, err := os.ReadFile("testdata/link_gcc/main.out")
	if err != nil {
		t.Fatal(err)
	}
	for _, flags := range []string{"-O0", "-O2", "-Os", "-O0 -fno-pie", "-O2 -fno-pie", "-O2 -fPIE", "-O2 -mno-outline-atomics -ffunction-sections -fdata-sections"} {
		t.Run(flags, func(t *testing.T) {
			dir := t.TempDir()
			var objs []string
			for _, name := range []string{"main", "other"} {
				obj := filepath.Join(dir, name+".o")
				args := append(strings.Fields(flags), "-w", "-fno-builtin", "-fno-stack-protector", "-U_FORTIFY_SOURCE", "-c", "-o", obj, "testdata/link_gcc/"+name+".c")
				if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
					t.Fatalf("gcc: %v\n%s", err, out)
				}
				objs = append(objs, obj)
			}
			ref, bin := filepath.Join(dir, "ref"), filepath.Join(dir, "prog")
			if out, err := exec.Command("gcc", append([]string{"-static", "-o", ref}, objs...)...).CombinedOutput(); err != nil {
				t.Fatalf("gcc: %v\n%s", err, out)
			}
			if got := runOutput(t, ref); got != string(want) {
				t.Errorf("GNU ld: got\n%s", got)
			}
			if err := link(bin, append(objs, lib)); err != nil {
				t.Fatal(err)
			}
			if got := runOutput(t, bin); got != string(want) {
				t.Errorf("got\n%swant\n%s", got, want)
			}
		})
	}
}
