package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// GCC __attribute__((...)) handling.
//
// An attribute may stand almost anywhere in a declaration, alone or in a list,
// so the grammar does not see most of them. The lexer collects the attributes
// of the current declaration, with the declarator each belongs to, and
// applyAttrs puts them on the nodes when the parser has reduced the
// declaration. What nothing consumes by the end of the declaration is an error.
//
// The exceptions are packed and aligned next to a struct or union body. They
// belong to the type and reach the grammar as ATTR_PACKED and ATTR_ALIGNED.

type attrKind int

const (
	attrPacked attrKind = iota + 1
	attrAligned
	attrWeak
	attrAlias
	attrSection
	attrVisibility
	attrConstructor
	attrDestructor
	attrGNUInline
	attrReturnsTwice
	attrNoInstrument
	attrCleanup
	attrUsed
	attrAlwaysInline
	attrNoReturn
	attrReturns  // not one attribute but those that noreturn conflicts with: noreturn.go
	attrMode     // mode: num is the index into machineModes plus one
	attrStandard // an attribute of the standard that changes nothing: the name says which (stdattr.go)
	attrThread   // not an attribute but a storage class: __thread, _Thread_local
	attrCopy     // the attributes of another declaration: copyattr.go

	attrTransparent // of a union type: transparentunion.go
	attrTarget      // armfeature.go

	// For macOS only, and never the kind of an attribute but what it says
	// besides (declAttr.mac): where it stands it is one that changes nothing,
	// as for Linux, and so is taken without a word on a type, a member or an
	// enumerator, where the headers of macOS have it too.
	attrWeakImport  // weak_import, and availability from a later macOS than the program is for
	attrKept        // retain, and used: the linker keeps the symbol
	attrMSBitfields // ms_struct: the Microsoft layout of bit-fields
	attrOwn         // one that the target gives a meaning: ownAttr
)

// attrKinds lists the attributes gaston acts on, with "mode", which
// scanAttribute reads itself. Each is also accepted as __name__. Every other
// attribute that gcc 13 has for every target is either in unsupportedAttrs or in
// ignoredAttrs; a name in none of the three is not an attribute, and is
// reported as gcc reports it.
var attrKinds = map[string]attrKind{
	"packed":     attrPacked,
	"aligned":    attrAligned,
	"weak":       attrWeak,
	"alias":      attrAlias,
	"section":    attrSection,
	"visibility": attrVisibility,

	"constructor": attrConstructor,
	"destructor":  attrDestructor,

	"gnu_inline":    attrGNUInline,
	"returns_twice": attrReturnsTwice,

	"no_instrument_function": attrNoInstrument,
	"cleanup":                attrCleanup,
	// What these say to gaston is which functions are compiled: ondemand.go.
	"used":          attrUsed,
	"always_inline": attrAlwaysInline,

	"noreturn": attrNoReturn,
	"target":   attrTarget,

	"copy": attrCopy,

	"transparent_union": attrTransparent, // transparentunion.go
}

// unsupportedAttrs are attributes that gaston does not implement and that
// change the type, the layout or the behaviour of what they are on: a program
// compiled without them means something else, so each is an error. Those of one
// target only are in frontArch.attributes: refusedAttr has both.
var unsupportedAttrs = map[string]bool{
	"scalar_storage_order": true, // the members get another byte order

	"weakref":               true, // the static name stands for another symbol
	"ifunc":                 true, // the symbol is what a resolver returns
	"symver":                true, // the definition gets a versioned name
	"signed_bool_precision": true, // a boolean vector element of that width
	"vector_mask":           true, // the type becomes a vector mask
}

// ignoredAttrs are the attributes of gcc 13 that gaston accepts
// and does nothing with: leaving one out does not change what a program that
// gcc accepts does when gaston compiles it.
var ignoredAttrs = attrSet(
	// What they ask for or allow is an optimization, and gaston does not
	// inline, clone, reorder, vectorize or reason from types or contracts.
	"noinline", "noclone", "noipa", "no_icf", "flatten", "artificial",
	"cold", "hot", "leaf", "optimize", "no_reorder", "simd", "target_clones",
	"const", "pure", "malloc", "nothrow", "returns_nonnull", "nonnull",
	"alloc_size", "alloc_align", "assume_aligned", "assume", "may_alias", "noplt",
	"tls_model", "externally_visible",
	// Whether a symbol nothing refers to is kept: gaston keeps them all but
	// the static inline functions, which "used" is for (ondemand.go).
	"retain", "unused",
	// Diagnostics only.
	"deprecated", "unavailable", "warn_unused_result", "warn_unused", "warn_if_not_aligned",
	"format", "format_arg", "sentinel", "nonstring", "access", "fd_arg", "fd_arg_read",
	"fd_arg_write", "tainted_args", "designated_init", "strict_flex_array", "fallthrough",
	"error", "warning",
	// Instrumentation and hardening that gaston does not have.
	"no_profile_instrument_function", "no_sanitize",
	"no_sanitize_address", "no_address_safety_analysis", "no_sanitize_coverage",
	"no_sanitize_thread", "no_sanitize_undefined", "no_split_stack", "no_stack_limit",
	"no_stack_protector", "stack_protect", "nocf_check", "zero_call_used_regs",
	"patchable_function_entry", "uninitialized",
	// A tentative definition is a definition here, as with gcc's default
	// -fno-common; another file that defines the object too does not link.
	"common", "nocommon",
	// Sections that a program started by an operating system finds zeroed.
	"noinit", "persistent",
	// Other languages, and transactional memory, which needs -fgnu-tm.
	"objc_nullability", "objc_root_class", "transaction_callable", "transaction_may_cancel_outer",
	"transaction_pure", "transaction_safe", "transaction_safe_dynamic", "transaction_unsafe",
	"transaction_wrap",
)

func attrSet(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	return set
}

// attrArgs is how many arguments gcc 13 takes for an attribute of the tables
// above and for "mode": the least and the most, -1 for any number. An
// attribute that is not here takes none. attrLimits has those of the target too.
// (TestAttributeArity asks gcc.)
var attrArgs = map[string][2]int{
	"aligned": {0, 1}, "constructor": {0, 1}, "destructor": {0, 1}, "deprecated": {0, 1},
	"sentinel": {0, 1}, "simd": {0, 1}, "unavailable": {0, 1}, "warn_if_not_aligned": {0, 1},
	"weakref": {0, 1}, "malloc": {0, 2}, "nonnull": {0, -1},

	"alias": {1, 1}, "alloc_align": {1, 1}, "assume": {1, 1},
	"cleanup": {1, 1}, "copy": {1, 1}, "error": {1, 1}, "fd_arg": {1, 1}, "fd_arg_read": {1, 1},
	"fd_arg_write": {1, 1}, "format_arg": {1, 1}, "ifunc": {1, 1}, "mode": {1, 1},
	"objc_nullability": {1, 1}, "scalar_storage_order": {1, 1}, "section": {1, 1},
	"signed_bool_precision": {1, 1}, "strict_flex_array": {1, 1}, "tls_model": {1, 1},
	"transaction_wrap": {1, 1}, "vector_size": {1, 1}, "visibility": {1, 1}, "warning": {1, 1},
	"zero_call_used_regs": {1, 1},

	"alloc_size": {1, 2}, "assume_aligned": {1, 2}, "patchable_function_entry": {1, 2},
	"access": {1, 3}, "format": {3, 3},
	"no_sanitize": {1, -1}, "optimize": {1, -1}, "symver": {1, -1}, "target": {1, -1},
	"target_clones": {1, -1},
}

// ownAttr is an attribute that the target gives a meaning to
// (frontArch.attribute), with args as written. All that the front end does is to
// keep it: of a function in SymbolAttrs.Own, which holds for the name and so not
// for a pointer to the function, and of a struct or union in StructDef.Own.
type ownAttr struct{ name, args string }

// ownUse is one of a program. What nothing has kept at the end of the file is an
// error, whatever the lexer or the parser has done with it: lostAttrs.
type ownUse struct {
	ownAttr
	pos  srcPos
	on   attrSites
	kept bool
	lost bool
}

// cloneOwn gives a copied attrOwn attribute its own independent ownUse at pos.
func (l *lexer) cloneOwn(a declAttr, pos srcPos) declAttr {
	if a.kind == attrOwn && a.own != nil {
		u := &ownUse{ownAttr: a.own.ownAttr, pos: pos, on: a.own.on}
		l.ownUses = append(l.ownUses, u)
		a.own = u
	}
	return a
}

// keep adds the attribute of the target u to list, those of a place, if it has a
// meaning there.
func (u *ownUse) keep(list []ownAttr, place attrSites) []ownAttr {
	if u.on&place == 0 {
		return list
	}
	if u.kept = true; slices.Contains(list, u.ownAttr) {
		return list
	}
	return append(list[:len(list):len(list)], u.ownAttr)
}

func (l *lexer) lostAttrs() {
	for _, u := range l.ownUses {
		if !u.kept || u.lost {
			l.at(u.pos, func() {
				l.Error("attribute '" + u.name + "' is not supported here, and the program means something else without it")
			})
		}
	}
}

// attrKindOf returns what gaston does with the attribute, 0 for nothing.
func attrKindOf(name string) attrKind {
	if _, own := tgt.front.attributes()[name]; own {
		if on, _ := tgt.front.attribute(name, ""); on != 0 {
			return attrOwn
		}
	}
	return attrKinds[name]
}

// refusedAttr reports whether the attribute is one that gcc has for the target
// and gaston cannot leave out.
func refusedAttr(name string) bool {
	if _, own := tgt.front.attributes()[name]; own {
		on, _ := tgt.front.attribute(name, "")
		return on == 0 && attrKinds[name] == 0
	}
	return unsupportedAttrs[name]
}

// attrLimits returns the least and the most number of arguments of an attribute.
func attrLimits(name string) [2]int {
	if limits, own := tgt.front.attributes()[name]; own {
		return limits
	}
	return attrArgs[name]
}

// attrArgCount returns the number of arguments in arg, the text between the
// parentheses of an attribute: none for "()", as without parentheses.
func attrArgCount(arg string) int {
	if strings.TrimSpace(arg) == "" {
		return 0
	}
	n, depth := 1, 0
	for i := 0; i < len(arg); i++ {
		switch arg[i] {
		case '"', '\'':
			i = stringEnd(arg, i)
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				n++
			}
		}
	}
	return n
}

// argCount reports whether the attribute name has a number of arguments that
// gcc takes for it. If not it reports gcc's error, which comes before
// anything else about the attribute and wherever the attribute is. An
// attribute that is in no table has no known number.
func (l *lexer) argCount(name, arg string) bool {
	if name == "ms_struct" && targetSystem.msBitfields {
		if attrArgCount(arg) != 0 {
			l.Error("'ms_struct' attribute takes no arguments")
			return false
		}
		return true
	}
	if macosAttr(name) {
		return true // its arguments are clang's to read
	}
	limits, own := tgt.front.attributes()[name]
	if !own {
		if _, ok := attrKinds[name]; !ok && !unsupportedAttrs[name] && !ignoredAttrs[name] && name != "mode" && name != "vector_size" {
			return true
		}
		limits = attrArgs[name]
	}
	if targetSystem.macos && (name == "deprecated" || name == "sentinel") {
		// clang takes a second argument, which the headers of macOS give:
		// the replacement, and where the sentinel is.
		limits[1] = 2
	}
	if n := attrArgCount(arg); n < limits[0] || limits[1] >= 0 && n > limits[1] {
		l.Error("wrong number of arguments specified for '" + name + "' attribute")
		return false
	}
	return true
}

// A machineMode is an argument of the attribute "mode", which gives the
// declared type another width (see lexer.modeType).
type machineMode struct {
	name  string
	class modeClass
	size  int // of the type, for a complex type of each part
}

type modeClass int

const (
	modeInt modeClass = iota
	modeFloat
	modeComplexInt
	modeComplexFloat
	modeNoType // known to gcc, with no type on this target
	modeOther  // known to gcc, a type that gaston does not have
	modeVector // a vector, from vector_size as well: see vector.go
)

// machineModes are the modes of gcc 13 for AArch64 that C types have, and
// those that programs name without one. The value of an ATTR_MODE token is an
// index into it plus one. Each is also accepted as __name__.
var machineModes = []machineMode{
	{"QI", modeInt, 1}, {"HI", modeInt, 2}, {"SI", modeInt, 4}, {"DI", modeInt, 8}, {"TI", modeInt, 16},
	{"byte", modeInt, 1}, {"word", modeInt, 8}, {"pointer", modeInt, 8}, {"unwind_word", modeInt, 8},
	{"libgcc_cmp_return", modeInt, 4}, {"libgcc_shift_count", modeInt, 8},
	{"SF", modeFloat, 4}, {"DF", modeFloat, 8}, {"TF", modeFloat, 16},
	{"SC", modeComplexFloat, 4}, {"DC", modeComplexFloat, 8}, {"TC", modeComplexFloat, 16},
	{"CQI", modeComplexInt, 1}, {"CHI", modeComplexInt, 2}, {"CSI", modeComplexInt, 4},
	{"CDI", modeComplexInt, 8}, {"CTI", modeComplexInt, 16},
	{"BI", modeNoType, 0}, {"CC", modeNoType, 0}, {"OI", modeNoType, 0}, {"XI", modeNoType, 0},
	{"HF", modeOther, 0}, {"BF", modeOther, 0}, {"HC", modeOther, 0}, {"BC", modeOther, 0},
	{"SD", modeOther, 0}, {"DD", modeOther, 0}, {"TD", modeOther, 0},
}

// enumMode in the value of an ATTR_MODE token says that the attribute stands
// where it is that of an enumerated type: after "enum" or after the list of
// the constants. gcc gives the mode to the type itself there (enumInMode), and
// to no type if the enum is only referred to.
const enumMode = 1 << 16

// modeAttr returns the attribute of an ATTR_MODE token.
func modeAttr(val int) declAttrs {
	if val&enumMode != 0 {
		return declAttrs{enumMode: val &^ enumMode}
	}
	return declAttrs{mode: val}
}

// modeArg returns the token value for the argument of the attribute "mode",
// or 0 with the error reported.
func (l *lexer) modeArg(arg string) int {
	if arg = strings.TrimSpace(arg); arg == "" || strings.Contains(arg, ",") {
		l.Error("wrong number of arguments specified for 'mode' attribute")
		return 0
	}
	for i := 0; i < len(arg); i++ {
		if !isLetter(arg[i]) && (i == 0 || !isDigit(arg[i])) {
			l.Error("argument of attribute 'mode' is not the name of a machine mode")
			return 0
		}
	}
	if n := len(arg); n > 4 && strings.HasPrefix(arg, "__") && strings.HasSuffix(arg, "__") {
		arg = arg[2 : n-2]
	}
	for i, m := range machineModes {
		switch {
		case m.name != arg:
		case m.class == modeNoType:
			l.Error("unable to emulate '" + arg + "'")
			return 0
		case m.class == modeOther:
			l.Error("machine mode '" + arg + "' is not supported")
			return 0
		default:
			return i + 1
		}
	}
	if num, isVector := vectorMode(arg); num != 0 {
		return num
	} else if isVector {
		l.Error("unable to emulate '" + arg + "'")
		return 0
	}
	l.Error("unknown machine mode '" + arg + "'")
	return 0
}

// ELF st_other visibility values by attribute argument.
var visibilities = map[string]uint8{"default": 0, "internal": 1, "hidden": 2, "protected": 3}

// declAttr is one attribute of a declaration.
type declAttr struct {
	kind   attrKind
	name   string // the spelling without underscores
	str    string // alias, visibility; section also for constructor and destructor
	num    int    // aligned
	bad    bool   // constructor, destructor: the priority is not one, which matters on a function only; visibility: no string
	decl   int    // index of the declarator it follows, or allDeclarators
	spec   bool   // it is on a struct, union or enum specifier, not among the specifiers of the declaration
	std    bool   // written in brackets, [[gnu::name]]: stdattr.go
	mark   int    // inside parentheses or behind a "*": the last "*" or "(" before it, counted by lexer.marks (attrplace.go)
	behind bool   // in a declarator, right behind that token
	copy   bool   // it is here through a copy attribute
	own    *ownUse
	inner  bool     // it is inside the parentheses of a declarator: of a parameter, as far as macOS's own go
	mac    attrKind // what it says for macOS besides, or 0 (macosKind)
	args   string   // as written, for __builtin_has_attribute, and
	on     *Node    // the declaration it is of (hasattr.go)
}

const allDeclarators = -1

// maxAlign is the largest alignment that gcc accepts.
const maxAlign = 1 << 28

// SymbolAttrs are the attributes that belong to a symbol rather than to one
// declaration of it: a prototype's apply to the definition as well.
type SymbolAttrs struct {
	Weak       bool
	Visibility uint8  // ELF st_other
	hasVis     bool   // Visibility was given explicitly
	Section    string // custom section, "" for the default one

	// Sections for a pointer to the function, "" if it is no constructor or
	// destructor.
	InitArray, FiniArray string

	GNUInline    bool // see funcLinkage
	ReturnsTwice bool // like setjmp: see frameshare.go
	FuncAlign    int  // the aligned attribute of a function, 0 for none: funcalign.go
	Own          []ownAttr
	NoInstrument bool // no hooks of -finstrument-functions: instrument.go

	Used, AlwaysInline bool // on a function: see ondemand.go

	// What an object file of macOS says of a symbol (applyMacOS).
	WeakImport bool // a file that does not define it refers to it weakly: it may be missing where the program runs
	Kept       bool // used, retain: a linker that removes what nothing refers to leaves it

	target targetFeatures // what an attribute or a pragma said last: armfeature.go

	NoReturn bool            // a call of it does not return: noreturn.go
	held     map[string]bool // the attributes of conflictingAttrs that it has: noreturn.go
}

// declFrame is the position in the declaration being lexed. A '{' starts a new
// frame and the matching '}' returns to the enclosing one.
type declFrame struct {
	attrs      []declAttr
	commas     int      // commas so far that separate declarators
	parens     int      // open parentheses
	open       []int    // their marks: see lexer.marks
	closed     int      // the mark of the last one that was closed
	tagged     bool     // this is the body of a struct, union or enum that has a tag
	init       bool     // this is a list of initializers
	enumFirst  attrKind // packed or aligned, whichever the last enum specifier had first
	forHeader  bool     // inside the parentheses of a for statement, which are not counted
	typeof     []int    // values of parens at each open typeof
	typeofEnd  bool     // the last token closed a typeof
	structBody bool     // this is the body of a struct or union
	enumBody   bool     // this is the list of an enum
	width      bool     // in it: the width of a bit-field has begun in the current declarator
	typedefs   []string // the names this declaration defines, if it is a typedef
}

// trackDecl updates the declaration position for tok. prev2 and prev are the
// two tokens before it.
func (l *lexer) trackDecl(prev2, prev, tok int) {
	f := &l.frame
	f.typeofEnd = false
	if tok == int('*') || tok == int('(') {
		l.marks++
	}
	switch tok {
	case int('*'):
		l.afterStar = true
	case CONST: // any qualifier
	default:
		l.afterStar = false
	}
	switch tok {
	case int('['):
		l.inBrackets, l.bracketsSaid = true, false
	case CONST, STATIC:
	default:
		l.inBrackets = false
	}
	l.labelColon = tok == int(':') && prev == ID && l.labelBegins && !l.top().aggregate && len(l.scope.scopes) > 1
	switch prev { // what a statement can follow, so that a name after it can be a label
	case int(';'), int('{'), int('}'), int(':'), int(')'), ELSE, DO:
		l.labelBegins = tok == ID
	default:
		l.labelBegins = false
	}
	switch tok {
	case STRUCT, UNION, ENUM:
		l.tagKeyword = tok
		f.enumFirst = 0
	case int('{'):
		l.frames = append(l.frames, l.frame)
		// An attribute between the keyword and the tag or the brace stands
		// after "enum" as well as after "struct" and "union": the keyword says
		// which body this is.
		structBody := isStructHead(prev) || prev == ID && isStructHead(prev2)
		enumBody := prev == ENUM || prev == ID && prev2 == ENUM
		if (structBody || prev == ATTR_MODE || prev == ID && prev2 == ATTR_MODE) && l.tagKeyword == ENUM {
			structBody, enumBody = false, true
		}
		tagged := prev == ID || isAttrToken(prev) && prev2 == ID
		l.frame = declFrame{structBody: structBody, enumBody: enumBody, tagged: tagged, init: prev == int('=')}
	case int('}'):
		l.endDecl()
		l.closedStruct, l.closedEnum, l.closedTagged, l.closedInit = f.structBody, f.enumBody, f.tagged, f.init
		if n := len(l.frames); n > 0 {
			l.frame, l.frames = l.frames[n-1], l.frames[:n-1]
		}
	case TYPEOF:
		f.typeof = append(f.typeof, f.parens)
	case int('('):
		// The declaration in a for statement is one like any other.
		if prev == FOR && !f.forHeader {
			f.forHeader = true
			break
		}
		f.parens++
		f.open = append(f.open, l.marks)
	case int(')'):
		if f.parens == 0 && f.forHeader {
			f.forHeader, f.commas = false, 0 // the commas of its expressions
			break
		}
		f.parens--
		if n := len(f.open); n > 0 {
			f.open, f.closed = f.open[:n-1], f.open[n-1]
		}
		if n := len(f.typeof); n > 0 && f.typeof[n-1] == f.parens {
			f.typeof = f.typeof[:n-1]
			f.typeofEnd = true
		}
	case int(','):
		if f.parens == 0 {
			f.commas++
			f.width = false
		}
	case int(':'):
		f.width = f.width || f.structBody && f.parens == 0
	case int(';'):
		f.width = false
		// The parser still has to reduce the declaration. The declarations of
		// the parameters are part of an old-style function definition.
		l.declEnded = f.parens == 0 && l.old.cur == nil
	}
}

func isStructHead(tok int) bool {
	switch tok {
	case STRUCT, UNION, ATTR_PACKED, ATTR_ALIGNED, ATTR_TRANSPARENT, ATTR_TYPE:
		return true
	}
	return false
}

func isAttrToken(tok int) bool {
	return tok == ATTR_PACKED || tok == ATTR_ALIGNED || tok == ATTR_MODE || tok == ATTR_TRANSPARENT || tok == ATTR_TYPE || tok == ATTR_OTHER
}

// endDecl forgets the current declaration. An attribute that is still pending
// was not applied to anything.
func (l *lexer) endDecl() {
	for _, a := range l.frame.attrs {
		l.unplaced(a, false)
	}
	l.frame.attrs = nil
	l.frame.typedefs = nil
	l.frame.commas = 0
	l.declEnded = false
}

// functionOnly reports whether an attribute of the kind k says something about
// a function and nothing else. gcc ignores it on anything else, with a warning.
func functionOnly(k attrKind) bool {
	return k == attrConstructor || k == attrDestructor || k == attrGNUInline || k == attrReturnsTwice || k == attrTarget
}

// symbolOnly reports whether an attribute of the kind k says something about
// the symbol of a variable or a function. Next to the body of a struct, union
// or enum it is for the type, as in gcc, and not for what is declared with it.
func symbolOnly(k attrKind) bool {
	return k == attrSection || k == attrWeak || k == attrAlias
}

// inapplicable returns gcc's warning for the attribute a on the declaration
// n, if a says nothing about what n declares and is ignored: "" if it does.
func (l *lexer) inapplicable(n *Node, a declAttr) string {
	member := l.frame.structBody
	local := len(l.frames) > 0 && !member
	isFunc := n.Kind == KindFunDecl
	ignored := "'" + a.name + "' attribute ignored"
	switch a.kind {
	case attrAlwaysInline:
		if !isFunc {
			return ignored
		}
	case attrUsed:
		// For a function, and for an object that is defined and not automatic.
		if !isFunc && (member || local && !n.IsStatic || n.IsExtern && len(n.Children) == 0) {
			return ignored
		}
	case attrVisibility:
		// For what other files can see.
		if member || local && !n.IsExtern || n.IsStatic {
			return ignored
		}
	case attrNoReturn:
		ct := typeOf(n)
		if n.TypeofExpr != nil && (ct.Kind == TypeTypeof || ct.Kind == TypePtr) {
			of := l.typeofNow(&CType{Kind: TypeTypeof, TypeofExpr: n.TypeofExpr}, "'"+n.Name+"'")
			if of.IsFuncType {
				return "" // on the function or on the pointer to it
			}
			if ct.Kind == TypeTypeof {
				ct = of
			}
		}
		if !isFunc {
			return l.returnsWarning(ct, a)
		}
	case attrStandard:
		return standardWarning(a, isFunc, isFunc && n.Type == TypeVoid, n.Name)
	}
	return ""
}

// returnsWarning returns gcc's warning for noreturn on something of the
// type ct that is no function: the attribute of the standard is for a
// function only, gcc's also for a pointer to one.
func (l *lexer) returnsWarning(ct *CType, a declAttr) string {
	switch {
	case a.num == standardSyntax:
		return "standard '" + a.str + "' attribute can only be applied to functions"
	case ct == nil || ct.Kind != TypeFuncPtr || ct.IsFuncType:
		return "'" + a.name + "' attribute ignored"
	}
	return ""
}

// standardWarning returns gcc's warning for an attribute of the standard
// that changes nothing (attrStandard) on a declaration of the name, a function
// or not: fallthrough is for a statement, nodiscard for a function that
// returns a value.
func standardWarning(a declAttr, isFunc, voidFunc bool, name string) string {
	switch {
	case a.name == "fallthrough":
		return "'fallthrough' attribute ignored"
	case a.name == "nodiscard" && voidFunc:
		return "'nodiscard' attribute applied to '" + name + "' with void return type"
	case a.name == "nodiscard" && !isFunc:
		return "'nodiscard' attribute can only be applied to functions or to structure, union or enumeration types"
	}
	return ""
}

// ignored reports the attribute a of a function on a variable, a member, a
// parameter or a typedef name, which is declared as if a were not there.
func (l *lexer) ignored(a declAttr) {
	l.warn("'" + a.name + "' attribute ignored")
}

// notOnType reports the attribute a of a function on a type, which gcc
// ignores too.
func (l *lexer) notOnType(a declAttr) {
	l.warn("'" + a.name + "' attribute does not apply to types")
}

// visibilityOfType is what gcc says of a visibility that stands where the
// attributes of a type stand, behind a "*" or, in brackets, behind a type
// specifier, an array or a function declarator: it is the type's, and in C
// no type has a visibility. The declared name keeps the visibility it had.
const visibilityOfType = "'visibility' attribute ignored on non-class types"

// nothingDeclared is called for a declaration without a declarator. The
// attributes among its specifiers say nothing then, of an unnamed struct or
// union member either. One on a struct, union or enum specifier would say
// something about the type, and stays to be reported.
func (l *lexer) nothingDeclared() {
	kept := l.frame.attrs[:0]
	for _, a := range l.frame.attrs {
		if a.spec {
			kept = append(kept, a)
		} else {
			l.unplaced(a, true)
		}
	}
	l.frame.attrs = kept
}

// unplaced reports an attribute of a declaration that declares nothing; empty
// says that it is among the specifiers of a declaration without a declarator.
// In brackets it is "[[a]] struct s { ... };", of which gcc says that it is an
// empty declaration.
func (l *lexer) unplaced(a declAttr, empty bool) {
	switch {
	case a.std: // the declaration is empty, which is all that gcc says: emptyDecl
	case a.mark > 0:
		l.Error("syntax error: attribute '" + a.name + "' in an expression")
	case !empty && a.kind != 0:
		l.misplaced(a)
	}
}

// misplaced reports an attribute that applies to nothing.
func (l *lexer) misplaced(a declAttr) {
	if functionOnly(a.kind) { // the declaration has a type and no declarator
		l.notOnType(a)
		return
	}
	switch a.kind {
	case attrVisibility: // meaningful on types too, and harmless
	case attrNoReturn, attrReturns: // on a pointer to a function or its type: noreturn.go
	case attrCleanup:
		l.warn(cleanupIgnored)
	case attrUsed, attrAlwaysInline: // say something about a function only
	case attrThread:
		l.Error("'" + a.name + "' on something other than a variable")
	default:
		l.Error("attribute '" + a.name + "' is not supported here")
	}
}

// lexPos is a place in the source text.
type lexPos struct {
	pos int
	srcPos
	vis    int // see lexer.vis
	target targetFeatures
}

func (l *lexer) here() lexPos { return lexPos{l.pos, l.srcPos, l.vis, l.target} }

func (l *lexer) goTo(p lexPos) { l.pos, l.srcPos, l.vis, l.target = p.pos, p.srcPos, p.vis, p.target }

// attribute checks the attribute name and its argument, if it has one, and
// returns it as it is to be applied. ok is false if it says nothing or cannot
// be done, which has been reported. argPos is where arg begins in the source.
// Both ways of writing an attribute end here: __attribute__((name)), and
// [[gnu::name]] (stdattr.go).
func (l *lexer) attribute(name string, argPos lexPos, arg string, hasArg bool) (a declAttr, ok bool) {
	a = declAttr{kind: attrKindOf(name), name: name, args: arg}
	if !l.argCount(name, arg) {
		return a, false
	}
	a.mac = macosKind(name, arg)
	if name == "mode" {
		a.kind, a.num = attrMode, l.modeArg(arg)
		return a, a.num != 0 // else reported
	}
	if name == "vector_size" {
		a.kind, a.num = attrMode, l.vectorSizeArg(argPos)
		return a, a.num != 0
	}
	switch a.kind {
	case 0:
		switch {
		case refusedAttr(name):
			l.Error("attribute '" + name + "' is not supported, and the program means something else without it")
		case name == "gcc_struct" && targetSystem.msBitfields:
			l.warn("unknown attribute 'gcc_struct' ignored")
		case !ignoredAttrs[name] && !macosAttr(name):
			l.warn("'" + name + "' attribute directive ignored")
		}
		if !returnsAttrs[name] {
			return a, false
		}
		a.kind, ok = attrReturns, true
	case attrAligned:
		if a.num, ok = 16, true; arg != "" {
			a.num = l.constArg(argPos)
			ok = a.num >= 0 && a.num <= maxAlign && a.num&(a.num-1) == 0
		}
	case attrAlias, attrSection:
		a.str, _ = attrString(arg)
		a.str, _, _ = strings.Cut(a.str, "\x00")
		ok = a.str != ""
		if msg := machoRefuses(a); ok && msg != "" {
			l.Error(msg)
			return a, false
		}
	case attrTarget:
		if a.str, ok = targetArgs(arg); !ok {
			l.Error("attribute 'target' argument not a string")
			return a, false
		}
	case attrVisibility:
		// Judged where the attribute counts, as the priorities below.
		a.str, ok = attrString(arg)
		a.str, _, _ = strings.Cut(a.str, "\x00")
		a.bad, ok = !ok, true
	case attrOwn:
		on, problem := tgt.front.attribute(name, arg)
		if problem != "" {
			l.Error(problem)
			return a, false
		}
		a.own = &ownUse{ownAttr: ownAttr{name, arg}, pos: l.srcPos, on: on}
		l.ownUses, ok = append(l.ownUses, a.own), true
	case attrCleanup:
		if a.str, ok = l.cleanupArg(arg, hasArg); !ok {
			return a, false
		}
	case attrCopy:
		if a.str, a.num = l.copyArg(arg); a.num == 0 {
			return a, false
		}
		ok = true
	case attrConstructor:
		a.str, ok = l.arraySection(".init_array", arg, argPos, hasArg)
		a.bad, ok = !ok, true
	case attrDestructor:
		a.str, ok = l.arraySection(".fini_array", arg, argPos, hasArg)
		a.bad, ok = !ok, true
	default:
		ok = arg == "" // none, or "()"
	}
	if !ok && a.kind == attrAligned {
		l.Error(fmt.Sprintf("argument of attribute 'aligned' is not a power of two up to %d", maxAlign))
		return a, false
	}
	if !ok {
		l.Error("bad argument of attribute '" + name + "'")
	}
	return a, ok
}

// attrPlace is where in a declaration an attribute stands.
type attrPlace struct {
	onType, onEnum bool // next to the body of a struct or union, of an enum
	forType        bool // and nowhere else: onType is also set behind "packed" in a declarator
	tagged         bool // that struct, union or enum has a tag
	inner          bool // inside parentheses, and not next to such a body
	behind         bool // right behind the "*" or the "(" of a declarator, as far as the lexer can tell
	pointer        bool // that is a "*": it is the pointer type's
	all            bool // before the first declarator: it is for all of them
}

// place puts the attribute a where it belongs: one of a struct or union
// type, and "packed" and "mode" anywhere, is a token for the parser, which
// place returns; the others wait for the declaration they are part of.
func (l *lexer) place(a declAttr, at attrPlace) (tok, val int) {
	switch {
	case forNullStatement(a) && a.kind == 0:
		l.ignored(a)
	case a.kind == attrCopy && (at.forType || at.pointer):
		// The attributes of a function or a variable say nothing about a type.
	case a.kind == attrVisibility && at.pointer:
		l.warn(visibilityOfType)
	case at.pointer, at.inner && (at.behind || a.kind != attrMode && a.kind != attrPacked):
		a.mark, a.behind, a.inner = l.marks, at.behind, at.inner
		l.frame.attrs = append(l.frame.attrs, a)
	case a.kind == attrMode && at.onEnum:
		return ATTR_MODE, a.num | enumMode
	case a.kind == attrMode:
		return ATTR_MODE, a.num
	case a.kind == attrTransparent && at.onEnum:
		l.ignored(a)
	case a.kind == attrTransparent:
		return ATTR_TRANSPARENT, 0
	case (a.kind == attrPacked || a.kind == attrAligned) && at.onEnum:
		// gcc does nothing with an alignment here, and takes only the first of the two.
		if l.enumConflict(a.kind) {
			break
		}
		behind := l.sayEnum(a)
		if a.kind == attrPacked {
			return ATTR_PACKED, 1 // the enumerated type's: see declAttrs.ofEnum
		} else if !behind {
			return l.typeAttrToken(a)
		}
	case a.kind == attrPacked:
		return ATTR_PACKED, 0
	case a.kind == attrAligned && at.onType:
		return ATTR_ALIGNED, a.num
	case a.kind == attrVisibility && at.forType:
		if at.tagged { // C has it for no type, and gcc says so of one with a name
			l.warn(visibilityOfTag)
		}
		if !at.onEnum || !l.sayEnum(a) {
			return l.typeAttrToken(a)
		}
	case at.forType && a.kind == attrOwn && !at.onEnum:
		return l.typeAttrToken(a)
	case at.forType && a.kind != 0 && a.kind != attrReturns && a.kind != attrThread && a.kind != attrStandard,
		at.onType && functionOnly(a.kind), at.onType && a.kind == attrNoInstrument:
		l.notOnType(a)
	case a.kind == 0 && at.forType:
		if !at.onEnum || !l.sayEnum(a) {
			return l.typeAttrToken(a)
		}
	default:
		if at.all {
			a.decl = allDeclarators
		}
		l.frame.attrs = append(l.frame.attrs, a)
	}
	return 0, 0
}

// enumConflict reports whether an enum specifier has had the other of packed
// and aligned before the one of kind k, in either spelling, which gcc then
// ignores.
func (l *lexer) enumConflict(k attrKind) bool {
	first := l.frame.enumFirst
	if first == 0 || first == k {
		l.frame.enumFirst = k
		return false
	}
	names := map[attrKind]string{attrPacked: "packed", attrAligned: "aligned"}
	l.warn("ignoring attribute '" + names[k] + "' because it conflicts with attribute '" + names[first] + "'")
	return true
}

// scanAttribute consumes the ((...)) after __attribute__ and records its
// attributes. Those of a struct or union type are returned as tokens, and for
// others, unless they stand next to its body or right behind a "*" or a "(",
// ATTR_OTHER: the grammar decides whether attributes can stand there.
func (l *lexer) scanAttribute() (toks, vals []int) {
	l.skipSpace()
	start := l.here()
	body, ok := l.scanParens()
	if !ok || !strings.HasPrefix(body, "(") || !strings.HasSuffix(body, ")") {
		l.Error("malformed __attribute__")
		return nil, nil
	}
	l.attrEnd = l.pos
	end := l.here()
	defer func() { l.goTo(end) }()
	l.goTo(start)
	if !l.attrSyntax() {
		return nil, nil
	}
	if l.scope.substatement {
		tok := l.substatementAttrs()
		if end = l.here(); tok != 0 {
			return []int{tok}, []int{0}
		}
		return nil, nil
	}
	if l.attrsElsewhere() {
		return nil, nil
	}
	l.fallthroughAhead()
	if l.old.cur != nil && l.prevTok == int(';') && l.frame.parens == 0 && !l.top().aggregate {
		l.Error("syntax error before '__attribute__': no attribute begins the declaration of a parameter")
	}
	onType := isStructHead(l.prevTok) || l.prevTok == int('}') && l.closedStruct
	// gcc gives the mode of an enum definition to the enumerated type itself.
	onEnum := l.prevTok == ENUM || l.prevTok == int('}') && l.closedEnum
	if isAttrToken(l.prevTok) {
		onEnum = l.attrOnEnum // one more attribute in the same place
	} else {
		l.attrInDeclarator = l.inDeclarator()
		l.attrForType = onType || onEnum
		l.attrTagged = l.prevTok == ID || l.prevTok == int('}') && l.closedTagged
	}
	l.attrOnEnum = onEnum
	tagged := l.attrTagged
	if !tagged && l.scope.tagKeyword != 0 {
		tagged, _ = l.tagAhead()
	}
	inner := l.frame.parens > 0 && !l.attrForType
	at := attrPlace{onType: onType, onEnum: onEnum, forType: l.attrForType, tagged: tagged, inner: inner,
		behind: l.afterStar || l.prevTok == int('('), pointer: l.afterStar,
		all: l.frame.parens == 0 && l.frame.commas == 0 && !l.inDeclarator() && !l.frame.width}
	for _, a := range l.attrList() {
		a.decl, a.spec = l.frame.commas, onType || onEnum
		if tok, val := l.place(a, at); tok != 0 {
			toks, vals = append(toks, tok), append(vals, val)
			if tok == ATTR_ALIGNED {
				tok, val = l.typeAttrToken(a)
				toks, vals = append(toks, tok), append(vals, val)
			}
		}
	}
	if len(toks) == 0 && !l.attrForType && !at.behind {
		return []int{ATTR_OTHER}, []int{0}
	}
	return toks, vals
}

// attrSyntax checks the "((...))" that begins here, wherever it is and whether
// or not anything else reads it: a list of names, each with or without
// something in parentheses. What that is depends on the name.
func (l *lexer) attrSyntax() bool {
	defer l.goTo(l.here())
	accept := func(c byte) bool {
		l.skipSpace()
		if l.pos >= len(l.src) || l.src[l.pos] != c {
			return false
		}
		l.pos++
		return true
	}
	ok := accept('(') && accept('(')
	for ok && !accept(')') {
		if accept(',') {
			continue
		}
		name, _, _, _ := l.attrWords()
		l.skipSpace()
		ok = name != "" && l.pos < len(l.src) && (l.src[l.pos] == ',' || l.src[l.pos] == ')')
	}
	if ok = ok && accept(')'); !ok {
		l.Error("malformed __attribute__")
	}
	return ok
}

// misplacedAttribute reports whether no attribute can begin after the last
// token, where gcc has a syntax error ("expected ';' before '__attribute__'").
// An attribute begins a declaration or a statement or follows a specifier or
// a declarator. It does not follow a constant, a string, "++", "=" or
// "return", nor, in a statement that is no declaration, a name that is no tag.
func (l *lexer) misplacedAttribute() bool {
	top := l.top()
	if top.enum && top.parens == 0 { // right behind the name of an enumerator, and nowhere else
		return l.prevTok != ID || l.prevTok2 != int('{') && l.prevTok2 != int(',')
	}
	switch l.prevTok {
	case NUM, FNUM, IMAGNUM, CHAR_LIT:
		return !top.aggregate // there, the width of a bit-field
	case STRING_LIT, INC, DEC, RETURN, int('='):
		return true
	case ID:
		return len(l.scope.scopes) > 1 && !top.aggregate && !top.inDecl && len(l.scope.protos) == 0 &&
			l.prevTok2 != ENUM && !isStructHead(l.prevTok2)
	}
	return false
}

// attrWords reads one attribute of a list: its name, without the underscores
// around it, and its arguments, if it has some, with the place where they
// begin.
func (l *lexer) attrWords() (name string, argPos lexPos, arg string, hasArg bool) {
	nameStart := l.pos
	l.pos += identLen(l.src, l.pos)
	name = identSpelling(l.src[nameStart:l.pos])
	if n := len(name); n > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") {
		name = name[2 : n-2]
	}
	l.skipSpace()
	argPos = l.here()
	arg, hasArg = l.scanParens()
	return name, argPos, arg, hasArg
}

// inDeclarator reports whether the last token belongs to a declarator, not to
// the specifiers before the first one.
func (l *lexer) inDeclarator() bool {
	switch l.prevTok {
	case ATTR_PACKED, ATTR_ALIGNED, ATTR_MODE, ATTR_TRANSPARENT, ATTR_TYPE, ATTR_OTHER:
		return l.attrInDeclarator // what the attribute follows
	case ID:
		return l.prevTok2 != ENUM && !isStructHead(l.prevTok2)
	case int(')'):
		return !l.frame.typeofEnd
	case int(']'), int('*'):
		return true
	}
	return false
}

// structBodyFollows reports whether the next token, past any further
// attributes, opens a struct or union body.
func (l *lexer) structBodyFollows() bool {
	defer l.goTo(l.here())
	for {
		l.skipSpace()
		if !strings.HasPrefix(l.src[l.pos:], "__attribute") {
			return l.pos < len(l.src) && l.src[l.pos] == '{'
		}
		for l.pos < len(l.src) && isLetter(l.src[l.pos]) {
			l.pos++
		}
		if _, ok := l.scanParens(); !ok {
			return false
		}
	}
}

// skipSpace moves to the next token, past white space and line markers.
func (l *lexer) skipSpace() {
	for l.pos < len(l.src) {
		switch c := l.src[l.pos]; {
		case strings.IndexByte(" \t\r\n\f\v", c) >= 0:
			if c == '\n' {
				l.line++
			}
			l.pos++
		case c == '#' && l.lineMarker():
		default:
			return
		}
	}
}

// scanParens consumes a parenthesised group and returns the text inside it,
// without line markers.
func (l *lexer) scanParens() (string, bool) {
	l.skipSpace()
	start := l.pos
	depth := 0
	if start < len(l.src) && l.src[start] != '(' {
		return "", false
	}
	for ; l.pos < len(l.src); l.pos++ {
		switch l.src[l.pos] {
		case '\n':
			l.line++
			for marker := true; marker && strings.HasPrefix(l.src[l.pos+1:], "#"); l.pos-- {
				l.pos++
				marker = l.lineMarker()
			}
		case '"', '\'':
			l.pos = stringEnd(l.src, l.pos)
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			break
		}
	}
	if l.pos >= len(l.src) || l.pos == start {
		return "", false
	}
	l.pos++
	return strings.TrimSpace(withoutMarkers(l.src[start+1 : l.pos-1])), true
}

// stringEnd returns the index of the quote that closes the literal at s[i].
func stringEnd(s string, i int) int {
	quote := s[i]
	for i++; i < len(s) && s[i] != quote; i++ {
		if s[i] == '\\' {
			i++
		}
	}
	return i
}

// constArg returns the value of the parenthesised integer constant expression
// that starts at from and ends here. Like the size in a declarator it is parsed
// with the declarations so far, by a parser of its own that takes its tokens
// from the same lexer. An error in it is reported, and the value is 0.
func (l *lexer) constArg(from lexPos) int {
	block := l.top()
	outer, outerBlock := *l, *block
	l.src = l.src[:l.pos]
	l.goTo(from)
	l.pendingToks, l.pendingTokIvals = []int{CONST_ARG}, []int{0}
	l.frame, l.frames, l.declEnded = declFrame{}, nil, false
	l.scope.scopes = slices.Clone(l.scope.scopes)
	l.scope.afterType, l.scope.tagKeyword, l.scope.membersMay, l.scope.declarator = false, 0, false, false
	l.constVal, l.inConstArg = 0, true
	yyParse(l)
	inner := *l
	outerBlock.undo = block.undo
	*l, *block = outer, outerBlock
	l.errors, l.firstError = inner.errors, inner.firstError
	l.anonCount, l.sizeVars, l.scope.tagN = inner.anonCount, inner.sizeVars, inner.scope.tagN
	l.pending, l.usedFuncNames = inner.pending, inner.usedFuncNames
	return inner.constVal
}

// attrString decodes a string argument and reports whether it is one. An
// encoding prefix says nothing, as in gcc: L"hidden" is "hidden".
func attrString(arg string) (string, bool) {
	arg = stringPrefix.ReplaceAllString(arg, `"`)
	l := newLexer(arg, "")
	if arg == "" || arg[0] != '"' {
		return "", false
	}
	var v yySymType
	l.lex(&v)
	if l.skipSpace(); l.pos != len(arg) {
		return "", false
	}
	return v.sval, true
}

var stringPrefix = regexp.MustCompile(`^(u8|[uUL])"`)

// arraySection returns the section for the pointer to a constructor or
// destructor. The linker orders the sections by the priority in the name.
// It reports whether the priority is one: gcc looks at that only once the
// attribute is on a function (applyAttr), and ignores the attribute with any
// argument elsewhere.
func (l *lexer) arraySection(base, text string, arg lexPos, hasArg bool) (string, bool) {
	n := 65535 // the default
	switch {
	case !hasArg:
	case strings.HasPrefix(text, "\""):
		return base, false // a string: not evaluated, as there is nothing to say of it yet
	default:
		n = l.constArg(arg)
	}
	if n == 65535 {
		return base, true
	}
	return fmt.Sprintf("%s.%05d", base, n), n >= 0 && n < 65535
}

// applyAttrs puts the attributes of the declaration just reduced on its nodes.
func (l *lexer) applyAttrs(nodes []*Node) []*Node {
	defer l.checkAlwaysInline(nodes)
	attrs, typedefs := l.frame.attrs, l.frame.typedefs
	l.frame.attrs, l.frame.typedefs = nil, nil
	l.frame.commas = 0
	defer l.checkThread(nodes)
	if len(typedefs) > 0 {
		l.alignTypedefs(typedefs, attrs)
		return nodes
	}
	l.sayAligned(nodes)
	if len(attrs) == 0 && l.vis == noVisibility && l.visBefore == noVisibility && l.target == nil && l.targetBefore == nil {
		return nodes
	}
	var decls []*Node
	for _, n := range nodes {
		isSize := strings.HasPrefix(n.Name, sizeVarPrefix) // not a declarator of the program's
		if (n.Kind == KindVarDecl || n.Kind == KindFunDecl) && !isSize {
			decls = append(decls, n)
		}
	}
	for _, a := range returningLast(attrs) {
		targets := decls
		if a.decl != allDeclarators && a.decl < len(decls) {
			targets = decls[a.decl : a.decl+1]
		}
		if a.kind == 0 {
			for _, n := range targets {
				l.say(n, a)
				if a.mac != 0 && !a.inner { // not of a parameter
					l.applyMacOS(n, a.mac)
				}
			}
			continue
		}
		if len(targets) == 0 {
			l.unplaced(a, false)
		}
		for _, n := range targets {
			l.applyAttr(n, a)
		}
	}
	l.pragmaVisibility(decls)
	l.declaredTarget(decls, attrs)
	return nodes
}

// checkAlwaysInline gives gcc's warning for the functions that nodes define
// and a declaration says always_inline of, if none of them says inline.
func (l *lexer) checkAlwaysInline(nodes []*Node) {
	for _, n := range nodes {
		if n.Kind != KindFunDecl || n.IsExtern || len(l.frames) > 0 {
			continue
		}
		if s, k := l.symAttrs[n.Name], l.linkage[n.Name]; s != nil && s.AlwaysInline && (k == nil || !k.inline) {
			l.warn("'always_inline' function might not be inlinable")
		}
	}
}

// alignTypedefs applies the attributes of a typedef declaration that defines
// names. Only "aligned" says something about a type.
func (l *lexer) alignTypedefs(names []string, attrs []declAttr) {
	// The last alignment counts, and those of all names come after the others.
	aligns, all := make([]int, len(names)), 0
	for _, a := range l.withCopies(attrs) {
		for i, name := range names {
			if ct := l.typedefs[name]; a.decl == allDeclarators || a.decl == i {
				if with := saidOfType(ct, a); with != ct {
					l.changeTypedef(name, with)
				}
			}
		}
		if a.kind == attrUsed || a.kind == attrReturns && a.name != "warn_unused_result" {
			continue
		}
		if a.kind == attrNoReturn || a.kind == attrStandard {
			for i, name := range names {
				if a.decl != allDeclarators && a.decl != i {
					continue
				}
				msg := standardWarning(a, false, false, name)
				if a.kind == attrNoReturn {
					msg = l.returnsWarning(l.typedefs[name], a)
					if ct := typeNoReturn(l.typedefs[name]); ct != nil && msg == "" {
						l.changeTypedef(name, ct)
					}
				}
				if msg != "" {
					l.warn(msg)
				}
			}
			continue
		}
		if a.name == "warn_unused_result" {
			for i, name := range names {
				if ct := typeWarnUnused(l.typedefs[name]); ct != nil && (a.decl == allDeclarators || a.decl == i) {
					l.changeTypedef(name, ct)
				}
			}
			continue
		}
		if a.kind != attrAligned {
			l.unlinkedAttr(a, "'"+strings.Join(names, "', '")+"'")
			continue
		}
		if a.decl == allDeclarators {
			all = a.num
		} else if a.decl < len(aligns) {
			aligns[a.decl] = a.num
		}
	}
	for i, name := range names {
		if all != 0 {
			aligns[i] = all
		}
		if aligns[i] == 0 {
			continue
		}
		ct := *l.typedefs[name]
		ct.Align = aligns[i]
		l.changeTypedef(name, &ct)
	}
}

// changeTypedef gives the typedef name that was just declared another type.
func (l *lexer) changeTypedef(name string, ct *CType) {
	l.typedefs[name] = ct
	if l.atFileScope() {
		l.fileTypedefs[name] = ct
	}
}

func (l *lexer) applyAttr(n *Node, a declAttr) {
	l.say(n, a)
	if msg := l.inapplicable(n, a); msg != "" {
		l.warn(msg)
		return
	}
	l.copyable(n, a)
	switch a.kind {
	case attrStandard:
		if a.name == "nodiscard" && n.Fn != nil {
			fn := *n.Fn
			fn.Nodiscard = &a.str
			n.Fn = &fn
		}
		return
	case attrCopy:
		l.applyCopy(n, a)
		return
	case attrAligned:
		n.Align = max(n.Align, a.num)
		if l.declaresFunction(n) {
			l.alignFunc(n.Name, a.num)
		}
		return
	case attrThread:
		l.applyThread(n, a.name)
		return
	case attrCleanup:
		l.applyCleanup(n, a)
		return
	case attrUsed, attrAlwaysInline:
		if a.kind == attrUsed {
			l.applyMacOS(n, attrKept)
		}
		// On anything but a function of the file they change nothing more.
		if len(l.frames) > 0 && !l.nestedAttr(n, a) || !l.declaresFunction(n) {
			return
		}
	case attrNoReturn, attrReturns:
		if l.applyReturning(n, a) && a.name == "warn_unused_result" {
			l.warnUnused(n)
		}
		return
	}
	if functionOnly(a.kind) && !l.declaresFunction(n) {
		l.ignored(a)
		return
	}
	if a.kind == attrOwn && (!l.declaresFunction(n) || len(l.frames) > 0 && !n.IsExtern) {
		if a.own != nil {
			a.own.lost = true
		}
		return // lostAttrs reports it
	}
	// An inline function is not weak, says gcc, and nothing more of it,
	// though it be static.
	if a.kind == attrWeak && n.IsInline {
		l.warn(fmt.Sprintf("inline function '%s' declared weak", n.Name))
		return
	}
	if l.frame.structBody && (a.kind == attrWeak || a.kind == attrAlias || a.kind == attrSection) {
		l.unlinkedAttr(a, "'"+n.Name+"'")
		return
	}
	if a.kind == attrAlias && len(l.frames) > 0 && !n.IsExtern {
		if len(n.Children) > 0 {
			l.Error(fmt.Sprintf("'%s' defined both normally and as 'alias' attribute", n.Name))
		} else {
			l.ignored(a)
		}
		return
	}
	if a.kind == attrWeak && l.notPublic(n) {
		return
	}
	if a.kind == attrSection && len(l.frames) > 0 && !l.frame.structBody && n.Kind == KindVarDecl && n.IsStatic {
		// An object of its own, whatever else has its name.
		if n.SectionName != "" && n.SectionName != a.str {
			l.Error(fmt.Sprintf("section of '%s' conflicts with previous declaration", n.Name))
		}
		n.SectionName = a.str
		return
	}
	// The rest describe a symbol, which a member or an automatic variable
	// does not have. Nor has gcc a section for a name that a block declares.
	if a.kind == attrSection && len(l.frames) > 0 && !l.frame.structBody && n.IsExtern && n.Kind == KindVarDecl {
		l.Error("section attribute cannot be specified for local variables")
		return
	}
	if len(l.frames) > 0 && !n.IsExtern && !l.nestedAttr(n, a) {
		if a.kind != attrVisibility {
			l.Error(fmt.Sprintf("attribute '%s' on '%s', which is not a global symbol", a.name, n.Name))
		}
		return
	}
	if a.kind == attrVisibility && n.IsStatic {
		l.ignored(a)
		return
	}
	if a.kind == attrAlias {
		switch {
		case n.Kind == KindVarDecl && (len(n.Children) > 0 || !n.IsExtern && !n.IsStatic):
			l.Error(fmt.Sprintf("'%s' defined both normally and as 'alias' attribute", n.Name))
		case n.Kind == KindFunDecl && !n.IsExtern:
			l.warn("'alias' attribute ignored because function is defined")
		case len(l.frames) > 0:
			l.ignored(a) // declared in a block
		default:
			n.AliasTarget = a.str
		}
		return
	}
	if a.kind == attrNoInstrument && !l.declaresFunction(n) {
		// To gcc this one "applies only to functions", which is an error.
		l.Error(fmt.Sprintf("attribute '%s' on '%s', which is not a function", a.name, n.Name))
		return
	}
	s := l.symAttrs[n.Name]
	if s == nil {
		s = &SymbolAttrs{}
		l.symAttrs[n.Name] = s
	}
	switch a.kind {
	case attrOwn:
		s.Own = a.own.keep(s.Own, attrOnFunc)
	case attrWeak:
		s.Weak = true
	case attrSection:
		// Two sections in one declaration are gcc's error; one that another
		// declaration gave the symbol stays, with gcc's warning, unless the
		// new one is copied, which gcc takes without a word.
		switch written := l.sectionIn[n]; {
		case written != "" && written != a.str:
			l.Error(fmt.Sprintf("section of '%s' conflicts with previous declaration", n.Name))
		case s.Section != "" && s.Section != a.str && !a.copy:
			l.warn(fmt.Sprintf("ignoring attribute 'section (\"%s\")' because it conflicts with previous 'section (\"%s\")'", a.str, s.Section))
		default:
			s.Section = a.str
		}
		if l.sectionIn == nil {
			l.sectionIn = make(map[*Node]string)
		}
		l.sectionIn[n] = a.str
	case attrConstructor, attrDestructor:
		// gcc: "constructor priorities must be integers from 0 to 65535 inclusive"
		if a.bad {
			l.Error("bad argument of attribute '" + a.name + "'")
		} else if a.kind == attrConstructor {
			s.InitArray = a.str
		} else {
			s.FiniArray = a.str
		}
	case attrGNUInline:
		if !n.IsInline {
			l.ignored(a)
			return
		}
		s.GNUInline = true
	case attrReturnsTwice:
		if l.holds(n, s, a) {
			s.ReturnsTwice = true
		}
	case attrNoInstrument:
		s.NoInstrument = true
	case attrUsed:
		s.Used = true
	case attrAlwaysInline:
		s.AlwaysInline = true
	case attrVisibility:
		if a.str == "protected" && targetSystem.format == formatMachO {
			// clang's words. Mach-O has no symbol that other files see and
			// that the file itself is sure to get.
			l.warn("target does not support 'protected' visibility; using 'default'")
			a.str = "default"
		}
		if _, ok := visibilities[a.str]; !ok {
			msg := "attribute 'visibility' argument must be one of 'default', 'hidden', 'protected', or 'internal'"
			if a.bad {
				msg = "visibility argument not a string"
			}
			l.Error(msg)
		} else if !s.hasVis {
			s.Visibility, s.hasVis = visibilities[a.str], true
		} else if s.Visibility != visibilities[a.str] {
			l.warn("redeclaration of '" + n.Name + "' with different visibility (old visibility preserved)")
		}
	}
}

// notPublic reports whether the variable or function that n declares cannot
// be weak because its name is not one for other files, with gcc's errors: it
// is static or automatic, or was declared static before.
func (l *lexer) notPublic(n *Node) bool {
	inFunction := len(l.frames) > 0
	k, e := l.linkage[n.Name], l.sym.globals[n.Name]
	switch {
	case n.IsStatic || inFunction && !n.IsExtern:
		l.Error(fmt.Sprintf("weak declaration of '%s' must be public", n.Name))
	case !inFunction && (n.Kind == KindFunDecl && k != nil && k.internal || n.Kind == KindVarDecl && e != nil && e.isStatic):
		l.Error(fmt.Sprintf("weak declaration of '%s' being applied to a already existing, static definition", n.Name))
	default:
		return false
	}
	return true
}

// finishProgram builds the program node. Every declaration of a symbol gets the
// attributes given on any of them.
func (l *lexer) finishProgram(decls []*Node) *Node {
	for _, n := range decls {
		if s := l.symAttrs[n.Name]; s != nil && (n.Kind == KindVarDecl || n.Kind == KindFunDecl) {
			n.IsWeak = s.Weak
			if n.Target == nil {
				n.Target = s.target
			}
			n.SectionName = s.Section
		}
	}
	l.funcLinkage(decls)
	l.knownReturns(decls)
	l.lostAttrs()
	tgt.front.builtins().parsed(l)
	return &Node{Kind: KindProgram, Pos: srcPos{file: l.mainFile}, Children: decls, SymAttrs: l.symAttrs, AsmLabels: l.asmLabels, Nodiscard: l.nodiscard,
		Vectors:      l.sym.vectors,
		Debug:        &l.sourceTypes,
		ForwardEnums: l.forwardEnums, FuncEnds: l.funcEnds, FileAsm: l.fileAsms}
}

// macosAttr reports whether name is an attribute that gaston takes for macOS
// and that is none for another target: availability, which says from which
// version of a system a function is there, weak_import, and ms_struct. The
// headers of macOS ask for the first with __has_attribute, and those that do
// not get it leave macros of theirs undefined (API_DEPRECATED_END), so gaston
// says that it has them, as the GCC of a Mac does. What they change is in
// macosKind.
func macosAttr(name string) bool {
	return targetSystem.macos && (name == "availability" || name == "weak_import" || name == "ms_struct")
}

// macosKind is what an attribute says for macOS and for no other target, or
// 0. For Linux weak_import is not an attribute, and retain is one that
// changes nothing.
func macosKind(name, arg string) attrKind {
	switch {
	case !targetSystem.macos:
	case name == "weak_import", name == "availability" && introducedLater(arg):
		return attrWeakImport
	case name == "retain":
		return attrKept
	case name == "ms_struct" && targetSystem.msBitfields:
		return attrMSBitfields
	}
	return 0
}

// introducedLater reports whether the arguments of an availability attribute
// say that what it is on came with a macOS later than the one the program is
// for (macosMin). The program may then run where it is missing, and finds a
// null address there: clang refers to such a symbol weakly, and so does
// gaston. The arguments are the system and then clauses in any order:
//
//	availability(macos, introduced=10.15, deprecated=12.0, message="...")
func introducedLater(arg string) bool {
	clauses := strings.Split(arg, ",")
	if sys := strings.TrimSpace(clauses[0]); sys != "macos" && sys != "macosx" {
		return false
	}
	for _, c := range clauses[1:] {
		key, value, _ := strings.Cut(c, "=")
		if strings.TrimSpace(key) != "introduced" {
			continue
		}
		// clang takes 10_15 for 10.15.
		v, err := parseOSVersion(strings.ReplaceAll(strings.TrimSpace(value), "_", "."))
		return err == nil && v.number() > macosMin.number()
	}
	return false
}

// applyMacOS puts on the symbol that n declares what an attribute says for an
// object file of macOS. Only a function or an object of the file has such a
// symbol; on anything else the attribute says nothing.
func (l *lexer) applyMacOS(n *Node, says attrKind) {
	switch inner := len(l.frames) > 0; {
	case n.Kind != KindVarDecl && n.Kind != KindFunDecl || n.Name == "":
		return
	case inner && says == attrKept && n.Kind == KindVarDecl && n.IsStatic && !l.frame.structBody:
		// A static variable of a function: the code generator gives its
		// symbol a name, and marks it there.
		n.Kept = true
		return
	case inner && !n.IsExtern:
		return // a member, a parameter, a variable of a function
	}
	s := l.symbolAttrs(n.Name)
	if says == attrWeakImport {
		s.WeakImport = !n.IsStatic
	} else {
		s.Kept = true
	}
}

// weakRef reports whether a file that does not define the symbol refers to it
// weakly, so that its address may be null.
func (s *SymbolAttrs) weakRef() bool { return s != nil && (s.Weak || s.WeakImport) }

// machoRefuses is the error for an alias or a section attribute that an
// object file of macOS cannot have, in clang's words, and "" if there is none.
func machoRefuses(a declAttr) string {
	if targetSystem.format != formatMachO {
		return ""
	}
	if a.kind == attrAlias {
		return "aliases are not supported on darwin"
	}
	if _, err := machoSectionNamed(a.str); err != nil {
		return "argument to 'section' attribute is not valid for this target: " + err.Error()
	}
	return ""
}
