package main

import (
	"cmp"
	"debug/elf"
	"encoding/binary"
	"math"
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
	naming   bool   // the address of .cfi_personality or .cfi_lsda is being read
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
	said    asmCFISaid // by the directive that is being read
}

type asmCFIOp struct {
	at   asmLoc
	code []byte
	said asmCFISaid
}

// asmCFISaid is what a directive says, for the three that the encoding of a
// frame for macOS is made of (compactEncoding). Any other is cfiSaidOther.
type asmCFISaid struct {
	what     byte
	reg, off int64
}

const (
	cfiSaidOther     = iota
	cfiSaidCFA       // .cfi_def_cfa
	cfiSaidCFAOffset // .cfi_def_cfa_offset
	cfiSaidOffset    // .cfi_offset
)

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
		fr := a.cfi.open
		fr.said = asmCFISaid{}
		code, err := f(a, fr, s)
		if err != nil {
			return err
		}
		if code != nil {
			fr.ops = append(fr.ops, asmCFIOp{a.loc(), code, fr.said})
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
	// LLVM enters a symbol in the table of symbols where a label or an
	// instruction names it, and not where these directives do: one that
	// is new here gets its place when something else names it.
	a := s.asm
	named := len(a.order)
	a.cfi.naming = true
	e, err := s.expression()
	a.cfi.naming = false
	if a.mac != nil {
		for _, sym := range a.order[named:] {
			sym.cfiOnly = true
		}
	}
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
		if a.mac != nil {
			// LLVM sorts an omitted column last, separately from an
			// explicit .cfi_return_column 30, even though both emit 30.
			fr.column = math.MaxInt32
		}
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
		fr.offset, fr.said = off, asmCFISaid{cfiSaidCFA, reg, off}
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
		fr.offset, fr.said = off, asmCFISaid{cfiSaidCFAOffset, 0, off}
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
		fr.said = asmCFISaid{cfiSaidOffset, reg, off}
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
		// The entry of a function in __LD,__compact_unwind has 8 bytes for
		// the address of the table. clang writes as many as the encoding
		// has, and so an entry that is too short for a linker.
		if n := cfiPointerSize(fr.lsdaEnc); err == nil && a.mac != nil && fr.lsda != nil && n != 8 {
			return nil, asmErrorf(0, "the encoding %#x has the table of handlers in %d bytes: the entry of a function for the unwinder of "+
				"macOS has its address in 8, which clang writes as the encoding 16", fr.lsdaEnc, n)
		}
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
	if len(a.cfi.frames) == 0 {
		return
	}
	eh := a.cfi.sections == "" || strings.Contains(a.cfi.sections, ".eh_frame")
	if a.mac != nil {
		// .debug_frame is for a debugger, and gaston writes nothing for
		// one of macOS.
		if eh {
			a.macFrames()
		}
		return
	}
	section := func(name string) *asmSection {
		i := slices.IndexFunc(a.sections, func(s *asmSection) bool { return s.name == name })
		if i < 0 {
			i = len(a.sections)
			sec := a.newSection(name)
			sec.typ, sec.flags = asmSectionKind(name)
		}
		return a.sections[i]
	}
	if eh {
		a.sec = section(".eh_frame")
		a.frameTable(true, a.cfi.frames)
		a.sec.flags |= elf.SHF_ALLOC
	}
	if strings.Contains(a.cfi.sections, ".debug_frame") {
		a.sec = section(".debug_frame")
		a.frameTable(false, a.cfi.frames)
	}
}

// frameTable writes the entries of frames at the end of the section that the
// assembler is in: .eh_frame if eh is set, and else .debug_frame.
//
// For macOS it is __TEXT,__eh_frame, which LLVM writes otherwise in three
// things: a place in the code counts in bytes and not in instructions; where
// a function begins and its length are 8 bytes each; and the routine that
// knows the handlers is named through the table of addresses always.
func (a *assembler) frameTable(eh bool, frames []*asmFrame) {
	a.sec.align = 8
	section := a.here()
	section.loc.off = 0
	codeAlign, begins := uint64(4), byte(0x1b)
	if a.mac != nil {
		codeAlign, begins = 1, ehPCRel8
	}
	type cie struct {
		key *asmFrame
		at  int64
	}
	var cies []cie
	size := func() int64 { return int64(a.sec.frag().size) }
	leb := func(n int64) { a.emit(asmLEB(n, false, 0)) }
	distance := func(e *asmExpr) *asmExpr { return &asmExpr{op: "-", x: e, y: &asmExpr{op: "s", sym: a.here()}} }
	// Where the encoding says "through a word that holds the address", the
	// text names that word itself.
	pointer := func(enc byte, e *asmExpr) {
		if enc&0x70 == 0x10 {
			e = distance(e)
		}
		a.cfiValue(e, cfiPointerSize(enc), false)
	}
	// record puts a record with its length before it, aligned at the end.
	record := func(align int64, body func(start int64)) {
		at := size()
		a.cfiWord(0)
		body(size())
		for size()%align != 0 {
			a.emit([]byte{0}) // DW_CFA_nop
		}
		f := a.sec.frag()
		binary.LittleEndian.PutUint32(f.data[at:], uint32(size()-at-4))
	}
	for i, fr := range frames {
		a.at = fr.pos
		same := slices.IndexFunc(cies, func(c cie) bool { return c.key.sameCIE(fr) })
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
					a.cfiWord(0)
				} else {
					a.cfiWord(-1)
				}
				a.emit([]byte{1})
				a.emit(append([]byte(augmentation), 0))
				leb(int64(codeAlign))
				a.emit(asmLEB(cfiDataAlign, true, 0))
				column := fr.column
				if a.mac != nil && column == math.MaxInt32 {
					column = 30
				}
				a.emit([]byte{byte(column)})
				if eh {
					n := 1
					if fr.personality != nil {
						n += 1 + cfiPointerSize(fr.personEnc)
					}
					if fr.lsda != nil {
						n++
					}
					leb(int64(n))
					switch {
					case fr.personality == nil:
					case a.mac != nil:
						// The distance to the routine's entry in the
						// table of addresses, whatever the encoding says
						// of how it is found.
						a.emit([]byte{fr.personEnc})
						a.cfiValue(distance(fr.personality), cfiPointerSize(fr.personEnc), true)
					default:
						a.emit([]byte{fr.personEnc})
						pointer(fr.personEnc, fr.personality)
					}
					if fr.lsda != nil {
						a.emit([]byte{fr.lsdaEnc})
					}
					a.emit([]byte{begins})
				}
				if !fr.simple {
					a.emit(uleb(cfaDefCFA, 31, 0))
				}
			})
		}
		// The last record ends the section at a multiple of 8 bytes.
		align := int64(cfiPointerSize(begins))
		if !eh || i == len(frames)-1 {
			align = 8
		}
		record(align, func(start int64) {
			length := int64(fr.end.loc.address() - fr.start.loc.address())
			begin := &asmExpr{op: "s", sym: fr.start}
			if eh {
				a.cfiWord(start - cies[same].at)
				pointer(begins, begin)
				a.emit(binary.LittleEndian.AppendUint64(nil, uint64(length))[:cfiPointerSize(begins)])
				if fr.lsda != nil {
					leb(int64(cfiPointerSize(fr.lsdaEnc)))
					pointer(fr.lsdaEnc, fr.lsda)
				} else {
					leb(0)
				}
			} else {
				a.cfiValue(&asmExpr{op: "+", x: &asmExpr{op: "s", sym: section}, y: &asmExpr{n: cies[same].at}}, 4, false)
				a.cfiValue(begin, 8, false)
				a.emit(binary.LittleEndian.AppendUint64(nil, uint64(length)))
			}
			at := fr.start.loc.address()
			for _, op := range fr.ops {
				if op.at.frag.sec != fr.start.loc.frag.sec {
					a.report(fr.pos, false, "CFI instructions in more than one section")
					return
				}
				if n := (op.at.address() - at) / codeAlign; n > 0 {
					at = op.at.address()
					a.emit(cfiAdvance(int64(n)))
				}
				a.emit(op.code)
			}
		})
	}
}

// cfiWord writes a number of 4 bytes.
func (a *assembler) cfiWord(n int64) { a.emit(binary.LittleEndian.AppendUint32(nil, uint32(n))) }

// cfiValue leaves size bytes for the value of e, which a fixup sets: through
// the table of addresses if got is set. With no expression they stay zeros.
func (a *assembler) cfiValue(e *asmExpr, size int, got bool) {
	if e != nil {
		a.fixups = append(a.fixups, &asmFixup{loc: a.loc(), pos: a.at, expr: e, size: size, got: got})
	}
	a.emit(make([]byte, size))
}

// sameCIE reports whether the entries of two frames share their first part.
func (k *asmFrame) sameCIE(fr *asmFrame) bool {
	return k.simple == fr.simple && k.signal == fr.signal && k.bKey == fr.bKey && k.column == fr.column &&
		k.personEnc == fr.personEnc && k.lsdaEnc == fr.lsdaEnc && k.personality.same(fr.personality) && (k.lsda == nil) == (fr.lsda == nil)
}

// ── for macOS (GAST-160) ────────────────────────────────────────────────────

// macFrames writes what the frames say for the unwinder of macOS, as LLVM's
// assembler does (machounwind.go says what the two sections are): for each
// frame an entry of __LD,__compact_unwind, and for those whose encoding says
// no more than "see __eh_frame" an entry there.
func (a *assembler) macFrames() {
	a.enter(a.macSection(machoCompactUnwind), 0)
	a.align(8, 0, nil)
	var described []*asmFrame
	for _, fr := range a.cfi.frames {
		a.at = fr.pos
		encoding := fr.compactEncoding()
		personality, lsda := fr.personality, fr.lsda
		if encoding == unwindModeDwarf {
			// Only __eh_frame uses the encoding of the distance to the
			// routine's GOT slot. The compact entry holds its address.
			if n := cfiPointerSize(fr.personEnc); personality != nil && n != 4 {
				a.report(fr.pos, false, "the encoding %#x has the routine in %d bytes: for macOS it is found through the table of addresses, "+
					"by a distance of 4 bytes, which clang writes as the encoding 155", fr.personEnc, n)
				return
			}
			// Its entry of __eh_frame says both.
			described, personality, lsda = append(described, fr), nil, nil
		}
		if lsda != nil {
			encoding |= unwindHasLSDA
		}
		a.cfiValue(&asmExpr{op: "s", sym: fr.start}, 8, false)
		a.cfiWord(int64(fr.end.loc.address() - fr.start.loc.address()))
		a.cfiWord(int64(encoding))
		a.cfiValue(personality, 8, false)
		a.cfiValue(lsda, 8, false)
	}
	if len(described) == 0 {
		return
	}
	// Those that share their first part are together, in LLVM's order.
	slices.SortStableFunc(described, func(x, y *asmFrame) int {
		return cmp.Or(strings.Compare(x.personality.symbolName(), y.personality.symbolName()), cmp.Compare(x.personEnc, y.personEnc),
			cmp.Compare(x.lsdaEnc, y.lsdaEnc), boolCompare(x.signal, y.signal), boolCompare(x.simple, y.simple),
			cmp.Compare(x.column, y.column), boolCompare(x.bKey, y.bKey))
	})
	a.enter(a.macSection(machoEHFrame), 0)
	a.frameTable(true, described)
}

func boolCompare(x, y bool) int {
	switch {
	case x == y:
		return 0
	case y:
		return -1
	}
	return 1
}

// symbolName is the name of the symbol that e is, "" if it is none or
// something else.
func (e *asmExpr) symbolName() string {
	if e == nil || e.op != "s" {
		return ""
	}
	return e.sym.name
}

// unwindPairs are the pairs of registers that the encoding of a frame can say
// are saved, by the numbers that DWARF has for them: X19 to X28 and D8 to
// D15. A pair has to come before those that are after it here.
var unwindPairs = []struct {
	first, second int64
	bit           uint32
}{
	{19, 20, 0x1}, {21, 22, 0x2}, {23, 24, 0x4}, {25, 26, 0x8}, {27, 28, 0x10},
	{72, 73, 0x100}, {74, 75, 0x200}, {76, 77, 0x400}, {78, 79, 0x800},
}

// unwindPairBits is the bits of all of them.
const unwindPairBits = 0xF1F

// compactEncoding is the encoding of the frame for the unwinder of macOS,
// found as LLVM finds it. The directives have to say one of two things in the
// order that clang writes them in, or the encoding says "see __eh_frame":
//
//   - a frame record at the top of the frame: .cfi_def_cfa w29, 16, then
//     .cfi_offset of w30 and of w29, then the pairs of registers below them,
//     each 8 bytes under the one before;
//   - no frame record: .cfi_def_cfa_offset with the size of the frame, and
//     the pairs.
//
// A function that says nothing has no frame, with LLVM.
func (fr *asmFrame) compactEncoding() uint32 {
	if len(fr.ops) == 0 {
		return unwindModeFrameless
	}
	if name := fr.personality.symbolName(); fr.personality != nil && name != "___gxx_personality_v0" && name != "___objc_personality_v0" {
		return unwindModeDwarf // the linker has a number for few routines
	}
	said := func(i int) asmCFISaid {
		if i < len(fr.ops) {
			return fr.ops[i].said
		}
		return asmCFISaid{}
	}
	var encoding uint32
	var stack, last int64
	for i := 0; i < len(fr.ops); i++ {
		switch op := said(i); op.what {
		case cfiSaidCFA:
			lr, fp := said(i+1), said(i+2)
			if i += 2; op.reg != unwindRegX29 || lr != (asmCFISaid{cfiSaidOffset, unwindRegX30, fp.off + 8}) || fp.what != cfiSaidOffset || fp.reg != unwindRegX29 {
				return unwindModeDwarf
			}
			last = fp.off
			encoding |= unwindModeFrame
		case cfiSaidCFAOffset:
			if stack != 0 {
				return unwindModeDwarf
			}
			stack = max(op.off, -op.off)
		case cfiSaidOffset:
			second := said(i + 1)
			if i++; last != 0 && op.off != last-8 || second.what != cfiSaidOffset || second.off != op.off-8 {
				return unwindModeDwarf
			}
			last = second.off
			bit := uint32(0)
			for _, p := range unwindPairs {
				if p.first == op.reg && p.second == second.reg {
					bit = p.bit
				}
			}
			// The pairs with a higher bit are those that come after.
			if bit == 0 || encoding&unwindPairBits&^(bit<<1-1) != 0 {
				return unwindModeDwarf
			}
			encoding |= bit
		default:
			return unwindModeDwarf
		}
	}
	if encoding&unwindModeFrame == 0 {
		if stack > unwindStackMax*16 {
			return unwindModeDwarf
		}
		encoding |= unwindModeFrameless | uint32(stack/16)<<unwindStackShift
	}
	return encoding
}
