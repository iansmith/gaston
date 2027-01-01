package main

import (
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
)

// debugtypes.go: the types and the variables in the debug information, for -g.
//
// A type is written when a variable, a parameter or a function has it, and
// once, whatever number of CTypes mean it: each entry has a key that is made of
// what the type is. Struct and union types are told apart by their tags, as
// everywhere in gaston, so one that refers to itself has its entry before its
// members. The type of an array whose length the running program computes
// refers to a variable in the frame of a function, and is an entry in that
// function.
//
// Every variable has one place for as long as its block lasts: gaston keeps
// none in a register. Two blocks may use the same storage for theirs
// (frameshare.go), and then a debugger shows each in its own block only.

// ── what the parser says ────────────────────────────────────────────────────

// typedefName is a typedef name, and the type that it was declared for.
type typedefName struct {
	name string
	of   *CType
}

// byName is the type ct as the typedef name names it.
func (ct *CType) byName(name string) *CType {
	c := *ct
	c.named = &typedefName{name, ct}
	return c.copied()
}

// means reports whether ct is still the type of the name, with more
// qualifiers perhaps.
func (t *typedefName) means(ct *CType) bool {
	of := t.of
	return of.quals()&^ct.quals() == 0 && of.Kind == ct.Kind && of.Tag == ct.Tag && of.Enum == ct.Enum && of.Alt == ct.Alt &&
		of.Len == ct.Len && of.SizeVar == ct.SizeVar && of.IsFuncType == ct.IsFuncType && of.Fn == ct.Fn && of.Pointee == ct.Pointee
}

// sourceTypes is what the parser notes of types for the debug information.
type sourceTypes struct {
	enums  map[string][]*Node // the constants, by CType.Enum
	own    []*CType           // the enums that the file itself defines, and not a header
	unions map[string]bool    // the tags that are declared with "union"
}

// noteEnum notes the constants of the enum ct. own says that the definition is
// in the file that is compiled.
func (s *sourceTypes) noteEnum(ct *CType, constants []*Node, own bool) {
	if !debugInfo {
		return
	}
	if s.enums == nil {
		s.enums = map[string][]*Node{}
	}
	s.enums[ct.Enum] = constants
	if own {
		s.own = append(s.own, ct)
	}
}

func (s *sourceTypes) noteUnion(tag string) {
	if s.unions == nil {
		s.unions = map[string]bool{}
	}
	s.unions[tag] = true
}

// ── the variables of a function ─────────────────────────────────────────────

// debugVar is a variable or a parameter of the program.
type debugVar struct {
	made string // the compiler's name for it
	ct   *CType
	decl linePos

	// Of a variable with static storage: its entry in IRProgram.Globals, nil
	// for one in the frame. local is true if a block declares it.
	global *IRGlobal
	local  bool

	// Of one in the frame: where it is, from X29 on, and whether its address
	// is there instead. placed is false if it has no place.
	off       int
	byAddress bool
	placed    bool
}

// debugBlock is a block of a function with the variables that it declares. The
// numbers are those of quads, and of instructions once the code is generated.
type debugBlock struct {
	vars       []*debugVar
	blocks     []*debugBlock
	from, to   int
	start, end int
}

// openBlock begins a block at the quad with the number at, and closeBlock ends
// the innermost one.
func (d *funcDebug) openBlock(at int) {
	if d != nil {
		b := &debugBlock{from: at}
		outer := d.open[len(d.open)-1]
		outer.blocks = append(outer.blocks, b)
		d.open = append(d.open, b)
	}
}

func (d *funcDebug) closeBlock(at int) {
	if d == nil {
		return
	}
	b := d.open[len(d.open)-1]
	d.open = d.open[:len(d.open)-1]
	if b.to = at; len(b.vars) == 0 {
		// The blocks in it take its place.
		outer := d.open[len(d.open)-1]
		outer.blocks = append(outer.blocks[:len(outer.blocks)-1], b.blocks...)
	}
}

// declare adds a variable to the innermost block.
func (d *funcDebug) declare(v *debugVar) {
	b := d.open[len(d.open)-1]
	b.vars = append(b.vars, v)
}

// declareLocal notes the variable n, which is in the frame, unless it is one of
// the compiler's own.
func (g *irGen) declareLocal(n *Node, ct *CType) {
	if d := g.fn.Debug; d != nil && !strings.HasPrefix(n.Name, "#") {
		for _, p := range d.params {
			if p.made == oldArgPrefix+n.Name {
				// A parameter of an old-style definition in its declared
				// type: it is that one's place that the program uses.
				*p = *g.frameVar(n, ct)
				return
			}
		}
		d.declare(g.frameVar(n, ct))
	}
}

// enterBody notes, behind the declaration n, that the function still gets its
// parameters there: a debugger that stops for it goes on to the next quad.
func (g *irGen) enterBody(n *Node) {
	if d := g.fn.Debug; d != nil && len(n.Children) > 0 && n.Children[0].Kind == KindVar && n.Children[0].Name == oldArgPrefix+n.Name {
		d.entry = len(g.fn.Quads)
	}
}

func (g *irGen) frameVar(n *Node, ct *CType) *debugVar {
	return &debugVar{made: n.Name, ct: ct, decl: lineOf(n.Pos), local: true, byAddress: sizeVarOf(ct, g.prog.StructDefs) != ""}
}

// eachBlock calls f for b and the blocks in it.
func (b *debugBlock) each(f func(*debugBlock)) {
	f(b)
	for _, in := range b.blocks {
		in.each(f)
	}
}

// placeVars says where the variables of the function are whose code has just
// been generated.
func (g *elfGen) placeVars() {
	d := g.fn.Debug
	if d == nil {
		return
	}
	at := func(quad int) int {
		if quad < len(g.quadAt) {
			return g.quadAt[quad]
		}
		return len(g.cb.instrs)
	}
	place := func(v *debugVar) { v.off, v.placed = g.fr.offsets[v.made] }
	for _, p := range d.params {
		place(p)
	}
	d.body.each(func(b *debugBlock) {
		b.start, b.end = at(b.from), at(b.to)
		for _, v := range b.vars {
			if v.global == nil {
				place(v)
			}
		}
	})
	d.sizes = map[string]int{}
	for i := range g.fn.Locals {
		if name := g.fn.Locals[i].Name; strings.HasPrefix(name, sizeVarPrefix) {
			d.sizes[name] = g.fr.offsets[name]
		}
	}
}

// ── types ───────────────────────────────────────────────────────────────────

// debugType is the entry of a type; that of void is nil.
type debugType struct {
	*die
	id    int  // for the keys of the types that are made of it
	local bool // it belongs to the function that is being written
}

// typeTable are the types that have an entry.
type typeTable struct {
	byKey map[string]*debugType
	byCT  map[*CType]*debugType // the same, found sooner
}

func newTypeTable() typeTable {
	return typeTable{map[string]*debugType{}, map[*CType]*debugType{}}
}

// debugTypes are the types of a file while they are written.
type debugTypes struct {
	unit     *unitDebug
	defs     map[string]*StructDef
	cu       *die
	all      typeTable
	n        int
	inStruct int // in the members of a struct, which belong to no function

	// Of the function that is being written.
	fn    *funcDebug
	fnDie *die
	local typeTable
	vlas  int
}

func (t *debugTypes) beginFunc(fn *funcDebug, d *die) {
	t.fn, t.fnDie, t.vlas = fn, d, 0
	if len(t.local.byKey)+len(t.local.byCT) > 0 || t.local.byKey == nil {
		t.local = newTypeTable()
	}
}

func (t *debugTypes) endFunc() { t.fn, t.fnDie = nil, nil }

// ref adds a reference to the type ct; none means void.
func (t *debugTypes) ref(d *die, ct *CType) { d.typ(t.of(ct)) }

func (d *die) typ(to *debugType) {
	if to != nil {
		d.attrs = append(d.attrs, dieAttr{attr: dwAtType, form: dwFormRef4, die: to.die})
	}
}

// of returns the entry for ct.
func (t *debugTypes) of(ct *CType) *debugType {
	if ct == nil {
		return nil
	}
	if d, ok := t.all.byCT[ct]; ok {
		return d
	}
	if d, ok := t.local.byCT[ct]; ok && t.fn != nil {
		return d
	}
	d := t.find(ct)
	if d != nil && d.local {
		t.local.byCT[ct] = d
	} else if t.inStruct == 0 {
		t.all.byCT[ct] = d
	}
	return d
}

// entry returns the type with the key. If it is new fill gives it its
// attributes; it may ask for the same type again.
func (t *debugTypes) entry(key string, tag uint64, local bool, fill func(d *debugType)) *debugType {
	table, parent := &t.all, t.cu
	if local {
		table, parent = &t.local, t.fnDie
	}
	if d := table.byKey[key]; d != nil {
		return d
	}
	t.n++
	d := &debugType{die: parent.child(tag), id: t.n, local: local}
	table.byKey[key] = d
	fill(d)
	return d
}

// made returns the type that tag makes of another: a pointer to it, its const
// version, its name.
func (t *debugTypes) made(tag uint64, name string, of *debugType, fill func(d *debugType)) *debugType {
	return t.entry(fmt.Sprint(tag, " ", of.number(), " ", name), tag, of.isLocal(), func(d *debugType) {
		if name != "" {
			d.string(dwAtName, name)
		}
		if fill != nil {
			fill(d)
		}
		d.typ(of)
	})
}

func (d *debugType) number() int {
	if d == nil {
		return 0
	}
	return d.id
}

func (d *debugType) isLocal() bool { return d != nil && d.local }

// find makes the entry for ct: its qualifiers, its typedef name or what it is.
func (t *debugTypes) find(ct *CType) *debugType {
	quals := ct.quals()
	var d *debugType
	if name := ct.named; name != nil && name.means(ct) {
		quals &^= name.of.quals()
		d = t.made(dwTagTypedef, name.name, t.of(name.of), nil)
	} else {
		d = t.plain(ct)
	}
	for _, q := range []struct {
		qual qualifiers
		tag  uint64
	}{{qualAtomic, dwTagAtomicType}, {qualRestrict, dwTagRestrictType}, {qualVolatile, dwTagVolatileType}, {qualConst, dwTagConstType}} {
		if quals&q.qual != 0 {
			d = t.made(q.tag, "", d, nil)
		}
	}
	return d
}

// plain makes the entry for ct without its qualifiers and its name.
func (t *debugTypes) plain(ct *CType) *debugType {
	switch {
	case ct.IsFuncType:
		return t.function(ct.Fn)
	case ct.Enum != "":
		return t.enum(ct)
	case isNullptrT(ct):
		return t.entry("nullptr_t", dwTagUnspecifiedType, false, func(d *debugType) { d.string(dwAtName, "typeof (nullptr)") })
	case isPtrType(ct.Kind):
		to := ct.Pointee
		if ct.Kind == TypeCharPtr {
			to = charPtee
		}
		return t.made(dwTagPointerType, "", t.of(to), func(d *debugType) { d.num(dwAtByteSize, dwFormData1, 8) })
	case ct.Kind == TypeIntArray:
		return t.array(ct)
	case ct.Kind == TypeStruct:
		return t.structure(ct.Tag)
	}
	return t.base(ct)
}

// base makes the entry for an arithmetic type, nil for void.
func (t *debugTypes) base(ct *CType) *debugType {
	size, ok := scalarSize(ct.Kind)
	if !ok {
		return nil
	}
	encoding := uint64(dwATESigned)
	switch {
	case ct.Kind == TypeBool:
		encoding = dwATEBoolean
	case isFPType(ct.Kind) || ct.Kind == TypeQuad:
		encoding = dwATEFloat
	case size == 1 && isSignedMem(ct.Kind):
		encoding = dwATESignedChar
	case size == 1:
		encoding = dwATEUnsignedChar
	case isUnsignedType(ct.Kind) || ct.Kind == TypeUint128:
		encoding = dwATEUnsigned
	}
	if ct.Kind == TypeLongDouble {
		size = 8 // the rest of its 16 bytes is not part of the value
	}
	name := gccArithName(&CType{Kind: ct.Kind, Alt: ct.Alt}, 0)
	return t.entry("base "+name, dwTagBaseType, false, func(d *debugType) {
		d.num(dwAtByteSize, dwFormData1, uint64(size))
		d.num(dwAtEncoding, dwFormData1, encoding)
		d.string(dwAtName, name)
	})
}

// function makes the entry for the type of a function.
func (t *debugTypes) function(fn *FuncType) *debugType {
	if fn == nil {
		fn = &FuncType{NoProto: true}
	}
	ret := t.of(fn.Ret)
	local := ret.isLocal()
	key := fmt.Sprint("function ", ret.number(), fn.NoProto, fn.Variadic)
	params := make([]*debugType, len(fn.Params))
	for i, p := range fn.Params {
		params[i] = t.of(p)
		local = local || params[i].isLocal()
		key += fmt.Sprint(" ", params[i].number())
	}
	return t.entry(key, dwTagSubroutineType, local, func(d *debugType) {
		if !fn.NoProto {
			d.flag(dwAtPrototyped)
		}
		d.typ(ret)
		for _, p := range params {
			d.child(dwTagFormalParameter).typ(p)
		}
		if fn.Variadic {
			d.child(dwTagUnspecifiedParameters)
		}
	})
}

// array makes the entry for an array type. It has all the dimensions up to one
// that is a typedef name: lldb does not find the length of an array of variable
// length in another entry.
func (t *debugTypes) array(ct *CType) *debugType {
	dims, last := []*CType{ct}, ct
	stride := stripArrays(ct).Kind == TypeLongDouble // the entry of it has 8 of the 16 bytes
	for !stride && last.Pointee != nil && last.Pointee.Kind == TypeIntArray && last.Pointee.named == nil {
		last = last.Pointee
		dims = append(dims, last)
	}
	elem := t.of(last.Pointee)
	key, local := fmt.Sprint("array ", elem.number()), elem.isLocal()
	counts := make([]*die, len(dims))
	for i, dim := range dims {
		key += fmt.Sprint(" ", dim.Len, dim.SizeVar)
		if dim.SizeVar != "" {
			counts[i] = t.vlaCount(dim)
			local = local || counts[i] != nil
		}
	}
	return t.entry(key, dwTagArrayType, local, func(d *debugType) {
		if size, _, err := layoutOf(ct.Pointee, t.defs); stride && err == nil {
			d.num(dwAtByteStride, dwFormUdata, uint64(size))
		}
		d.typ(elem)
		for i, dim := range dims {
			t.subrange(d.die, dim.Len, counts[i])
		}
	})
}

// subrange gives an array its length: n or, if that is not known, what the
// variable count says.
func (t *debugTypes) subrange(array *die, n int, count *die) {
	index := t.base(&CType{Kind: TypeUnsignedLong})
	r := array.child(dwTagSubrangeType)
	r.typ(index)
	if n >= 0 {
		r.num(dwAtCount, dwFormUdata, uint64(n))
	} else if count != nil {
		r.attrs = append(r.attrs, dieAttr{attr: dwAtCount, form: dwFormRef4, die: count})
	}
}

// vlaCount makes a variable with the number of elements that the variable
// length array type ct has, as clang does, nil if that cannot be said. It is
// computed from the sizes in bytes of the array and of an element.
func (t *debugTypes) vlaCount(ct *CType) *die {
	if t.fn == nil || t.inStruct > 0 {
		return nil
	}
	size, ok := t.fn.sizes[ct.SizeVar]
	if !ok {
		return nil
	}
	expr := append(dwFrameVar(size), dwOpDeref)
	if name := sizeVarOf(ct.Pointee, t.defs); name != "" {
		elem, ok := t.fn.sizes[name]
		if !ok {
			return nil
		}
		expr = append(append(expr, dwFrameVar(elem)...), dwOpDeref)
	} else {
		size, _, err := layoutOf(ct.Pointee, t.defs)
		if err != nil || size == 0 {
			return nil
		}
		expr = binary.AppendUvarint(append(expr, dwOpConstu), uint64(size))
	}
	v := t.fnDie.child(dwTagVariable)
	v.string(dwAtName, fmt.Sprint("__vla_expr", t.vlas)) // lldb looks for the name
	t.vlas++
	v.typ(t.base(&CType{Kind: TypeUnsignedLong}))
	v.flag(dwAtArtificial)
	v.expr(append(expr, dwOpDiv, dwOpStackValue), debugPlace{}, 0)
	return v
}

// dwFrameVar is the expression for the place off bytes from X29.
func dwFrameVar(off int) []byte { return append([]byte{dwOpFbreg}, asmLEB(int64(off), true, 0)...) }

// structure makes the entry for a struct or union, a vector or a complex type.
func (t *debugTypes) structure(tag string) *debugType {
	if v := vectorOf(tag); v != nil {
		elem := t.of(v.elem)
		return t.entry("vector "+tag, dwTagArrayType, false, func(d *debugType) {
			d.flag(dwAtGNUVector)
			d.typ(elem)
			t.subrange(d.die, v.n, nil)
		})
	}
	name := writtenTag(tag)
	if part := complexPart(tag); part != nil {
		name = "complex " + gccArithName(part, 0) // as gcc has it
		if size := memSize(part.Kind); isFPType(part.Kind) && part.Kind != TypeLongDouble || part.Kind == TypeQuad {
			return t.entry("base "+name, dwTagBaseType, false, func(d *debugType) {
				d.num(dwAtByteSize, dwFormData1, uint64(2*size))
				d.num(dwAtEncoding, dwFormData1, dwATEComplexFloat)
				d.string(dwAtName, name)
			})
		}
	}
	def := t.defs[tag]
	kind := uint64(dwTagStructureType)
	if def != nil && def.IsUnion || def == nil && t.unit.types.unions[name] {
		kind = dwTagUnionType
	}
	return t.entry("struct "+tag, kind, false, func(d *debugType) {
		if !strings.HasPrefix(tag, anonTag) {
			d.string(dwAtName, name)
		}
		if def == nil || def.SizeVar != "" {
			d.flag(dwAtDeclaration) // not complete, or only the running program knows its size
			return
		}
		d.num(dwAtByteSize, dwFormUdata, uint64(def.mustSize()))
		t.inStruct++
		defer func() { t.inStruct-- }()
		for i := range def.Fields {
			f := &def.Fields[i]
			m := d.child(dwTagMember)
			if f.Name != "" {
				m.string(dwAtName, f.Name)
			}
			t.ref(m, fieldCType(f))
			if off := f.mustOffset(); f.IsBitField {
				m.num(dwAtBitSize, dwFormUdata, uint64(f.BitWidth))
				m.num(dwAtDataBitOffset, dwFormUdata, uint64(off*8+f.BitOffset))
			} else if !def.IsUnion {
				m.num(dwAtDataMemberLocation, dwFormUdata, uint64(off))
			}
		}
	})
}

// enum makes the entry for an enumerated type.
func (t *debugTypes) enum(ct *CType) *debugType {
	return t.entry("enum "+ct.Enum, dwTagEnumerationType, false, func(d *debugType) {
		if !strings.HasPrefix(ct.Enum, anonTag) {
			d.string(dwAtName, writtenTag(ct.Enum))
		}
		size, ok := scalarSize(ct.Kind)
		if !ok {
			d.flag(dwAtDeclaration)
			return
		}
		d.num(dwAtByteSize, dwFormData1, uint64(size))
		d.typ(t.base(&CType{Kind: ct.Kind, Alt: ct.Alt}))
		for _, c := range t.unit.types.enums[ct.Enum] {
			form := uint64(dwFormUdata)
			if isSignedMem(c.Type) {
				form = dwFormSdata
			}
			e := d.child(dwTagEnumerator)
			e.string(dwAtName, c.Name)
			e.num(dwAtConstValue, form, uint64(c.Val))
		}
	})
}

// ── variables ───────────────────────────────────────────────────────────────

// expr adds the place of a variable; the 8 bytes at the distance at in it are
// the address to, if that is one.
func (d *die) expr(expr []byte, to debugPlace, at int) {
	d.attrs = append(d.attrs, dieAttr{attr: dwAtLocation, form: dwFormExprloc, expr: expr, to: to, num: uint64(at)})
}

// variable adds the entry of a variable or a parameter.
func (w *debugWriter) variable(parent *die, tag uint64, v *debugVar) {
	d := parent.child(tag)
	if v.made != "" {
		d.string(dwAtName, writtenName(v.made))
	}
	if v.decl.line > 0 {
		d.num(dwAtDeclFile, dwFormUdata, w.file(v.decl.file))
		d.num(dwAtDeclLine, dwFormUdata, uint64(v.decl.line))
	}
	w.types.ref(d, v.ct)
	switch g := v.global; {
	case g != nil:
		if !v.local && !g.IsStatic {
			d.flag(dwAtExternal)
		}
		// If an asm label gave it another symbol, that is not said: gdb would
		// not know it by its name.
		if g.IsExtern {
			d.flag(dwAtDeclaration)
			return
		}
		addr := make([]byte, 8)
		switch {
		case !g.IsThread:
			d.expr(append([]byte{dwOpAddr}, addr...), debugPlace{symbol: g.Name}, 1)
		case targetSystem.format == formatMachO:
			// The address is that of its descriptor.
			d.expr(append(append([]byte{dwOpConst8u}, addr...), dwOpFormTLSAddress), debugPlace{symbol: g.Name}, 1)
		}
		// On Linux for AArch64 no relocation is for the place of a
		// thread-local variable in its module, so gcc and clang say nothing.
	case v.placed:
		expr := dwFrameVar(v.off)
		if v.byAddress {
			expr = append(expr, dwOpDeref)
		}
		d.expr(expr, debugPlace{}, 0)
	}
}

// globals adds the variables of file scope: those that the file defines, and
// of the others those that its code uses.
func (w *debugWriter) globals(cu *die, globals []IRGlobal, codes []*codeBuilder) {
	for i := range globals {
		g := &globals[i]
		v := g.Debug
		if v == nil {
			continue
		}
		v.global = g
		if v.local || g.IsExtern && !slices.ContainsFunc(codes, func(cb *codeBuilder) bool { return cb.addrUsed[g.Name] }) {
			continue
		}
		w.variable(cu, dwTagVariable, v)
	}
}

// block adds the variables of a block, and the blocks in it.
func (w *debugWriter) block(d *die, sec int, b *debugBlock) {
	for _, v := range b.vars {
		w.variable(d, dwTagVariable, v)
	}
	for _, in := range b.blocks {
		if in.start == in.end {
			continue // without code: a debugger never stops there
		}
		c := d.child(dwTagLexicalBlock)
		c.place(dwAtLowPC, dwFormAddr, debugPlace{code: sec, off: uint64(in.start) * 4})
		c.num(dwAtHighPC, dwFormData4, uint64(in.end-in.start)*4)
		w.block(c, sec, in)
	}
}
