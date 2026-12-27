package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// probe_sections_test.go: what a neutral file can take for granted while arm64
// and the programs of probe_run_test.go stay right: that code comes in one section
// and in words of 4 bytes, that the GOT has the form of AArch64, that a load from
// there can always be computed. Each case is one where that is wrong.
//
// Behind this are the faults that were planted in neutral code and that the
// other tests of the probe did not notice.

// ── variants of the probe ─────────────────────────────────────────────────

// Relocations that only the variants below have.
const (
	rProbeGOTOff32   = 64 + iota // the distance of a slot from the GOT (relocGOTBase)
	rProbeTLSDesc32              // of the descriptor of a thread-local object
	rProbeByte                   // a distance of 8 bits in data
	rProbeTLSDescDyn             // the descriptor, for the loader
)

var probeMoreRelocs = map[uint32]struct {
	name string
	info relocInfo
}{
	rProbeGOTOff32:   {"R_PROBE_GOTOFF32", relocInfo{class: relocGOTBase, size: 4, align: 1, code: true, slotAddend: true}},
	rProbeTLSDesc32:  {"R_PROBE_TLSDESC32", relocInfo{class: relocTLSDesc, size: 4, align: 1, code: true, thread: true, slotAddend: true}},
	rProbeByte:       {"R_PROBE_BYTE", relocInfo{class: relocPC, size: 1, align: 1, plain: true, code: true}},
	rProbeTLSDescDyn: {"R_PROBE_TLSDESC", relocInfo{}},
}

// probeMoreLink is the linker's part of the probe with those.
type probeMoreLink struct{ probeLink }

func (l probeMoreLink) classify(rtype uint32) relocInfo {
	if r, ok := probeMoreRelocs[rtype]; ok {
		return r.info
	}
	return l.probeLink.classify(rtype)
}

func (l probeMoreLink) relocName(rtype uint32) string {
	if r, ok := probeMoreRelocs[rtype]; ok {
		return r.name
	}
	return l.probeLink.relocName(rtype)
}

func (l probeMoreLink) dyn() *dynRelocs {
	d := l.probeLink.dyn()
	d.tlsDesc = rProbeTLSDescDyn
	return d
}

// The way to a thread-local object through its descriptor, 14 bytes, which leaves
// the distance from the thread pointer in r0:
//
//	lea r1, descriptor; ld8 r2, [r1]; callr r2
const probeDescSize = 14

func (l probeMoreLink) canApply(text []byte, off uint64, use relocUse) (bool, int) {
	switch use.rtype {
	case rProbeGOTOff32, rProbeByte:
		return use.form == formGiven, 0
	case rProbeTLSDesc32:
		at := off - 2
		return use.form == formGiven || (use.form == formTPLocal || use.form == formTPSlot) && uint64(len(text)) >= at+probeDescSize &&
			text[at] == opLea && text[at+6] == opLd+3 && text[at+12] == opCallr, 0
	}
	return l.probeLink.canApply(text, off, use)
}

func (l probeMoreLink) apply(text []byte, off uint64, use relocUse, place, sym uint64) error {
	value := sym + uint64(use.addend) - place
	var code []byte
	switch {
	case use.rtype == rProbeByte:
		if int64(value) != int64(int8(value)) {
			return relocRange(value)
		}
		text[off] = byte(value)
		return nil
	case use.rtype == rProbeGOTOff32, use.rtype == rProbeTLSDesc32 && use.form == formGiven:
		if int64(value) != int64(int32(value)) {
			return relocRange(value)
		}
		binary.LittleEndian.PutUint32(text[off:], uint32(value))
		return nil
	case use.rtype != rProbeTLSDesc32:
		return l.probeLink.apply(text, off, use, place, sym)
	case use.form == formTPLocal:
		code = probeInsn{op: opMovi, n: int64(sym)}.encode()
	case use.form == formTPSlot: // from the end of an instruction that has its field here
		code = probeInsn{op: opLdp + 3, n: int64(sym - (place + 4))}.encode()
	}
	copy(text[off-2:], append(code, probeNops(probeDescSize-len(code))...))
	return nil
}

// probeMoreAsm knows their names, for .reloc.
type probeMoreAsm struct{ probeAsm }

func (a probeMoreAsm) relocNamed(name string) (uint32, bool) {
	for rtype, r := range probeMoreRelocs {
		if r.name == name {
			return rtype, true
		}
	}
	return a.probeAsm.relocNamed(name)
}

func withMore(f func() error) error {
	return another(func(t *target) { t.link, t.asm = probeMoreLink{}, probeMoreAsm{} }, f)
}

// ── links of assembler files ──────────────────────────────────────────────

// probeLinks are the kinds of link that make a program without a library.
var probeLinks = map[string][]string{
	"static":     {"-static"},
	"exec":       {"-musl", "-Wl,-Bdynamic"},
	"pie":        {"-musl", "-pie"},
	"static-pie": {"-musl", "-static-pie"},
}

// inEach assembles the sources, links them in each of the kinds, and once more
// from the object that -r makes of them, and calls check with the program.
func (b *probeBench) inEach(kinds string, sources []string, check func(kind, prog string) error) error {
	var in []string
	for i, src := range sources {
		name := fmt.Sprintf("s%d", i)
		if err := b.source(name+".s", src); err != nil {
			return fmt.Errorf("%s.s: %w", name, err)
		}
		in = append(in, b.path(name+".o"))
	}
	all := b.path("all.o")
	if err := b.probe(append([]string{"-r", "-nostdlib", "-o", all}, in...)...); err != nil {
		return fmt.Errorf("-r: %w", err)
	}
	for _, kind := range strings.Fields(kinds) {
		for _, objects := range [][]string{in, {all}} {
			how := kind
			if len(objects) == 1 && objects[0] == all {
				how += " after -r"
			}
			prog := b.path("prog")
			err := b.probe(slices.Concat(probeLinks[kind], []string{"-nostdlib", "-o", prog}, objects)...)
			if err == nil {
				err = check(kind, prog)
			}
			if err != nil {
				return fmt.Errorf("%s: %w", how, err)
			}
		}
	}
	return nil
}

func ends(want int64) func(kind, prog string) error {
	return func(_, prog string) error { return runs(want, prog) }
}

const everyLink = "static exec pie static-pie"

// Code in three sections, none of which has a length that is a multiple of
// anything. In front of what is called or read is a byte that is no instruction
// and no part of the value, so that an address that is rounded, or an addend that
// is lost, ends the program. The last byte of the code is a relocated one.
const probeOddSections = `
	.text
	nop
	.globl _start
_start:	call f
	mov r1, r0
	sys 0
	.section .text.unlikely, "ax", @progbits
	.byte 0xff, 0xff
f:	lea r2, val
	ld4 r0, [r2]
	ldg r3, loc@got
	ld4 r3, [r3]
	add r0, r3
	lea r3, first
	ld1 r3, [r3]
	add r0, r3
	call g
	ret
	.byte 0xff
k:	addi r0, 2
	ret
	.section .text.hot, "ax", @progbits
	.byte 0xff
g:	addi r0, 1
	jz r7, g
	.byte 0x52
	.reloc ., R_PROBE_PC8, k-1
	.byte 0
	.data
first:	.byte 4
val:	.long 30
	.byte 0x77
loc:	.long 5
`

const probeOddSum = 30 + 5 + 4 + 1 + 2

// Another object in front of it, with sections of the same names.
const probeOddFront = ".text\nnop\nret\n.data\n.byte 1, 2, 3\n.section .text.unlikely,\"ax\",@progbits\nret\n.section .text.hot,\"ax\",@progbits\nnop\nnop\nret\n"

// withGOT makes the beginning of the probe's .got.plt another one.
func withGOT(got probeGOT, f func() error) error {
	return another(func(t *target) { t.link = probeLink{&got} }, f)
}

var probeSectionCases = []probeCase{
	{"odd sections", func(b *probeBench) error {
		return b.inEach(everyLink, []string{probeOddFront, probeOddSections}, ends(probeOddSum))
	}},
	{"a byte at the end of data", func(b *probeBench) error {
		// 9 - 2, which is where the value is from the byte.
		const src = ".text\n.globl _start\n_start: lea r2, end\nld1s r1, [r2]\naddi r1, 49\nsys 0\n" +
			".data\n.byte 1\nthere: .byte 5, 6, 7, 8, 9, 10\nend: .reloc ., R_PROBE_BYTE, there-1\n.byte 0\n"
		return withMore(func() error { return b.inEach(everyLink, []string{probeOddFront, src}, ends(49-7)) })
	}},
	{"alignment of code", func(b *probeBench) error {
		const start = ".text\n.globl _start\n_start: lea r1, far\next r1, r1, 0\naddi r1, 9\nlea r2, near\next r2, r2, 0\nadd r1, r2\nsys 0\n"
		return b.inEach(everyLink, []string{start, ".globl far\n.p2align 8\nfar: ret\n", ".text\nret\n.globl near\n.p2align 7\nnear: ret\n"}, func(_, prog string) error {
			m, err := runProbe(prog)
			if err == nil && (!m.exited || m.status != 9 && m.status != 9+128) {
				err = fmt.Errorf("the addresses end with %#x", m.status-9)
			}
			return err
		})
	}},
	{"alignment of a section of code", func(b *probeBench) error {
		for _, align := range []uint64{1, 2, 8} {
			err := another(func(t *target) { t.codeAlign = align }, func() error {
				if err := b.source("x.s", "ret\n"); err != nil {
					return err
				}
				f, err := elf.Open(b.path("x.o"))
				if err != nil {
					return err
				}
				defer f.Close()
				if got := f.Section(".text").Addralign; got != align {
					return fmt.Errorf("instructions are aligned to %d, and .text to %d", align, got)
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	}},
	{"load of the GOT that stays", func(b *probeBench) error {
		// A jump through a slot cannot become anything else. The two functions and
		// the word are local, and each has a slot of its own.
		const src = `
	.text
	nop
	.globl _start
_start:	movi r0, 0
	call one
	call two
	pushm_w
	mov r1, r0
	sys 0
one:	.byte 0x63
	.reloc ., R_PROBE_GOTPC32, f-4
	.long 0
two:	.byte 0x63
	.reloc ., R_PROBE_GOTPC32, g-4
	.long 0
	.byte 0xff
f:	addi r0, 5
	ret
	.byte 0xff
g:	addi r0, 6
	ret
	.data
	.byte 7
word:	.long 31
`
		text := strings.Replace(src, "pushm_w", ".byte 0x65\n.reloc ., R_PROBE_GOTPC32, word-4\n.long 0\npop r2\nld4 r2, [r2]\nadd r0, r2\n", 1)
		if err := b.inEach("exec pie static-pie", []string{probeOddFront, text}, ends(42)); err != nil {
			return err
		}
		err := b.inEach("static", []string{text}, ends(0))
		if err == nil || !strings.Contains(err.Error(), "unsupported relocation type R_PROBE_GOTPC32") {
			return fmt.Errorf("a static link has no GOT: %v", err)
		}
		return nil
	}},
	{"archive", func(b *probeBench) error {
		// Members need each other, one nobody needs, and all have an odd length.
		in := []string{}
		for name, src := range map[string]string{
			"start": ".text\n.globl _start\n_start: call a\nmov r1, r0\nsys 0\n",
			"a":     ".text\nnop\n.globl a\na: call b\naddi r0, 1\nret\n",
			"b":     ".text\n.byte 0xff, 0xff\n.globl b\nb: ldp4 r0, c\nret\n.section .text.hot,\"ax\",@progbits\nnop\n",
			"c":     ".data\n.byte 1\n.globl c\nc: .long 41\n",
			"d":     ".text\n.globl d\nd: call missing\n",
		} {
			if err := b.source(name+".s", src); err != nil {
				return err
			}
			if name != "start" {
				in = append(in, b.path(name+".o"))
			}
		}
		slices.Sort(in)
		if err := b.archive(in...); err != nil {
			return err
		}
		for kind, args := range probeLinks {
			for _, first := range [][]string{nil, {"-r"}} {
				start := b.path("start.o")
				if first != nil {
					if err := b.probe("-r", "-nostdlib", "-o", b.path("all.o"), start, b.path("lib.a")); err != nil {
						return err
					}
					start = b.path("all.o")
				}
				if err := b.probe(slices.Concat(args, []string{"-nostdlib", "-o", b.path("prog"), start, b.path("lib.a")})...); err != nil {
					return fmt.Errorf("%s %q: %w", kind, first, err)
				}
				if err := runs(42, b.path("prog")); err != nil {
					return fmt.Errorf("%s %q: %w", kind, first, err)
				}
			}
		}
		return nil
	}},

	// ── the GOT and the tables of the loader ──
	{"beginning of the GOT", func(b *probeBench) error {
		for _, got := range []probeGOT{
			{header: 16, module: 8, resolver: 0},              // as on RISC-V
			{header: 40, module: 24, resolver: 8, base: true}, // as on no machine
			{header: 24, module: 8, resolver: 16},
		} {
			err := withGOT(got, func() error {
				for _, args := range [][2][]string{{nil, nil}, {{"-fPIE"}, {"-pie"}}, {nil, {"-Wl,-z,now"}}} {
					if _, err := b.dynamic(args[0], args[1]); err != nil {
						return fmt.Errorf("%q: %w", args[1], err)
					}
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("%+v: %w", got, err)
			}
		}
		return nil
	}},
	{"slots by their distance from the GOT", func(b *probeBench) error { return gotOffCase(b) }},
	{"the same, with a PLT", func(b *probeBench) error {
		return another(func(t *target) {
			t.link, t.asm = probeMoreLink{probeLink{&probeGOT{header: 24, module: 8, resolver: 16}}}, probeMoreAsm{}
		}, func() error {
			return gotOffLibrary(b)
		})
	}},
	{"the same, with a PLT that has the base", func(b *probeBench) error { return withMore(func() error { return gotOffLibrary(b) }) }},
	{"search table of the unwinder", func(b *probeBench) error {
		const src = `
	.text
	nop
	.globl _start, one, two, three
	.type one, @function
	.type two, @function
	.type three, @function
_start:	.cfi_startproc
	call one
	mov r1, r0
	sys 0
	.cfi_endproc
	.section .text.hot, "ax", @progbits
	nop
three:	.cfi_startproc
	movi r0, 6
	ret
	.cfi_endproc
	.text
one:	.cfi_startproc
	push r6
	.cfi_def_cfa_offset 16
	pop r6
	jmp three
	.cfi_endproc
two:	.cfi_startproc
	ret
	.cfi_endproc
`
		if err := b.inEach("exec pie", []string{probeOddFront, src}, func(_, prog string) error {
			if err := checkEhFrameHdr(prog, 4); err != nil {
				return err
			}
			return runs(6, prog)
		}); err != nil {
			return err
		}
		so := b.path("lib.so")
		if err := b.probe("-musl", "-nostdlib", "-shared", "-o", so, b.path("s0.o"), b.path("s1.o")); err != nil {
			return err
		}
		return checkEhFrameHdr(so, 4, "_start", "one", "two", "three")
	}},
	{"symbol versions", probeVersionsCase},

	// ── thread-local storage ──
	{"alignment of the thread-local segment", func(b *probeBench) error {
		const src = `
	.text
	.globl _start
_start:	rdtp r2
	addi r2, wide@tpoff
	ext r1, r2, 0
	rdtp r2
	addi r2, small@tpoff
	ld4 r2, [r2]
	add r1, r2
	sys 0
	.section .tdata, "awT", @progbits
	.p2align 2
	.long 1, 2, 3
small:	.long 33
	.long 4
	.section .tbss, "awT", @nobits
	.p2align 8
wide:	.zero 5
`
		for _, more := range [][]string{nil, {"-Wl,-z,norelro"}} {
			err := b.inEach(everyLink, []string{src}, func(kind, prog string) error {
				if more != nil {
					if err := b.probe(slices.Concat(probeLinks[kind], more, []string{"-nostdlib", "-o", prog, b.path("s0.o")})...); err != nil {
						return err
					}
				}
				return runs(33, prog)
			})
			if err != nil {
				return fmt.Errorf("%q: %w", more, err)
			}
		}
		return nil
	}},
	{"where the thread-local segment is", func(b *probeBench) error {
		// The target is asked about the segment that the program header says. That
		// begins at a multiple of its alignment in a dynamic link.
		const src = ".text\n.globl _start\n_start: rdtp r2\naddi r2, v@tpoff\nld4 r1, [r2]\nsys 0\n.section .tdata,\"awT\",@progbits\n.p2align 2\n.long 1\nv: .long 8\n.section .tbss,\"awT\",@nobits\n.p2align 6\n.zero 3\n"
		asked := map[[3]uint64]bool{}
		return another(func(t *target) { t.link = askedLink{probeLink{}, asked} }, func() error {
			return b.inEach(everyLink, []string{src}, func(kind, prog string) error {
				m, err := runProbe(prog)
				if err := exits(m, err, 8); err != nil {
					return err
				}
				p := m.mods[0].tls
				if want := [3]uint64{p.Vaddr, p.Memsz, p.Align}; !asked[want] || kind != "static" && p.Vaddr%p.Align != 0 {
					return fmt.Errorf("the segment is %#x, and the target was asked about %#x", want, slices.Collect(maps.Keys(asked)))
				}
				clear(asked)
				return nil
			})
		})
	}},
	{"thread-local descriptors", func(b *probeBench) error { return withMore(func() error { return tlsDescCase(b) }) }},

	// ── more kinds of link ──
	{"static position-independent executable", func(b *probeBench) error {
		in, err := b.program("-fPIE")
		if err != nil {
			return err
		}
		for _, more := range [][]string{nil, {"-Wl,--gc-sections"}, {"-Wl,-z,now"}} {
			prog := b.path("prog")
			if err := b.probe(slices.Concat([]string{"-musl", "-static-pie", "-nostdlib", "-o", prog}, more, in)...); err != nil {
				return fmt.Errorf("%q: %w", more, err)
			}
			f, err := elf.Open(prog)
			if err != nil {
				return err
			}
			defer f.Close()
			needed, _ := f.ImportedLibraries()
			if f.Type != elf.ET_DYN || f.Section(".interp") != nil || len(needed) > 0 || f.Section(".plt") != nil {
				return fmt.Errorf("%q: %v, with a loader, a library or a PLT", more, f.Type)
			}
			// Its own start-up code knows this kind alone.
			relas, _ := f.Section(".rela.dyn").Data()
			for ; len(relas) > 0; relas = relas[24:] {
				if typ := uint32(binary.LittleEndian.Uint64(relas[8:])); typ != rProbeRelative {
					return fmt.Errorf("%q: a relocation %s", more, tgt.link.relocName(typ))
				}
			}
			if err := runs(probeExit, prog); err != nil {
				return fmt.Errorf("%q: %w", more, err)
			}
		}
		return nil
	}},
	{"repair", probeRepairCase},
}

// askedLink remembers what it was asked about the thread-local segment.
type askedLink struct {
	probeLink
	asked map[[3]uint64]bool
}

func (l askedLink) tpOffset(vaddr, size, align uint64) uint64 {
	l.asked[[3]uint64{vaddr, size, align}] = true
	return l.probeLink.tpOffset(vaddr, size, align)
}

// ── .eh_frame_hdr ─────────────────────────────────────────────────────────

// checkEhFrameHdr reads the table as an unwinder does: n functions in their order,
// each with the entry of .eh_frame that is about it. The functions with the names
// are there.
func checkEhFrameHdr(path string, n int, names ...string) error {
	f, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hdr, frame := f.Section(".eh_frame_hdr"), f.Section(".eh_frame")
	i := slices.IndexFunc(f.Progs, func(p *elf.Prog) bool { return p.Type == elf.PT_GNU_EH_FRAME })
	if hdr == nil || frame == nil || i < 0 || f.Progs[i].Vaddr != hdr.Addr || f.Progs[i].Filesz != hdr.Size {
		return errors.New("no .eh_frame_hdr")
	}
	table, _ := hdr.Data()
	records, _ := frame.Data()
	word := func(b []byte, at uint64) uint64 { return uint64(int64(int32(binary.LittleEndian.Uint32(b[at:])))) }
	if len(table) != 12+8*n || !slices.Equal(table[:4], []byte{1, 0x1b, 3, 0x3b}) || hdr.Addr+4+word(table, 4) != frame.Addr || word(table, 8) != uint64(n) {
		return fmt.Errorf(".eh_frame_hdr is % x, for %d functions", table, n)
	}
	there := map[uint64]bool{}
	last := uint64(0)
	for at := uint64(12); at < uint64(len(table)); at += 8 {
		start, fde := hdr.Addr+word(table, at), hdr.Addr+word(table, at+4)-frame.Addr
		if there[start] = true; start <= last || fde+12 > uint64(len(records)) {
			return fmt.Errorf("the table is not in order: % x", table)
		}
		if last = start; frame.Addr+fde+8+word(records, fde+8) != start {
			return fmt.Errorf("the entry for %#x is about %#x", start, frame.Addr+fde+8+word(records, fde+8))
		}
	}
	syms, _ := f.DynamicSymbols()
	for _, name := range names {
		if i := slices.IndexFunc(syms, func(s elf.Symbol) bool { return s.Name == name }); i < 0 || !there[syms[i].Value] {
			return fmt.Errorf("the table has nothing about %s", name)
		}
	}
	return nil
}

// ── the GOT as the base ───────────────────────────────────────────────────

// probeGOTOffs loads two addresses from slots that it finds from the GOT on.
const probeGOTOffs = `
	.text
	nop
	.globl sum
sum:	lea r4, _GLOBAL_OFFSET_TABLE_
	mov r5, r4
	.byte 0x13, 5
	.reloc ., R_PROBE_GOTOFF32, loc
	.long 0
	ld8 r5, [r5]
	ld4 r0, [r5]
	mov r5, r4
	.byte 0x13, 5
	.reloc ., R_PROBE_GOTOFF32, val
	.long 0
	ld8 r5, [r5]
	ld4 r5, [r5]
	add r0, r5
	ret
	.data
	.byte 1
	.globl val
val:	.long 30
loc:	.long 12
`

func gotOffCase(b *probeBench) error {
	const start = ".text\n.globl _start\n_start: call sum\nmov r1, r0\nsys 0\n"
	return withMore(func() error {
		return b.inEach("exec pie static-pie", []string{start, probeGOTOffs}, ends(42))
	})
}

// gotOffLibrary has the same in a library, which calls a function of the program.
func gotOffLibrary(b *probeBench) error {
	src := strings.Replace(probeGOTOffs, "	ret\n", "	push r0\n	call more\n	pop r5\n	add r0, r5\n	ret\n", 1)
	so := b.path("lib.so")
	return all(
		func() error { return b.source("lib.s", src) },
		func() error { return b.probe("-musl", "-nostdlib", "-shared", "-o", so, b.path("lib.o")) },
		func() error {
			return b.source("user.s", ".text\n.globl _start, more\n_start: call sum\nmov r1, r0\nsys 0\nmore: movi r0, 8\nret\n")
		},
		func() error { return b.probe("-musl", "-nostdlib", "-o", b.path("prog"), b.path("user.o"), so) },
		func() error { return runs(50, b.path("prog"), so) })
}

// ── descriptors of thread-local objects ───────────────────────────────────

func tlsDescCase(b *probeBench) error {
	load := func(name string) string {
		return "\t.byte 0x40, 1\n\t.reloc ., R_PROBE_TLSDESC32, " + name + "-4\n\t.long 0\n\tld8 r2, [r1]\n\tcallr r2\n\trdtp r1\n\tadd r0, r1\n\tld4 r0, [r0]\n"
	}
	lib := ".text\nnop\n.globl get\nget:\n" + load("own") + "push r0\n" + load("shown") + "pop r1\nadd r0, r1\nret\n" +
		".section .tdata,\"awT\",@progbits\n.long 1\nown: .long 7\n.globl shown\nshown: .long 9\n"
	user := ".text\n.globl _start\n_start: call get\npush r0\n" + load("shown") + "push r0\n" + load("mine") + "pop r1\nadd r1, r0\npop r0\nadd r1, r0\nsys 0\n" +
		".section .tdata,\"awT\",@progbits\n.byte 1\n.p2align 2\nmine: .long 17\n"
	kinds := func(path string) (map[uint32]int, error) {
		f, err := elf.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		n := map[uint32]int{}
		if s := f.Section(".rela.dyn"); s != nil {
			data, _ := s.Data()
			for ; len(data) > 0; data = data[24:] {
				n[uint32(binary.LittleEndian.Uint64(data[8:]))]++
			}
		}
		return n, nil
	}
	want := func(path string, n map[uint32]int) error {
		if got, err := kinds(path); err != nil || !maps.Equal(got, n) {
			return fmt.Errorf("%s has the relocations %v, want %v (%v)", path, got, n, err)
		}
		return nil
	}
	so, prog := b.path("lib.so"), b.path("prog")
	if err := all(
		func() error { return b.source("lib.s", lib) },
		func() error { return b.source("user.s", user) },
		func() error { return b.probe("-musl", "-nostdlib", "-shared", "-o", so, b.path("lib.o")) },
		// One is for a symbol, since another file can have shown, and one is not.
		func() error { return want(so, map[uint32]int{rProbeTLSDescDyn: 2}) },
	); err != nil {
		return err
	}
	for _, args := range [][]string{{"-Wl,-Bdynamic"}, {"-pie"}} {
		if err := all(
			func() error {
				return b.probe(slices.Concat([]string{"-musl", "-nostdlib", "-o", prog}, args, []string{b.path("user.o"), so})...)
			},
			// The program knows where its own object is, and the loader tells it about the other.
			func() error { return want(prog, map[uint32]int{rProbeTPOff64: 1}) },
			func() error { return runs(7+9+9+17, prog, so) },
		); err != nil {
			return fmt.Errorf("%q: %w", args, err)
		}
	}
	// With the library's object in the program all of it is known.
	for kind, args := range probeLinks {
		if err := all(
			func() error {
				return b.probe(slices.Concat(args, []string{"-nostdlib", "-o", prog, b.path("user.o"), b.path("lib.o")})...)
			},
			func() error { return want(prog, map[uint32]int{}) },
			func() error { return runs(7+9+9+17, prog) },
		); err != nil {
			return fmt.Errorf("%s: %w", kind, err)
		}
	}
	return nil
}

// ── versions of symbols ───────────────────────────────────────────────────

func probeVersionsCase(b *probeBench) error {
	const src = "int hidden(void) { return 1; }\nint old(void) { return 20; }\nint fresh(void) { return old() + hidden(); }\nint value = 22;\n"
	const user = "int old(void), fresh(void);\nextern int value;\nint main(void) { return old() + fresh() + value; }\n"
	script := b.write("v.map", "V1 { global: old; value; local: *; };\nV2 { global: fresh; } V1;\n")
	so, prog := b.path("libv.so"), b.path("prog")
	lib, err := b.objects([]string{"-fPIC"}, "lib.o", src)
	if err != nil {
		return err
	}
	in, err := b.objects(nil, "start.o", probeStart, "user.o", user)
	if err != nil {
		return err
	}
	if err := b.probe("-musl", "-nostdlib", "-shared", "-Wl,-soname,libv.so", "-Wl,--version-script="+script, "-o", so, lib[0]); err != nil {
		return err
	}
	versions := func(path string) (string, error) {
		f, err := elf.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()
		syms, err := f.DynamicSymbols()
		var out []string
		for _, s := range syms {
			out = append(out, s.Name+"@"+cmp.Or(s.Version, "-")+"@"+cmp.Or(s.Library, "-"))
		}
		slices.Sort(out)
		return strings.Join(out, " "), err
	}
	if got, err := versions(so); err != nil || got != "V1@V1@- V2@V2@- fresh@V2@- old@V1@- value@V1@-" && got != "fresh@V2@- old@V1@- value@V1@-" {
		return fmt.Errorf("the library has %s (%v)", got, err)
	}
	for _, args := range [][]string{{"-Wl,-Bdynamic"}, {"-pie"}} {
		if err := b.probe(slices.Concat([]string{"-musl", "-nostdlib", "-o", prog}, args, in, []string{so})...); err != nil {
			return fmt.Errorf("%q: %w", args, err)
		}
		if got, err := versions(prog); err != nil || !strings.Contains(got, "fresh@V2@libv.so") || !strings.Contains(got, "old@V1@libv.so") || !strings.Contains(got, "value@V1@") {
			return fmt.Errorf("%q: the program has %s (%v)", args, got, err)
		}
		if err := runs(20+21+22, prog, so); err != nil {
			return fmt.Errorf("%q: %w", args, err)
		}
	}
	return nil
}

// ── the fault of a processor ──────────────────────────────────────────────

// probeRepairLink goes round a fault: an addi whose address is 5 more than a
// multiple of 8 adds one too many. In its place comes a jump to a copy at
// another address, which jumps back. --fix-probe-addi asks for that, and
// --fix-probe-addi=wrong makes the copy add nothing, for a test of the value.
type probeRepairLink struct{ probeLink }

const (
	probeFaultyAt               = 5
	probeRepair      repairMode = 1
	probeRepairWrong repairMode = 2
)

func (probeRepairLink) repairOption(name, value string) (repairMode, bool, error) {
	switch {
	case name == "no-fix-probe-addi" && value == "":
		return 0, true, nil
	case name != "fix-probe-addi":
		return 0, false, nil
	case value == "":
		return probeRepair, true, nil
	case value == "wrong":
		return probeRepairWrong, true, nil
	}
	return 0, true, fmt.Errorf("--%s=%s: a value that there is not", name, value)
}

// each calls f with the offset of each instruction of the objects.
func (probeRepairLink) each(text []byte, objs []*objFile, f func(at uint64, i probeInsn)) {
	for _, obj := range objs {
		size := uint64(len(obj.textData))
		starts := append([]uint64{0}, obj.textStarts...)
		slices.Sort(starts)
		for n, at := range starts {
			end := size
			if n+1 < len(starts) {
				end = starts[n+1]
			}
			for at < end {
				i, err := probeDecode(text[obj.textOff+at : obj.textOff+end])
				if err != nil {
					break // data
				}
				f(obj.textOff+at, i)
				at += uint64(i.size)
			}
		}
	}
}

const probeCopySize = 1 + 6 + 5 // at most: a nop, the addi and the jump

// A relocation can make an addi of some instructions.
func (l probeRepairLink) room(text []byte, _ uint64, objs []*objFile, mode repairMode) (size uint64) {
	if mode == 0 {
		return 0
	}
	l.each(text, objs, func(_ uint64, i probeInsn) {
		if i.op == opAddi || i.op == opAddtp || i.op == opTlsgd {
			size += probeCopySize
		}
	})
	return size
}

func (l probeRepairLink) repair(text []byte, base uint64, objs []*objFile, spare uint64, mode repairMode) (uint64, error) {
	if mode == 0 {
		return uint64(len(text)), nil
	}
	var bad error
	l.each(text, objs, func(at uint64, i probeInsn) {
		if i.op != opAddi || (base+at)%8 != probeFaultyAt {
			return
		}
		if spare+probeCopySize > uint64(len(text)) {
			bad = errors.New("no room for a repair")
			return
		}
		if (base+spare)%8 == probeFaultyAt {
			spare += uint64(copy(text[spare:], probeNops(1)))
		}
		to := spare
		if mode == probeRepairWrong {
			i.n = 0
		}
		spare += uint64(copy(text[spare:], i.encode()))
		spare += uint64(copy(text[spare:], probeInsn{op: opJmp, n: int64(at + 6 - (spare + 5))}.encode()))
		copy(text[at:], append(probeInsn{op: opJmp, n: int64(to - (at + 5))}.encode(), opNop))
	})
	return spare, bad
}

func probeRepairCase(b *probeBench) error {
	// At each address by 8 is one that counts, and one that a relocation makes.
	src := ".text\n.globl _start\n_start: movi r1, 0\n"
	for range 8 {
		src += "addi r1, 1000\nnop\n"
	}
	src += "jmp next\n.section .text.hot,\"ax\",@progbits\nnop\nnext:\n"
	for range 8 {
		src += "rdtp r2\naddtp r2, v@gottpoff\nld1 r2, [r2]\nadd r1, r2\n"
	}
	src += "sys 0\n.section .tdata,\"awT\",@progbits\nv: .byte 2, 3, 3, 3\n"
	const want = 8*1000 + 8*2
	with := func(prog string) (int64, error) {
		m := newProbeMachine()
		m.faulty = true
		_, err := m.start(prog)
		if err == nil && !m.exited {
			err = errors.New("the program does not end")
		}
		return m.status, err
	}
	return another(func(t *target) { t.link = probeRepairLink{} }, func() error {
		if err := b.inEach(everyLink, []string{probeOddFront, src}, func(kind, prog string) error {
			if err := runs(want, prog); err != nil {
				return err
			}
			link := func(options ...string) error {
				return b.probe(slices.Concat(probeLinks[kind], options, []string{"-nostdlib", "-o", prog, b.path("s0.o"), b.path("s1.o")})...)
			}
			for _, c := range []struct {
				options []string
				right   bool
			}{
				{[]string{"-Wl,--fix-probe-addi"}, true},
				{[]string{"-Wl,--fix-probe-addi", "-Wl,--no-fix-probe-addi"}, false},
				{[]string{"-Wl,--no-fix-probe-addi", "-Wl,--fix-probe-addi"}, true},
				{[]string{"-Wl,--fix-probe-addi=wrong"}, false},
				{nil, false},
			} {
				if err := link(c.options...); err != nil {
					return fmt.Errorf("%q: %w", c.options, err)
				}
				got, err := with(prog)
				if (err == nil && got == want) != c.right {
					return fmt.Errorf("%q: the processor with the fault ends with %d, %v; want %d: %v", c.options, got, err, int64(want), c.right)
				}
			}
			if err := link("-Wl,--fix-probe-addi=never"); err == nil || !strings.Contains(err.Error(), "a value that there is not") {
				return fmt.Errorf("a wrong value: %v", err)
			}
			return nil
		}); err != nil {
			return err
		}
		// The options of another target are none of this one.
		if err := b.probe("-static", "-nostdlib", "-Wl,--fix-cortex-a53-843419", "-o", b.path("prog"), b.path("s1.o")); err == nil {
			return errors.New("the probe takes --fix-cortex-a53-843419")
		}
		return nil
	})
}

// probeSectionPending are cases that show a fault of neutral code, with the lane
// that has it. One that works fails the test, to be taken out here.
var probeSectionPending = map[string]string{
	"the same, with a PLT that has the base": "LINK: applyCode (dynreloc.go) takes the distance of a relocGOTBase from .got, and with pltShape.baseInPLT " +
		"_GLOBAL_OFFSET_TABLE_, from which the code counts, is .got.plt (gotBase)",
}

func TestProbeSections(t *testing.T) {
	for _, c := range probeSectionCases {
		t.Run(c.name, func(t *testing.T) {
			var err error
			withProbe(func() { err = c.run(&probeBench{t, t.TempDir()}) })
			why, pending := probeSectionPending[c.name]
			switch {
			case pending && err == nil:
				t.Errorf("this works now: take it out of probeSectionPending (%s)", why)
			case pending:
				t.Skipf("%s\nnow: %v", why, err)
			case err != nil:
				t.Error(err)
			}
		})
	}
}
