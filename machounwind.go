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
//   - __TEXT,__eh_frame has the description of each function of the C in the
//     call frame instructions of DWARF, as .eh_frame of ELF has. The compact
//     word then says only that it is there.
//
// The compact word can say one frame with a frame record: X29 and X30 at
// the top of it, so that the caller's stack pointer is X29 + 16. That is
// clang's frame. gaston's has the record at the bottom, where the stack
// pointer is after the prologue, with the variables above it
// (emitPrologue): the caller's stack pointer is X29 + the size of the
// frame. A frame that is aligned to more than 16 bytes keeps the caller's
// stack pointer in a slot. An array of variable length and alloca move the
// stack pointer and not X29, so they change nothing of the body.
//
// gaston's C uses none of the registers that a function keeps for its
// caller but X29 and X30, except around an asm statement that names one of
// them: that register is saved in the frame for the statement, and the
// entry says so while the statement runs.
//
// The compact word describes a function as a whole, after its prologue and
// before its epilogue, as clang's does. A debugger or a sampler that stops
// at any other instruction needs the steps, which only DWARF can say. Every
// function of the C therefore has an entry of __eh_frame, including one
// whose frame is the record alone.
//
// The steps are those of funcframe.go. What assembly says with .cfi_ directives goes the same way, written by the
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
)

// The two sections, with the attributes that clang gives them, and the one
// that a linker makes of them.
var (
	machoCompactUnwind = machoSectionKind{seg: "__LD", name: "__compact_unwind", flags: machoSecAttrDebug}
	machoEHFrame       = machoSectionKind{seg: "__TEXT", name: "__eh_frame",
		flags: machoSecCoalesced | machoSecAttrNoTOC | machoSecAttrStrip | machoSecAttrLive}
	machoUnwindInfo = machoSectionKind{seg: "__TEXT", name: "__unwind_info"}
)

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
	steps  frameSteps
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
		encoding := uint32(unwindModeDwarf)
		compact.data = binary.LittleEndian.AppendUint64(compact.data, 0)
		compact.data = binary.LittleEndian.AppendUint32(compact.data, uint32(f.length))
		compact.data = binary.LittleEndian.AppendUint32(compact.data, encoding)
		compact.data = append(compact.data, make([]byte, 16)...) // no routine and no table of handlers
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
		eh.data = append(append(eh.data, 0), f.steps.instructions()...)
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
