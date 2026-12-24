package main

import (
	"fmt"
	"slices"
	"strings"
)

// stdattr.go — attributes in the syntax of C23: [[name]] and [[gnu::name(args)]].
//
// gcc 13 has the syntax in every mode. [[gnu::name]] is the attribute that
// __attribute__((name)) is, and goes through the same functions here
// (attribute, place, applyAttr: attrs.go). What differs is where one may stand
// and what it then belongs to, which the syntax of C23 fixes:
//
//	[[a]] int x, y;         before the specifiers: what is declared, x and y
//	int x [[a]], y;         after the declared name: x
//	int [[a]] x;            after the specifiers: the type int
//	int * [[a]] p;          after a star: the pointer type
//	int v[3] [[a]];         after an array or function declarator: that type
//	struct [[a]] s { };     after struct, union or enum: the type
//	enum { A [[a]] };       after the name of an enumerator: the enumerator
//	[[a]] x = 1;  [[a]] l:  before a statement or a label
//	[[a]];                  alone, as a declaration
//
// and nowhere else: not between specifiers, after an initializer or in an
// expression. So the lexer gives a sequence of specifiers to the parser as one
// token, STD_ATTR, the grammar says where that may stand, and the function
// that its rule there calls says what the attributes mean in that place.
// __attribute__ is looser: one after a type moves on to the declaration, where
// one in brackets is an attribute of the type and, if it says something about
// a declaration, is ignored with a warning.
//
// The token is transparent to the lexer's view of the declaration (see
// transparent), like __extension__.

// stdSpec is a sequence of attribute specifiers, the value of a STD_ATTR
// token: its index in lexer.std. What the lexer knew when it read it and the
// parser may no longer know when it reduces the rule, because the lexer is
// one token ahead, is kept with it.
type stdSpec struct {
	attrs     []stdAttr
	commas    int  // the declarators before it in the declaration
	atFile    bool // outside of any function
	afterAttr bool // "__attribute__((a))" stands directly in front of it
	inSwitch  bool // inside the body of a switch statement
}

// stdAttr is one attribute of such a sequence, as attribute returns it. Its
// kind is 0 if gaston does nothing with it.
type stdAttr struct {
	declAttr
	standard bool // written without a prefix: an attribute of the standard
}

// enumHead is the beginning of the definition of an enumerated type: what
// enumSpec takes, with the tag and the attributes that __attribute__ gave it,
// and the attributes in brackets, which the declaration gets as well.
type enumHead struct {
	spec  *structSpec
	attrs declAttrs
}

// stdEnumHead is the head of "enum [[a]] tag {", where old are the attributes
// in the old spelling that follow the brackets. A "packed" in the brackets
// packs the type as one of those does.
func stdEnumHead(tag string, old, std declAttrs) enumHead {
	old.packed = old.packed || std.packed
	mode := declAttrs{enumMode: std.enumMode}
	mode.add(declAttrs{enumMode: old.enumMode})
	old.enumMode, std.enumMode = mode.enumMode, 0
	old.nodiscard = std.nodiscard
	return enumHead{spec: &structSpec{typ: &CType{Enum: tag}, attrs: old}, attrs: std}
}

// stdSecond reports whether the bracket just read is the first of "[[", and
// consumes the second. In C nothing else begins with two brackets, which may
// have white space between them.
func (l *lexer) stdSecond() bool {
	from := l.here()
	if l.skipSpace(); l.pos < len(l.src) && l.src[l.pos] == '[' {
		l.pos++
		return true
	}
	l.goTo(from)
	return false
}

// stdAttrs reads a sequence of attribute specifiers from behind the "[[" of
// the first and returns its token.
func (l *lexer) stdAttrs(lval *yySymType) int {
	spec := &stdSpec{commas: l.frame.commas, atFile: len(l.scope.scopes) == 1 && len(l.scope.protos) == 0}
	for _, s := range l.scope.scopes {
		spec.inSwitch = spec.inSwitch || s.stmt == SWITCH
	}
	// gcc has no "__attribute__((a)) [[b]] int v;": the brackets end the
	// specifiers there.
	first := strings.LastIndexByte(l.src[:l.pos-1], '[')
	spec.afterAttr = l.attrEnd > 0 && len(strings.TrimRight(l.src[:first], " \t\r\n\f\v")) == l.attrEnd
	for more := true; more; {
		l.gnuC(srcPos{}, stdAttributes)
		if !l.stdSpecifier(spec) {
			break
		}
		from := l.here()
		if l.skipSpace(); l.pos < len(l.src) && l.src[l.pos] == '[' {
			l.pos++
			more = l.stdSecond()
		} else {
			more = false
		}
		if !more {
			l.goTo(from)
		}
	}
	if l.prevTok == ENUM {
		// Here and not in stdEnum, which the parser calls when the attributes
		// behind these, whose order with them counts, have been read.
		spec.attrs = slices.DeleteFunc(spec.attrs, func(a stdAttr) bool {
			return (a.kind == attrPacked || a.kind == attrAligned) && l.enumIgnores(a.declAttr)
		})
	}
	l.std = append(l.std, spec)
	lval.ival = len(l.std) - 1
	return STD_ATTR
}

// stdSpecifier reads the attributes of one specifier and its closing
// brackets. An error in its syntax is reported, and the result is false.
func (l *lexer) stdSpecifier(spec *stdSpec) bool {
	for {
		if l.skipSpace(); l.pos >= len(l.src) {
			l.Error("expected ']' at the end of an attribute specifier")
			return false
		}
		switch l.src[l.pos] {
		case ',':
			l.pos++
			continue
		case ']':
			l.pos++
			if l.skipSpace(); l.pos < len(l.src) && l.src[l.pos] == ']' {
				l.pos++
				return true
			}
			l.Error("expected ']' at the end of an attribute specifier")
			return false
		}
		if !l.stdAttribute(spec) {
			return false
		}
		if l.skipSpace(); l.pos >= len(l.src) || l.src[l.pos] != ',' && l.src[l.pos] != ']' {
			l.Error("expected ']' or ',' after an attribute")
			return false
		}
	}
}

// stdAttribute reads one attribute, "name", "prefix::name" or either with
// arguments, and adds it to spec if it is one that says something here.
func (l *lexer) stdAttribute(spec *stdSpec) bool {
	name, argPos, arg, hasArg := l.attrWords()
	prefix, hasPrefix := "", false
	if l.skipSpace(); !hasArg && strings.HasPrefix(l.src[l.pos:], "::") {
		if cStd.strict && cStd.version < c2x {
			// Two colons are one token only since C23, and gcc has them so in
			// its GNU modes.
			l.Error("expected ']' before ':' token: a prefixed attribute needs C2X or a GNU mode")
			return false
		}
		l.pos += 2
		l.skipSpace()
		prefix, hasPrefix = name, true
		name, argPos, arg, hasArg = l.attrWords()
	}
	switch {
	case name == "" || hasPrefix && prefix == "":
		l.Error("expected identifier in an attribute specifier")
		return false
	case hasArg && arg == "":
		l.Error("parentheses must be omitted if attribute argument list is empty")
		return true
	case !hasPrefix:
		if a, ok := l.standardAttr(name, arg, hasArg); ok {
			spec.attrs = append(spec.attrs, a)
		}
	case prefix == "gnu" && attrKinds[name] == 0 && name != "mode" && !unsupportedAttrs[name] && !ignoredAttrs[name]:
		l.warn("'gnu::" + name + "' scoped attribute directive ignored") // no attribute of gcc's
	case prefix == "gnu":
		a, ok := l.attribute(name, argPos, arg, hasArg)
		a.std = true
		if ok || a.kind == 0 && ignoredAttrs[name] {
			spec.attrs = append(spec.attrs, stdAttr{declAttr: a})
		}
	default:
		l.warn(fmt.Sprintf("'%s::%s' scoped attribute directive ignored", prefix, name))
	}
	return true
}

// standardAttr returns the attribute of the standard with that name, of
// those that gcc 13 knows: deprecated, fallthrough, maybe_unused, nodiscard
// and noreturn, which it also takes as _Noreturn, what <stdnoreturn.h> makes
// of the word. Only noreturn says something about the code; the others are of
// the kind attrStandard, for gcc's warnings where they do not belong, and
// nodiscard for those of unusedresult.go. gcc ignores any other name.
func (l *lexer) standardAttr(name, arg string, hasArg bool) (stdAttr, bool) {
	a := stdAttr{declAttr: declAttr{kind: attrStandard, name: name, std: true}, standard: true}
	switch {
	case name == "noreturn" || name == "_Noreturn":
		a.kind, a.name, a.num, a.str = attrNoReturn, "noreturn", standardSyntax, name
		fallthrough
	case name == "fallthrough" || name == "maybe_unused":
		if hasArg {
			l.Error("'" + a.name + "' attribute does not take any arguments")
			return a, false
		}
	case name == "deprecated" || name == "nodiscard":
		if reason, ok := attrString(arg); ok {
			a.str = nodiscardReason(reason)
		} else if hasArg {
			l.Error("the argument of attribute '" + name + "' is not a string literal")
			return a, false
		}
	default:
		l.warn("'" + name + "' attribute ignored")
		return a, false
	}
	return a, true
}

// inParams reports whether the parser is inside a parameter list.
func (l *lexer) inParams() bool { return len(l.scope.protos) > 0 }

// alignedType returns ct aligned to at least n bytes: another type, as a
// typedef name with the attribute "aligned" is.
func alignedType(ct *CType, n int) *CType {
	if n <= ct.Align {
		return ct
	}
	out := *ct
	out.Align = n
	return &out
}

// stdDecl is called for "[[a]] specifiers": the attributes are those of
// everything that the declaration declares, as __attribute__ in that place.
func (l *lexer) stdDecl(h int, ds *DeclSpec) *DeclSpec {
	if l.std[h].afterAttr {
		l.Error("syntax error: attributes in brackets after __attribute__ in front of a declaration")
	}
	ds.stdPrefix = true
	for _, a := range l.std[h].attrs {
		switch a.kind {
		case 0:
		case attrPacked:
			ds.attrs.packed = true
		case attrTransparent:
			ds.attrs.transparentNo = true
		case attrMode:
			ds.attrs.mode = a.num
		default:
			l.stdDeclared(a, l.std[h], &ds.attrs, true)
		}
	}
	return ds
}

// stdDeclared takes the attribute a of a declaration: of all that it
// declares, or of the declarator that spec stands in. What it says about a
// parameter is known when the parameter's type is (stdParam): it waits in
// attrs.
func (l *lexer) stdDeclared(a stdAttr, spec *stdSpec, attrs *declAttrs, all bool) {
	if a.kind == attrCopy && l.inParams() {
		for _, b := range l.stdCopies([]stdAttr{a}) {
			l.stdDeclared(b, spec, attrs, all)
		}
		return
	}
	switch {
	case a.kind == attrStandard && a.name == "fallthrough":
		if all {
			l.warn("'fallthrough' attribute not followed by ';'")
		}
		l.ignored(a.declAttr)
	case a.kind == attrStandard && a.name != "nodiscard":
		// deprecated and maybe_unused: of any declaration.
	case l.inParams() && (a.kind == attrNoReturn || a.kind == attrStandard || parameterIgnores(a.kind)):
		attrs.late = append(attrs.late, a.declAttr)
	default:
		if !all {
			a.decl = spec.commas
		}
		l.place(a.declAttr, attrPlace{param: l.inParams(), all: all})
	}
}

// stdCopies returns attrs with each copy attribute replaced by what it
// copies, for a place where that is judged at once and not by applyAttr.
func (l *lexer) stdCopies(attrs []stdAttr) []stdAttr {
	var out []stdAttr
	for _, a := range attrs {
		if a.kind != attrCopy {
			out = append(out, a)
			continue
		}
		for _, b := range l.withCopies([]declAttr{a.declAttr}) {
			b.std = true
			out = append(out, stdAttr{declAttr: b})
		}
	}
	return out
}

// stdParam gives gcc's warnings for the attributes in brackets of a
// parameter of the type ct that say nothing about one.
func (l *lexer) stdParam(ct *CType, name string, late []declAttr) {
	for _, a := range late {
		msg := standardWarning(a, false, false, name)
		switch {
		case a.kind == attrNoReturn:
			msg = l.returnsWarning(ct, a)
		case parameterIgnores(a.kind):
			msg = "'" + a.name + "' attribute ignored"
		}
		if msg != "" {
			l.warn(msg)
		}
	}
}

// parameterIgnores reports whether an attribute of the kind k, which gaston
// acts on elsewhere, is ignored by gcc on a parameter with a warning.
func parameterIgnores(k attrKind) bool {
	return k == attrVisibility || k == attrUsed || k == attrAlwaysInline
}

// stdType is called for "specifiers [[a]]": the attributes are those of the
// type that the specifiers ds give, in this declaration only. One that says
// something about a variable or a function says nothing here.
func (l *lexer) stdType(ds *DeclSpec, h int) *DeclSpec {
	// What stands behind a struct, union or enum that is defined is lost
	// on it, says gcc, though an alignment makes an aligned type of it.
	defined := ""
	if ct := ds.named; ds.isTagged && ct != nil {
		switch sd := l.sym.structDefs[ct.Tag]; {
		case ct.Kind == TypeStruct && sd != nil && sd.IsUnion:
			defined = "union " + ct.Tag
		case ct.Kind == TypeStruct && sd != nil:
			defined = "struct " + ct.Tag
		case ct.Enum != "" && ct.Kind != TypeVoid:
			defined = "enum " + ct.Enum
		}
		if ds.isAnon && defined != "" {
			defined = strings.Fields(defined)[0] + " <anonymous>"
		}
	}
	named := defined
	for _, a := range l.std[h].attrs {
		if defined != "" && (a.kind == 0 || a.kind == attrAligned) {
			l.warn("ignoring attributes applied to '" + defined + "' after definition")
			defined = ""
		}
		switch a.kind {
		case 0, attrCopy:
		case attrStandard:
			l.ignored(a.declAttr)
		case attrAligned:
			ds.BaseType = alignedType(ds.BaseType, a.num)
		case attrMode:
			ds.BaseType = l.modeType(l.typeofNow(ds.BaseType, "type name"), machineModes[a.num-1])
			ds.isTagged = false // an integer type now, and no tag is declared with it
		case attrPacked:
			// gcc names the type, without its qualifiers.
			of := named
			if ct := ds.BaseType; of == "" && ct != nil && ds.named == nil {
				plain := *ct
				plain.Const = false
				of = gccTypeName(&plain)
			}
			if of == "" {
				l.ignored(a.declAttr)
				break
			}
			l.warn("'packed' attribute ignored for type '" + of + "'")
		case attrTransparent:
			l.stdTransparent(ds, a.declAttr)
		case attrVisibility:
			if ct := ds.BaseType; ct != nil && ct.Kind == TypeStruct && l.sym.structDefs[ct.Tag] != nil {
				l.Error("'visibility' attribute ignored because the type is already defined")
				break
			}
			l.warn(visibilityOfType)
		default:
			l.notOnType(a.declAttr)
		}
	}
	return ds
}

// stdName is called for "name [[a]]" in a declarator: the attributes are
// those of what d declares, as __attribute__ after the whole declarator.
func (l *lexer) stdName(d *Declarator, h int) *Declarator {
	spec := l.std[h]
	for _, a := range spec.attrs {
		switch a.kind {
		case 0:
		case attrPacked:
			d.attrs.packed = true
		case attrTransparent: // in brackets not for a typedef name either
			d.attrs.transparentNo = true
		case attrMode:
			d.attrs.mode = a.num
		default:
			l.stdDeclared(a, spec, &d.attrs, false)
		}
	}
	return d
}

// stdDeclarator is called for "declarator [[a]]", where the declarator is
// not a pointer: the attributes are behind the name, or behind an array or
// function declarator. gcc has none behind a declarator in parentheses.
func (l *lexer) stdDeclarator(d *Declarator, h int) *Declarator {
	switch {
	case d.grouped:
		l.Error("syntax error: attributes in brackets after a declarator in parentheses")
		return d
	case len(d.derivs) == 0:
		return l.stdName(d, h)
	}
	return l.stdDerived(d, h)
}

// stdPointer is called for "* [[a]]": the attributes are those of the
// pointer type that dv makes.
func (l *lexer) stdPointer(dv derivation, h int) derivation {
	for _, a := range l.std[h].attrs {
		switch a.kind {
		case 0, attrCopy:
		case attrStandard:
			l.ignored(a.declAttr)
		case attrAligned:
			dv.align = max(dv.align, a.num)
		case attrMode:
			if m := machineModes[a.num-1]; m.class != modeInt || m.size != 8 {
				l.Error("invalid pointer mode '" + m.name + "'")
			}
		case attrPacked, attrTransparent:
			l.ignored(a.declAttr)
		case attrVisibility:
			l.warn(visibilityOfType)
		default:
			l.notOnType(a.declAttr)
		}
	}
	return dv
}

// stdDerived is called for "name[n] [[a]]" and "name(parameters) [[a]]": the
// attributes are those of the array or function type, the last derivation of
// d. An alignment says nothing about a function type.
func (l *lexer) stdDerived(d *Declarator, h int) *Declarator {
	dv := &d.derivs[len(d.derivs)-1]
	if dv.names != nil {
		l.Error("syntax error: attributes in brackets after the identifier list of a function")
	}
	for _, a := range l.std[h].attrs {
		switch a.kind {
		case 0, attrCopy:
		case attrStandard:
			l.ignored(a.declAttr)
		case attrAligned:
			if dv.kind == TypeIntArray {
				dv.align = max(dv.align, a.num)
			}
		case attrMode:
			l.Error("mode '" + machineModes[a.num-1].name + "' applied to inappropriate type")
		case attrPacked, attrTransparent:
			l.ignored(a.declAttr)
		case attrVisibility:
			l.warn(visibilityOfType)
		default:
			l.notOnType(a.declAttr)
		}
	}
	return d
}

// stdTag is called for "struct [[a]]" and "union [[a]]": the attributes are
// those of the type, as __attribute__ in that place.
func (l *lexer) stdTag(h int) declAttrs {
	out := declAttrs{afterKeyword: true}
	for _, a := range l.std[h].attrs {
		switch a.kind {
		case 0, attrCopy:
		case attrVisibility, attrStandard:
			l.stdOnTag(a, &out)
		case attrPacked:
			out.packed = true
		case attrTransparent:
			out.transparent = true
		case attrAligned:
			out.align = max(out.align, a.num)
		case attrMode:
			out.mode = a.num
		default:
			l.notOnType(a.declAttr)
		}
	}
	return out
}

// stdOnTag takes a visibility behind struct, union or enum, which gcc has
// for a type in C++ only and warns of if the type has a tag (tagVisibility),
// and gives its warning for a fallthrough there. The other attributes of the
// standard are for a type too.
func (l *lexer) stdOnTag(a stdAttr, out *declAttrs) {
	switch {
	case a.kind == attrVisibility:
		out.tagVis = true
	case a.name == "nodiscard":
		out.nodiscard = &a.str
	case a.name == "fallthrough":
		l.ignored(a.declAttr)
	}
}

func (l *lexer) tagVisibility(attrs declAttrs) {
	if attrs.tagVis {
		l.warn("'visibility' attribute ignored on types")
	}
}

// stdEnum is called for "enum [[a]]", which defines the type or not.
func (l *lexer) stdEnum(h int, defines bool) declAttrs {
	out := declAttrs{afterKeyword: true}
	for _, a := range l.std[h].attrs {
		switch a.kind {
		case 0, attrCopy: // an alignment says nothing here: enumIgnores
		case attrVisibility, attrStandard:
			l.stdOnTag(a, &out)
		case attrPacked:
			out.packed, out.ofEnum = true, true
		case attrTransparent:
			l.ignored(a.declAttr)
		case attrMode:
			if defines {
				out.add(modeAttr(a.num | enumMode))
				break
			}
			out.mode = a.num
		default:
			l.notOnType(a.declAttr)
		}
	}
	return out
}

// stdTagOnly is called for a struct, union or enum specifier that has a tag
// and no body. With attributes in brackets it can only be the whole
// declaration, "struct [[a]] s;". An alignment given so is that of the type
// when it is defined later, and a union declared transparent is defined so.
func (l *lexer) stdTagOnly(spec *structSpec, attrs declAttrs) *structSpec {
	if !attrs.afterKeyword {
		return spec
	}
	// The parser has read the token that follows the tag.
	if l.prevTok != int(';') {
		l.Error("syntax error: expected ';' after a struct, union or enum tag with attributes that is not defined there")
	}
	// For a type that is defined gcc ignores the attributes.
	defined := spec.typ.Enum != "" && spec.typ.Kind != TypeVoid || spec.typ.Kind == TypeStruct && l.sym.structDefs[spec.typ.Tag] != nil
	if defined {
		l.warn("type attributes ignored after type is already defined")
	} else {
		l.tagVisibility(attrs)
		if spec.typ.Enum != "" {
			l.nodiscardTag("enum", "enum "+spec.typ.Enum, attrs)
		} else {
			l.nodiscardTag("struct", spec.typ.Tag, attrs)
		}
	}
	if attrs.mode != 0 && !defined {
		l.Error("mode '" + machineModes[attrs.mode-1].name + "' applied to inappropriate type")
	}
	if tag := spec.typ.Tag; attrs.align > 0 && tag != "" && l.sym.structDefs[tag] == nil {
		if l.tagAligns == nil {
			l.tagAligns = make(map[string]int)
		}
		l.tagAligns[tag] = max(l.tagAligns[tag], attrs.align)
	}
	if tag := spec.typ.Tag; attrs.transparent && tag != "" && !defined {
		if l.tagTransparent == nil {
			l.tagTransparent = make(map[string]bool)
		}
		l.tagTransparent[tag] = true
	}
	return spec
}

// stdTagDefined returns the attributes of the struct or union tag, which is
// being defined with attrs: an earlier "struct [[gnu::aligned(n)]] tag;"
// counts, and "union [[gnu::transparent_union]] tag;".
func (l *lexer) stdTagDefined(tag string, attrs declAttrs) declAttrs {
	l.tagVisibility(attrs)
	attrs.align = max(attrs.align, l.tagAligns[tag])
	attrs.transparent = attrs.transparent || l.tagTransparent[tag]
	return attrs
}

// stdEnumerator is called for "name [[a]]" in the list of an enum.
func (l *lexer) stdEnumerator(name string, h int) {
	for _, a := range l.stdCopies(l.std[h].attrs) {
		switch a.kind {
		case 0, attrMode:
		case attrStandard:
			if msg := standardWarning(a.declAttr, false, false, name); msg != "" {
				l.warn(msg)
			}
		case attrAligned:
			l.Error(fmt.Sprintf("alignment may not be specified for '%s'", name))
		case attrSection:
			l.Error(fmt.Sprintf("section attribute not allowed for '%s'", name))
		case attrNoInstrument:
			l.Error(fmt.Sprintf("attribute '%s' on '%s', which is not a function", a.name, name))
		default:
			l.ignored(a.declAttr)
		}
	}
}

// stdStatement is called for "[[a]] statement". No attribute that gcc 13
// has says something about a statement that is not the null statement.
func (l *lexer) stdStatement(h int) {
	for _, a := range l.std[h].attrs {
		l.ignored(a.declAttr)
	}
}

// stdLabel is called for "[[a]] label:".
func (l *lexer) stdLabel(h int, label *Node) {
	name := "'" + label.Name + "'"
	if label.Kind == KindCase {
		name = "a case label"
	}
	for _, a := range l.stdCopies(l.std[h].attrs) {
		switch a.kind {
		case 0:
		case attrStandard:
			// A label may be unused, and nothing else.
			if msg := standardWarning(a.declAttr, false, false, label.Name); msg != "" {
				l.warn(msg)
			} else if a.name == "deprecated" {
				l.ignored(a.declAttr)
			}
		case attrAligned:
			l.Error("alignment may not be specified for " + name)
		case attrSection:
			l.Error("section attribute not allowed for " + name)
		case attrMode:
			l.Error("mode '" + machineModes[a.num-1].name + "' applied to inappropriate type")
		case attrNoInstrument:
			l.Error(fmt.Sprintf("attribute '%s' on %s, which is not a function", a.name, name))
		default:
			l.ignored(a.declAttr)
		}
	}
}

// stdAlone is called for "[[a]];", a declaration that declares nothing. Only
// fallthrough has a meaning there, in a switch statement.
func (l *lexer) stdAlone(h int) {
	spec := l.std[h]
	for _, a := range spec.attrs {
		switch {
		case a.name != "fallthrough":
			l.ignored(a.declAttr)
		case spec.atFile:
			l.warn("'fallthrough' attribute at top level")
		case !spec.inSwitch:
			l.Error("invalid use of attribute 'fallthrough'")
		}
	}
}
