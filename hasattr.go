package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// hasattr.go: __builtin_has_attribute(what, attribute), a constant 1 or 0 of
// the type _Bool: whether an expression or a type has an attribute, and with
// arguments whether it has the attribute with them. The operand is not
// evaluated. gcc answers for the declaration, if the operand names a function,
// a variable, a parameter or a member, and else for the type.
//
// Most attributes say nothing to gaston, so nothing else keeps them. This file
// does, for every declared name (lexer.said), every member (memberSaid), every
// struct, union and enum (tagSaid) and, for the attributes that are part of a
// function type, FuncType.said. What gcc drops, as an attribute of a function
// on a variable, is not kept: saidOn. The answers are those of gcc 13, also
// where they are odd (TestHasAttributeBuiltin asks it for every attribute in
// every place):
//
//   - An attribute of a typedef name for a type that is neither changed by it
//     nor a function type is lost: "typedef int T __attribute__((unused));".
//   - With arguments, one that is the same is enough, but "format" is compared
//     by its first one, and "access" never matches.
//   - "nonnull" without arguments is another one than "nonnull(1)".
//
// Refused, with an error: "no_sanitize", "malloc" and "warn_if_not_aligned" with
// arguments, for the first two of which gcc 13 has an internal error; and
// "aligned" or "may_alias" of the value of an operator, where gcc's answer
// depends on how it has simplified it.

// attrAsked is the attribute that the innermost __builtin_has_attribute asks for.
type attrAsked struct {
	declAttr
	known bool // it is an attribute, and well-formed
}

// Where an attribute counts on something that is declared: saidOn.
const (
	onFunc    = 1 << iota
	onStatic  // a variable at file scope or static
	onAuto    // an automatic variable
	onParam   // a parameter
	onMember  // a member of a struct or union
	onFuncPtr // one of those that is a pointer to a function
	anywhere  = onFunc | onStatic | onAuto | onParam | onMember
)

// saidOn is where gcc keeps an attribute, for those that are not of functions
// only.
var saidOn = map[string]int{
	"may_alias": anywhere, "tls_model": anywhere, "unused": anywhere, "deprecated": anywhere,
	"patchable_function_entry": anywhere, "visibility": anywhere, "weak": anywhere, "aligned": anywhere,
	"no_reorder": onFunc | onStatic | onAuto,
	"common":     onStatic | onAuto, "nocommon": onStatic | onAuto, "noinit": onStatic,
	"retain": onFunc | onStatic, "used": onFunc | onStatic, "externally_visible": onFunc | onStatic,
	"section": onFunc | onStatic, "alias": onFunc | onStatic,
	"nonstring":     onStatic | onAuto | onParam | onMember,
	"uninitialized": onAuto, "cleanup": onAuto,
	"packed": onMember, "warn_if_not_aligned": onMember, "strict_flex_array": onMember,
	"const": onFunc | onFuncPtr, "noreturn": onFunc | onFuncPtr, "tainted_args": onFunc | onFuncPtr,
	"persistent": 0, "copy": 0, "nocf_check": 0, "no_sanitize_address": 0, "no_address_safety_analysis": 0,
	"no_sanitize_thread": 0, "no_sanitize_undefined": 0, "warn_unused": 0, "designated_init": 0, "mode": 0,
	"transparent_union": 0, "vector_size": 0, "maybe_unused": 0, "nodiscard": 0, "fallthrough": 0, "assume": 0,
}

// ofFuncType are the attributes that gcc keeps with a function type: on a
// pointer to a function they are those of the function that it points to.
var ofFuncType = attrSet("access", "alloc_align", "alloc_size", "assume_aligned", "fd_arg", "fd_arg_read",
	"fd_arg_write", "format", "format_arg", "nonnull", "returns_nonnull", "sentinel", "warn_unused_result")

// ofTypedef are the attributes that a function declared with a typedef name for
// its type gets from that; the type itself has the first three only.
var ofTypedef = attrSet("aligned", "may_alias", "warn_if_not_aligned", "patchable_function_entry", "tls_model", "unused", "used", "visibility", "weak")

// ofResult are those that need a function returning a pointer.
var ofResult = attrSet("alloc_align", "alloc_size", "assume_aligned", "malloc", "returns_nonnull")

// ofTag are the attributes of a struct, union or enum.
var ofTag = attrSet("aligned", "deprecated", "designated_init", "may_alias", "packed",
	"unused", "visibility", "warn_if_not_aligned", "warn_unused")

// apart are the pairs of which gcc drops the second on one function, with
// those of conflictingAttrs.
var apart = map[string][]string{
	"always_inline": {"noinline", "noipa"}, "noinline": {"always_inline"}, "noipa": {"always_inline"},
	"cold": {"hot"}, "hot": {"cold"},
	"stack_protect": {"no_stack_protector"}, "no_stack_protector": {"stack_protect"},
}

// say records the attribute a of the declaration n, if gcc keeps it there.
func (l *lexer) say(n *Node, a declAttr) {
	isFunc := l.declaresFunction(n)
	ct := typeOf(n)
	if n.TypeofExpr != nil && !isFunc {
		var ignored []string
		c := *n
		c.TypeofExpr, c.Children = n.TypeofExpr.clone(), nil
		l.typeofHere(&c, &ignored)
		ct = typeOf(&c)
	}
	switch a.name {
	case "no_sanitize_address", "no_address_safety_analysis", "no_sanitize_thread", "no_sanitize_undefined":
		a.name = "no_sanitize"
	}
	where := 0
	switch {
	case isFunc:
		where = onFunc
	case n.Kind == KindParam:
		where = onParam
	case l.frame.structBody:
		where = onMember
	case l.atFileScope() || n.IsStatic || n.IsExtern:
		where = onStatic
	default:
		where = onAuto
	}
	if ct.Kind == TypeFuncPtr && !isFunc {
		where |= onFuncPtr
	}
	if a.kind == attrCleanup && where == onStatic && n.IsExtern {
		l.sayName(n, a) // gcc only looks at whether it is static
		return
	}
	on, listed := saidOn[a.name]
	if !listed {
		on = onFunc
	}
	fn := ct.Fn
	if n.Fn != nil {
		fn = n.Fn
	}
	if ofFuncType[a.name] && where&onFuncPtr != 0 {
		if with := funcTypeSaid(ct, a); n.TypeofExpr == nil && with != nil {
			setDeclType(n, with)
			if e := l.sym.globals[n.Name]; e != nil && e.decl == n {
				e.ct = with
			}
		}
		return
	}
	if on&where == 0 || !l.keeps(n, a.name, where, ct, fn) {
		return
	}
	if where == onMember || where == onMember|onFuncPtr {
		if l.memberAttrs == nil {
			l.memberAttrs = make(map[*Node][]declAttr)
		}
		l.memberAttrs[n] = append(l.memberAttrs[n], a)
		return
	}
	l.sayName(n, a)
}

// sayName adds a to what is said of the name that n declares.
func (l *lexer) sayName(n *Node, a declAttr) {
	if n.Name == "" {
		return
	}
	had, known := l.said[n.Name]
	if a.kind == attrAligned && slices.ContainsFunc(had, func(b declAttr) bool { return b.kind == attrAligned && b.on == n && b.num > a.num }) {
		return // one declaration does not reduce its alignment
	}
	a.on = n
	if a.copy && a.kind == attrAligned { // it has the alignment that these come to
		had = slices.DeleteFunc(slices.Clone(had), func(b declAttr) bool { return b.copy && b.on == n && b.kind == attrAligned })
	}
	if a.kind != attrNoReturn || a.num != standardSyntax {
		for _, other := range slices.Concat(apart[a.name], conflictingAttrs[a.name]) {
			if slices.ContainsFunc(had, func(b declAttr) bool { return b.name == other }) {
				return
			}
		}
	}
	// A declaration in a block of what a declaration around it has declared
	// adds to that for good.
	if l.said == nil {
		l.said = make(map[string][]declAttr)
	}
	if !known || !n.IsExtern {
		restoreLater(l, l.said, n.Name)
	}
	l.said[n.Name] = append(had[:len(had):len(had)], a)
}

// keeps reports whether gcc keeps the attribute name on n, a declaration of a
// kind that can have it, with the type ct and, for a function, fn.
func (l *lexer) keeps(n *Node, name string, where int, ct *CType, fn *FuncType) bool {
	isFunc := where == onFunc
	switch name {
	case "artificial", "gnu_inline":
		return n.IsInline
	case "leaf", "weak":
		return !isFunc || !n.IsStatic
	case "externally_visible":
		return !n.IsStatic && len(l.frames) == 0
	case "retain", "used":
		return isFunc || !n.IsExtern || len(n.Children) > 0
	case "sentinel":
		return fn != nil && fn.Variadic
	case "warn_unused_result":
		return fn == nil || fn.Ret == nil || fn.Ret.Kind != TypeVoid
	case "nonstring":
		for ct.Kind == TypeIntArray && ct.Pointee != nil && ct.Pointee.Kind == TypeIntArray {
			ct = ct.Pointee
		}
		return (ct.Kind == TypeIntArray || ct.Kind == TypePtr) && ct.Pointee != nil && isCharKind(ct.Pointee.Kind)
	case "may_alias": // for a struct, union or enum only where it is defined
		return isFunc || ct.Kind != TypeStruct && ct.Enum == ""
	case "strict_flex_array":
		return ct.Kind == TypeIntArray
	case "tainted_args":
		return isFunc || where&onMember != 0
	}
	return !ofResult[name] || returnsPointer(fn)
}

func isCharKind(k TypeKind) bool {
	return k == TypeChar || k == TypeSignedChar || k == TypeUnsignedChar
}

func returnsPointer(fn *FuncType) bool {
	return fn != nil && fn.Ret != nil && isAddressType(fn.Ret.Kind)
}

// funcTypeSaid returns ct, the type of a function or of a pointer to one, with
// the attribute a, and nil if it is another type or a does not count for it.
func funcTypeSaid(ct *CType, a declAttr) *CType {
	switch {
	case ct == nil:
		return nil
	case ct.Fn != nil:
		if ofResult[a.name] && !returnsPointer(ct.Fn) || a.name == "sentinel" && !ct.Fn.Variadic ||
			a.name == "warn_unused_result" && ct.Fn.Ret != nil && ct.Fn.Ret.Kind == TypeVoid {
			return nil
		}
		out, fn := *ct, *ct.Fn
		fn.said = append(fn.said[:len(fn.said):len(fn.said)], a)
		out.Fn = &fn
		return &out
	case ct.Kind == TypeFuncPtr && ct.Pointee != nil:
		if to := funcTypeSaid(ct.Pointee, a); to != nil {
			out := *ct
			out.Pointee = to
			return &out
		}
	}
	return nil
}

// saidOfType returns the type ct of a parameter or a typedef name with the
// attribute a, for those that change a type.
func saidOfType(ct *CType, a declAttr) *CType {
	if (a.name == "may_alias" || a.name == "warn_if_not_aligned") && !ct.IsFuncType {
		if a.name == "may_alias" && (ct.Kind == TypeStruct || ct.Enum != "") {
			return ct // it has to stand where the type is defined
		}
		out := *ct
		out.said = append(ct.said[:len(ct.said):len(ct.said)], a)
		return &out
	}
	if ofFuncType[a.name] || ofTypedef[a.name] && ct.IsFuncType {
		if with := funcTypeSaid(ct, a); with != nil {
			return with
		}
	}
	return ct
}

// sayAligned records what applyAttrs is not told of: _Alignas, and "packed" on
// a member.
func (l *lexer) sayAligned(nodes []*Node) {
	for _, n := range nodes {
		if n.Kind != KindVarDecl || strings.HasPrefix(n.Name, sizeVarPrefix) {
			continue
		}
		if n.Align != 0 {
			l.say(n, declAttr{kind: attrAligned, name: "aligned", num: n.Align, args: strconv.Itoa(n.Align)})
		}
		if l.frame.structBody && n.IsPacked {
			l.say(n, declAttr{kind: attrPacked, name: "packed"})
		}
	}
}

// typeAttrSaid is an attribute that counts for a struct, union or enum only
// here: the lexer gives the parser its number.
func (l *lexer) typeAttrSaid(i int) declAttrs { return declAttrs{said: []declAttr{l.typeAttrs[i]}} }

func (l *lexer) typeAttrToken(a declAttr) (tok, val int) {
	l.typeAttrs = append(l.typeAttrs, a)
	return ATTR_TYPE, len(l.typeAttrs) - 1
}

// sayTag records the attributes of the struct or union tag, or with "enum "
// before it of an enum.
func (l *lexer) sayTag(tag string, attrs declAttrs) {
	said := attrs.said
	if attrs.packed {
		said = append(said, declAttr{kind: attrPacked, name: "packed"})
	}
	for _, a := range said {
		if !ofTag[a.name] && a.kind != attrOwn || strings.HasPrefix(tag, "enum ") && a.name == "designated_init" {
			continue
		}
		if l.tagSaid == nil {
			l.tagSaid = make(map[string][]declAttr)
		}
		l.tagSaid[tag] = append(l.tagSaid[tag], a)
	}
}

// sayMembers moves what was said of members to the struct they are in.
func (l *lexer) sayMembers(tag string, members []*Node) {
	for _, m := range members {
		if said := l.memberAttrs[m]; said != nil {
			if l.memberSaid == nil {
				l.memberSaid = make(map[string]map[string][]declAttr)
			}
			if l.memberSaid[tag] == nil {
				l.memberSaid[tag] = make(map[string][]declAttr)
			}
			l.memberSaid[tag][m.Name] = append(l.memberSaid[tag][m.Name], said...)
			delete(l.memberAttrs, m)
		}
	}
}

// memberOf returns the type of the member name of the struct or union tag, nil
// if there is none, and its attributes.
func (l *lexer) memberOf(tag, name string) (*CType, []declAttr) {
	sd := l.sym.structDefs[tag]
	if sd == nil {
		return nil, nil
	}
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.Name == name {
			return f.CT, l.memberSaid[tag][name]
		}
		if f.Name == "" && f.Type == TypeStruct {
			if ct, said := l.memberOf(f.StructTag, name); ct != nil {
				return ct, said
			}
		}
	}
	return nil, nil
}

// attrQuery reads the second operand, which is an attribute as in the list of
// __attribute__, up to the closing parenthesis.
func (l *lexer) attrQuery() {
	l.skipSpace()
	l.asked = attrAsked{}
	name, argPos, arg, hasArg := l.attrWords()
	acts := attrKindOf(name) != 0
	switch {
	case name == "":
		l.Error("syntax error: expected the name of an attribute in '__builtin_has_attribute'")
		return
	case !acts && !ignoredAttrs[name] && !refusedAttr(name) && name != "mode" && name != "vector_size":
		l.Error("unknown attribute '" + name + "'")
		return
	case name == "mode":
		l.warn("'mode' attribute not supported in '__builtin_has_attribute'")
		return
	case strings.TrimSpace(arg) == "":
		hasArg = false
	}
	l.asked = attrAsked{declAttr{kind: attrKindOf(name), name: name}, true}
	if !hasArg {
		return
	}
	switch name {
	case "malloc", "no_sanitize", "warn_if_not_aligned":
		l.Error("'__builtin_has_attribute' of '" + name + "' with arguments is not supported")
		l.asked.known = false
	case "aligned", "vector_size":
		l.asked.num, l.asked.args = l.constArg(argPos), arg
		if n := l.asked.num; n <= 0 || n&(n-1) != 0 {
			l.Error(fmt.Sprintf("the argument of '%s' in '__builtin_has_attribute' is not a positive power of 2", name))
			l.asked.known = false
		}
	default:
		l.asked.args, l.asked.known = arg, l.argCount(name, arg)
	}
}

// hasAttr is the value of the builtin for the operand e.
func (l *lexer) hasAttr(pos srcPos, e *Node) *Node {
	q := l.asked
	answer := &Node{Pos: pos, Kind: KindNum, Type: TypeBool}
	said, ct, ok := l.attributed(e, q)
	if ok && q.known && (slices.ContainsFunc(l.matching(said, q), func(a declAttr) bool { return l.sameAttr(q, a) }) || l.typeHas(ct, q)) {
		answer.Val = 1
	}
	return answer
}

// matching returns the attributes among said that decide about q: "format"
// and "nonnull" without arguments ask about the first one only.
func (l *lexer) matching(said []declAttr, q attrAsked) []declAttr {
	var out []declAttr
	for _, a := range said {
		if a.name == q.name {
			out = append(out, a)
		}
	}
	if (q.name == "format" || q.name == "nonnull" && q.args == "") && len(out) > 0 {
		out = out[:1]
	}
	return out
}

// attributed returns the attributes of what e declares, if it names something,
// and its type. An error is reported, and ok is false.
func (l *lexer) attributed(e *Node, q attrAsked) (said []declAttr, ct *CType, ok bool) {
	nerr := l.errors
	typed := func(e *Node) *CType {
		return l.typeofNow(&CType{Kind: TypeTypeof, TypeofExpr: e}, "operand of '__builtin_has_attribute'")
	}
	switch {
	case e.Kind == KindTypeName:
		if of := e.TypeofExpr; of != nil && of.Kind == KindVar && l.isFunction(of.Name) {
			for _, a := range l.functionSaid(of.Name) {
				if ofFuncType[a.name] {
					said = append(said, a)
				}
			}
		}
		ct = l.typeofNow(e.CT, "type name")
		if own := l.matching(l.tagSaid[ct.Tag], q); q.name == "aligned" && ct.Kind == TypeStruct && ct.Align == 0 && len(own) > 0 {
			return own, nil, l.errors == nerr // not what "aligned" without a number comes to
		}
	case e.Kind == KindVar && alwaysBuiltin(e.Name) && !l.isFunction(e.Name):
		return l.functionSaid(e.Name), nil, true // one of no single type, or that gaston lacks
	case e.Kind == KindVar:
		ct = typed(e)
		if ct.IsFuncType && l.errors == nerr {
			said = l.functionSaid(e.Name)
			if ct.Fn != nil {
				said = slices.Concat(said, ct.Fn.said, resultAligned(ct.Fn))
			}
			return said, ct, l.errors == nerr
		}
		said = l.said[e.Name]
	case e.Kind == KindDeref && l.derefsFunction(e) != "":
		// The function again, unless it is one of a qualified type to gcc.
		name := l.derefsFunction(e)
		said = l.functionSaid(name)
		if slices.ContainsFunc(said, func(a declAttr) bool { return a.name == "const" || a.name == "noreturn" }) {
			said = slices.DeleteFunc(said, func(a declAttr) bool { return !ofFuncType[a.name] })
		}
		e = &Node{Kind: KindVar, Name: name, Pos: e.Pos}
		if !l.isFunction(name) {
			return said, nil, true
		}
		if ct = typed(e); ct.Fn != nil {
			said = slices.Concat(said, ct.Fn.said, resultAligned(ct.Fn))
		}
	case e.Kind == KindFieldAccess:
		base := typed(e.Children[0])
		if (base.Kind == TypePtr || base.Kind == TypeIntArray) && base.Pointee != nil {
			base = base.Pointee
		}
		if ct, said = l.memberOf(base.Tag, e.Name); ct == nil {
			ct = typed(e) // which has the error
		}
	default:
		ct = typed(e)
		if (q.name == "aligned" || q.name == "may_alias") && isValue(e) && isArithCT(ct) && l.errors == nerr && l.mentionsAttr(e, typed) {
			l.Error("'__builtin_has_attribute' of '" + q.name + "' is not supported for the value of an operator")
		}
	}
	return said, ct, l.errors == nerr
}

// isValue reports whether e is the result of an operator on numbers.
func isValue(e *Node) bool {
	switch e.Kind {
	case KindBinOp, KindUnary, KindCast, KindTernary:
		return true
	}
	return false
}

// mentionsAttr reports whether a part of e has a type that is aligned or may
// alias others.
func (l *lexer) mentionsAttr(e *Node, typed func(*Node) *CType) bool {
	if e == nil || e.Kind == KindStmtExpr {
		return e != nil
	}
	if ct := typed(e); ct.Align != 0 || ct.said != nil {
		return true
	}
	if !isValue(e) {
		return false
	}
	return slices.ContainsFunc(e.Children, func(c *Node) bool { return l.mentionsAttr(c, typed) })
}

// resultAligned is the alignment that gcc gives a function for its result: one
// of a typedef name for an arithmetic type, or for one that it points to.
func resultAligned(fn *FuncType) []declAttr {
	ct := fn.Ret
	for ct != nil && ct.Kind == TypePtr && ct.Align == 0 {
		ct = ct.Pointee
	}
	if ct == nil || ct.Align == 0 || ct.Kind == TypeStruct {
		return nil
	}
	return []declAttr{{kind: attrAligned, name: "aligned", num: ct.Align, args: strconv.Itoa(ct.Align)}}
}

// isFunction reports whether name is a function in this scope.
func (l *lexer) isFunction(name string) bool {
	n := ctNode(KindCast, ptrCType(&CType{Kind: TypeTypeof, TypeofExpr: &Node{Kind: KindVar, Name: name}}), "")
	var errs []string
	l.typeofHere(n, &errs)
	return len(errs) == 0 && typeOf(n).Pointee.IsFuncType
}

// derefsFunction returns the name of the function that e stands for, with any
// number of "*" and "&" before it, "" if it is something else.
func (l *lexer) derefsFunction(e *Node) string {
	for e.Kind == KindDeref || e.Kind == KindAddrOf {
		e = e.Children[0]
	}
	if e.Kind != KindVar || !alwaysBuiltin(e.Name) && !l.isFunction(e.Name) {
		return ""
	}
	return e.Name
}

// functionSaid returns the attributes of the function name.
func (l *lexer) functionSaid(name string) []declAttr {
	said := l.said[name]
	if s := l.symAttrs[name]; s != nil && s.NoReturn {
		said = append(said[:len(said):len(said)], declAttr{kind: attrNoReturn, name: "noreturn"})
	}
	return l.withLibraryAttrs(name, said)
}

// typeHas reports whether the type ct has the attribute q.
func (l *lexer) typeHas(ct *CType, q attrAsked) bool {
	if ct == nil {
		return false
	}
	switch q.name {
	case "aligned":
		if ct.Enum != "" && ct.Align == 0 {
			break // for the type as such, whose alignment stays the same
		}
		if ct.Kind == TypeStruct && slices.ContainsFunc(l.matching(l.tagSaid[ct.Tag], q), func(a declAttr) bool { return l.sameAttr(q, a) }) {
			return true
		}
		return l.userAligned(ct) && (q.args == "" || alignofCT(ct, l.sym.structDefs) == q.num)
	case "vector_size":
		v := vectorOf(ct.Tag)
		return ct.Kind == TypeStruct && v != nil && (q.args == "" || sizeofCT(ct, l.sym.structDefs) == q.num)
	case "transparent_union":
		if sd := l.sym.structDefs[ct.Tag]; ct.Kind == TypeStruct && sd != nil && sd.Transparent {
			return true
		}
	}
	said := ct.said
	switch {
	case ct.Kind == TypeStruct:
		said = slices.Concat(said, l.tagSaid[ct.Tag])
	case ct.Enum != "":
		said = slices.Concat(said, l.tagSaid["enum "+ct.Enum])
	case ct.IsFuncType && ct.Fn != nil && (ofFuncType[q.name] || q.name == "may_alias" || q.name == "warn_if_not_aligned"):
		said = ct.Fn.said
	}
	return slices.ContainsFunc(l.matching(said, q), func(a declAttr) bool { return l.sameAttr(q, a) })
}

// userAligned reports whether the program has given the type ct an alignment,
// or a part of it.
func (l *lexer) userAligned(ct *CType) bool {
	aligned := func(said []declAttr) bool {
		return slices.ContainsFunc(said, func(a declAttr) bool { return a.kind == attrAligned })
	}
	switch {
	case ct == nil:
		return false
	case ct.Align != 0:
		return true
	case ct.Kind == TypeIntArray:
		return l.userAligned(ct.Pointee)
	case ct.Kind != TypeStruct:
		return ct.Enum != "" && aligned(l.tagSaid["enum "+ct.Enum])
	case aligned(l.tagSaid[ct.Tag]):
		return true
	}
	if sd := l.sym.structDefs[ct.Tag]; sd != nil {
		for i := range sd.Fields {
			if f := &sd.Fields[i]; aligned(l.memberSaid[ct.Tag][f.Name]) || l.userAligned(f.CT) {
				return true
			}
		}
	}
	return false
}

// sameAttr reports whether a, an attribute of the name that is asked for, has
// the arguments that q has.
func (l *lexer) sameAttr(q attrAsked, a declAttr) bool {
	asked, has := l.attrArguments(q.args), l.attrArguments(a.args)
	if len(asked) == 0 {
		return q.name != "nonnull" || len(has) == 0
	}
	switch q.name {
	case "aligned":
		return a.args != "" && a.num == q.num
	case "access":
		return false
	case "format":
		return len(has) > 0 && strings.TrimSpace(strings.Split(q.args, ",")[0]) == has[0]
	case "nonnull":
		if len(has) == 0 {
			return true
		}
	}
	return slices.ContainsFunc(asked, func(arg string) bool { return slices.Contains(has, arg) })
}

// attrArguments splits the arguments of an attribute, each in one spelling: a
// number in decimal, a string decoded, a name without underscores around it.
func (l *lexer) attrArguments(text string) []string {
	var out []string
	if attrArgCount(text) == 0 {
		return nil
	}
	depth, from := 0, 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) {
			switch text[i] {
			case '"', '\'':
				i = stringEnd(text, i)
				continue
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
			if text[i] != ',' || depth > 0 {
				continue
			}
		}
		out, from = append(out, l.attrArgument(strings.TrimSpace(text[from:i]))), i+1
	}
	return out
}

func (l *lexer) attrArgument(arg string) string {
	if s, ok := attrString(arg); ok {
		return strconv.Quote(s)
	}
	if n, err := strconv.ParseInt(strings.TrimRight(arg, "uUlL"), 0, 64); err == nil {
		return strconv.FormatInt(n, 10)
	}
	if e := l.sym.globals[arg]; e != nil && e.isConst {
		return strconv.Itoa(e.constVal)
	}
	if n := len(arg); n > 4 && strings.HasPrefix(arg, "__") && strings.HasSuffix(arg, "__") {
		return arg[2 : n-2]
	}
	return arg
}

// stdSaid records the attribute a in brackets, of all that a declaration
// declares or of the declarator that spec stands in, which has no other effect.
func (l *lexer) stdSaid(a stdAttr, spec *stdSpec, attrs *declAttrs, all bool) {
	if a.kind = 0; a.standard && a.name == "maybe_unused" {
		return
	}
	if l.inParams() {
		attrs.late = append(attrs.late, a.declAttr)
		return
	}
	if a.decl = spec.commas; all {
		a.decl = allDeclarators
	}
	l.frame.attrs = append(l.frame.attrs, a.declAttr)
}

// sayEnum records the attribute a of the enum that has just been closed, and
// reports whether it stands behind one: in front of the body the parser gets it.
func (l *lexer) sayEnum(a declAttr) bool {
	if l.scope.tagKeyword != 0 {
		return false
	}
	l.sayTag("enum "+l.lastEnum, declAttrs{said: []declAttr{a}})
	return true
}
