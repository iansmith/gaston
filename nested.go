package main

import (
	"fmt"
	"slices"
	"strings"
)

// nested.go: functions defined in the body of another function (GNU C,
// "Nested Functions" in gcc's manual): the parser, and the scopes.
//
//	int outer(int n)
//	{
//		int twice(int k) { return k * n; }
//		return twice(2);
//	}
//
// The name of a nested function belongs to its block, like that of a variable,
// and its body sees what is declared in the enclosing functions up to there.
// "auto int twice(int);" declares one that the same block defines later.
//
// The passes after the parser see no function in another. The resolver of block
// scopes (blockscope.go) gives everything that a function and those nested in it
// declare names that are unique among all of them, and the functions names that
// are unique in the program. Then it puts each nested function behind the one it
// was in, with a declaration in its place, and the use of an outer variable is
// that of a name that the function itself does not declare. nestInfo connects
// them. How the code reaches the variables is told in nestedgen.go.

// nestInfo is what the compiler knows of a function that is nested in another
// or has one nested in it, and Node.Nest of its definition.
type nestInfo struct {
	parent   *nestInfo // of the function around it, nil for one of the file
	children []*nestInfo
	name     string       // unique in the program
	attrs    *SymbolAttrs // of a nested function: what all its declarations say
	label    string       // the name of its symbol by an asm label, or ""

	vars     map[string]bool      // what the function declares, by unique name
	captured map[string]bool      // the ones among them that functions in it use
	labels   map[string]bool      // its labels that a goto in a function in it goes to
	outer    map[string]*nestInfo // the labels of enclosing functions that this one names, and whose they are

	entries map[string]*symEntry // semcheck's, of what the function and the ones around it declare
	locals  map[string]localInfo // the IR generator's, likewise,
	statics map[string]string    // and the symbols of the static ones
	fn      *IRFunc
	chained bool // it is called with a static chain (linkNests)
}

// nest returns the nestInfo of n, which it makes if n has none.
func (n *Node) nest() *nestInfo {
	if n.Nest == nil {
		n.Nest = &nestInfo{}
	}
	return n.Nest
}

// ── the parser ───────────────────────────────────────────────────────────────

// nestState is what the parser knows of nested functions.
type nestState struct {
	blocks []map[string]*nestDecl // of each open block: the nested functions that it declares
	open   []nestSaved            // the enclosing functions of the one being parsed
}

// nestDecl is a nested function of a block.
type nestDecl struct {
	pos     srcPos // of its last declaration
	defined bool
	attrs   *SymbolAttrs
	label   string
}

// nestSaved is the state of the parser that belongs to the function being
// parsed and is set aside while it reads one in it.
type nestSaved struct {
	params    []*Node
	function  string
	funcNames []string
	inline    *inlineFunc
}

// inBlock reports whether the parser is in the body of a function. (The lexer
// may have read the next brace already.)
func (l *lexer) inBlock() bool { return len(l.outerPending) > 0 }

// bodyFollows reports whether the "{" that comes in the block top is that of a
// nested function: it stands behind a declarator that no "=" follows, or behind
// the declarations of old-style parameters. prev is the token before it.
func (l *lexer) bodyFollows(top *lexScope, prev int) bool {
	if len(l.scope.scopes) < 2 || top.aggregate || top.stmt != 0 || top.parens > 0 {
		return false
	}
	return top.inDecl && !top.initializer || l.old.cur != nil && prev == ';'
}

// nestScope returns the block that the function being declared belongs to: the
// innermost but for the body, whose brace may have been read.
func (l *lexer) nestScope() *lexScope {
	s := l.scope.scopes
	if top := s[len(s)-1]; top.body && l.prevTok == '{' {
		s = s[:len(s)-1]
	}
	return s[len(s)-1]
}

// hideIn takes name out of m until the end of the block b.
func hideIn[V any](b *lexScope, m map[string]V, name string) {
	old, had := m[name]
	delete(m, name)
	b.undo = append(b.undo, func() {
		now, declared := m[name]
		if had {
			m[name] = old
		} else {
			delete(m, name)
		}
		old, had = now, declared
	})
}

// nestedName enters the nested function that d declares into its block, and
// takes what the parser knows of other things of that name out of its tables
// until the end of the block.
func (l *lexer) nestedName(d *Declarator, defines bool) *nestDecl {
	block := l.nest.blocks[len(l.nest.blocks)-1]
	if known := block[d.Name]; known != nil {
		if defines && known.defined {
			l.Error(fmt.Sprintf("redefinition of '%s'", d.Name))
		}
		known.pos, known.defined = d.pos, known.defined || defines
		return known
	}
	b := l.nestScope()
	switch {
	case b.names[d.Name] == 0:
	case b.names[d.Name] == nameOther && l.sym.globals[d.Name] == nil && l.sym.funcs[d.Name] != nil:
		l.Error(fmt.Sprintf("static declaration of '%s' follows non-static declaration", d.Name))
	default:
		l.Error(fmt.Sprintf("'%s' redeclared as different kind of symbol", d.Name))
	}
	if b.names == nil {
		b.names = make(map[string]named)
	}
	b.names[d.Name] = nameOther
	if l.old.defs == nil {
		l.old.defs = make(map[string][]*CType)
	}
	if l.said == nil {
		l.said = make(map[string][]declAttr)
	}
	if l.copied == nil {
		l.copied = make(map[string][]declAttr)
	}
	hideIn(b, l.sym.funcs, d.Name)
	hideIn(b, l.sym.globals, d.Name)
	hideIn(b, l.sym.alignedFuncs, d.Name)
	hideIn(b, l.symAttrs, d.Name)
	hideIn(b, l.said, d.Name)
	hideIn(b, l.copied, d.Name)
	hideIn(b, l.linkage, d.Name)
	hideIn(b, l.asmLabels, d.Name)
	hideIn(b, l.old.defs, d.Name)
	known := &nestDecl{pos: d.pos, defined: defines, attrs: l.symbolAttrs(d.Name)}
	if block == nil {
		block = make(map[string]*nestDecl)
		l.nest.blocks[len(l.nest.blocks)-1] = block
	}
	block[d.Name] = known
	return known
}

// nestedPrototype is called with the declaration of a function that is not its
// definition. If it is that of a nested one, "auto int f(int);" in a block, it
// is entered into the block, and its nestInfo returned.
func (l *lexer) nestedPrototype(ds *DeclSpec, d *Declarator, ct *CType) *nestInfo {
	if !l.inBlock() || !ct.IsFuncType || ds.IsTypedef {
		return nil
	}
	if !ds.declaresNested(ct, true) {
		if known := l.nest.blocks[len(l.nest.blocks)-1][d.Name]; known != nil {
			l.Error(fmt.Sprintf("non-static declaration of '%s' follows static declaration", d.Name))
		}
		return nil
	}
	known := l.nestedName(d, false)
	if d.label != nil {
		known.label = d.label.name
	}
	return &nestInfo{attrs: known.attrs, label: known.label}
}

// nestedAttr reports whether n declares a nested function, which can have the
// attribute a though it is not global.
func (l *lexer) nestedAttr(n *Node, a declAttr) bool {
	if n.Kind != KindFunDecl || len(l.nest.blocks) == 0 || l.nest.blocks[len(l.nest.blocks)-1][n.Name] == nil {
		return false
	}
	switch a.kind {
	case attrSection, attrConstructor, attrDestructor, attrUsed:
		return true
	}
	return false
}

// isNestedFunction reports whether name is that of a nested function here.
func (l *lexer) isNestedFunction(name string) bool {
	return slices.ContainsFunc(l.nest.blocks, func(b map[string]*nestDecl) bool { return b[name] != nil })
}

// declaresNested reports whether a declaration in a block (block is true) of
// something of type ct is that of a nested function.
func (ds *DeclSpec) declaresNested(ct *CType, block bool) bool {
	return block && ct != nil && ct.IsFuncType && !ds.IsTypedef && !ds.isAuto && ds.automatic == "auto"
}

// beginNested is called with the head of a nested function's definition,
// before anything else looks at it.
func (l *lexer) beginNested(ds *DeclSpec, d *Declarator) {
	l.nest.open = append(l.nest.open, nestSaved{l.params, l.function, l.usedFuncNames, l.inline.current})
	l.inline.current = nil
	switch {
	case ds.IsStatic:
		l.Error(fmt.Sprintf("invalid storage class for function '%s'", d.Name))
	case ds.IsExtern:
		l.Error(fmt.Sprintf("nested function '%s' declared 'extern'", d.Name))
	case ds.constexprs > 0:
		// noConstexprFunction reports it.
	}
	ds.IsStatic, ds.IsExtern = false, false
	l.gnuC(d.pos, nestedFunction)
	l.nestedName(d, true)
}

// nestedAgain checks the definition n of a nested function against its
// declaration before.
func (l *lexer) nestedAgain(n *Node) {
	sig := l.sym.funcs[n.Name]
	if sig != nil && sig.typ != nil && n.Fn != nil &&
		!compatible(&CType{IsFuncType: true, Fn: sig.typ}, &CType{IsFuncType: true, Fn: n.Fn}) {
		l.Error(fmt.Sprintf("conflicting types for '%s'", n.Name))
	}
}

// endNested completes the definition n of a nested function.
func (l *lexer) endNested(n *Node) []*Node {
	last := len(l.nest.open) - 1
	saved := l.nest.open[last]
	l.nest.open = l.nest.open[:last]
	l.params, l.function, l.usedFuncNames, l.inline.current = saved.params, saved.function, saved.funcNames, saved.inline
	known := l.nest.blocks[len(l.nest.blocks)-1][n.Name]
	n.Nest = &nestInfo{attrs: known.attrs, label: known.label}
	n.IsStatic, n.OnDemand = true, true
	return []*Node{n}
}

func (l *lexer) beginNestBlock() { l.nest.blocks = append(l.nest.blocks, nil) }

// endNestBlock reports the nested functions that a block declares and does not
// define.
func (l *lexer) endNestBlock() {
	last := len(l.nest.blocks) - 1
	block := l.nest.blocks[last]
	l.nest.blocks = l.nest.blocks[:last]
	var missing []string
	for name, known := range block {
		if !known.defined {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	for _, name := range missing {
		l.at(block[name].pos, func() { l.Error(fmt.Sprintf("nested function '%s' declared but never defined", name)) })
	}
}

// ── scopes ───────────────────────────────────────────────────────────────────

// nestResolver is the part of scopeResolver that is about nested functions.
type nestResolver struct {
	cur    *nestInfo            // of the function being resolved, if it has some or is one
	owner  map[string]*nestInfo // unique name -> the function that declares it
	lifted []*Node              // the nested definitions of the current function of the file
	n      int                  // the last number given to a name in such a function
	labels map[string]string    // the symbols of nested functions with an asm label
}

// hasNested reports whether a function is defined in n.
func hasNested(n *Node) bool {
	if n == nil {
		return false
	}
	for _, c := range n.Children {
		if c != nil && c.Kind == KindFunDecl && !c.IsExtern || hasNested(c) {
			return true
		}
	}
	return n.TypeofExpr != nil && hasNested(n.TypeofExpr)
}

// begin prepares r for the definition fn of the file.
func (r *nestResolver) begin(fn *Node) (nested bool) {
	r.cur, r.owner, r.lifted = nil, nil, nil
	if !hasNested(fn.Children[len(fn.Children)-1]) {
		return false
	}
	r.cur, r.owner = fn.nest(), make(map[string]*nestInfo)
	r.cur.name = fn.Name
	return true
}

// declared notes that the current function declares the unique name.
func (r *nestResolver) declared(name string) {
	if r.cur == nil {
		return
	}
	if r.cur.vars == nil {
		r.cur.vars = make(map[string]bool)
	}
	r.cur.vars[name], r.owner[name] = true, r.cur
}

// used notes a use of the unique name.
func (r *nestResolver) used(name string) {
	if o := r.owner[name]; o != nil && o != r.cur {
		if o.captured == nil {
			o.captured = make(map[string]bool)
		}
		o.captured[name] = true
	}
}

// nestedFunction resolves the nested function that n declares or defines, and
// returns what stays in its place.
func (r *scopeResolver) nestedFunction(n *Node) *Node {
	src, scope := n.Name, r.scopes[len(r.scopes)-1]
	name, known := scope[src]
	if !known {
		r.next++
		name = fmt.Sprintf("%s.%d", src, r.next)
		if r.operand {
			r.st.nestedNames++
			name = fmt.Sprintf("%s.typeof%d", src, r.st.nestedNames)
		} else {
			r.st.symAttrs[name] = n.Nest.attrs
			if n.Nest.label != "" {
				r.nests.labels[name] = n.Nest.label
			}
		}
		scope[src] = name
	}
	n.Name = name
	proto := *n
	proto.IsExtern, proto.IsStatic = true, true
	proto.Children = nil
	params := n.Children
	if !n.IsExtern {
		params = params[:len(params)-1]
	}
	for _, p := range params {
		c := *p
		proto.Children = append(proto.Children, &c)
	}
	if n.IsExtern || r.operand {
		return &proto
	}

	outer := r.nests.cur
	in := n.Nest
	n.SectionName = in.attrs.Section
	if n.Target == nil {
		n.Target = in.attrs.target
	}
	in.name, in.parent = name, outer
	outer.children = append(outer.children, in)
	r.nests.cur = in
	r.nests.lifted = append(r.nests.lifted, n)
	r.push()
	for _, p := range params {
		if p.Name != "" && p.Name != "..." {
			r.declare(p, false)
		}
	}
	r.block(n.Children[len(n.Children)-1])
	r.pop()
	r.nests.cur = outer
	r.nestedLabels(n)
	return &proto
}

// nestedLabels finds the labels of enclosing functions that the nested function
// n names: those that a block declares with __label__, whose names no label of
// another block has (locallabel.go). It is called before the enclosing ones are
// complete: linkLabels finds their owners.
func (r *scopeResolver) nestedLabels(n *Node) {
	own := make(map[string]bool)
	eachLabel(n, func(l *Node) {
		if l.Kind == KindLabel {
			own[l.Name] = true
		}
	})
	eachLabel(n, func(l *Node) {
		if l.Kind != KindLabel && !own[l.Name] && strings.Contains(l.Name, ".") {
			if n.Nest.outer == nil {
				n.Nest.outer = make(map[string]*nestInfo)
			}
			n.Nest.outer[l.Name] = nil
		}
	})
}

// linkLabels connects the labels that nested functions name with the functions
// that define them. fns are the function of the file and those in it.
func (r *scopeResolver) linkLabels(fns []*Node) {
	owner := make(map[string]*nestInfo)
	for _, fn := range fns {
		eachLabel(fn, func(l *Node) {
			if l.Kind != KindLabel || !strings.Contains(l.Name, ".") {
				return
			}
			if o := owner[l.Name]; o != nil && o != fn.Nest {
				r.st.errorAt(l, r.errs, "duplicate label %s", sourceName(l.Name))
			}
			owner[l.Name] = fn.Nest
		})
	}
	for _, fn := range fns {
		for name := range fn.Nest.outer {
			at := owner[name]
			for up := fn.Nest.parent; up != at || at == nil; up = up.parent {
				if up == nil {
					at = nil // not defined, or in a function that is not around this one
					break
				}
			}
			if at == nil {
				delete(fn.Nest.outer, name)
				continue
			}
			fn.Nest.outer[name] = at
		}
		eachLabel(fn, func(l *Node) {
			if at := fn.Nest.outer[l.Name]; at != nil && l.Kind == KindGoto {
				if at.labels == nil {
					at.labels = make(map[string]bool)
				}
				at.labels[l.Name] = true
			}
		})
	}
}

// eachLabel calls f with every label, goto and label address in n.
func eachLabel(n *Node, f func(*Node)) {
	if n == nil {
		return
	}
	switch n.Kind {
	case KindLabel, KindGoto, KindLabelAddr:
		f(n)
	}
	for _, c := range n.Children {
		eachLabel(c, f)
	}
	eachLabel(n.TypeofExpr, f)
}
