package main

import (
	"fmt"
	"math"
	"sort"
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

	// Ranged: the leaf comes from the value of a range designator, so that
	// Expr may belong to other leaves too. It is evaluated once.
	Ranged bool

	// A run: Count objects, Stride bytes apart, of which the one at Off is
	// the first, all get the value. A range designator makes runs of the
	// leaves of its value where it can. Count is 0 for every other leaf.
	Count, Stride int

	Bits *StructField // the bit-field that starts at Off, if any

	// Literal is the value in Expr if that is a compound literal which GNU C
	// takes for a constant if the value is one: see literalValue.
	Literal *Node

	Const *constVal // value of Expr, set by initPlan.fold for static objects

	// seq orders the leaves as their initializers are in the source: a
	// later one may write over a part of what a string initialized.
	seq int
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
// of a character type for a character string, and for a wide one an array of
// the type its elements have (C11 6.7.9p14 and p15).
func (t initType) takesString(v *Node) bool {
	kind, want := t.elemKind(), strElem(v)
	if size, _ := scalarSize(want); size == 1 {
		return kind == TypeChar || kind == TypeSignedChar || kind == TypeUnsignedChar
	}
	return kind == want
}

// elemKind returns the kind of an array's elements, TypeVoid if t is no array.
func (t initType) elemKind() TypeKind {
	if t.kind != TypeIntArray {
		return TypeVoid
	}
	return t.ct.Pointee.Kind
}

// charTypeNames has gcc's names for the types of the elements of an array that
// a string literal can initialize.
var charTypeNames = map[TypeKind]string{
	TypeChar: "char", TypeSignedChar: "signed char", TypeUnsignedChar: "unsigned char",
	TypeUnsignedShort: "short unsigned int", TypeUnsignedInt: "unsigned int",
}

// maxInitData is the size up to which an object with static storage can have
// an initializer. Its bytes are written to the object file, and the code that
// gaston and gcc generate by default (the small code model) reaches no
// farther than 4 GiB from where it is: no program can hold a larger one.
// Without an initializer the object is a size in .bss, which the linker
// judges.
const maxInitData = 1 << 32

func errInitData(size int) error {
	return fmt.Errorf("%d bytes of initialized data for one object: the limit is 4 GiB, the reach of the small code model", size)
}

// initPlanner walks an initializer list against a type.
type initPlanner struct {
	st       *symTable
	errs     *[]string
	entry    *Node // the initializer or list entry being applied
	isStatic bool
	inList   bool     // the initializer is a brace-enclosed list
	top      initType // the type of the object
	elems    int      // array elements around the subobject being initialized
	flexible bool     // the initialization of a flexible array member was reported
	large    bool     // tooLarge has reported

	leaves  []initLeaf
	scalars map[[2]int]int   // (offset, bit offset) -> index of the leaf there
	structs map[int]int      // offset -> index of the struct expression there
	picked  map[unionKey]int // member of each union initialized last
	end     int              // no leaf reaches past this offset
	checked map[*Node]bool   // expressions already type-checked

	// A range designator applies its value to every element of the range.
	// ranged counts the ranges being applied; repeat is set for all elements
	// but the last, which is the one that reports what is wrong with the value.
	// inRange is set while the designators after a range are followed, up to
	// the value. casts has the conversions that bits made of a value, which
	// stay the same node however often the value is applied.
	ranged  int
	repeat  bool
	inRange bool
	casts   map[*Node]*Node
	runs    []int // the leaves that have a Count
	resort  bool  // a run was split: the leaves are no longer in seq order
	runEnd  int   // no run reaches past this offset

	// spans are the ranges whose values became runs, and picks the unions
	// that a member was picked in since the range being applied began.
	// pickedAt has, for a union in picked, how many spans there were then:
	// the later ones say what the union has.
	spans    []span
	picks    []unionKey
	pickedAt map[unionKey]int

	// copied are the structs to which an initializer with a range designator
	// gave a braced value that is not constant, and which have that value
	// still. gcc copies the first of them to the others, and what then
	// initializes a part of one of them finds nothing of that value there:
	// see enter.
	copied []span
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
	return planInitChecked(decl, init, isStatic, st, errs)
}

// planInitChecked is planInit where the expressions in checked are
// type-checked already.
func planInitChecked(decl, init *Node, isStatic bool, st *symTable, errs *[]string, checked ...*Node) *initPlan {
	p := &initPlanner{st: st, errs: errs, entry: init, isStatic: isStatic, inList: init.Kind == KindInitList,
		scalars: make(map[[2]int]int), structs: make(map[int]int), picked: make(map[unionKey]int), checked: make(map[*Node]bool),
		casts: make(map[*Node]*Node), pickedAt: make(map[unionKey]int)}
	for _, n := range checked {
		p.checked[n] = true
	}
	t := initTypeOf(typeOf(decl))
	if t.kind == TypeIntArray && (t.count < 0 || decl.Unbound) {
		t.count = -1 // completed by the initializer
	}
	p.top = t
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
		taken := p.whole(t, 0, init, c)
		if !taken && len(*errs) == nerr {
			what := "struct"
			if t.kind == TypeIntArray {
				what = "array"
			}
			p.errorf("%s '%s' cannot have a scalar initializer", what, decl.Name)
		}
		if t.count < 0 && taken {
			t.count = p.end // characters of a string, or a compound literal, which may have no elements
			if size := p.sizeOf(initTypeOf(t.ct.Pointee)); size > 1 {
				t.count = (p.end + size - 1) / size
			}
		}
	default:
		p.scalar(t, 0, init)
	}

	switch t.kind {
	case TypeIntArray:
		if t.count < 0 {
			t.count = 1 // nothing told the bound, which is an error reported above
		}
		// "T a[] = {}" (GNU, and C23) is an array of no elements, like "T a[0]".
		if decl.Unbound || decl.Val < 0 {
			decl.Val, decl.Unbound = t.count, false
		}
		size = p.sizeOf(t)
	default:
		size = p.sizeOf(t)
	}
	if p.end > size {
		size = p.end // flexible array member
	}
	if isStatic && size > maxInitData {
		p.entry, p.repeat = init, false
		p.errorf("initializer: %v", errInitData(size))
	}
	plan := &initPlan{Size: size}
	for _, l := range p.leaves {
		if l.Expr != nil {
			plan.Leaves = append(plan.Leaves, l)
		}
	}
	if p.resort {
		sort.SliceStable(plan.Leaves, func(i, j int) bool { return plan.Leaves[i].seq < plan.Leaves[j].seq })
	}
	if decl.Constexpr && len(*errs) == nerr {
		plan.foldConstexpr(decl, st, errs)
	} else if isStatic && len(*errs) == nerr {
		plan.fold(decl.Name, st, errs)
	}
	return plan
}

func (p *initPlanner) errorf(format string, args ...any) {
	if p.repeat {
		return
	}
	p.st.errorAt(p.entry, p.errs, format, args...)
}

// pedwarn reports what gcc warns of and takes for an error only with
// -pedantic-errors.
func (p *initPlanner) pedwarn(format string, args ...any) {
	if p.repeat {
		return
	}
	outer := p.st.enter(p.entry.Pos, p.errs)
	p.st.report(p.errs, ifPedantic, format, args...)
	p.st.leave(outer, p.errs)
}

// excess drops the next value in c, for which the object of type t has no
// member left: it is checked and not evaluated, as in gcc. Only an array takes
// excess values in braces, for which gcc knows the type they would have.
func (p *initPlanner) excess(t initType, c *initCursor) {
	e := c.peek()
	what := "array"
	if t.kind == TypeStruct {
		if what = "struct"; p.isUnion(t) {
			what = "union"
		}
		if e.Children[0].Kind == KindInitList {
			p.errorf("extra brace group at end of initializer")
		}
	}
	if !p.repeat {
		if t.kind == TypeIntArray && !initTypeOf(t.ct.Pointee).isAggregate() {
			checkExpr(scalarInit(e.Children[0], false, p.st, p.errs), p.st, p.errs)
		} else {
			checkExcessInit(e, p.st, p.errs)
		}
	}
	p.pedwarn("excess elements in %s initializer", what)
	c.pos++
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
		if l := &p.leaves[i]; l.Expr != nil && l.Count == 0 && l.Off >= off && l.Off < off+size {
			l.Expr = nil
			delete(p.scalars, l.key())
		}
	}
	p.punch(off, size)
	p.copied = without(p.copied, off, size)
}

// dropScalars forgets the leaves for the n scalars of size bytes from off on,
// which a range designator initializes again. Unlike drop it leaves alone what
// only starts where one of them is: of a string that initialized the array
// they are in, the rest remains.
func (p *initPlanner) dropScalars(off, n, size int, isStruct bool) {
	if off >= p.end {
		return
	}
	for i := range p.leaves {
		l := &p.leaves[i]
		if l.Expr == nil || l.Count > 0 || !l.plain(isStruct) {
			continue
		}
		if at := l.Off - off; at >= 0 && at%size == 0 && at/size < n {
			l.Expr = nil
			delete(p.scalars, l.key())
		}
	}
	p.punchScalars(off, n*size, isStruct)
}

// plain reports whether the leaf is the value of a scalar that is not a
// bit-field: one that is a struct (a complex number) if isStruct.
func (l *initLeaf) plain(isStruct bool) bool {
	return !l.IsStr && l.Bits == nil && (l.Type == TypeStruct) == isStruct
}

// punch takes the objects that start in [off, off+size) out of the runs, as
// drop takes out the other leaves.
func (p *initPlanner) punch(off, size int) {
	p.punchIf(off, size, func(*initLeaf) bool { return true })
}

// punchScalars is punch for the runs of plain scalars only.
func (p *initPlanner) punchScalars(off, size int, isStruct bool) {
	p.punchIf(off, size, func(r *initLeaf) bool { return r.plain(isStruct) })
}

func (p *initPlanner) punchIf(off, size int, which func(*initLeaf) bool) {
	if off >= p.runEnd || size <= 0 {
		return
	}
	for _, i := range p.runs[:len(p.runs):len(p.runs)] {
		r := &p.leaves[i]
		if r.Expr == nil || !which(r) {
			continue
		}
		if first, last := (span{off: r.Off, stride: r.Stride, count: r.Count}).within(off, size); first <= last {
			p.split(i, first, last)
		}
	}
}

// punchAt takes the object with this key out of the runs of scalars or, if
// isStruct, of struct values: another initializer is taking its place.
func (p *initPlanner) punchAt(key [2]int, isStruct bool) {
	if key[0] >= p.runEnd {
		return
	}
	for _, i := range p.runs[:len(p.runs):len(p.runs)] {
		r := &p.leaves[i]
		at := key[0] - r.Off
		if r.Expr == nil || r.IsStr || (r.Type == TypeStruct) != isStruct || r.key()[1] != key[1] ||
			at < 0 || at%r.Stride != 0 || at/r.Stride >= r.Count {
			continue
		}
		p.split(i, at/r.Stride, at/r.Stride)
	}
}

// split takes the objects first to last out of the run p.leaves[i]. What is
// left of the run in front of them stays where it is; what is left behind
// them becomes a run of its own.
func (p *initPlanner) split(i, first, last int) {
	r := p.leaves[i]
	if p.leaves[i].Count = first; first == 0 {
		p.leaves[i].Expr = nil
	}
	if rest := r.Count - last - 1; rest > 0 {
		// The rest keeps the place of the run in the order of the leaves.
		r.Off, r.Count = r.Off+(last+1)*r.Stride, rest
		p.runs = append(p.runs, len(p.leaves))
		p.leaves = append(p.leaves, r)
		p.resort = true
	}
}

// spread makes runs of the leaves from index at on, which initialize the
// object of stride bytes at off: each then initializes n objects. picks are
// the unions in that object that a member was picked in. It cannot if one of
// the leaves is a run already, and then reports false.
func (p *initPlanner) spread(at, off, n, stride int, picks []unionKey) bool {
	for _, l := range p.leaves[at:] {
		if l.Expr != nil && l.Count > 0 {
			return false
		}
	}
	for i := at; i < len(p.leaves); i++ {
		l := &p.leaves[i]
		if l.Expr == nil {
			continue
		}
		l.Count, l.Stride = n, stride
		// Only what punchAt leaves of the run stands for the first object.
		if j, ok := p.scalars[l.key()]; ok && j == i {
			delete(p.scalars, l.key())
		}
		if j, ok := p.structs[l.Off]; ok && j == i {
			delete(p.structs, l.Off)
		}
		p.runs = append(p.runs, i)
	}
	p.runEnd = max(p.runEnd, off+n*stride)
	p.end = max(p.end, off+n*stride)
	s := span{off: off, stride: stride, count: n}
	for _, key := range picks {
		if s.picked == nil {
			s.picked = make(map[unionKey]int)
		}
		s.picked[key] = p.picked[key]
	}
	p.spans = append(p.spans, s)
	return true
}

// A span is a range of count elements of stride bytes, the first at off.
// picked has the members that the value of the range picked in the unions of
// the first element: the other elements have the same, while p.picked knows
// only what was picked in them since.
//
// In p.copied the elements are structs with the tag, the first size bytes of
// every stride.
type span struct {
	off, stride, count int
	picked             map[unionKey]int
	size               int
	tag                string
}

// within returns the first and the last of the elements of the span that
// start in [off, off+size): there are none if first is greater than last.
func (s span) within(off, size int) (first, last int) {
	before, through := off-s.off, off+size-1-s.off
	if through < 0 {
		return 0, -1
	}
	if before > 0 {
		first = (before + s.stride - 1) / s.stride
	}
	return first, min(s.count-1, through/s.stride)
}

// without returns the spans less the elements that start in [off, off+size).
func without(spans []span, off, size int) []span {
	for i := 0; i < len(spans); i++ {
		s := spans[i]
		first, last := s.within(off, size)
		if first > last {
			continue
		}
		rest := spans[i+1:]
		spans = spans[:i:i]
		if first > 0 {
			spans = append(spans, span{off: s.off, stride: s.stride, count: first, size: s.size, tag: s.tag})
		}
		if last < s.count-1 {
			spans = append(spans, span{off: s.off + (last+1)*s.stride, stride: s.stride, count: s.count - last - 1, size: s.size, tag: s.tag})
		}
		i = len(spans) - 1
		spans = append(spans, rest...)
	}
	return spans
}

// pickedMember returns the member that was initialized last in the union
// with this key, if any.
func (p *initPlanner) pickedMember(key unionKey) (int, bool) {
	idx, ok := p.picked[key]
	for i := len(p.spans) - 1; i >= p.pickedAt[key]; i-- {
		s := p.spans[i]
		if at := key.off - s.off; at >= 0 && at < s.stride*s.count {
			// The value of the range is what the union has.
			idx, ok = s.picked[unionKey{key.off - at/s.stride*s.stride, key.tag}]
			break
		}
	}
	return idx, ok
}

// add appends a leaf that covers size bytes and returns its index.
func (p *initPlanner) add(l initLeaf, size int) int {
	if l.Off+size > p.end {
		p.end = l.Off + size
	}
	l.Ranged = l.Ranged || p.ranged > 0
	l.seq = len(p.leaves)
	if l.Count > 0 {
		p.runs = append(p.runs, len(p.leaves))
		p.runEnd = max(p.runEnd, l.Off+l.Count*l.Stride)
	}
	p.leaves = append(p.leaves, l)
	return len(p.leaves) - 1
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
	if err == errTooLarge {
		p.tooLarge()
	} else if err != nil {
		p.errorf("initializer: %v", err)
	}
	return size
}

// tooLarge reports, once, an initializer that makes its object larger than
// any object can be.
func (p *initPlanner) tooLarge() {
	if !p.large {
		outer := p.repeat
		p.large, p.repeat = true, false
		p.errorf("initializer: %v", errTooLarge)
		p.repeat = outer
	}
}

// scalarInit strips the optional braces from the initializer of a scalar. The
// elements after the first are checked, not evaluated, and dropped with gcc's
// warning, which is one that ISO C requires; a complex object is a scalar
// here too, so "{1.0, 2.0}" gives it the real part 1. GCC warns about braces
// that are not those of the whole initializer.
func scalarInit(v *Node, whole bool, st *symTable, errs *[]string) *Node {
	for ; v.Kind == KindInitList; whole = false {
		if !whole {
			outer := st.enter(v.Pos, errs)
			st.warn("braces around scalar initializer")
			st.leave(outer, errs)
		}
		if len(v.Children) == 0 {
			return &Node{Kind: KindNum, Type: TypeInt}
		}
		if v.Children[0].Op != "" {
			*errs = append(*errs, "designator in the initializer of a scalar")
			return &Node{Kind: KindNum, Type: TypeInt}
		}
		for _, excess := range v.Children[1:] {
			checkExcessInit(excess, st, errs)
			st.report(errs, ifPedantic, "excess elements in scalar initializer")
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
	p.bits(t, off, v, nil, true)
}

// bits initializes a scalar, the member f if that is not nil. whole: v is all
// of the initializer of an object.
func (p *initPlanner) bits(t initType, off int, v *Node, f *StructField, whole bool) {
	var unreported []string
	errs := p.errs
	if p.repeat {
		errs = &unreported
	}
	v = scalarInit(v, whole, p.st, errs)
	p.check(v)
	if v.Type == TypeVoid {
		// checkValues, which reports this elsewhere, does not look into the
		// initializer of an aggregate.
		p.errorf("void value not ignored as it ought to be")
		return
	}
	if v.Type == TypeStruct && !isComplex(v) {
		p.errorf("scalar initialized from a struct")
		return
	}
	v = p.converted(v, t.ct)
	if !p.repeat {
		if f != nil && f.IsBitField {
			p.st.intoBits = f.BitWidth
		}
		p.st.checkConversion(t.ct, v, "initialization", p.errs)
	}
	l := initLeaf{Off: off, Type: t.kind, Tag: t.tag, Expr: v}
	if p.inList {
		l.Literal = p.st.literalValue(v, nil)
	} else {
		l.Literal = p.st.literalValue(v, t.ct)
	}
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
	p.punchAt(key, l.Type == TypeStruct)
	p.scalars[key] = p.add(l, size)
}

// converted returns v converted to the type ct if one of the two is complex or
// a vector: the same node each time that a range designator repeats v.
func (p *initPlanner) converted(v *Node, ct *CType) *Node {
	if cast, ok := p.casts[v]; ok {
		return cast
	}
	errs := p.errs
	if p.repeat {
		errs = &[]string{}
	}
	value := v
	if p.st.convertComplex(&v, ct, "initialization", errs) != value {
		p.casts[value] = v
	}
	return v
}

// literalValue returns the value in n if n is a compound literal of a scalar
// type, else nil. A compound literal is an lvalue, which is no constant; only
// where it is a whole initializer of a static object GCC puts the value in
// its place, as it does for an array: "int x = (int){3};", but not in
// "(int){3} + 1". In a brace-enclosed list the literal may be of any type
// (ct is nil), elsewhere only of the type ct of the object, but may be the
// operand that a constant condition selects.
func (st *symTable) literalValue(n *Node, ct *CType) *Node {
	if n.Kind == KindTernary && ct != nil {
		c, ok := st.evalConst(n.Children[0])
		if !ok || c.weak {
			return nil
		}
		arm := n.Children[2]
		if c.isTrue() {
			arm = n.Children[1]
		}
		n = arm
	}
	if n.Kind != KindCompoundLit || n.Init == nil || len(n.Init.Leaves) != 1 || n.Type == TypeStruct || n.Type == TypeIntArray ||
		ct != nil && !compatible(unqualified(typeOf(n)), unqualified(ct)) {
		return nil
	}
	l := &n.Init.Leaves[0]
	v := l.Expr
	if l.Literal != nil {
		v = l.Literal
	}
	if v.Type != n.Type {
		v = &Node{Pos: v.Pos, Kind: KindCast, Type: n.Type, CT: n.CT, Children: []*Node{v}}
	}
	return v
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
				p.pedwarn("initializer-string for array of '%s' is too long", charTypeNames[t.elemKind()])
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
	if vectorCT(t.ct) != nil && vectorNode(v) != nil {
		v = p.converted(v, t.ct)
	}
	if v.Kind == KindCompoundLit && v.Type == TypeIntArray && t.kind == TypeIntArray {
		// GNU C: a compound literal of the array's type in the place of its
		// brace-enclosed list, for an object with static storage.
		lit := typeOf(v)
		if t.count >= 0 && t.count != lit.Len || !compatible(unqualified(t.ct.Pointee), unqualified(lit.Pointee)) {
			return false // an array of another type: a pointer, for what takes one
		}
		if !p.isStatic && p.st.locals != nil { // a compound literal outside a function is static
			p.errorf("array initialized from non-constant array expression")
			c.pos++
			return true
		}
	}
	if v.Kind == KindCompoundLit && v.Type == t.kind && (t.kind == TypeIntArray || v.StructTag == t.tag) && (p.isStatic || t.kind == TypeIntArray) {
		// Static storage needs the values themselves.
		if !v.Constexpr {
			p.pedwarn("initializer element is not constant")
		}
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
		p.structs[off] = p.add(initLeaf{Off: off, Type: TypeStruct, Tag: t.tag, Expr: v}, size)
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
			p.errorf("struct '%s' not defined", writtenTag(t.tag))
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
				p.excess(t, c) // what follows may have a designator
				continue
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
	p.flexibleMember(t, mt, off, f, c.peek().Children[0])
	if t.kind == TypeIntArray {
		p.elems++
		defer func() { p.elems-- }()
	}
	p.value(mt, moff, f, c)
}

// flexibleMember checks the initializer v of member f, of type mt, of the
// struct of type t at off, if f is a flexible array member. Only an object
// that is allocated once can be made longer by its initializer, which is an
// extension, and gcc takes no values for the member of a struct in another
// object.
func (p *initPlanner) flexibleMember(t, mt initType, off int, f *StructField, v *Node) {
	if f == nil || !f.IsFlexArray {
		return
	}
	isString := func(v *Node) bool { return v.Kind == KindStrLit && mt.takesString(v) }
	nested := off != 0 || p.top.kind != TypeStruct || p.top.tag != t.tag
	switch {
	case !p.isStatic && p.st.locals != nil: // a compound literal outside a function is static
		p.errorf("non-static initialization of a flexible array member")
	case v.Kind == KindInitList && len(v.Children) == 0:
	case isString(v) || v.Kind == KindInitList && len(v.Children) == 1 && v.Children[0].Op == "" && isString(v.Children[0].Children[0]):
		if p.elems > 0 {
			p.errorf("initialization of flexible array member in a nested context")
		} else if !nested {
			p.pedanticFlexible()
		}
	case nested:
		p.errorf("initialization of flexible array member in a nested context")
	default:
		p.pedanticFlexible()
	}
}

func (p *initPlanner) pedanticFlexible() {
	if !p.flexible {
		p.flexible = true
		p.st.report(p.errs, ifPedantic, "initialization of a flexible array member")
	}
}

// locate returns type and offset of subobject idx of t.
func (p *initPlanner) locate(t initType, off, idx int) (initType, int, *StructField) {
	defs := p.st.structDefs
	if t.kind == TypeIntArray {
		et := initTypeOf(t.ct.Pointee)
		size := p.sizeOf(et)
		if size > 0 && idx > (math.MaxInt64-off)/size-1 {
			// The element would end beyond the largest object there is; an
			// array without a bound, or a flexible array member, gets here.
			p.tooLarge()
			idx = 0
		}
		return et, off + idx*size, nil
	}
	sd := defs[t.tag]
	f := &sd.Fields[idx]
	if sd.IsUnion {
		// Only the member initialized last counts.
		key := unionKey{off, t.tag}
		if last, ok := p.pickedMember(key); ok && last != idx {
			p.drop(off, sd.mustSize())
		}
		p.picked[key], p.pickedAt[key] = idx, len(p.spans)
		if p.ranged > 0 {
			p.picks = append(p.picks, key)
		}
	}
	return initTypeOf(fieldCType(f)), off + f.mustOffset(), f
}

// value initializes an object of type t from the next value in c, which has
// no designator left.
func (p *initPlanner) value(t initType, off int, f *StructField, c *initCursor) {
	v := c.peek().Children[0]
	switch {
	case f != nil && f.Name == vectorMember && v.Kind == KindInitList:
		p.errorf("braces around the elements of a vector")
		c.pos++
	case !t.isAggregate():
		p.bits(t, off, v, f, false)
		c.pos++
	case v.Kind == KindInitList:
		p.braced(t, off, v)
		c.pos++
	case p.whole(t, off, v, c):
	default:
		// Brace elision: the subaggregate reads on in the enclosing list.
		p.enter(t, off)
		before := c.pos
		p.members(t, off, c, false, 0)
		if c.pos == before {
			p.excess(t, c) // an object without members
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
		if e.Dim2 > 0 {
			return p.rangeOf(t, off, e, c)
		}
	case t.kind == TypeStruct && e.Op == ".":
		sd := defs[t.tag]
		if sd == nil {
			p.errorf("struct '%s' not defined", writtenTag(t.tag))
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

	return p.selected(t, off, idx, e, through, c)
}

// A range designator whose value is not all that its elements get, as in
// "[0 ... 9].x = 1", is applied to the elements one by one. maxApplied is the
// largest number of elements of such a range, maxRange that of the elements
// that then need leaves of their own: most do not (see merge).
const (
	maxApplied = 1 << 24
	maxRange   = 1 << 20
)

// rangeOf applies the range designator e, "[first ... last]", to the array t:
// every element takes the value of e, and only the last one goes on with the
// values that follow e in c, as the element of a plain "[last]" would.
//
// The value is applied once where that is all there is to do, to a scalar or
// as a braced list: the leaves it makes become runs, so that a range costs
// what one element costs however long it is. Otherwise it is applied to each
// element, quietly to all but the last, and merge makes runs of the leaves
// that are the same from one element to the next.
func (p *initPlanner) rangeOf(t initType, off int, e *Node, c *initCursor) int {
	first, last := e.Val, e.Val+e.Dim2
	if t.count >= 0 && last >= t.count {
		p.errorf("array index range [%d ... %d] out of bounds (size %d)", first, last, t.count)
		return -1
	}
	if t.count < 0 {
		_, _, err := layoutOf(arrayCType(t.ct.Pointee, last+1), p.st.structDefs)
		if last+1 <= 0 {
			err = errTooLarge
		}
		if err == errTooLarge {
			p.tooLarge()
			return -1
		} else if err != nil {
			p.errorf("initializer: %v", err)
			return -1
		}
	}
	p.ranged++
	defer func() { p.ranged-- }()
	mt, moff, _ := p.locate(t, off, first)
	each := func(from, to int) bool {
		outer := p.repeat
		defer func() { p.repeat = outer }()
		stride := p.sizeOf(mt)
		// The leaves from index base on are those of the n elements before
		// idx; kept counts the elements that have leaves of their own.
		base, n, kept := 0, 0, 0
		for idx := from; idx <= to; idx++ {
			if limit := maxApplied; kept >= maxRange || to-from >= limit {
				if kept >= maxRange {
					limit = maxRange
				}
				p.repeat = outer
				p.errorf("array index range [%d ... %d] is too large: its value is one that has to be applied to each of more than %d elements",
					first, last, limit)
				return false
			}
			at, runs, picks := len(p.leaves), len(p.runs), len(p.picks)
			p.repeat, p.inRange = true, true
			p.selected(t, off, idx, e, false, &initCursor{list: []*Node{e}})
			if len(p.runs) != runs || len(p.picks) != picks || stride <= 0 {
				n = 0
			} else if n > 0 && p.merge(base, at, n, stride) {
				n++
				continue
			} else {
				base, n = at, 1
			}
			kept++
		}
		return true
	}
	if v := e.Children[0]; v.Kind != KindInitEntry && (!mt.isAggregate() || v.Kind == KindInitList) {
		// The value is all that an element gets and all that the entry is:
		// applied to the first element, its leaves become runs.
		size, n, at, picked := p.sizeOf(mt), e.Dim2+1, len(p.leaves), len(p.picks)
		if size <= 0 {
			return -1 // reported
		}
		if mt.isAggregate() {
			p.drop(moff, n*size)
		} else {
			p.dropScalars(moff, n, size, mt.kind == TypeStruct)
		}
		p.inRange = true
		if p.selected(t, off, first, e, false, &initCursor{list: []*Node{e}}) < 0 {
			return -1
		}
		c.pos++
		if !p.spread(at, moff, n, size, p.picks[picked:]) && !each(first+1, last) { // a range inside the value
			return -1
		}
		p.picks = p.picks[:picked]
		if !p.isStatic && mt.kind == TypeStruct && !p.constant(p.leaves[at:]) {
			p.copied = append(p.copied, span{off: moff, stride: size, count: n, size: size, tag: mt.tag})
		}
		return last
	}
	// Designators follow, or the value may be the first of several that the
	// element takes: those belong to the last element.
	if !each(first, last-1) {
		return -1
	}
	p.inRange = true
	if p.selected(t, off, last, e, false, c) < 0 {
		return -1
	}
	return last
}

// merge makes one group of two groups of leaves if it can: those from index
// at on, which a range designator made for one element, and those from base
// to at, which it made in the same way for the n elements of stride bytes
// before that one. The first group then becomes runs of n+1 objects and the
// second goes; it stays, and merge reports false, where the leaves are not
// the same ones stride bytes on.
func (p *initPlanner) merge(base, at, n, stride int) bool {
	live := func(from, to int) (idx []int) {
		for i := from; i < to; i++ {
			if p.leaves[i].Expr != nil {
				idx = append(idx, i)
			}
		}
		return idx
	}
	prev, next := live(base, at), live(at, len(p.leaves))
	if len(prev) == 0 || len(prev) != len(next) {
		return false
	}
	for k, i := range prev {
		a, b := p.leaves[i], p.leaves[next[k]]
		if b.Count != 0 || n == 1 && a.Count != 0 {
			return false
		}
		if n == 1 {
			a.Count, a.Stride = 1, stride
		}
		a.Off += n * stride
		b.Count, b.Stride, b.seq = a.Count, a.Stride, a.seq
		if a != b || a.Count != n || a.Stride != stride {
			return false
		}
	}
	// Like spread: the maps do not know the objects of a run.
	forget := func(i int) {
		l := &p.leaves[i]
		if j, ok := p.scalars[l.key()]; ok && j == i {
			delete(p.scalars, l.key())
		}
		if j, ok := p.structs[l.Off]; ok && j == i {
			delete(p.structs, l.Off)
		}
	}
	for _, i := range next {
		forget(i)
	}
	p.leaves = p.leaves[:at]
	for _, i := range prev {
		l := &p.leaves[i]
		if n == 1 {
			forget(i)
			p.runs = append(p.runs, i)
		}
		l.Count, l.Stride = n+1, stride
		p.runEnd = max(p.runEnd, l.Off+l.Count*stride)
	}
	return true
}

// constant reports whether the values of the leaves are all constants.
func (p *initPlanner) constant(leaves []initLeaf) bool {
	for _, l := range leaves {
		if l.Expr == nil || l.IsStr {
			continue
		}
		if _, ok := p.st.evalConst(l.Expr); !ok {
			return false
		}
	}
	return true
}

// enter is called before a part of the object of type t at off is
// initialized. If the object is one in copied, that makes it all zero first,
// as in gcc: "{ [0 ... 2] = { n, n }, [1].y = 5 }" makes the second element
// { 0, 5 }.
func (p *initPlanner) enter(t initType, off int) {
	if t.kind != TypeStruct {
		return
	}
	for _, s := range p.copied {
		if at := off - s.off; s.tag == t.tag && at >= 0 && at%s.stride == 0 && at/s.stride < s.count {
			p.drop(off, s.size)
			return
		}
	}
}

// copy records in copied the struct of type t and size bytes at off: one more
// of the last span where it is the next of them.
func (p *initPlanner) copy(t initType, off, size int) {
	if n := len(p.copied); n > 0 {
		last := &p.copied[n-1]
		stride := last.stride
		if last.count == 1 {
			stride = off - last.off
		}
		if last.tag == t.tag && last.size == size && stride >= size && off == last.off+last.count*stride {
			last.stride, last.count = stride, last.count+1
			return
		}
	}
	p.copied = append(p.copied, span{off: off, stride: size, count: 1, size: size, tag: t.tag})
}

// constantArray reports the value v that a range designator gives to an array
// when the leaves it made are not all constants: gcc copies such a value from
// one element to the next, which it can do with a struct and not with an
// array ("int a[2][2] = { [0 ... 1] = { x, 2 } };").
func (p *initPlanner) constantArray(v *Node, leaves []initLeaf) {
	if p.isStatic || v.Kind != KindInitList && v.Kind != KindCompoundLit {
		return // a static object has constants only
	}
	if v.Kind == KindCompoundLit || !p.constant(leaves) {
		p.errorf("array initialized from non-constant array expression")
	}
}

// selected applies the entry e, whose first designator selects member idx of
// t, as designated does.
func (p *initPlanner) selected(t initType, off, idx int, e *Node, through bool, c *initCursor) int {
	mt, moff, f := p.locate(t, off, idx)
	next := e.Children[0]
	if through {
		next = e
	}
	p.flexibleMember(t, mt, off, f, next)
	if t.kind == TypeIntArray {
		p.elems++
		defer func() { p.elems-- }()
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
		if mt.kind == TypeStruct {
			p.punchAt([2]int{moff, 0}, true)
		}
		p.enter(mt, moff)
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
	inRange, start := p.inRange, len(p.leaves)
	p.inRange = false
	p.value(mt, moff, f, c)
	if inRange && mt.kind == TypeIntArray {
		p.constantArray(next, p.leaves[start:])
	}
	if inRange && mt.kind == TypeStruct && next.Kind == KindInitList && !p.isStatic && !p.constant(p.leaves[start:]) {
		p.copy(mt, moff, p.sizeOf(mt))
	}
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
	name = writtenName(name) // for the messages
	defer func(old bool) { st.constObjects = old }(st.constObjects)
	st.constObjects = true
	plan.copyConstStructs(st)
	for i := range plan.Leaves {
		l := &plan.Leaves[i]
		if l.IsStr || l.Const != nil {
			continue
		}
		if l.Literal != nil {
			outer := st.enter(l.Expr.Pos, errs)
			st.report(errs, ifPedantic, "initializer element is not constant")
			st.leave(outer, errs)
			l.Expr = l.Literal
		}
		st.foldedCall = false
		v, isConst := st.evalConst(l.Expr)
		if isConst {
			outer := st.enter(l.Expr.Pos, errs)
			st.reportLoose(l.Expr, st.foldedCall || st.shownWideShift(l.Expr), "initializer element is not a constant expression", errs)
			st.leave(outer, errs)
		}
		if isConst && l.Bits == nil {
			v, isConst = v.convert(l.Expr.Type, l.Type)
		} else if isConst {
			to := TypeLong // putBits keeps the bits of the field
			if l.Type == TypeBool {
				to = TypeBool // which a value becomes by comparing it with 0
			}
			v, isConst = v.convert(l.Expr.Type, to)
			isConst = isConst && v.minus == ""
			if isConst && (v.isAddr() || v.code != "") && (l.Bits.BitWidth != 64 || l.Bits.BitOffset != 0) {
				// The linker fills in 64 bits at a byte: no less, nowhere else.
				st.errorAt(l.Expr, errs, "global '%s': initializer element is not computable at load time: "+
					"an address in the bit-field '%s'", name, l.Bits.Name)
				return false
			}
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
	first := map[*Node]lval{} // where the value of a range designator is, once stored
	for _, l := range plan.Leaves {
		if l.IsStr {
			g.genInitRun(base, l, func(base IRAddr) { g.genInitString(base, l) })
			continue
		}
		dst := lval{ct: flatCType(l.Type, nil, l.Tag), base: base, off: l.Off, bf: l.Bits}
		src, stored := first[l.Expr]
		if l.Ranged && !stored {
			first[l.Expr] = dst
		}
		var val IRAddr
		if stored {
			val = g.loadLVal(src)
		} else {
			val = g.genExprAs(l.Expr, l.Type)
		}
		g.genInitRun(base, l, func(base IRAddr) {
			dst.base = base
			g.storeLVal(dst, val)
		})
	}
}

// genInitRun emits what store does for the leaf, whose object is at its
// offset from base, once for each object of the run if the leaf is one.
func (g *irGen) genInitRun(base IRAddr, l initLeaf, store func(base IRAddr)) {
	const unrolled = 8
	if l.Count <= unrolled {
		for i := 0; i < max(l.Count, 1); i++ {
			store(g.addOffset(base, i*l.Stride))
		}
		return
	}
	off, more := g.newTemp(), g.newTemp()
	loop := g.newLabel()
	g.emit(Quad{Op: IRCopy, Dst: off, Src1: constAddr(0)})
	g.emitLabel(loop)
	store(g.binTemp(IRAdd, base, off))
	g.emit(Quad{Op: IRAdd, Dst: off, Src1: off, Src2: constAddr(l.Stride)})
	g.emit(Quad{Op: IRLt, Dst: more, Src1: off, Src2: constAddr(l.Count * l.Stride)})
	g.emit(Quad{Op: IRJumpT, Src1: more, Extra: loop})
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
	if size := max(plan.Size, gbl.Size); size > maxInitData {
		panic(layoutError{err: errInitData(size)}) // a compound literal: planInit reports the others
	}
	buf := make([]byte, max(plan.Size, gbl.Size))
	put := func(off, size int, v uint64) {
		for i := 0; i < size; i++ {
			buf[off+i] = byte(v >> (8 * uint(i)))
		}
	}
	symbols := map[*Node]string{} // of the value of a range designator
	for _, l := range plan.Leaves {
		if l.IsStr {
			for i, off := 0, l.Off; i < max(l.Count, 1); i, off = i+1, off+l.Stride {
				clear(buf[off : off+l.Len])
				copy(buf[off:off+l.Len], l.Expr.Name)
			}
			continue
		}
		v := *l.Const
		symbol := ""
		if v.code == "" && v.isAddr() {
			// One object for the address that a range gives to all its elements.
			if symbol = symbols[l.Expr]; symbol == "" {
				symbol = g.constSymbol(v)
			}
			if l.Ranged {
				symbols[l.Expr] = symbol
			}
		}
		size, _ := scalarSize(l.Type)
		for i, off := 0, l.Off; i < max(l.Count, 1); i, off = i+1, off+l.Stride {
			switch {
			case v.minus != "":
				gbl.InitRelocs = append(gbl.InitRelocs, InitReloc{ByteOff: off, Label: g.labelsFunc(v.code, v.minus),
					Code: "user_" + v.code, Minus: "user_" + v.minus, Size: size, Addend: v.ival})
			case v.code != "":
				gbl.InitRelocs = append(gbl.InitRelocs,
					InitReloc{ByteOff: off, Label: g.labelFunc(v.code), Code: "user_" + v.code, Addend: v.ival})
			case v.isAddr():
				gbl.InitRelocs = append(gbl.InitRelocs, InitReloc{ByteOff: off, Label: symbol, Addend: v.ival})
			case l.Bits != nil:
				putBits(buf[off:], l.Bits, uint64(v.ival))
			case v.cplx:
				putComplexConst(buf[off:], l.Tag, v)
			case isFPType(l.Type):
				putFPConst(buf[off:], l.Type, v.fval)
			case size == 16:
				put(off, 8, uint64(v.ival))
				put(off+8, 8, uint64(v.hi))
			default:
				put(off, size, uint64(v.ival))
			}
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
	if name, ok := g.staticLits[v.lit]; ok {
		return name
	}
	if v.lit.Kind == KindStrLit {
		// One object for a literal, also where the value of a const pointer
		// to it initializes another object (constobject.go), and one for all
		// literals of the same characters, whose addresses evalConst takes
		// for equal (sameLiteral).
		same := IRStrLit{Content: v.lit.Name, Elem: strElem(v.lit)}
		label, ok := g.staticStrs[same]
		if !ok {
			label = fmt.Sprintf("str%d", len(g.prog.StrLits))
			same.Label = label
			g.prog.StrLits = append(g.prog.StrLits, same)
			same.Label = ""
			if g.staticStrs == nil {
				g.staticStrs = make(map[IRStrLit]string)
			}
			g.staticStrs[same] = label
		}
		g.staticLits[v.lit] = label
		return label
	}
	name := fmt.Sprintf("__static_lit%d", len(g.staticLits))
	g.staticLits[v.lit] = name
	lit := *v.lit
	lit.Name, lit.IsStatic = name, true
	g.addGlobal(&lit, name)
	return name
}
