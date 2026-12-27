package main

import (
	"fmt"
	"strings"
)

// __attribute__((transparent_union)). A parameter of such a union type takes
// an argument of the type of any member, and an argument of that type travels
// as the first member would (abiArgType). In all else the type is a union as
// any other: a result, an initializer and va_arg do not know the attribute.
//
// The attribute is part of the definition of a union. On a typedef name it
// says to gcc that the type of that name, and not the union it is defined
// with, is transparent; gaston keeps the property with the union and so
// takes that form where the two are the same. In brackets behind the union it
// is the same (stdTransparent), and behind the name nothing: gcc ignores it.

// typeMode is gcc's machine mode of a type, as far as it matters here:
// whether two types have the same one.
type typeMode struct {
	class byte // 'i' an integer, 'f' a floating-point number, 'c' a complex one, 0 for BLKmode
	size  int
}

// intModeOf returns the integer mode of the given size, which gcc gives to an
// array, struct or union of that size, or BLKmode.
func intModeOf(size int) typeMode {
	switch size {
	case 1, 2, 4, 8, 16:
		return typeMode{'i', size}
	}
	return typeMode{}
}

// modeOf returns the machine mode of ct.
func modeOf(ct *CType, defs map[string]*StructDef) typeMode {
	switch ct.Kind {
	case TypeIntArray:
		elem := modeOf(ct.Pointee, defs)
		if elem == (typeMode{}) || ct.Len == 1 {
			return elem
		}
		return intModeOf(sizeofCT(ct, defs))
	case TypeStruct:
		return structMode(ct.Tag, defs)
	}
	size, _ := scalarSize(ct.Kind)
	if isFPType(ct.Kind) {
		return typeMode{'f', size}
	}
	return typeMode{'i', size}
}

// structMode is the mode of a struct or union: BLKmode if a member has that,
// the mode of the member that fills a struct, else the integer mode of its size.
func structMode(tag string, defs map[string]*StructDef) typeMode {
	sd := defs[tag]
	if sd == nil {
		return typeMode{}
	}
	if strings.HasPrefix(tag, complexTagPrefix) {
		return typeMode{'c', sd.mustSize()}
	}
	if sd.SizeVar != "" {
		return typeMode{}
	}
	mode := intModeOf(sd.mustSize())
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.IsFlexArray {
			return typeMode{}
		}
		if f.IsBitField {
			continue
		}
		ct := fieldCType(f)
		size := sizeofCT(ct, defs)
		m := modeOf(ct, defs)
		switch {
		case size == 0:
		case m == typeMode{}:
			return m
		case size == sd.mustSize() && !sd.IsUnion:
			mode = m
		}
	}
	return mode
}

// makeTransparent gives the attribute to the struct or union def, which has
// just been defined: to a union that has the machine mode of its first member.
// Others gcc leaves as they are, with a warning.
func (l *lexer) makeTransparent(def *Node) {
	if !def.IsUnion {
		l.warn("'transparent_union' attribute ignored")
		return
	}
	defs := l.sym.structDefs
	sd := defs[def.Name]
	if sd == nil {
		return // reported
	}
	if len(def.Children) == 0 || def.Children[0].BitWidth != 0 || !hasFirstMode(sd, defs) {
		l.warn("union cannot be made transparent")
		return
	}
	def.Transparent = true
	l.noteDecls([]*Node{def})
}

// hasFirstMode reports whether the union sd has the machine mode of its first
// member.
func hasFirstMode(sd *StructDef, defs map[string]*StructDef) bool {
	return len(sd.Fields) > 0 && !sd.Fields[0].IsBitField && modeOf(fieldCType(&sd.Fields[0]), defs) == structMode(sd.Name, defs)
}

// transparentName handles the attribute on the declaration of the typedef name
// d with the type ct; on says whether the declaration has it, and defs has the
// types that it has defined.
func (l *lexer) transparentName(ds *DeclSpec, d *Declarator, ct *CType, on bool, defs []*Node) {
	plain := len(d.derivs) == 0 && ct.Kind == TypeStruct
	if plain {
		ds.plainNames++
	}
	if on && !plain {
		l.warn("'transparent_union' attribute ignored")
		return
	}
	if !plain || !on && !ds.transparentName {
		return
	}
	var def *Node
	for _, n := range defs {
		if n.Kind == KindStructDef && n.Name == ct.Tag && ds.isAnon {
			def = n
		}
	}
	switch {
	case def != nil && !def.IsUnion:
		l.warn("'transparent_union' attribute ignored")
	case def == nil && l.sym.structDefs[ct.Tag] != nil && !l.sym.structDefs[ct.Tag].IsUnion:
		l.warn("'transparent_union' attribute ignored")
	case def != nil && (ds.plainNames == 1 || ds.attrs.transparent):
		ds.transparentName = true
		if !def.Transparent {
			l.makeTransparent(def)
		}
	default:
		// The union has a tag or another name, which stay as they are.
		l.Error(fmt.Sprintf("attribute 'transparent_union' on '%s', which is not the only name of the union, is not supported", d.Name))
	}
}

// stdTransparent handles "[[gnu::transparent_union]]" behind the specifiers ds.
// It makes another type of a union there, which is transparent in this
// declaration only: that is the type a typedef name gets, and nothing to see
// in what else is declared but a parameter.
func (l *lexer) stdTransparent(ds *DeclSpec, a declAttr) {
	ct := ds.BaseType
	switch {
	case ct == nil || ct.Kind != TypeStruct || l.sym.structDefs[ct.Tag] != nil && !l.sym.structDefs[ct.Tag].IsUnion:
		l.ignored(a)
	case l.sym.structDefs[ct.Tag] != nil && !hasFirstMode(l.sym.structDefs[ct.Tag], l.sym.structDefs):
		l.ignored(a) // so gcc here, and not "union cannot be made transparent"
	case ds.IsTypedef:
		ds.attrs.transparent = true
	case l.inParams():
		l.Error("attribute 'transparent_union' on the type of one parameter is not supported")
	}
}

// transparentTypeName handles the attribute in a type name of the type ct. It
// makes another, transparent type of a union there, which gaston does not have.
func (l *lexer) transparentTypeName(ct *CType, a declAttr) {
	var sd *StructDef
	if ct.Kind == TypeStruct {
		sd = l.sym.structDefs[ct.Tag]
	}
	switch {
	case sd == nil || !sd.IsUnion || !hasFirstMode(sd, l.sym.structDefs):
		l.ignored(a)
	case !sd.Transparent:
		l.Error("attribute 'transparent_union' in a type name is not supported")
	}
}

// firstMemberTag names the struct that has only the first member of the
// transparent union tag: buildStructDef defines it.
func firstMemberTag(tag string) string { return tag + " first member" }

// argTag returns the tag of the type in whose way an argument of the struct or
// union type tag is passed.
func argTag(tag string, defs map[string]*StructDef) string {
	if sd := defs[tag]; sd != nil && sd.Transparent {
		return firstMemberTag(tag)
	}
	return tag
}

// abiArgType classifies an argument or a parameter; abiTypeOf classifies all
// other values.
func abiArgType(t TypeKind, tag string, defs map[string]*StructDef) abiType {
	if t == TypeStruct {
		tag = argTag(tag, defs)
	}
	return abiTypeOf(t, tag, defs)
}

// toTransparent makes the argument *arg of a parameter of type to, if that is
// a transparent union and the argument has another type, the union whose
// member has the value. The member is the one gcc takes: the first that has
// the type of the argument or to which a pointer converts without a warning,
// else the first to which it converts with one about a qualifier.
func (st *symTable) toTransparent(arg **Node, to *CType, what string, errs *[]string) {
	if to == nil || to.Kind != TypeStruct {
		return
	}
	sd, v := st.structDefs[to.Tag], *arg
	from := unqualified(decay(typeOf(v)))
	if sd == nil || !sd.Transparent || from.Kind == TypeStruct && from.Tag == to.Tag {
		return
	}
	member := st.transparentMember(sd, v, from)
	if member == nil {
		return // checkValues reports it
	}
	st.checkConversion(fieldCType(member), v, what, errs)
	st.report(errs, ifPedantic, "ISO C prohibits argument conversion to union type")
	lit := ctNode(KindCompoundLit, unqualified(to), "")
	lit.Pos, lit.Op = v.Pos, unionCastOp
	entry := &Node{Pos: v.Pos, Kind: KindInitEntry, Op: ".", Name: member.Name, Children: []*Node{v}}
	lit.Children = []*Node{{Pos: v.Pos, Kind: KindInitList, Children: []*Node{entry}}}
	lit.Init = planInitChecked(lit, lit.Children[0], false, st, errs, v)
	*arg = lit
}

func (st *symTable) transparentMember(sd *StructDef, v *Node, from *CType) *StructField {
	isVoid := func(ct *CType) bool { return ct.Kind == TypeVoid && ct.Enum == "" }
	null := st.isNullPointerConst(v)
	var marginal *StructField
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.Name == "" || f.IsBitField {
			continue
		}
		ct := unqualified(fieldCType(f))
		if compatible(ct, from) {
			return f
		}
		if !isPtrType(ct.Kind) {
			continue
		}
		if tp, vp := pointeeOf(ct), pointeeOf(from); isPtrType(from.Kind) && tp != nil && vp != nil &&
			(isVoid(tp) || isVoid(vp) || compatible(unqualified(tp), unqualified(vp))) {
			if elemQuals(vp)&^elemQuals(tp) == 0 {
				return f
			}
			if marginal == nil {
				marginal = f
			}
		}
		if null {
			return f
		}
	}
	return marginal
}

// mergeTransparent compares the signatures of two declarations of a function,
// where a parameter of a transparent union type also agrees with one of the
// type of a member that has the size of the union. The composite type, which
// it returns, has the type of the member.
func (st *symTable) mergeTransparent(old, now *FuncType) (*FuncType, bool) {
	if compatibleFuncs(old, now) {
		return now, true
	}
	if old == nil || now == nil || old.NoProto || now.NoProto || len(old.Params) != len(now.Params) {
		return now, false
	}
	a, b := *old, *now
	a.Params, b.Params = append([]*CType(nil), old.Params...), append([]*CType(nil), now.Params...)
	for i := range a.Params {
		switch {
		case st.agreesWithMember(a.Params[i], b.Params[i]):
			a.Params[i] = b.Params[i]
		case st.agreesWithMember(b.Params[i], a.Params[i]):
			b.Params[i] = a.Params[i]
		}
	}
	return &b, compatibleFuncs(&a, &b)
}

// agree reports whether two declarations of a function agree.
func (st *symTable) agree(old, now *FuncType) bool {
	_, ok := st.mergeTransparent(old, now)
	return ok
}

func (st *symTable) agreesWithMember(union, ct *CType) bool {
	if union.Kind != TypeStruct || ct.Kind == TypeStruct && ct.Tag == union.Tag {
		return false
	}
	sd := st.structDefs[union.Tag]
	if sd == nil || !sd.Transparent || sizeofCT(ct, st.structDefs) != sd.mustSize() {
		return false
	}
	for i := range sd.Fields {
		if f := &sd.Fields[i]; !f.IsBitField && compatible(unqualified(fieldCType(f)), unqualified(ct)) {
			return true
		}
	}
	return false
}
