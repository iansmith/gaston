// arm64frame.go — the stack frame of a function, for both code generators of
// arm64 (elfgen.go and arm64.go).
package main

import "strings"

// frame holds the computed stack layout for one function.
type frame struct {
	offsets   map[string]int      // name → byte offset from RSP (or RFP when hasVLA)
	isArrPtr  map[string]bool     // true if the name is a VLA: its slot holds the array's address
	isArrBase map[string]bool     // true if the slot is an aggregate or 128-bit integer
	kind      map[string]TypeKind // declared kind of a scalar variable; a temporary has none and uses 8 bytes
	hasVLA    bool                // true if function contains any VLA — use FP-relative addressing
	frameSize int
	align     int            // of the frame: 16, or more if a local variable needs it
	entrySP   int            // if align > 16: offset of the slot with the value of SP on entry
	shadow    map[string]int // with frameCheck: a second slot for each temporary that shares one

	// Variadic functions (varargs.go).
	grSave int          // save area for X0-X7: the last 64 bytes of the frame
	vrSave int          // save area for V0-V7
	named  argAllocator // state after the named parameters
}

// paramArg is one pending call argument (accumulated between IRParam/IRFParam and IRCall).
type paramArg struct {
	unnamed   bool
	addr      IRAddr
	isFP      bool     // true → FP argument (goes to F0–F7); false → integer (goes to R0–R7)
	isStruct  bool     // true → struct-by-value argument
	typ       TypeKind // type the argument is passed as (ELF backend)
	structTag string   // non-empty when isStruct: struct type name for size dispatch
}

func buildFrame(fn *IRFunc) *frame {
	f := &frame{
		offsets:   make(map[string]int),
		isArrPtr:  make(map[string]bool),
		isArrBase: make(map[string]bool),
		kind:      make(map[string]TypeKind),
		hasVLA:    fn.HasVLA,
	}
	offset := 16 // RSP+0 = LR, RSP+8 = FP, locals start at 16.

	// Parameters get 8-byte slots, except structs and 16-byte scalars, whose
	// storage is in fn.Locals.
	for i, name := range fn.Params {
		if size, _ := scalarSize(fn.ParamType[i]); fn.ParamType[i] == TypeStruct || size == 16 {
			continue
		}
		f.kind[name] = fn.ParamType[i]
		f.offsets[name] = offset
		offset += 8
	}

	// A frame aligned to more than SP is starts at an unknown distance below the
	// caller's, which emitPrologue saves.
	f.align = 16
	for _, loc := range fn.Locals {
		f.align = max(f.align, loc.Align)
	}
	if f.align > 16 {
		f.entrySP = offset
		offset += 8
	}

	// Local variables. Slots are whole 8-byte words, so that temporaries stay
	// aligned and a struct can be passed in registers. The compiler's own
	// temporaries that are not needed at the same time share theirs
	// (frameshare.go), after the storage of everything else.
	lives := sharedLives(fn)
	shared := make(map[string]bool, len(lives))
	for _, l := range lives {
		shared[l.name] = true
	}
	for _, loc := range fn.Locals {
		if !shared[loc.Name] {
			align := loc.Align
			if align < 8 {
				align = 8
			}
			offset = alignUp(offset, align)
			f.offsets[loc.Name] = offset
			offset += alignUp(loc.Size, 8)
		}
		switch {
		case loc.IsVLA:
			f.isArrPtr[loc.Name] = true
		case loc.Inline:
			f.isArrBase[loc.Name] = true
		default:
			f.kind[loc.Name] = loc.Type
		}
	}

	// The temporaries that share nothing: scan all quads.
	for _, q := range fn.Quads {
		for _, addr := range [3]IRAddr{q.Dst, q.Src1, q.Src2} {
			if addr.Kind == AddrTemp && !shared[addr.Name] {
				if _, seen := f.offsets[addr.Name]; !seen {
					f.offsets[addr.Name] = offset
					offset += 8
				}
			}
		}
	}
	places, top := placeLives(lives, offset)
	for name, off := range places {
		f.offsets[name] = off
	}
	offset = top
	if frameCheck {
		offset = f.addShadows(lives, offset)
	}

	// 16-byte alignment.
	if offset%16 != 0 {
		offset += 16 - (offset % 16)
	}
	if fn.IsVariadic && !targetSystem.variadicOnStack {
		f.vrSave = offset
		f.grSave = offset + vrSaveBytes
		offset = f.grSave + grSaveBytes
	}
	f.frameSize = offset
	return f
}

// brkFrameCheck is the instruction that stops the program.
const brkFrameCheck = 0xD4200000 | 2001<<5

// addShadows gives every temporary among lives its second slot, from offset
// on, and returns the end of them.
func (f *frame) addShadows(lives []life, offset int) int {
	f.shadow = make(map[string]int, len(lives))
	for _, l := range lives {
		if strings.HasPrefix(l.name, "#t") {
			f.shadow[l.name] = offset
			offset += 8
		}
	}
	return offset
}

// shadowOf returns the offset of the second slot of addr, if it has one.
func (g *elfGen) shadowOf(addr IRAddr) (off int, ok bool) {
	if addr.Kind != AddrTemp || g.fr.shadow == nil {
		return 0, false
	}
	off, ok = g.fr.shadow[addr.Name]
	return off, ok
}

// checkShadow emits the comparison of register r, which was just loaded from
// the shared slot of addr, with the second slot. It uses X14 and X15, which
// hold nothing but the operands of asm statements in a function body; while
// those are being loaded it uses X17.
func (g *elfGen) checkShadow(addr IRAddr, r int, fp bool) {
	off, ok := g.shadowOf(addr)
	if !ok {
		return
	}
	x14, tmp := 14, 15
	if g.asmLoad {
		tmp = 17
	}
	g.loadMem(TypeLong, tmp, g.frameBase(), off)
	if fp {
		g.cb.emit(encFMOVtoGP(x14, r))
		r = x14
	}
	g.cb.emit(encEOR(tmp, tmp, r))
	g.cb.emit(0xB4000040 | uint32(tmp)) // CBZ, over the next instruction
	g.cb.emit(brkFrameCheck)
}

func (f *frame) has(name string) bool { _, ok := f.offsets[name]; return ok }
