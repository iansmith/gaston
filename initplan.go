package main

import (
	"fmt"
	"math"
)

// initPlan is the result of applying an initializer to an object: the scalar
// stores that remain after C11 6.7.9 has been worked through (designators,
// brace elision, string literals, unknown bounds, overriding). Everything the
// leaves do not cover is zero. Semcheck builds plans; irgen turns them into
// stores (automatic objects) or into data and relocations (static ones).
type initPlan struct {
	Size   int // bytes of the object, including an initialized flexible array
	Leaves []initLeaf
}

// initLeaf initializes one scalar, one bit-field, one struct copied whole from
// an expression, or the characters of a string literal.
type initLeaf struct {
	Off   int
	Type  TypeKind // type the value is converted to
	Store TypeKind // type whose representation is written; see initElemLayout
	Tag   string   // struct tag, when Type is TypeStruct
	Expr  *Node

	IsStr bool // Expr is a KindStrLit whose first Len bytes are written here
	Len   int

	BitWidth, BitOff int // bit-field in the storage word at Off, if BitWidth > 0

	Const *constVal // value of Expr, set by initPlan.fold for static objects
}

// initElemLayout is the only place where initializers depend on how arrays are
// laid out: the stride of an array element and the type whose representation
// is stored in it. It mirrors the strides irgen uses to index arrays: char is
// packed, structs have their size, and every other element occupies an 8-byte
// slot, with float held as a double.
func initElemLayout(elem TypeKind, tag string, defs map[string]*StructDef) (stride int, store TypeKind) {
	switch {
	case elem == TypeChar:
		return 1, TypeChar
	case elem == TypeStruct:
		if sd, ok := defs[tag]; ok {
			return sd.SizeBytes(defs), TypeStruct
		}
		return 8, TypeStruct
	}
	return initScalarLayout(elem)
}

// initScalarLayout is the same for a scalar variable that is not part of a
// struct: such a variable owns whole 8-byte slots.
func initScalarLayout(t TypeKind) (size int, store TypeKind) {
	switch {
	case t == TypeLongDouble || t == TypeInt128 || t == TypeUint128:
		return 16, t
	case isFPType(t):
		return 8, TypeDouble
	}
	return 8, TypeLong
}

// initType is the type of an object being initialized.
type initType struct {
	kind        TypeKind
	store       TypeKind
	tag         string
	elem        TypeKind // arrays: element type
	elemPointee *CType
	count       int // arrays: number of elements, -1 if not yet known
	inner       int // arrays: elements per row of a 2D array, else 0
}

func (t initType) isAggregate() bool { return t.kind == TypeIntArray || t.kind == TypeStruct }

// isCharArray reports whether a string literal can initialize t.
func (t initType) isCharArray() bool {
	return t.kind == TypeIntArray && t.inner == 0 && (t.elem == TypeChar || t.elem == TypeUnsignedChar)
}

// element returns the element type of an array and its stride.
func (t initType) element(defs map[string]*StructDef) (initType, int) {
	stride, store := initElemLayout(t.elem, t.tag, defs)
	if t.inner > 0 {
		row := t
		row.count, row.inner = t.inner, 0
		return row, t.inner * stride
	}
	return initType{kind: t.elem, store: store, tag: t.tag}, stride
}

// initTypeOf returns the type declared by a KindVarDecl or KindCompoundLit node.
func initTypeOf(n *Node) initType {
	t := initType{kind: n.Type, tag: n.StructTag}
	if n.Type == TypeIntArray {
		t.elem, t.elemPointee, t.count, t.inner = n.ElemType, n.ElemPointee, n.Val, n.Dim2
		if t.elem == TypeVoid {
			t.elem = TypeInt
		}
		if t.tag == "" && t.elem == TypeStruct && n.ElemPointee != nil {
			t.tag = n.ElemPointee.Tag
		}
		if t.count <= 0 {
			t.count = -1
		}
		return t
	}
	_, t.store = initScalarLayout(n.Type)
	return t
}

func initTypeOfField(f *StructField, defs map[string]*StructDef) initType {
	t := initType{kind: f.Type, store: f.Type, tag: f.StructTag}
	if f.Type == TypeIntArray {
		t.elem, t.elemPointee, t.inner = f.ElemType, f.ElemPointee, f.Dim2
		if t.elem == TypeVoid {
			t.elem = TypeInt
		}
		t.count = -1
		if !f.IsFlexArray {
			one, _ := fieldSizeAlign(t.elem, t.tag, defs)
			t.count = f.ByteSize / one
		}
	}
	return t
}

// initPlanner walks an initializer list against a type.
type initPlanner struct {
	st       *symTable
	errs     *[]string
	isStatic bool

	leaves  []initLeaf
	scalars map[[2]int]int   // (offset, bit offset) -> index of the leaf there
	structs map[int]int      // offset -> index of the struct expression there
	picked  map[unionKey]int // member of each union initialized last
	end     int              // no leaf reaches past this offset
	checked map[*Node]bool   // expressions already type-checked
}

// unionKey identifies a union object. Nested unions can share an offset.
type unionKey struct {
	off int
	tag string
}

// initCursor is a position in a brace-enclosed list. Sub-aggregates without
// braces of their own take their values from the enclosing list.
type initCursor struct {
	list []*Node
	pos  int
}

func (c *initCursor) peek() *Node {
	if c.pos < len(c.list) {
		return c.list[c.pos]
	}
	return nil
}

// planInit type-checks init as the initializer of the object declared by decl
// and returns its plan. An unknown array bound in decl is filled in.
func planInit(decl, init *Node, isStatic bool, st *symTable, errs *[]string) *initPlan {
	p := &initPlanner{st: st, errs: errs, isStatic: isStatic,
		scalars: make(map[[2]int]int), structs: make(map[int]int), picked: make(map[unionKey]int), checked: make(map[*Node]bool)}
	t := initTypeOf(decl)
	nerr := len(*errs)

	size := 0
	switch {
	case init.Kind == KindInitList:
		n := p.braced(t, 0, init)
		if t.count < 0 {
			t.count = n
		}
	case t.isAggregate():
		c := &initCursor{list: []*Node{{Kind: KindInitEntry, Children: []*Node{init}}}}
		if !p.whole(t, 0, init, c) && len(*errs) == nerr {
			what := "struct"
			if t.kind == TypeIntArray {
				what = "array"
			}
			p.errorf("%s '%s' cannot have a scalar initializer", what, decl.Name)
		}
		if t.count < 0 && len(p.leaves) > 0 {
			stride, _ := initElemLayout(t.elem, t.tag, st.structDefs)
			t.count = (p.end + stride - 1) / stride
		}
	default:
		p.scalar(t, 0, init)
	}

	switch t.kind {
	case TypeIntArray:
		if t.count < 1 {
			t.count = 1
		}
		if decl.Val <= 0 {
			decl.Val = t.count
		}
		_, stride := t.element(st.structDefs)
		size = t.count * stride
	case TypeStruct:
		if sd, ok := st.structDefs[t.tag]; ok {
			size = sd.SizeBytes(st.structDefs)
		}
	default:
		size, _ = initScalarLayout(t.kind)
	}
	if p.end > size {
		size = p.end // flexible array member
	}
	plan := &initPlan{Size: size}
	for _, l := range p.leaves {
		if l.Expr != nil {
			plan.Leaves = append(plan.Leaves, l)
		}
	}
	if isStatic && len(*errs) == nerr {
		plan.fold(decl.Name, st, errs)
	}
	return plan
}

func (p *initPlanner) errorf(format string, args ...any) {
	*p.errs = append(*p.errs, fmt.Sprintf(format, args...))
}

func (p *initPlanner) check(n *Node) {
	if !p.checked[n] {
		p.checked[n] = true
		checkExpr(n, p.st, p.errs)
	}
}

// drop forgets the leaves in [off, off+size): a later initializer for the same
// subobject overrides them.
func (p *initPlanner) drop(off, size int) {
	if off >= p.end {
		return
	}
	for i := range p.leaves {
		if l := &p.leaves[i]; l.Expr != nil && l.Off >= off && l.Off < off+size {
			l.Expr = nil
			delete(p.scalars, [2]int{l.Off, l.BitOff})
		}
	}
}

func (p *initPlanner) add(l initLeaf, size int) {
	if l.Off+size > p.end {
		p.end = l.Off + size
	}
	p.leaves = append(p.leaves, l)
}

// sizeOf returns the bytes an object of type t covers, 0 if not yet known.
func (p *initPlanner) sizeOf(t initType) int {
	switch t.kind {
	case TypeIntArray:
		if t.count < 0 {
			return 0
		}
		_, stride := t.element(p.st.structDefs)
		return t.count * stride
	case TypeStruct:
		if sd, ok := p.st.structDefs[t.tag]; ok {
			return sd.SizeBytes(p.st.structDefs)
		}
	}
	size, _ := fieldSizeAlign(t.store, t.tag, p.st.structDefs)
	return size
}

// scalarInit strips the optional braces from the initializer of a scalar.
func scalarInit(v *Node, errs *[]string) *Node {
	for v.Kind == KindInitList {
		if len(v.Children) == 1 && v.Children[0].Op == "" {
			v = v.Children[0].Children[0]
			continue
		}
		if len(v.Children) > 0 {
			*errs = append(*errs, "scalar initializer must have exactly one element")
		}
		v = &Node{Kind: KindNum, Type: TypeInt}
	}
	return v
}

// scalar initializes a scalar from an expression, which may be in braces.
func (p *initPlanner) scalar(t initType, off int, v *Node) {
	p.bits(t, off, v, nil)
}

func (p *initPlanner) bits(t initType, off int, v *Node, f *StructField) {
	v = scalarInit(v, p.errs)
	p.check(v)
	if v.Type == TypeStruct {
		p.errorf("scalar initialized from a struct")
		return
	}
	if !p.isStatic && (t.kind == TypeInt128 || t.kind == TypeUint128) {
		p.errorf("__int128 member or element in an automatic initializer is not supported")
		return
	}
	l := initLeaf{Off: off, Type: t.kind, Store: t.store, Expr: v}
	if f != nil && f.IsBitField {
		l.BitWidth, l.BitOff = f.BitWidth, f.BitOffset
	}
	key := [2]int{off, l.BitOff}
	if i, ok := p.scalars[key]; ok {
		p.leaves[i].Expr = nil
	}
	p.scalars[key] = len(p.leaves)
	size, _ := fieldSizeAlign(t.store, "", p.st.structDefs)
	p.add(l, size)
}

// whole initializes an aggregate from a single expression if it can be:
// a string literal for a character array, a struct value for a struct.
func (p *initPlanner) whole(t initType, off int, v *Node, c *initCursor) bool {
	if v.Kind == KindStrLit && t.isCharArray() {
		n := len(v.Name) + 1
		if t.count >= 0 {
			if len(v.Name) > t.count {
				p.errorf("initializer string is too long for an array of %d characters", t.count)
			}
			if n > t.count {
				n = t.count
			}
			p.drop(off, t.count)
		}
		p.add(initLeaf{Off: off, Type: t.elem, Store: TypeChar, Expr: v, IsStr: true, Len: n}, n)
		c.pos++
		return true
	}
	if v.Kind == KindInitList || v.Kind == KindStrLit {
		return false
	}
	p.check(v)
	if v.Kind == KindCompoundLit && v.Type == t.kind && (t.kind == TypeIntArray || v.StructTag == t.tag) && (p.isStatic || t.kind == TypeIntArray) {
		// Static storage needs the values themselves. For arrays gcc accepts
		// a compound literal in the place of its brace-enclosed list.
		p.drop(off, p.sizeOf(t))
		for _, l := range v.Init.Leaves {
			l.Off += off
			p.add(l, 0)
		}
		p.end = max(p.end, off+v.Init.Size)
		c.pos++
		return true
	}
	if t.kind == TypeStruct && v.Type == TypeStruct && (v.StructTag == t.tag || v.StructTag == "") {
		size := p.sizeOf(t)
		p.drop(off, size)
		p.structs[off] = len(p.leaves)
		p.add(initLeaf{Off: off, Type: TypeStruct, Store: TypeStruct, Tag: t.tag, Expr: v}, size)
		c.pos++
		return true
	}
	return false
}

// braced applies a brace-enclosed list to an object of type t at off and
// returns the number of members it reached.
func (p *initPlanner) braced(t initType, off int, list *Node) int {
	if !t.isAggregate() {
		p.scalar(t, off, list)
		return 1
	}
	c := &initCursor{list: append([]*Node(nil), list.Children...)}
	if len(c.list) == 1 && c.list[0].Op == "" && t.isCharArray() && c.list[0].Children[0].Kind == KindStrLit {
		p.whole(t, off, c.list[0].Children[0], c)
		return p.end - off
	}
	p.drop(off, p.sizeOf(t))
	return p.members(t, off, c, true, 0)
}

// memberCount returns the number of subobjects of t, -1 if not yet known.
func (p *initPlanner) memberCount(t initType) int {
	if t.kind == TypeIntArray {
		return t.count
	}
	if sd := p.st.structDefs[t.tag]; sd != nil {
		return len(sd.Fields)
	}
	return 0
}

// members initializes subobjects start, start+1, ... of t from c. With braces
// the list belongs to t and must be used up; without, t takes what it needs
// and stops in front of a designator. It returns the highest member count.
func (p *initPlanner) members(t initType, off int, c *initCursor, braces bool, start int) int {
	count := p.memberCount(t)
	var sd *StructDef
	if t.kind == TypeStruct {
		if sd = p.st.structDefs[t.tag]; sd == nil {
			p.errorf("struct '%s' not defined", t.tag)
			c.pos = len(c.list)
			return 0
		}
	}
	highest := 0
	for idx := start; ; {
		e := c.peek()
		if e == nil {
			return highest
		}
		if e.Op != "" {
			if !braces {
				return highest
			}
			idx = p.designated(t, off, e, c)
			if idx < 0 {
				c.pos++ // diagnosed
				idx = 0
				continue
			}
		} else {
			if count >= 0 && idx >= count || sd != nil && sd.IsUnion && idx > 0 {
				if !braces {
					return highest
				}
				p.errorf("too many initializer elements for %s", map[bool]string{true: "struct", false: "array"}[sd != nil])
				c.pos = len(c.list)
				return highest
			}
			p.member(t, off, idx, c)
		}
		idx++
		highest = max(highest, idx)
	}
}

// member initializes subobject idx of t from the next value in c.
func (p *initPlanner) member(t initType, off, idx int, c *initCursor) {
	mt, moff, f := p.locate(t, off, idx)
	p.value(mt, moff, f, c)
}

// locate returns type and offset of subobject idx of t.
func (p *initPlanner) locate(t initType, off, idx int) (initType, int, *StructField) {
	defs := p.st.structDefs
	if t.kind == TypeIntArray {
		et, stride := t.element(defs)
		return et, off + idx*stride, nil
	}
	sd := defs[t.tag]
	f := &sd.Fields[idx]
	if sd.IsUnion {
		// Only the member initialized last counts.
		key := unionKey{off, t.tag}
		if last, ok := p.picked[key]; ok && last != idx {
			p.drop(off, sd.SizeBytes(defs))
		}
		p.picked[key] = idx
	}
	return initTypeOfField(f, defs), off + f.ByteOffset, f
}

// value initializes an object of type t from the next value in c, which has
// no designator left.
func (p *initPlanner) value(t initType, off int, f *StructField, c *initCursor) {
	v := c.peek().Children[0]
	switch {
	case !t.isAggregate():
		p.bits(t, off, v, f)
		c.pos++
	case v.Kind == KindInitList:
		p.braced(t, off, v)
		c.pos++
	case p.whole(t, off, v, c):
	default:
		// Brace elision: the subaggregate reads on in the enclosing list.
		before := c.pos
		p.members(t, off, c, false, 0)
		if c.pos == before {
			p.errorf("initializer for an object without members")
			c.pos++
		}
	}
}

// designated follows the designator of entry e, whose value is entry's child
// or, for a designator list like ".a.b[2]", another entry. It consumes the
// entry and the values after it that continue inside the designated subobject,
// and returns the index of the member of t that was selected.
func (p *initPlanner) designated(t initType, off int, e *Node, c *initCursor) int {
	defs := p.st.structDefs
	idx := -1
	through := false // the name is a member of an anonymous member
	switch {
	case t.kind == TypeIntArray && e.Op == "[":
		idx = e.Val
		if idx < 0 || t.count >= 0 && idx >= t.count {
			p.errorf("array index %d out of bounds (size %d)", idx, t.count)
			return -1
		}
	case t.kind == TypeStruct && e.Op == ".":
		sd := defs[t.tag]
		if sd == nil {
			p.errorf("struct '%s' not defined", t.tag)
			return -1
		}
		for i := range sd.Fields {
			f := &sd.Fields[i]
			if f.Name == e.Name {
				idx = i
				break
			}
			if f.Name == "" && f.Type == TypeStruct {
				if anon, ok := defs[f.StructTag]; ok && anon.FindFieldDeep(e.Name, defs) != nil {
					idx, through = i, true
					break
				}
			}
		}
		if idx < 0 {
			p.errorf("struct has no field '%s'", e.Name)
			return -1
		}
	case e.Op == ".":
		p.errorf("field designator '.%s' used in array initializer", e.Name)
		return -1
	default:
		p.errorf("index designator '[%d]' used in struct initializer", e.Val)
		return -1
	}

	mt, moff, f := p.locate(t, off, idx)
	next := e.Children[0]
	if through {
		next = e
	}
	if next.Kind == KindInitEntry {
		if !mt.isAggregate() {
			p.errorf("designator in initializer for a scalar")
			return -1
		}
		// A designator into a struct initialized by an expression overrides
		// the whole expression, as in gcc.
		if i, ok := p.structs[moff]; ok && mt.kind == TypeStruct {
			p.leaves[i].Expr = nil
			delete(p.structs, moff)
		}
		sub := p.designated(mt, moff, next, c)
		if sub < 0 {
			return -1
		}
		if !p.isUnion(mt) {
			p.members(mt, moff, c, false, sub+1)
		}
		return idx
	}
	c.list[c.pos] = &Node{Kind: KindInitEntry, Children: []*Node{next}}
	p.value(mt, moff, f, c)
	return idx
}

func (p *initPlanner) isUnion(t initType) bool {
	if t.kind != TypeStruct {
		return false
	}
	sd := p.st.structDefs[t.tag]
	return sd != nil && sd.IsUnion
}

// fold evaluates every leaf of a static object's plan.
func (plan *initPlan) fold(name string, st *symTable, errs *[]string) bool {
	for i := range plan.Leaves {
		l := &plan.Leaves[i]
		if l.IsStr || l.Const != nil {
			continue
		}
		v, isConst := st.evalConst(l.Expr)
		if isConst && l.BitWidth == 0 {
			v, isConst = v.convert(l.Type)
		} else if isConst {
			v, isConst = v.convert(TypeLong)
		}
		if !isConst || l.Type == TypeStruct {
			*errs = append(*errs, fmt.Sprintf("global '%s': initializer must be a constant", name))
			return false
		}
		l.Const = &v
	}
	return true
}

// ---- irgen: automatic objects

// genInitPlan stores a plan through base, a temp holding the object's address.
func (g *irGen) genInitPlan(plan *initPlan, base IRAddr) {
	g.genZeroFill(base, (plan.Size+7)&^7)
	for _, l := range plan.Leaves {
		switch {
		case l.IsStr:
			g.genInitString(base, l)
		case l.Type == TypeStruct:
			src := g.genExpr(l.Expr)
			g.emit(Quad{Op: IRStructCopy, Dst: g.offsetAddr(base, l.Off), Src1: src, StructTag: l.Tag})
		case l.BitWidth > 0:
			val := g.genInitValue(l)
			g.genBitFieldStore(base, IRAddr{Kind: AddrConst, IVal: l.Off}, l.BitOff, l.BitWidth, val)
		default:
			g.genStoreAt(base, l.Off, g.genInitValue(l), l.Store)
		}
	}
}

// genInitValue evaluates a scalar leaf and converts between FP and integer.
func (g *irGen) genInitValue(l initLeaf) IRAddr {
	val := g.genExpr(l.Expr)
	if isFPType(l.Type) {
		return g.coerceToFP(val, l.Expr.Type)
	}
	if isFPType(l.Expr.Type) {
		tmp := g.newTemp()
		g.emit(Quad{Op: IRDoubleToInt, Dst: tmp, Src1: val})
		return tmp
	}
	return val
}

func (g *irGen) offsetAddr(base IRAddr, off int) IRAddr {
	if off == 0 {
		return base
	}
	dst := g.newTemp()
	g.emit(Quad{Op: IRAdd, Dst: dst, Src1: base, Src2: IRAddr{Kind: AddrConst, IVal: off}})
	return dst
}

// genStoreAt stores val at base+off in the representation of type t. Offsets
// the store instruction cannot encode are added to the base first.
func (g *irGen) genStoreAt(base IRAddr, off int, val IRAddr, t TypeKind) {
	width, _ := fieldSizeAlign(t, "", nil)
	if off%width != 0 || off/width > 4095 {
		base, off = g.offsetAddr(base, off), 0
	}
	op := IRFieldStore
	if isFPType(t) {
		op = IRFFieldStore
	}
	g.emit(Quad{Op: op, Dst: base, Src1: val, Src2: IRAddr{Kind: AddrConst, IVal: off}, TypeHint: t})
}

// genZeroFill clears size bytes (a multiple of 8) at base.
func (g *irGen) genZeroFill(base IRAddr, size int) {
	zero := IRAddr{Kind: AddrConst, IVal: 0}
	if size <= 256 {
		for off := 0; off < size; off += 8 {
			g.genStoreAt(base, off, zero, TypeLong)
		}
		return
	}
	off, addr, more := g.newTemp(), g.newTemp(), g.newTemp()
	loop := g.newLabel()
	g.emit(Quad{Op: IRCopy, Dst: off, Src1: zero})
	g.emitLabel(loop)
	g.emit(Quad{Op: IRAdd, Dst: addr, Src1: base, Src2: off})
	g.genStoreAt(addr, 0, zero, TypeLong)
	g.emit(Quad{Op: IRAdd, Dst: off, Src1: off, Src2: IRAddr{Kind: AddrConst, IVal: 8}})
	g.emit(Quad{Op: IRLt, Dst: more, Src1: off, Src2: IRAddr{Kind: AddrConst, IVal: size}})
	g.emit(Quad{Op: IRJumpT, Src1: more, Extra: loop})
}

func (g *irGen) genInitString(base IRAddr, l initLeaf) {
	s := make([]byte, l.Len)
	copy(s, l.Expr.Name)
	for i := 0; i < len(s); {
		if (l.Off+i)%8 == 0 && i+8 <= len(s) {
			word := 0
			for j := 7; j >= 0; j-- {
				word = word<<8 | int(s[i+j])
			}
			g.genStoreAt(base, l.Off+i, IRAddr{Kind: AddrConst, IVal: word}, TypeLong)
			i += 8
			continue
		}
		g.genStoreAt(base, l.Off+i, IRAddr{Kind: AddrConst, IVal: int(s[i])}, TypeChar)
		i++
	}
}

// ---- irgen: static objects

// genInitData lays a folded plan out as the initial contents of gbl, whose
// storage is at least minSize bytes.
func (g *irGen) genInitData(gbl *IRGlobal, plan *initPlan, minSize int) {
	buf := make([]byte, max(plan.Size, minSize))
	put := func(off, size int, v uint64) {
		for i := 0; i < size; i++ {
			buf[off+i] = byte(v >> (8 * uint(i)))
		}
	}
	for _, l := range plan.Leaves {
		if l.IsStr {
			clear(buf[l.Off : l.Off+l.Len])
			copy(buf[l.Off:l.Off+l.Len], l.Expr.Name)
			continue
		}
		v := *l.Const
		if v.isAddr() {
			gbl.InitRelocs = append(gbl.InitRelocs,
				InitReloc{ByteOff: l.Off, Label: g.constSymbol(v), Addend: v.ival})
			continue
		}
		if l.BitWidth > 0 {
			var word uint64
			for i := 7; i >= 0; i-- {
				word = word<<8 | uint64(buf[l.Off+i])
			}
			mask := uint64(1)<<uint(l.BitWidth) - 1
			word = word&^(mask<<uint(l.BitOff)) | uint64(v.ival)&mask<<uint(l.BitOff)
			put(l.Off, 8, word)
			continue
		}
		size, _ := fieldSizeAlign(l.Store, "", nil)
		switch {
		case l.Store == TypeFloat:
			put(l.Off, 4, uint64(math.Float32bits(float32(v.fval))))
		case isFPType(l.Store):
			put(l.Off, 8, math.Float64bits(v.fval))
		case size == 16:
			put(l.Off, 8, uint64(v.ival))
			if l.Type == TypeInt128 {
				put(l.Off+8, 8, uint64(v.ival>>63))
			}
		default:
			put(l.Off, size, uint64(v.ival))
		}
	}
	gbl.InitData = buf
}

// constSymbol returns the linker symbol an address constant refers to,
// creating the object when it is a string or compound literal.
func (g *irGen) constSymbol(v constVal) string {
	if v.lit == nil {
		if mangled, ok := g.staticLocals[v.sym]; ok {
			return mangled
		}
		return v.sym
	}
	if v.lit.Kind == KindStrLit {
		label := fmt.Sprintf("str%d", len(g.prog.StrLits))
		g.prog.StrLits = append(g.prog.StrLits, IRStrLit{Label: label, Content: v.lit.Name})
		return label
	}
	if name, ok := g.staticLits[v.lit]; ok {
		return name
	}
	name := fmt.Sprintf("__static_lit%d", len(g.staticLits))
	g.staticLits[v.lit] = name
	lit := *v.lit
	lit.Name, lit.IsStatic = name, true
	g.addGlobal(&lit, name)
	return name
}
