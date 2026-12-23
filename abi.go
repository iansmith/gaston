package main

// AAPCS64 parameter classification, shared by callers, callees and va_start.
// Rule names (A.1, C.9, …) refer to "Parameter passing" in the Procedure Call
// Standard for the Arm 64-bit Architecture.

// abiType is what the calling convention needs to know about a type.
type abiType struct {
	fp    bool // passed in SIMD&FP registers
	elem  int  // bytes used in each register (FP: 4, 8 or 16)
	n     int  // registers needed; 0 for an empty struct, which is not passed
	size  int  // bytes occupied when passed in memory, before rounding to 8
	align int  // stack alignment: 8 or 16
	byRef bool // replaced by a pointer to a caller-owned copy
}

// isQuadLongDouble reports whether long double occupies 16 bytes and a whole Q
// register. Otherwise it is double in every respect.
func isQuadLongDouble() bool {
	return sizeofType(leafCType(TypeLongDouble)) == 16
}

// abiTypeOf classifies a value of type t; tag names the struct for TypeStruct.
func abiTypeOf(t TypeKind, tag string, structDefs map[string]*StructDef) abiType {
	switch t {
	case TypeFloat:
		return abiType{fp: true, elem: 4, n: 1, size: 4, align: 8}
	case TypeDouble:
		return abiType{fp: true, elem: 8, n: 1, size: 8, align: 8}
	case TypeLongDouble:
		if !isQuadLongDouble() {
			return abiTypeOf(TypeDouble, "", structDefs)
		}
		return abiType{fp: true, elem: 16, n: 1, size: 16, align: 16}
	case TypeInt128, TypeUint128:
		return abiType{elem: 8, n: 2, size: 16, align: 16}
	case TypeStruct:
		return abiStructType(tag, structDefs)
	}
	return abiType{elem: 8, n: 1, size: 8, align: 8}
}

func abiStructType(tag string, structDefs map[string]*StructDef) abiType {
	size := structSize(tag, structDefs)
	if size == 0 {
		return abiType{}
	}
	align := 8
	if structAlign16(tag, structDefs) {
		align = 16
	}
	if elem, n, ok := hfaMembers(tag, structDefs); ok && n >= 1 && n <= 4 {
		if es, _ := fieldSizeAlign(elem, "", structDefs); es*n == size {
			return abiType{fp: true, elem: es, n: n, size: size, align: align}
		}
	}
	if size > 16 { // B.4
		return abiType{elem: 8, n: 1, size: 8, align: 8, byRef: true}
	}
	return abiType{elem: 8, n: (size + 7) / 8, size: size, align: align}
}

// hfaMembers flattens a struct or union into its fundamental members. ok
// reports that they all have the one floating-point type elem; n is their
// number (for a union, that of its largest member).
func hfaMembers(tag string, structDefs map[string]*StructDef) (elem TypeKind, n int, ok bool) {
	sd := structDefs[tag]
	if sd == nil {
		return 0, 0, false
	}
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.IsBitField || f.IsFlexArray {
			return 0, 0, false
		}
		kind, count := f.Type, 1
		if kind == TypeIntArray {
			kind = f.ElemType
			es, _ := fieldSizeAlign(kind, f.StructTag, structDefs)
			if es == 0 {
				continue
			}
			count = f.ByteSize / es
		}
		fn := 1
		if kind == TypeStruct {
			var sub bool
			if kind, fn, sub = hfaMembers(f.StructTag, structDefs); !sub {
				return 0, 0, false
			}
			if fn == 0 {
				continue // empty struct
			}
		}
		if !isFPType(kind) || (n > 0 && kind != elem) {
			return 0, 0, false
		}
		elem = kind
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
		} else if _, a := fieldSizeAlign(kind, "", structDefs); a >= 16 && !sd.IsPacked {
			return true
		}
	}
	return false
}

// structSize is the size in bytes of the struct named tag, 0 if unknown.
func structSize(tag string, structDefs map[string]*StructDef) int {
	if sd := structDefs[tag]; sd != nil {
		return sd.SizeBytes(structDefs)
	}
	return 0
}

// argLoc is where one argument travels: n registers from reg, or the stack.
type argLoc struct {
	abiType
	onStack bool
	reg     int // first X or V register
	off     int // offset from SP at the call
}

// argAllocator assigns arguments in order. The fields are the standard's
// NGRN, NSRN and NSAA (relative to SP at the call).
type argAllocator struct {
	ngrn, nsrn, nsaa int
}

func (a *argAllocator) next(t abiType) argLoc {
	loc := argLoc{abiType: t}
	if t.n == 0 {
		return loc
	}
	next := &a.ngrn
	if t.fp {
		next = &a.nsrn
	} else if t.align == 16 {
		a.ngrn = (a.ngrn + 1) &^ 1 // C.10
	}
	if *next+t.n <= 8 {
		loc.reg = *next
		*next += t.n
		return loc
	}
	*next = 8 // once one argument overflows, later ones of its class do too
	a.nsaa = (a.nsaa + t.align - 1) &^ (t.align - 1)
	loc.onStack = true
	loc.off = a.nsaa
	a.nsaa += (t.size + 7) &^ 7
	return loc
}
