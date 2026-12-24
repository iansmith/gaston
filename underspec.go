package main

import "fmt"

// underspec.go: "auto x = 1;" of C2X, a declaration without a type, whose type
// is that of the initializer. It is __auto_type (decl.go) with any storage
// class and with some more constraints, after GCC 13: the name is not declared
// in its scope before and not used in its own initializer, which declares no
// struct, union or enum. (Such a declaration is called underspecified.)
//
// "auto" stays a storage class where the declaration has a type, and in the
// older modes, where "auto x = 1.5;" makes an int.
//
// The type of a bit-field is its declared type. GCC 13 gives the variable the
// width of the bit-field.

// nameUse is the last use of a name in an expression.
type nameUse struct {
	seq int
	as  *symEntry // what the name was declared as
}

// underspecified tells what an initializer refers to. seq counts the uses of
// names and the declarations of tags; a Declarator has its value from before
// the initializer.
type underspecified struct {
	seq    int
	uses   map[string]nameUse
	tag    string // the last tag declared, with how
	tagSeq int
}

// usesName notes the use of a name.
func (l *lexer) usesName(name string) {
	u := &l.under
	if u.uses == nil {
		u.uses = make(map[string]nameUse)
	}
	u.seq++
	u.uses[name] = nameUse{u.seq, l.sym.globals[name]}
}

// usesTag notes that a tag, "" if there is none, is declared or defined.
func (l *lexer) usesTag(keyword int, name, how string) {
	if name == "" {
		name = "<anonymous>"
	}
	l.under.seq++
	l.under.tag, l.under.tagSeq = fmt.Sprintf("'%s %s' %s", tagWords[keyword], name, how), l.under.seq
}

// declarator returns the declarator of the plain name.
func (l *lexer) declarator(pos srcPos, name string) *Declarator {
	return &Declarator{pos: pos, Name: name, seq: l.under.seq, as: l.sym.globals[name]}
}

// inferType turns the storage class auto of a declaration without a type into
// a request for the type of the initializer. It reports whether it did.
func (ds *DeclSpec) inferType() bool {
	if cStd.version < c2x || ds.autos != 1 || ds.IsTypedef {
		return false
	}
	ds.nStorage--
	if ds.automatic == "auto" {
		ds.automatic = ""
	}
	ds.named, ds.isAuto, ds.autoWord = leafCType(TypeInt), true, "auto"
	return true
}

// checkUnderspecified checks the declaration of d without a type.
func (l *lexer) checkUnderspecified(ds *DeclSpec, d *Declarator) {
	if ds.autoWord != "auto" && ds.constexprs == 0 {
		return
	}
	if l.inner().names[d.Name] != 0 {
		l.Error(fmt.Sprintf("underspecified declaration of '%s', which is already declared in this scope", d.Name))
	}
	if use := l.under.uses[d.Name]; use.seq > d.seq && use.as == d.as {
		l.Error(fmt.Sprintf("underspecified '%s' referenced in its initializer", d.Name))
	}
	if l.under.tagSeq > d.seq {
		l.Error(l.under.tag + " in underspecified object initializer")
	}
}
