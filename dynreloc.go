package main

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// dynreloc.go: the relocations of a dynamic link (dynlink.go): what they need,
// which the scan notes, and what they get.
//
// Which symbol another file may replace, what gets a slot of the GOT, an entry
// of the PLT or a copy, and what can be part of a library is decided here, by
// the class of a relocation. What its type does with an instruction is the
// target's. The scan also decides the form of each relocation of code and
// remembers it (objFile.forms), since what apply has changed can give another
// answer.

// formCovered marks a relocation that the one before it does as well.
const formCovered linkForm = -1

// notPIC is the error for code that cannot be part of what is linked.
func (l *dynLinker) notPIC(rtype uint32, s *dynSym) error {
	what, flag := "a shared object", "-fPIC"
	if l.d.kind != kindShared {
		what, flag = "a PIE object", "-fPIE"
	}
	external := ""
	if l.preempted(s) {
		external = " which may bind externally"
	}
	return fmt.Errorf("relocation %s against symbol '%s'%s can not be used when making %s; recompile with %s", tgt.link.relocName(rtype), s.name, external, what, flag)
}

// codeForm decides how a relocation of code is applied. can asks the target
// whether it can be in a form, and local says that the section finds the segment
// of the output without __tls_get_addr. A symbol of a library that has to have an
// address here gets one.
func (l *dynLinker) codeForm(rela lnkRela, info relocInfo, s *dynSym, local bool, can func(linkForm) bool) (linkForm, error) {
	class := info.class
	switch {
	case class == relocCall || class == relocBranch:
		if s != nil && !l.preempted(s) && !s.here() && can(formNothing) {
			return formNothing, nil // weak, and nothing will define it
		}
		return formGiven, nil
	case class.direct():
		if s == nil {
			return formGiven, nil
		}
		moves := l.relative(s)
		switch {
		case l.preempted(s) && l.d.kind == kindShared:
			return 0, l.notPIC(rela.rtype, s)
		case class == relocAbs && l.d.pic() && (l.preempted(s) || moves):
			// An address among the code, which the loader does not write to.
			return 0, l.notPIC(rela.rtype, s)
		case l.preempted(s) && s.lib != nil:
			if err := l.needAddress(s); err != nil {
				return 0, err
			}
			moves = l.relative(s)
		}
		if class == relocAbsPart && (moves || l.d.kind == kindShared && !s.abs) {
			return 0, l.notPIC(rela.rtype, s)
		}
		if class == relocPC && !s.here() && l.d.pic() && can(formNothing) {
			// The address of an undefined weak symbol is 0, however far that is.
			return formNothing, nil
		}
		return formGiven, nil
	case class == relocTLSLD: // it is the same for every symbol
		if local && can(formTPLocal) {
			return formTPLocal, nil
		}
		return formGiven, nil
	}

	if s == nil {
		return 0, fmt.Errorf("%s without a symbol", tgt.link.relocName(rela.rtype))
	}
	// Without slotAddend the addend is part of what the slot would be for.
	addend := func() error {
		if rela.addend != 0 && !info.slotAddend {
			return fmt.Errorf("%s against '%s' with an addend", tgt.link.relocName(rela.rtype), s.name)
		}
		return nil
	}
	here := s.here() && !l.preempted(s)
	initial := l.d.executable() // its libraries are there from the start
	switch class {
	case relocGOT, relocGOTBase:
		// An address that is known is computed instead of loaded.
		// An assembler gives a local label as its section and an addend.
		if class == relocGOT && here && !s.abs && can(formDirect) {
			return formDirect, nil
		}
		return formGiven, addend()
	case relocTPLocal, relocTPSlot, relocTLSDesc, relocTLSGD:
		// The offset of an object of the executable is a constant, whatever the
		// model of the code.
		if initial && !l.preempted(s) && can(formTPLocal) {
			return formTPLocal, nil
		}
		if class == relocTPLocal {
			return 0, l.notPIC(rela.rtype, s)
		}
		// An executable does not need a descriptor either, nor a call: the offset
		// is a constant that the loader puts into the GOT.
		if class != relocTPSlot && initial && can(formTPSlot) {
			return formTPSlot, addend()
		}
		if class == relocTLSDesc && l.d.kind == kindStaticPIE {
			return 0, fmt.Errorf("relocation %s against '%s' needs a descriptor, which nothing fills in a static PIE; recompile with -ftls-model=local-exec", tgt.link.relocName(rela.rtype), s.name)
		}
		return formGiven, addend()
	case relocDTPOff:
		if l.preempted(s) { // it can be in the segment of another file
			return 0, l.notPIC(rela.rtype, s)
		}
		if local && can(formTPLocal) {
			return formTPLocal, nil
		}
		return formGiven, nil
	}
	return 0, fmt.Errorf("the linker does not implement %s", tgt.link.relocName(rela.rtype))
}

// codeTarget returns what a relocation of code gets (linkArch.apply). In the
// scan it makes the slot or the entry that this needs.
func (l *dynLinker) codeTarget(class relocClass, form linkForm, s *dynSym) uint64 {
	switch form {
	case formNothing:
		return 0
	case formDirect:
		return l.addr(s)
	case formTPLocal:
		if class == relocTLSLD {
			return l.tpRel(l.tlsStart)
		}
		return l.threadOffset(s)
	case formTPSlot:
		return l.threadEntry(s, false)
	}
	switch class {
	case relocGOT, relocGOTBase:
		return l.gotEntry(s)
	case relocTPSlot:
		return l.threadEntry(s, false)
	case relocTLSDesc:
		return l.threadEntry(s, true)
	case relocTLSGD:
		return l.threadPair(s)
	case relocTLSLD:
		return l.threadPair(nil)
	case relocDTPOff:
		return l.moduleOffset(s)
	case relocCall, relocBranch:
		if s != nil && l.preempted(s) {
			return l.pltEntry(s)
		}
	}
	return l.addr(s)
}

// codeFits reports whether an object's code has the place of a relocation.
func codeFits(obj *objFile, rela lnkRela, info relocInfo) bool {
	n := uint64(len(obj.textData))
	return rela.offset%max(info.align, tgt.codeAlign) == 0 && rela.offset <= n && n-rela.offset >= info.size
}

// segmentLocal reports whether the code of an object can compute where the
// thread-local storage of the output is. An offset from there does not say which
// call it goes with, so all of them change or none.
func (l *dynLinker) segmentLocal(obj *objFile) bool {
	if l.direct || !l.d.executable() {
		return false
	}
	for _, rela := range obj.relas {
		info := tgt.link.classify(rela.rtype)
		if info.class != relocTLSLD && info.class != relocDTPOff || !codeFits(obj, rela, info) {
			continue
		}
		if ok, _ := tgt.link.canApply(obj.textData, rela.offset, relocUse{rela.rtype, formTPLocal, rela.addend}); !ok {
			return false
		}
	}
	return true
}

// scanCode notes what the relocations of an object's code need, and decides
// their forms. If direct is set only those count that put an address into the
// code, or its distance.
func (l *dynLinker) scanCode(obj *objFile) error {
	if !l.direct {
		obj.forms = make([]linkForm, len(obj.relas))
	}
	local := l.segmentLocal(obj)
	for i, rela := range obj.relas {
		info := tgt.link.classify(rela.rtype)
		if !info.code {
			return obj.unknownReloc(rela, ".text")
		}
		if l.direct && !info.class.direct() || !l.direct && obj.forms[i] == formCovered {
			continue
		}
		if !codeFits(obj, rela, info) {
			return fmt.Errorf("linker: %s: relocation at offset %d of .text, which has %d bytes", obj.path, rela.offset, len(obj.textData))
		}
		s, err := l.target(obj, rela, ".text")
		if err != nil {
			return err
		}
		covers := 0
		form, err := l.codeForm(rela, info, s, local, func(form linkForm) (ok bool) {
			ok, covers = tgt.link.canApply(obj.textData, rela.offset, relocUse{rela.rtype, form, rela.addend})
			return ok
		})
		if err != nil {
			return fmt.Errorf("linker: %s: offset %d of .text: %w", obj.path, rela.offset, err)
		}
		if l.direct {
			continue
		}
		obj.forms[i] = form
		for next := i + 1; form != formGiven && covers > 0 && next < len(obj.forms); next, covers = next+1, covers-1 {
			obj.forms[next] = formCovered
		}
		l.codeTarget(info.class, form, s)
	}
	return nil
}

// applyCode applies the relocations of an object's code.
func (l *dynLinker) applyCode(obj *objFile) error {
	for i, rela := range obj.relas {
		use := relocUse{rela.rtype, obj.forms[i], rela.addend}
		if use.form == formCovered {
			continue
		}
		s, err := l.target(obj, rela, ".text")
		if err != nil {
			return err
		}
		class := tgt.link.classify(rela.rtype).class
		at := obj.textOff + rela.offset
		place := l.text.base + at
		if class == relocGOTBase {
			place = l.gotBase().addr
		}
		if (use.form == formTPLocal && class != relocTLSLD || class == relocDTPOff) && !s.here() {
			use.addend = 0
		}
		if err := tgt.link.apply(l.text.bytes, at, use, place, l.codeTarget(class, use.form, s)); err != nil {
			return fmt.Errorf("linker: %s: offset %d of .text: %w", obj.path, rela.offset, err)
		}
	}
	return nil
}

// walk goes through all relocations of the objects.
func (l *dynLinker) walk() error {
	for _, obj := range l.objs {
		code := l.applyCode
		if l.scanning {
			code = l.scanCode
		}
		if err := code(obj); err != nil {
			return err
		}
		for _, ch := range obj.chunks {
			for _, rela := range ch.relas {
				if err := l.dataReloc(obj, ch, rela); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (obj *objFile) unknownReloc(rela lnkRela, section string) error {
	name := "?"
	if rela.symIdx < uint32(len(obj.syms)) {
		name = obj.syms[rela.symIdx].describe()
	}
	return fmt.Errorf("linker: %s: unsupported relocation type %s against %s in .rela%s", obj.path, tgt.link.relocName(rela.rtype), name, section)
}

// addressSize is the size of an address, which is what the loader writes.
const addressSize = 8

// address returns the contents of a word of data that holds an address, and in
// the scan notes the relocation it needs.
func (l *dynLinker) address(ch *dataChunk, s *dynSym, addend uint64, at func() uint64) (uint64, error) {
	switch {
	case s != nil && s.thread && (s.here() || s.lib != nil):
		return 0, fmt.Errorf("the address of '%s', which is thread-local", s.name)
	case s != nil && l.preempted(s):
		if l.scanning {
			ch.relro = true
			l.relocate(tgt.link.dyn().abs, s, at, func() uint64 { return addend })
		}
		return 0, nil
	case l.relative(s):
		if l.scanning {
			ch.relro = true
			l.relocate(tgt.link.dyn().relative, nil, at, func() uint64 { return l.addr(s) + addend })
		}
	}
	return l.addr(s) + addend, nil
}

// dataReloc is both the scan and the application of a relocation of data.
func (l *dynLinker) dataReloc(obj *objFile, ch *dataChunk, rela lnkRela) error {
	info := tgt.link.classify(rela.rtype)
	if !info.plain || info.thread && info.class != relocDTPOff && info.class != relocTPLocal {
		return obj.unknownReloc(rela, ch.section)
	}
	isAddress := info.class == relocAbs && info.size == addressSize
	if l.direct && (isAddress || info.thread) {
		return nil
	}
	if n := uint64(len(ch.data)); rela.offset > n || n-rela.offset < info.size {
		return fmt.Errorf("linker: %s: relocation at offset %d of %s, which has %d bytes", obj.path, rela.offset, ch.section, n)
	}
	s, err := l.target(obj, rela, ch.section)
	if err != nil {
		return err
	}
	place := func() uint64 { return ch.out.addr + ch.off + rela.offset }
	if isAddress {
		value, err := l.address(ch, s, uint64(rela.addend), place)
		if err != nil {
			return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, err)
		}
		if !l.scanning {
			binary.LittleEndian.PutUint64(ch.out.data[ch.off+rela.offset:], value)
		}
		return nil
	}
	if info.thread && s == nil {
		return obj.unknownReloc(rela, ch.section)
	}
	if info.class == relocTPLocal && (l.preempted(s) || l.d.kind == kindShared) {
		// Only the loader knows it, and it writes a whole word.
		if info.size != addressSize {
			return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, l.notPIC(rela.rtype, s))
		}
		if l.scanning {
			ch.relro = true
			l.staticTLS = l.staticTLS || l.d.kind == kindShared
			if l.preempted(s) {
				l.relocate(tgt.link.dyn().tpOffset, s, place, func() uint64 { return uint64(rela.addend) })
			} else {
				l.relocate(tgt.link.dyn().tpOffset, nil, place, func() uint64 { return l.moduleOffset(s) + uint64(rela.addend) })
			}
		}
		return nil
	}
	abs := info.class == relocAbs || info.class == relocAbsPart
	if s != nil && (l.preempted(s) && (l.d.kind == kindShared || info.class == relocDTPOff || abs && l.d.pic()) || abs && l.relative(s)) {
		return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, l.notPIC(rela.rtype, s))
	}
	if s != nil && l.preempted(s) && s.lib != nil {
		if err := l.needAddress(s); err != nil {
			return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, err)
		}
	}
	if l.scanning {
		return nil
	}
	value := l.addr(s)
	switch info.class {
	case relocDTPOff:
		value = l.moduleOffset(s)
	case relocTPLocal:
		value = l.threadOffset(s)
	}
	if info.thread && !s.here() {
		rela.addend = 0
	}
	err = tgt.link.apply(ch.out.data, ch.off+rela.offset, relocUse{rtype: rela.rtype, addend: rela.addend}, place(), value)
	if d := relocRange(0); errors.As(err, &d) {
		return fmt.Errorf("linker: %s: %s in %s is out of range (%d bytes)", obj.path, obj.syms[rela.symIdx].describe(), ch.section, d)
	} else if err != nil {
		return fmt.Errorf("linker: %s: %s: %w", obj.path, ch.section, err)
	}
	return nil
}
