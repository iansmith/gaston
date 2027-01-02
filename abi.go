package main

// AAPCS64 parameter classification, shared by callers, callees and va_start.
// Rule names (A.1, C.9, …) refer to "Parameter passing" in the Procedure Call
// Standard for the Arm 64-bit Architecture.
//
// macOS has that standard with differences, which Apple's "Writing ARM64 code
// for Apple platforms" lists. The target says which of them hold (target.go),
// and the argAllocator is where they are, but for X18:
//
//   - The unnamed arguments of a variadic function are all on the stack, each
//     in a slot of 8 bytes (16 for what is aligned so), whatever registers are
//     free. va_list is a pointer to the next one.
//   - A named argument on the stack takes its own size at its own alignment: a
//     char one byte, a float four. A structure that is not a homogeneous
//     aggregate still takes whole words of 8 bytes.
//   - An argument of 16-byte alignment in general registers starts in the next
//     free one, odd or even.
//   - The caller extends an argument narrower than 32 bits, and a function what
//     it returns. gaston extends on both sides of every call, for any target,
//     so this needs nothing: callconv.go's extend.

// abiType is what the calling convention needs to know about a type.
type abiType struct {
	fp    bool // passed in SIMD&FP registers
	elem  int  // bytes used in each register (FP: 4, 8 or 16)
	n     int  // registers needed; 0 for an empty struct, which is not passed
	size  int  // bytes occupied when passed in memory, before rounding to 8
	align int  // stack alignment: 8 or 16
	byRef bool // replaced by a pointer to a caller-owned copy
	noReg bool // as an argument, on the stack whatever registers are free
	small int  // an integer of 1, 2 or 4 bytes: that size; 0 for all else
}

// abiTypeOf classifies a value of type t; tag names the struct for TypeStruct.
func abiTypeOf(t TypeKind, tag string, structDefs map[string]*StructDef) abiType {
	switch t {
	case TypeFP16, TypeFloat16, TypeBF16:
		return abiType{fp: true, elem: 2, n: 1, size: 2, align: 8}
	case TypeFloat:
		return abiType{fp: true, elem: 4, n: 1, size: 4, align: 8}
	case TypeDouble:
		return abiType{fp: true, elem: 8, n: 1, size: 8, align: 8}
	case TypeLongDouble, TypeQuad:
		return abiType{fp: true, elem: 16, n: 1, size: 16, align: 16}
	case TypeInt128, TypeUint128:
		return abiType{elem: 8, n: 2, size: 16, align: 16}
	case TypeStruct:
		return abiStructType(tag, structDefs)
	}
	small, _ := scalarSize(t)
	if small >= 8 {
		small = 0
	}
	return abiType{elem: 8, n: 1, size: 8, align: 8, small: small}
}

// abiArgType classifies an argument or a parameter; abiTypeOf classifies all
// other values.
func abiArgType(t TypeKind, tag string, defs map[string]*StructDef) abiType {
	if t == TypeStruct {
		tag = argTag(tag, defs)
	}
	return abiTypeOf(t, tag, defs)
}

func abiStructType(tag string, structDefs map[string]*StructDef) abiType {
	if sd := structDefs[tag]; sd != nil && sd.SizeVar != "" {
		return abiType{elem: 8, n: 1, size: 8, align: 8, byRef: true} // whatever the size turns out to be
	}
	size := structSize(tag, structDefs)
	if size == 0 {
		return abiType{}
	}
	if v := vectorOf(tag); v != nil && size < 8 && v.isFP() {
		// gcc has no register for an argument of less than 8 bytes of floating
		// elements: it goes to the stack, and every later one of the general
		// registers with it. The result of a function is in x0.
		return abiType{elem: 8, n: 1, size: 8, align: 8, noReg: true}
	}
	align := 8
	if structAlign16(tag, structDefs) {
		align = 16
	}
	if elem, n, ok := hfaMembers(tag, structDefs); ok && n >= 1 && n <= 4 {
		if es := elem.size(); es*n == size {
			return abiType{fp: true, elem: es, n: n, size: size, align: align}
		}
	}
	if size > 16 { // B.4
		return abiType{elem: 8, n: 1, size: 8, align: 8, byRef: true}
	}
	return abiType{elem: 8, n: (size + 7) / 8, size: size, align: align}
}

// hfaElem is a fundamental type whose homogeneous aggregates travel in SIMD&FP
// registers: a floating-point type, or the vectors of 8 or of 16 bytes, which
// are one type each whatever their elements are.
type hfaElem struct {
	fp     TypeKind
	vector int
}

func (e hfaElem) size() int {
	if e.vector > 0 {
		return e.vector
	}
	size, _ := scalarSize(e.fp)
	return size
}

// hfaMembers flattens a struct or union into its fundamental members. ok
// reports that they all have the one type elem; n is their number (for a
// union, that of its largest member).
func hfaMembers(tag string, structDefs map[string]*StructDef) (elem hfaElem, n int, ok bool) {
	sd := structDefs[tag]
	if sd == nil {
		return elem, 0, false
	}
	if v := vectorOf(tag); v != nil {
		return hfaElem{vector: sd.mustSize()}, 1, sd.mustSize() == 8 || sd.mustSize() == 16
	}
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.IsBitField || f.IsFlexArray {
			return elem, 0, false
		}
		kind, count := f.Type, 1
		if kind == TypeIntArray {
			kind = f.ElemType
			es := sizeofCT(stripArrays(fieldCType(f)), structDefs)
			if es == 0 {
				continue
			}
			count = f.mustBytes() / es
		}
		member, fn := hfaElem{fp: kind}, 1
		if kind == TypeStruct {
			var sub bool
			if member, fn, sub = hfaMembers(f.StructTag, structDefs); !sub {
				return elem, 0, false
			}
			if fn == 0 {
				continue // empty struct
			}
		}
		if member.vector == 0 && (!isFPType(member.fp) || member.fp == TypeBF16) || // gcc has none of __bf16
			(n > 0 && member != elem) {
			return elem, 0, false
		}
		elem = member
		fn *= count
		if !sd.IsUnion {
			n += fn
		} else if fn > n {
			n = fn
		}
	}
	return elem, n, true
}

// structAlign16 reports whether a member, at any depth, needs 16-byte
// alignment; only then does the struct's alignment affect argument passing.
func structAlign16(tag string, structDefs map[string]*StructDef) bool {
	sd := structDefs[tag]
	if sd == nil {
		return false
	}
	if vectorOf(tag) != nil {
		return sd.Align >= 16
	}
	for _, f := range sd.Fields {
		if f.Align >= 16 {
			return true
		}
		kind := f.Type
		if kind == TypeIntArray {
			kind = f.ElemType
		}
		if kind == TypeStruct {
			if structAlign16(f.StructTag, structDefs) {
				return true
			}
		} else if a, _ := scalarSize(kind); a >= 16 && !sd.IsPacked {
			return true
		}
	}
	return false
}

// argLoc is where one argument travels: n registers from reg, or the stack.
type argLoc struct {
	abiType
	onStack bool
	reg     int // first X or V register
	off     int // offset from SP at the call
	packed  int // on the stack, an integer in fewer than 8 bytes: that many
}

// argAllocator assigns arguments in order. The fields are the standard's
// NGRN, NSRN and NSAA (relative to SP at the call).
type argAllocator struct {
	ngrn, nsrn, nsaa int
}

// next places a named argument: one that a parameter is declared for, or any
// argument of a function that is not variadic.
func (a *argAllocator) next(t abiType) argLoc {
	loc := argLoc{abiType: t}
	if t.n == 0 {
		return loc
	}
	next := &a.ngrn
	if t.fp {
		next = &a.nsrn
	} else if t.align == 16 && !targetSystem.wideInOddReg {
		a.ngrn = (a.ngrn + 1) &^ 1 // C.10
	}
	if *next+t.n <= 8 && !t.noReg {
		loc.reg = *next
		*next += t.n
		return loc
	}
	*next = 8 // once one argument overflows, later ones of its class do too
	size, align := (t.size+7)&^7, t.align
	if targetSystem.packedStackArgs {
		switch {
		case t.fp:
			// A floating value, or the members of a homogeneous aggregate
			// one after the other: nothing is put between or after them.
			size, align = t.n*t.elem, t.elem
		case t.small > 0:
			size, align, loc.packed = t.small, t.small, t.small
		}
	}
	return a.onStack(loc, size, align)
}

// unnamed places an argument that the "..." of a variadic function takes.
// AAPCS64 treats it as any other.
func (a *argAllocator) unnamed(t abiType) argLoc {
	if !targetSystem.variadicOnStack || t.n == 0 {
		return a.next(t)
	}
	return a.onStack(argLoc{abiType: t}, (t.size+7)&^7, t.align)
}

func (a *argAllocator) onStack(loc argLoc, size, align int) argLoc {
	a.nsaa = (a.nsaa + align - 1) &^ (align - 1)
	loc.onStack = true
	loc.off = a.nsaa
	a.nsaa += size
	return loc
}

// unnamedStart is the offset from SP at the call of the first unnamed argument
// that is on the stack, after the named ones that the allocator has placed.
func (a *argAllocator) unnamedStart() int {
	return (a.nsaa + 7) &^ 7
}
