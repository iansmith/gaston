package main

import "strings"

// stackLayout gives byte sizes for the fixed record, stack alignment,
// scalar slots, register save areas and a nested function's trampoline.
type stackLayout struct {
	record, align, slot     int
	vectorSave, generalSave int
	trampoline              int
}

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
	grSave int // general register save area
	vrSave int // vector register save area
}

// paramArg is one pending call argument (accumulated between IRParam/IRFParam and IRCall).
type paramArg struct {
	unnamed   bool
	addr      IRAddr
	isFP      bool     // floating-point argument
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
	rules := tgt.stack
	offset := rules.record

	// Parameters get one slot, except structs and 16-byte scalars, whose
	// storage is in fn.Locals.
	for i, name := range fn.Params {
		if size, _ := scalarSize(fn.ParamType[i]); fn.ParamType[i] == TypeStruct || size > rules.slot {
			continue
		}
		f.kind[name] = fn.ParamType[i]
		f.offsets[name] = offset
		offset += tgt.stack.slot
	}

	// A frame aligned to more than SP is starts at an unknown distance below the
	// caller's, which emitPrologue saves.
	f.align = rules.align
	for _, loc := range fn.Locals {
		f.align = max(f.align, loc.Align)
	}
	if f.align > rules.align {
		f.entrySP = offset
		offset += tgt.stack.slot
	}

	// Local variables. Slots are whole slots, so that temporaries stay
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
			if align < rules.slot {
				align = rules.slot
			}
			offset = alignUp(offset, align)
			f.offsets[loc.Name] = offset
			offset += alignUp(loc.Size, rules.slot)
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
					offset += tgt.stack.slot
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

	offset = alignUp(offset, rules.align)
	if fn.IsVariadic && !targetSystem.variadicOnStack {
		f.vrSave = offset
		f.grSave = offset + rules.vectorSave
		offset = alignUp(f.grSave+rules.generalSave, rules.align)
	}
	f.frameSize = offset
	return f
}

// addShadows gives every temporary among lives its second slot, from offset
// on, and returns the end of them.
func (f *frame) addShadows(lives []life, offset int) int {
	f.shadow = make(map[string]int, len(lives))
	for _, l := range lives {
		if strings.HasPrefix(l.name, "#t") {
			f.shadow[l.name] = offset
			offset += tgt.stack.slot
		}
	}
	return offset
}

// shadowOf returns the offset of the second slot of addr, if it has one.
func (g *functionLayout) shadowOf(addr IRAddr) (off int, ok bool) {
	if addr.Kind != AddrTemp || g.fr.shadow == nil {
		return 0, false
	}
	off, ok = g.fr.shadow[addr.Name]
	return off, ok
}

func (f *frame) has(name string) bool { _, ok := f.offsets[name]; return ok }
