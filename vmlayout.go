package main

import (
	"errors"
	"fmt"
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
