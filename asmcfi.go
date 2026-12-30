package main

import (
	"debug/elf"
	"encoding/binary"
	"slices"
	"strings"
)

// asmcfi.go — .cfi_*: what a debugger and an unwinder need to find the caller's
// registers at each instruction, as call frame information of DWARF in .eh_frame,
// or .debug_frame if .cfi_sections says so. The tables are made after everything
// else has its place.

type asmCFI struct {
	open     *asmFrame
	frames   []*asmFrame
	sections string // the operands of .cfi_sections, "" for .eh_frame
}

// asmFrame is what stands between .cfi_startproc and .cfi_endproc.
type asmFrame struct {
	pos         asmPos
	start, end  *asmSym
	simple      bool
	signal      bool
	bKey        bool
	column      int64 // of the return address
	personality *asmExpr
	personEnc   byte
	lsda        *asmExpr
	lsdaEnc     byte
	ops         []asmCFIOp
	// The offset of the CFA, for .cfi_adjust_cfa_offset, and what is remembered.
	offset  int64
	offsets []int64
}

type asmCFIOp struct {
	at   asmLoc
	code []byte
}

const (
	cfaAdvance1       = 0x02
	cfaOffsetExtended = 0x05
	cfaRestoreExt     = 0x06
	cfaUndefined      = 0x07
	cfaSameValue      = 0x08
	cfaRegister       = 0x09
	cfaRemember       = 0x0a
	cfaRestoreState   = 0x0b
	cfaDefCFA         = 0x0c
	cfaDefRegister    = 0x0d
	cfaDefOffset      = 0x0e
	cfaOffsetSF       = 0x11
	cfaDefCFASF       = 0x12
	cfaDefOffsetSF    = 0x13
	cfaValOffset      = 0x14
	cfaValOffsetSF    = 0x15
	cfaNegateRA       = 0x2d

	cfiDataAlign = -8
)

// cfiOp makes a directive that records an instruction.
func cfiOp(f func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError)) asmDirective {
	return func(a *assembler, s *asmScanner) *asmError {
		if a.cfi.open == nil && a.statements > 0 {
			return nil // gaston has no unwind table for the function around it
		}
		if a.cfi.open == nil {
			return asmErrorf(0, "CFI instruction used without previous .cfi_startproc")
		}
		code, err := f(a, a.cfi.open, s)
		if err != nil {
			return err
		}
		if code != nil {
			a.cfi.open.ops = append(a.cfi.open.ops, asmCFIOp{a.loc(), code})
		}
		return s.end()
	}
}

// cfiRegister reads a register by its number or name.
func (s *asmScanner) cfiRegister() (int64, *asmError) {
	s.skip()
	at := s.pos
	if r, ok := s.register(s.rawWord()); ok {
		if r.kind == opndReg {
			return int64(r.reg), nil
		}
		return int64(64 + r.reg), nil
	}
	s.pos = at
	n, err := s.constant()
	if err == nil && n < 0 {
		err = asmErrorf(at, "bad register expression")
	}
	return n, err
}

func (s *asmScanner) comma() *asmError {
	if !s.accept(',') {
		return s.unexpected()
	}
	return nil
}

// uleb and sleb are the operands of CFA instructions.
func uleb(op byte, vs ...int64) []byte {
	out := []byte{op}
	for _, v := range vs {
		out = append(out, asmLEB(v, false, 0)...)
	}
	return out
}

// cfiOffset is the instruction that says that reg is saved at the CFA + off.
func cfiOffset(reg, off int64) []byte {
	n := off / cfiDataAlign
	switch {
	case n < 0:
		return append(uleb(cfaOffsetSF, reg), asmLEB(n, true, 0)...)
	case reg < 64:
		return uleb(0x80|byte(reg), n)
	}
	return uleb(cfaOffsetExtended, reg, n)
}

// cfiAdvance is the instruction that says that what follows holds n units of
// code further on.
func cfiAdvance(n int64) []byte {
	switch {
	case n == 0:
		return nil
	case n < 0x40:
		return []byte{0x40 | byte(n)}
	case n < 0x100:
		return []byte{cfaAdvance1, byte(n)}
	case n < 0x10000:
		return binary.LittleEndian.AppendUint16([]byte{cfaAdvance1 + 1}, uint16(n))
	}
	return binary.LittleEndian.AppendUint32([]byte{cfaAdvance1 + 2}, uint32(n))
}

func cfiDefOffset(off int64) []byte {
	if off < 0 {
		return append([]byte{cfaDefOffsetSF}, asmLEB(off/cfiDataAlign, true, 0)...)
	}
	return uleb(cfaDefOffset, off)
}

func cfiRegisters(op func(reg int64) []byte) asmDirective {
	return cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		var out []byte
		for {
			reg, err := s.cfiRegister()
			if err != nil {
				return nil, err
			}
			out = append(out, op(reg)...)
			if !s.accept(',') {
				return out, nil
			}
		}
	})
}

// cfiRegOffset is a directive with a register and an offset.
func cfiRegOffset(op func(fr *asmFrame, reg, off int64) []byte) asmDirective {
	return cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		reg, err := s.cfiRegister()
		if err != nil {
			return nil, err
		}
		if err := s.comma(); err != nil {
			return nil, err
		}
		at := s.pos
		off, err := s.constant()
		if err != nil {
			return nil, err
		}
		if code := op(fr, reg, off); code != nil {
			return code, nil
		}
		return nil, asmErrorf(at, "offset %d is not a multiple of 8", off)
	})
}

func cfiSimple(f func(fr *asmFrame) []byte) asmDirective {
	return cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) { return f(fr), nil })
}

// cfiPointer reads the encoding and the address of .cfi_personality and .cfi_lsda.
func (s *asmScanner) cfiPointer() (byte, *asmExpr, *asmError) {
	enc, err := s.constant()
	if err != nil || enc == 0xff {
		return 0, nil, err
	}
	if err := s.comma(); err != nil {
		return 0, nil, err
	}
	if cfiPointerSize(byte(enc)) == 0 || enc&0x70 != 0 && enc&0x70 != 0x10 {
		return 0, nil, asmErrorf(0, "pointer encoding %#x is not supported", enc)
	}
	e, err := s.expression()
	return byte(enc), e, err
}

func cfiPointerSize(enc byte) int {
	switch enc & 0x7 {
	case 0, 4:
		return 8
	case 2:
		return 2
	case 3:
		return 4
	}
	return 0
}

var asmCFIDirectives = map[string]asmDirective{
	".cfi_startproc": func(a *assembler, s *asmScanner) *asmError {
		if a.cfi.open != nil {
			return asmErrorf(0, "previous CFI entry not closed (missing .cfi_endproc)")
		}
		fr := &asmFrame{pos: a.at, start: a.here(), column: 30}
		if s.peek() != 0 {
			at := s.pos
			if s.word() != "simple" {
				return asmErrorf(at, "'simple' is expected")
			}
			fr.simple = true
		}
		a.cfi.open = fr
		return s.end()
	},
	".cfi_endproc": func(a *assembler, s *asmScanner) *asmError {
		fr := a.cfi.open
		if fr == nil {
			return asmErrorf(0, ".cfi_endproc without corresponding .cfi_startproc")
		}
		if fr.end = a.here(); fr.end.loc.frag.sec != fr.start.loc.frag.sec {
			return asmErrorf(0, ".cfi_endproc in another section than .cfi_startproc")
		}
		a.cfi.frames, a.cfi.open = append(a.cfi.frames, fr), nil
		return s.end()
	},
	".cfi_sections": func(a *assembler, s *asmScanner) *asmError {
		a.cfi.sections = ""
		for s.peek() != 0 {
			at := s.pos
			word := s.word()
			if word != ".eh_frame" && word != ".debug_frame" {
				return asmErrorf(at, "'.eh_frame' or '.debug_frame' is expected")
			}
			a.cfi.sections += word
			s.accept(',')
		}
		if a.cfi.sections == "" {
			a.cfi.sections = "none"
		}
		return nil
	},
	".cfi_def_cfa": cfiRegOffset(func(fr *asmFrame, reg, off int64) []byte {
		fr.offset = off
		if off < 0 {
			return append(uleb(cfaDefCFASF, reg), asmLEB(off/cfiDataAlign, true, 0)...)
		}
		return uleb(cfaDefCFA, reg, off)
	}),
	".cfi_def_cfa_register": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		reg, err := s.cfiRegister()
		return uleb(cfaDefRegister, reg), err
	}),
	".cfi_def_cfa_offset": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		off, err := s.constant()
		fr.offset = off
		return cfiDefOffset(off), err
	}),
	".cfi_adjust_cfa_offset": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		n, err := s.constant()
		fr.offset += n
		return cfiDefOffset(fr.offset), err
	}),
	".cfi_offset": cfiRegOffset(func(fr *asmFrame, reg, off int64) []byte {
		if off%cfiDataAlign != 0 {
			return nil
		}
		return cfiOffset(reg, off)
	}),
	".cfi_rel_offset": cfiRegOffset(func(fr *asmFrame, reg, off int64) []byte {
		if off -= fr.offset; off%cfiDataAlign != 0 {
			return nil
		}
		return cfiOffset(reg, off)
	}),
	".cfi_val_offset": cfiRegOffset(func(fr *asmFrame, reg, off int64) []byte {
		n := off / cfiDataAlign
		switch {
		case off%cfiDataAlign != 0:
			return nil
		case n < 0:
			return append(uleb(cfaValOffsetSF, reg), asmLEB(n, true, 0)...)
		}
		return uleb(cfaValOffset, reg, n)
	}),
	".cfi_register": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		reg, err := s.cfiRegister()
		if err != nil {
			return nil, err
		}
		if err := s.comma(); err != nil {
			return nil, err
		}
		to, err := s.cfiRegister()
		return uleb(cfaRegister, reg, to), err
	}),
	".cfi_restore": cfiRegisters(func(reg int64) []byte {
		if reg < 64 {
			return []byte{0xc0 | byte(reg)}
		}
		return uleb(cfaRestoreExt, reg)
	}),
	".cfi_undefined":  cfiRegisters(func(reg int64) []byte { return uleb(cfaUndefined, reg) }),
	".cfi_same_value": cfiRegisters(func(reg int64) []byte { return uleb(cfaSameValue, reg) }),
	".cfi_remember_state": cfiSimple(func(fr *asmFrame) []byte {
		fr.offsets = append(fr.offsets, fr.offset)
		return []byte{cfaRemember}
	}),
	".cfi_restore_state": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		n := len(fr.offsets)
		if n == 0 {
			return nil, asmErrorf(0, ".cfi_restore_state without .cfi_remember_state")
		}
		fr.offset, fr.offsets = fr.offsets[n-1], fr.offsets[:n-1]
		return []byte{cfaRestoreState}, nil
	}),
	".cfi_window_save":     cfiSimple(func(fr *asmFrame) []byte { return []byte{cfaNegateRA} }),
	".cfi_negate_ra_state": cfiSimple(func(fr *asmFrame) []byte { return []byte{cfaNegateRA} }),
	".cfi_signal_frame":    cfiSimple(func(fr *asmFrame) []byte { fr.signal = true; return nil }),
	".cfi_b_key_frame":     cfiSimple(func(fr *asmFrame) []byte { fr.bKey = true; return nil }),
	".cfi_return_column": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) (_ []byte, err *asmError) {
		fr.column, err = s.cfiRegister()
		return nil, err
	}),
	".cfi_personality": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) (_ []byte, err *asmError) {
		fr.personEnc, fr.personality, err = s.cfiPointer()
		return nil, err
	}),
	".cfi_lsda": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) (_ []byte, err *asmError) {
		fr.lsdaEnc, fr.lsda, err = s.cfiPointer()
		return nil, err
	}),
	".cfi_escape": cfiOp(func(a *assembler, fr *asmFrame, s *asmScanner) ([]byte, *asmError) {
		var out []byte
		for {
			n, err := s.constant()
			if err != nil {
				return nil, err
			}
			out = append(out, byte(n))
			if !s.accept(',') {
				return out, nil
			}
		}
	}),
}

// finishCFI makes the tables.
func (a *assembler) finishCFI() {
	if a.cfi.open != nil {
		a.report(a.cfi.open.pos, false, "open CFI at the end of file; missing .cfi_endproc directive")
		return
	}
	if len(a.cfi.frames) == 0 || a.mac != nil {
		// For macOS the directives are read and checked, and that is all:
		// what an object file of macOS has for the unwinder is not written
		// yet (GAST-160).
		return
	}
	if a.cfi.sections == "" || strings.Contains(a.cfi.sections, ".eh_frame") {
		a.frameTable(".eh_frame", true)
	}
	if strings.Contains(a.cfi.sections, ".debug_frame") {
		a.frameTable(".debug_frame", false)
	}
}

func (a *assembler) frameTable(name string, eh bool) {
	i := slices.IndexFunc(a.sections, func(s *asmSection) bool { return s.name == name })
	if i < 0 {
		i = len(a.sections)
		sec := a.newSection(name)
		sec.typ, sec.flags = asmSectionKind(name)
	}
	a.sec = a.sections[i]
	a.sec.align = 8
	section := a.here()
	section.loc.off = 0
	type cie struct {
		key *asmFrame
		at  int64
	}
	var cies []cie
	size := func() int64 { return int64(a.sec.frag().size) }
	put4 := func(n int64) { a.emit(binary.LittleEndian.AppendUint32(nil, uint32(n))) }
	leb := func(n int64) { a.emit(asmLEB(n, false, 0)) }
	expr := func(e *asmExpr, size int) {
		a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: a.at, expr: e, size: size})
		a.emit(make([]byte, size))
	}
	pointer := func(enc byte, e *asmExpr) {
		if enc&0x70 == 0x10 {
			e = &asmExpr{op: "-", x: e, y: &asmExpr{op: "s", sym: a.here()}}
		}
		expr(e, cfiPointerSize(enc))
	}
	// record puts a record with its length before it, aligned at the end.
	record := func(align int64, body func(start int64)) {
		at := size()
		put4(0)
		body(size())
		for size()%align != 0 {
			a.emit([]byte{0}) // DW_CFA_nop
		}
		f := a.sec.frag()
		binary.LittleEndian.PutUint32(f.data[at:], uint32(size()-at-4))
	}
	for i, fr := range a.cfi.frames {
		a.at = fr.pos
		same := slices.IndexFunc(cies, func(c cie) bool {
			k := c.key
			return k.simple == fr.simple && k.signal == fr.signal && k.bKey == fr.bKey && k.column == fr.column &&
				k.personEnc == fr.personEnc && k.lsdaEnc == fr.lsdaEnc && k.personality.same(fr.personality) && (k.lsda == nil) == (fr.lsda == nil)
		})
		if same < 0 {
			same = len(cies)
			cies = append(cies, cie{fr, size()})
			record(4, func(int64) {
				augmentation := ""
				if eh {
					augmentation = "z"
					if fr.personality != nil {
						augmentation += "P"
					}
					if fr.lsda != nil {
						augmentation += "L"
					}
					augmentation += "R"
					if fr.signal {
						augmentation += "S"
					}
					if fr.bKey {
						augmentation += "B"
					}
					put4(0)
				} else {
					put4(-1)
				}
				a.emit([]byte{1})
				a.emit(append([]byte(augmentation), 0))
				leb(4)
				a.emit(asmLEB(cfiDataAlign, true, 0))
				a.emit([]byte{byte(fr.column)})
				if eh {
					n := 1
					if fr.personality != nil {
						n += 1 + cfiPointerSize(fr.personEnc)
					}
					if fr.lsda != nil {
						n++
					}
					leb(int64(n))
					if fr.personality != nil {
						a.emit([]byte{fr.personEnc})
						pointer(fr.personEnc, fr.personality)
					}
					if fr.lsda != nil {
						a.emit([]byte{fr.lsdaEnc})
					}
					a.emit([]byte{0x1b})
				}
				if !fr.simple {
					a.emit(uleb(cfaDefCFA, 31, 0))
				}
			})
		}
		align := int64(4)
		if !eh || i == len(a.cfi.frames)-1 {
			align = 8
		}
		record(align, func(start int64) {
			length := int64(fr.end.loc.address() - fr.start.loc.address())
			begin := &asmExpr{op: "s", sym: fr.start}
			if eh {
				put4(start - cies[same].at)
				pointer(0x1b, begin)
				put4(length)
				if fr.lsda != nil {
					leb(int64(cfiPointerSize(fr.lsdaEnc)))
					pointer(fr.lsdaEnc, fr.lsda)
				} else {
					leb(0)
				}
			} else {
				expr(&asmExpr{op: "+", x: &asmExpr{op: "s", sym: section}, y: &asmExpr{n: cies[same].at}}, 4)
				expr(begin, 8)
				a.emit(binary.LittleEndian.AppendUint64(nil, uint64(length)))
			}
			at := fr.start.loc.address()
			for _, op := range fr.ops {
				if op.at.frag.sec != fr.start.loc.frag.sec {
					a.report(fr.pos, false, "CFI instructions in more than one section")
					return
				}
				if n := (op.at.address() - at) / 4; n > 0 {
					at = op.at.address()
					a.emit(cfiAdvance(int64(n)))
				}
				a.emit(op.code)
			}
		})
	}
	if eh && a.sec.flags&elf.SHF_ALLOC == 0 {
		a.sec.flags |= elf.SHF_ALLOC
	}
}
