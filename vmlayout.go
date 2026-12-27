package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// vmlayout.go: structures and unions whose size only the running program
// knows, "VM structures" below. GNU C lets a member of one that is defined in
// a function be a variable length array.
//
// StructDef, found by the tag, is the only place that says so. A constant size
// or offset is asked for with constSize and constOffset, which may fail, or
// where the checks have refused such a structure before with mustSize and the
// like, which panic. Only layout.go and this file read the fields themselves.

// runTimeLayout is what the constant fields of a layout hold where the value
// is not constant: a number that does not pass for a size, as 0 would.
const runTimeLayout = -1 << 40

// runTimeError is the error for a constant size or offset that there is none of.
type runTimeError struct{ what string }

func (e runTimeError) Error() string {
	return e.what + " is known only at run time, which is not supported here"
}

// isRunTime reports whether err says that a size is known only at run time.
func isRunTime(err error) bool {
	var e runTimeError
	return errors.As(err, &e)
}

// title names the structure in messages.
func (sd *StructDef) title() string {
	keyword := "struct"
	if sd.IsUnion {
		keyword = "union"
	}
	return fmt.Sprintf("'%s %s'", keyword, writtenTag(sd.Name))
}

// constSize returns the size in bytes, tail padding included.
func (sd *StructDef) constSize() (int, error) {
	if sd.SizeVar != "" {
		return 0, runTimeError{"the size of " + sd.title()}
	}
	return sd.fixedSize, nil
}

// constOffset returns the offset of the member, or of the storage of a
// bit-field, in bytes.
func (f *StructField) constOffset() (int, error) {
	if len(f.OffsetVars) > 0 {
		return 0, runTimeError{fmt.Sprintf("the offset of member '%s'", f.Name)}
	}
	return f.fixedOffset, nil
}

// must is for what the checks have made sure of.
func must(n int, err error) int {
	if err != nil {
		panic(layoutError{err: err})
	}
	return n
}

func (sd *StructDef) mustSize() int    { return must(sd.constSize()) }
func (f *StructField) mustOffset() int { return must(f.constOffset()) }

// mustBytes returns the size of the member, 0 for bit-fields and flexible
// arrays.
func (f *StructField) mustBytes() int {
	if f.fixedBytes == runTimeLayout {
		return must(0, runTimeError{fmt.Sprintf("the size of member '%s'", f.Name)})
	}
	return f.fixedBytes
}

// copyCount returns the number of bytes that the IRStructCopy q copies. A back
// end that took a variable for a constant would copy nothing.
func (q Quad) copyCount() int {
	if q.Src2.Kind != AddrConst {
		return must(0, runTimeError{"the number of bytes to copy"})
	}
	return q.Src2.IVal
}

// FindFieldDeep searches for a field by name, looking inside anonymous
// (nameless) embedded struct/union members.  Returns the field with its
// offset within the outer struct (anonymous base offset + inner field
// offset), or nil if not found.
func (sd *StructDef) FindFieldDeep(name string, structDefs map[string]*StructDef) *StructField {
	for i := range sd.Fields {
		f := &sd.Fields[i]
		if f.Name == name {
			return f
		}
		// Anonymous member: recurse into it.
		if f.Name == "" && f.Type == TypeStruct && f.StructTag != "" && structDefs != nil {
			if anon, ok := structDefs[f.StructTag]; ok {
				if inner := anon.FindFieldDeep(name, structDefs); inner != nil {
					// Return a copy with the absolute offset.
					copy := *inner
					copy.fixedOffset += f.fixedOffset
					copy.OffsetVars = slices.Concat(f.OffsetVars, inner.OffsetVars)
					return &copy
				}
			}
		}
	}
	return nil
}

// sizeVarOf returns the name of the local variable that holds the size of ct,
// or "" if that is a constant: the type is neither a variable length array nor
// a VM structure.
func sizeVarOf(ct *CType, defs map[string]*StructDef) string {
	if ct == nil {
		return ""
	}
	if ct.Kind == TypeStruct {
		if sd := defs[ct.Tag]; sd != nil {
			return sd.SizeVar
		}
		return ""
	}
	return ct.SizeVar
}

// vmLayout places the members of a VM structure from the first one on whose
// size is known only at run time, and of a VM union just those. It decides the
// layout and writes the expressions that compute it in one walk.
//
// The end of the members so far is the value of the variable base, "" for 0,
// a multiple of align, plus off bytes and bit bits. The rules are those of a
// fixed structure, but that a bit-field may lie across a boundary of its type:
// as in gcc it begins at the next free bit, and it is accessed by bytes.
type vmLayout struct {
	sd    *StructDef
	n     *Node
	begun bool

	base     string
	align    int
	off, bit int
	members  []string // of a union: the variables with the sizes of such members
}

// begin starts at the end at of the members in front of child, and returns the
// constant offset of child.
func (v *vmLayout) begin(at int, child *Node, defs map[string]*StructDef) (int, error) {
	align, err := v.alignOf(child, defs)
	v.begun, v.off, v.align = true, at, 1<<62
	return alignUp(at, align), err
}

// alignOf returns the alignment that the member child, no bit-field, gets.
func (v *vmLayout) alignOf(child *Node, defs map[string]*StructDef) (int, error) {
	_, align, err := layoutOf(typeOf(child), defs)
	if isRunTime(err) || child.Type == TypeIntArray && child.Val == -1 && err != nil && align > 0 { // a flexible array
		err = nil
	}
	if v.sd.IsPacked || child.IsPacked {
		align = 1
	}
	return limitAlign(max(align, child.Align), v.n.Pack), err
}

// define declares a variable with the value e and returns its name. The three
// passes that build the structure find the same names.
func (v *vmLayout) define(e *Node) string {
	name := fmt.Sprintf("%s%s.%d", sizeVarPrefix, v.sd.Name, len(v.sd.sizes))
	v.sd.sizes = append(v.sd.sizes, &Node{Kind: KindVarDecl, Type: TypeUnsignedLong, Name: name, Children: []*Node{e}, Pos: v.n.Pos})
	return name
}

func (v *vmLayout) num(n int) *Node {
	return &Node{Kind: KindNum, Type: TypeUnsignedLong, Val: n, Pos: v.n.Pos}
}

func (v *vmLayout) use(name string) *Node { return &Node{Kind: KindVar, Name: name, Pos: v.n.Pos} }

// plus returns the variable name, "" for 0, plus n.
func (v *vmLayout) plus(name string, n int) *Node {
	switch {
	case name == "":
		return v.num(n)
	case n == 0:
		return v.use(name)
	}
	return binNode(v.n.Pos, "+", v.use(name), v.num(n))
}

// alignTo moves the end up to a multiple of align.
func (v *vmLayout) alignTo(align int) {
	v.off, v.bit = v.off+(v.bit+7)/8, 0
	if align <= v.align {
		v.off = alignUp(v.off, align)
		return
	}
	up := binNode(v.n.Pos, "&", v.plus(v.base, v.off+align-1), v.num(-align))
	v.base, v.align, v.off = v.define(up), align, 0
}

func (v *vmLayout) vars() []string {
	if v.base == "" {
		return nil
	}
	return []string{v.base}
}

// place adds the member child.
func (v *vmLayout) place(child *Node, defs map[string]*StructDef) error {
	if child.BitWidth != 0 && !v.sd.IsUnion {
		return v.placeBits(child, defs)
	}
	f := memberField(child)
	f.IsPacked = v.sd.IsPacked || child.IsPacked
	align, err := v.alignOf(child, defs)
	if err != nil {
		return err
	}
	v.sd.Align = max(v.sd.Align, align)
	sizeVar := sizeVarOf(f.CT, defs)
	if v.sd.IsUnion {
		f.fixedBytes = runTimeLayout
		v.sd.Fields = append(v.sd.Fields, f)
		v.members = append(v.members, sizeVar)
		return nil
	}
	v.alignTo(align)
	f.fixedOffset, f.OffsetVars = v.off, v.vars()
	if sizeVar != "" {
		f.fixedBytes = runTimeLayout
		end := binNode(v.n.Pos, "+", v.plus(v.base, v.off), v.use(sizeVar))
		v.base, v.align, v.off = v.define(end), 1, 0
	} else {
		if !f.IsFlexArray {
			f.fixedBytes, _, err = layoutOf(f.CT, defs)
		} else if _, _, err = layoutOf(f.CT.Pointee, defs); isRunTime(err) {
			err = nil
		}
		if err == nil && f.fixedBytes > math.MaxInt64/4-v.off {
			err = errTooLarge
		}
		if err != nil {
			return err
		}
		v.off += f.fixedBytes
	}
	v.sd.Fields = append(v.sd.Fields, f)
	return nil
}

// placeBits adds the bit-field child of a structure.
func (v *vmLayout) placeBits(child *Node, defs map[string]*StructDef) error {
	size, ok := scalarSize(child.Type)
	if !ok || size > 8 {
		return errors.New("bit-field has a non-integer type")
	}
	if child.BitWidth > size*8 {
		return errors.New("bit-field is wider than its type")
	}
	align := alignofCT(typeOf(child), defs)
	if child.BitWidth < 0 { // ":0"
		align = max(align, child.Align)
		v.alignTo(align)
		v.sd.Align = max(v.sd.Align, align)
		return nil
	}
	if child.Align > 0 {
		own := limitAlign(child.Align, v.n.Pack)
		v.alignTo(own)
		v.sd.Align = max(v.sd.Align, own)
	}
	switch {
	case v.n.Pack > 0:
		v.sd.Align = max(v.sd.Align, limitAlign(align, v.n.Pack))
	case !v.sd.IsPacked && !child.IsPacked:
		v.sd.Align = max(v.sd.Align, align)
	}
	if child.Name != "" {
		v.sd.Fields = append(v.sd.Fields, StructField{Name: child.Name, Type: child.Type, CT: typeOf(child),
			IsBitField: true, IsPackedBits: true, BitWidth: child.BitWidth,
			fixedOffset: v.off, OffsetVars: v.vars(), BitOffset: v.bit})
	}
	v.bit += child.BitWidth
	v.off, v.bit = v.off+v.bit/8, v.bit%8
	return nil
}

// finish gives the structure its size. end is that of the other members of a
// union.
func (v *vmLayout) finish(end int) {
	v.sd.fixedSize = runTimeLayout
	if v.sd.IsUnion {
		largest := v.define(v.num(end))
		for _, m := range v.members {
			larger := binNode(v.n.Pos, ">", v.use(m), v.use(largest))
			largest = v.define(&Node{Kind: KindTernary, Pos: v.n.Pos, Children: []*Node{larger, v.use(m), v.use(largest)}})
		}
		v.base, v.align, v.off, v.bit = largest, 1, 0, 0
	}
	v.alignTo(v.sd.Align)
	v.sd.SizeVar = v.base
	if v.off > 0 {
		v.sd.SizeVar = v.define(v.plus(v.base, v.off))
	}
}
