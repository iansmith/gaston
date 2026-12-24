// unusedresult.go — calls whose result should be used and is not.
//
// There are two such warnings, both of -Wunused-result, and gcc finds the calls
// in two ways:
//
//   - nodiscard, the attribute of the standard, on the function that is called
//     by its name or on the structure, union or enumerated type that it returns.
//     The front end looks at the expression of a statement and at the left
//     operand of a comma. A cast says that the program means it.
//   - warn_unused_result, GNU's, which is part of the type of the function, so
//     that a call through a pointer counts. It is found when the function that
//     contains the call is compiled (ondemand.go), and there nobody has the
//     value after a cast to void either, nor after one to another integer or
//     pointer type.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

// A nodiscardType is a type with the attribute nodiscard.
type nodiscardType struct {
	name   string // as a diagnostic names it
	reason string // nodiscardReason
}

// nodiscardReason returns the end of the warning that gives the string of a
// nodiscard, "" standing for one without. gcc writes the bytes that are not
// printable ASCII in octal.
func nodiscardReason(text string) string {
	var out strings.Builder
	for _, c := range []byte(text) {
		switch {
		case c == '"' || c == '\\':
			out.WriteString(`\` + string(c))
		case c < ' ' || c > '~':
			fmt.Fprintf(&out, `\%03o`, c)
		default:
			out.WriteByte(c)
		}
	}
	return `: "` + out.String() + `"`
}

// nodiscardTag records that the type which the compiler knows as tag (for an
// enumerated type "enum " and its name) has the attributes attrs, if one of
// them is nodiscard. keyword is struct, union or enum.
func (l *lexer) nodiscardTag(keyword, tag string, attrs declAttrs) {
	if attrs.nodiscard == nil {
		return
	}
	if l.nodiscard == nil {
		l.nodiscard = make(map[string]*nodiscardType)
	}
	written := writtenTag(strings.TrimPrefix(tag, "enum "))
	l.nodiscard[tag] = &nodiscardType{name: keyword + " " + written, reason: *attrs.nodiscard}
}

// nameNodiscard gives a type without a tag the first typedef name that is
// declared for it, which is how gcc refers to it.
func (l *lexer) nameNodiscard(name string, ct *CType) {
	if t := l.nodiscard[nodiscardKey(ct)]; t != nil && strings.HasSuffix(t.name, writtenTag(anonTag)) {
		t.name = name
	}
}

func nodiscardKey(ct *CType) string {
	switch {
	case ct == nil:
		return ""
	case ct.Enum != "":
		return "enum " + ct.Enum
	case ct.Kind == TypeStruct:
		return ct.Tag
	}
	return ""
}

// warnUnused puts the attribute warn_unused_result into the type of the
// function that n declares, or that the declared pointer points to.
func (l *lexer) warnUnused(n *Node) {
	if n.Kind == KindFunDecl {
		if n.Fn != nil {
			n.Fn = n.Fn.withWarnUnused()
		}
		return
	}
	if ct := typeWarnUnused(typeOf(n)); ct != nil && n.TypeofExpr == nil {
		setDeclType(n, ct)
	}
}

// unusedParam returns the type ct of the parameter that has just been read,
// with the attribute warn_unused_result if it stood there. unusedParams has the
// depth of the parameter list for each that was read: the parameters of a
// parameter are built before it.
func (l *lexer) unusedParam(ct *CType) *CType {
	has := false
	for n := len(l.unusedParams); n > 0 && l.unusedParams[n-1] >= len(l.scope.protos); n-- {
		l.unusedParams, has = l.unusedParams[:n-1], true
	}
	if with := typeWarnUnused(ct); has && with != nil {
		return with
	}
	return ct
}

func (fn *FuncType) withWarnUnused() *FuncType {
	out := *fn
	out.WarnUnused = true
	return &out
}

// typeWarnUnused returns ct, the type of a function or of a pointer to one,
// with the attribute warn_unused_result, and nil if it is another type.
func typeWarnUnused(ct *CType) *CType {
	switch {
	case ct == nil:
		return nil
	case ct.Fn != nil:
		out := *ct
		out.Fn = ct.Fn.withWarnUnused()
		return &out
	case ct.Kind == TypeFuncPtr && ct.Pointee != nil && ct.Pointee.Fn != nil:
		out := *ct
		out.Pointee = typeWarnUnused(ct.Pointee)
		return &out
	}
	return nil
}

// unusedBefore returns the last declaration of a function, which may be one in
// a block that has ended.
func (st *symTable) unusedBefore(name string) *FuncSig {
	if sig := st.funcs[name]; sig != nil {
		return sig
	}
	if old := st.implicit.decls[name]; old != nil {
		return old.sig
	}
	return nil
}

// inheritUnused gives the declaration of a function that is in force what an
// earlier one said, old, and what the last one says, sig.
func (st *symTable) inheritUnused(old, sig *FuncSig) {
	cur := st.funcs[sig.Name]
	if cur == nil || cur.typ == nil {
		return
	}
	typ := *cur.typ
	for _, s := range []*FuncSig{old, sig} {
		if s == nil || s.typ == nil {
			continue
		}
		typ.WarnUnused = typ.WarnUnused || s.typ.WarnUnused
		if s.typ.Nodiscard != nil {
			typ.Nodiscard = s.typ.Nodiscard
		}
	}
	if typ.WarnUnused != cur.typ.WarnUnused || typ.Nodiscard != cur.typ.Nodiscard {
		cur.typ = &typ
	}
}

// unusedBuiltins are the library functions that gcc itself declares with
// warn_unused_result.
var unusedBuiltins = []string{"malloc", "calloc", "realloc", "aligned_alloc", "strdup", "strndup", "alloca"}

// calleeUnused returns the type fn of the function that is called by the name
// shown, whose signature is sig, with the attributes that say its result should
// be used: those of the program's declaration, and gcc's own.
func (st *symTable) calleeUnused(shown string, sig *FuncSig, fn *FuncType) *FuncType {
	out := *fn
	if sig.typ != nil {
		out.WarnUnused, out.Nodiscard = sig.typ.WarnUnused, sig.typ.Nodiscard
	}
	name, builtin := strings.CutPrefix(shown, builtinPrefix)
	if slices.Contains(unusedBuiltins, name) &&
		(builtin || plainBuiltin(name) && !st.replaced[name] && !sig.IsStatic && (sig.typ == nil || declaresBuiltin(name, sig.typ))) {
		out.WarnUnused = true
	}
	if out.WarnUnused == fn.WarnUnused && out.Nodiscard == fn.Nodiscard {
		return fn
	}
	return &out
}

// unusedCalls walks the code of a function and calls found for each call
// whose value is not used, in the sense of the one attribute or the other.
type unusedCalls struct {
	gnu    bool   // warn_unused_result, else nodiscard
	inVoid bool   // the function returns void: "return f();" returns nothing
	pos    srcPos // of the statement
	found  func(call *Node, pos srcPos)
}

func (u *unusedCalls) all(nodes []*Node) {
	for _, n := range nodes {
		u.visit(n)
	}
}

// visit looks through n, a statement, a declaration or an expression whose
// value is used.
func (u *unusedCalls) visit(n *Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case KindFunDecl, KindStructDef, KindEnumDef:
		return
	case KindExprStmt:
		u.at(n.Pos)
		for _, c := range n.Children {
			u.drop(c, false)
		}
	case KindReturn:
		u.at(n.Pos)
		for _, c := range n.Children {
			if u.gnu && u.inVoid {
				u.drop(c, false)
			} else {
				u.visit(c)
			}
		}
	case KindFor:
		u.at(n.Pos)
		for i, c := range n.Children {
			if (i == 0 || i == 2) && c != nil && c.Kind != KindCompound {
				u.drop(c, false)
			} else {
				u.visit(c)
			}
		}
	case KindAsmTies:
		for _, c := range n.Children {
			if c != nil {
				u.all(c.Children) // the operands are wrapped like statements
			}
		}
	case KindCommaExpr:
		u.drop(n.Children[0], false)
		u.visit(n.Children[1])
	case KindCast:
		if n.Type == TypeVoid && u.gnu {
			u.drop(n.Children[0], true)
		} else {
			u.visit(n.Children[0])
		}
	case KindTernary:
		if n.Type == TypeVoid && u.gnu {
			u.drop(n, true)
		} else {
			u.all(n.Children)
		}
	case KindStmtExpr:
		u.block(n, false)
	case KindVarDecl:
		u.at(n.Pos)
		u.all(n.Children)
	default:
		if n.Kind >= KindCompound && n.Kind <= KindLabel {
			u.at(n.Pos)
		}
		u.all(n.Children)
	}
}

func (u *unusedCalls) at(pos srcPos) {
	if pos.line != 0 {
		u.pos = pos
	}
}

// block visits a statement expression. The value of its last statement is that
// of the whole, which is dropped or used. gcc takes it as used in any case if
// the block has other statements.
func (u *unusedCalls) block(n *Node, dropped bool) {
	outer := u.pos
	statements := 0
	for _, c := range n.Children {
		if c.Kind != KindExprStmt || len(c.Children) > 0 {
			statements++
		}
	}
	for i, c := range n.Children {
		last := c
		for last.Kind == KindLabel {
			last = last.Children[0]
		}
		if i == len(n.Children)-1 && last.Kind == KindExprStmt && !(dropped && statements == 1 && last == c) {
			u.at(last.Pos)
			u.all(last.Children)
		} else {
			u.visit(c)
		}
	}
	u.pos = outer
}

// drop looks through the expression n, whose value is not used. In void, the
// operand of a cast to void, neither is that of the operands of ?:.
func (u *unusedCalls) drop(n *Node, void bool) {
	switch n.Kind {
	case KindCall, KindFuncPtrCall, KindIndirectCall:
		pos := u.pos
		if n.Pos.line != 0 {
			pos = n.Pos
		}
		u.found(n, pos)
		u.all(n.Children)
	case KindCommaExpr:
		u.drop(n.Children[0], false)
		u.drop(n.Children[1], void)
	case KindCast:
		from := castFrom(n)
		switch same := oneType(from, n); {
		case n.Type == TypeVoid && u.gnu:
			u.drop(from, true)
		case n.Type == TypeVoid:
			u.visit(from)
		case same || u.gnu && keepsNothing(from.Type, n.Type):
			u.drop(from, void)
		default:
			u.visit(from)
		}
	case KindUnary:
		if n.Op == "+" && (u.gnu || oneType(n.Children[0], n)) {
			u.drop(n.Children[0], void)
		} else {
			u.all(n.Children)
		}
	case KindTernary:
		cond, then, els := n.Children[0], n.Children[1], n.Children[2]
		u.visit(cond)
		switch known := cond.Cond.value(); {
		case known != condUnknown:
			taken := then
			if known == condFalse {
				taken = els
			}
			if u.gnu || oneType(taken, n) {
				u.drop(taken, void)
			} else {
				u.visit(taken)
			}
		case u.gnu && (void || n.Type == TypeVoid):
			u.drop(then, true)
			u.drop(els, true)
		default:
			u.visit(then)
			u.visit(els)
		}
	case KindStmtExpr:
		u.block(n, true)
	default:
		u.visit(n)
	}
}

// castFrom returns the operand of the cast n. If that is itself a cast, to a
// type that keeps the value, and the value comes from an expression of n's own
// type, it is that expression: gcc leaves both conversions out.
func castFrom(n *Node) *Node {
	from := n.Children[0]
	size, scalar := scalarSize(n.Type)
	for c := from; scalar && c.Kind == KindCast && keepsNothing(n.Type, c.Type); {
		if through, _ := scalarSize(c.Type); through < size {
			break
		}
		if c = c.Children[0]; oneType(c, n) {
			return c
		}
	}
	return from
}

// oneType reports whether a and b have one type but for its qualifiers, so that
// a conversion between them is none.
func oneType(a, b *Node) bool {
	x, y := unqualified(typeOf(a)), unqualified(typeOf(b))
	return compatible(x, y) && sameType(x, y)
}

// keepsNothing reports whether a conversion is one that gcc leaves out where
// nobody uses its value: between integers and pointers, but not to _Bool, and
// between floating types.
func keepsNothing(from, to TypeKind) bool {
	if isFPType(from) || isFPType(to) {
		return isFPType(from) && isFPType(to)
	}
	return to != TypeBool && from != TypeStruct && to != TypeStruct
}

// calledByName returns the name of the function that n calls, "" if it calls
// through a pointer. "(*f)()" and "(&f)()" call f.
func calledByName(n *Node) string {
	switch n.Kind {
	case KindCall:
		if n.CalledAs != "" {
			return n.CalledAs
		}
		return n.Name
	case KindIndirectCall:
		f := n.Children[0]
		for f.Kind == KindDeref || f.Kind == KindAddrOf {
			f = f.Children[0]
		}
		if f.NamesFunc {
			return f.Name
		}
	}
	return ""
}

// warnNodiscard gives the warnings of nodiscard in the body of a function
// that has been checked.
func (st *symTable) warnNodiscard(body *Node) {
	defer func(at srcPos) { st.pos = at }(st.pos)
	u := unusedCalls{}
	u.found = func(call *Node, pos srcPos) {
		if call.Callee == nil {
			return
		}
		name, msg := calledByName(call), ""
		var reason string
		if d := call.Callee.Nodiscard; d != nil && name != "" {
			msg, reason = "ignoring return value of "+sourceName(name)+", declared with attribute 'nodiscard'", *d
		} else if t := st.nodiscard[nodiscardKey(call.Callee.Ret)]; t != nil {
			msg, reason = "ignoring return value of type '"+t.name+"', declared with attribute 'nodiscard'", t.reason
		}
		if msg == "" {
			return
		}
		st.pos = pos
		st.warn(msg + reason)
	}
	u.visit(body)
}

// warnUnused gives the warnings of warn_unused_result in the function n, which
// is compiled.
func (g *irGen) warnUnused(n *Node) {
	u := unusedCalls{gnu: true, inVoid: n.Type == TypeVoid}
	u.found = func(call *Node, pos srcPos) {
		if call.Callee == nil || !call.Callee.WarnUnused || call.Callee.Ret.Kind == TypeVoid {
			return
		}
		what := "function"
		if name := calledByName(call); name != "" {
			what = sourceName(name)
		}
		msg := "ignoring return value of " + what + " declared with attribute 'warn_unused_result'"
		line, isError := warnOpts.diagnostic(warningClass(msg), pos.file, pos.prefix(), msg, pos.usedIn())
		if line != "" {
			fmt.Fprintln(os.Stderr, line)
		}
		g.prog.Werror = g.prog.Werror || isError
	}
	u.visit(n.Children[len(n.Children)-1])
}
