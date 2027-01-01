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
// members.
//
// A type that is declared in a function has its entry in the block that uses
// it, as its name and the constants of an enum mean something else outside. Of
// two blocks beside each other each has one. The type of an array whose length
// the running program computes is in the block too, since it refers to a
// variable in the frame of the function.
//
// Every variable has one place for as long as its block lasts: gaston keeps
// none in a register. Two blocks may use the same storage for theirs
// (frameshare.go), and then a debugger shows each in its own block only.

// ── what the parser says ────────────────────────────────────────────────────

// typedefName is a typedef name, and the type that it was declared for.
type typedefName struct {
	name  string
	of    *CType
	local bool // a function declares it
}

// byName is the type ct as the typedef name names it, with -g.
func (ct *CType) byName(name string, local bool) *CType {
	if !debugInfo {
		return ct
	}
	c := *ct
	c.named = &typedefName{name, ct, local}
	return c.copied()
}

// named returns found, which takes the place of ct with a typeof in it, by the
// typedef name that ct had. The qualifiers that are not those of the name are
// quals.
func (name *typedefName) named(found *CType, quals qualifiers) *CType {
	of := *found
	if of.Kind != TypeIntArray {
		of.setQuals(of.quals() &^ quals)
	}
	c := *found
	c.named = &typedefName{name.name, of.copied(), name.local}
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
	locals map[string]bool    // the made-up tags of types without one that a function defines
	blocks []*blockNotes      // of the blocks that are open, innermost last
}

// blockNotes is what the debug information says of a block and no other part of
// the compiler asks for: it is beside the statements of the block and not among
// them, as they are the same with -g and without.
type blockNotes struct {
	enums   []*CType // that it defines
	externs []*Node  // its extern declarations, which blockscope.go takes out of it
}

func (n *Node) notes() *blockNotes {
	if n.Notes == nil {
		n.Notes = &blockNotes{}
	}
	return n.Notes
}

// isLocal reports whether the struct, union or enum with the tag is declared in
// a function.
func (s *sourceTypes) isLocal(tag string) bool { return s.locals[tag] || writtenName(tag) != tag }

func (s *sourceTypes) noteLocal(tag string) {
	if !debugInfo {
		return
	}
	if s.locals == nil {
		s.locals = map[string]bool{}
	}
	s.locals[tag] = true
}

// enumInMode begins what the name of an enum with a mode attribute has behind
// that of the enum (declaredMode).
const enumInMode = " in a mode of "

// noteEnum notes the constants of the enum ct, whose definition the parser has
// read.
func (l *lexer) noteEnum(ct *CType, constants []*Node) {
	if !debugInfo {
		return
	}
	s, own := &l.sourceTypes, l.tokPos.file == l.mainFile
	if s.enums == nil {
		s.enums = map[string][]*Node{}
	}
	s.enums[ct.Enum] = constants
	switch {
	case !own:
	case !s.isLocal(ct.Enum):
		s.own = append(s.own, ct)
	case len(s.blocks) > 0: // else it is in a prototype of the file
		b := &s.blocks[len(s.blocks)-1]
		if *b == nil {
			*b = &blockNotes{}
		}
		(*b).enums = append((*b).enums, ct)
	}
}

func (s *sourceTypes) noteUnion(tag string) {
	if !debugInfo {
		return
	}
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

	// Of a variable with static storage: its entry in IRProgram.Globals, and
	// whether a block declares it. Both are of no use for one in the frame.
	// other says that a block declares it with "extern", and this is not the
	// variable itself. alias says that the file makes it another name of one
	// (alias.go), which for the code generator is an external one.
	global *IRGlobal
	local  bool
	other  bool
	alias  bool

	// Of one in the frame: where it is, from X29 on, and whether its address
	// is there instead. placed is false if it has no place.
	off       int
	byAddress bool
	placed    bool
}

// debugBlock is a block of a function with what it declares. The numbers are
// those of quads, and of instructions once the code is generated.
type debugBlock struct {
	enums      []*CType // for their constants
	tags       []string // of the structs and unions that it defines
	vars       []*debugVar
	nested     []string // the functions in it, by the compiler's names
	blocks     []*debugBlock
	from, to   int
	start, end int
}

// openBlock begins a block at the next quad, and closeBlock ends the innermost
// one there.
func (g *irGen) openBlock() {
	if d := g.fn.Debug; d != nil {
		b := &debugBlock{from: len(g.fn.Quads)}
		outer := d.open[len(d.open)-1]
		outer.blocks = append(outer.blocks, b)
		d.open = append(d.open, b)
	}
}

func (g *irGen) closeBlock() {
	d := g.fn.Debug
	if d == nil {
		return
	}
	b := d.open[len(d.open)-1]
	d.open = d.open[:len(d.open)-1]
	if b.to = len(g.fn.Quads); len(b.enums)+len(b.tags)+len(b.vars)+len(b.nested) == 0 {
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

// noteDecl notes the declaration n in a block, which has no code.
func (g *irGen) noteDecl(n *Node) {
	d := g.fn.Debug
	if d == nil {
		return
	}
	b := d.open[len(d.open)-1]
	switch {
	case n.Kind == KindStructDef:
		b.tags = append(b.tags, n.Name)
	case n.Nest != nil:
		b.nested = append(b.nested, n.Name)
	}
}

// noteBlock notes what the Notes of the block n say in the innermost block.
func (g *irGen) noteBlock(n *Node) {
	d := g.fn.Debug
	if d == nil || n.Notes == nil {
		return
	}
	b := d.open[len(d.open)-1]
	b.enums = append(b.enums, n.Notes.enums...)
	for _, v := range n.Notes.externs {
		b.vars = append(b.vars, &debugVar{made: v.Name, ct: typeOf(v), decl: lineOf(v.Pos), other: true})
	}
}

// declareLocal notes the variable n, which is in the frame, unless it is one of
// the compiler's own.
func (g *irGen) declareLocal(n *Node, ct *CType) {
	if d := g.fn.Debug; d != nil && !strings.HasPrefix(n.Name, "#") {
		if arg := arrivesAs(n); arg != "" {
			// It is the place in the declared type that the program uses.
			i := slices.IndexFunc(d.params, func(p *debugVar) bool { return p.made == arg })
			d.params[i] = g.frameVar(n, ct)
			return
		}
		d.declare(g.frameVar(n, ct))
	}
}

// enterBody notes, behind the declaration n, that the function still gets its
// parameters there: a debugger that stops for it goes on to the next quad.
func (g *irGen) enterBody(n *Node) {
	if d := g.fn.Debug; d != nil && arrivesAs(n) != "" {
		d.entry = len(g.fn.Quads)
	}
}

func (g *irGen) frameVar(n *Node, ct *CType) *debugVar {
	return &debugVar{made: n.Name, ct: ct, decl: lineOf(n.Pos), byAddress: sizeVarOf(ct, g.prog.StructDefs) != ""}
}

// each calls f for b and the blocks in it.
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
			place(v) // one with static storage has no place here
		}
	})
	d.sizes = map[string]int{}
	for i := range g.fn.Locals {
		if name := g.fn.Locals[i].Name; strings.HasPrefix(name, sizeVarPrefix) {
			d.sizes[name] = g.fr.offsets[name]
		}
	}
	d.chain, d.chained = g.fr.offsets[nestChain]
}

// ── types ───────────────────────────────────────────────────────────────────

// debugType is the entry of a type; that of void is nil.
type debugType struct {
	*die
	id int // for the keys of the types that are made of it
	typePlace
}

// typePlace is where a type belongs: in the scope with the number level in
// debugTypes.scopes. If the length of an array in it is in the frame of a
// function, that is frame, and a function in that one has a type of its own.
type typePlace struct {
	level int
	frame *funcDebug
}

// with is the place of what is made of a type at p and one at q.
func (p typePlace) with(q typePlace) typePlace {
	p.level = max(p.level, q.level)
	if q.frame != nil {
		p.frame = q.frame
	}
	return p
}

// typeScope are the types that have an entry in the entry in: that of the file,
// of a function or of a block.
type typeScope struct {
	in    *die
	byKey map[string]*debugType
	byCT  map[*CType]*debugType // the same, found sooner

	// What the block declares, nil for the file: the tags of the structs and
	// unions that it defines, and the names of variables and constants.
	tags, names map[string]bool
}

// debugTypes are the types of a file while they are written.
type debugTypes struct {
	unit   *unitDebug
	defs   map[string]*StructDef
	n      int
	scopes []typeScope // from the file inwards

	// Of the function that is being written.
	fn   *funcDebug
	vlas int
}

// open begins the scope whose entry is d, and close ends it. The scope is that
// of the block b, with the parameters params of a function.
func (t *debugTypes) open(d *die, b *debugBlock, params []*debugVar) {
	s := typeScope{in: d, byKey: map[string]*debugType{}, byCT: map[*CType]*debugType{}}
	if b != nil {
		s.tags, s.names = map[string]bool{}, map[string]bool{}
		for _, tag := range b.tags {
			s.tags[tag] = true
		}
		for _, vars := range [][]*debugVar{params, b.vars} {
			for _, v := range vars {
				s.names[writtenName(v.made)] = s.names[writtenName(v.made)] || !v.other
			}
		}
		for _, ct := range b.enums {
			for _, c := range t.unit.types.enums[ct.Enum] {
				s.names[c.Name] = true
			}
		}
	}
	t.scopes = append(t.scopes, s)
}

// hides reports whether a function or a block around the place declares name.
func (t *debugTypes) hides(name string) bool {
	return slices.ContainsFunc(t.scopes, func(s typeScope) bool { return s.names[name] })
}

func (t *debugTypes) close() { t.scopes = t.scopes[:len(t.scopes)-1] }

// here is the level of the innermost scope.
func (t *debugTypes) here() int { return len(t.scopes) - 1 }

// placeOf is the place of a new type, which a function declares if local.
func (t *debugTypes) placeOf(local bool) (p typePlace) {
	if local {
		p.level = t.here()
	}
	return p
}

// placeOfTag is that of the struct, union or enum with the tag: the block that
// defines it, or the one that uses it if none around does.
func (t *debugTypes) placeOfTag(tag string) typePlace {
	for i := range t.scopes {
		if t.scopes[i].tags[tag] {
			return typePlace{level: i}
		}
	}
	return t.placeOf(t.unit.types.isLocal(tag))
}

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
	for i := range t.scopes {
		if d, ok := t.scopes[i].byCT[ct]; ok && t.valid(d) {
			return d
		}
	}
	d := t.find(ct)
	t.scopes[d.belongs().level].byCT[ct] = d
	return d
}

// valid reports whether d means in the current function what it says.
func (t *debugTypes) valid(d *debugType) bool { return d == nil || d.frame == nil || d.frame == t.fn }

// entry returns the type with the key. If it is new it belongs to place, and
// fill gives it its attributes; it may ask for the same type again.
func (t *debugTypes) entry(key string, tag uint64, place typePlace, fill func(d *debugType)) *debugType {
	for i := range t.scopes[:place.level+1] {
		if d := t.scopes[i].byKey[key]; d != nil && t.valid(d) {
			return d
		}
	}
	t.n++
	scope := &t.scopes[place.level]
	d := &debugType{die: scope.in.child(tag), id: t.n, typePlace: place}
	scope.byKey[key] = d
	// What it is made of is not in a block inside.
	all := t.scopes
	t.scopes = all[:place.level+1]
	fill(d)
	t.scopes = all
	return d
}

// made returns the type that tag makes of another: a pointer to it, its const
// version.
func (t *debugTypes) made(tag uint64, of *debugType, fill func(d *debugType)) *debugType {
	return t.entry(fmt.Sprint(tag, " ", of.number()), tag, of.belongs(), func(d *debugType) {
		if fill != nil {
			fill(d)
		}
		d.typ(of)
	})
}

// typedef returns the type of by its name.
func (t *debugTypes) typedef(name *typedefName, of *debugType) *debugType {
	key := fmt.Sprint("typedef ", of.number(), " ", name.name)
	return t.entry(key, dwTagTypedef, of.belongs().with(t.placeOf(name.local)), func(d *debugType) {
		d.string(dwAtName, name.name)
		d.typ(of)
	})
}

func (d *debugType) number() int {
	if d == nil {
		return 0
	}
	return d.id
}

func (d *debugType) belongs() typePlace {
	if d == nil {
		return typePlace{}
	}
	return d.typePlace
}

// find makes the entry for ct: its qualifiers, its typedef name or what it is.
func (t *debugTypes) find(ct *CType) *debugType {
	quals := ct.quals()
	var d *debugType
	if name := ct.named; name != nil && name.means(ct) {
		quals &^= name.of.quals()
		d = t.typedef(name, t.of(name.of))
	} else {
		d = t.plain(ct)
	}
	for _, q := range []struct {
		qual qualifiers
		tag  uint64
	}{{qualAtomic, dwTagAtomicType}, {qualRestrict, dwTagRestrictType}, {qualVolatile, dwTagVolatileType}, {qualConst, dwTagConstType}} {
		if quals&q.qual != 0 {
			d = t.made(q.tag, d, nil)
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
		return t.entry("nullptr_t", dwTagUnspecifiedType, typePlace{}, func(d *debugType) { d.string(dwAtName, "typeof (nullptr)") })
	case isPtrType(ct.Kind):
		return t.made(dwTagPointerType, t.of(pointeeOf(ct)), func(d *debugType) { d.num(dwAtByteSize, dwFormData1, 8) })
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
	case isFPType(ct.Kind):
		encoding = dwATEFloat
	case size == 1 && isSignedMem(ct.Kind):
		encoding = dwATESignedChar
	case size == 1:
		encoding = dwATEUnsignedChar
	case isUnsignedType(ct.Kind):
		encoding = dwATEUnsigned
	}
	if ct.Kind == TypeLongDouble {
		size = 8 // the rest of its 16 bytes is not part of the value
	}
	key := [3]byte{'b', byte(ct.Kind)}
	if ct.Alt {
		key[2] = 1
	}
	return t.baseEntry(string(key[:]), size, encoding, func() string { return gccArithName(&CType{Kind: ct.Kind, Alt: ct.Alt}, 0) })
}

// baseEntry makes the entry for a type that is made of no other. It asks for
// the name once.
func (t *debugTypes) baseEntry(key string, size int, encoding uint64, name func() string) *debugType {
	return t.entry(key, dwTagBaseType, typePlace{}, func(d *debugType) {
		d.num(dwAtByteSize, dwFormData1, uint64(size))
		d.num(dwAtEncoding, dwFormData1, encoding)
		d.string(dwAtName, name())
	})
}

// function makes the entry for the type of a function.
func (t *debugTypes) function(fn *FuncType) *debugType {
	if fn == nil {
		fn = &FuncType{NoProto: true}
	}
	ret := t.of(fn.Ret)
	place := ret.belongs()
	key := fmt.Sprint("function ", ret.number(), fn.NoProto, fn.Variadic)
	params := make([]*debugType, len(fn.Params))
	for i, p := range fn.Params {
		params[i] = t.of(p)
		place = place.with(params[i].belongs())
		key += fmt.Sprint(" ", params[i].number())
	}
	return t.entry(key, dwTagSubroutineType, place, func(d *debugType) {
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
	key, place := fmt.Sprint("array ", elem.number()), elem.belongs()
	counts := make([]*die, len(dims))
	for i, dim := range dims {
		key += fmt.Sprint(" ", dim.Len, dim.SizeVar)
		if dim.SizeVar != "" {
			counts[i], place = t.vlaCount(dim), typePlace{t.here(), t.fn}
		}
	}
	return t.entry(key, dwTagArrayType, place, func(d *debugType) {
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
	index := t.base(leafCType(TypeUnsignedLong))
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
	expr := t.fn.size(ct.SizeVar)
	if expr == nil {
		return nil
	}
	if name := sizeVarOf(ct.Pointee, t.defs); name != "" {
		elem := t.fn.size(name)
		if elem == nil {
			return nil
		}
		expr = append(expr, elem...)
	} else {
		size, _, err := layoutOf(ct.Pointee, t.defs)
		if err != nil || size == 0 {
			return nil
		}
		expr = binary.AppendUvarint(append(expr, dwOpConstu), uint64(size))
	}
	v := t.scopes[t.here()].in.child(dwTagVariable)
	v.string(dwAtName, fmt.Sprint("__vla_expr", t.vlas)) // lldb looks for the name
	t.vlas++
	v.typ(t.base(leafCType(TypeUnsignedLong)))
	v.flag(dwAtArtificial)
	v.expr(dwAtLocation, append(expr, dwOpDiv, dwOpStackValue), "")
	return v
}

// size is the expression for the value of the variable name, which has the size
// of a variable length array and is in the frame of d or of a function around
// it; nil if it is in none.
func (d *funcDebug) size(name string) []byte {
	if d == nil {
		return nil
	}
	if off, ok := d.sizes[name]; ok {
		return append(dwFrameVar(off), dwOpDeref)
	}
	if !d.chained {
		return nil
	}
	expr := append(dwFrameVar(d.chain), dwOpDeref)
	for d = d.outer; d != nil; d = d.outer {
		off, ok := d.sizes[name]
		if !ok && !d.chained {
			break
		}
		if !ok {
			off = d.chain
		}
		expr = append(append(append(expr, dwOpConsts), asmLEB(int64(off), true, 0)...), dwOpPlus, dwOpDeref)
		if ok {
			return expr
		}
	}
	return nil
}

// dwFrameVar is the expression for the place off bytes from X29.
func dwFrameVar(off int) []byte { return append([]byte{dwOpFbreg}, asmLEB(int64(off), true, 0)...) }

// structure makes the entry for a struct or union, a vector or a complex type.
func (t *debugTypes) structure(tag string) *debugType {
	if v := vectorOf(tag); v != nil {
		elem := t.of(v.elem)
		return t.entry("vector "+tag, dwTagArrayType, typePlace{}, func(d *debugType) {
			d.flag(dwAtGNUVector)
			if v.elem.Kind == TypeLongDouble {
				d.num(dwAtByteStride, dwFormUdata, uint64(memSize(TypeLongDouble))) // as in array
			}
			d.typ(elem)
			t.subrange(d.die, v.n, nil)
		})
	}
	name := writtenTag(tag)
	if part := complexPart(tag); part != nil {
		name = "complex " + gccArithName(part, 0) // as gcc has it
		if isFPType(part.Kind) && part.Kind != TypeLongDouble {
			return t.baseEntry(tag, 2*memSize(part.Kind), dwATEComplexFloat, func() string { return name })
		}
	}
	def := t.defs[tag]
	kind := uint64(dwTagStructureType)
	if def != nil && def.IsUnion || def == nil && t.unit.types.unions[tag] {
		kind = dwTagUnionType
	}
	return t.entry("struct "+tag, kind, t.placeOfTag(tag), func(d *debugType) {
		if def != nil && def.SizeVar != "" {
			// Only the running program knows its size. Without a name, by which
			// a debugger would take another struct for it.
			d.flag(dwAtDeclaration)
			return
		}
		if !strings.HasPrefix(tag, anonTag) {
			d.string(dwAtName, name)
		}
		if def == nil {
			d.flag(dwAtDeclaration)
			return
		}
		d.num(dwAtByteSize, dwFormUdata, uint64(def.mustSize()))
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
	tag, _, _ := strings.Cut(ct.Enum, enumInMode)
	return t.entry("enum "+ct.Enum, dwTagEnumerationType, t.placeOfTag(tag), func(d *debugType) {
		if !strings.HasPrefix(tag, anonTag) {
			d.string(dwAtName, writtenTag(tag))
		}
		size, ok := scalarSize(ct.Kind)
		if !ok {
			d.flag(dwAtDeclaration)
			return
		}
		d.num(dwAtByteSize, dwFormData1, uint64(size))
		d.typ(t.base(ct))
		for _, c := range t.unit.types.enums[tag] {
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
	g := v.global
	if v.other {
		if g = w.globals[v.made]; g == nil {
			g = &IRGlobal{IsExtern: true}
		}
	}
	switch {
	case g != nil:
		if !g.IsStatic {
			d.flag(dwAtExternal)
		}
		// If an asm label gave it another symbol, that is not said: gdb would
		// not know it by its name.
		if g.IsExtern && !(g.Debug != nil && g.Debug.alias) {
			d.flag(dwAtDeclaration)
			return
		}
		addr := make([]byte, 8)
		switch {
		case !g.IsThread:
			d.expr(dwAtLocation, append([]byte{dwOpAddr}, addr...), g.Name)
		case targetSystem.format == formatMachO:
			// The address is that of its descriptor.
			d.expr(dwAtLocation, append(append([]byte{dwOpConst8u}, addr...), dwOpFormTLSAddress), g.Name)
		}
		// On Linux for AArch64 no relocation is for the place of a
		// thread-local variable in its module, so gcc and clang say nothing.
	case v.placed:
		expr := dwFrameVar(v.off)
		if v.byAddress {
			expr = append(expr, dwOpDeref)
		}
		d.expr(dwAtLocation, expr, "")
	}
}

// fileVars adds the variables of file scope: those that the file defines, and
// of the others those that it uses.
func (w *debugWriter) fileVars(cu *die, globals []IRGlobal, used map[string]bool) {
	w.globals = map[string]*IRGlobal{}
	for i := range globals {
		g := &globals[i]
		v := g.Debug
		if v == nil {
			continue
		}
		v.global = g
		if v.local {
			continue
		}
		w.globals[v.made] = g
		if g.IsExtern && !v.alias && !used[g.Name] {
			continue
		}
		w.variable(cu, dwTagVariable, v)
	}
}

// block adds what a block declares, and the blocks in it, to its entry d.
func (w *debugWriter) block(d *die, sec int, b *debugBlock) {
	for _, ct := range b.enums {
		w.types.of(ct)
	}
	for _, v := range b.vars {
		if v.other && !w.types.hides(v.made) {
			continue // the debugger finds the variable of the file
		}
		w.variable(d, dwTagVariable, v)
	}
	for _, name := range b.nested {
		if in, ok := w.nested[name]; ok {
			delete(w.nested, name) // it may be declared twice
			w.function(d, in)
		}
	}
	for _, in := range b.blocks {
		if in.start == in.end {
			continue // without code: a debugger never stops there
		}
		c := d.child(dwTagLexicalBlock)
		c.place(dwAtLowPC, dwFormAddr, debugPlace{code: sec, off: uint64(in.start) * 4})
		c.num(dwAtHighPC, dwFormData4, uint64(in.end-in.start)*4)
		w.types.open(c, in, nil)
		w.block(c, sec, in)
		w.types.close()
	}
}
