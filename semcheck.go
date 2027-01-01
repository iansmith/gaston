package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// FuncSig holds the type signature of a declared function.
type FuncSig struct {
	Name            string
	ReturnType      TypeKind
	ReturnPointee   *CType // non-nil when ReturnType == TypePtr
	ReturnStructTag string // non-empty when ReturnType == TypeStruct: the struct type name
	ReturnAlt       bool   // the result is the other type of that representation: see CType.Alt
	Params          []TypeKind
	ParamPointees   []*CType  // per-param pointee CType (nil for non-pointer params); len == len(Params)
	ParamStructTags []string  // per-param struct tag ("" for non-struct params)
	typ             *FuncType // the declared type; nil for what the compiler predeclares
	NoProto         bool      // implicitly declared or f(): parameter types unknown
	IsExtern        bool      // true for extern function declarations (no body)
	InlineOnly      bool      // see funcLinkage
	IsStatic        bool      // true for static (file-scope) or static-inline functions
	IsVariadic      bool      // true for variadic functions (last param is "...")
	Predeclared     bool      // known to the compiler; a declaration in the program replaces it
}

// symTable is a two-level symbol table: globals + per-function locals.
type symTable struct {
	globals     map[string]*symEntry
	locals      map[string]*symEntry // nil when not inside a function
	funcs       map[string]*FuncSig
	library     map[string]string       // the library functions used by a __builtin_ name, by that name: see knownBuiltin
	isLibrary   bool                    // what is declared are gcc's library builtins themselves (parseFuncDecls)
	replaced    map[string]bool         // the library builtins that a declaration of another type or kind has replaced: builtindecl.go
	structDefs  map[string]*StructDef   // registered struct types
	runTimeStructs bool                 // some of them have a size that only the running program knows (vmlayout.go)
	asms        int                     // the asm statements checked so far, a number for "%="
	vectors     map[string]bool         // the tags of the vector types in use, see vector.go
	currentFunc *Node                   // set during checkFunDecl; used by KindStmtExpr to check return stmts
	warnings    []string                // reported by semCheck
	werror      bool                    // one of them is an error
	arrayQuals  bool                    // the qualifiers being checked are an array's
	errs        *[]string               // the list of semCheck, see srcpos.go
	forward     forwardEnums            // the enums referred to before their definition (enumforward.go)
	located     int                     // the number of messages in it that have a position
	pos         srcPos                  // of what is being checked
	noAddrs     bool                    // evalConst treats addresses as not constant (checkCond)
	foldedCall  bool                    // evalConst has computed a call of a library function: see strfold.go
	constexprs  bool                    // there are constexpr objects (constexpr23.go)
	foldMore    bool                    // evalConst computes for the place of an integer constant: see intconst.go
	constObjects bool                   // evalConst reads the values of const objects (constobject.go)
	unevaluated int                     // what is being checked is inside this many operands that are not evaluated (evalwarn.go)
	intoBits    int                     // the width of the bit-field that the next checkConversion converts to, or 0
	overflowed  map[*Node]bool          // the operations on constants that overflow (evalwarn.go)
	wideShifts  int                     // shifts by the width of the type or more that evalConst has folded (wideShift, constexpr.go)
	enumTypes   map[string]*CType       // see warnEnumInt (evalwarn.go)
	oldDef      bool                    // the function being declared is an old-style definition
	lvalueOnly  *Node                   // the operand of & or typeof being checked: no access to its object
	unconverted *Node                   // the operand of sizeof, _Alignof or typeof being checked: a function, not a pointer to it
	nodiscard   map[string]*nodiscardType // unusedresult.go
	funcEnds    map[*Node]funcEnd         // noreturnwarn.go
	ownReturns  map[string]bool           // see there; nil while parsing
	parsedAttrs map[string]*SymbolAttrs   // while parsing: those seen so far, for addressType
	discarded   *Node                   // the expression being checked whose value is not used: see checkDiscarded
	implicit    implicitFuncs           // the functions that calls declared, see implicitfn.go
	keepsArray  bool                    // the expression checked next is an operand that an array stays an array in
	extension   int                     // what is being checked is inside this many __extension__
	objSizes    []objSizeCall           // the calls of __builtin_object_size, see objsize.go
	symAttrs    map[string]*SymbolAttrs // the program's, by symbol name
	alignedFuncs map[string][]*Node     // declarations of functions, by name: see alignHere
	nest        *nestInfo               // of the function being checked (nestedgen.go)
	nestedNames int                     // while parsing: given to nested functions in operands of typeof (nested.go)
}

type symEntry struct {
	name      string
	typ       TypeKind
	ct        *CType // full type
	isParam   bool
	isGlobal  bool
	isExtern  bool // true for extern forward declarations (may be overridden by a definition)
	isStatic  bool // file scope: internal linkage
	isDefined bool // true for a global that a declaration so far has initialized
	isConst   bool
	isThread  bool // thread-local: the address is not a constant
	// blockOnly is set for a global that only blocks have declared so far,
	// with "extern": outside of them its name is not in scope (see visible).
	blockOnly bool
	register  bool // declared "register": it has no address
	boundTo   string // the register that an asm label of such a local variable names
	array     bool // a parameter declared as an array, which is a pointer (evalwarn.go)
	constVal  int
	constKind TypeKind // of constVal, if typ is __int128: the 64-bit type that has the value
	// The alignment that the declarations give the object (_Alignas, the
	// aligned attribute), 0 if none: see declaredAlign. While parsing, the
	// attributes of a declaration are put on its node after it is noted, so
	// the entry has the node.
	align int
	decl  *Node
	// The size of the object if its initializer gives a flexible array member
	// elements, which the type does not count; else at most that of the type.
	initSize int
	// The folded initializer of a static object, and the declaration of an
	// automatic one that has an initializer: see constobject.go.
	init      *initPlan
	autoInit  *Node
	planned   bool // see planAhead
	constexpr bool // its value is a constant: see constexpr23.go
}

// declaredAlign returns the alignment that the declarations of e ask for, 0 if
// none does.
func (e *symEntry) declaredAlign() int {
	if e.decl != nil {
		return max(e.align, e.decl.Align)
	}
	return e.align
}

// charPtee is the canonical CType for a char pointee (shared singleton).
var charPtee = leafCType(TypeChar)

// emptySymTable returns a symbol table that declares nothing.
func emptySymTable() *symTable {
	return &symTable{
		globals:    make(map[string]*symEntry),
		funcs:      make(map[string]*FuncSig),
		structDefs: make(map[string]*StructDef),
	}
}

func newSymTable() *symTable {
	st := emptySymTable()
	// Standard C library functions — provided by libgastonc.a at link time.
	st.funcs["input"] = &FuncSig{Name: "input", ReturnType: TypeInt, IsExtern: true}
	st.funcs["output"] = &FuncSig{Name: "output", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeLong}, ParamPointees: []*CType{nil}}
	st.funcs["print_char"] = &FuncSig{Name: "print_char", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeInt}, ParamPointees: []*CType{nil}}
	st.funcs["print_string"] = &FuncSig{Name: "print_string", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeCharPtr}, ParamPointees: []*CType{nil}}
	st.funcs["print_double"] = &FuncSig{Name: "print_double", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeDouble}, ParamPointees: []*CType{nil}}
	for _, name := range []string{"__builtin_va_start", "__builtin_va_end", "__builtin_va_copy"} {
		st.funcs[name] = &FuncSig{Name: name, ReturnType: TypeVoid, IsExtern: true, IsVariadic: true}
	}
	declareQuietCompares(st.funcs)
	st.structDefs[vaListTag] = vaListDef()
	addComplexDefs(st.structDefs)
	for name, t := range map[string]TypeKind{
		"__builtin_fma": TypeDouble, "__builtin_fmaf": TypeFloat, "__builtin_fmal": longDoubleCType().Kind,
	} {
		st.funcs[name] = &FuncSig{Name: name, ReturnType: t, IsExtern: true,
			Params: []TypeKind{t, t, t}, ParamPointees: []*CType{nil, nil, nil}}
	}
	// Compiler built-in: returns a pointer to the first unnamed integer argument.
	st.funcs["__va_start"] = &FuncSig{Name: "__va_start", ReturnType: TypePtr,
		ReturnPointee: leafCType(TypeLong)}
	// __builtin_expect(expr, hint) — returns expr as a long; used for branch prediction hints.
	st.funcs["__builtin_expect"] = &FuncSig{Name: "__builtin_expect", ReturnType: TypeLong,
		Params: []TypeKind{TypeLong, TypeLong}, ParamPointees: []*CType{nil, nil}}
	// __builtin_copysign(mag, sign) — returns a DOUBLE; without this
	// registration the call was typed int and no FP conversions were emitted
	// anywhere downstream (GAST-4).
	st.funcs["__builtin_copysign"] = &FuncSig{
		Name:          "__builtin_copysign",
		ReturnType:    TypeDouble,
		Params:        []TypeKind{TypeDouble, TypeDouble},
		ParamPointees: []*CType{nil, nil},
	}
	if long := longDoubleCType().Kind; long == TypeQuad { // else a macro
		st.funcs["__builtin_copysignl"] = &FuncSig{Name: "__builtin_copysignl", ReturnType: long,
			Params: []TypeKind{long, long}, ParamPointees: []*CType{nil, nil}}
	}
	// __builtin_unreachable() — no-op marker; tells compiler a path is never reached.
	st.funcs["__builtin_unreachable"] = &FuncSig{Name: "__builtin_unreachable", ReturnType: TypeVoid}
	// __builtin_bswap16/32/64: byte-swap intrinsics.
	st.funcs["__builtin_bswap16"] = &FuncSig{Name: "__builtin_bswap16", ReturnType: TypeUnsignedShort,
		Params: []TypeKind{TypeUnsignedShort}, ParamPointees: []*CType{nil}}
	st.funcs["__builtin_bswap32"] = &FuncSig{Name: "__builtin_bswap32", ReturnType: TypeUnsignedInt,
		Params: []TypeKind{TypeUnsignedInt}, ParamPointees: []*CType{nil}}
	st.funcs["__builtin_bswap64"] = &FuncSig{Name: "__builtin_bswap64", ReturnType: TypeUnsignedLong,
		Params: []TypeKind{TypeUnsignedLong}, ParamPointees: []*CType{nil}}
	// alloca(size_t): allocate bytes on the stack; returns void*.
	st.funcs["__builtin_alloca"] = &FuncSig{Name: "__builtin_alloca", ReturnType: TypePtr,
		ReturnPointee: leafCType(TypeVoid),
		Params:        []TypeKind{TypeUnsignedLong}, ParamPointees: []*CType{nil}}
	// __builtin_frame_address(N) — returns frame pointer of Nth calling frame as void*.
	// Restrict to N=0 (current frame's FP) for simplicity.
	st.funcs["__builtin_frame_address"] = &FuncSig{Name: "__builtin_frame_address", ReturnType: TypePtr,
		ReturnPointee: leafCType(TypeVoid), Params: []TypeKind{TypeInt}, ParamPointees: []*CType{nil}}
	// GCC bit-manipulation intrinsics.
	for _, name := range []string{
		"__builtin_clz", "__builtin_clzl", "__builtin_clzll",
		"__builtin_ctz", "__builtin_ctzl", "__builtin_ctzll",
		"__builtin_popcount", "__builtin_popcountl", "__builtin_popcountll",
		"__builtin_ffs", "__builtin_ffsl", "__builtin_ffsll",
	} {
		paramType, long := TypeUnsignedInt, TypeUnsignedLong
		if strings.HasPrefix(name, "__builtin_ffs") { // of a signed type, as ffs, ffsl and ffsll
			paramType, long = TypeInt, TypeLong
		}
		if strings.HasSuffix(name, "ll") || strings.HasSuffix(name, "l") {
			paramType = long
		}
		st.funcs[name] = &FuncSig{
			Name:          name,
			ReturnType:    TypeInt,
			Params:        []TypeKind{paramType},
			ParamPointees: []*CType{nil},
		}
	}
	if noStdInc {
		for _, name := range []string{"input", "output", "print_char", "print_string", "print_double"} {
			delete(st.funcs, name)
		}
	}
	registerBuiltins(st)
	for _, sig := range st.funcs {
		sig.Predeclared = true
	}
	return st
}

func (st *symTable) enterFunc() { st.locals = make(map[string]*symEntry) }
func (st *symTable) leaveFunc() { st.locals = nil }

func (st *symTable) declareGlobal(name string, typ TypeKind, structTag ...string) error {
	if existing, ok := st.globals[name]; ok {
		if !existing.isExtern {
			return fmt.Errorf("redeclaration of global '%s'", name)
		}
		// Extern forward declaration — allow a later definition to override.
		return nil
	}
	e := &symEntry{name: name, typ: typ, isGlobal: true, isExtern: true, ct: flatCType(typ, nil, strings.Join(structTag, ""))}
	st.globals[name] = e
	return nil
}

func (st *symTable) declareGlobalFull(n *Node) error {
	if !n.IsStatic {
		st.declareLibraryObject(n)
	}
	hasInit := len(n.Children) > 0
	st.forward.declared(n)
	ct := typeOf(n)
	defined := hasInit && !n.IsExtern
	if st.funcs[n.Name] != nil && st.funcs[n.Name].typ != nil || st.implicitlyDeclared(n.Name) {
		return fmt.Errorf("'%s' redeclared as a different kind of symbol", n.Name)
	}
	if existing, ok := st.globals[n.Name]; ok {
		declared := ct
		if hasInit && n.Unbound {
			declared = arrayCType(ct.Pointee, -1) // "T a[] = ...": the initializer tells the bound
		}
		if !existing.isConst && !compatible(existing.ct, declared) {
			return fmt.Errorf("conflicting types for '%s'", n.Name)
		}
		if !existing.isConst {
			st.warnEnumInt(n.Name, existing.ct, declared)
		}
		if n.IsStatic && !existing.isStatic {
			return fmt.Errorf("static declaration of '%s' follows non-static declaration", n.Name)
		}
		if n.NoPrior && existing.isStatic {
			return fmt.Errorf("variable '%s' previously declared 'static' redeclared 'extern'", n.Name)
		}
		if !n.IsStatic && !n.IsExtern && existing.isStatic {
			return fmt.Errorf("non-static declaration of '%s' follows static declaration", n.Name)
		}
		if existing.isConst || existing.isDefined && defined {
			return fmt.Errorf("redeclaration of global '%s'", n.Name)
		}
		// Any number of declarations and tentative definitions may accompany the definition.
		defined = defined || existing.isDefined
		if !existing.isConst && !(hasInit && n.Unbound) {
			ct = compositeType(ct, existing.ct) // keep a bound that an earlier declaration gave
		}
	}
	e := &symEntry{name: n.Name, typ: n.Type, isGlobal: true, isExtern: n.IsExtern, isStatic: n.IsStatic || st.globals[n.Name] != nil && st.globals[n.Name].isStatic,
		isDefined: defined, isThread: n.IsThread,
		ct: ct, align: n.Align}
	e.blockOnly = n.BlockLinked
	if earlier := st.globals[n.Name]; earlier != nil {
		e.align = max(e.align, earlier.declaredAlign())
		e.initSize, e.init = earlier.initSize, earlier.init
		e.blockOnly = e.blockOnly && earlier.blockOnly
	}
	st.globals[n.Name] = e
	return nil
}

// visible returns the variable that the name of the use n denotes, nil if
// there is none in scope: an object that only blocks declare, with "extern",
// has its name in those blocks alone (C11 6.2.1p4).
func (st *symTable) visible(n *Node) *symEntry {
	e := st.lookup(n.Name)
	if e != nil && e.blockOnly && !n.BlockLinked {
		return nil
	}
	return e
}

func (st *symTable) declareConst(name string, typ TypeKind, val int, isGlobal bool) error {
	if isGlobal {
		if _, ok := st.globals[name]; ok {
			return fmt.Errorf("redeclaration of global '%s'", name)
		}
		st.globals[name] = &symEntry{name: name, typ: typ, isGlobal: true, isConst: true, constVal: val, ct: leafCType(typ)}
	} else {
		if _, ok := st.locals[name]; ok {
			return fmt.Errorf("redeclaration of '%s'", name)
		}
		st.locals[name] = &symEntry{name: name, typ: typ, isConst: true, constVal: val, ct: leafCType(typ)}
	}
	return nil
}

func (st *symTable) declareLocal(name string, typ TypeKind, isParam bool, structTag ...string) error {
	if _, ok := st.locals[name]; ok {
		// Allow re-declaration in inner blocks (C99 block scope); just update.
	}
	e := &symEntry{name: name, typ: typ, isParam: isParam, ct: flatCType(typ, nil, strings.Join(structTag, ""))}
	st.locals[name] = e
	return nil
}

func (st *symTable) declareLocalFull(n *Node, isParam bool) error {
	if n.IsExtern && !isParam {
		st.declareLibraryObject(n)
	}
	if _, ok := st.locals[n.Name]; ok {
		// Allow re-declaration in inner blocks (C99 block scope); just update the entry.
	}
	e := &symEntry{name: n.Name, typ: n.Type, isParam: isParam, register: n.IsRegister,
		ct: typeOf(n), align: n.Align}
	if n.IsRegister && !n.IsStatic && !n.IsExtern {
		e.boundTo = n.AsmLabel
	}
	st.locals[n.Name] = e
	return nil
}

func (st *symTable) declareFunc(sig *FuncSig) error {
	if st.globals[sig.Name] != nil {
		return fmt.Errorf("'%s' redeclared as a different kind of symbol", sig.Name)
	}
	defer st.inheritUnused(st.unusedBefore(sig.Name), sig)
	st.declareAtomicName(sig)
	st.declareLibraryName(sig)
	if err := st.declaring(sig, st.errs); err != nil {
		return err
	}
	if existing, ok := st.funcs[sig.Name]; ok {
		if existing.Predeclared && !strings.HasPrefix(sig.Name, builtinPrefix) {
			st.funcs[sig.Name] = sig
			return nil
		}
		if existing.IsStatic {
			sig.IsStatic = true // the linkage of the first declaration (C11 6.2.2p5)
		}
		if existing.typ != nil && sig.typ != nil {
			typ, ok := st.mergeTransparent(existing.typ, sig.typ)
			if !ok {
				return fmt.Errorf("conflicting types for '%s'", sig.Name)
			}
			st.warnEnumInt(sig.Name, &CType{IsFuncType: true, Fn: existing.typ}, &CType{IsFuncType: true, Fn: sig.typ})
			if typ != sig.typ { // the composite type of the two
				composite := *existing
				composite.typ, sig.typ = typ, typ
				existing = &composite
				st.funcs[sig.Name] = existing
			}
			if existing.NoProto && !sig.NoProto && sig.IsExtern {
				// The composite type has the prototype.
				composite := *sig
				composite.IsExtern, composite.InlineOnly = existing.IsExtern, existing.InlineOnly
				st.funcs[sig.Name] = &composite
				return nil
			}
			if sig.NoProto && !existing.NoProto && !sig.IsExtern && existing.IsExtern {
				composite := *existing
				composite.IsExtern, composite.InlineOnly = false, sig.InlineOnly
				st.funcs[sig.Name] = &composite
				return nil
			}
			if !sig.NoProto && !existing.NoProto {
				sig.typ = compositeFunc(sig.typ, existing.typ)
			}
		}
		// Allow replacing an extern declaration with a full definition.
		if existing.IsExtern && !sig.IsExtern {
			st.funcs[sig.Name] = sig
			return nil
		}
		// Allow extern re-declaration of an already-defined function.
		if sig.IsExtern {
			if existing.typ != nil && sig.typ != nil && !sig.NoProto && !existing.NoProto {
				composite := *existing
				composite.typ = sig.typ
				st.funcs[sig.Name] = &composite
			}
			return nil
		}
		// GNU C90 "extern inline" is a definition only for inlining, which the
		// real one may follow.
		if existing.InlineOnly && !sig.InlineOnly {
			st.funcs[sig.Name] = sig
			return nil
		}
		return fmt.Errorf("redeclaration of function '%s'", sig.Name)
	}
	st.funcs[sig.Name] = sig
	return nil
}

func (st *symTable) lookup(name string) *symEntry {
	if st.locals != nil {
		if e, ok := st.locals[name]; ok {
			return e
		}
	}
	return st.globals[name]
}

// noStdInc is -nostdinc. A program compiled so has a library of its own: none of
// the functions of gaston's runtime are known without a declaration.
var noStdInc bool

// pedanticErrors makes the conversions between pointer types, and between
// pointers and integers, that need a cast errors instead of warnings.
var pedanticErrors bool

// semCheck type-checks the AST rooted at prog.
// requireMain: when false (-c compile), skip the 'main' requirement.
// Returns a multi-line error string if any errors are found.
func semCheck(prog *Node, requireMain bool) error {
	st := newSymTable()
	var errs []string
	st.errs = &errs
	st.symAttrs, st.nodiscard, st.funcEnds = prog.SymAttrs, prog.Nodiscard, prog.FuncEnds
	st.knowVectors(prog)
	st.ownReturns = ownReturns(prog.Children, func(*Node) {})
	resolveBlockScopes(prog, st, &errs)
	defer st.forward.forget(prog.ForwardEnums)()

	for _, decl := range prog.Children {
		outer := st.enter(decl.Pos, &errs)
		st.extension = 0
		if decl.Extension {
			st.extension = 1
		}
		switch decl.Kind {
		case KindEnumDef:
			st.defineEnum(decl.CT)
		case KindStructDef:
			sd := buildStructDef(decl, &errs, st.structDefs)
			st.addStruct(sd)
		case KindVarDecl:
			resolveTypeof(decl, st, &errs)
			if decl.Kind == KindFunDecl {
				checkFunDecl(decl, st, &errs)
				st.leave(outer, &errs)
				continue
			}
			if decl.IsExtern {
				if err := st.declareGlobalFull(decl); err != nil {
					errs = append(errs, err.Error())
				}
			} else if decl.IsConst {
				if err := st.declareConst(decl.Name, decl.Type, decl.Val, true); err != nil {
					errs = append(errs, err.Error())
				}
			} else {
				var was *CType
				if e := st.globals[decl.Name]; e != nil {
					was = e.ct
					if was.Kind == TypeIntArray && was.Len > 0 && decl.Unbound {
						setDeclType(decl, arrayCType(typeOf(decl).Pointee, was.Len)) // "T a[] = ...", with the bound given before
						decl.Unbound = false
					}
				}
				if err := st.declareGlobalFull(decl); err != nil {
					errs = append(errs, err.Error())
				} else {
					e := st.globals[decl.Name]
					if len(decl.Children) > 0 {
						decl.Init = planInit(decl, decl.Children[0], true, st, &errs)
						e.initSize, e.init = decl.Init.Size, decl.Init
						st.constexprEntry(e, decl, &errs)
						if e.ct = typeOf(decl); !compatible(was, e.ct) { // the initializer may complete the type
							errs = append(errs, fmt.Sprintf("conflicting types for '%s'", decl.Name))
						}
					}
				}
			}
		case KindFunDecl:
			checkFunDecl(decl, st, &errs)
		}
		st.leave(outer, &errs)
	}
	st.answerObjectSizes()
	st.nameLibraryBuiltins(prog)
	if requireMain && st.funcs["main"] == nil {
		errs = append(errs, "no 'main' function defined")
	}
	if len(errs) == 0 {
		checkValues(prog, st, &errs)
	}
	st.locate(&errs)
	for _, w := range st.warnings {
		fmt.Fprintf(os.Stderr, "%s\n", w)
	}
	if st.werror && len(errs) == 0 {
		errs = append(errs, "gaston: some warnings being treated as errors")
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "\n"))
	}
	return nil
}

func checkFunDecl(n *Node, st *symTable, errs *[]string) {
	defer st.leave(st.enter(n.Pos, errs), errs)
	if st.standsForCall(n) {
		return
	}
	if n.Align > 0 {
		st.noteAligned(n)
	}
	if n.IsExtern {
		sig := &FuncSig{Name: n.Name, ReturnType: n.Type, ReturnPointee: n.Pointee, IsExtern: true, ReturnStructTag: n.StructTag, NoProto: n.NoProto, typ: n.Fn,
			IsStatic: n.IsStatic}
		for _, p := range n.Children {
			if p.Name == "..." {
				sig.IsVariadic = true
				continue
			}
			setDeclType(p, decay(typeOf(p))) // array parameters are pointers
			sig.Params = append(sig.Params, p.Type)
			sig.ParamPointees = append(sig.ParamPointees, p.Pointee)
			sig.ParamStructTags = append(sig.ParamStructTags, p.StructTag)
		}
		if err := st.declareFunc(sig); err != nil {
			*errs = append(*errs, err.Error())
		}
		return
	}

	nparams := len(n.Children) - 1 // last child is the body
	sig := &FuncSig{Name: n.Name, ReturnType: n.Type, ReturnPointee: n.Pointee, ReturnStructTag: n.StructTag, IsStatic: n.IsStatic, InlineOnly: n.InlineOnly, NoProto: n.NoProto, typ: n.Fn}
	arrays := map[*Node]bool{}
	for i := 0; i < nparams; i++ {
		p := n.Children[i]
		if p.Name == "..." {
			sig.IsVariadic = true
			continue
		}
		arrays[p] = p.ArrayParam || typeOf(p).Kind == TypeIntArray // the second for an old-style definition
		setDeclType(p, decay(typeOf(p))) // array parameters are pointers
		sig.Params = append(sig.Params, p.Type)
		sig.ParamPointees = append(sig.ParamPointees, p.Pointee)
		sig.ParamStructTags = append(sig.ParamStructTags, p.StructTag)
	}
	st.oldDef = n.OldDef
	err := st.declareFunc(sig)
	st.oldDef = false
	if err != nil {
		*errs = append(*errs, err.Error())
		return
	}

	st.enterFunc()
	defer st.leaveFunc()
	defer st.enterNest(n)()

	for i := 0; i < nparams; i++ {
		p := n.Children[i]
		if p.Name == "..." {
			continue
		}
		if err := st.declareLocalFull(p, true); err != nil {
			*errs = append(*errs, err.Error())
		} else if e := st.locals[p.Name]; e != nil {
			e.array = arrays[p]
		}
	}
	body := n.Children[len(n.Children)-1]
	st.currentFunc = n
	defer func() { st.currentFunc = nil }()
	defer st.endBlock(len(st.implicit.open))
	checkCompound(body, st, n, errs)
	checkJumps(body, n.Nest, st, errs)
	checkRunTimeStructs(n, st, errs)
	st.warnNodiscard(body)
}

// addStruct makes the structure sd, nil if its definition has an error, known.
func (st *symTable) addStruct(sd *StructDef) {
	if sd != nil {
		st.structDefs[sd.Name] = sd
		st.runTimeStructs = st.runTimeStructs || sd.SizeVar != ""
	}
}

func checkCompound(n *Node, st *symTable, fn *Node, errs *[]string) {
	for _, child := range n.Children {
		outer := st.enter(child.Pos, errs)
		extension := st.extension
		if child.Extension {
			st.extension++
		}
		switch child.Kind {
		case KindExternNote:
		case KindEnumDef:
			st.defineEnum(child.CT)
		case KindStructDef:
			// Inline struct/union defined inside a function body (e.g. "union { float f; uint32_t i; } u;")
			sd := buildStructDef(child, errs, st.structDefs)
			st.addStruct(sd)
		case KindFunDecl:
			// Local function prototype (e.g. "void f(int, void *);") — register as extern.
			checkFunDecl(child, st, errs)
		case KindVarDecl:
			resolveTypeof(child, st, errs)
			if child.Kind == KindFunDecl {
				checkFunDecl(child, st, errs)
				st.leave(outer, errs)
				continue
			}
			if child.IsConst {
				if err := st.declareConst(child.Name, child.Type, child.Val, false); err != nil {
					*errs = append(*errs, err.Error())
				}
			} else if child.IsStatic {
				// Static local: a global for type-checking purposes, visible
				// under its (unique) local name. irgen allocates it.
				e := &symEntry{name: child.Name, typ: child.Type, isGlobal: true, isThread: child.IsThread,
					ct: typeOf(child), align: child.Align}
				st.locals[child.Name] = e
				if sizeVarOf(e.ct, st.structDefs) != "" {
					// From typeof: written out, the parser reports it.
					*errs = append(*errs, fmt.Sprintf("size of static object %s is not constant", sourceName(child.Name)))
				} else if len(child.Children) > 0 {
					child.Init = planInit(child, child.Children[0], true, st, errs)
					e.ct, e.initSize, e.init = typeOf(child), child.Init.Size, child.Init
					st.constexprEntry(e, child, errs)
				} else if err := st.sized(typeOf(child)); err != nil && child.Type == TypeIntArray {
					// From typeof: written out, the parser reports it.
					*errs = append(*errs, fmt.Sprintf("local '%s': %v", child.Name, err))
				}
			} else {
				if child.Type == TypeStruct {
					if _, ok := st.structDefs[child.StructTag]; !ok {
						*errs = append(*errs, fmt.Sprintf("undefined struct '%s'", writtenTag(child.StructTag)))
					}
				} else if child.Type == TypeIntArray {
					if err := st.sized(typeOf(child).Pointee); err != nil {
						*errs = append(*errs, fmt.Sprintf("array '%s': %v", child.Name, err))
					} else if err := st.sized(typeOf(child)); err != nil && len(child.Children) == 0 && !child.IsExtern {
						// From typeof: written out, the parser reports it.
						*errs = append(*errs, fmt.Sprintf("local '%s': %v", child.Name, err))
					}
				}
				if err := st.declareLocalFull(child, false); err != nil {
					*errs = append(*errs, err.Error())
				} else {
					e := st.locals[child.Name]
					if len(child.Children) == 0 {
						break
					}
					for _, size := range selfSizes(child) {
						checkCompound(&Node{Kind: KindCompound, Children: []*Node{size}}, st, fn, errs)
					}
					init := child.Children[0]
					switch {
					case sizeVarOf(typeOf(child), st.structDefs) != "":
						// From typeof: written out, the parser does this.
						if emptyInit(child) {
							child.Children, child.Zeroed = nil, true
						} else {
							*errs = append(*errs, fmt.Sprintf("variable-sized object %s cannot be initialized", sourceName(child.Name)))
						}
					case child.Type == TypeIntArray || child.Type == TypeStruct && !isComplex(child):
						child.Init = planInit(child, init, child.Constexpr, st, errs)
						e.ct = typeOf(child)
					default:
						child.Children[0] = scalarInit(init, true, st, errs)
						checkExpr(child.Children[0], st, errs)
						st.convertComplex(&child.Children[0], typeOf(child), "initialization", errs)
						st.checkConversion(typeOf(child), child.Children[0], "initialization", errs)
					}
					e.autoInit = child
					st.constexprEntry(e, child, errs)
				}
			}
		default:
			checkStmt(child, st, fn, errs)
		}
		if child.Kind == KindVarDecl {
			st.checkCleanup(child, errs)
		}
		st.extension = extension
		st.leave(outer, errs)
	}
}

func checkStmt(n *Node, st *symTable, fn *Node, errs *[]string) {
	if n == nil {
		return
	}
	defer st.leave(st.enter(n.Pos, errs), errs)
	switch n.Kind {
	case KindExprStmt:
		if len(n.Children) > 0 {
			st.checkDiscarded(n, 0, errs)
		}
	case KindCompound:
		defer st.endBlock(len(st.implicit.open))
		checkCompound(n, st, fn, errs)
	case KindSelection:
		checkCond(n.Children[0], st, errs)
		checkStmt(n.Children[1], st, fn, errs)
		if len(n.Children) > 2 {
			checkStmt(n.Children[2], st, fn, errs)
		}
	case KindIteration:
		checkCond(n.Children[0], st, errs)
		checkStmt(n.Children[1], st, fn, errs)
	case KindFor:
		if n.Children[0] != nil {
			if n.Children[0].Kind == KindCompound {
				checkStmt(n.Children[0], st, fn, errs)
			} else {
				st.checkDiscarded(n, 0, errs)
			}
		}
		if n.Children[1] != nil {
			checkCond(n.Children[1], st, errs)
		}
		if n.Children[2] != nil {
			if n.Children[2].Kind == KindCompound {
				checkStmt(n.Children[2], st, fn, errs)
			} else {
				st.checkDiscarded(n, 2, errs)
			}
		}
		checkStmt(n.Children[3], st, fn, errs)
	case KindAsm:
		st.checkAsm(n, errs)
	case KindAsmTies:
		checkAsmTies(n, st, errs)
	case KindDoWhile:
		checkStmt(n.Children[0], st, fn, errs)
		checkCond(n.Children[1], st, errs)
	case KindSwitch:
		// Children: [expr, body]
		checkExpr(n.Children[0], st, errs)
		checkInteger(n.Children[0], "switch quantity", errs)
		checkStmt(n.Children[1], st, fn, errs)
		checkCases(n, st, errs)
		st.decideSwitch(n)
	case KindCase:
		// Children: [value, stmt], [low, high, stmt] for a range (Val ==
		// caseRange), or [stmt] for default (Val == -1). The values are
		// folded by checkCases, called for the enclosing switch.
		for _, value := range n.Children[:len(n.Children)-1] {
			checkExpr(value, st, errs)
		}
		checkStmt(n.Children[len(n.Children)-1], st, fn, errs)
	case KindBreak, KindContinue, KindGoto:
		// see checkJumps
	case KindIndirectGoto:
		// goto *expr; validate the expression
		if checkExpr(n.Children[0], st, errs); !isPtrType(decay(typeOf(n.Children[0])).Kind) {
			*errs = append(*errs, "computed goto of something other than a pointer")
		}
	case KindLabel:
		checkStmt(n.Children[0], st, fn, errs)
	case KindReturn:
		st.returnStatement(n, fn)
		if fn.Type == TypeVoid && len(n.Children) > 0 {
			// Allow "return void_expr;" (GCC extension: return from void func with void call).
			st.valueFromVoid(checkExpr(n.Children[0], st, errs), errs)
		} else {
			if fn.Type != TypeVoid && len(n.Children) == 0 {
				st.removedInC99(errs, "'return' with no value, in function returning non-void")
			}
			if len(n.Children) > 0 {
				checkExpr(n.Children[0], st, errs)
				if fn.Fn != nil {
					st.convertComplex(&n.Children[0], fn.Fn.Ret, "return", errs)
					st.checkConversion(fn.Fn.Ret, n.Children[0], "return", errs)
					st.warnReturnedAddress(fn.Fn.Ret, n.Children[0])
				}
			}
		}
	case KindVarDecl, KindFunDecl, KindStructDef, KindEnumDef, KindExternNote:
		// C99 declaration inside a switch case (or other statement position).
		checkCompound(&Node{Kind: KindCompound, Children: []*Node{n}}, st, fn, errs)
	}
}

// switchCases returns the case and default labels that belong to a switch with
// the given body, at any depth but not those of nested switches.
func switchCases(body *Node) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil || n.Kind == KindSwitch {
			return
		}
		if n.Kind == KindCase {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(body)
	return out
}

// checkCases folds the case values of a type-checked switch, converted to the
// promoted type of its controlling expression (as if by assignment, says
// GCC's warning), and rejects values that are not
// constant and labels that occur twice or overlap (caserange.go).
func checkCases(sw *Node, st *symTable, errs *[]string) {
	ctlType := promoted(sw.Children[0])
	table := caseTable{unsigned: isUnsignedType(ctlType.kind)}
	// fold makes child i of the label c its constant in the controlling
	// type, and returns it with the text of the value for a message.
	fold := func(c *Node, i int) (b caseBound, text string, ok bool) {
		from := c.Children[i]
		const loose = "case label is not an integer constant expression"
		st.foldMore, st.foldedCall = true, false
		v, ok, wide := st.evalStrict(from)
		st.foldMore = false
		if !ok || v.isFP || v.cplx || v.isAddr() || isPtrType(decay(typeOf(from)).Kind) {
			st.errorAt(c, errs, loose)
			return b, "", false
		}
		outer := st.enter(c.Pos, errs)
		st.reportLoose(from, wide || st.foldedCall || !strictIntConst(from), loose, errs)
		from.Pos = c.Pos // GCC tells the place of the label
		st.warnConversion(&CType{Kind: ctlType.kind, Alt: ctlType.alt}, ctlType.bits, from)
		st.leave(outer, errs)
		if is128(ctlType.kind) {
			// The constant in 64 bits where it has room there, for irgen to
			// widen; the expression itself where it has not.
			v, _ = v.convert(from.Type, ctlType.kind)
			switch {
			case v.hi == v.ival>>63:
				c.Children[i] = &Node{Kind: KindNum, Type: TypeLong, Val: int(v.ival)}
			case v.hi == 0:
				c.Children[i] = &Node{Kind: KindNum, Type: TypeUnsignedLong, Val: int(v.ival)}
			}
			return caseBound{v.hi, uint64(v.ival)}, intValue(v, ctlType.kind).String(), true
		}
		val := ctlType.constant(v.ival)
		c.Children[i] = &Node{Kind: KindNum, Type: ctlType.kind, Val: int(val)}
		if b.lo = uint64(val); !table.unsigned {
			b.hi = val >> 63
		}
		return b, strconv.Itoa(int(val)), true
	}
	hasDefault := false
	for _, c := range switchCases(sw.Children[1]) {
		if c.Val == -1 {
			if hasDefault {
				st.errorAt(c, errs, "multiple default labels in one switch")
			}
			hasDefault = true
			continue
		}
		low, text, ok := fold(c, 0)
		e := caseEntry{low: low, high: low, node: c}
		if c.Val == caseRange {
			var okHigh bool
			e.high, _, okHigh = fold(c, 1)
			ok = ok && okHigh
			e.ranged = ok && st.checkCaseRange(c, low.cmp(e.high, table.unsigned), errs)
		}
		switch {
		case !ok || table.add(e):
		case e.ranged:
			st.errorAt(c, errs, "duplicate (or overlapping) case value")
		default:
			st.errorAt(c, errs, "duplicate case value %s", text)
		}
	}
	st.checkCaseBounds(sw.Children[0], table, errs)
}

// sized returns an error if the size of ct is not known, even at run time.
func (st *symTable) sized(ct *CType) error {
	if ct.SizeVar != "" {
		return nil
	}
	if _, _, err := layoutOf(ct, st.structDefs); !isRunTime(err) {
		return err
	}
	return nil
}

// pointee returns the type that the pointer or array expression e refers to and
// reports an error when that type is incomplete, since its size is then unknown.
func (st *symTable) pointee(e *Node, errs *[]string) *CType {
	ct := typeOf(e)
	if ct.Pointee == nil {
		return leafCType(TypeInt) // pointee not recorded
	}
	if err := st.sized(ct.Pointee); err != nil {
		*errs = append(*errs, fmt.Sprintf("pointer arithmetic or access: %v", err))
	}
	return ct.Pointee
}

// isNullPointerConst reports whether n is a null pointer constant: an integer
// constant expression with the value 0, possibly cast to void* (C11 6.3.2.3p3).
func (st *symTable) isNullPointerConst(n *Node) bool {
	if isNullptrT(typeOf(n)) {
		return true
	}
	if n.Kind == KindCast && n.Type == TypePtr && ctypeIsVoidPtr(n.Pointee) && n.Pointee.quals() == 0 {
		n = n.Children[0]
	}
	if _, scalar := scalarSize(n.Type); !scalar || isPtrType(n.Type) || isFPType(n.Type) {
		return false
	}
	v, ok, wide := st.evalStrict(n)
	return ok && !wide && !v.isAddr() && v.ival == 0 && v.hi == 0
}

// checkExpr determines the type of an expression.
func checkExpr(n *Node, st *symTable, errs *[]string) TypeKind {
	keepsArray := st.keepsArray
	st.keepsArray = false
	if n == nil {
		return TypeVoid
	}
	outer := st.enter(n.Pos, errs)
	if n.Extension {
		st.extension++
	}
	t := exprType(n, st, errs)
	if st.constexprs {
		st.foldConstexprRead(n)
	}
	if n.Extension {
		st.extension--
	}
	if !keepsArray {
		st.checkRegisterArray(n, errs)
	}
	st.leave(outer, errs)
	if !isLvalueForm(n) { // a value has no qualifiers
		n.ReadOnly = false
		if n.CT != nil && n.CT.Kind != TypeIntArray {
			n.CT = unqualified(n.CT)
		}
	}
	return t
}

func exprType(n *Node, st *symTable, errs *[]string) TypeKind {
	switch n.Kind {
	case KindCondValue:
		return n.Type // set with its KindTernary

	case KindTypesCompatible:
		a, b := st.operandType(n.Children[0], errs), st.operandType(n.Children[1], errs)
		answer := 0
		if compatible(unqualified(a), unqualified(b)) { // without the top-level qualifiers
			answer = 1
		}
		*n = Node{Kind: KindNum, Val: answer, Type: TypeInt, Pos: n.Pos}
		return TypeInt

	case KindNum:
		if n.Type == TypeVoid {
			n.Type = TypeInt // built by the compiler, not by a literal token
		}
		return n.Type

	case KindFNum:
		if n.Type == TypeVoid {
			n.Type = TypeDouble
		}
		return n.Type

	case KindCharLit:
		n.Type = TypeInt // char literals are int-valued
		return TypeInt

	case KindStrLit:
		return n.Type // set by strLitNode

	case KindLabelAddr:
		// &&label (GCC computed goto) — address of a user label; type is void*.
		n.Type = TypePtr
		n.Pointee = leafCType(TypeVoid)
		return TypePtr

	case KindAddrOf:
		child := n.Children[0]
		st.lvalueOnly = child
		st.keepsArray = true
		if checkExpr(child, st, errs) == TypeFuncPtr && !st.isLvalue(child) && isLvalueForm(child) {
			// &f and f are equivalent for functions.
			n.Type = TypeFuncPtr
			n.Pointee = child.Pointee
			return TypeFuncPtr
		}
		st.checkAddressable(child, errs)
		if child.Kind == KindStrLit {
			return setType(n, ptrCType(strLitType(child.Name, strElem(child))))
		}
		return setType(n, ptrCType(typeOf(child)))

	case KindDeref:
		lvalueOnly := st.lvalueOnly == n
		t := checkExpr(n.Children[0], st, errs)
		if checkNullptrOperand(n.Children[0], "dereference", errs) {
			n.Type = TypeInt
			return TypeInt
		}
		if t == TypeFuncPtr {
			// Dereferencing a function pointer is a no-op in C: (*fnptr)(args) == fnptr(args).
			n.Type = TypeFuncPtr
			n.Pointee = n.Children[0].Pointee
			return TypeFuncPtr
		}
		if t != TypePtr && t != TypeCharPtr && t != TypeIntArray {
			// Allow deref on opaque types from struct field access or array subscripts —
			// the actual type may be a function pointer that semcheck can't track.
			child := n.Children[0]
			if child.Kind != KindFieldAccess && child.Kind != KindIndexExpr {
				*errs = append(*errs, "cannot dereference non-pointer")
			}
			n.Type = TypeInt
			return TypeInt
		}
		// The object is not accessed where only its address or its type is
		// asked for, in &*p and typeof(*p): the type may be incomplete there
		// (C11 6.5.3.2p3). An array of unknown size is used as a pointer to
		// its first element, and sizeof reports it.
		if to := typeOf(n.Children[0]).Pointee; to != nil && (lvalueOnly || to.Kind == TypeIntArray && to.Len < 0 && to.SizeVar == "") {
			return setType(n, to)
		}
		return setType(n, st.pointee(n.Children[0], errs))

	case KindVar:
		e := st.visible(n)
		if e == nil {
			// Not a variable — check if it's a function name used as a value (func ptr assignment).
			if fn := st.functionNamed(n, errs); fn != nil {
				n.Type, n.NamesFunc = TypeFuncPtr, true
				n.Pointee = &CType{Kind: TypeFuncPtr, IsFuncType: true, Fn: fn}
				return TypeFuncPtr
			}
			*errs = append(*errs, fmt.Sprintf("undefined variable '%s'", n.Name))
			n.Type = TypeInt
			return TypeInt
		}
		if e.isConst {
			n.Kind = KindNum
			n.Val = e.constVal
			n.Type = e.typ
			return n.Type
		}
		// The value of an object is not taken where only its address or its
		// type is asked for; elsewhere its type has to be complete, unless it
		// is an array, which is used as a pointer (C11 6.3.2.1p2).
		if (e.ct.Kind == TypeStruct || e.ct.Kind == TypeVoid) && st.lvalueOnly != n {
			if err := st.sized(e.ct); err != nil {
				*errs = append(*errs, fmt.Sprintf("'%s' has an incomplete type: %v", n.Name, err))
			}
		}
		return setType(n, e.ct)

	case KindArrayVar:
		// name[i]
		*n = Node{Kind: KindIndexExpr, Pos: n.Pos,
			Children: []*Node{{Kind: KindVar, Name: n.Name, Pos: n.Pos, BlockLinked: n.BlockLinked}, n.Children[0]}}
		st.keepsArray = true // the caller looks at the node when this returns
		return checkExpr(n, st, errs)

	case KindArray2D:
		// name[i][j]
		row := &Node{Kind: KindArrayVar, Name: n.Name, Pos: n.Pos, BlockLinked: n.BlockLinked, Children: n.Children[:1:1]}
		*n = Node{Kind: KindIndexExpr, Pos: n.Pos, Children: []*Node{row, n.Children[1]}}
		st.keepsArray = true
		return checkExpr(n, st, errs)

	case KindIndexExpr:
		// base[index], which is *(base + index); either operand may be the pointer.
		st.keepsArray = true
		checkExpr(n.Children[0], st, errs)
		st.keepsArray = true
		checkExpr(n.Children[1], st, errs)
		st.vectorIndex(n)
		isBase := func(c *Node) bool { return c.Type == TypeIntArray || c.Type == TypePtr || c.Type == TypeCharPtr }
		if !isBase(n.Children[0]) && isBase(n.Children[1]) {
			n.Children[0], n.Children[1] = n.Children[1], n.Children[0]
		}
		if base := n.Children[0]; !isBase(base) {
			if base.Kind == KindVar {
				*errs = append(*errs, fmt.Sprintf("'%s' is not an array or pointer", base.Name))
			} else {
				*errs = append(*errs, "subscripted value is not an array or pointer")
			}
			n.Type = TypeInt
			return TypeInt
		}
		checkInteger(n.Children[1], "array subscript", errs)
		if base := n.Children[0]; base.Type == TypeIntArray && st.registerVar(base) != "" {
			st.report(errs, ifPedantic, "ISO C forbids subscripting 'register' array")
		}
		return setType(n, st.stride(n.Children[0], "arithmetic", errs))

	case KindAssign:
		rhs := n.Children[1]
		rhsType := checkExpr(rhs, st, errs)
		lhsType := checkExpr(n.Children[0], st, errs)
		rhs = st.convertComplex(&n.Children[1], typeOf(n.Children[0]), "assignment", errs)
		rhsType = rhs.Type
		st.checkStore(n.Children[0], "assignment", errs)
		if lhsType == TypeStruct && rhsType != TypeStruct {
			*errs = append(*errs, "assignment of a non-struct value to a struct")
		}
		st.intoBits = n.Children[0].BitWidth
		st.checkConversion(typeOf(n.Children[0]), rhs, "assignment", errs)
		// Assignment expression has the type of the LHS (C standard).
		// Propagate pointer metadata so callers (e.g. f(a = b)) see the correct pointee.
		n.sameBits(n.Children[0])
		return setType(n, typeOf(n.Children[0]))

	case KindCompoundAssign:
		lt := checkExpr(n.Children[0], st, errs)
		st.checkStore(n.Children[0], "assignment", errs)
		if n.Children[1] != nil {
			checkExpr(n.Children[1], st, errs)
			if isArithCT(typeOf(n.Children[0])) && (st.inFloat(lt) || st.inFloat(n.Children[1].Type)) {
				st.widenRight(n)
			}
			if !st.nullptrOperands(n.Op, n.Children[0], n.Children[1], errs) {
				checkOperands(n.Op, n.Children[0], n.Children[1], errs)
				st.warnDivision(n.Op, n.Children[1])
				st.warnShift(n.Op, n.Children[0], n.Children[1])
				st.complexBinOp(n, errs)
			}
		}
		if isPtrType(lt) {
			st.stride(n.Children[0], "arithmetic", errs)
		}
		n.sameBits(n.Children[0])
		return setType(n, typeOf(n.Children[0])) // result type matches lhs

	case KindPostInc, KindPostDec, KindPreInc, KindPreDec:
		if isPtrType(checkExpr(n.Children[0], st, errs)) {
			st.stride(n.Children[0], "arithmetic", errs)
		}
		n.sameBits(n.Children[0])
		what := "increment"
		if n.Kind == KindPostDec || n.Kind == KindPreDec {
			what = "decrement"
		}
		st.checkStore(n.Children[0], what, errs)
		return setType(n, typeOf(n.Children[0]))

	case KindLogAnd, KindLogOr:
		checkCond(n.Children[0], st, errs)
		st.checkArm(n.Children[1], n.Children[0], n.Kind == KindLogAnd, errs)
		n.Type = TypeInt
		return TypeInt

	case KindCommaExpr:
		discarded := st.discarded == n
		if n.Quiet {
			st.unevaluatedExpr(n.Children[0], errs)
		} else {
			st.checkDiscarded(n, 0, errs)
		}
		if discarded {
			st.checkDiscarded(n, 1, errs)
		} else {
			checkExpr(n.Children[1], st, errs)
		}
		if t := n.Children[1].Type; hasExcess(n.Children[1]) {
			unrounded(n.Children[1])
			return st.excessResult(n, t)
		}
		n.sameBits(n.Children[1])
		return setType(n, decay(typeOf(n.Children[1])))

	case KindTernary:
		checkCond(n.Children[0], st, errs)
		then, els := n.Children[1], n.Children[2]
		if then.Kind == KindCondValue {
			// x ?: y has the type of x ? x : y.
			setType(then, decay(typeOf(n.Children[0])))
			then.sameBits(n.Children[0])
			then = n.Children[0]
		} else {
			st.checkArm(then, n.Children[0], true, errs)
		}
		st.checkArm(els, n.Children[0], false, errs)
		thenType, elseType := then.Type, els.Type
		thenCT, elseCT := decay(typeOf(then)), decay(typeOf(els))
		if ct := st.complexTernary(n, errs); ct != nil {
			return setType(n, ct)
		}
		switch {
		case thenType == TypeVoid || elseType == TypeVoid:
			if thenType != elseType {
				st.report(errs, ifPedantic, "ISO C forbids conditional expr with only one void side")
			}
			n.Type = TypeVoid
		case isPtrType(thenCT.Kind) || isPtrType(elseCT.Kind):
			if !st.nullptrOperands("?:", then, els, errs) {
				st.checkPointerOperands("?:", then, els, errs)
			}
			// C11 §6.5.15p6: a null pointer constant takes the type of the
			// other arm, and void* absorbs any object pointer type.
			useElse := !isPtrType(thenCT.Kind) || st.isNullPointerConst(then) && isPtrType(elseCT.Kind) ||
				isPtrType(elseCT.Kind) && ctypeIsVoidPtr(elseCT.Pointee) && !st.isNullPointerConst(els)
			if isNullptrT(thenCT) != isNullptrT(elseCT) {
				useElse = isNullptrT(thenCT)
			}
			ct, other := thenCT, elseCT
			if useElse {
				ct, other = elseCT, thenCT
			}
			// The result points to the composite of the types that the arms
			// point to, with the qualifiers of both.
			if ct.Pointee != nil && other.Pointee != nil {
				quals := elemQuals(ct.Pointee) | targetQuals(other.Pointee, ct.Pointee)
				if compatible(unqualified(ct.Pointee), unqualified(other.Pointee)) {
					ct = compositeType(ct, other)
				}
				if ct.Kind == TypePtr {
					ct = ptrCType(qualified(ct.Pointee, quals))
				}
			}
			return setType(n, ct)
		case thenType == TypeStruct && elseType == TypeStruct:
			if then.StructTag != els.StructTag {
				*errs = append(*errs, "operands of ?: are different struct types")
			}
			return setType(n, thenCT)
		default:
			n.setArithType(commonType(promoted(then), promoted(els)))
			if t := n.Type; (hasExcess(then) || hasExcess(els)) && st.widen(then, els) && isHalf(t) {
				return st.excessResult(n, t)
			}
		}
		return n.Type

	case KindBinOp:
		checkExpr(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		if st.nullptrOperands(n.Op, n.Children[0], n.Children[1], errs) {
			n.Type = TypeInt
			return n.Type
		}
		checkOperands(n.Op, n.Children[0], n.Children[1], errs)
		st.warnDivision(n.Op, n.Children[1])
		st.warnShift(n.Op, n.Children[0], n.Children[1])
		st.warnOverflow(n)
		if ct := st.complexBinOp(n, errs); ct != nil {
			return setType(n, ct)
		}
		lCT, rCT := decay(typeOf(n.Children[0])), decay(typeOf(n.Children[1]))
		lt, rt := lCT.Kind, rCT.Kind
		// Comparison operators always yield int (0 or 1); the operand types
		// determine signed vs unsigned comparison in irgen via Children[0].Type.
		switch n.Op {
		case "<", "<=", ">", ">=", "==", "!=":
			if isPtrType(lt) || isPtrType(rt) {
				st.checkPointerOperands(n.Op, n.Children[0], n.Children[1], errs)
			}
			st.widen(n.Children[0], n.Children[1])
			n.Type = TypeInt
		default:
			// Pointer arithmetic: pointer ± integer → same pointer type (preserve Pointee).
			if isPtrType(lt) && !isPtrType(rt) && (n.Op == "+" || n.Op == "-") {
				st.stride(n.Children[0], "arithmetic", errs)
				return setType(n, lCT)
			} else if isPtrType(rt) && !isPtrType(lt) && n.Op == "+" {
				st.stride(n.Children[1], "arithmetic", errs)
				return setType(n, rCT)
			} else if isPtrType(lt) && isPtrType(rt) && n.Op == "-" {
				st.stride(n.Children[0], "subtraction", errs)
				st.checkPointerOperands(n.Op, n.Children[0], n.Children[1], errs)
				n.Type = TypeLong // ptrdiff_t
			} else {
				t := binOpType(n.Op, n.Children[0], n.Children[1])
				if st.widen(n.Children[0], n.Children[1]) && isHalf(t.kind) {
					return st.excessResult(n, t.kind)
				}
				n.setArithType(t)
			}
		}
		return n.Type

	case KindUnary:
		checkExpr(n.Children[0], st, errs)
		if t, done := st.complexUnary(n, errs); done {
			return t
		}
		checkUnary(n.Op, n.Children[0], errs)
		st.warnOverflow(n)
		if t := n.Children[0].Type; hasExcess(n.Children[0]) {
			if unrounded(n.Children[0]); n.Op != "!" {
				return st.excessResult(n, t)
			}
		}
		if n.Op == "!" {
			n.Type = TypeInt // logical-not always yields int
		} else {
			n.setArithType(promoted(n.Children[0]))
		}
		return n.Type

	case KindFieldAccess:
		checkExpr(n.Children[0], st, errs)
		base := n.Children[0]
		baseCT := typeOf(base)
		checkMemberOperand(n.Op, baseCT, errs)
		if baseCT.Kind == TypePtr || baseCT.Kind == TypeIntArray {
			baseCT = baseCT.Pointee
		}
		baseTag := ctypeStructTag(baseCT)
		if baseTag == "" {
			*errs = append(*errs, fmt.Sprintf("field access on non-struct expression"))
			n.Type = TypeInt
			return TypeInt
		}
		sd := st.structDefs[baseTag]
		if sd == nil {
			*errs = append(*errs, fmt.Sprintf("unknown struct '%s'", writtenTag(baseTag)))
			n.Type = TypeInt
			return TypeInt
		}
		f := sd.FindFieldDeep(n.Name, st.structDefs)
		if f == nil {
			*errs = append(*errs, fmt.Sprintf("struct '%s' has no field '%s'", writtenTag(baseTag), n.Name))
			n.Type = TypeInt
			return TypeInt
		}
		n.BitWidth = f.BitWidth
		ct := fieldCType(f)
		if baseCT.Atomic {
			// Undefined in C; gcc warns and reads the member as if nothing else did.
			*errs = append(*errs, fmt.Sprintf("accessing a member '%s' of an atomic structure", n.Name))
		}
		if baseCT.quals() != 0 {
			ct = qualified(ct, baseCT.quals()&^(qualRestrict|qualAtomic))
		}
		return setType(n, ct)

	case KindSizeof:
		resolveTypeof(n, st, errs)
		if n.Kind == KindNum {
			return n.Type // of a function type
		}
		var ct *CType
		if len(n.Children) > 0 {
			child := n.Children[0]
			if child.Kind == KindStrLit {
				ct = strLitType(child.Name, strElem(child))
			} else {
				st.keepsArray = true
				st.unconverted = child
				if child.Kind == KindVar {
					st.lvalueOnly = child // its size is asked for, not its value
				}
				st.unevaluatedExpr(child, errs)
				st.checkUnevaluated(child, errs)
				st.warnSizeofParam(child)
				checkNotBitField(child, "sizeof", errs)
				ct = typeOf(child)
				if st.unsizedOperand("sizeof", child, errs) {
					*n = Node{Kind: KindNum, Val: 1, Type: TypeUnsignedLong, Pos: n.Pos}
					return n.Type
				}
			}
		} else {
			ct = typeOf(n)
		}
		if name := sizeVarOf(ct, st.structDefs); name != "" {
			size := &Node{Kind: KindVar, Name: name, Pos: n.Pos}
			if len(n.Children) > 0 && n.Children[0].Kind != KindVar {
				// An operand of variable length array type is evaluated
				// (C11 6.5.3.4p2): "sizeof(*(char (*)[f()])p)" calls f, and
				// the cast sets the size that is asked for. The operand is
				// checked; an array is no value, so nothing is loaded.
				*n = Node{Kind: KindCommaExpr, Pos: n.Pos, Children: []*Node{n.Children[0], size}}
				checkExpr(size, st, errs)
				return setType(n, typeOf(size))
			}
			*n = *size
			return checkExpr(n, st, errs)
		}
		size, _, err := layoutOf(ct, st.structDefs)
		if err != nil {
			*errs = append(*errs, fmt.Sprintf("sizeof: %v", err))
		}
		// Fold to integer literal — irgen never sees KindSizeof.
		*n = Node{Kind: KindNum, Val: size, Type: TypeUnsignedLong, Pos: n.Pos} // size_t
		return n.Type

	case KindAlignof:
		fromTypeof := n.TypeofExpr != nil
		resolveTypeof(n, st, errs)
		if n.Kind == KindNum {
			return n.Type // of a function type
		}
		var ct *CType
		var object *Node
		if len(n.Children) > 0 {
			child := n.Children[0]
			object = child
			st.keepsArray = true
			st.unconverted = child
			if namedObject(child).Kind == KindVar {
				st.lvalueOnly = child
			}
			st.unevaluatedExpr(child, errs)
			object = namedObject(child)
			st.checkUnevaluated(child, errs)
			checkNotBitField(child, "_Alignof", errs)
			ct = typeOf(child)
			if child.Kind == KindStrLit {
				ct = strLitType(child.Name, strElem(child)) // an array, not the pointer it becomes
			}
			if st.unsizedOperand("_Alignof", child, errs) {
				align := funcAlign
				f := child
				for f.Kind == KindDeref {
					f = f.Children[0] // "*f" is the function f again
				}
				if isFuncName(f, st) {
					align = st.alignHere(f.Name)
				}
				*n = Node{Kind: KindNum, Val: align, Type: TypeUnsignedLong, Pos: n.Pos}
				return n.Type
			}
		} else {
			ct = typeOf(n)
		}
		// An array of unknown size has an alignment only as a declared
		// object. (A type name without typeof was checked when parsed.)
		if ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == "" &&
			(object == nil && fromTypeof || object != nil && object.Kind == KindDeref) {
			*errs = append(*errs, "_Alignof of an incomplete type: the array size is missing")
		}
		for ct.Kind == TypeIntArray && ct.Align == 0 {
			ct = ct.Pointee
		}
		_, align, err := layoutOf(ct, st.structDefs)
		if isRunTime(err) {
			err = nil
		}
		if err != nil && object != nil && object.Kind == KindVar && ct.Kind != TypeIntArray {
			// As in gcc, a declared object has an alignment before its type is
			// complete: 1, or for an enum that of unsigned int, which the
			// alignment that its declarations ask for may raise.
			align, err = 1, nil
			if ct.Kind == TypeVoid {
				_, align, _ = layoutOf(leafCType(TypeUnsignedInt), st.structDefs)
			}
		}
		if err != nil {
			*errs = append(*errs, fmt.Sprintf("_Alignof: %v", err))
		}
		if object != nil {
			align = st.objectAlign(object, align)
		}
		*n = Node{Kind: KindNum, Val: align, Type: TypeUnsignedLong, Pos: n.Pos} // size_t
		return n.Type

	case KindGeneric:
		if len(n.Children) == 0 {
			return TypeInt
		}
		st.lvalueOnly = n.Children[0] // its type is asked for, not its value
		st.unevaluatedExpr(n.Children[0], errs)
		st.checkUnevaluated(n.Children[0], errs)
		matched := st.selectGeneric(n, errs)
		// The associations that are not selected are expressions all the same.
		for _, assoc := range n.Children[1:] {
			if other := assoc.Children[0]; other != matched {
				checkExpr(other, st, errs)
				st.checkUnevaluated(other, errs)
			}
		}
		if matched == nil {
			return TypeInt
		}
		matchedType := checkExpr(matched, st, errs)
		*n = *matched
		return matchedType

	case KindVAArg:
		// va_arg(ap, type): the result type is recorded by the grammar.
		resolveTypeof(n, st, errs)
		checkExpr(n.Children[0], st, errs)
		checkVAArg(n.Children[0], errs)
		return n.Type

	case KindCast:
		if n.Op == offsetofOp {
			return st.checkOffsetof(n, errs)
		}
		// (type)expr — target type already set by the grammar action.
		resolveTypeof(n, st, errs)
		if n.Type == TypeVoid {
			st.checkDiscarded(n, 0, errs)
		} else if said, werror := len(st.warnings), st.werror; n.Quiet {
			checkExpr(n.Children[0], st, errs)
			st.warnings, st.werror = st.warnings[:said], werror
		} else {
			checkExpr(n.Children[0], st, errs)
		}
		unrounded(n.Children[0])
		if n.Op == arraySizeOp {
			checkInteger(n.Children[0], "size of array", errs)
		}
		if st.unionCast(n, errs) {
			return n.Type
		}
		if n.Op != splatOp {
			st.checkCast(n.Children[0], typeOf(n), errs)
		}
		return setType(n, typeOf(n))

	case KindCompoundLit:
		// (Type){ init_list } — type already annotated by grammar action. Its
		// type name may hold typeof(expression), as a cast's may.
		resolveTypeof(n, st, errs)
		if n.Init == nil && len(n.Children) > 0 {
			st.constexprs = st.constexprs || n.Constexpr
			n.Init = planInit(n, n.Children[0], n.IsStatic || n.Constexpr, st, errs)
		}
		return n.Type

	case KindStmtExpr:
		// ({ local_decls... stmts... }) — GCC statement expression.
		if st.locals == nil {
			*errs = append(*errs, stmtExprAtFileScope)
			return TypeVoid
		}
		fn := st.currentFunc
		defer st.endBlock(len(st.implicit.open))
		// Check the body in order, noting the type of the last expression.
		discarded := st.discarded == n
		last := leafCType(TypeVoid)
		for i, child := range n.Children {
			if child.Kind == KindExprStmt && len(child.Children) > 0 {
				if discarded || i < len(n.Children)-1 {
					st.checkDiscarded(child, 0, errs)
				} else {
					checkExpr(child.Children[0], st, errs)
				}
				last = decay(typeOf(child.Children[0]))
				n.sameBits(child.Children[0])
			} else if fn != nil {
				checkStmt(child, st, fn, errs)
			}
		}
		return setType(n, last)

	case KindCall:
		if foldFPBuiltin(n, errs) {
			return n.Type
		}
		// The callee names an object and not a function: it is called through
		// the pointer to a function that it holds, also when that is declared
		// with a function typedef ("cmp_t *cmp").
		if e := st.lookup(n.Name); e != nil { // not st.visible: gcc calls it as declared in a block that has ended
			n.Kind = KindFuncPtrCall
			for _, arg := range n.Children {
				checkExpr(arg, st, errs)
			}
			fn := signatureOf(e.typ, e.ct.Pointee)
			if fn == nil {
				*errs = append(*errs, fmt.Sprintf("called object %s is not a function or function pointer", sourceName(n.Name)))
			}
			st.checkCall(n, sourceName(n.Name), fn, nil, errs)
			return st.setCallType(n, fn, errs)
		}
		if strings.HasPrefix(n.Name, builtinPrefix) {
			if t, done := st.checkBuiltin(n, errs); done {
				return t
			}
		}
		if b := st.atomicBuiltin(n.Name); b != nil {
			return st.checkAtomic(n, b, errs)
		}
		sig := st.funcs[n.Name]
		if f := st.intrinsic(n.Name); f != nil && sig == nil {
			for _, arg := range n.Children {
				checkExpr(arg, st, errs)
			}
			return st.checkIntrinsic(n, f, errs)
		}
		if sig == nil {
			sig = st.implicitFunc(n, errs)
		}
		shown := sourceName(n.Name)
		called, declared := n.Name, sig
		if st.miscountsBuiltin(n, sig) {
			// A call of the function, whatever it is.
		} else if b := st.inlineBuiltin(n.Name, sig); b != nil {
			n.CalledAs, n.Name = n.Name, b.Name // an operation, not a call: absbuiltin.go
			if sig.typ == nil || compatibleFuncs(sig.typ, b.typ) {
				sig = b
			}
		}
		for _, arg := range n.Children {
			checkExpr(arg, st, errs)
		}
		st.checkCall(n, shown, sig.funcType(), sig, errs)
		st.checkWideFormat(n, sig)
		switch n.Name {
		case "__builtin_va_start", "__builtin_va_end", "__builtin_va_copy":
			checkVABuiltin(n, st, errs)
		}
		return st.setCallType(n, st.calleeUnused(called, declared, sig.funcType()), errs)

	case KindIndirectCall:
		// Children[0] is the callee expression; rest are arguments.
		callee := n.Children[0]
		checkExpr(callee, st, errs)
		for _, arg := range n.Children[1:] {
			checkExpr(arg, st, errs)
		}
		fn := signatureOf(callee.Type, callee.Pointee)
		if fn == nil {
			*errs = append(*errs, "called object is not a function or function pointer")
		}
		st.checkCall(n, calleeName(callee), fn, nil, errs)
		return st.setCallType(n, fn, errs)
	}
	return TypeVoid
}

const stmtExprAtFileScope = "statement expression not allowed at file scope"

// resolveTypeof replaces typeof(expr) in the type of a declaration or cast node
// by the type of expr. Declaring something with the type of a function
// ("extern __typeof(f) g;") declares a function, so such a node becomes an
// extern KindFunDecl.
func resolveTypeof(n *Node, st *symTable, errs *[]string) {
	expr := n.TypeofExpr
	if expr == nil {
		return
	}
	n.TypeofExpr = nil
	if !n.AutoType {
		st.lvalueOnly = expr
		st.keepsArray = true
		st.unconverted = expr
	}
	// Not evaluated: for __auto_type this is a copy of the initializer.
	st.unevaluatedExpr(expr, errs)
	if n.AutoType {
		// The type of the initializer's value: arrays and functions as
		// pointers, without the qualifiers of an lvalue.
		t := st.addressType(expr, unqualified(decay(typeOf(expr))))
		switch {
		case expr.BitWidth > 0 && !n.Infers:
			*errs = append(*errs, "'__auto_type' used with a bit-field initializer")
		case t.Kind == TypeVoid:
			*errs = append(*errs, fmt.Sprintf("variable '%s' declared void", n.Name))
			t = leafCType(TypeInt)
		}
		q := typeOf(n).quals()
		if q&qualRestrict != 0 && !isPtrType(t.Kind) {
			*errs = append(*errs, "invalid use of 'restrict'")
			q &^= qualRestrict
		}
		setDeclType(n, qualified(t, q))
		return
	}
	st.checkUnevaluated(expr, errs)
	if expr.Kind == KindFieldAccess && expr.BitWidth != 0 {
		// A bit-field has no type that an object could be declared with.
		*errs = append(*errs, "'typeof' applied to a bit-field")
	}
	isFunc := st.designatesFunction(expr) && expr.Pointee != nil && expr.Pointee.Fn != nil
	if n.Type == TypeTypeof && n.Kind == KindVarDecl && isFunc {
		fn := *expr.Pointee.Fn
		fn.Nodiscard = nil // of that function, not of its type
		n.Kind, n.IsExtern = KindFunDecl, true
		n.Type, n.StructTag, n.Pointee, n.Fn = fn.Ret.Kind, fn.Ret.Tag, fn.Ret.Pointee, &fn
		n.Children, n.NoProto = fn.paramNodes(), fn.NoProto
		return
	}
	if n.Type == TypeTypeof && isFunc {
		// The type name is "typeof(f)": written out, the parser reports it.
		switch n.Kind {
		case KindCompoundLit:
			st.errorAt(n, errs, "compound literal has function type")
		case KindCast:
			st.errorAt(n, errs, "cast specifies a function type")
		case KindSizeof, KindAlignof:
			op, size := "sizeof", 1
			if n.Kind == KindAlignof {
				op, size = "_Alignof", funcAlign
			}
			st.report(errs, ifPedantic, "invalid application of '%s' to a function type", op)
			*n = Node{Kind: KindNum, Val: size, Type: TypeUnsignedLong, Pos: n.Pos}
			return
		}
	}
	t := typeOf(expr)
	if !isFunc {
		t = st.addressType(expr, t)
	}
	if isStrLit(expr) {
		t = strLitType(expr.Name, strElem(expr)) // an array, not the pointer it becomes
	}
	if expr.Unqual {
		t = typeofUnqual(t)
	}
	elem := typeOf(n)
	for elem.Kind == TypeIntArray && elem.Pointee != nil {
		elem = elem.Pointee
	}
	switch {
	case !isFunc || n.Type == TypeTypeof:
	case elem.Kind == TypeTypeof:
		st.errorAt(n, errs, "%s declared as array of functions", arrayOfWhat(n))
	default:
		t = st.addressType(expr, expr.Pointee) // "typeof(f) *p" points to the function type itself
	}
	setDeclType(n, substTypeof(typeOf(n), t))
	if ct := typeOf(n); ct.Kind == TypeIntArray && ct.Len < 0 && ct.SizeVar == "" && (n.Kind == KindVarDecl || n.Kind == KindCompoundLit) {
		n.Unbound = true // as if written "T a[]": an initializer tells the bound
	}
}

// checkWritable reports a store, described by what, into the read-only lvalue n.
func (st *symTable) checkWritable(n *Node, what string, errs *[]string) {
	// A part of a complex object has no qualifiers of its own; the object's
	// decide. gcc 13 only warns here, "assignment of read-only location
	// '__real__ z'", and stores; a store into a const object is an error in
	// gaston wherever it is seen, "*&__real__ z = 1" included, which gcc
	// folds; through a pointer that &__real__ z was stored in, nobody sees it.
	part := n
	for part.Kind == KindDeref && part.Children[0].Kind == KindAddrOf {
		part = part.Children[0].Children[0]
	}
	if z := complexPartOf(part); z != nil && isLvalueForm(part) && z.ReadOnly {
		*errs = append(*errs, what+" of read-only location")
		return
	}
	if !isLvalueForm(n) || !n.ReadOnly && !st.hasConstMember(typeOf(n)) {
		return
	}
	target := "read-only location"
	switch n.Kind {
	case KindVar:
		kind := "variable"
		if e := st.lookup(n.Name); e != nil && e.isParam {
			kind = "parameter"
		}
		name, _, _ := strings.Cut(n.Name, ".") // block scope renames a hidden name to "name.N"
		target = fmt.Sprintf("read-only %s '%s'", kind, name)
	case KindFieldAccess:
		target = fmt.Sprintf("read-only member '%s'", n.Name)
		base := typeOf(n.Children[0])
		if n.Op == "->" {
			base = decay(base).Pointee
		}
		if base.Const {
			target = fmt.Sprintf("member '%s' in read-only object", n.Name)
		}
	}
	*errs = append(*errs, what+" of "+target)
}

// hasConstMember reports whether ct is a struct or union with a const member,
// at any depth. Such an object cannot be assigned as a whole.
func (st *symTable) hasConstMember(ct *CType) bool {
	if ct == nil || ct.Kind != TypeStruct {
		return false
	}
	sd := st.structDefs[ct.Tag]
	if sd == nil {
		return false
	}
	for i := range sd.Fields {
		f := stripArrays(fieldCType(&sd.Fields[i]))
		if f.Const || st.hasConstMember(f) {
			return true
		}
	}
	return false
}

// substTypeof returns ct with its TypeTypeof leaf replaced by t.
func substTypeof(ct, t *CType) *CType {
	if ct == nil {
		return nil
	}
	var found *CType
	if ct.Kind == TypeTypeof {
		found = qualified(t, ct.quals())
	} else {
		c := *ct
		c.Pointee, c.named = substTypeof(ct.Pointee, t), nil
		found = &c
	}
	if name := ct.named; name != nil {
		return name.named(found, ct.quals()&^name.of.quals()&^t.quals())
	}
	return found
}

// arrayOfWhat names what n declares, for the message of an array that it
// cannot be.
func arrayOfWhat(n *Node) string {
	if n.Kind == KindVarDecl || n.Kind == KindParam {
		return sourceName(n.Name)
	}
	return "type name"
}

// isFuncName reports whether n names a function (not a variable).
func isFuncName(n *Node, st *symTable) bool {
	return n.Kind == KindVar && st.lookup(n.Name) == nil && st.funcs[n.Name] != nil
}

// setCallType records the callee's signature on a call node and gives the node
// the callee's return type. fn is nil when the callee's type is unknown; the
// result is then typed long, so that no bits of the returned register are lost.
func (st *symTable) setCallType(n *Node, fn *FuncType, errs *[]string) TypeKind {
	n.Callee = fn
	if fn == nil {
		n.Type = TypeLong
		return n.Type
	}
	if fn.Ret.Kind == TypeStruct || fn.Ret.Kind == TypeVoid {
		if err := st.sized(fn.Ret); err != nil {
			*errs = append(*errs, fmt.Sprintf("result of a function call: %v", err))
		}
	}
	for i, p := range fn.Params {
		if p.Kind == TypeVoid && p.Enum != "" {
			*errs = append(*errs, fmt.Sprintf("type of formal parameter %d is incomplete", i+1))
		}
	}
	return setType(n, fn.Ret)
}
