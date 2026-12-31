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

// erratumObjects assembles sites.s and compiles main.c of testdata/erratum.
func erratumObjects(t *testing.T) (main, sites string) {
	t.Helper()
	dir := t.TempDir()
	main = filepath.Join(dir, "main.o")
	if err := compileObjPath("testdata/erratum/main.c", main, nil); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("testdata/erratum/sites.s")
	if err != nil {
		t.Fatal(err)
	}
	return main, gasObject(t, "sites", string(src))
}

// codeOf returns the code of a linked program and its address.
func codeOf(t *testing.T, bin string) ([]uint32, uint64) {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sec := f.Section(".text")
	text, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	words := make([]uint32, len(text)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(text[4*i:])
	}
	return words, sec.Addr
}

// TestErratum843419: the linker repairs the sequence at both places in a page, of
// three instructions and of four, with a near target and a far one, and the
// program works and says so. GNU ld makes the same of the same objects.
func TestErratum843419(t *testing.T) {
	requireInterop(t)
	mainObj, sites := erratumObjects(t)
	lib := buildLibgastonc(t)
	dir := t.TempDir()
	// The same objects after a relocatable link, which leaves the code alone.
	rel := filepath.Join(dir, "rel.o")
	if err := relocatableLink(rel, []relInput{{name: sites}}); err != nil {
		t.Fatal(err)
	}
	archive := archiveOf(t, sites)
	for _, tt := range []struct {
		name string
		fix  a53Fix
		gcc  string
		left int // sequences in the code: one is data
	}{
		{"full", a53Full, "-Wl,--fix-cortex-a53-843419", 1},
		{"adrp", a53Adrp, "-Wl,--fix-cortex-a53-843419=adrp", 1},
		{"off", a53Off, "-mno-fix-cortex-a53-843419", 13},
	} {
		data, err := os.ReadFile("testdata/erratum/" + tt.name + ".want")
		if err != nil {
			t.Fatal(err)
		}
		want := string(data)
		for _, in := range []struct{ name, file string }{{"object", sites}, {"-r", rel}, {"archive", archive}} {
			bin := filepath.Join(dir, "prog")
			if err := linkWithOptions(bin, nil, []string{mainObj, in.file, lib}, linkOptions{repair: tt.fix}); err != nil {
				t.Fatalf("%s, %s: %v", tt.name, in.name, err)
			}
			if got := runOutput(t, bin); got != want {
				t.Errorf("%s, %s: got\n%swant\n%s", tt.name, in.name, got, want)
			}
			code, base := codeOf(t, bin)
			if n := len(erratumSites(code, base, nil)); n != tt.left {
				t.Errorf("%s, %s: %d sequences in the program, want %d", tt.name, in.name, n, tt.left)
			}
		}
		ref := filepath.Join(dir, "ref")
		if out, err := exec.Command("gcc", "-static", tt.gcc, "-o", ref, mainObj, sites).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if got := runOutput(t, ref); got != want {
			t.Errorf("%s: linked by gcc: got\n%swant\n%s", tt.name, got, want)
		}
	}
	err := linkWithOptions(filepath.Join(dir, "prog"), nil, []string{mainObj, sites, lib}, linkOptions{repair: a53Adr})
	if err == nil || !strings.Contains(err.Error(), "out of range of an ADR") {
		t.Errorf("adr, with a far target: %v", err)
	}
}

// TestErratumNoMappingSymbols: code without mapping symbols, such as gaston's
// own, is repaired as well, and the ADR alone is enough for a near target.
func TestErratumNoMappingSymbols(t *testing.T) {
	requireInterop(t)
	mainObj, _ := erratumObjects(t)
	src, err := os.ReadFile("testdata/erratum/plain.s")
	if err != nil {
		t.Fatal(err)
	}
	obj := gasObject(t, "plain", string(src))
	e := editObject(t, obj)
	syms, err := e.f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	cleared := 0
	for i, s := range syms {
		if isMappingSymbol(s.Name) {
			clear(e.raw[e.f.Section(".symtab").Offset+uint64(i+1)*24:][:4]) // its name
			cleared++
		}
	}
	if cleared < 2 {
		t.Fatalf("%d mapping symbols in %v", cleared, syms)
	}
	if err := os.WriteFile(obj, e.raw, 0o666); err != nil {
		t.Fatal(err)
	}
	for _, fix := range []a53Fix{a53Full, a53Adr} {
		bin := filepath.Join(t.TempDir(), "prog")
		if err := linkWithOptions(bin, nil, []string{mainObj, obj, buildLibgastonc(t)}, linkOptions{repair: fix}); err != nil {
			t.Fatal(err)
		}
		if got := runOutput(t, bin); got != "no_symbols: adr, 1007\n" {
			t.Errorf("mode %d: got %q", fix, got)
		}
	}
}

// TestErratumInstructions compares what is taken for the sequence with what GNU
// ld repairs, for each kind of second instruction and what may follow it.
func TestErratumInstructions(t *testing.T) {
	requireInterop(t)
	if _, err := exec.LookPath("ld"); err != nil {
		t.Skip("no GNU ld")
	}
	const last = "ldr x3, [x9, 8]"
	type sequence struct {
		insns string // after ADRP X9
		want  int    // the position of the repaired access after the ADRP
		ld    int
	}
	var tests []sequence
	for _, second := range []string{
		"ldr x1, [x2]", "str w1, [x2, 4]", "ldrb w1, [x2]", "ldrsw x1, [x2]", "prfm pldl1keep, [x2]", "str q1, [x2]",
		"ldur x1, [x2, -8]", "sturh w1, [x2, 1]", "ldr d1, [x2], 8", "str x1, [x2, 8]!", "ldtr x1, [x2]",
		"ldr x1, [x2, x3]", "str s1, [x2, w3, uxtw 2]", "ldr x1, .", "ldrsw x1, .",
		"stp x1, x3, [x2]", "stp q1, q3, [x2], 32", "stp w1, w3, [x2, -8]!", "stnp x1, x3, [x2]",
		"ldxr x1, [x2]", "ldar x1, [x2]", "stxr w4, x1, [x2]", "stlr x1, [x2]", "stxp w4, x1, x3, [x2]",
		"st1 {v1.16b}, [x2]", "st1 {v1.d}[1], [x2], 8", "st4 {v1.4s-v4.4s}, [x2]", "ld1 {v1.2d, v2.2d}, [x2]", "ld1r {v1.8h}, [x2]",
		// It writes the register: lld leaves these alone.
		"ldr x9, [x2]", "str x1, [x9], 8",
	} {
		tests = append(tests, sequence{second + "; " + last, 2, 2}, sequence{second + "; nop; " + last, 3, 3})
	}
	tests = append(tests,
		// Only lld takes these.
		sequence{"ldxp x1, x3, [x2]; " + last, 2, 0},
		sequence{"ldaxp x1, x3, [x2]; nop; " + last, 3, 0},
		// lld leaves the code alone after a branch.
		sequence{"str x1, [x2]; bl .; " + last, 3, 3},
		sequence{"str x1, [x2]; str x1, [x9]; ldr x3, [x9, 8]", 2, 2},
		sequence{"str x1, [x2]; adrp x9, .; ldr x3, [x9, 8]", 3, 3},
		sequence{"str x1, [x2]; str q1, [x9, 16]", 2, 2},
		sequence{"str x1, [x2]; prfm pldl1keep, [x9]", 2, 2},
		// And these are not the sequence.
		sequence{"ldp x1, x3, [x2]; " + last, 0, 0},
		sequence{"ldp q1, q3, [x2], 32; nop; " + last, 0, 0},
		sequence{"ldnp x1, x3, [x2]; " + last, 0, 0},
		sequence{"ldpsw x1, x3, [x2, 8]!; " + last, 0, 0},
		sequence{"nop; " + last, 0, 0},
		sequence{"nop; str x1, [x2]; " + last, 0, 0},
		sequence{"str x1, [x2]; nop; nop; " + last, 0, 0},
		sequence{"str x1, [x2]; ldr x3, [x8, 8]", 0, 0},
		sequence{"str x1, [x2]; ldur x3, [x9, -8]", 0, 0},
		sequence{"str x1, [x2]; ldr x3, [x9, x1]", 0, 0},
		sequence{"str x1, [x2]; ldp x3, x4, [x9, 16]", 0, 0},
		sequence{"str x1, [x2]; add x3, x9, 8", 0, 0},
	)
	const base = 0x400000
	var src strings.Builder
	src.WriteString(".globl sym, _start\nsym = 0x40000000\n_start:\n")
	for _, tt := range tests {
		fmt.Fprintf(&src, ".balign 4096; .fill 0xff8/4, 4, 0xd503201f; adrp x9, sym; %s; nop; nop\n", tt.insns)
	}
	obj := gasObject(t, "second", src.String())
	links := map[string][]uint32{}
	for _, fix := range []string{"", "--fix-cortex-a53-843419=adrp"} {
		bin := filepath.Join(t.TempDir(), "ref")
		args := []string{fmt.Sprintf("-Ttext=%#x", base), "-o", bin, obj}
		if fix != "" {
			args = append(args, fix)
		}
		if out, err := exec.Command("ld", args...).CombinedOutput(); err != nil {
			t.Fatalf("ld: %v\n%s", err, out)
		}
		links[fix], _ = codeOf(t, bin)
	}
	plain, fixed := links[""], links["--fix-cortex-a53-843419=adrp"]
	for i, tt := range tests {
		at := i*2048 + 0xff8/4 // each sequence ends on the next page
		got := erratum843419(plain, at, base+uint64(at)*4)
		if got != 0 {
			got -= at
		}
		if got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.insns, got, tt.want)
		}
		ld := 0
		for j := 1; j < 4; j++ {
			if plain[at+j] != fixed[at+j] {
				ld = j
			}
		}
		if ld != tt.ld {
			t.Errorf("%s: ld repairs %d, want %d", tt.insns, ld, tt.ld)
		}
	}
}

// TestErratumRange: the ADR takes the place of the ADRP as far as it reaches,
// and the veneer is within reach of a branch or it is an error.
func TestErratumRange(t *testing.T) {
	const ldr = 0xf9400123 // ldr x3, [x9]
	link := func(words, at, pages int, base uint64, mode a53Fix) ([]uint32, error) {
		code := make([]uint32, words+veneerWords)
		code[at], code[at+1], code[at+2] = encADRP(9, pages), encLDRuoff(1, 2, 0), ldr
		return fixErratum843419(code, base, nil, words, mode)
	}
	const mib = 1 << 20
	for _, off := range []int{0xff8, 0xffc} {
		for _, tt := range []struct {
			pages int
			near  bool
		}{{0, true}, {1, true}, {-1, true}, {256, true}, {257, false}, {-255, true}, {-256, false}, {1<<20 - 1, false}, {-1 << 20, false}} {
			code, err := link(2048, off/4, tt.pages, 0x400000, a53Full)
			if err != nil {
				t.Fatal(err)
			}
			if tt.near {
				want := encADR(9, tt.pages*4096-off)
				if code[off/4] != want || code[off/4+2] != ldr || len(code) != 2048 {
					t.Errorf("%#x, %d pages: %#x (want %#x), %#x, %d words", off, tt.pages, code[off/4], want, code[off/4+2], len(code))
				}
				continue
			}
			access := off/4 + 2
			if code[off/4] != encADRP(9, tt.pages) || len(code) != 2050 || code[2048] != ldr ||
				code[access] != 0x14000000|uint32(2048-access) || code[2049] != 0x14000000|uint32(access+1-2049)&0x3ffffff {
				t.Errorf("%#x, %d pages: %#x, %#x, veneer %#x", off, tt.pages, code[off/4], code[access], code[2048:])
			}
		}
	}
	// Code that does not begin at a page, as that of a program does not.
	for base := uint64(0x400000); base < 0x401000; base += 4 {
		at := int(0x401ff8-base) / 4
		code, err := link(3072, at, 1000, base, a53Full)
		if err != nil || len(code) != 3074 {
			t.Fatalf("base %#x: %d words, %v", base, len(code), err)
		}
	}
	// The sequence is cut off by the end of the code.
	for words := 1; words < 4; words++ {
		code := []uint32{encADRP(9, 1000), encLDRuoff(1, 2, 0), ldr}[:min(words, 3)]
		if n := len(erratumSites(code, 0x400ff8, nil)); n != words/3 {
			t.Errorf("%d words: %d sequences", words, n)
		}
	}
	// A branch reaches 128 MiB.
	const access = 0xff8/4 + 2
	if code, err := link(access+128*mib/4-1, access-2, 1000, 0x400000, a53Full); err != nil {
		t.Errorf("a veneer within reach: %v, %d words", err, len(code))
	}
	if _, err := link(access+128*mib/4, access-2, 1000, 0x400000, a53Full); err == nil || !strings.Contains(err.Error(), "a branch is out of range") {
		t.Errorf("a veneer out of reach: %v", err)
	}
}
