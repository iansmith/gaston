package main

import (
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// oldc.go — what C90 allowed and C99 removed or made obsolescent, which GCC 13
// still compiles in its default mode. The diagnostics, and whether each is a
// warning or an error under which options, are those of GCC 13.
//
// An old-style function definition (C11 6.9.1) names its parameters in an
// identifier list and declares them between the declarator and the body:
//
//	int f(a, b) char a; float b; { ... }
//
// Such a function has no prototype. Its callers pass every argument after the
// default argument promotions, so each parameter arrives in its promoted type
// and is converted to its declared type on entry (6.9.1p10). The definition is
// compiled as
//
//	int f(int a', double b') { char a = a'; float b = b'; ... }
//
// A prototype that is in scope at the definition replaces the promoted types:
// then the callers pass what the prototype says.

// removedInC99 reports the use of something that C99 removed: nothing in C90
// unless an option asks, an error with -pedantic-errors, else a warning.
func (l *lexer) removedInC99(msg string) {
	switch removedInC99At(l.srcPos, msg) {
	case 'E':
		l.Error(msg)
	case 'w':
		l.warn(msg)
	}
}

// implicitInt reports declaration specifiers without a type specifier, which
// mean int in C90 (C90 6.5.2). The parser has read one token past them.
func (l *lexer) implicitInt() {
	what := " in declaration"
	switch l.prevTok {
	case ';':
		return // no declarator: emptyDeclaration reports it
	case ID, '*', '(':
		if l.definitionFollows() {
			l.removedInC99("return type defaults to 'int'")
			return
		}
		if l.prevTok == ID {
			what += fmt.Sprintf(" of '%s'", l.lastWord())
		} else if name := l.declaratorName(); name != "" {
			what += fmt.Sprintf(" of '%s'", name)
		}
	case ')', ',':
		what = " in type name"
	}
	l.removedInC99("type defaults to 'int'" + what)
}

// declaratorName returns the name that the rest of a declarator, behind a "*"
// or a "(", declares, "" if it begins with none.
func (l *lexer) declaratorName() string {
	defer l.goTo(l.here())
	for {
		switch l.skipAttributes(); {
		case l.pos < len(l.src) && (l.src[l.pos] == '*' || l.src[l.pos] == '('):
			l.pos++
		default:
			word := l.word()
			if _, ok := qualifierWords[word]; !ok {
				return word
			}
		}
	}
}

// lastWord returns the identifier that the lexer read last.
func (l *lexer) lastWord() string {
	start := l.pos
	for start > 0 && (isLetter(l.src[start-1]) || strings.IndexByte("0123456789$\\", l.src[start-1]) >= 0 || l.src[start-1] >= 0x80) {
		start--
	}
	return identSpelling(l.src[start:l.pos])
}

// definitionFollows reports whether the declarator being read is that of a
// function definition: it comes before a body, or before the declarations of
// the parameters of an old-style definition. The parser cannot tell yet, and
// gcc's words for the missing type differ. The lexer is past the first token
// of the declarator.
func (l *lexer) definitionFollows() bool {
	depth := 0
	if l.prevTok == '(' {
		depth = 1
	}
	// complete: the declarator ended with a parameter list or an array size.
	complete := false
	attribute := false // the parentheses that come are those of one
	for i := l.pos; i < len(l.src); {
		switch c := l.src[i]; {
		case c == '#' && l.src[i-1] == '\n': // a line marker of the preprocessor
			i += strings.IndexByte(l.src[i:]+"\n", '\n')
		case c == ' ' || c == '\t' || c == '\n':
			i++
		case c == '(' || c == '[':
			depth++
			i++
		case c == ')' || c == ']':
			if depth--; depth < 0 {
				return false
			}
			if complete = depth == 0 && !attribute; depth == 0 {
				attribute = false
			}
			i++
		case depth > 0:
			i++
		case c == '*':
			complete = false
			i++
		case isLetter(c):
			end := i
			for end < len(l.src) && (isLetter(l.src[end]) || isDigit(l.src[end])) {
				end++
			}
			if word := l.src[i:end]; !complete && strings.HasPrefix(word, "__attribute") {
				attribute = true
			} else if complete {
				// A declaration can go on with an attribute or an assembler name.
				return !strings.HasPrefix(word, "__attribute") && !strings.HasPrefix(word, "__asm") && word != "asm"
			}
			i = end // a qualifier, or the name
		default:
			return c == '{' && complete
		}
	}
	return false
}

// noSpecifiers returns the specifiers of the declaration of d, which has none:
// those of an int. isDef: it is a function definition.
func (l *lexer) noSpecifiers(d *Declarator, isDef bool) *DeclSpec {
	l.at(d.pos, func() {
		if isDef && len(d.derivs) == 0 {
			// Not the start of a function definition: the name was meant as a type.
			l.Error(fmt.Sprintf("unknown type name '%s'", d.Name))
			return
		}
		if isDef {
			l.removedInC99("return type defaults to 'int'")
			return
		}
		l.pedantic("data definition has no type or storage class")
		l.removedInC99(fmt.Sprintf("type defaults to 'int' in declaration of '%s'", d.Name))
	})
	return &DeclSpec{BaseType: leafCType(TypeInt)}
}

// oldState is what the lexer knows about old-style function definitions.
type oldState struct {
	cur  *oldFunction        // the function definition whose body has not begun
	defs map[string][]*CType // function -> the promoted types of the parameters of its old-style definition

	closing  bool   // the "}" of a struct is still to come, after the ";" that lexMember gave in its place
	longAt   srcPos // where the last "long" is, see longlong90.go
	noDecl   int    // for how many tokens the ";" at noDeclAt is still the one that attributeOnly reported: 2, 1, 0
	noDeclAt srcPos

	code     []bool // by depth of block: its last item is a statement, see c90.go
	forNoted bool   // the note after the first for declaration of C90 is given

	escapeSays []func(elem TypeKind) // messages about the literal being scanned, see escrange.go
}

// oldFunction is a function definition between its declarator and its body.
type oldFunction struct {
	head     *funcHead
	names    []*Node         // the identifier list; the nodes get the declared types
	isOld    bool            // the declarator has an identifier list or "()"
	declared map[string]bool // parameters that have a declaration
	scope    *lexScope       // what the declarations of the parameters declare, see prototype.go
	proto    *FuncType       // the prototype in scope, nil if there is none
	builtin  *FuncType       // the type of the library builtin that the name was before, if the results agree

	functionAttrs int // the number of attributes in lexer.frame.attrs that are the function's: see oldParamAttrs
	declarators   int // how many the current declaration of parameters has had
}

// oldName is one name of an identifier list: an int until it is declared.
func oldName(pos srcPos, name string) *Node {
	n := ctNode(KindParam, leafCType(TypeInt), name)
	n.Pos = pos
	return n
}

// namesOnly reports an identifier list anywhere but in the declarator of a
// function definition. The function then has no prototype.
func (l *lexer) namesOnly(dv derivation) {
	if len(dv.names) > 0 {
		l.pedantic("parameter names (without types) in function declaration")
	}
}

// oldFunctionHead is beginFunction for a declarator that may have an identifier
// list.
func (l *lexer) oldFunctionHead(ds *DeclSpec, d *Declarator) *funcHead {
	nested := l.inBlock()
	if nested {
		l.beginNested(ds, d)
	}
	o := &oldFunction{declared: make(map[string]bool)}
	if len(d.derivs) > 0 && d.derivs[0].kind == TypeFuncPtr {
		o.names, d.derivs[0].names = d.derivs[0].names, nil
		o.isOld = len(d.derivs[0].params) == 0 && (len(o.names) > 0 || !emptyIsVoid())
		d.derivs[0].old = o.isOld
	}
	if o.isOld {
		l.oldStyle(d)
	}
	seen := make(map[string]bool)
	for _, p := range o.names {
		if seen[p.Name] {
			l.Error(fmt.Sprintf("multiple parameters named '%s'", p.Name))
		}
		seen[p.Name] = true
	}
	var before *FuncType
	if sig := l.sym.funcs[d.Name]; sig != nil && sig.typ != nil && !sig.typ.NoProto {
		before = sig.typ
	}
	builtin := l.builtinPrototype(d.Name, ds.IsStatic || nested)
	h := l.beginFunction(ds, d)
	if fn := h.node.Fn; o.isOld && before == nil && builtin != nil && compatible(orVoid(builtin.Ret), orVoid(fn.Ret)) {
		o.builtin = builtin
	}
	if fn := h.node.Fn; o.isOld && before != nil && compatible(orVoid(before.Ret), orVoid(fn.Ret)) {
		o.proto = before
	}
	if o.isOld {
		l.params = o.names
		h.node.OldDef = true
	}
	o.head = h
	l.old.cur = o
	return h
}

// builtinPrototype returns the type of gcc's library builtin if that is what
// the name means where its definition begins, else nil. isStatic says that the
// definition has internal linkage: it is another function then.
func (l *lexer) builtinPrototype(name string, isStatic bool) *FuncType {
	sig := l.sym.funcs[name]
	if isStatic || sig != nil && sig.IsStatic || !plainBuiltin(name) || l.sym.replaced[name] {
		return nil
	}
	if n := libraryBuiltins()[name]; n != nil {
		return n.Fn
	}
	return nil
}

// matchBuiltin compares the parameters of an old-style definition, of the
// types that they have and that callers pass, with those of the library
// builtin of the name. As in gcc, that takes nothing but a warning: the
// function is defined as it is written.
func (l *lexer) matchBuiltin(o *oldFunction, passed []*CType) {
	want := o.builtin.Params
	for i, p := range o.names {
		if i == len(want) {
			break
		}
		if want := inFuncType(want[i]); compatible(passed[i], want) {
			continue
		} else if compatible(inFuncType(paramCType(p)), want) {
			l.at(p.Pos, func() { l.pedantic(fmt.Sprintf("promoted argument '%s' doesn't match built-in prototype", p.Name)) })
		} else {
			l.at(p.Pos, func() { l.warn(fmt.Sprintf("argument '%s' doesn't match built-in prototype", p.Name)) })
		}
	}
	if len(o.names) != len(want) {
		l.at(o.head.node.Pos, func() { l.warn("number of arguments doesn't match built-in prototype") })
	}
}

// oldParam declares a parameter of the function definition being parsed.
func (l *lexer) oldParam(ds *DeclSpec, d *Declarator) {
	o := l.old.cur
	if o == nil {
		return
	}
	if !o.isOld {
		if !o.declared[""] {
			l.Error("old-style parameter declarations in prototyped function definition")
		}
		o.declared[""] = true // reported
		return
	}
	var p *Node
	for _, name := range o.names {
		if name.Name == d.Name {
			p = name
		}
	}
	l.oldParamAttrs(d)
	decl := l.param(ds, d)
	switch {
	case p == nil:
		l.Error(fmt.Sprintf("declaration for parameter '%s' but no such parameter", d.Name))
		return
	case o.declared[d.Name]:
		l.Error(fmt.Sprintf("redefinition of parameter '%s'", d.Name))
		return
	case decl.Type == TypeVoid && decl.CT == nil:
		l.Error(fmt.Sprintf("parameter '%s' declared with void type", d.Name))
		return
	}
	o.declared[d.Name] = true
	decl.Pos, decl.Name = p.Pos, p.Name
	*p = *decl
}

// at calls report with pos as the position of what it reports.
func (l *lexer) at(pos srcPos, report func()) {
	defer func(here srcPos) { l.srcPos = here }(l.srcPos)
	l.srcPos = pos
	report()
}

// beginOldDecl and endOldDecl enclose each declaration of parameters. The tags
// and enumeration constants declared there belong to the function: they are in
// one scope, which is open during these declarations and which the body takes
// over like that of a parameter list.
func (l *lexer) beginOldDecl() {
	o, t := l.old.cur, &l.scope
	l.frame.commas, o.declarators = 0, 0
	l.top().inDecl = true // if the function has no specifiers, the lexer has seen no declaration yet
	if o.scope == nil {
		l.beginProto()
		o.functionAttrs = len(l.frame.attrs)
		if isAttrToken(l.prevTok2) { // the last one is what the declaration begins with
			l.attrAfterDeclarator()
		}
		o.scope = t.protos[len(t.protos)-1]
		return
	}
	for _, declare := range o.scope.undo {
		declare()
	}
	t.protos = append(t.protos, o.scope)
}

func (l *lexer) endOldDecl() {
	l.endProto(false)
	l.scope.fnProto = l.old.cur.scope
	l.frame.attrs = l.frame.attrs[:l.old.cur.functionAttrs]
}

// oldEmptyDecl is a declaration without declarators among those of the
// parameters.
func (l *lexer) oldEmptyDecl() { l.pedantic("empty declaration") }

// endOldParams completes an old-style definition when its body begins: the
// function gets the parameters as the callers pass them and the declarations
// that convert them.
func (l *lexer) endOldParams() {
	o := l.old.cur
	l.old.cur = nil
	if o == nil || !o.isOld {
		return
	}
	h, n := o.head, o.head.node
	var sizes, convert []*Node
	var promoted []*CType
	for _, p := range o.names {
		if !o.declared[p.Name] {
			l.at(p.Pos, func() { l.removedInC99(fmt.Sprintf("type of '%s' defaults to 'int'", p.Name)) })
		}
		if why := l.incompleteParam(p); why != "" {
			l.at(p.Pos, func() { l.Error(fmt.Sprintf("parameter '%s' has incomplete type: %s", p.Name, why)) })
		}
		sizes = append(sizes, l.noteDecls(p.Children)...)
		p.Children = nil
		promoted = append(promoted, promotedArg(paramCType(p)))
	}
	if o.builtin != nil {
		l.matchBuiltin(o, promoted)
	}
	if o.proto != nil && len(o.proto.Params) != len(o.names) {
		l.Error("number of arguments doesn't match prototype")
		o.proto = nil
	}
	if o.proto != nil && o.proto.Variadic {
		l.warn(fmt.Sprintf("'%s' defined as variadic function without prototype", n.Name))
	}
	n.Children = nil
	for i, p := range o.names {
		declared, passed := inFuncType(paramCType(p)), promoted[i]
		if o.proto != nil {
			switch want := inFuncType(o.proto.Params[i]); {
			case compatible(passed, want):
				passed = want
			case compatible(declared, want):
				// GCC takes the parameter as the prototype says, and says
				// nothing if the function is static.
				if k := l.linkage[n.Name]; k == nil || !k.internal {
					l.pedantic(fmt.Sprintf("promoted argument '%s' doesn't match prototype", p.Name))
				}
				passed = declared
			default:
				l.Error(fmt.Sprintf("argument '%s' doesn't match prototype", p.Name))
			}
		}
		if passed.Kind == declared.Kind || declared.Kind == TypeBool {
			// GCC takes a _Bool as it does with a prototype: from the low byte.
			n.Children = append(n.Children, p)
			continue
		}
		arrives := ctNode(KindParam, passed, oldArgPrefix+p.Name)
		arrives.Pos = p.Pos
		n.Children = append(n.Children, arrives)
		local := ctNode(KindVarDecl, paramCType(p), p.Name)
		local.Pos, local.IsRegister = p.Pos, p.IsRegister
		local.Children = []*Node{{Pos: p.Pos, Kind: KindVar, Name: arrives.Name}}
		convert = append(convert, local)
	}
	if o.proto != nil {
		if o.proto.Variadic {
			n.Children = append(n.Children, &Node{Kind: KindParam, Type: TypeVoid, Name: "..."})
		}
		n.Fn = newFuncType(n.Fn.Ret, n.Children)
		if len(o.names) == 0 {
			n.Fn.NoProto = false // "(void)"
		}
		n.NoProto = false
	} else {
		if l.old.defs == nil {
			l.old.defs = make(map[string][]*CType)
		}
		l.old.defs[n.Name] = promoted
	}
	h.sizes = append(append(convert, sizes...), h.sizes...)
}

// oldArgPrefix begins the name under which a parameter of an old-style
// definition arrives, when that is not in its declared type.
const oldArgPrefix = "#arg."

// arrivesAs returns that name if decl declares such a parameter in its
// declared type, and "" for every other declaration.
func arrivesAs(decl *Node) string {
	if len(decl.Children) != 1 || decl.Children[0].Kind != KindVar {
		return ""
	}
	// Either may have got a number (blockscope.go).
	arg := decl.Children[0].Name
	if name, ok := strings.CutPrefix(arg, oldArgPrefix); ok && writtenName(name) == writtenName(decl.Name) {
		return arg
	}
	return ""
}

// promotedArg returns the type of an argument of type ct after the default
// argument promotions (C11 6.5.2.2p6).
func promotedArg(ct *CType) *CType {
	plain := unqualified(ct)
	switch kind := promoteKind(plain.Kind); {
	case plain.Kind == TypeFloat || plain.Kind == TypeFP16:
		plain = leafCType(TypeDouble)
	case kind != plain.Kind:
		plain = leafCType(kind)
	}
	return atomicAs(ct, plain)
}

// protoAfterOldDef checks the declaration of the function name with type ct
// against an earlier old-style definition of it: a prototype must take what
// the definition's callers pass.
func (l *lexer) protoAfterOldDef(name string, ct *CType) {
	passed, defined := l.old.defs[name]
	fn := ct.Fn
	if !defined || fn == nil || fn.NoProto || fn.Variadic {
		return
	}
	for _, p := range fn.Params {
		if !compatible(promotedArg(p), inFuncType(p)) {
			return // not compatible with any function without a prototype: semcheck reports it
		}
	}
	switch {
	case len(fn.Params) > len(passed):
		l.Error(fmt.Sprintf("prototype for '%s' declares more arguments than previous old-style definition", name))
		return
	case len(fn.Params) < len(passed):
		l.Error(fmt.Sprintf("prototype for '%s' declares fewer arguments than previous old-style definition", name))
		return
	}
	for i, p := range fn.Params {
		if !compatible(passed[i], inFuncType(p)) {
			l.Error(fmt.Sprintf("prototype for '%s' declares argument %d with incompatible type", name, i+1))
			return
		}
	}
	l.warn(fmt.Sprintf("prototype for '%s' follows non-prototype definition", name))
}

// valueFromVoid reports "return e;" in a function that returns void, where e
// has type t. C90 and C99 forbid it (C90 6.6.6.4, C99 6.8.6.4p1); gcc evaluates
// e and returns, with a warning that -pedantic-errors makes an error; if e is
// void itself it says so with -pedantic only. "return;" in a function that returns a
// value, which only C99 forbids, is reported where it is checked.
func (st *symTable) valueFromVoid(t TypeKind, errs *[]string) {
	if t != TypeVoid {
		st.report(errs, ifPedantic, "'return' with a value, in function returning void")
	} else {
		st.report(errs, ifPedantic, "ISO C forbids 'return' with expression, in function returning void")
	}
}

// oldIndex checks the designation of "[index] value", the form without "="
// that GNU C had before C99 and gcc still takes for one array index. gcc says
// nothing about it unless asked to be pedantic.
func (l *lexer) oldIndex(designators []*Node) []*Node {
	if len(designators) != 1 || designators[0].Op != "[" {
		l.Error("expected '=' before the initializer")
	} else {
		l.pedantic("obsolete use of designated initializer without '='")
	}
	return designators
}

// oldMember is the designation of "member: value", GNU C's form of
// ".member = value" before C99.
func (l *lexer) oldMember(pos srcPos, name string) []*Node {
	l.pedantic("obsolete use of designated initializer with ':'")
	return []*Node{{Pos: pos, Kind: KindInitEntry, Op: ".", Name: name}}
}

// endifLabel reports the tokens rest after the #else or #endif of a
// conditional of f. Old programs name the condition there ("#endif DEBUG"),
// which C90 does not allow either; gcc ignores them with a warning that
// -pedantic-errors makes an error, unless the conditional is in a group that
// is skipped.
func (p *preprocessor) endifLabel(f *ppFile, dir string, rest []ppTok, line int) {
	if len(rest) == 0 || len(f.conds) < 2 || !f.conds[len(f.conds)-2].active {
		return
	}
	p.extraTokens(dir, true, line)
}

// ── character constants of more than one character ───────────────────────────

// A constant like 'ab' was the way to write a tag of a few bytes; its value
// is the implementation's. gcc's is an int with eight bits of each character,
// the last one lowest, and of the last four if there are more, which it calls
// too long. With an encoding prefix the value is the last character's, and
// more than one is too long as well.

// charConstantWarning returns gcc's warning of a character constant of n
// characters, or "" if it has none.
func charConstantWarning(prefixed bool, n int) string {
	switch {
	case n > 4 || prefixed && n > 1:
		return "character constant too long for its type"
	case n > 1:
		return "multi-character character constant"
	}
	return ""
}

// charConstant reads a character constant, at its opening quote. Without a
// prefix it is an int: one byte, with the sign that char has, or, with a
// warning, up to four, the first in
// the highest place, and a universal character name is the bytes of its UTF-8
// form. With L, u or U it has the type of the prefix and the value of its last
// element, where a character is one element, or two of 16 bits if it does not
// fit in one. With u8, C2X's, it is an unsigned char and one byte of UTF-8:
// gcc refuses what takes more.
func (l *lexer) charConstant(lval *yySymType) int {
	elem, prefixed := l.charPrefix()
	l.pos++
	var chars []int
	// character appends what a character of the source, or one that a
	// universal character name names, is in a constant with a prefix.
	character := func(r rune) {
		if hi, lo := utf16.EncodeRune(r); elem == TypeUnsignedShort && r > 0xffff {
			chars = append(chars, int(hi), int(lo))
		} else if elem == TypeChar {
			for _, b := range appendUTF8(nil, uint32(r)) {
				chars = append(chars, int(b))
			}
		} else {
			chars = append(chars, int(r))
		}
	}
	for {
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
			l.Error("unterminated character literal")
			return 0
		}
		c := l.src[l.pos]
		if c == '\'' {
			l.pos++
			break
		}
		switch {
		case c == '\\':
			l.pos++
			ch, ok := l.scanEscape()
			switch {
			case !ok:
				return 0
			case !ch.ucn:
				chars = append(chars, ch.val)
			case prefixed:
				l.checkUTF16([]strChar{ch}, elem)
				character(rune(ch.val))
			default:
				for _, b := range appendUTF8(nil, uint32(ch.val)) {
					chars = append(chars, int(b))
				}
			}
		case prefixed:
			r, size := utf8.DecodeRuneInString(l.src[l.pos:])
			character(r)
			l.pos += size
		default:
			chars = append(chars, int(c))
			l.pos++
		}
	}
	l.sayEscapes(elem, false)
	if len(chars) == 0 {
		l.Error("empty character constant")
		return 0
	}
	if msg := charConstantWarning(prefixed, len(chars)); msg != "" && elem == TypeChar && prefixed {
		l.Error(msg)
		return 0
	} else if msg != "" {
		l.warn(msg)
	}
	lval.ival = chars[len(chars)-1]
	if prefixed && elem == TypeChar {
		lval.ival, lval.kind, lval.flag = lval.ival&0xff, TypeUnsignedChar, false
		return NUM
	}
	if prefixed {
		switch lval.ival &= 0xffffffff; elem {
		case TypeUnsignedShort:
			lval.ival &= 0xffff
		case TypeInt: // a wchar_t that is signed
			lval.ival = int(int32(lval.ival))
		}
		lval.kind, lval.flag = elem, false
		return NUM
	}
	if len(chars) > 1 {
		var v uint32
		for _, c := range chars {
			v = v<<8 | uint32(c)&0xff
		}
		lval.ival = int(int32(v))
	} else if lval.ival &= 0xff; targetSystem.charSigned {
		lval.ival = int(int8(lval.ival)) // the value of a char, as an int
	}
	return CHAR_LIT
}

// charPrefix returns the element type that the prefix of the character
// constant at the opening quote gives it: L, u, U or, in C2X, u8, the whole
// word before the quote. Without one, and where the standard in use does not
// have the prefix (prefixes.go), the constant has no prefix.
func (l *lexer) charPrefix() (elem TypeKind, prefixed bool) {
	start := l.pos
	for start > 0 && (isLetter(l.src[start-1]) || isDigit(l.src[start-1])) {
		start--
	}
	elem, prefixed = prefixElem(l.src[start:l.pos])
	return elem, prefixed && encodingPrefix(l.src[start:l.pos], '\'')
}

// ── declarations that declare nothing ────────────────────────────────────────

// emptyDeclaration reports a declaration without declarators as gcc does. One
// that declares or defines a tag has its use, "struct s;"; in any other the
// type is useless, which gcc makes a warning and -pedantic-errors an error,
// and so is a storage class or a qualifier, of which gcc only warns.
func (l *lexer) emptyDeclaration(ds *DeclSpec) {
	if ds.constexprs > 0 {
		l.Error("'constexpr' in empty declaration")
	}
	// said is 1 after an error or what -pedantic-errors makes one, 2 after a warning.
	said := 0
	if ds.stdPrefix {
		said = 1 // "[[a]] int;": gcc has said "empty declaration" (emptyDecl), and no more of it
	}
	typed := ds.named != nil || len(ds.keywords) > 0
	storage, qualified := ds.nStorage > 0, ds.quals != 0
	pedwarn := func(msg string) {
		if !ds.stdPrefix {
			l.pedantic(msg)
		}
		said = 1
	}
	switch {
	case !typed: // int by default
	case !ds.isTagged:
		pedwarn("useless type name in empty declaration")
	case ds.isAnon:
		pedwarn("unnamed struct/union that defines no instances")
	case ds.tagDef || !l.tagKnown(ds.named):
		// It defines the tag, or declares it.
	case storage:
		pedwarn("empty declaration with storage class specifier does not redeclare tag")
	case qualified:
		pedwarn("empty declaration with type qualifier does not redeclare tag")
	case ds.named.Kind != TypeStruct:
		l.pedantic("empty declaration of 'enum' type does not redeclare tag")
	}
	if ds.IsInline {
		l.Error("'inline' in empty declaration")
		said = 1
	}
	if ds.noreturn {
		l.Error("'_Noreturn' in empty declaration")
		said = 1
	}
	if ds.automatic != "" && l.atFileScope() {
		l.Error(fmt.Sprintf("'%s' in file-scope empty declaration", ds.automatic))
		said = 1
	}
	if said == 0 && storage {
		l.warn("useless storage class specifier in empty declaration")
		said = 2
	}
	if said == 0 && qualified {
		l.warn("useless type qualifier in empty declaration")
		said = 2
	}
	if said != 1 && !ds.isTagged {
		l.pedantic("empty declaration")
	}
}

// tagKnown reports whether the tag of a struct, union or enum type was defined
// before. One that was only declared, "struct s;", is not found here.
func (l *lexer) tagKnown(ct *CType) bool {
	if ct.Kind == TypeStruct {
		return l.sym.structDefs[ct.Tag] != nil
	}
	return ct.Kind != TypeVoid // see enumRef
}

// emptyMember reports a member declaration without declarators that is no
// anonymous struct or union: "struct s { int; };".
func (l *lexer) emptyMember() { l.pedantic("declaration does not declare anything") }

// keepsVoid is called with the definition of a function, of type ct. A
// definition without a type specifier, "f() { }", of a function that was
// declared to return void defines that function: GCC keeps void for the type
// that it returns, with "conflicting types for 'f'", which it only warns of
// unless -pedantic-errors asks. That was the way to define a void function
// before the word existed for everyone. A declaration without a type
// specifier has no such rule, nor a definition after another one.
func (l *lexer) keepsVoid(ds *DeclSpec, d *Declarator, ct *CType) *CType {
	old := l.sym.funcs[d.Name]
	switch {
	case ds.named != nil || len(ds.keywords) > 0: // not int by default
	case ct == nil || !ct.IsFuncType || ct.Fn == nil || ct.Fn.Ret == nil || ct.Fn.Ret.Kind != TypeInt:
	case old == nil || old.typ == nil || !old.IsExtern || old.Predeclared:
	case old.typ.Ret != nil && (old.typ.Ret.Kind != TypeVoid || old.typ.Ret.IsFuncType):
	default:
		l.inlinePedwarn(d.pos, fmt.Sprintf("conflicting types for '%s'", d.Name))
		fn, kept := *ct.Fn, *ct
		fn.Ret, kept.Fn = leafCType(TypeVoid), &fn
		return &kept
	}
	return ct
}

// noMemberDecl is what GCC says with -pedantic of a member declaration that is
// only attributes.
const noMemberDecl = "ISO C forbids member declarations with no members"

func init() {
	warningClasses = append(warningClasses, struct{ text, class string }{noMemberDecl, "pedantic"})
}

// attributeOnly is called with a ";" and the text that the lexer has read to
// find it. A declaration that is attributes and nothing else,
// "__attribute__((unused));", declares nothing; the lexer has dropped the
// attributes and the parser sees a ";" too many, of which it says nothing in a
// block or a struct and "extra ';'" in a file with -pedantic. GCC says "empty
// declaration" in each place, a warning that -pedantic-errors makes an error,
// and for a member, with -pedantic, noMemberDecl in its place. The attributes of
// a statement, fallthrough and assume, are no declaration.
func (l *lexer) attributeOnly(text string) {
	switch {
	case !strings.Contains(text, "__attribute"), nullStatementAttr(text) != "":
		return
	case l.scope.substatement || l.prevTok == int('}') && (l.closedStruct || l.closedEnum || l.closedInit),
		l.labelColon || l.prevTok == int(':') && l.top().aggregate:
		return // of a statement, a label or what stands before them: attrsElsewhere
	case l.prevTok != 0 && !strings.ContainsRune(";{}:", rune(l.prevTok)):
		return // the attributes of what stands before them
	}
	l.old.noDecl, l.old.noDeclAt = 2, l.tokPos // until the parser has reduced the ";", one token later at most
	if l.frame.structBody && warnOpts.enabled("pedantic") {
		if !inSystemHeader(l.tokPos.file, l.tokPos.line) {
			l.pedantic(noMemberDecl)
		}
		return
	}
	l.inlinePedwarn(l.tokPos, "empty declaration")
}

// lexMember is l.lex for the parser, which asks a ";" after every member of a
// struct or union. The last one may do without: "struct s { int a }" was
// accepted by the compilers that took the ";" for a separator, and GCC accepts
// it with "no semicolon at end of struct or union", a warning that
// -pedantic-errors makes an error. The parser is given the ";" that is missing,
// and the "}" after it.
func (l *lexer) lexMember(lval *yySymType) int {
	if l.old.closing {
		l.old.closing = false
		return int('}')
	}
	start := l.pos
	l.old.noDecl = max(l.old.noDecl-1, 0)
	tok := l.lex(lval)
	switch tok {
	case IMAGNUM:
		l.gnuC(l.tokPos, imaginaryConstant)
	case LONG:
		l.old.longAt = l.tokPos
	case int(';'):
		l.attributeOnly(l.src[start:l.pos])
	}
	if tok == int('}') && l.frame.structBody && l.prevTok != int(';') && l.prevTok != int('{') {
		l.inlinePedwarn(l.srcPos, "no semicolon at end of struct or union")
		l.old.closing = true
		return int(';')
	}
	return tok
}
