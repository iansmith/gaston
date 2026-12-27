package main

import (
	"fmt"
	"strings"
)

// attrtype.go: attributes that stand where gcc takes them for a type and not
// for what is declared, in either spelling.
//
// Behind the "*" of a declarator ("int * __attribute__((aligned(16))) *pp")
// an attribute is the pointer type's. Of those that the lexer gives to the
// parser as tokens elsewhere, "packed" says nothing there (gcc's warning names
// the pointer type), "mode" must be the mode a pointer has, and "aligned"
// aligns that pointer type: pp above is a plain pointer to an aligned one.
// The lexer cannot give them to the grammar as tokens, which has no place for
// them among the qualifiers; it keeps them with the number of their "*"
// (attrplace.go), and the parser collects them when it makes the pointer. The
// other attributes behind the last "*" are the declaration's, as in gcc, but
// for a visibility (visibilityOfType).

// pointer makes the derivation of the "*" that the lexer counted as number
// star, with the qualifiers quals and the attributes that stand behind it.
// The parser has read the token after them when it calls this, so the lexer
// has seen them all. last is false for a "*" with another one behind it.
func (l *lexer) pointer(star, quals int, last bool) derivation {
	dv := derivation{kind: TypePtr, quals: qualifiers(quals)}
	for _, a := range l.takeAttrs(func(a declAttr) bool { return a.behind && a.mark == star && (!last || ofType(a.kind)) }) {
		switch {
		case ofType(a.kind):
			l.pointerAttr(&dv, a)
		case a.kind != 0 && a.kind != attrReturns:
			l.notOnType(a)
		}
	}
	return dv
}

// pointerAttr gives the pointer type that dv makes its attribute a, one of
// packed, aligned and mode.
func (l *lexer) pointerAttr(dv *derivation, a declAttr) {
	switch a.kind {
	case attrAligned:
		dv.align = a.num // the last one counts
	case attrMode:
		if m := attrModeOf(a.num); m.class == modeVector {
			dv.vector = a.num
		} else if m.class != modeInt || m.size != 8 {
			l.Error("invalid pointer mode '" + m.name + "'")
		}
	case attrPacked:
		dv.packed = true // reported when the type is known: packedIgnored
	case attrTransparent:
		l.ignored(a)
	}
}

// packedIgnored gives gcc's warning for "packed" on the pointer type ct,
// which names the type without its qualifiers.
func (l *lexer) packedIgnored(ct *CType) {
	if name := l.attrTypeName(ct); name != "" {
		l.warn("'packed' attribute ignored for type '" + name + "'")
		return
	}
	l.warn("'packed' attribute ignored")
}

// packedField gives gcc's warning for "packed" on a member that is not a
// bit-field if its type ct has the alignment 1 without it.
func (l *lexer) packedField(ct *CType) {
	elem := ct
	for elem.Kind == TypeIntArray && elem.Pointee != nil {
		elem = elem.Pointee
	}
	if l.incomplete(elem) != "" || alignofCT(ct, l.sym.structDefs) != 1 {
		return
	}
	if name := l.attrTypeName(unqualified(ct)); name != "" {
		l.warn("'packed' attribute ignored for field of type '" + name + "'")
		return
	}
	l.warn("'packed' attribute ignored")
}

// attrTypeName spells the type ct as gcc does in a warning about an attribute
// of it: "int *", "void (*)(void)", "int (*)[3]", "struct s *". It returns ""
// for a type that it has no spelling for. A type that the program names with
// a typedef is spelled as what it is: gcc has the name there, and "aka".
func (l *lexer) attrTypeName(ct *CType) string {
	name, ok := l.spellType(ct, "")
	if !ok {
		return ""
	}
	return name
}

// spellType spells a declaration of inner with the type ct, where inner is
// the part of a declarator that has been spelled from the outside in: C's
// types are written around what they are the type of.
func (l *lexer) spellType(ct *CType, inner string) (string, bool) {
	if ct == nil {
		return "", false
	}
	quals := ""
	for _, q := range []struct {
		has  bool
		word string
	}{{ct.Const, "const"}, {ct.Volatile, "volatile"}, {ct.Restrict, "restrict"}, {ct.Atomic, "_Atomic"}} {
		if q.has {
			quals += q.word + " "
		}
	}
	switch {
	case ct.IsFuncType:
		if ct.Fn == nil {
			return "", false
		}
		var params []string
		for _, p := range ct.Fn.Params {
			name, ok := l.spellType(p, "")
			if !ok {
				return "", false
			}
			params = append(params, name)
		}
		switch {
		case ct.Fn.Variadic:
			params = append(params, "...")
		case len(params) == 0 && !ct.Fn.NoProto:
			params = append(params, "void")
		}
		list := ""
		for i, p := range params {
			if i > 0 {
				list += ", "
				if !strings.HasSuffix(params[i-1], "*") {
					list += " " // gcc's printer
				}
			}
			list += p
		}
		ret := ct.Fn.Ret
		if ret == nil {
			ret = leafCType(TypeVoid)
		}
		return l.spellType(ret, inner+"("+list+")")
	case ct.Kind == TypeIntArray:
		if ct.Pointee == nil || ct.SizeVar != "" {
			return "", false
		}
		size := ""
		if ct.Len >= 0 {
			size = fmt.Sprint(ct.Len)
		}
		return l.spellType(ct.Pointee, inner+"["+size+"]")
	case isPtrType(ct.Kind):
		to := pointeeOf(ct)
		if to == nil {
			return "", false
		}
		star := "*"
		if quals != "" {
			star = "* " + strings.TrimSuffix(quals, " ")
		}
		if strings.HasPrefix(inner, "(") {
			star += " "
		}
		if inner = star + inner; to.IsFuncType || to.Kind == TypeIntArray {
			inner = "(" + inner + ")"
		}
		return l.spellType(to, inner)
	}
	name := ""
	switch {
	case isComplexCT(ct) || vectorCT(ct) != nil || ct.Kind == TypeStruct && ct.Tag == vaListTag:
		plain := *ct
		plain.Const = false
		name = gccTypeName(&plain)
	case ct.Kind == TypeStruct:
		name = "struct " + writtenTag(ct.Tag)
		if sd := l.sym.structDefs[ct.Tag]; sd != nil && sd.IsUnion {
			name = "union " + writtenTag(ct.Tag)
		}
	case ct.Enum != "":
		name = "enum " + writtenTag(ct.Enum)
	case ct.Alt && ct.Kind == TypeLong:
		name = "long long int"
	case ct.Alt && ct.Kind == TypeUnsignedLong:
		name = "long long unsigned int"
	case ct.Kind == TypeLongDouble || ct.Kind == TypeQuad || ct.Alt && ct.Kind == TypeDouble:
		name = "long double"
	default:
		name = map[TypeKind]string{
			TypeVoid: "void", TypeBool: "_Bool", TypeChar: "char", TypeSignedChar: "signed char", TypeUnsignedChar: "unsigned char",
			TypeShort: "short int", TypeUnsignedShort: "short unsigned int", TypeInt: "int", TypeUnsignedInt: "unsigned int",
			TypeLong: "long int", TypeUnsignedLong: "long unsigned int", TypeInt128: "__int128", TypeUint128: "__int128 unsigned",
			TypeFloat: "float", TypeDouble: "double", TypeFP16: "__fp16", TypeFloat16: "_Float16", TypeBF16: "__bf16",
		}[ct.Kind]
	}
	if name == "" {
		return "", false
	}
	if name = quals + name; strings.HasPrefix(inner, "*") || strings.HasPrefix(inner, "(*") {
		name += " "
	}
	return name + inner, true
}
