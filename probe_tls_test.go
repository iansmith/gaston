package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// probe_tls_test.go: the local-dynamic model of thread-local storage, which the
// probe itself does not have, and what the linker does with a call of
// __tls_get_addr that cannot be changed. One call finds the segment of the
// output (relocTLSLD), and what follows adds the offsets of objects to that
// (relocDTPOff).

const (
	rProbeTLSLD = rProbeCount + iota
	rProbeDTPOff32
)

// probeTLSLink is the probe with these two. The call can go if it is right behind
// tlsgd, and the offset can be another one if it is that of addi.
type probeTLSLink struct {
	probeLink
	segments *[]uint64 // what apply got for a call that goes
}

func (l probeTLSLink) classify(rtype uint32) relocInfo {
	switch rtype {
	case rProbeTLSLD:
		return relocInfo{class: relocTLSLD, size: 4, align: 1, code: true, thread: true, slotAddend: true}
	case rProbeDTPOff32:
		return relocInfo{class: relocDTPOff, size: 4, align: 1, plain: true, code: true, thread: true}
	}
	return l.probeLink.classify(rtype)
}

func (l probeTLSLink) relocName(rtype uint32) string {
	switch rtype {
	case rProbeTLSLD:
		return "R_PROBE_TLSLD"
	case rProbeDTPOff32:
		return "R_PROBE_DTPOFF32"
	}
	return l.probeLink.relocName(rtype)
}

func (l probeTLSLink) canApply(text []byte, off uint64, use relocUse) (bool, int) {
	switch use.rtype {
	case rProbeTLSLD:
		use.rtype = rProbeTLSGD // the same instructions
	case rProbeDTPOff32:
		return use.form == formGiven || use.form == formTPLocal && text[off-2] == opAddi, 0
	}
	return l.probeLink.canApply(text, off, use)
}

func (l probeTLSLink) apply(text []byte, off uint64, use relocUse, place, sym uint64) error {
	switch use.rtype {
	case rProbeTLSLD:
		use.rtype = rProbeTLSGD
		if use.form == formTPLocal { // the thread pointer: the offsets are from there
			*l.segments = append(*l.segments, sym)
			sym = 0
		}
	case rProbeDTPOff32:
		binary.LittleEndian.PutUint32(text[off:], uint32(sym+uint64(use.addend)))
		return nil
	}
	return l.probeLink.apply(text, off, use, place, sym)
}

// probeTLSCode is code with calls of __tls_get_addr.
type probeTLSCode struct{ *probeCode }

// base puts the start of the segment into r0.
func (c probeTLSCode) base(rtype uint32, name string, apart bool) {
	c.refer(probeInsn{op: opTlsgd, a: 1}, rtype, -4, refThread, name)
	if apart {
		c.add(probeInsn{op: opNop})
	}
	c.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, "__tls_get_addr")
}

func (c probeTLSCode) offset(op byte, reg int, name string, addend int64) {
	c.refer(probeInsn{op: op, a: reg}, rProbeDTPOff32, addend, refThread, name)
}

func (c probeTLSCode) ld4(reg int) { c.add(probeInsn{op: opLd + 2, a: reg, b: reg}) }
func (c probeTLSCode) ret()        { c.add(probeInsn{op: opRet}) }

// probeTLSObject writes an object with the code and with these thread-local
// objects, all of 4 or 8 bytes in .tdata: first (global, 9), a (5) and b (7 and
// 11), and c in .tbss. words has the offset of b.
func probeTLSObject(c probeTLSCode, first string) ([]byte, error) {
	res, err := c.result()
	if err != nil {
		return nil, err
	}
	code := &relSection{name: ".text", typ: elf.SHT_PROGBITS, flags: elf.SHF_ALLOC | elf.SHF_EXECINSTR, align: 1, data: res.text, size: uint64(len(res.text))}
	var data []byte
	for _, v := range []uint32{9, 5, 7, 11} {
		data = binary.LittleEndian.AppendUint32(data, v)
	}
	const tls = elf.SHF_ALLOC | elf.SHF_WRITE | elf.SHF_TLS
	tdata := &relSection{name: ".tdata", typ: elf.SHT_PROGBITS, flags: tls, align: 4, data: data, size: 16}
	tbss := &relSection{name: ".tbss", typ: elf.SHT_NOBITS, flags: tls, align: 4, size: 4}
	words := &relSection{name: ".data", typ: elf.SHT_PROGBITS, flags: elf.SHF_ALLOC | elf.SHF_WRITE, align: 4, data: make([]byte, 4), size: 4}
	l := &relLinker{sections: []*relSection{code, tdata, tbss, words, {name: noteGNUStack, typ: elf.SHT_PROGBITS, align: 1}}}
	syms := map[string]*relSym{
		first:   {name: first, bind: elf.STB_GLOBAL, typ: elf.STT_TLS, section: tdata, size: 4},
		"a":     {name: "a", bind: elf.STB_LOCAL, typ: elf.STT_TLS, section: tdata, value: 4, size: 4},
		"b":     {name: "b", bind: elf.STB_LOCAL, typ: elf.STT_TLS, section: tdata, value: 8, size: 8},
		"c":     {name: "c", bind: elf.STB_LOCAL, typ: elf.STT_TLS, section: tbss, size: 4},
		"words": {name: "words", bind: elf.STB_LOCAL, typ: elf.STT_OBJECT, section: words, size: 4},
	}
	l.globals = append(l.globals, syms[first])
	for _, name := range []string{"a", "b", "c", "words"} {
		l.locals = append(l.locals, syms[name])
	}
	for _, name := range slices.Sorted(maps.Keys(res.labels)) {
		if !strings.HasPrefix(name, ".") {
			syms[name] = &relSym{name: name, bind: elf.STB_GLOBAL, typ: elf.STT_FUNC, section: code, value: res.labels[name]}
			l.globals = append(l.globals, syms[name])
		}
	}
	for _, r := range res.refs {
		s := syms[r.name]
		if s == nil {
			s = &relSym{name: r.name, bind: elf.STB_GLOBAL}
			if r.kind == refThread {
				s.typ = elf.STT_TLS
			}
			if strings.HasPrefix(r.name, "weak") { // and nothing outside can define it
				s.bind, s.other = elf.STB_WEAK, byte(elf.STV_HIDDEN)
			}
			syms[r.name] = s
			l.globals = append(l.globals, s)
		}
		code.relas = append(code.relas, relRela{offset: r.off, typ: r.rtype, sym: s, addend: r.addend})
	}
	words.relas = []relRela{{typ: rProbeDTPOff32, sym: syms["b"]}}
	return l.write()
}

// probeTLSRun is the function: a + b[1] + c + 7, where c gets 100 first. It is
// 5 + 11 + 100 + 7. The 7 is there if the word in the data is bAt, which is where
// b is in the segment: each object has 16 bytes, and b is behind 8 of them. If keep is set one of its offsets is in an instruction that
// cannot have another, and if apart is the call is not where it could go.
const probeTLSSum = 123

func probeTLSRun(name string, bAt int64, keep, apart bool) probeTLSCode {
	c := probeTLSCode{newProbeCode()}
	c.label(name)
	c.base(rProbeTLSLD, "a", apart)
	c.add(probeInsn{op: opMov, a: 2})
	c.offset(opAddi, 2, "a", 0)
	c.ld4(2)
	c.add(probeInsn{op: opMov, a: 3})
	if keep {
		c.offset(opMovi, 4, "b", 4)
		c.add(probeInsn{op: opAdd, a: 3, b: 4})
	} else {
		c.offset(opAddi, 3, "b", 4)
	}
	c.ld4(3)
	c.add(probeInsn{op: opAdd, a: 3, b: 2})
	c.add(probeInsn{op: opMovi, a: 4, n: 100})
	c.offset(opAddi, 0, "c", 0)
	c.add(probeInsn{op: opSt + 2, a: 4, b: 0})
	c.add(probeInsn{op: opPush, a: 3})
	// Another call, which has the same two words, for another symbol.
	c.base(rProbeTLSLD, "c", apart)
	c.offset(opAddi, 0, "c", 0)
	c.ld4(0)
	c.add(probeInsn{op: opPop, a: 3})
	c.add(probeInsn{op: opAdd, a: 0, b: 3})
	c.refer(probeInsn{op: opLdp + 2, a: 4}, rProbePC32, -4, refVar, "words")
	c.add(probeInsn{op: opAdd, a: 0, b: 4})
	c.add(probeInsn{op: opAddi, a: 0, n: 7 - bAt})
	c.ret()
	return c
}

// probeTLSStart is a _start that ends the program with the sum of what the
// functions return.
func probeTLSStart(c probeTLSCode, names ...string) {
	c.label("_start")
	c.add(probeInsn{op: opMovi})
	c.add(probeInsn{op: opPush})
	for _, name := range names {
		c.refer(probeInsn{op: opCall}, rProbePLT32, -4, refCall, name)
		c.add(probeInsn{op: opPop, a: 1})
		c.add(probeInsn{op: opAdd, a: 1})
		c.add(probeInsn{op: opPush, a: 1})
	}
	c.add(probeInsn{op: opPop, a: 1})
	c.add(probeInsn{op: opSys})
}

// probeTLSGetter is a __tls_get_addr for a program without a loader, whose only
// segment begins with the object start. For another module than 1 it ends the
// program.
func probeTLSGetter(c probeTLSCode, start string) {
	c.label("__tls_get_addr")
	c.add(probeInsn{op: opLd + 3, a: 2, b: 1})
	c.add(probeInsn{op: opAddi, a: 2, n: -1})
	c.jump(probeInsn{op: opJz, a: 2}, ".good")
	c.add(probeInsn{op: opMovi, a: 1, n: 99})
	c.add(probeInsn{op: opSys})
	c.label(".good")
	c.add(probeInsn{op: opRdtp})
	c.refer(probeInsn{op: opAddi}, rProbeTPOff32, 0, refThread, start)
	c.add(probeInsn{op: opLd + 3, a: 2, b: 1, n: 8})
	c.add(probeInsn{op: opAdd, a: 0, b: 2})
	c.ret()
}

func probeTLSWrite(b *probeBench, name string, c probeTLSCode, first string) (string, error) {
	data, err := probeTLSObject(c, first)
	if err != nil {
		return "", err
	}
	return b.write(name, string(data)), nil
}

// probeTLSFile is what a file has for the loader: how many relocations of each
// kind about modules, the number of PLT entries, and
// where the segment of an executable is from the thread pointer.
type probeTLSFile struct {
	named, own, offsets, slots, plt int // DTPMOD with and without a symbol, DTPOFF, TPOFF
	segment                         uint64
}

func readProbeTLS(path string) (out probeTLSFile, err error) {
	f, err := elf.Open(path)
	if err != nil {
		return out, err
	}
	defer f.Close()
	le := binary.LittleEndian
	if s := f.Section(".rela.dyn"); s != nil {
		data, _ := s.Data()
		for ; len(data) > 0; data = data[24:] {
			switch info := le.Uint64(data[8:]); uint32(info) {
			case rProbeDTPMod64:
				if info>>32 != 0 {
					out.named++
				} else {
					out.own++
				}
			case rProbeDTPOff64:
				out.offsets++
			case rProbeTPOff64:
				out.slots++
			}
		}
	}
	if s := f.Section(".rela.plt"); s != nil {
		out.plt = int(s.Size / 24)
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_TLS {
			out.segment = tgt.link.tpOffset(p.Vaddr, p.Memsz, p.Align)
		}
	}
	return out, nil
}

var probeTLSCases = []struct {
	name string
	run  func(b *probeBench, segments *[]uint64) error
}{
	{"library", func(b *probeBench, _ *[]uint64) error {
		one, err := probeTLSWrite(b, "one.o", probeTLSRun("one", 8, false, false), "first1")
		if err != nil {
			return err
		}
		two, err := probeTLSWrite(b, "two.o", probeTLSRun("two", 24, false, false), "first2")
		if err != nil {
			return err
		}
		so := b.path("lib.so")
		if err := b.gaston("--target=probe", "-musl", "-nostdlib", "-shared", "-o", so, one, two); err != nil {
			return err
		}
		// Four calls in two objects have one pair, whose second word is 0.
		if got, err := readProbeTLS(so); err != nil || got.own != 1 || got.named+got.offsets+got.slots != 0 || got.plt != 1 {
			return fmt.Errorf("the library has %+v, %v", got, err)
		}
		c := probeTLSCode{newProbeCode()}
		probeTLSStart(c, "one", "two")
		prog, err := probeTLSWrite(b, "prog.o", c, "first")
		if err != nil {
			return err
		}
		out := b.path("prog")
		if err := b.gaston("--target=probe", "-musl", "-nostdlib", "-Wl,--allow-shlib-undefined", "-o", out, prog, so); err != nil {
			return err
		}
		return runs(2*probeTLSSum, out, so)
	}},
	{"executable", func(b *probeBench, segments *[]uint64) error {
		one, err := probeTLSWrite(b, "one.o", probeTLSRun("one", 8, false, false), "first1")
		if err != nil {
			return err
		}
		c := probeTLSRun("two", 24, false, false)
		probeTLSStart(c, "one", "two")
		two, err := probeTLSWrite(b, "two.o", c, "first2")
		if err != nil {
			return err
		}
		// Nothing defines __tls_get_addr, and nothing needs it.
		for _, args := range [][]string{{"-static"}, {"-musl", "-static"}, {"-musl", "-Wl,-Bdynamic"}, {"-musl", "-pie"}, {"-musl", "-static-pie"}} {
			*segments = nil
			out := b.path("prog")
			if err := b.gaston(slices.Concat([]string{"--target=probe", "-nostdlib", "-o", out}, args, []string{one, two})...); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
			got, err := readProbeTLS(out)
			if err != nil || got.own+got.named+got.offsets+got.slots+got.plt != 0 {
				return fmt.Errorf("%q: the program has %+v, %v", args, got, err)
			}
			if want := slices.Repeat([]uint64{got.segment}, 4); !slices.Equal(*segments, want) {
				return fmt.Errorf("%q: the segment is at %#x, want %#x", args, *segments, want)
			}
			if err := runs(2*probeTLSSum, out); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
		}
		return nil
	}},
	{"executable that calls", func(b *probeBench, segments *[]uint64) error {
		// One offset, or one call, that has to stay keeps all of its object, and
		// those of the other object still go.
		for i, keep := range []bool{true, false} {
			one, err := probeTLSWrite(b, "one.o", probeTLSRun("one", 8, keep, !keep), "first1")
			if err != nil {
				return err
			}
			c := probeTLSRun("two", 24, false, false)
			probeTLSStart(c, "one", "two")
			two, err := probeTLSWrite(b, "two.o", c, "first2")
			if err != nil {
				return err
			}
			getter := probeTLSCode{newProbeCode()}
			probeTLSGetter(getter, "first1")
			three, err := probeTLSWrite(b, "three.o", getter, "first3")
			if err != nil {
				return err
			}
			out := b.path("prog")
			for _, args := range [][]string{{"-Wl,-Bdynamic"}, {"-pie"}, {"-static-pie"}} {
				*segments = nil
				in, own := []string{one, two, three}, 1
				if args[0] == "-static-pie" {
					own = 0
				}
				if err := b.gaston(slices.Concat([]string{"--target=probe", "-musl", "-nostdlib", "-o", out}, args, in)...); err != nil {
					return fmt.Errorf("%d, %q: %w", i, args, err)
				}
				if got, err := readProbeTLS(out); err != nil || got.own != own || got.named+got.offsets+got.slots+got.plt != 0 || len(*segments) != 2 {
					return fmt.Errorf("%d, %q: the program has %+v, %v, and %d calls went", i, args, got, err, len(*segments))
				}
				if err := runs(2*probeTLSSum, out); err != nil {
					return fmt.Errorf("%d, %q: %w", i, args, err)
				}
			}
			err = b.gaston("--target=probe", "-static", "-nostdlib", "-o", out, one, two, three)
			if err == nil || !strings.Contains(err.Error(), "unsupported relocation type R_PROBE_") {
				return fmt.Errorf("%d: the static link has no GOT: %v", i, err)
			}
		}
		return nil
	}},
	{"general-dynamic call that stays", func(b *probeBench, _ *[]uint64) error {
		// b[0] + first1 of another object, by calls that are not where they could go.
		c := probeTLSCode{newProbeCode()}
		c.label("sum")
		c.base(rProbeTLSGD, "b", true)
		c.ld4(0)
		c.add(probeInsn{op: opPush})
		c.base(rProbeTLSGD, "first1", true)
		c.ld4(0)
		c.add(probeInsn{op: opPop, a: 1})
		c.add(probeInsn{op: opAdd, a: 0, b: 1})
		c.ret()
		probeTLSStart(c, "sum")
		two, err := probeTLSWrite(b, "two.o", c, "first2")
		if err != nil {
			return err
		}
		getter := probeTLSCode{newProbeCode()}
		probeTLSGetter(getter, "first1")
		one, err := probeTLSWrite(b, "one.o", getter, "first1")
		if err != nil {
			return err
		}
		out := b.path("prog")
		for _, args := range [][]string{{"-Wl,-Bdynamic"}, {"-pie"}, {"-static-pie"}} {
			if err := b.gaston(slices.Concat([]string{"--target=probe", "-musl", "-nostdlib", "-o", out}, args, []string{one, two})...); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
			pairs := 2
			if args[0] == "-static-pie" {
				pairs = 0
			}
			if got, err := readProbeTLS(out); err != nil || got.own != pairs || got.offsets != pairs || got.named+got.slots != 0 {
				return fmt.Errorf("%q: the program has %+v, %v", args, got, err)
			}
			if err := runs(7+9, out); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
		}
		// In a library another file can have first1.
		so := b.path("lib.so")
		if err := b.gaston("--target=probe", "-musl", "-nostdlib", "-shared", "-o", so, two); err != nil {
			return err
		}
		if got, err := readProbeTLS(so); err != nil || got.own != 1 || got.named != 1 || got.offsets != 2 || got.slots != 0 {
			return fmt.Errorf("the library has %+v, %v", got, err)
		}
		return nil
	}},
	{"slot and pair", func(b *probeBench, _ *[]uint64) error {
		// The library has both for b.
		c := probeTLSCode{newProbeCode()}
		c.label("both")
		c.base(rProbeTLSGD, "b", false)
		c.ld4(0)
		c.add(probeInsn{op: opMov, a: 2})
		c.add(probeInsn{op: opRdtp})
		c.refer(probeInsn{op: opAddtp}, rProbeGOTTPOff, -4, refThread, "b")
		c.ld4(0)
		c.add(probeInsn{op: opAdd, a: 0, b: 2})
		c.ret()
		one, err := probeTLSWrite(b, "one.o", c, "first1")
		if err != nil {
			return err
		}
		so := b.path("lib.so")
		if err := b.gaston("--target=probe", "-musl", "-nostdlib", "-shared", "-o", so, one); err != nil {
			return err
		}
		if got, err := readProbeTLS(so); err != nil || got.own != 1 || got.offsets != 1 || got.slots != 1 || got.named != 0 {
			return fmt.Errorf("the library has %+v, %v", got, err)
		}
		// The program loads the distance of an object of the library, without a call.
		c = probeTLSCode{newProbeCode()}
		c.label("there")
		c.base(rProbeTLSGD, "first1", false)
		c.ld4(0)
		c.ret()
		probeTLSStart(c, "both", "there")
		prog, err := probeTLSWrite(b, "prog.o", c, "first")
		if err != nil {
			return err
		}
		out := b.path("prog")
		if err := b.gaston("--target=probe", "-musl", "-nostdlib", "-Wl,--allow-shlib-undefined", "-o", out, prog, so); err != nil {
			return err
		}
		if got, err := readProbeTLS(out); err != nil || got.slots != 1 || got.own+got.named+got.offsets != 0 || got.plt != 1 {
			return fmt.Errorf("the program has %+v, %v", got, err)
		}
		return runs(7+7+9, out, so)
	}},
	{"nothing defines it", func(b *probeBench, _ *[]uint64) error {
		// The offset is 0, whatever the addend: first1 is there.
		c := probeTLSCode{newProbeCode()}
		c.label("general")
		c.base(rProbeTLSGD, "weak1", true)
		c.ld4(0)
		c.ret()
		c.label("local")
		c.base(rProbeTLSLD, "a", true)
		c.offset(opAddi, 0, "weak2", 4)
		c.ld4(0)
		c.ret()
		probeTLSStart(c, "general", "local")
		two, err := probeTLSWrite(b, "two.o", c, "first2")
		if err != nil {
			return err
		}
		getter := probeTLSCode{newProbeCode()}
		probeTLSGetter(getter, "first1")
		one, err := probeTLSWrite(b, "one.o", getter, "first1")
		if err != nil {
			return err
		}
		out := b.path("prog")
		for _, args := range [][]string{{"-Wl,-Bdynamic"}, {"-pie"}, {"-static-pie"}} {
			if err := b.gaston(slices.Concat([]string{"--target=probe", "-musl", "-nostdlib", "-o", out}, args, []string{one, two})...); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
			if err := runs(9+9, out); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
		}
		return nil
	}},
	{"offset in another file", func(b *probeBench, _ *[]uint64) error {
		c := probeTLSCode{newProbeCode()}
		c.label("one")
		c.base(rProbeTLSLD, "a", false)
		c.offset(opAddi, 0, "first1", 0)
		c.ret()
		one, err := probeTLSWrite(b, "one.o", c, "first1")
		if err != nil {
			return err
		}
		err = b.gaston("--target=probe", "-musl", "-nostdlib", "-shared", "-o", b.path("lib.so"), one)
		if want := "relocation R_PROBE_DTPOFF32 against symbol 'first1' which may bind externally can not be used when making a shared object"; err == nil || !strings.Contains(err.Error(), want) {
			return fmt.Errorf("%v, want %q", err, want)
		}
		return b.gaston("--target=probe", "-musl", "-nostdlib", "-shared", "-Wl,-Bsymbolic", "-o", b.path("lib.so"), one)
	}},
}

func TestProbeTLS(t *testing.T) {
	for _, c := range probeTLSCases {
		t.Run(c.name, func(t *testing.T) {
			withProbe(func() {
				var segments []uint64
				with := *probeTarget
				with.link = probeTLSLink{segments: &segments}
				targets[len(targets)-1], tgt = &with, &with
				if err := c.run(&probeBench{t, t.TempDir()}, &segments); err != nil {
					t.Error(err)
				}
			})
		})
	}
}

// TestDynamicTLSRefused: arm64 has the same models with other instructions, and
// gaston takes none of them, in a static link and in a dynamic one.
func TestDynamicTLSRefused(t *testing.T) {
	b := &probeBench{t, t.TempDir()}
	for name, insn := range map[string]string{
		"R_AARCH64_TLSGD_ADR_PAGE21": "adrp x0, :tlsgd:v",
		"R_AARCH64_TLSLD_ADR_PAGE21": "adrp x0, :tlsldm:v",
		"530 against":                "add x0, x0, :dtprel_lo12_nc:v",
	} {
		src := b.write("x.s", ".text\n.globl main\nmain: "+insn+"\nret\n.section .tbss,\"awT\",%nobits\nv: .zero 4\n")
		for _, args := range [][]string{{"-static"}, {"-musl", "-static"}, {"-musl", "-shared"}, {"-musl", "-pie"}} {
			cmd := exec.Command(driverBin(t), append(args, "-nostdlib", "-o", b.path("out"), src)...)
			out, err := cmd.CombinedOutput()
			if want := "unsupported relocation type " + name; err == nil || !strings.Contains(string(out), want) {
				t.Errorf("%q %s: %v: %s", args, name, err, out)
			}
		}
	}
}
