package main

import (
	"fmt"
	"regexp"
	"strings"
)

// attrplace.go: __attribute__ in the places where it is not simply for what
// the declaration declares, or, next to its body, for a struct, union or enum.
//
// Some places the lexer knows from the tokens before the attribute, and there
// it deals with it at once (attrsElsewhere): behind a label or the name of an
// enumerator, behind struct, union or enum in front of a tag that is only
// referred to, between the brackets of an array, and where a statement or a
// declaration is nothing but attributes.
//
// Inside parentheses it does not know what it reads: "(int __attribute__((a))"
// begins a parameter list or is a type name, "(__attribute__((a))" may also
// be a declarator in parentheses. There, and behind a "*", the attribute waits
// among those of the declaration, with its place (declAttr.mark), and the
// parser takes it when it has built what it is for: the pointer (pointer), the
// parenthesised declarator (inParens), the parameter (param) or the type name
// (typeName). What nothing takes is the declaration's: in
// "void (* __attribute__((section("x"))) fp)(void);" the attribute is fp's.

// innerAttrs removes from the attributes of the declaration those that stand
// between the parentheses that the parser has just read a part of, and returns
// them. The token behind that part has been read: it is the closing
// parenthesis, or the parentheses are still open.
func (l *lexer) innerAttrs() []declAttr {
	f := &l.frame
	from := f.closed
	if l.prevTok != int(')') && l.prevTok != ALIGNAS { // which the ")" of _Alignas(...) counts as
		if len(f.open) == 0 {
			return nil
		}
		from = f.open[len(f.open)-1]
	}
	return l.takeAttrs(func(a declAttr) bool { return a.mark >= from })
}

// takeAttrs removes the attributes with a place for which which is true.
func (l *lexer) takeAttrs(which func(declAttr) bool) []declAttr {
	var out []declAttr
	kept := l.frame.attrs[:0]
	for _, a := range l.frame.attrs {
		if a.mark > 0 && which(a) {
			out = append(out, a)
		} else {
			kept = append(kept, a)
		}
	}
	l.frame.attrs = kept
	return out
}

// ofType reports whether an attribute of the kind k is for the type where
// there is one that it can be for, behind a "*" or a "(" in a declarator. gcc
// passes the others on to what is declared.
func ofType(k attrKind) bool {
	return k == attrPacked || k == attrAligned || k == attrMode || k == attrVisibility || k == attrTransparent
}

// inParens is called for "(declarator)", whose parenthesis has the number
// mark. An attribute right behind it that says something about a type is for
// the type that the declarator is applied to: "int (__attribute__((aligned(16))) x)"
// declares x with an int that is so aligned.
func (l *lexer) inParens(d *Declarator, mark int) *Declarator {
	d.grouped = true
	for _, a := range l.takeAttrs(func(a declAttr) bool { return a.behind && a.mark == mark }) {
		switch {
		case !ofType(a.kind) && len(d.derivs) == 0:
			a.behind = false // it is for the name inside, or for a "(" further in
			l.frame.attrs = append(l.frame.attrs, a)
		case a.kind == attrVisibility:
			l.warn(visibilityOfType)
		case ofType(a.kind):
			d.groups = append(d.groups, typeGroup{at: len(d.derivs), attr: a})
		case a.kind != 0 && a.kind != attrReturns && a.kind != attrCopy:
			l.notOnType(a)
		}
	}
	return d
}

// typeGroup is an attribute of a type behind a "(" of a declarator: at is the
// number of the derivations inside the parentheses.
type typeGroup struct {
	at   int
	attr declAttr
}

// groupType returns ct, the type that the derivations inside a pair of
// parentheses are applied to, with the attributes that stand behind the "(".
// at is the number of these derivations.
func (l *lexer) groupType(d *Declarator, at int, ct *CType, name string) *CType {
	for _, g := range d.groups {
		if g.at == at {
			ct = l.typeAttr(ct, g.attr, name)
		}
	}
	return ct
}

// typeAttr returns the type ct with the attribute a, packed, aligned or mode.
func (l *lexer) typeAttr(ct *CType, a declAttr, name string) *CType {
	switch {
	case a.kind == attrPacked:
		l.packedIgnored(unqualified(l.typeofNow(ct, name)))
	case a.kind == attrMode:
		return l.modeType(l.typeofNow(ct, name), attrModeOf(a.num))
	case a.kind == attrTransparent:
		l.ignored(a)
	case !ct.IsFuncType:
		return alignedType(ct, a.num)
	}
	return ct
}

// paramAttrs gives the parameter that ds and d declare the attributes that
// were read with it.
func (l *lexer) paramAttrs(ds *DeclSpec) {
	for _, a := range l.innerAttrs() {
		switch a.kind {
		case attrPacked:
			ds.attrs.packed = true
		case attrMode:
			ds.attrs.mode = addMode(ds.attrs.mode, a.num)
		default:
			ds.attrs.late = append(ds.attrs.late, a)
		}
	}
}

// oldParamAttrs gives d, a declarator among the declarations of the parameters
// of an old-style function definition, the attributes that were read with it.
// Those of the function come first in the list of the declaration, which is
// the function's: there are functionAttrs of them.
func (l *lexer) oldParamAttrs(d *Declarator) {
	f, o := &l.frame, l.old.cur
	kept := f.attrs[:o.functionAttrs]
	for _, a := range f.attrs[o.functionAttrs:] {
		switch {
		case a.decl == allDeclarators:
			kept = append(kept, a) // also for the next declarator
			fallthrough
		case a.decl == o.declarators:
			d.attrs.late = append(d.attrs.late, a)
		default:
			kept = append(kept, a)
		}
	}
	f.attrs = kept
	o.declarators++
}

// paramType returns the type ct of a parameter with its attributes late, and
// gives gcc's verdict on those that say nothing about a parameter.
func (l *lexer) paramType(ct *CType, name string, late []declAttr) *CType {
	for _, a := range l.withCopies(late) {
		ct = saidOfType(ct, a)
		msg := ""
		switch {
		case a.kind == attrStandard:
			msg = standardWarning(a, false, false, name)
		case a.kind == attrNoReturn:
			msg = l.returnsWarning(ct, a)
			if with := typeNoReturn(ct); with != nil && msg == "" {
				ct = with
			}
		case a.name == "warn_unused_result":
			if with := typeWarnUnused(ct); with != nil {
				ct = with
			}
		default:
			l.unlinkedAttr(a, "'"+name+"'")
		}
		if msg != "" {
			l.warn(msg)
		}
	}
	return ct
}

// unlinkedAttr gives gcc's verdict on the attribute a of something that is no
// object and no function, and which is called name: a parameter, a member, a
// typedef name, an enumerator or a label.
func (l *lexer) unlinkedAttr(a declAttr, name string) {
	switch a.kind {
	case 0, attrReturns:
		if forNullStatement(a) {
			l.ignored(a)
		}
	case attrAligned:
		l.Error("alignment may not be specified for " + name)
	case attrSection:
		l.Error("section attribute not allowed for " + name)
	case attrNoInstrument:
		l.Error(fmt.Sprintf("attribute '%s' on %s, which is not a function", a.name, name))
	case attrCleanup:
		l.warn(cleanupIgnored)
	case attrThread:
		l.misplaced(a)
	default:
		l.ignored(a)
	}
}

// labelAttr is unlinkedAttr for a label, which has no mode either.
func (l *lexer) labelAttr(a declAttr, name string) {
	if a.kind == attrMode {
		l.Error("mode '" + attrModeOf(a.num).name + "' applied to inappropriate type")
		return
	}
	l.unlinkedAttr(a, name)
}

// typeNameAttrs returns the type ct of a type name with the attributes that
// stand in it, which are for the whole type wherever they stand but behind a
// "*". gcc ignores there what is for a variable or a function, and all that
// changes a struct, union or enum that is defined.
func (l *lexer) typeNameAttrs(ds *DeclSpec, ct *CType, attrs []declAttr) *CType {
	if ds.attrs.packed && !ds.attrs.ofEnum {
		attrs = append(attrs, declAttr{kind: attrPacked, name: "packed"})
	}
	if len(attrs) == 0 {
		return ct
	}
	defined, isStruct := "", ct.Kind == TypeStruct
	if (isStruct || ct.Enum != "") && l.tagKnown(ct) {
		defined, _ = l.spellType(unqualified(ct), "")
	}
	said := false
	for _, a := range attrs {
		if defined != "" && !said && (a.kind == 0 || a.kind == attrAligned || a.kind == attrVisibility) {
			l.warn("ignoring attributes applied to '" + defined + "' after definition")
			said = true
		}
		switch a.kind {
		case 0, attrCopy, attrReturns:
		case attrAligned, attrMode, attrPacked:
			ct = l.typeAttr(ct, a, "type name")
		case attrTransparent:
			l.transparentTypeName(ct, a)
		case attrVisibility:
			switch {
			case defined != "" && isStruct:
				l.Error("'visibility' attribute ignored because '" + defined + "' is already defined")
			case defined != "":
				l.warn(visibilityOfTag)
			default:
				l.warn(visibilityOfType)
			}
		default:
			l.notOnType(a)
		}
	}
	return ct
}

const (
	visibilityOfTag   = "'visibility' attribute ignored on types"
	parameterBrackets = "attributes in parameter array declarator ignored"
	nullStatement     = "only attribute 'fallthrough' or 'assume' can be applied to a null statement"
	attrsOfLabel      = "GNU-style attribute between label and declaration appertains to the label"
)

// attrsElsewhere is called at the first "(" of "__attribute__((...))" and
// reports whether it stands in one of the places that the lexer knows, where it
// belongs to no declaration. It has been dealt with then and is consumed.
func (l *lexer) attrsElsewhere() bool {
	var each func(declAttr)
	name := "'" + l.lastName + "'"
	labelled := false
	switch {
	case l.scope.tagKeyword != 0:
		if tag, body := l.tagAhead(); !tag || body {
			return false
		}
		// "struct __attribute__((a)) s x;": gcc drops them without a word.
	case l.inBrackets:
		switch {
		case !l.inParams():
			l.Error("static or type qualifiers in non-parameter array declarator")
		case !l.bracketsSaid:
			l.warn(parameterBrackets)
		}
		l.bracketsSaid = true
	case l.prevTok == ID && l.top().enum && l.frame.parens == 0 && (l.prevTok2 == int('{') || l.prevTok2 == int(',')):
		each = func(a declAttr) {
			if a.kind != attrMode { // of which gcc says nothing
				l.unlinkedAttr(a, name)
			}
		}
	case l.labelColon:
		each, labelled = func(a declAttr) { l.labelAttr(a, name) }, true
	case l.nothingButAttrs():
		// attributeOnly says it.
	default:
		return false
	}
	if each == nil {
		l.scanParens()
		return true
	}
	for _, a := range l.withCopies(l.attrList()) {
		each(a)
	}
	if labelled && l.declarationAhead() {
		l.warn(attrsOfLabel)
	}
	return true
}

// nothingButAttrs reports whether the attribute begins a statement or a
// declaration that ends without anything but attributes.
func (l *lexer) nothingButAttrs() bool {
	switch l.prevTok {
	case 0, int(';'), int('{'):
	case int('}'):
		if l.closedStruct || l.closedEnum || l.closedInit {
			return false
		}
	case int(':'): // of a case
		if l.top().aggregate {
			return false
		}
	default:
		return false
	}
	defer l.goTo(l.here())
	l.scanParens()
	l.skipAttributes()
	return l.pos < len(l.src) && l.src[l.pos] == ';'
}

// substatementAttrs is called at the first "(" of an attribute that begins
// the substatement of an if, else, while, for, do or switch, and moves past
// all attributes there. To gcc they are that statement, a null statement
// without the ";" that one ends with: in "if (c) __attribute__((a)) f();" the
// call is the next statement. The token that substatementAttrs returns is the
// ";". An attribute that is one of a null statement takes the ";" behind it,
// and there is no token then.
func (l *lexer) substatementAttrs() int {
	name := l.statementAttr()
	l.scanParens()
	for l.skipSpace(); strings.HasPrefix(l.src[l.pos:], "__attribute"); l.skipSpace() {
		if l.word(); !l.attrSyntax() {
			break
		}
		l.scanParens()
	}
	switch {
	case name == "":
		l.warn(nullStatement)
	case l.pos < len(l.src) && l.src[l.pos] == ';':
		return 0
	default:
		l.warn("'" + name + "' attribute not followed by ';'")
		if name == "assume" {
			l.warn(nullStatement)
		}
	}
	return int(';')
}

// fallthroughAhead gives gcc's warnings for a fallthrough or an assume in a
// block that is no null statement: it is then an attribute of the declaration
// that gcc has there, whatever follows.
func (l *lexer) fallthroughAhead() {
	top := l.top()
	if len(l.scope.scopes) == 1 || top.aggregate || top.enum || top.inDecl || l.frame.parens > 0 {
		return
	}
	if name := l.statementAttr(); name != "" {
		l.warn("'" + name + "' attribute not followed by ';'")
	}
}

// statementAttr returns the name of an attribute of a null statement if the
// attributes that begin here have one.
func (l *lexer) statementAttr() string {
	defer l.goTo(l.here())
	start := l.pos
	l.scanParens()
	l.skipAttributes()
	return nullStatementAttr(l.src[start:l.pos])
}

var nullStatementAttrs = regexp.MustCompile(`[(,\s](?:__)?(fallthrough|assume)(?:__)?\s*[(),]`)

// forNullStatement reports whether a is an attribute of a null statement.
func forNullStatement(a declAttr) bool { return a.name == "fallthrough" || a.name == "assume" }

// nullStatementAttr returns the first attribute of a null statement in text,
// "" if it has none.
func nullStatementAttr(text string) string {
	if m := nullStatementAttrs.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

// tagAhead reports whether a tag follows the attribute, and whether the body
// of the struct, union or enum follows that.
func (l *lexer) tagAhead() (tag, body bool) {
	defer l.goTo(l.here())
	l.scanParens()
	l.skipAttributes()
	if tag = l.word() != ""; tag {
		l.skipAttributes()
		body = l.pos < len(l.src) && l.src[l.pos] == '{'
	}
	return tag, body
}

// declarationAhead reports whether the next token begins a declaration.
func (l *lexer) declarationAhead() bool {
	defer l.goTo(l.here())
	l.skipSpace()
	word := l.word()
	switch keywords[word] {
	case 0:
		return l.typedefs[word] != nil && l.peek() != ':'
	case INT, VOID, CHAR, SHORT, LONG, FLOAT, DOUBLE, SIGNED, UNSIGNED, INT128, AUTO_TYPE, TYPEOF, STRUCT, UNION, ENUM,
		TYPEDEF, STATIC, EXTERN, REGISTER, AUTO, INLINE_KW, NORETURN, CONST, ALIGNAS, STATIC_ASSERT:
		return true
	}
	return false
}

// skipAttributes moves past any __attribute__((...)) to the token after them.
func (l *lexer) skipAttributes() {
	for l.skipSpace(); strings.HasPrefix(l.src[l.pos:], "__attribute"); l.skipSpace() {
		l.word()
		if _, ok := l.scanParens(); !ok {
			return
		}
	}
}

// word reads the identifier or keyword that begins here, "" if none does.
func (l *lexer) word() string {
	start := l.pos
	if l.pos < len(l.src) && isDigit(l.src[l.pos]) {
		return ""
	}
	l.pos += identLen(l.src, l.pos)
	return l.src[start:l.pos]
}

// attrList reads the "((a, b(c)))" after __attribute__ and returns the
// attributes that gaston knows, those of kind 0 being the ones that change
// nothing for it.
func (l *lexer) attrList() []declAttr {
	start := l.here()
	if _, ok := l.scanParens(); !ok {
		l.Error("malformed __attribute__")
		return nil
	}
	defer l.goTo(l.here())
	end := l.pos
	l.goTo(start)
	for range 2 {
		l.pos++ // the parentheses, which match
		l.skipSpace()
	}
	var out []declAttr
	for ; l.pos < end && l.src[l.pos] != ')'; l.skipSpace() {
		if l.src[l.pos] == ',' {
			l.pos++
			continue
		}
		name, argPos, arg, hasArg := l.attrWords()
		if l.skipSpace(); name == "" || l.src[l.pos] != ',' && l.src[l.pos] != ')' {
			l.Error("malformed __attribute__")
			return out
		}
		if a, ok := l.attribute(name, argPos, arg, hasArg); ok || a.kind == 0 && (ignoredAttrs[name] || a.mac != 0) {
			out = append(out, a)
		}
	}
	return out
}
