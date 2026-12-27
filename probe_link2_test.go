package main

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// probe_link2_test.go: what other machines ask of the linker and arm64 does not:
// thread-local loads that stay as they are, distances from the thread pointer in
// data, types of sections, larger pages, and a flag with a name of its own.

const (
	rProbe2Desc   uint32 = 100 + iota // the descriptor, which has a distance to it
	rProbe2Data32                     // the distance from the thread pointer, in data
	rProbe2Data64
)

const (
	shtProbeUnwind = elf.SectionType(0x70000001)
	probe2Flag     = "__probe_flag"
	probe2SetFlag  = "__probe_set_flag"
)

type probe2Link struct{ probeLink }

func (l probe2Link) classify(rtype uint32) relocInfo {
	switch rtype {
	case rProbe2Desc:
		return relocInfo{class: relocTLSDesc, size: 4, align: 1, code: true, thread: true, slotAddend: true}
	case rProbe2Data32:
		return relocInfo{class: relocTPLocal, size: 4, align: 1, plain: true, code: true, thread: true}
	case rProbe2Data64:
		return relocInfo{class: relocTPLocal, size: 8, align: 1, plain: true, code: true, thread: true}
	}
	return l.probeLink.classify(rtype)
}

var probe2Relocs = map[string]uint32{"R_PROBE_TLSDESC": rProbe2Desc, "R_PROBE_TPDATA32": rProbe2Data32, "R_PROBE_TPDATA64": rProbe2Data64}

func (l probe2Link) relocName(rtype uint32) string {
	for name, t := range probe2Relocs {
		if t == rtype {
			return name
		}
	}
	return l.probeLink.relocName(rtype)
}

func (l probe2Link) canApply(text []byte, off uint64, use relocUse) (bool, int) {
	if use.rtype >= rProbe2Desc {
		return use.form == formGiven, 0 // no other instruction does the same
	}
	return l.probeLink.canApply(text, off, use)
}

func (l probe2Link) apply(text []byte, off uint64, use relocUse, place, sym uint64) error {
	switch use.rtype {
	case rProbe2Data32:
		binary.LittleEndian.PutUint32(text[off:], uint32(sym+uint64(use.addend)))
		return nil
	case rProbe2Data64:
		binary.LittleEndian.PutUint64(text[off:], sym+uint64(use.addend))
		return nil
	}
	return l.probeLink.apply(text, off, use, place, sym)
}

// routines has a function that returns the flag, and what sets it to 42.
func (l probe2Link) routines(set routineSet, needs routineNeeds) []linkRoutine {
	out := l.probeLink.routines(set, needs)
	if set != routinesHelpers {
		return out
	}
	get, put := newProbeCode(), newProbeCode()
	get.label("__probe_get_flag")
	get.refer(probeInsn{op: opLdp}, rProbePC32, -4, refVar, probe2Flag)
	get.add(probeInsn{op: opRet})
	put.label(probe2SetFlag)
	put.add(probeInsn{op: opMovi, n: 42})
	put.refer(probeInsn{op: opStp}, rProbePC32, -4, refVar, probe2Flag)
	put.add(probeInsn{op: opRet})
	return append(out, linkRoutine{name: "__probe_get_flag", flag: probe2Flag, code: get.result},
		linkRoutine{name: probe2SetFlag, flag: probe2Flag, init: true, code: put.result})
}

type probe2Asm struct{ probeAsm }

func (a probe2Asm) relocNamed(name string) (uint32, bool) {
	if t, ok := probe2Relocs[name]; ok {
		return t, true
	}
	return a.probeAsm.relocNamed(name)
}

// The ways to link a program: without a loader at a fixed address, and the others.
var probe2Kinds = map[string][]string{
	"static": {"-static"}, "static, musl": {"-musl", "-static"}, "exec": {"-musl", "-Wl,-Bdynamic"},
	"pie": {"-musl", "-pie"}, "static-pie": {"-musl", "-static-pie"},
}

func (b *probeBench) link2(out string, args []string, in ...string) error {
	return b.probe(slices.Concat([]string{"-nostdlib", "-o", b.path(out)}, args, in)...)
}

func probe2Open(path string, f func(*elf.File) error) error {
	file, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return f(file)
}

// probe2Rels is what a file has of relocations for the loader, by name; those
// with a symbol have a * behind it.
func probe2Rels(path string) (map[string]int, error) {
	out := map[string]int{}
	return out, probe2Open(path, func(f *elf.File) error {
		s := f.Section(".rela.dyn")
		if s == nil {
			return nil
		}
		data, err := s.Data()
		for ; len(data) > 0; data = data[24:] {
			info := binary.LittleEndian.Uint64(data[8:])
			name := tgt.link.relocName(uint32(info))
			if info>>32 != 0 {
				name += "*"
			}
			out[name]++
		}
		return err
	})
}

// refuses returns an error unless err has the text.
func refuses(err error, want string) error {
	if err == nil || !strings.Contains(err.Error(), want) {
		return fmt.Errorf("%v, want %q", err, want)
	}
	return nil
}

// probe2Unwind changes the type of .eh_frame in an object.
func probe2Unwind(b *probeBench, from, to string) error {
	data := slices.Clone(b.read(from))
	at := binary.LittleEndian.Uint64(data[40:])
	return probe2Open(b.path(from), func(f *elf.File) error {
		i := slices.IndexFunc(f.Sections, func(s *elf.Section) bool { return s.Name == ".eh_frame" })
		if i < 0 {
			return errors.New("no .eh_frame")
		}
		binary.LittleEndian.PutUint32(data[at+64*uint64(i)+4:], uint32(shtProbeUnwind))
		b.write(to, string(data))
		return nil
	})
}

const probe2TLS = `
	.section .tdata, "awT", @progbits
	.globl v
	.type v, @object
	.p2align 2
	.long 1, 2
v:	.long 30
	.long 9
	.weak none
	.hidden none
`

var probe2Cases = []probeCase{
	{"static PIE: a load of the offset that stays", func(b *probeBench) error {
		// ldp8 takes the offset without adding it, so nothing can replace it.
		if err := b.source("x.s", `.globl _start
_start:	ldp8 r1, .+6
	.reloc .-4, R_PROBE_GOTTPOFF, v-4
	rdtp r2
	add r1, r2
	ld4 r1, [r1]
	ldp8 r3, .+6
	.reloc .-4, R_PROBE_GOTTPOFF, none-4
	add r1, r3
	sys 0
`+probe2TLS); err != nil {
			return err
		}
		for _, kind := range []string{"static-pie", "pie", "exec"} {
			if err := b.link2("prog", probe2Kinds[kind], b.path("x.o")); err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			// The others have a loader for that.
			rels, err := probe2Rels(b.path("prog"))
			if err != nil || (rels["R_PROBE_TPOFF64"] == 0) != (kind == "static-pie") || kind == "static-pie" && len(rels) > 0 {
				return fmt.Errorf("%s: %v, %v", kind, rels, err)
			}
			if kind == "static-pie" {
				if err := runs(30, b.path("prog")); err != nil {
					return fmt.Errorf("%s: %w", kind, err)
				}
			}
		}
		return nil
	}},
	{"static PIE: a descriptor", func(b *probeBench) error {
		if err := b.source("x.s", ".globl _start\n_start: lea r1, .+6\n.reloc .-4, R_PROBE_TLSDESC, v-4\nsys 0\n"+probe2TLS); err != nil {
			return err
		}
		return refuses(b.link2("prog", probe2Kinds["static-pie"], b.path("x.o")), "relocation R_PROBE_TLSDESC against 'v' needs a descriptor, which nothing fills in a static PIE")
	}},
	{"offset from the thread pointer in data", func(b *probeBench) error {
		for size, load := range map[string]string{"32": "ld4s", "64": "ld8"} {
			// The word for none is 0, although it has an addend.
			if err := b.source("x.s", strings.NewReplacer("LOAD", load, "SIZE", size).Replace(`.globl _start
_start:	lea r2, word
	LOAD r1, [r2]
	rdtp r3
	add r1, r3
	ld4 r1, [r1]
	lea r2, zero
	LOAD r2, [r2]
	add r1, r2
	sys 0
`+probe2TLS+`	.data
	.byte 1
word:	.quad 0
	.reloc word, R_PROBE_TPDATASIZE, v+4
zero:	.quad 0
	.reloc zero, R_PROBE_TPDATASIZE, none+4
`)); err != nil {
				return err
			}
			for kind, args := range probe2Kinds {
				err := b.link2("prog", args, b.path("x.o"))
				if err != nil {
					return fmt.Errorf("%s, %s: %w", size, kind, err)
				}
				if rels, err := probe2Rels(b.path("prog")); err != nil || len(rels) > 0 {
					return fmt.Errorf("%s, %s: %v, %v", size, kind, rels, err)
				}
				if err := runs(9, b.path("prog")); err != nil {
					return fmt.Errorf("%s, %s: %w", size, kind, err)
				}
			}
		}
		return nil
	}},
	{"offset from the thread pointer in the data of a library", func(b *probeBench) error {
		const lib = `.globl get
get:	lea r2, word
	ld8 r1, [r2]
	rdtp r0
	add r0, r1
	ld4 r0, [r0]
	lea r2, own
	ld8 r1, [r2]
	rdtp r3
	add r1, r3
	ld4 r1, [r1]
	add r0, r1
	ret
` + probe2TLS + `mine:	.long 5
	.section .rodata
word:	.quad 0
	.reloc word, R_PROBE_TPDATA64, v
own:	.quad 0
	.reloc own, R_PROBE_TPDATA64, mine-12
`
		// The program has the word for v of the library too.
		const prog = `.globl _start
_start:	call get
	mov r4, r0
	lea r2, word
	ld8 r1, [r2]
	rdtp r3
	add r1, r3
	ld4 r1, [r1]
	add r1, r4
	sys 0
	.section .tdata, "awT", @progbits
	.long 1, 2, 3, 4, 5
	.data
word:	.quad 0
	.reloc word, R_PROBE_TPDATASIZE, v
	.type v, @tls_object
`
		so := b.path("lib.so")
		if err := all(
			func() error { return b.source("lib.s", lib) },
			func() error { return b.link2("lib.so", []string{"-musl", "-shared"}, b.path("lib.o")) },
			func() error { return b.source("prog.s", strings.ReplaceAll(prog, "SIZE", "64")) },
			func() error { return b.source("prog32.s", strings.ReplaceAll(prog, "SIZE", "32")) },
			func() error { return b.source("lib32.s", strings.ReplaceAll(lib, "TPDATA64", "TPDATA32")) },
		); err != nil {
			return err
		}
		if rels, err := probe2Rels(so); err != nil || rels["R_PROBE_TPOFF64*"] != 1 || rels["R_PROBE_TPOFF64"] != 1 || len(rels) != 2 {
			return fmt.Errorf("the library has %v, %v", rels, err)
		}
		if err := probe2Open(so, func(f *elf.File) error {
			if flags, err := f.DynValue(elf.DT_FLAGS); err != nil || len(flags) != 1 || flags[0]&uint64(elf.DF_STATIC_TLS) == 0 {
				return fmt.Errorf("DT_FLAGS of the library: %#x, %v", flags, err)
			}
			return nil
		}); err != nil {
			return err
		}
		for _, kind := range []string{"exec", "pie"} {
			if err := b.link2("prog", probe2Kinds[kind], b.path("prog.o"), so); err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			if rels, err := probe2Rels(b.path("prog")); err != nil || rels["R_PROBE_TPOFF64*"] != 1 || len(rels) != 1 {
				return fmt.Errorf("%s: %v, %v", kind, rels, err)
			}
			if err := runs(30+2+30, b.path("prog"), so); err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			if err := refuses(b.link2("prog", probe2Kinds[kind], b.path("prog32.o"), so), "relocation R_PROBE_TPDATA32 against symbol 'v'"); err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
		}
		return refuses(b.link2("no.so", []string{"-musl", "-shared"}, b.path("lib32.o")), "can not be used when making a shared object")
	}},
	{"type of .eh_frame", func(b *probeBench) error {
		const code = ": .cfi_startproc\nmovi r1, 3\nsys 0\n.cfi_endproc\n"
		if err := all(
			func() error { return b.source("a.s", ".globl _start\n_start"+code) },
			func() error { return b.source("b.s", "other"+code) },
			func() error { return probe2Unwind(b, "a.o", "ua.o") },
			func() error { return probe2Unwind(b, "b.o", "ub.o") },
		); err != nil {
			return err
		}
		// Without a loader the program has one section of all that is only read.
		type link struct {
			in   []string
			want elf.SectionType
		}
		links := []link{
			{[]string{"ua.o", "ub.o"}, shtProbeUnwind}, {[]string{"a.o", "b.o"}, elf.SHT_PROGBITS},
			// GNU ld takes the type of the first.
			{[]string{"ua.o", "b.o"}, shtProbeUnwind}, {[]string{"a.o", "ub.o"}, elf.SHT_PROGBITS},
		}
		for _, l := range links {
			in := []string{b.path(l.in[0]), b.path(l.in[1])}
			for kind, args := range map[string][]string{"static": {"-static"}, "exec": {"-musl", "-Wl,-Bdynamic"}, "pie": {"-musl", "-pie"},
				"library": {"-musl", "-shared"}, "-r": {"-r"}} {
				if err := b.link2("out", args, in...); err != nil {
					return fmt.Errorf("%q, %s: %w", l.in, kind, err)
				}
				if kind == "static" {
					if err := runs(3, b.path("out")); err != nil {
						return err
					}
					continue
				}
				if err := probe2Open(b.path("out"), func(f *elf.File) error {
					n := 0
					for _, s := range f.Sections {
						if s.Name == ".eh_frame" {
							n++
							if s.Type != l.want || s.Flags != elf.SHF_ALLOC {
								return fmt.Errorf("type %v, flags %v", s.Type, s.Flags)
							}
						}
					}
					hdr := f.Section(".eh_frame_hdr")
					if n != 1 || (hdr != nil) == (kind == "-r") {
						return fmt.Errorf("%d sections, table: %v", n, hdr != nil)
					}
					if hdr != nil {
						if data, err := hdr.Data(); err != nil || binary.LittleEndian.Uint32(data[8:]) != 2 {
							return fmt.Errorf("the table: % x, %v", data, err)
						}
					}
					return nil
				}); err != nil {
					return fmt.Errorf("%q, %s: %w", l.in, kind, err)
				}
			}
		}
		// A machine that does not have the type.
		tgt.sectionTypes = nil
		for _, args := range [][]string{{"-static"}, {"-musl", "-pie"}} {
			if err := refuses(b.link2("out", args, b.path("ua.o")), "section .eh_frame of type"); err != nil {
				return err
			}
		}
		return nil
	}},
	{"personality routine", func(b *probeBench) error {
		for encoding, size := range map[byte]int{0x00: 8, 0x02: 2, 0x03: 4, 0x04: 8, 0x0a: 2, 0x0b: 4, 0x0c: 8, 0x10: 8, 0x1b: 4, 0x1c: 8, 0x80: 8, 0x9b: 4, 0x9c: 8,
			0x01: 0, 0x05: 0, 0x08: 0, 0x09: 0, 0x50: 0, 0xff: 0} {
			if got := encodedSize(encoding); got != size {
				return fmt.Errorf("an address in encoding %#x has %d bytes, want %d", encoding, got, size)
			}
		}
		for _, encoding := range []string{"0x1b", "0x9b", "0x3", "0x0", "0x4"} {
			if err := b.source("x.s", ".globl _start\nnop\n_start: .cfi_startproc\n.cfi_personality "+encoding+", pers\n.cfi_lsda 0x1b, pers\nmovi r1, 3\nsys 0\npers: ret\n.cfi_endproc\n"); err != nil {
				return fmt.Errorf("%s: %w", encoding, err)
			}
			if err := b.link2("prog", probe2Kinds["exec"], b.path("x.o")); err != nil {
				return fmt.Errorf("%s: %w", encoding, err)
			}
			if err := probe2Open(b.path("prog"), func(f *elf.File) error {
				hdr := f.Section(".eh_frame_hdr")
				if hdr == nil {
					return errors.New("no .eh_frame_hdr")
				}
				data, err := hdr.Data()
				if err != nil {
					return err
				}
				// One entry, for _start.
				if n, at := binary.LittleEndian.Uint32(data[8:]), hdr.Addr+uint64(int64(int32(binary.LittleEndian.Uint32(data[12:])))); n != 1 || at != f.Entry {
					return fmt.Errorf("%d entries, the first for %#x, and _start is %#x", n, at, f.Entry)
				}
				return nil
			}); err != nil {
				return fmt.Errorf("%s: %w", encoding, err)
			}
		}
		return nil
	}},
	{"-m of the linker", func(b *probeBench) error {
		if err := b.source("x.s", ".globl _start\n_start: movi r1, 3\nsys 0\n"); err != nil {
			return err
		}
		for _, m := range []string{"-Wl,-melf64probe", "-Wl,-m,elf64probe", "-Wl,-m,elf_other_probe", "-Wl,-melf_other_probe"} {
			if err := b.link2("prog", []string{"-static", m}, b.path("x.o")); err != nil {
				return fmt.Errorf("%s: %w", m, err)
			}
		}
		if err := refuses(b.link2("prog", []string{"-static", "-Wl,-m,aarch64linux"}, b.path("x.o")), "-m aarch64linux: the linker is for elf64probe"); err != nil {
			return err
		}
		return refuses(b.link2("prog", []string{"-static", "-Wl,-maarch64linux"}, b.path("x.o")), "the linker does not implement '-maarch64linux'")
	}},
	{"pages of a static executable", func(b *probeBench) error {
		if err := b.source("x.s", ".globl _start\n_start: lea r2, one\nld4 r1, [r2]\nlea r2, two\nld4 r3, [r2]\nadd r1, r3\nlea r2, three\nst4 r1, [r2]\nld4 r1, [r2]\nsys 0\n"+
			".section .rodata\none: .long 3\n.data\ntwo: .long 4\n.bss\nthree: .long 0\n"); err != nil {
			return err
		}
		for _, page := range []uint64{0, 0x1000, 0x10000} {
			tgt.staticPage = page
			if page == 0 {
				page = tgt.maxPage
			}
			for _, kind := range []string{"static", "static, musl"} {
				if err := b.link2("prog", probe2Kinds[kind], b.path("x.o")); err != nil {
					return err
				}
				if err := probe2Open(b.path("prog"), func(f *elf.File) error {
					used := map[uint64]bool{}
					for _, p := range f.Progs {
						if p.Type != elf.PT_LOAD {
							continue
						}
						if p.Align != page || p.Off%page != p.Vaddr%page || p.Memsz > 0 && used[p.Vaddr/page] {
							return fmt.Errorf("pages of %#x: %+v", page, p.ProgHeader)
						}
						used[p.Vaddr/page] = true
					}
					return nil
				}); err != nil {
					return err
				}
				if err := runs(7, b.path("prog")); err != nil {
					return fmt.Errorf("pages of %#x: %w", page, err)
				}
			}
		}
		return nil
	}},
	{"constructor for the flag", func(b *probeBench) error {
		so := b.path("lib.so")
		if err := all(
			func() error { return b.source("lib.s", ".globl get\nget: call __probe_get_flag\nret\n") },
			func() error { return b.link2("lib.so", []string{"-musl", "-shared"}, b.path("lib.o")) },
			func() error { return b.source("x.s", ".globl _start\n_start: call get\nmov r1, r0\nsys 0\n") },
			func() error { return b.link2("prog", probe2Kinds["exec"], b.path("x.o"), so) },
			func() error { return runs(42, b.path("prog"), so) },
		); err != nil {
			return err
		}
		if err := probe2Open(so, func(f *elf.File) error {
			if s := f.Section(".init_array"); s == nil || s.Size != 8 {
				return fmt.Errorf("the constructors of the library: %+v", s)
			}
			return nil
		}); err != nil {
			return err
		}
		// A library that does not use the flag has no constructor.
		if err := all(
			func() error { return b.source("none.s", ".globl get\nget: movi r0, 1\nret\n") },
			func() error { return b.link2("none.so", []string{"-musl", "-shared"}, b.path("none.o")) },
		); err != nil {
			return err
		}
		return probe2Open(b.path("none.so"), func(f *elf.File) error {
			if f.Section(".init_array") != nil {
				return errors.New("a constructor that nothing needs")
			}
			return nil
		})
	}},
}

func TestProbeLink2(t *testing.T) {
	for _, c := range probe2Cases {
		t.Run(c.name, func(t *testing.T) {
			withProbe(func() {
				with := *probeTarget
				with.link, with.asm = probe2Link{}, probe2Asm{}
				with.sectionTypes = map[string]elf.SectionType{"unwind": shtProbeUnwind}
				with.emulations = append(slices.Clone(with.emulations), "elf_other_probe")
				targets[len(targets)-1], tgt = &with, &with
				if err := c.run(&probeBench{t, t.TempDir()}); err != nil {
					t.Error(err)
				}
			})
		})
	}
}

// TestLinkArm64Keeps: what the target says so that arm64's output stays as it was,
// where the rule for other targets is another one.
func TestLinkArm64Keeps(t *testing.T) {
	b := &probeBench{t, t.TempDir()}
	link := func(src string, args ...string) *elf.File {
		t.Helper()
		in := b.write("x.s", src)
		if out, err := exec.Command(driverBin(t), slices.Concat(args, []string{"-nostdlib", "-o", b.path("out"), in})...).CombinedOutput(); err != nil {
			t.Fatalf("%q: %v: %s", args, err, out)
		}
		f, err := elf.Open(b.path("out"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	for encoding, table := range map[string]bool{"0x9b": true, "0x0": false} { // GNU ld has the table for both
		f := link(".globl f\nf: .cfi_startproc\n.cfi_personality "+encoding+", p\nret\n.cfi_endproc\n.hidden p\n.globl p\np: ret\n", "-musl", "-shared")
		if got := f.Section(".eh_frame_hdr") != nil; got != table {
			t.Errorf("personality %s: .eh_frame_hdr: %v, want %v", encoding, got, table)
		}
	}
	for _, p := range link(".globl main\n.globl _start\nmain: ret\n_start: ret\n", "-musl", "-static").Progs {
		if p.Type == elf.PT_LOAD && p.Align != 4096 {
			t.Errorf("a segment of a static executable is aligned to %#x", p.Align)
		}
	}
}
