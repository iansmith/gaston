package main

import (
	"errors"
	"fmt"
	"math"
)

// Object layout for the LP64 / AAPCS64 data model. Everything that needs the
// size, alignment, stride or access width of a C type asks this file.

// arrayCType builds the type "array of n elem". n is -1 when the bound is not
// known ("extern T a[];", flexible array members).
func arrayCType(elem *CType, n int) *CType {
	return &CType{Kind: TypeIntArray, Pointee: elem, Len: n}
}

// useLongDouble64 is set by -mlong-double-64: long double is then exactly
// double (size, alignment, register class and argument passing).
var useLongDouble64 bool

// useQuad is set by -musl: long double is then binary128, as gcc's, unless
// -mlong-double-64 is given too.
var useQuad bool

// longDoubleCType returns the type denoted by the keywords "long double".
func longDoubleCType() *CType {
	if useLongDouble64 {
		return &CType{Kind: TypeDouble, Alt: true}
	}
	if useQuad {
		return leafCType(TypeQuad)
	}
	return leafCType(TypeLongDouble)
}

// isSignedMem reports whether loading an integer of kind t from memory sign-
// extends it to 64 bits (otherwise it is zero-extended).
func isSignedMem(t TypeKind) bool {
	switch t {
	case TypeChar:
		return tgt.facts.charSigned
	case TypeSignedChar, TypeShort, TypeInt, TypeLong, TypeInt128:
		return true
	}
	return false
}

// scalarSize returns the size, which is also the alignment, of a scalar kind.
// ok is false for kinds that have no size of their own.
func scalarSize(t TypeKind) (size int, ok bool) {
	switch t {
	case TypeChar, TypeSignedChar, TypeUnsignedChar, TypeBool:
		return 1, true
	case TypeShort, TypeUnsignedShort, TypeFP16, TypeFloat16, TypeBF16:
		return 2, true
	case TypeInt, TypeUnsignedInt, TypeFloat:
		return 4, true
	case TypeLong, TypeUnsignedLong, TypeDouble, TypePtr, TypeCharPtr, TypeFuncPtr:
		return 8, true
	case TypeInt128, TypeUint128, TypeLongDouble, TypeQuad:
		return 16, true
	}
	return 0, false
}

var errTooLarge = errors.New("the type is larger than any object")

// memSize is scalarSize of a kind that is a scalar.
func memSize(kind TypeKind) int {
	size, ok := scalarSize(kind)
	if !ok {
		panic(fmt.Sprintf("memory access of non-scalar kind %v", kind))
	}
	return size
}

// layoutOf returns the size and alignment of ct, or an error if ct is
// incomplete. void has size 1, as in GNU C, so that void* arithmetic works.
func layoutOf(ct *CType, defs map[string]*StructDef) (size, align int, err error) {
	size, align, err = naturalLayout(ct, defs)
	if ct != nil && ct.Align > 0 {
		align = ct.Align
	}
	if ct != nil && ct.Atomic && err == nil {
		align = atomicAlign(size, align)
	}
	return size, align, err
}

// naturalLayout is layoutOf without the alignment that a typedef gave to ct.
func naturalLayout(ct *CType, defs map[string]*StructDef) (size, align int, err error) {
	if ct == nil {
		return 0, 0, fmt.Errorf("size of unknown type")
	}
	if ct.Kind == TypeVoid && ct.Enum != "" && !ct.IsFuncType {
		return 0, 0, fmt.Errorf("enum '%s' is incomplete", ct.Enum)
	}
	if ct.IsFuncType || ct.Kind == TypeVoid {
		return 1, 1, nil
	}
	switch ct.Kind {
	case TypeStruct:
		sd := defs[ct.Tag]
		if sd == nil {
			return 0, 0, fmt.Errorf("struct or union '%s' is incomplete", writtenTag(ct.Tag))
		}
		size, err = sd.constSize()
		return size, sd.Align, err
	case TypeIntArray:
		size, align, err = layoutOf(ct.Pointee, defs)
		switch {
		case err != nil && !isRunTime(err):
			return 0, align, err
		case ct.SizeVar != "":
			return 0, align, runTimeError{"the size of a variable length array"}
		case ct.Len < 0:
			return 0, align, fmt.Errorf("array type has no known size")
		case err != nil:
			return 0, align, err
		}
		if size > 0 && ct.Len > math.MaxInt64/size {
			return 0, align, errTooLarge
		}
		return size * ct.Len, align, nil
	}
	if s, ok := scalarSize(ct.Kind); ok {
		return s, s, nil
	}
	return 0, 0, fmt.Errorf("type has no size")
}

// sizeofCT returns the size of a type that is known to be complete.
func sizeofCT(ct *CType, defs map[string]*StructDef) int {
	size, _, err := layoutOf(ct, defs)
	if err != nil {
		panic(layoutError{err: err})
	}
	return size
}

// alignofCT returns the alignment of ct. The bound of an array is irrelevant.
func alignofCT(ct *CType, defs map[string]*StructDef) int {
	for ct != nil && ct.Kind == TypeIntArray && ct.Align == 0 {
		ct = ct.Pointee
	}
	_, align, err := layoutOf(ct, defs)
	if err != nil && !isRunTime(err) { // an alignment is always a constant
		panic(layoutError{err: err})
	}
	return align
}

// layoutError is the panic value for an error that is found after semcheck, such
// as the size of an incomplete type. genIR adds the position.
type layoutError struct {
	pos srcPos
	err error
}

func (e layoutError) Error() string { return e.pos.prefix() + e.err.Error() + e.pos.usedIn() }

// flatCType returns the type with the given flat description.
func flatCType(t TypeKind, pointee *CType, tag string) *CType {
	switch t {
	case TypePtr, TypeFuncPtr:
		return &CType{Kind: t, Pointee: pointee}
	case TypeCharPtr:
		return ptrCType(charPtee)
	case TypeStruct:
		return structCType(tag)
	}
	return leafCType(t)
}

// elemCType returns an array's innermost element type from the flat fields.
func elemCType(elem TypeKind, pointee *CType, tag string) *CType {
	switch elem {
	case TypeVoid:
		return leafCType(TypeInt) // element type not recorded
	case TypeStruct:
		if tag == "" && pointee != nil {
			tag = pointee.Tag
		}
	}
	return flatCType(elem, pointee, tag)
}

// arrayFromFlat returns an array type from the flat fields.
func arrayFromFlat(elem TypeKind, pointee *CType, tag string, n, dim2 int) *CType {
	ct := elemCType(elem, pointee, tag)
	if dim2 > 0 {
		ct = arrayCType(ct, dim2)
	}
	return arrayCType(ct, n)
}

// typeOf returns the full type of a declaration or of a checked expression.
func typeOf(n *Node) *CType {
	if n.Type == TypeIntArray {
		if n.CT != nil {
			decl := n.Kind == KindVarDecl || n.Kind == KindParam || n.Kind == KindCompoundLit
			if decl && n.Val != n.CT.Len {
				return arrayCType(n.CT.Pointee, n.Val) // bound inferred later
			}
			return n.CT
		}
		return arrayFromFlat(n.ElemType, n.ElemPointee, n.StructTag, n.Val, n.Dim2)
	}
	ct := n.CT
	if ct == nil || ct.Kind != n.Type {
		ct = flatCType(n.Type, n.Pointee, n.StructTag)
		ct.named = n.named
	}
	if ct.Const != n.ReadOnly {
		c := *ct
		c.Const = n.ReadOnly
		ct = c.copied()
	}
	return ct
}

// fieldCType returns the full type of a struct member.
func fieldCType(f *StructField) *CType {
	if f.CT != nil {
		return f.CT
	}
	if f.Type == TypeIntArray {
		n := f.Len
		if f.IsFlexArray {
			n = -1
		}
		return arrayFromFlat(f.ElemType, f.ElemPointee, f.StructTag, n, f.Dim2)
	}
	return flatCType(f.Type, f.Pointee, f.StructTag)
}

// setType records ct as the type of expression n, including the flat fields.
// For a pointer to struct, StructTag holds the pointee's tag.
func setType(n *Node, ct *CType) TypeKind {
	n.Type, n.ReadOnly = ct.Kind, ct.Const
	n.CT, n.Pointee, n.StructTag, n.named = nil, nil, "", ct.named
	n.ElemType, n.ElemPointee, n.Dim2 = 0, nil, 0
	if ct.Align > 0 || ct.Volatile || ct.Restrict || ct.Atomic || ct.Alt || ct.said != nil || ct.Enum != "" {
		n.CT = ct // the flat fields do not have these
	}
	switch ct.Kind {
	case TypePtr:
		n.Pointee = ct.Pointee
		n.StructTag = ctypeStructTag(ct.Pointee)
	case TypeFuncPtr:
		n.Pointee = ct.valuePointee()
	case TypeStruct:
		n.StructTag = ct.Tag
	case TypeIntArray:
		n.CT = ct
		elem := ct.Pointee
		if elem.Kind == TypeIntArray {
			n.Dim2 = elem.Len
		}
		for elem.Kind == TypeIntArray {
			elem = elem.Pointee
		}
		n.ElemType = elem.Kind
		n.ElemPointee = arrayElemPtee(elem)
		n.StructTag = elem.Tag
	}
	return ct.Kind
}

// decay converts an array type to a pointer to its first element.
func decay(ct *CType) *CType {
	if ct != nil && ct.Kind == TypeIntArray {
		return ptrCType(ct.Pointee)
	}
	return ct
}

// stripArrays removes array levels from a pointee, so that a pointer to an
// array and a pointer to its element can be mixed.
func stripArrays(ct *CType) *CType {
	for ct != nil && ct.Kind == TypeIntArray {
		ct = ct.Pointee
	}
	return ct
}

func alignUp(n, a int) int {
	if a <= 1 {
		return n
	}
	return (n + a - 1) / a * a
}

// bitRun is a run of bit-fields with no other member and no ":0" in between:
// to C11 (3.14) one memory location, and what is next to it another, which a
// second thread may write at the same time. So a store into one of them must
// not write bytes of another member, not even with the value they had. The
// container of a bit-field can reach over both ends of the run:
//
//	struct { unsigned a : 5; char c; }
type bitRun struct {
	sd    *StructDef
	from  int // the byte where the run begins
	first int // the first field that may be in it
}

// end ends the run in front of the byte to, where something else begins, and
// begins the next one there.
func (r *bitRun) end(to int) {
	if r.sd.IsUnion {
		return // its members share their bytes
	}
	for i := r.first; i < len(r.sd.Fields); i++ {
		f := &r.sd.Fields[i]
		if !f.IsBitField || f.IsPackedBits { // the latter goes by bytes
			continue
		}
		f.limitStore(r.from, to)
	}
	r.from, r.first = to, len(r.sd.Fields)
}

// limitStore keeps stores into the bit-field f to the bytes [from, to) of the
// struct.
func (f *StructField) limitStore(from, to int) {
	size, _ := scalarSize(f.Type)
	from, to = max(from-f.fixedOffset, 0), min(to-f.fixedOffset, size)
	if from > 0 || to < size {
		f.StoreFrom, f.StoreTo = from, to
	}
}

// memberField returns the field for the member child, which is no bit-field, as
// it is before its place is known.
func memberField(child *Node) StructField {
	f := StructField{
		Name: child.Name, Type: child.Type, Pointee: child.Pointee,
		ElemType: child.ElemType, ElemPointee: child.ElemPointee, StructTag: child.StructTag,
		Dim2: child.Dim2, Align: child.Align, CT: typeOf(child),
	}
	if child.Type == TypeIntArray {
		f.Len = child.Val
		f.IsFlexArray = child.Val == -1 && f.CT.SizeVar == ""
	}
	return f
}

// bitAlignment applies the field's contribution to the record alignment
// and returns the boundary requested for the field itself. With #pragma
// pack, clang drops an excessive request for placement only. A zero-width
// field always closes the container at the full alignment.
func (sd *StructDef) bitAlignment(child *Node, align, pack int) int {
	own := child.Align
	switch {
	case child.BitWidth < 0:
		own = max(align, own)
	case pack > 0:
		align = limitAlign(max(align, own), pack)
		if own > pack && targetSystem.packDropsBitAlign {
			own = 0
		} else {
			own = limitAlign(own, pack)
		}
	case sd.IsPacked || child.IsPacked:
		align = 1
	}
	if child.Name != "" || tgt.facts.unnamedBits {
		sd.Align = max(sd.Align, align, own)
	}
	return own
}

// buildStructDef lays out a struct or union following AAPCS64: members at
// the alignment of their types, bit-fields packed into containers of their declared
// type without straddling one, the size rounded up to the alignment. The types
// of all members are already in defs.
func buildStructDef(n *Node, errs *[]string, defs map[string]*StructDef) *StructDef {
	ms := targetSystem.msBitfields && n.MSStruct
	sd := &StructDef{Name: n.Name, IsUnion: n.IsUnion, IsPacked: n.IsPacked, Own: n.Own, Align: 1}
	pos, bit := 0, 0 // next free bit: bit 0-7 of byte pos
	end := 0         // largest end offset
	bytes := func() int { return pos + (bit+7)/8 }
	fail := func(name string, err error) {
		*errs = append(*errs, fmt.Sprintf("member '%s' of '%s': %v", name, n.Name, err))
	}

	run := bitRun{sd: sd}
	vm := vmLayout{sd: sd, n: n}
	unitStart, unitSize, unitBits := 0, 0, 0
	unitLive, sawBits, afterZero := false, false, false
	lastUnitEnd := 0
	closeUnit := func() {
		if unitLive && !sd.IsUnion {
			lastUnitEnd = unitStart + unitSize
			pos, bit = unitStart+unitSize, 0
			end = max(end, pos)
			run.end(pos)
		}
		unitLive, unitBits = false, 0
	}
	for _, child := range n.Children {
		sd.Variable = sd.Variable || variablyModified(typeOf(child), defs)
		if vm.begun && !sd.IsUnion || sizeVarOf(typeOf(child), defs) != "" {
			if ms {
				closeUnit()
			}
			if !vm.begun {
				at, _ := vm.begin(bytes(), child, defs) // place reports the error
				run.end(at)
			}
			if err := vm.place(child, defs); err != nil {
				fail(child.Name, err)
			}
			continue
		}
		packed := sd.IsPacked || child.IsPacked
		if sd.IsUnion {
			pos, bit = 0, 0
		}

		if ms {
			if err := msMember(sd, n, child, defs, &pos, &end, &unitStart, &unitSize, &unitBits, &unitLive, &sawBits, &afterZero, &lastUnitEnd, &run, closeUnit); err != nil {
				fail(child.Name, err)
			}
			continue
		}

		if child.BitWidth != 0 {
			size, ok := scalarSize(child.Type)
			if !ok || size > 8 {
				fail(child.Name, fmt.Errorf("bit-field has a non-integer type"))
				continue
			}
			unit := size * 8
			_, align, _ := layoutOf(typeOf(child), defs)
			width := child.BitWidth
			if width > unit {
				fail(child.Name, fmt.Errorf("bit-field is wider than its type"))
				continue
			}
			// At a naturally aligned position gcc can use an integer of
			// the field's width directly, even for an aligned typedef.
			scalar := !targetSystem.overAlignedBitsFit && !packed && width >= 8 &&
				width&(width-1) == 0 && bit == 0 && pos%(width/8) == 0
			recordAlign := align
			if scalar {
				recordAlign = max(align, width/8)
			}
			own := sd.bitAlignment(child, recordAlign, n.Pack)
			if width < 0 {
				pos, bit = alignUp(bytes(), own), 0
				run.end(pos)
				end = max(end, pos)
				continue
			}
			// clang tests the original position before applying the field's
			// own alignment. gcc tests the aligned position.
			start := pos%align*8 + bit
			if own > 0 {
				pos, bit = alignUp(bytes(), own), 0
			}
			if !targetSystem.overAlignedBitsFit {
				start = pos%align*8 + bit
			}
			unpacked := n.Pack == 0 && !packed
			if unpacked && !scalar && (start+width > unit || align > size && !targetSystem.overAlignedBitsFit) {
				pos, bit = alignUp(bytes(), align), 0
			}
			f := StructField{Name: child.Name, Type: child.Type, IsBitField: true, BitWidth: width, CT: typeOf(child)}
			// An explicit alignment can put even a natural field across
			// two containers. Access it bytewise like a packed field.
			if !unpacked || align != size || pos%size*8+bit+width > unit {
				f.fixedOffset, f.BitOffset, f.IsPackedBits = pos, bit, true
			} else {
				f.fixedOffset, f.BitOffset = pos/size*size, pos%size*8+bit
			}
			bit += child.BitWidth
			pos, bit = pos+bit/8, bit%8
			end = max(end, bytes())
			if child.Name != "" {
				sd.Fields = append(sd.Fields, f)
			}
			continue
		}

		f := memberField(child)
		var size, align int
		var err error
		if f.IsFlexArray {
			if _, align, err = layoutOf(fieldCType(&f).Pointee, defs); isRunTime(err) {
				err = nil // it is the elements that have such a size
			}
		} else {
			size, align, err = layoutOf(fieldCType(&f), defs)
		}
		if err != nil {
			fail(child.Name, err)
			continue
		}
		if packed {
			align = 1
			f.IsPacked = true
		}
		if child.Align > align {
			align = child.Align
		}
		align = limitAlign(align, n.Pack)
		if align > sd.Align {
			sd.Align = align
		}
		off := alignUp(bytes(), align)
		if size > math.MaxInt64-off-max(sd.Align, n.Align)+1 { // the end is aligned, too
			fail(child.Name, errTooLarge)
			continue
		}
		f.fixedOffset, f.fixedBytes = off, size
		run.end(off)
		sd.Fields = append(sd.Fields, f)
		run = bitRun{sd: sd, from: off + size, first: len(sd.Fields)}
		pos, bit = off+size, 0
		end = max(end, pos)
	}
	if ms {
		closeUnit()
	}
	if n.Align > sd.Align {
		sd.Align = n.Align
	}
	sd.fixedSize = alignUp(end, sd.Align)
	if vm.begun {
		vm.finish(end)
		return sd
	}
	run.end(sd.fixedSize)
	if n.Transparent && len(n.Children) > 0 {
		// Its first member alone, in whose way arguments travel.
		first := *n.Children[0]
		first.IsPacked, first.Align = false, 0
		sd.Transparent = true
		tag := firstMemberTag(n.Name)
		defs[tag] = buildStructDef(&Node{Kind: KindStructDef, Name: tag, Children: []*Node{&first}, MSStruct: n.MSStruct, Pack: n.Pack}, errs, defs)
	}
	return sd
}

// structSize is the size in bytes of the struct named tag, 0 if unknown.
func structSize(tag string, structDefs map[string]*StructDef) int {
	if sd := structDefs[tag]; sd != nil {
		return sd.mustSize()
	}
	return 0
}

// msAlign is the alignment of a member that is no bit-field under the
// Microsoft layout: a type of the language is aligned to its size, so an
// aligned typedef that asked for less does not reduce it. A structure keeps
// the alignment of its own members.
func msAlign(ct *CType, defs map[string]*StructDef) (size, align int, err error) {
	size, align, err = layoutOf(ct, defs)
	inner := ct
	for inner != nil && inner.Kind == TypeIntArray {
		inner = inner.Pointee
	}
	if inner == nil || inner.Align == 0 {
		return size, align, err
	}
	_, natural, nerr := naturalLayout(inner, defs)
	if nerr != nil {
		return size, align, err
	}
	if inner.Align < natural && align < natural {
		align = natural
	}
	return size, align, err
}

// msUnitAlign is the alignment of a storage unit of a bit-field: the size of
// its type, or a stricter alignment of the member itself. An aligned typedef
// does not change it. #pragma pack limits it, but a field of width zero is
// not under that limit. packed is ignored.
func msUnitAlign(child *Node, size, pack int, zero bool) int {
	align := size
	if child.Align > align {
		align = child.Align
	}
	if !zero {
		align = limitAlign(align, pack)
	}
	return max(align, 1)
}

// msZeroAlign places a bit-field of width zero. After a non-bit-field it is
// ignored unless the member itself asks for an alignment. After a bit-field
// it aligns what follows: from the current bit if the unit has the same size,
// and from the end of the unit otherwise. #pragma pack does not limit that
// alignment, and it raises the alignment of the record. A union ignores it
// except that its size is then at least one.
func msZeroAlign(sd *StructDef, child *Node, size int,
	pos, end, unitStart, unitSize, unitBits *int, unitLive, sawBits *bool,
	lastUnitEnd *int, run *bitRun, closeUnit func()) {
	if sd.IsUnion {
		*end = max(*end, 1)
		return
	}
	if !*sawBits {
		if child.Align == 0 {
			return
		}
		sd.Align = max(sd.Align, child.Align)
		*pos = alignUp(*pos, child.Align)
		*end = max(*end, *pos)
		run.end(*pos)
		return
	}
	align := msUnitAlign(child, size, 0, true)
	sd.Align = max(sd.Align, align)
	if *unitLive && *unitSize == size {
		*lastUnitEnd = *unitStart + *unitSize
		bit := alignUp(*unitStart*8+*unitBits, align*8)
		*pos = bit / 8
		*unitLive, *unitBits = false, 0
		run.end(*pos)
	} else {
		closeUnit()
		*pos = alignUp(*pos, align)
		run.end(*pos)
	}
	*end = max(*end, *pos)
	*sawBits = false
}

// msMember places one member of a struct or union with the Microsoft layout.
func msMember(sd *StructDef, n *Node, child *Node, defs map[string]*StructDef,
	pos, end, unitStart, unitSize, unitBits *int, unitLive, sawBits, afterZero *bool,
	lastUnitEnd *int, run *bitRun, closeUnit func()) error {

	if child.BitWidth != 0 {
		size, ok := scalarSize(child.Type)
		if !ok || size > 8 {
			return fmt.Errorf("bit-field has a non-integer type")
		}
		width := child.BitWidth
		if width > size*8 {
			return fmt.Errorf("bit-field is wider than its type")
		}
		if width < 0 {
			hadBits := *sawBits
			msZeroAlign(sd, child, size, pos, end, unitStart, unitSize, unitBits, unitLive, sawBits, lastUnitEnd, run, closeUnit)
			if hadBits {
				*afterZero = true
			}
			return nil
		}
		align := msUnitAlign(child, size, n.Pack, false)
		if !sd.IsUnion {
			sd.Align = max(sd.Align, align)
		}
		// A bit-field does not raise the alignment of a union, and neither
		// does an aligned attribute of one.
		if sd.IsUnion {
			*unitStart, *unitSize, *unitBits, *unitLive = 0, size, 0, true
			*pos = 0
		} else if !*unitLive || *unitSize != size || *unitBits+width > size*8 {
			closeUnit()
			*pos = alignUp(*pos, align)
			// Under #pragma pack(1) a zero-width field can align the next
			// unit to a byte that still lies inside the previous unit.
			// Apple clang reports that aligned offset, then loads and
			// stores the next unit at the previous unit's end, and cannot
			// read the initializer it wrote. gaston places the unit at
			// that end, so the layout, the initializer, the load and the
			// store are one offset, and tinycc's packed TEST 6 dump
			// matches Apple cc. pack(2) keeps clang's layout: tinycc and
			// the Mac store dump use pack(1), and the layout test compares
			// pack(2) with clang 18.
			if n.Pack == 1 && *afterZero && *lastUnitEnd > *pos {
				*pos = *lastUnitEnd
			}
			*afterZero = false
			*unitStart, *unitSize, *unitBits, *unitLive = *pos, size, 0, true
			run.end(*pos)
			*run = bitRun{sd: sd, from: *pos, first: len(sd.Fields)}
		}
		f := StructField{Name: child.Name, Type: child.Type, IsBitField: true, BitWidth: width, CT: typeOf(child)}
		f.fixedOffset, f.BitOffset = *unitStart, *unitBits
		if *unitStart%size != 0 {
			f.IsPackedBits = true
		}
		*unitBits += width
		*sawBits = true
		*end = max(*end, *unitStart+*unitSize)
		if child.Name != "" {
			sd.Fields = append(sd.Fields, f)
		}
		return nil
	}

	if !sd.IsUnion {
		closeUnit()
	}
	*sawBits = false
	*afterZero = false
	f := memberField(child)
	var size, align int
	var err error
	if f.IsFlexArray {
		if _, align, err = msAlign(fieldCType(&f).Pointee, defs); isRunTime(err) {
			err = nil
		}
	} else {
		size, align, err = msAlign(fieldCType(&f), defs)
	}
	if err != nil {
		return err
	}
	if n.IsPacked || child.IsPacked {
		align = 1
	}
	if child.Align > align {
		align = child.Align
	}
	align = limitAlign(align, n.Pack)
	if align > sd.Align {
		sd.Align = align
	}
	off := 0
	if !sd.IsUnion {
		off = alignUp(*pos, align)
	}
	if size > math.MaxInt64-off-max(sd.Align, n.Align)+1 {
		return errTooLarge
	}
	f.fixedOffset, f.fixedBytes = off, size
	run.end(off)
	sd.Fields = append(sd.Fields, f)
	*run = bitRun{sd: sd, from: off + size, first: len(sd.Fields)}
	if !sd.IsUnion {
		*pos = off + size
	}
	*end = max(*end, off+size)
	return nil
}
