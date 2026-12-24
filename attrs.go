package main

import (
	"fmt"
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
)

// attrKinds lists the attributes gaston acts on, with "mode", which
// scanAttribute reads itself. Each is also accepted as __name__. Every other
// attribute that gcc 13 has for AArch64 is either in unsupportedAttrs or in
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
}

// unsupportedAttrs are attributes that gaston does not implement and that
// change the type, the layout or the behaviour of what they are on: a program
// compiled without them means something else, so each is an error.
var unsupportedAttrs = map[string]bool{
	"vector_size":          true, // the type becomes a vector
	"scalar_storage_order": true, // the members get another byte order
	"transparent_union":    true, // another way of passing the argument

	"weakref":               true, // the static name stands for another symbol
	"ifunc":                 true, // the symbol is what a resolver returns
	"symver":                true, // the definition gets a versioned name
	"copy":                  true, // takes the attributes of another declaration
	"aarch64_vector_pcs":    true, // the callee preserves other registers
	"arm_sve_vector_bits":   true, // the type gets a fixed vector length
	"signed_bool_precision": true, // a boolean vector element of that width
	"vector_mask":           true, // the type becomes a vector mask
}

// ignoredAttrs are the attributes of gcc 13 for AArch64 that gaston accepts
// and does nothing with: leaving one out does not change what a program that
// gcc accepts does when gaston compiles it.
var ignoredAttrs = attrSet(
	// What they ask for or allow is an optimization, and gaston does not
	// inline, clone, reorder, vectorize or reason from types or contracts.
	"noinline", "noclone", "noipa", "no_icf", "flatten", "artificial",
	"cold", "hot", "leaf", "optimize", "no_reorder", "simd", "target", "target_clones",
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
	// The vector modes: V4SI, VNx16QI and so on.
	if n := strings.TrimPrefix(strings.TrimPrefix(arg, "V"), "Nx"); n != arg && n != "" && isDigit(n[0]) {
		l.Error("machine mode '" + arg + "' is not supported: gaston has no vector types")
		return 0
	}
	l.Error("unknown machine mode '" + arg + "'")
	return 0
}

// ELF st_other visibility values by attribute argument.
var visibilities = map[string]uint8{"default": 0, "internal": 1, "hidden": 2, "protected": 3}

// declAttr is one attribute of a declaration.
type declAttr struct {
	kind attrKind
	name string // the spelling without underscores
	str  string // alias, visibility; section also for constructor and destructor
	num  int    // aligned
	bad  bool   // constructor, destructor: the priority is not one, which matters on a function only
	decl int    // index of the declarator it follows, or allDeclarators
	std  bool   // written in brackets, [[gnu::name]]: stdattr.go
	star int    // packed, aligned, mode: the "*" it stands behind, as the lexer counts them (attrtype.go)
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
	NoInstrument bool // no hooks of -finstrument-functions: instrument.go

	Used, AlwaysInline bool // on a function: see ondemand.go

	NoReturn bool   // a call of it does not return: noreturn.go
	returns  string // the attribute that says it returns, "" for none: noreturn.go
}

// declFrame is the position in the declaration being lexed. A '{' starts a new
// frame and the matching '}' returns to the enclosing one.
type declFrame struct {
	attrs      []declAttr
	commas     int      // commas so far that separate declarators
	parens     int      // open parentheses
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
	switch tok {
	case int('*'):
		l.afterStar = true
	case CONST: // any qualifier
	default:
		l.afterStar = false
	}
	switch tok {
	case STRUCT, UNION, ENUM:
		l.tagKeyword = tok
	case int('{'):
		l.frames = append(l.frames, l.frame)
		// An attribute between the keyword and the tag or the brace stands
		// after "enum" as well as after "struct" and "union": the keyword says
		// which body this is.
		structBody := isStructHead(prev) || prev == ID && isStructHead(prev2)
		enumBody := prev == ENUM || prev == ID && prev2 == ENUM
		if structBody && l.tagKeyword == ENUM {
			structBody, enumBody = false, true
		}
		l.frame = declFrame{structBody: structBody, enumBody: enumBody}
	case int('}'):
		l.endDecl()
		l.closedStruct, l.closedEnum = f.structBody, f.enumBody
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
	case int(')'):
		if f.parens == 0 && f.forHeader {
			f.forHeader, f.commas = false, 0 // the commas of its expressions
			break
		}
		f.parens--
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
	case STRUCT, UNION, ATTR_PACKED, ATTR_ALIGNED:
		return true
	}
	return false
}

func isAttrToken(tok int) bool { return tok == ATTR_PACKED || tok == ATTR_ALIGNED || tok == ATTR_MODE }

// endDecl forgets the current declaration. An attribute that is still pending
// was not applied to anything.
func (l *lexer) endDecl() {
	for _, a := range l.frame.attrs {
		l.unplaced(a)
	}
	l.frame.attrs = nil
	l.frame.typedefs = nil
	l.frame.commas = 0
	l.declEnded = false
}

// functionOnly reports whether an attribute of the kind k says something about
// a function and nothing else. gcc ignores it on anything else, with a warning.
func functionOnly(k attrKind) bool {
	return k == attrConstructor || k == attrDestructor || k == attrGNUInline || k == attrReturnsTwice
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
		if !isFunc && n.TypeofExpr == nil {
			return l.returnsWarning(typeOf(n), a)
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

// unplaced reports an attribute of a declaration that declares nothing. In
// brackets it is "[[a]] struct s { ... };", of which gcc says that it is an
// empty declaration.
func (l *lexer) unplaced(a declAttr) {
	if !a.std { // else the declaration is empty, which is all that gcc says: emptyDecl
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
	vis int // see lexer.vis
}

func (l *lexer) here() lexPos { return lexPos{l.pos, l.srcPos, l.vis} }

func (l *lexer) goTo(p lexPos) { l.pos, l.srcPos, l.vis = p.pos, p.srcPos, p.vis }

// attribute checks the attribute name and its argument, if it has one, and
// returns it as it is to be applied. ok is false if it says nothing or cannot
// be done, which has been reported. argPos is where arg begins in the source.
// Both ways of writing an attribute end here: __attribute__((name)), and
// [[gnu::name]] (stdattr.go).
func (l *lexer) attribute(name string, argPos lexPos, arg string, hasArg bool) (a declAttr, ok bool) {
	a = declAttr{kind: attrKinds[name], name: name}
	if name == "mode" {
		a.kind, a.num = attrMode, l.modeArg(arg)
		return a, a.num != 0 // else reported
	}
	switch a.kind {
	case 0:
		switch {
		case unsupportedAttrs[name]:
			l.Error("attribute '" + name + "' is not supported, and the program means something else without it")
		case !ignoredAttrs[name]:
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
		a.str = attrString(arg)
		ok = a.str != ""
	case attrVisibility:
		a.str = attrString(arg)
		_, ok = visibilities[a.str]
	case attrCleanup:
		if a.str, ok = l.cleanupArg(arg, hasArg); !ok {
			return a, false
		}
	case attrConstructor:
		a.str, ok = l.arraySection(".init_array", arg, argPos, hasArg)
		a.bad, ok = !ok, true
	case attrDestructor:
		a.str, ok = l.arraySection(".fini_array", arg, argPos, hasArg)
		a.bad, ok = !ok, true
	default:
		ok = !hasArg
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
	param          bool // in a parameter list
	pointer        bool // behind the "*" of a declarator: it is the pointer type's
	all            bool // before the first declarator: it is for all of them
}

// place puts the attribute a where it belongs: one of a struct or union
// type, and "packed" and "mode" anywhere, is a token for the parser, which
// place returns; the others wait for the declaration they are part of.
func (l *lexer) place(a declAttr, at attrPlace) (tok, val int) {
	switch {
	case at.pointer && (a.kind == attrMode || a.kind == attrPacked || a.kind == attrAligned):
		a.star = l.stars // the pointer type's, which the parser makes: pointer
		l.starAttrs = append(l.starAttrs, a)
	case a.kind == attrMode && at.onEnum:
		l.Error("attribute 'mode' on the definition of an enumerated type is not supported")
	case a.kind == attrMode:
		return ATTR_MODE, a.num
	case a.kind == attrPacked:
		if at.onEnum {
			return ATTR_PACKED, 1 // the enumerated type's: see declAttrs.ofEnum
		}
		return ATTR_PACKED, 0
	case a.kind == attrAligned && at.onType:
		return ATTR_ALIGNED, a.num
	case a.kind == attrVisibility && at.pointer:
		l.warn(visibilityOfType)
	case at.param && a.kind == attrCleanup:
		l.warn(cleanupIgnored) // a parameter
	case (functionOnly(a.kind) || a.kind == attrNoInstrument) && (at.onType || at.onEnum):
		l.notOnType(a)
	case (symbolOnly(a.kind) || a.kind == attrAlwaysInline || a.kind == attrUsed || a.kind == attrNoReturn) && at.forType:
		l.notOnType(a)
	case a.kind == attrVisibility && at.forType:
		// The visibility of a type, which says nothing in C.
	case at.param:
		switch {
		case functionOnly(a.kind):
			l.ignored(a)
		case a.kind == attrNoReturn || a.kind == attrReturns: // noreturn.go
		case a.kind != attrVisibility && a.kind != attrUsed && a.kind != attrAlwaysInline:
			l.Error("attribute '" + a.name + "' is not supported here")
		}
	default:
		if at.all {
			a.decl = allDeclarators
		}
		l.frame.attrs = append(l.frame.attrs, a)
	}
	return 0, 0
}

// scanAttribute consumes the ((...)) after __attribute__ and records its
// attributes. Those of a struct or union type are returned as tokens.
func (l *lexer) scanAttribute() (toks, vals []int) {
	l.skipSpace()
	start := l.here()
	body, ok := l.scanParens()
	if !ok || !strings.HasPrefix(body, "(") || !strings.HasSuffix(body, ")") {
		l.Error("malformed __attribute__")
		return nil, nil
	}
	l.attrEnd = l.pos
	onType := isStructHead(l.prevTok) || l.prevTok == int('}') && l.closedStruct ||
		l.prevTok == ID && isStructHead(l.prevTok2) && l.structBodyFollows()
	// gcc gives the mode of an enum definition to the enumerated type itself.
	onEnum := l.prevTok == ENUM || l.prevTok == int('}') && l.closedEnum ||
		l.prevTok == ID && l.prevTok2 == ENUM && l.structBodyFollows()
	if !isAttrToken(l.prevTok) {
		l.attrInDeclarator = l.inDeclarator()
		l.attrForType = onType || onEnum
	}
	defer l.goTo(l.here())
	l.goTo(start)
	for range 2 {
		l.pos++ // the parentheses, which match
		l.skipSpace()
	}
	for ; l.src[l.pos] != ')'; l.skipSpace() {
		if l.src[l.pos] == ',' {
			l.pos++
			continue
		}
		name, argPos, arg, hasArg := l.attrWords()
		if l.skipSpace(); name == "" || l.src[l.pos] != ',' && l.src[l.pos] != ')' {
			l.Error("malformed __attribute__")
			return toks, vals
		}
		a, ok := l.attribute(name, argPos, arg, hasArg)
		if !ok {
			continue
		}
		a.decl = l.frame.commas
		at := attrPlace{onType: onType, onEnum: onEnum, forType: l.attrForType, param: l.frame.parens > 0, pointer: l.afterStar,
			all: l.frame.commas == 0 && !l.inDeclarator() && !l.frame.width}
		if tok, val := l.place(a, at); tok != 0 {
			toks, vals = append(toks, tok), append(vals, val)
		}
	}
	return toks, vals
}

// misplacedAttribute reports whether no attribute can begin after the last
// token, where gcc has a syntax error ("expected ';' before '__attribute__'").
// An attribute begins a declaration or a statement or follows a specifier or
// a declarator. It does not follow a constant, a string, "++", "=" or
// "return", nor, in a statement that is no declaration, a name that is no tag.
func (l *lexer) misplacedAttribute() bool {
	top := l.top()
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
	for isLetter(l.src[l.pos]) || isDigit(l.src[l.pos]) {
		l.pos++
	}
	name = l.src[nameStart:l.pos]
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
	case ATTR_PACKED, ATTR_ALIGNED, ATTR_MODE:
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
	l.constVal = 0
	yyParse(l)
	inner := *l
	outerBlock.undo = block.undo
	*l, *block = outer, outerBlock
	l.errors, l.firstError = inner.errors, inner.firstError
	l.anonCount, l.sizeVars, l.scope.tagN = inner.anonCount, inner.sizeVars, inner.scope.tagN
	l.pending, l.usedFuncNames = inner.pending, inner.usedFuncNames
	return inner.constVal
}

// attrString decodes a string argument, "" if it is not one.
func attrString(arg string) string {
	l := newLexer(arg, "")
	if arg == "" || arg[0] != '"' {
		return ""
	}
	var v yySymType
	l.lex(&v)
	if l.skipSpace(); l.pos != len(arg) {
		return ""
	}
	return v.sval
}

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
	if len(attrs) == 0 && l.vis == noVisibility && l.visBefore == noVisibility {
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
		if len(targets) == 0 {
			l.unplaced(a)
		}
		for _, n := range targets {
			l.applyAttr(n, a)
		}
	}
	l.pragmaVisibility(decls)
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
	aligns := make([]int, len(names))
	for _, a := range attrs {
		if functionOnly(a.kind) || a.kind == attrAlwaysInline || a.kind == attrVisibility {
			l.ignored(a)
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
				}
				if msg != "" {
					l.warn(msg)
				}
			}
			continue
		}
		if a.kind != attrAligned {
			l.misplaced(a)
			continue
		}
		for i := range aligns {
			if a.decl == allDeclarators || a.decl == i {
				aligns[i] = max(aligns[i], a.num)
			}
		}
	}
	for i, name := range names {
		if aligns[i] == 0 {
			continue
		}
		ct := *l.typedefs[name]
		ct.Align = aligns[i]
		l.typedefs[name] = &ct
		if l.atFileScope() {
			l.fileTypedefs[name] = &ct
		}
	}
}

func (l *lexer) applyAttr(n *Node, a declAttr) {
	if msg := l.inapplicable(n, a); msg != "" {
		l.warn(msg)
		return
	}
	switch a.kind {
	case attrStandard:
		return
	case attrAligned:
		n.Align = max(n.Align, a.num)
		if n.Kind == KindFunDecl {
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
		// On anything but a function of the file they change nothing here.
		if n.Kind != KindFunDecl || len(l.frames) > 0 {
			return
		}
	case attrNoReturn, attrReturns:
		l.applyReturning(n, a)
		return
	}
	if functionOnly(a.kind) && n.Kind != KindFunDecl {
		l.ignored(a)
		return
	}
	// The rest describe a symbol, which a member or an automatic variable
	// does not have. Nor has gcc a section for a name that a block declares.
	if a.kind == attrSection && len(l.frames) > 0 && !l.frame.structBody && n.IsExtern && n.Kind == KindVarDecl {
		l.Error("section attribute cannot be specified for local variables")
		return
	}
	if len(l.frames) > 0 && !n.IsExtern {
		if a.kind != attrVisibility {
			l.Error(fmt.Sprintf("attribute '%s' on '%s', which is not a global symbol", a.name, n.Name))
		}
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
	if a.kind == attrNoInstrument && n.Kind != KindFunDecl {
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
	case attrWeak:
		if n.IsInline {
			l.warn(fmt.Sprintf("inline function '%s' declared weak", n.Name))
			break
		}
		s.Weak = true
	case attrSection:
		s.Section = a.str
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
			// gcc's warning. The attribute is kept all the same, for a later
			// declaration of the function that says inline: TestAttrSpellings.
			l.ignored(a)
		}
		s.GNUInline = true
	case attrReturnsTwice:
		s.ReturnsTwice = true
		s.setReturns(a.name)
	case attrNoInstrument:
		s.NoInstrument = true
	case attrUsed:
		s.Used = true
	case attrAlwaysInline:
		s.AlwaysInline = true
	case attrVisibility:
		if !s.hasVis {
			s.Visibility, s.hasVis = visibilities[a.str], true
		} else if s.Visibility != visibilities[a.str] {
			l.warn("redeclaration of '" + n.Name + "' with different visibility (old visibility preserved)")
		}
	}
}

// finishProgram builds the program node. Every declaration of a symbol gets the
// attributes given on any of them.
func (l *lexer) finishProgram(decls []*Node) *Node {
	for _, n := range decls {
		if s := l.symAttrs[n.Name]; s != nil && (n.Kind == KindVarDecl || n.Kind == KindFunDecl) {
			n.IsWeak = s.Weak
			n.SectionName = s.Section
		}
	}
	l.funcLinkage(decls)
	return &Node{Kind: KindProgram, Children: decls, SymAttrs: l.symAttrs, AsmLabels: l.asmLabels,
		ForwardEnums: l.forwardEnums}
}
