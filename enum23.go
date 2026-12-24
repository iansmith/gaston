package main

import "fmt"

// enum23.go: an enum with a fixed underlying type, "enum e : unsigned char
// { A, B };", of C2X. GCC 13 takes it in every mode, with a pedwarn of
// -pedantic before C2X.
//
// The enum is compatible with that type, and so are its constants, also in the
// list itself. "enum e : long;" declares the enum, which is complete with it;
// the constants may follow in another declaration with the same type.
//
// The ':' is the token ENUM_COLON where a type follows it. After "enum e" in
// other places, before the width of an unnamed bit-field or after a type in
// _Generic, comes an expression, which no type begins.

// fixedEnums is the lexer's view of these enums.
type fixedEnums struct {
	bases map[string]*CType // the name of the enum in CType.Enum → its underlying type
	open  []*CType          // of the enums whose lists are being read, the innermost last; nil: not fixed
	full  bool              // the constant before had the largest value of the type
	kind  TypeKind          // of the last integer constant expression
}

const (
	bothFixed   = "'enum' declared both with and without fixed underlying type"
	otherBase   = "'enum' underlying type incompatible with previous declaration"
	unfixedList = "'enum' declared with but defined without fixed underlying type"
	outsideBase = "enumerator value outside the range of underlying type"
	pastBase    = "overflow in enumeration values"
)

// enumColon returns the token of the ':' just read after an enum and its tag,
// if it has one.
func (l *lexer) enumColon() int {
	if !l.typeFollows() {
		return ':'
	}
	top := l.top()
	l.scope.enumBase, l.scope.baseParens = top, top.parens
	return ENUM_COLON
}

// typeFollows reports whether the next token is a type specifier or a
// qualifier that an underlying type may begin with.
func (l *lexer) typeFollows() bool {
	defer l.goTo(l.here())
	l.skipSpace()
	word := l.src[l.pos:]
	n := 0
	for n < len(word) && (isLetter(word[n]) || n > 0 && isDigit(word[n])) {
		n++
	}
	word = word[:n]
	if tok := keywords[word]; tok != 0 && cStd.reserves(word) {
		switch tok {
		case CONST, INT, VOID, CHAR, SHORT, LONG, FLOAT, DOUBLE, UNSIGNED, SIGNED, INT128, COMPLEX, BOOL, TYPEOF, STRUCT, UNION, ENUM:
			return true
		}
		return false
	}
	_, isType := l.typedefs[word]
	return isType
}

// enumBaseAhead is called after the tag of an enum. fixed: an underlying type
// follows; body: and after it the list of constants.
func (l *lexer) enumBaseAhead() (fixed, body bool) {
	defer l.goTo(l.here())
	l.skipSpace()
	if l.pos >= len(l.src) || l.src[l.pos] != ':' {
		return false, false
	}
	l.pos++
	if !l.typeFollows() {
		return false, false
	}
	for {
		l.skipSpace()
		switch c := l.src[min(l.pos, len(l.src)-1)]; {
		case c == '(':
			if _, ok := l.scanParens(); !ok {
				return true, false
			}
		case c == '[':
			for depth := 0; l.pos < len(l.src); l.pos++ {
				if l.src[l.pos] == '[' {
					depth++
				} else if l.src[l.pos] == ']' {
					if depth--; depth == 0 {
						l.pos++
						break
					}
				}
			}
		case isLetter(c) || isDigit(c):
			for l.pos < len(l.src) && (isLetter(l.src[l.pos]) || isDigit(l.src[l.pos])) {
				l.pos++
			}
		default:
			return true, c == '{'
		}
	}
}

// fixedEnum is the enum with the tag, if it has one, and the underlying type
// that ds gives.
// std are the attributes in brackets behind "enum", old those in the old spelling.
func (l *lexer) fixedEnum(pos srcPos, std int, old declAttrs, tag string, ds *DeclSpec) enumHead {
	l.gnuC(pos, fixedBase)
	n := ctNode(KindVarDecl, l.endSpecifiers(ds).BaseType, tag)
	if n.TypeofExpr != nil {
		n = n.clone()
		var errs []string
		if resolveTypeof(n, l.sym, &errs); len(errs) > 0 {
			l.Error(errs[0])
		}
	}
	base := unqualified(typeOf(n))
	if !isIntegerType(base.Kind) || base.Enum != "" {
		l.Error("invalid 'enum' underlying type")
		base = leafCType(TypeInt)
	}
	fixed := &l.fixed
	if fixed.bases == nil {
		fixed.bases = make(map[string]*CType)
	}
	ct := l.enums[tag]
	if tag == "" || ct == nil || l.freshEnum(tag) {
		ct = &CType{Kind: base.Kind, Alt: base.Alt, Enum: l.enumName(tag)}
		fixed.bases[ct.Enum] = base
		if tag != "" {
			restoreLater(l, l.enums, tag)
			l.enums[tag] = ct
			l.inner().tagKinds[tag].fresh = false
		}
	} else if known := fixed.bases[ct.Enum]; known == nil {
		l.Error(bothFixed)
	} else if !compatible(known, base) {
		l.Error(otherBase)
	}
	lost := old.packed || old.enumMode != 0 || std != noStdAttrs && len(l.std[std].attrs) > 0
	return enumHead{spec: &structSpec{typ: ct, fixed: true, isAnon: tag == ""}, lost: lost}
}

// noStdAttrs is the token value of attributes in brackets that are not there.
const noStdAttrs = -1

// fixedEnumBody is called where the constants of a fixed enum follow: the
// attributes in front of the tag come too late for gcc.
func (l *lexer) fixedEnumBody(h enumHead) enumHead {
	if h.lost {
		l.ignoredEnumAttrs()
	}
	return h
}

// stdIgnored is called for the attributes behind the underlying type.
func (l *lexer) stdIgnored(h int) {
	for _, a := range l.std[h].attrs {
		l.ignored(a.declAttr)
	}
}

// fixedEnumDecl is the declaration "enum e : int;".
func (l *lexer) fixedEnumDecl(h enumHead) {
	if h.spec.isAnon {
		l.Error("an enum without a tag needs its constants")
	}
}

func (l *lexer) ignoredEnumAttrs() {
	l.warn("type attributes ignored after type is already defined")
}

// freshEnum reports whether the definition or declaration being read is the
// first of the tag in its scope.
func (l *lexer) freshEnum(tag string) bool {
	info := l.inner().tagKinds[tag]
	return info != nil && info.fresh
}

// enumName returns the name in CType.Enum of a new enum: enums are told apart
// by it.
func (l *lexer) enumName(tag string) string {
	switch {
	case tag == "":
		return l.nextAnon()
	case l.inner() == l.scope.scopes[0]:
		return tag
	}
	l.scope.tagN++
	return fmt.Sprintf("%s.%d", tag, l.scope.tagN)
}

// openHead begins the list of constants of the enum with the head h.
func (l *lexer) openHead(h enumHead) enumHead {
	h.spec = l.openEnum(h.spec)
	return h
}

func (l *lexer) openEnum(s *structSpec) *structSpec {
	var base *CType
	if s.fixed {
		base = l.fixed.bases[s.typ.Enum]
	}
	l.fixed.open = append(l.fixed.open, base)
	l.enumNext, l.fixed.full = enumValue{}, false
	return s
}

// closeEnum ends the list and gives the constants of an enum with a fixed
// underlying type that type.
func (l *lexer) closeEnum(s *structSpec, constants []*Node) (fixed bool) {
	open := &l.fixed.open
	base := (*open)[len(*open)-1]
	*open = (*open)[:len(*open)-1]
	if base == nil {
		tag := s.typ.Enum
		if ct := l.enums[tag]; tag != "" && ct != nil && l.fixed.bases[ct.Enum] != nil && !l.freshEnum(tag) {
			l.Error(unfixedList)
		}
		return false
	}
	for _, c := range constants {
		setType(c, base)
	}
	return true
}

// constantBase returns the type that a constant of the innermost open list has
// from its declaration on, nil if that depends on the list.
func (l *lexer) constantBase() *CType {
	if open := l.fixed.open; len(open) > 0 {
		return open[len(open)-1]
	}
	return nil
}

// checkFixedValue checks the value of a constant against the underlying type.
// given: it was written, as an expression of the type l.fixed.kind.
func (l *lexer) checkFixedValue(base *CType, val int, given bool) {
	v := int64(val)
	unsigned := isUnsignedType(base.Kind)
	switch {
	case !given:
		if l.fixed.full {
			l.Error(pastBase)
		}
	case v < 0 && isUnsignedType(l.fixed.kind) != unsigned && !is128(base.Kind),
		v < 0 && unsigned && !isUnsignedType(l.fixed.kind),
		canonConst(v, base.Kind) != v && !is128(base.Kind),
		base.Kind == TypeBool && v&^1 != 0:
		l.Error(outsideBase)
	case v < 0 && isUnsignedType(l.fixed.kind) && is128(base.Kind):
		l.Error("enumerator value of 128 bits is not supported")
	}
	size, _ := scalarSize(base.Kind)
	switch {
	case base.Kind == TypeBool:
		l.fixed.full = v == 1
	case unsigned:
		l.fixed.full = canonConst(v, base.Kind) == canonConst(-1, base.Kind)
	default:
		l.fixed.full = size <= 8 && v == int64(1)<<(8*size-1)-1
	}
}
