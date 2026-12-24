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
	Off  int
	Type TypeKind // type the value is converted to
	Tag  string   // struct tag, when Type is TypeStruct
	Expr *Node

	IsStr bool // Expr is a KindStrLit whose first Len bytes are written here
	Len   int

	Bits *StructField // the bit-field that starts at Off, if any

	Const *constVal // value of Expr, set by initPlan.fold for static objects
}

// key identifies the scalar or bit-field a leaf initializes.
func (l *initLeaf) key() [2]int {
	if l.Bits != nil {
		return [2]int{l.Off, l.Bits.BitOffset}
	}
	return [2]int{l.Off, 0}
}

// initType is the type of an object being initialized.
type initType struct {
	ct    *CType
	kind  TypeKind
	tag   string
	count int // arrays: number of elements, -1 if not yet known
}

func initTypeOf(ct *CType) initType {
	t := initType{ct: ct, kind: ct.Kind, tag: ct.Tag}
	if ct.Kind == TypeIntArray {
		t.count = ct.Len
	}
	return t
}

func (t initType) isAggregate() bool {
	return t.kind == TypeIntArray || t.kind == TypeStruct && !isComplexCT(t.ct)
}

// takesString reports whether the string literal v can initialize t: an array
// of integers as wide as the elements of v.
func (t initType) takesString(v *Node) bool {
	kind := t.elemKind()
	size, _ := scalarSize(kind)
	want, _ := scalarSize(strElem(v))
	return size == want && !isFPType(kind) && !isPtrType(kind)
}

// elemKind returns the kind of an array's elements, TypeVoid if t is no array.
func (t initType) elemKind() TypeKind {
	if t.kind != TypeIntArray {
		return TypeVoid
	}
	return t.ct.Pointee.Kind
}

// initPlanner walks an initializer list against a type.
type initPlanner struct {
	st       *symTable
	errs     *[]string
	entry    *Node // the initializer or list entry being applied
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
	p := &initPlanner{st: st, errs: errs, entry: init, isStatic: isStatic,
		scalars: make(map[[2]int]int), structs: make(map[int]int), picked: make(map[unionKey]int), checked: make(map[*Node]bool)}
	t := initTypeOf(typeOf(decl))
	if t.kind == TypeIntArray && t.count <= 0 {
		t.count = -1 // completed by the initializer
	}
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
			t.count = p.end // characters of a string
			if size := p.sizeOf(initTypeOf(t.ct.Pointee)); size > 1 {
				t.count = (p.end + size - 1) / size
			}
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
		size = p.sizeOf(t)
	default:
		size = p.sizeOf(t)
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
	p.st.errorAt(p.entry, p.errs, format, args...)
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
			delete(p.scalars, l.key())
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
	ct := t.ct
	if t.kind == TypeIntArray {
		if t.count < 0 {
			return 0
		}
		ct = arrayCType(ct.Pointee, t.count)
	}
	size, _, err := layoutOf(ct, p.st.structDefs)
	if err != nil {
		p.errorf("initializer: %v", err)
	}
	return size
}

// scalarInit strips the optional braces from the initializer of a scalar. The
// elements after the first are checked, not evaluated, and dropped with gcc's
// warning; a complex object is a scalar here too, so "{1.0, 2.0}" gives it
// the real part 1.
func scalarInit(v *Node, st *symTable, errs *[]string) *Node {
	for v.Kind == KindInitList {
		if len(v.Children) == 0 {
			return &Node{Kind: KindNum, Type: TypeInt}
		}
		if v.Children[0].Op != "" {
			*errs = append(*errs, "designator in the initializer of a scalar")
			return &Node{Kind: KindNum, Type: TypeInt}
		}
		for _, excess := range v.Children[1:] {
			checkExcessInit(excess, st, errs)
			st.warn("excess elements in scalar initializer")
		}
		v = v.Children[0].Children[0]
	}
	return v
}

// checkExcessInit checks the expressions of an initializer that initializes
// nothing: they must still be valid.
func checkExcessInit(n *Node, st *symTable, errs *[]string) {
	if n.Kind != KindInitList && n.Kind != KindInitEntry {
		checkExpr(n, st, errs)
		return
	}
	for _, c := range n.Children {
		checkExcessInit(c, st, errs)
	}
}

// scalar initializes a scalar from an expression, which may be in braces.
func (p *initPlanner) scalar(t initType, off int, v *Node) {
	p.bits(t, off, v, nil)
}

func (p *initPlanner) bits(t initType, off int, v *Node, f *StructField) {
	v = scalarInit(v, p.st, p.errs)
	p.check(v)
	if v.Type == TypeStruct && !isComplex(v) {
		p.errorf("scalar initialized from a struct")
		return
	}
	v = p.st.convertComplex(&v, t.ct, "initialization", p.errs)
	p.st.checkConversion(t.ct, v, "initialization", p.errs)
	l := initLeaf{Off: off, Type: t.kind, Tag: t.tag, Expr: v}
	size := 0
	if f != nil && f.IsBitField {
		l.Bits = f
		size = (f.BitOffset + f.BitWidth + 7) / 8
	} else {
		size = p.sizeOf(t)
	}
	key := l.key()
	if i, ok := p.scalars[key]; ok {
		p.leaves[i].Expr = nil
	}
	p.scalars[key] = len(p.leaves)
	p.add(l, size)
}

// whole initializes an aggregate from a single expression if it can be:
// a string literal for a character array, a struct value for a struct.
func (p *initPlanner) whole(t initType, off int, v *Node, c *initCursor) bool {
	if v.Kind == KindStrLit && t.takesString(v) {
		n := len(v.Name) + 1
		if t.count >= 0 {
			char, _ := scalarSize(t.elemKind())
			room := t.count * char
			if n-char > room {
				p.errorf("initializer string is too long for an array of %d characters", t.count)
			}
			n = min(n, room)
			p.drop(off, room)
		}
		p.add(initLeaf{Off: off, Type: t.elemKind(), Expr: v, IsStr: true, Len: n}, n)
		c.pos++
		return true
	}
	if v.Kind == KindStrLit && t.kind == TypeIntArray {
		if _, scalar := scalarSize(t.elemKind()); scalar && !isPtrType(t.elemKind()) {
			p.errorf("array initialized from a string literal of another character type")
			c.pos++
			return true
		}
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
		p.add(initLeaf{Off: off, Type: TypeStruct, Tag: t.tag, Expr: v}, size)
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
	if len(c.list) == 1 && c.list[0].Op == "" && c.list[0].Children[0].Kind == KindStrLit && t.takesString(c.list[0].Children[0]) {
		p.whole(t, off, c.list[0].Children[0], c)
		char, _ := scalarSize(t.elemKind())
		return (p.end - off) / char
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
		p.entry = e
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
		et := initTypeOf(t.ct.Pointee)
		return et, off + idx*p.sizeOf(et), nil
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
	return initTypeOf(fieldCType(f)), off + f.ByteOffset, f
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
	c.list[c.pos] = &Node{Pos: e.Pos, Kind: KindInitEntry, Children: []*Node{next}}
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
		if isConst && l.Bits == nil {
			v, isConst = v.convert(l.Expr.Type, l.Type)
		} else if isConst {
			v, isConst = v.convert(l.Expr.Type, TypeLong)
		}
		if e := st.lookup(v.sym); v.lit == nil && v.sym != "" && e != nil && e.isThread {
			st.errorAt(l.Expr, errs, "global '%s': the address of thread-local '%s' is not a constant", name, v.sym)
			return false
		}
		if !isConst || l.Type == TypeStruct && !v.cplx {
			st.errorAt(l.Expr, errs, "global '%s': initializer must be a constant", name)
			return false
		}
		l.Const = &v
	}
	return true
}

// ---- irgen: automatic objects

// genInitPlan stores a plan through base, a temp holding the object's address.
func (g *irGen) genInitPlan(plan *initPlan, base IRAddr) {
	g.genZeroFill(base, plan.Size)
	for _, l := range plan.Leaves {
		if l.IsStr {
			g.genInitString(base, l)
			continue
		}
		dst := lval{ct: flatCType(l.Type, nil, l.Tag), base: base, off: l.Off, bf: l.Bits}
		g.storeLVal(dst, g.genExprAs(l.Expr, l.Type))
	}
}

// genZeroFill clears size bytes at base.
func (g *irGen) genZeroFill(base IRAddr, size int) {
	const unrolled = 256
	if size <= unrolled {
		g.zeroMem(base, size)
		return
	}
	words := size &^ 7
	off, more := g.newTemp(), g.newTemp()
	loop := g.newLabel()
	g.emit(Quad{Op: IRCopy, Dst: off, Src1: constAddr(0)})
	g.emitLabel(loop)
	g.storeMem(g.binTemp(IRAdd, base, off), 0, TypeLong, constAddr(0))
	g.emit(Quad{Op: IRAdd, Dst: off, Src1: off, Src2: constAddr(8)})
	g.emit(Quad{Op: IRLt, Dst: more, Src1: off, Src2: constAddr(words)})
	g.emit(Quad{Op: IRJumpT, Src1: more, Extra: loop})
	if size > words {
		g.zeroMem(g.addOffset(base, words), size-words)
	}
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
			g.storeMem(base, l.Off+i, TypeLong, constAddr(word))
			i += 8
			continue
		}
		g.storeMem(base, l.Off+i, TypeUnsignedChar, constAddr(int(s[i])))
		i++
	}
}

// ---- irgen: static objects

// putBits stores the low bits of v into the bit-field f of a struct, where buf
// starts at the field's byte offset.
func putBits(buf []byte, f *StructField, v uint64) {
	for i := 0; i < f.BitWidth; i++ {
		bit := f.BitOffset + i
		mask := byte(1) << uint(bit%8)
		buf[bit/8] &^= mask
		if v>>uint(i)&1 != 0 {
			buf[bit/8] |= mask
		}
	}
}

// genInitData lays a folded plan out as the initial contents of gbl.
func (g *irGen) genInitData(gbl *IRGlobal, plan *initPlan) {
	buf := make([]byte, max(plan.Size, gbl.Size))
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
		if v.code != "" {
			gbl.InitRelocs = append(gbl.InitRelocs,
				InitReloc{ByteOff: l.Off, Label: g.currentFuncName, Code: "user_" + v.code, Addend: v.ival})
			continue
		}
		if v.isAddr() {
			gbl.InitRelocs = append(gbl.InitRelocs,
				InitReloc{ByteOff: l.Off, Label: g.constSymbol(v), Addend: v.ival})
			continue
		}
		if l.Bits != nil {
			putBits(buf[l.Off:], l.Bits, uint64(v.ival))
			continue
		}
		size, _ := scalarSize(l.Type)
		switch {
		case v.cplx:
			putComplexConst(buf[l.Off:], l.Tag, v)
		case l.Type == TypeFloat:
			put(l.Off, 4, uint64(math.Float32bits(float32(v.fval))))
		case isFPType(l.Type):
			put(l.Off, 8, math.Float64bits(v.fval))
		case size == 16:
			put(l.Off, 8, uint64(v.ival))
			put(l.Off+8, 8, uint64(v.hi))
		default:
			put(l.Off, size, uint64(v.ival))
		}
	}
	gbl.Size = len(buf) // includes an initialized flexible array member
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
		g.prog.StrLits = append(g.prog.StrLits, IRStrLit{Label: label, Content: v.lit.Name, Elem: strElem(v.lit)})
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
