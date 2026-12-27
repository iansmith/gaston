package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"slices"
)

// probe_link_test.go: an object writer and a static linker for the probe that
// are as simple as can be. They ask codeArch and linkArch what the neutral ones
// should ask, and so show that the probe is right where those are not ready; the
// tests of the linker take their objects from here.

// probeObject writes the object of a program without asm statements.
func probeObject(irp *IRProgram) ([]byte, error) {
	if len(irp.FileAsm)+len(irp.Asms)+len(irp.Aliases) > 0 {
		return nil, fmt.Errorf("probeObject: asm or an alias")
	}
	refs := newSymbolRefs(irp)
	l := &relLinker{}
	section := func(name string, typ elf.SectionType, flags elf.SectionFlag) *relSection {
		for _, s := range l.sections {
			if s.name == name {
				return s
			}
		}
		s := &relSection{name: name, typ: typ, flags: elf.SHF_ALLOC | flags, align: 1}
		l.sections = append(l.sections, s)
		return s
	}
	put := func(s *relSection, data []byte, size, align int) uint64 {
		off := alignUp(int(s.size), max(align, 1))
		s.size, s.align = uint64(off+size), max(s.align, uint64(align))
		if s.typ != elf.SHT_NOBITS {
			s.data = append(s.data, make([]byte, off+size-len(s.data))...)
			copy(s.data[off:], data)
		}
		return uint64(off)
	}
	byName := map[string]*relSym{}
	symbol := func(name string, static bool) *relSym {
		s := byName[name]
		if s == nil {
			s = &relSym{name: name, bind: elf.STB_GLOBAL}
			if byName[name] = s; static {
				s.bind = elf.STB_LOCAL
				l.locals = append(l.locals, s)
				return s
			} else if refs.isWeak(name) {
				s.bind = elf.STB_WEAK
			}
			if a := refs.attrs[name]; a != nil {
				s.other = a.Visibility
			}
			l.globals = append(l.globals, s)
		}
		return s
	}
	for _, lit := range irp.StrLits {
		size, _ := scalarSize(lit.Elem)
		s := symbol(lit.Label, true)
		s.section, s.typ = section(stdRodata, elf.SHT_PROGBITS, 0), elf.STT_OBJECT
		s.value = put(s.section, append([]byte(lit.Content), 0), len(lit.Content)+size, size)
	}
	type fill struct {
		in   *relSection
		off  uint64
		rels []InitReloc
	}
	var fills []fill
	for _, g := range irp.Globals {
		if g.IsExtern {
			continue
		}
		s := symbol(g.Name, g.IsStatic)
		zero := len(g.InitData) == 0
		s.size, s.typ = uint64(g.Size), elf.STT_OBJECT
		switch {
		case g.IsThread && zero:
			s.section = section(".tbss", elf.SHT_NOBITS, elf.SHF_WRITE|elf.SHF_TLS)
		case g.IsThread:
			s.section = section(".tdata", elf.SHT_PROGBITS, elf.SHF_WRITE|elf.SHF_TLS)
		case g.SectionName != "" && g.SectionName != stdRodata:
			s.section = section(g.SectionName, dataSectionType(g.SectionName), elf.SHF_WRITE)
		case g.ReadOnly:
			s.section = section(stdRodata, elf.SHT_PROGBITS, 0)
		case zero:
			s.section = section(".bss", elf.SHT_NOBITS, elf.SHF_WRITE)
		default:
			s.section = section(".data", elf.SHT_PROGBITS, elf.SHF_WRITE)
		}
		if g.IsThread {
			s.typ = elf.STT_TLS
		}
		s.value = put(s.section, g.InitData, g.Size, g.Align)
		fills = append(fills, fill{s.section, s.value, g.InitRelocs})
	}
	var names []string
	groups := map[string][]*IRFunc{}
	for _, fn := range irp.Funcs {
		name := cmp.Or(fn.SectionName, ".text")
		if groups[name] == nil {
			names = append(names, name)
		}
		groups[name] = append(groups[name], fn)
	}
	for _, name := range names {
		in := &codeInput{irp: irp, funcs: groups[name], local: map[string]bool{}, refs: refs}
		for _, fn := range in.funcs {
			in.local[fn.Name] = refs.bindsHere(fn.Name, true)
		}
		res, err := tgt.code.genCode(in)
		if err != nil {
			return nil, err
		}
		sec := section(name, elf.SHT_PROGBITS, elf.SHF_EXECINSTR)
		sec.data, sec.size, sec.align = res.text, uint64(len(res.text)), res.align
		for _, fn := range in.funcs {
			s := symbol(fn.Name, fn.IsStatic)
			s.section, s.typ, s.value = sec, elf.STT_FUNC, res.labels[funcLabel(fn.Name)]
			s.size = res.ends[funcLabel(fn.Name)] - s.value
		}
		for _, r := range res.refs {
			s := symbol(r.name, false)
			if r.kind == refThread {
				s.typ = elf.STT_TLS
			}
			sec.relas = append(sec.relas, relRela{offset: r.off, typ: r.rtype, sym: s, addend: r.addend})
		}
	}
	for _, f := range fills {
		for _, r := range f.rels {
			if r.Code != "" {
				return nil, fmt.Errorf("probeObject: the address of a label")
			}
			typ, _ := tgt.asm.dataReloc(8, false)
			f.in.relas = append(f.in.relas, relRela{offset: f.off + uint64(r.ByteOff), typ: typ, sym: symbol(r.Label, false), addend: r.Addend})
		}
	}
	l.sections = append(l.sections, &relSection{name: noteGNUStack, typ: elf.SHT_PROGBITS, align: 1})
	return l.write()
}

// probeForms says how much probeLinkObjects changes the code.
type probeForms int

const (
	probeAsGiven probeForms = iota // nothing: everything has its slots
	probeSlots                     // __tls_get_addr is not called, but the slots stay
	probeRelaxed                   // whatever canApply allows
)

// probeLinkObjects links objects into memory, ready to run at _start.
func probeLinkObjects(forms probeForms, objects ...[]byte) (*probeMachine, error) {
	type symbol struct {
		elf.Symbol
		addr    uint64 // for a thread-local one from the thread pointer
		offset  uint64 // and this in the segment
		defined bool
	}
	type object struct {
		*elf.File
		syms []*symbol
		data map[elf.SectionIndex][]byte
		addr map[elf.SectionIndex]uint64
	}
	m := newProbeMachine()
	next := uint64(0x10000)
	place := func(data []byte, align uint64, w, x bool) uint64 {
		at := alignUp64(next+7, max(align, 1))
		if x && align <= 1 {
			at |= 3 // code of the probe can begin anywhere, and does here
		}
		next = at + uint64(len(data))
		m.regions = append(m.regions, &probeRegion{addr: at, data: data, w: w, x: x})
		return at
	}
	var objs []*object
	var threadImage []byte
	threadAlign := uint64(1)
	type tlsPlace struct {
		o     *object
		index elf.SectionIndex
		at    uint64
	}
	var tlsPlaces []tlsPlace
	for _, data := range objects {
		f, err := elf.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if f.Machine != tgt.machine {
			return nil, fmt.Errorf("an object for %v", f.Machine)
		}
		objs = append(objs, &object{File: f, data: map[elf.SectionIndex][]byte{}, addr: map[elf.SectionIndex]uint64{}})
	}
	for _, zero := range []bool{false, true} { // .tbss is behind all of .tdata
		for _, o := range objs {
			for i, s := range o.Sections {
				if s.Flags&elf.SHF_ALLOC == 0 || (s.Type == elf.SHT_NOBITS) != zero {
					continue
				}
				data := make([]byte, s.Size)
				if !zero {
					var err error
					if data, err = s.Data(); err != nil {
						return nil, err
					}
				}
				if s.Flags&elf.SHF_TLS != 0 {
					threadAlign = max(threadAlign, s.Addralign)
					at := alignUp64(uint64(len(threadImage)), max(s.Addralign, 1))
					threadImage = append(append(threadImage, make([]byte, at-uint64(len(threadImage)))...), data...)
					tlsPlaces = append(tlsPlaces, tlsPlace{o, elf.SectionIndex(i), at})
					continue
				}
				o.data[elf.SectionIndex(i)] = data
				o.addr[elf.SectionIndex(i)] = place(data, s.Addralign, s.Flags&elf.SHF_WRITE != 0, s.Flags&elf.SHF_EXECINSTR != 0)
			}
		}
	}
	thread := tgt.link.tpOffset(0, uint64(len(threadImage)), threadAlign)
	m.regions = append(m.regions, &probeRegion{addr: m.tp + thread, data: threadImage, w: true})
	for _, p := range tlsPlaces {
		p.o.addr[p.index] = p.at
	}
	m.mods = []*probeModule{{name: "linked", tlsOff: -thread}}

	globals := map[string]*symbol{"__tls_get_addr": {addr: probeTLSGetAddr, defined: true}}
	for _, o := range objs {
		raw, err := o.Symbols()
		if err != nil {
			return nil, err
		}
		o.syms = []*symbol{{}}
		for _, r := range raw {
			s := &symbol{Symbol: r, defined: r.Section != elf.SHN_UNDEF}
			switch {
			case r.Section == elf.SHN_COMMON:
				s.addr = place(make([]byte, r.Size), r.Value, true, false)
			case r.Section == elf.SHN_ABS:
				s.addr = r.Value
			case s.defined && o.Sections[r.Section].Flags&elf.SHF_TLS != 0:
				s.offset = o.addr[r.Section] + r.Value
				s.addr = thread + s.offset
			case s.defined:
				s.addr = o.addr[r.Section] + r.Value
			}
			if elf.ST_BIND(r.Info) != elf.STB_LOCAL {
				old := globals[r.Name]
				switch {
				case old == nil:
					globals[r.Name] = s
				case !s.defined:
					if elf.ST_BIND(r.Info) == elf.STB_GLOBAL && !old.defined {
						old.Info = r.Info
					}
					s = old
				case old.defined:
					return nil, fmt.Errorf("two definitions of '%s'", r.Name)
				default:
					*old = *s
					s = old
				}
			}
			o.syms = append(o.syms, s)
		}
	}
	for _, r := range tgt.link.routines(routinesHelpers, routineNeeds{}) {
		if s := globals[r.name]; s != nil && !s.defined {
			res, err := r.code()
			if err != nil || len(res.refs) > 0 {
				return nil, fmt.Errorf("the routine %s: %v, %v", r.name, res.refs, err)
			}
			s.addr, s.defined = place(res.text, res.align, false, true)+res.labels[r.name], true
		}
	}

	type slotKey struct {
		sym  *symbol
		kind relocClass
	}
	slots := map[slotKey]uint64{}
	slot := func(s *symbol, kind relocClass, words ...uint64) uint64 {
		at, ok := slots[slotKey{s, kind}]
		if !ok {
			var data []byte
			for _, w := range words {
				data = binary.LittleEndian.AppendUint64(data, w)
			}
			at = place(data, 8, false, false)
			slots[slotKey{s, kind}] = at
		}
		return at
	}
	for _, o := range objs {
		for _, rela := range o.Sections {
			target := elf.SectionIndex(rela.Info)
			if rela.Type != elf.SHT_RELA || o.data[target] == nil {
				continue
			}
			raw, err := rela.Data()
			if err != nil {
				return nil, err
			}
			text := o.data[target]
			skip := 0
			for ; len(raw) > 0; raw = raw[24:] {
				if skip > 0 {
					skip--
					continue
				}
				off, info := binary.LittleEndian.Uint64(raw), binary.LittleEndian.Uint64(raw[8:])
				use := relocUse{rtype: uint32(info), addend: int64(binary.LittleEndian.Uint64(raw[16:]))}
				s := o.syms[info>>32]
				kind := tgt.link.classify(use.rtype)
				allowed := func(form linkForm) bool {
					use.form = form
					ok, covers := tgt.link.canApply(slices.Clone(text), off, use)
					if ok {
						skip = covers
					}
					return ok
				}
				weak := elf.ST_BIND(s.Info) == elf.STB_WEAK
				var value uint64
				switch {
				case !s.defined && !weak:
					return nil, fmt.Errorf("undefined symbol '%s'", s.Name)
				case !s.defined && kind.class != relocGOT && kind.class != relocAbs && allowed(formNothing):
				case kind.class == relocGOT && s.defined && forms == probeRelaxed && allowed(formDirect):
					value = s.addr
				case kind.class == relocGOT && allowed(formGiven):
					value = slot(s, relocGOT, s.addr)
				case kind.class == relocTPSlot && forms == probeRelaxed && allowed(formTPLocal),
					kind.class == relocTLSGD && forms == probeRelaxed && allowed(formTPLocal):
					value = s.addr
				case kind.class == relocTPSlot && allowed(formGiven),
					kind.class == relocTLSGD && forms == probeSlots && allowed(formTPSlot):
					value = slot(s, relocTPSlot, s.addr)
				case kind.class == relocTLSGD && allowed(formGiven):
					value = slot(s, relocTLSGD, 1, s.offset)
				case allowed(formGiven):
					value = s.addr
				default:
					return nil, fmt.Errorf("no way to apply %s", tgt.link.relocName(use.rtype))
				}
				if err := tgt.link.apply(text, off, use, o.addr[target]+off, value); err != nil {
					return nil, fmt.Errorf("%s against '%s': %v", tgt.link.relocName(use.rtype), s.Name, err)
				}
			}
		}
	}
	start := globals["_start"]
	if start == nil || !start.defined {
		return nil, fmt.Errorf("no _start")
	}
	m.pc = start.addr
	return m, nil
}
