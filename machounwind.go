package main

import "encoding/binary"

// machounwind.go: what an object file of macOS says for the unwinder
// (GAST-160).
//
// A program of C needs no unwinder to run. On macOS one walks its stack all
// the same: an exception of C++ or Objective-C that is thrown in what a C
// function called passes through that function's frame, and a debugger shows
// the callers. The unwinder of the system finds the caller of a function by
// a table, of which an object file has two parts.
//
//   - __LD,__compact_unwind has an entry of 32 bytes for each function: where
//     it begins, its length, a word that describes its frame (the encoding),
//     and for C++ the routine and the table that know its handlers. The
//     linker makes __TEXT,__unwind_info of them (macldunwind.go).
//   - __TEXT,__eh_frame has, for a function whose frame the word cannot
//     describe, the description in the call frame instructions of DWARF, as
//     .eh_frame of ELF has. The word then says only that it is there.
//
// The word can say one frame with a frame record: X29 and X30 at the top of
// it, so that the caller's stack pointer is X29 + 16, and below them pairs
// of the registers that a function keeps for its caller. That is clang's
// frame. gaston's has the record at the bottom, where the stack pointer is
// after the prologue, with the variables above it (emitPrologue): the
// caller's stack pointer is X29 + the size of the frame. So the word fits a
// function of gaston's only when its frame is the record alone, and every
// other one has an entry of DWARF, which says exactly where things are. A
// frame that is aligned to more than 16 bytes keeps the caller's stack
// pointer in a slot, and its entry says to read it there. An array of
// variable length and alloca move the stack pointer and not X29, so they
// change nothing.
//
// gaston's code uses none of the registers that a function keeps for its
// caller but X29 and X30, so no entry says where another one is saved.
//
// What assembly says with .cfi_ directives goes the same way, written by the
// assembler as LLVM's writes it (asmcfi.go).

// The encoding of a function's frame (<mach-o/compact_unwind_encoding.h>).
const (
	unwindModeMask      = 0x0F000000
	unwindModeFrameless = 0x02000000 // no frame record: the return address is in X30
	unwindModeDwarf     = 0x03000000 // see __eh_frame; a linker adds where
	unwindModeFrame     = 0x04000000 // a frame record at the top of the frame
	unwindHasLSDA       = 0x40000000
	unwindPersonality   = 0x30000000 // which routine, from 1, in a linked file
	unwindRoutineShift  = 28         // where that number begins
	unwindDwarfOffset   = 0x00FFFFFF // where in __eh_frame, in a linked file
	unwindStackShift    = 12         // of a frameless one: the size of the frame in units of 16 bytes
	unwindStackMax      = 0xFFF

	unwindEntryLen = 32 // of an entry of __LD,__compact_unwind

	unwindRegX29, unwindRegX30, unwindRegSP = 29, 30, 31 // as DWARF numbers them

	// Of an expression of DWARF.
	dwOpDeref  = 0x06
	dwOpBreg29 = 0x70 + unwindRegX29

	cfaDefCFAExpression = 0x0f
	cfaExpression       = 0x10
	cfaNop              = 0
)

// The two sections, with the attributes that clang gives them, and the one
// that a linker makes of them.
var (
	machoCompactUnwind = machoSectionKind{seg: "__LD", name: "__compact_unwind", flags: machoSecAttrDebug}
	machoEHFrame       = machoSectionKind{seg: "__TEXT", name: "__eh_frame",
		flags: machoSecCoalesced | machoSecAttrNoTOC | machoSecAttrStrip | machoSecAttrLive}
	machoUnwindInfo = machoSectionKind{seg: "__TEXT", name: "__unwind_info"}
)

// machoFrame is the frame of a function of the C code as its prologue leaves
// it, in what an unwinder needs. emitPrologue says it, where the code is
// that makes it so; here it is only written down.
type machoFrame struct {
	prologue uint64 // the bytes of code that set the frame up
	// X29 and X30 are saved one above the other, X29 first, record bytes
	// above where X29 points.
	record int
	// The caller's stack pointer is callerSP bytes above where X29 points.
	// Or, with inSlot, it is kept in the frame, slot bytes above there: a
	// frame that is aligned to more than 16 bytes does that.
	callerSP int
	slot     int
	inSlot   bool
}

// compact reports whether the word of an entry can describe the frame: the
// kind of word for a frame record says this one frame, the record where X29
// points and the caller's stack pointer right above it. (For assembly LLVM's
// rule decides, which reads the directives: compactEncoding of asmcfi.go.
// It has to give clang's object file, and takes for such a frame also what
// is none.)
func (f machoFrame) compact() bool { return !f.inSlot && f.record == 0 && f.callerSP == 16 }

// instructions are the call frame instructions of the function: nothing is
// changed before the prologue is through, and from then on the caller's
// stack pointer and the two registers are found from X29.
func (f machoFrame) instructions() []byte {
	b := cfiAdvance(int64(f.prologue))
	if f.inSlot {
		at := func(off int) []byte { return append([]byte{dwOpBreg29}, asmLEB(int64(off), true, 0)...) }
		block := func(op []byte, expr []byte) []byte { return append(append(op, byte(len(expr))), expr...) }
		b = append(b, block([]byte{cfaDefCFAExpression}, append(at(f.slot), dwOpDeref))...)
		b = append(b, block([]byte{cfaExpression, unwindRegX30}, at(f.record+8))...)
		return append(b, block([]byte{cfaExpression, unwindRegX29}, at(f.record))...)
	}
	b = append(b, uleb(cfaDefCFA, unwindRegX29, int64(f.callerSP))...)
	b = append(b, cfiOffset(unwindRegX30, int64(f.record+8-f.callerSP))...)
	return append(b, cfiOffset(unwindRegX29, int64(f.record-f.callerSP))...)
}

// machoCIE is the entry of __eh_frame that the entries of the functions refer
// to, as clang writes it: the two pointers of an entry are distances of 8
// bytes from where they stand, a place in the code counts in bytes and one
// in the frame in units of 8, the return address is X30, and at the start of
// a function the caller's stack pointer is the stack pointer.
var machoCIE = []byte{16, 0, 0, 0, 0, 0, 0, 0, 1, 'z', 'R', 0, 1, 0x78, unwindRegX30, 1, 0x10, cfaDefCFA, unwindRegSP, 0}

// machoFramed is a function of the C code with the length of its code and its
// frame.
type machoFramed struct {
	sym    *machoSym
	length uint64
	machoFrame
}

// machoUnwind writes the entries of the functions fns, which are in the order
// of the code, at the end of the two sections. It returns the symbol that it
// puts at the start of what it adds to __eh_frame, for the relocations there
// to count from; nil if it adds nothing.
func machoUnwind(fns []machoFramed, compact, eh *machoSection) *machoSym {
	var start *machoSym
	for _, f := range fns {
		at := uint32(len(compact.data))
		compact.relocs = append(compact.relocs, machoReloc{addr: at, to: f.sym.sect, at: f.sym.value, length: 3, typ: machoRelUnsigned})
		encoding := uint32(unwindModeFrame)
		if !f.compact() {
			encoding = unwindModeDwarf
		}
		compact.data = binary.LittleEndian.AppendUint64(compact.data, 0)
		compact.data = binary.LittleEndian.AppendUint32(compact.data, uint32(f.length))
		compact.data = binary.LittleEndian.AppendUint32(compact.data, encoding)
		compact.data = append(compact.data, make([]byte, 16)...) // no routine and no table of handlers
		if f.compact() {
			continue
		}
		if start == nil {
			eh.data = append(eh.data, make([]byte, alignUp(len(eh.data), 8)-len(eh.data))...)
			start = &machoSym{name: machoPrivatePrefix + ".eh_frame", typ: machoNSect, sect: eh, value: uint64(len(eh.data)), used: true}
			eh.data = append(eh.data, machoCIE...)
		}
		// The entry: its length, the distance back to the first one, where
		// the function begins as a distance from this word, its length,
		// and the instructions, to a multiple of 8 bytes.
		entry := len(eh.data)
		eh.data = binary.LittleEndian.AppendUint32(eh.data, 0)
		eh.data = binary.LittleEndian.AppendUint32(eh.data, uint32(entry+4)-uint32(start.value))
		begin := uint32(len(eh.data))
		eh.data = binary.LittleEndian.AppendUint64(eh.data, start.value-uint64(begin))
		eh.data = binary.LittleEndian.AppendUint64(eh.data, f.length)
		eh.data = append(append(eh.data, 0), f.instructions()...)
		for len(eh.data)%8 != 0 {
			eh.data = append(eh.data, cfaNop)
		}
		binary.LittleEndian.PutUint32(eh.data[entry:], uint32(len(eh.data)-entry-4))
		f.sym.used = true
		eh.relocs = append(eh.relocs,
			machoReloc{addr: begin, sym: start, length: 3, typ: machoRelSubtractor},
			machoReloc{addr: begin, sym: f.sym, length: 3, typ: machoRelUnsigned})
	}
	compact.size, eh.size = uint64(len(compact.data)), uint64(len(eh.data))
	return start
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
