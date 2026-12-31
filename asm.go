package main

import (
	"fmt"
	"strconv"
	"strings"
)

// asm.go — GCC asm. An asm that is not implemented is an error and
// never discarded. What is:
//
//   - An asm at file scope: asmunit.go.
//   - A statement with a template: asmstmt.go.
//   - A statement with an empty template has no instructions. Its operands are
//     evaluated, and an output tied to an input by a matching constraint
//     receives the value of the input. One that nothing is tied to has what
//     its register happens to hold: that is a statement like those with a
//     template.
//   - asm goto: asmgoto.go.
//   - A label on a declaration, int f(void) asm("g"), renames the symbol.
//   - register long x asm("x8") says where x is when it is an operand of an asm
//     statement, the only thing that gcc promises too. Otherwise it is a
//     variable in memory like any other.
//
// An asm statement is also a barrier to the optimizer. gaston needs nothing for
// that: it evaluates every expression and performs every load and store in
// program order.

// asmTemplate checks the template of an asm that the parser has just read, and
// skips the rest of an asm that cannot be compiled, up to its ')'.
func (l *lexer) asmTemplate(template string, isGoto bool) {
	l.asmGoto = isGoto
	if template == "" || !noInlineAsm {
		return
	}
	here := l.srcPos
	l.srcPos = l.asmPos // where the statement starts
	l.Error(asmUnsupported)
	l.asmGoto = false // its labels are skipped too
	l.srcPos = here
	depth := 0
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; c {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return
			}
			depth--
		case '\n':
			l.line++
			l.pos++
			l.lineMarker()
			continue
		case '"', '\'':
			for l.pos++; l.pos < len(l.src) && l.src[l.pos] != c && l.src[l.pos] != '\n'; l.pos++ {
				if l.src[l.pos] == '\\' {
					l.pos++
				}
			}
			if l.pos < len(l.src) && l.src[l.pos] == '\n' {
				continue // unterminated: count the line
			}
		}
		l.pos++
	}
}

// fileAsm records an asm at file scope.
func (l *lexer) fileAsm(template string) {
	if l.asmGoto {
		l.Error("asm goto outside of a function")
		return
	}
	if template != "" && !noInlineAsm {
		l.fileAsms = append(l.fileAsms, &asmText{pos: l.asmPos, template: template, pieces: []asmPiece{{text: template, operand: -1}}})
	}
}

// asmOperand is a parsed operand: Name is the constraint, Op the symbolic name.
func asmOperand(name, constraint string, e *Node) *Node {
	return &Node{Kind: KindExprStmt, Name: constraint, Op: name, Children: []*Node{e}}
}

// matchedOutput returns the index of the output that an input constraint such
// as "0" or "[name]" ties the input to, and false if it does not match any.
func (l *lexer) matchedOutput(constraint string, outputs []*Node) (int, bool) {
	c := strings.TrimLeft(constraint, "%")
	index := -1
	if name, ok := strings.CutPrefix(c, "["); ok {
		name = strings.TrimSuffix(name, "]")
		for i, o := range outputs {
			if o.Op == name {
				index = i
			}
		}
	} else if n, err := strconv.ParseUint(c, 10, 16); err == nil {
		index = int(n)
	} else {
		return 0, false
	}
	if index < 0 || index >= len(outputs) || !strings.HasPrefix(outputs[index].Name, "=") {
		l.Error("asm input constraint \"" + constraint + "\" matches no write-only output operand")
		return 0, false
	}
	return index, true
}

// emptyAsmNode lowers an asm statement whose template is empty. A read-write
// operand and one in memory keep their value. If no input is tied to a
// write-only register operand the result is nil: it needs a register.
func emptyAsmNode(l *lexer, outputs, inputs []*Node) *Node {
	needsRegister := false
	stmt := &Node{Kind: KindCompound}
	tied := make(map[int]*Node) // input by index of the output
	for _, in := range inputs {
		if strings.ContainsAny(in.Name, "+=") {
			l.Error("asm input operand has output constraint \"" + in.Name + "\"")
		} else if i, ok := l.matchedOutput(in.Name, outputs); !ok {
			stmt.Children = append(stmt.Children, in)
		} else if tied[i] != nil {
			l.Error(fmt.Sprintf("asm output operand %d is matched by two inputs", i))
		} else {
			tied[i] = in.Children[0]
		}
	}
	ties := &Node{Kind: KindAsmTies, Pos: l.asmPos}
	for i, out := range outputs {
		kind := strings.TrimLeft(out.Name, "=&")
		elsewhere := func(letter rune) bool { return !onlyMemory(letter) }
		switch {
		case !isLvalueForm(out.Children[0]):
			l.Error("asm output operand is not an lvalue")
		case tied[i] != nil:
			ties.Children = append(ties.Children, out.Children[0], tied[i])
		case strings.HasPrefix(out.Name, "+"), kind != "" && !strings.ContainsFunc(kind, elsewhere):
			stmt.Children = append(stmt.Children, out)
		default:
			needsRegister = true
		}
	}
	if needsRegister {
		return nil
	}
	if len(ties.Children) > 0 {
		stmt.Children = append(stmt.Children, ties)
	}
	return stmt
}

// onlyMemory reports whether the letter of a constraint is for operands in
// memory and no others.
func onlyMemory(letter rune) bool {
	c, err := tgt.asm.operands().constraint("="+string(letter), true, func(string) int { return -1 })
	if err != "" || len(c.alts) != 1 {
		return false
	}
	a := c.alts[0]
	return a.mem && !a.reg && a.vec == 0 && a.imms == "" && a.other == ""
}

// checkAsmTies checks the output and input pairs of a KindAsmTies. As in gcc,
// integers and pointers of any size go together, and types that have nothing
// to do with each other if registers have them.
func checkAsmTies(n *Node, st *symTable, errs *[]string) {
	for i := 0; i < len(n.Children); i += 2 {
		out, in := n.Children[i], n.Children[i+1]
		checkExpr(in, st, errs)
		checkExpr(out, st, errs)
		isInt := func(t TypeKind) bool {
			return !isFPType(t) && t != TypeStruct && t != TypeVoid
		}
		inType := decay(typeOf(in)).Kind
		switch {
		case isInt(out.Type) && out.Type != TypeIntArray && isInt(inType):
		case out.Type == inType && isFPType(inType):
		case out.Type == inType && inType == TypeStruct && out.StructTag == in.StructTag:
		case st.asmBitsTie(out, in):
			out.BitsTie = true
		default:
			*errs = append(*errs, "asm operands tied by a matching constraint have different kinds of types")
		}
	}
}

// genAsmTies assigns the inputs of a KindAsmTies to the outputs. All inputs are
// read before the first output is written.
func (g *irGen) genAsmTies(n *Node) {
	vals := make([]IRAddr, len(n.Children)/2)
	for i := range vals {
		out, in := n.Children[2*i], n.Children[2*i+1]
		if out.BitsTie {
			vals[i] = g.genBitsTie(out, in)
			continue // a copy already
		}
		vals[i] = g.genExprAs(in, out.Type)
		switch {
		case len(vals) == 1:
		case out.Type == TypeStruct:
			tmp := g.addLocal(fmt.Sprintf("__asm.%d", len(g.fn.Locals)), typeOf(out), 0)
			vals[i] = g.storeLVal(lval{ct: typeOf(out), base: g.aggregatePtr(tmp)}, vals[i])
		default:
			vals[i] = g.snapshot(vals[i], out.Type)
		}
	}
	for i, v := range vals {
		g.storeAsmOutput(g.genLVal(n.Children[2*i]), v)
	}
}

// ── asm labels ────────────────────────────────────────────────────────────────

// asmLabel is a label on a declarator.
type asmLabel struct {
	name string // of the symbol, or of a register in a "register" declaration
}

// applyAsmLabel records the symbol name that the declaration n was given.
func (l *lexer) applyAsmLabel(n *Node, label *asmLabel) {
	switch {
	case label == nil:
	case n.IsRegister && n.Kind == KindVarDecl && l.atFileScope():
		l.Error("global register variable is not supported")
	case n.IsRegister && n.Kind == KindVarDecl:
		if tgt.asm.operands().reserved(label.name) {
			l.Error(fmt.Sprintf("a variable in register '%s' is not supported", label.name))
		} else if _, ok := tgt.asm.operands().register(label.name); !ok {
			l.Error(fmt.Sprintf("invalid register name '%s' for '%s'", label.name, n.Name))
		} else if ct := typeOf(n); ct.Kind == TypeStruct || ct.Kind == TypeIntArray {
			l.Error(fmt.Sprintf("the type of register variable '%s' is not suitable for a register", n.Name))
		}
		n.AsmLabel = label.name
	case n.Kind == KindVarDecl && !n.IsExtern && !n.IsStatic && !l.atFileScope():
		// An automatic variable has no symbol to name: gcc ignores the label.
		l.warn(fmt.Sprintf("ignoring 'asm' specifier for non-static local variable '%s'", n.Name))
	case label.name == "":
		l.Error(fmt.Sprintf("asm label of '%s' is empty", n.Name))
	case n.Kind == KindVarDecl && !n.IsExtern && !l.atFileScope():
		// A static local: its symbol has a name of its own, which the code
		// generator gives it (genBlockItem).
		n.AsmLabel = label.name
	case l.asmLabels[n.Name] != "" && l.asmLabels[n.Name] != label.name:
		l.Error(fmt.Sprintf("'%s' has two different asm labels", n.Name))
	default:
		l.asmLabels[n.Name] = label.name
	}
}

// symbolError is a conflict between declarations that asm labels give one name.
type symbolError struct{ symbol, what string }

func (e *symbolError) Error() string { return fmt.Sprintf("asm label: '%s' %s", e.symbol, e.what) }

// declaredAs returns the position of the last declaration in the program n of
// something whose linker symbol is symbol.
func (n *Node) declaredAs(symbol string) (pos srcPos) {
	for _, d := range n.Children {
		name := targetSystem.symbolPrefix + d.Name
		if label := n.AsmLabels[d.Name]; label != "" {
			name = label
		}
		if name == symbol && (d.Kind == KindVarDecl || d.Kind == KindFunDecl) {
			pos = d.Pos
		}
	}
	return pos
}

// renameSymbols gives the symbols with an asm label their real names. Globals
// that then have the same name are one variable.
func (p *IRProgram) renameSymbols(labels map[string]string) *symbolError {
	if len(labels) == 0 {
		return nil
	}
	rename := func(s *string) {
		if to, ok := labels[*s]; ok {
			*s = to
		}
	}
	seen := make(map[string]*IRGlobal)
	for i := range p.Globals {
		gbl := &p.Globals[i]
		rename(&gbl.Name)
		for j := range gbl.InitRelocs {
			rename(&gbl.InitRelocs[j].Label)
		}
		other := seen[gbl.Name]
		seen[gbl.Name] = gbl
		switch {
		case other == nil:
		case other.Type != gbl.Type || other.IsThread != gbl.IsThread:
			return &symbolError{gbl.Name, "names variables of different types"}
		case !other.IsExtern && !gbl.IsExtern:
			return &symbolError{gbl.Name, "is defined twice"}
		}
	}
	p.Globals = mergeGlobals(p.Globals)

	defined := make(map[string]bool)
	for i := range p.Globals {
		if gbl := &p.Globals[i]; !gbl.IsExtern {
			defined[gbl.Name] = true // a function of that name is a second definition of the symbol
		}
	}
	for _, fn := range p.Funcs {
		rename(&fn.Name)
		if defined[fn.Name] {
			return &symbolError{fn.Name, "is defined twice"}
		}
		defined[fn.Name] = true
		for i := range fn.Quads {
			q := &fn.Quads[i]
			switch q.Op {
			case IRCall, IREnter, IRFuncAddr:
				rename(&q.Extra)
			}
			for _, a := range []*IRAddr{&q.Dst, &q.Src1, &q.Src2} {
				if a.Kind == AddrGlobal {
					rename(&a.Name)
				}
			}
		}
	}
	for _, t := range p.Asms {
		for i := range t.place {
			rename(&t.place[i].sym)
		}
	}
	for i := range p.Aliases {
		rename(&p.Aliases[i].Name) // the target is a symbol name already
	}
	refs := make(map[string]bool)
	var funcRefs []string
	for _, name := range p.FuncRefs {
		if rename(&name); !refs[name] {
			refs[name] = true
			funcRefs = append(funcRefs, name)
		}
	}
	p.FuncRefs = funcRefs
	attrs := make(map[string]*SymbolAttrs, len(p.SymAttrs))
	for name, a := range p.SymAttrs {
		if _, ok := labels[name]; !ok {
			attrs[name] = a
		}
	}
	for name, a := range p.SymAttrs {
		if to, ok := labels[name]; ok {
			attrs[to] = a
		}
	}
	p.SymAttrs = attrs
	return nil
}
