package main

import (
	"fmt"
	"strings"
)

// scopeResolver gives every block-scope declaration of a function a name that
// is unique within that function, following C11 6.2.1. Semcheck, irgen and
// frame layout all key a function's locals by name, so after this pass two
// declarations of the same identifier in different blocks are two objects.
//
// Parameters and the declarations of the outermost block keep their source
// name unless it is also declared at file scope; declarations in nested blocks
// always become "name.N". A use outside the block that declared the identifier
// keeps the source name and so resolves to an outer object or is diagnosed as
// undefined.
//
// Declarations with linkage ("extern int x;" in a block) denote the file-scope
// object. They are moved to file scope, in front of the function, and marked
// (Node.BlockLinked), as are the uses of the identifier in the block: outside
// of it the identifier is not in scope, and semcheck takes it for declared
// only where a declaration of the file says so.
type scopeResolver struct {
	fileScope map[string]bool     // names declared at file scope
	externs   map[string]bool     // names declared extern inside the current function
	hoisted   []*Node             // block-scope extern declarations of the current function
	scopes    []map[string]string // innermost last: source name -> unique name
	linked    []map[string]bool   // for each scope: the names it declares with linkage
	next      int
	operand   bool // see resolveOperand
	nests     nestResolver // nested.go
	st        *symTable
	errs      *[]string
}

// resolveBlockScopes runs the pass over a whole translation unit.
func resolveBlockScopes(prog *Node, st *symTable, errs *[]string) {
	if prog.AsmLabels == nil {
		prog.AsmLabels = make(map[string]string)
	}
	r := &scopeResolver{fileScope: make(map[string]bool), st: st, errs: errs, nests: nestResolver{labels: prog.AsmLabels}}
	for _, d := range prog.Children {
		if d.Kind == KindVarDecl || d.Kind == KindFunDecl {
			r.fileScope[d.Name] = true
		}
	}
	var out []*Node
	for _, d := range prog.Children {
		if d.Kind == KindFunDecl && !d.IsExtern {
			r.function(d)
			out = append(out, r.hoisted...)
			out = append(append(out, d), r.nests.lifted...)
			continue
		}
		out = append(out, d)
	}
	prog.Children = out
}

// resolveOperand does the same for e, the operand of a typeof that the parser
// needs the type of before the function is complete: what a statement expression
// in it declares gets names that no other declaration has. e is a copy that is
// not evaluated, so an extern declaration is one like the others.
func resolveOperand(e *Node, st *symTable, errs *[]string) {
	r := &scopeResolver{externs: make(map[string]bool), operand: true, st: st, errs: errs}
	r.push()
	r.node(e)
}

func (r *scopeResolver) function(fn *Node) {
	r.next = 0
	r.hoisted = nil
	r.externs = make(map[string]bool)
	body := fn.Children[len(fn.Children)-1]
	r.findExterns(body)
	nested := r.nests.begin(fn)
	if nested {
		r.next = r.nests.n
		defer func() { r.nests.n = r.next }()
	}

	r.push()
	for _, p := range fn.Children[:len(fn.Children)-1] {
		if p.Name == "" || p.Name == "..." {
			continue
		}
		r.declare(p, r.externs[p.Name])
	}
	r.block(body)
	r.pop()
	if nested {
		r.linkLabels(append([]*Node{fn}, r.nests.lifted...))
	}
}

func (r *scopeResolver) findExterns(n *Node) {
	if n == nil {
		return
	}
	if n.Kind == KindVarDecl && n.IsExtern {
		r.externs[n.Name] = true
	}
	for _, c := range n.Children {
		r.findExterns(c)
	}
}

func (r *scopeResolver) push() {
	r.scopes = append(r.scopes, make(map[string]string))
	r.linked = append(r.linked, make(map[string]bool))
}

func (r *scopeResolver) pop() {
	r.scopes = r.scopes[:len(r.scopes)-1]
	r.linked = r.linked[:len(r.linked)-1]
}

// link enters name into the innermost scope as declared there with linkage:
// it denotes the object or function of that name of the file.
func (r *scopeResolver) link(name string) {
	r.scopes[len(r.scopes)-1][name] = name
	r.linked[len(r.linked)-1][name] = true
}

// hidden reports whether the declaration of name that is visible here is one
// of a block without linkage, which hides what the file declares.
func (r *scopeResolver) hidden(name string) bool {
	for i := len(r.scopes) - 1; i >= 0; i-- {
		if _, ok := r.scopes[i][name]; ok {
			return !r.linked[i][name]
		}
	}
	return false
}

// declare enters decl into the innermost scope, renaming it if asked to.
func (r *scopeResolver) declare(decl *Node, rename bool) {
	scope := r.scopes[len(r.scopes)-1]
	src := decl.Name
	if _, dup := scope[src]; dup {
		r.st.errorAt(decl, r.errs, "redeclaration of '%s'", src)
		return
	}
	if rename || r.nests.cur != nil { // a nested function may not see it yet
		r.next++
		decl.Name = fmt.Sprintf("%s.%d", src, r.next)
	}
	scope[src] = decl.Name
	r.nests.declared(decl.Name)
}

func (r *scopeResolver) use(n *Node) {
	for i := len(r.scopes) - 1; i >= 0; i-- {
		if name, ok := r.scopes[i][n.Name]; ok {
			n.BlockLinked = r.linked[i][n.Name]
			n.Name = name
			r.nests.used(name)
			return
		}
	}
}

// block resolves the children of a compound statement in the current scope.
func (r *scopeResolver) block(n *Node) {
	kept := n.Children[:0]
	for _, c := range n.Children {
		if c != nil && c.Kind == KindVarDecl && c.IsExtern && !r.operand {
			c.BlockLinked, c.NoPrior = true, r.hidden(c.Name)
			r.link(c.Name)
			r.hoisted = append(r.hoisted, c)
			if debugInfo && c.NoPrior {
				kept = append(kept, &Node{Kind: KindExternNote, Pos: c.Pos, Name: c.Name, CT: typeOf(c)})
			}
			continue
		}
		if c != nil && c.Kind == KindFunDecl && c.Nest != nil {
			kept = append(kept, r.nestedFunction(c))
			continue
		}
		r.node(c)
		kept = append(kept, c)
	}
	n.Children = kept
}

func (r *scopeResolver) node(n *Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case KindStructDef, KindEnumDef, KindExternNote:
		return // members are not in scope
	case KindFunDecl:
		r.link(n.Name) // block-scope prototype
		return
	case KindVarDecl:
		// A typeof operand is resolved before the declared identifier comes
		// into scope, an initializer after.
		r.node(n.TypeofExpr)
		if strings.HasPrefix(n.Name, sizeVarPrefix) {
			r.nodes(n.Children) // unique already, and named by types
			r.nests.declared(n.Name)
			return
		}
		nested := len(r.scopes) > 1
		if n.AutoType {
			// The initializer gives the type: the identifier is not yet
			// in scope there.
			r.nodes(n.Children)
		}
		r.declare(n, nested || r.fileScope[n.Name] || r.externs[n.Name])
		if !n.AutoType {
			r.nodes(n.Children)
		}
		r.node(n.Cleanup) // the function's name, which a variable may hide
		return
	case KindCompound, KindStmtExpr:
		r.push()
		r.block(n)
		r.pop()
		return
	case KindFor:
		// The for statement is a block of its own; its init declarations are
		// visible in the condition, the increment and the body.
		r.push()
		if init := n.Children[0]; init != nil && init.Kind == KindCompound {
			r.block(init)
		} else {
			r.node(init)
		}
		r.nodes(n.Children[1:])
		r.pop()
		return
	case KindVar, KindArrayVar, KindArray2D, KindCall, KindFuncPtrCall:
		r.use(n)
	}
	r.node(n.TypeofExpr)
	r.nodes(n.Children)
}

func (r *scopeResolver) nodes(ns []*Node) {
	for _, c := range ns {
		r.node(c)
	}
}
