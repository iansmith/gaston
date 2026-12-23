package main

import (
	"fmt"
	"strings"
)

// FuncSig holds the type signature of a declared function.
type FuncSig struct {
	Name            string
	ReturnType      TypeKind
	ReturnPointee   *CType // non-nil when ReturnType == TypePtr
	ReturnStructTag string // non-empty when ReturnType == TypeStruct: the struct type name
	Params          []TypeKind
	ParamPointees   []*CType // per-param pointee CType (nil for non-pointer params); len == len(Params)
	ParamStructTags []string // per-param struct tag ("" for non-struct params)
	NoProto         bool     // implicitly declared or f(): parameter types unknown
	IsExtern        bool     // true for extern function declarations (no body)
	InlineOnly      bool     // see funcLinkage
	IsStatic        bool     // true for static (file-scope) or static-inline functions
	IsVariadic      bool     // true for variadic functions (last param is "...")
}

// symTable is a two-level symbol table: globals + per-function locals.
type symTable struct {
	globals     map[string]*symEntry
	locals      map[string]*symEntry // nil when not inside a function
	funcs       map[string]*FuncSig
	structDefs  map[string]*StructDef // registered struct types
	currentFunc *Node                 // set during checkFunDecl; used by KindStmtExpr to check return stmts
	noAddrs     bool                  // evalConst treats addresses as not constant (checkCond)
}

type symEntry struct {
	name          string
	typ           TypeKind
	ct            *CType // full type
	isParam       bool
	isGlobal      bool
	isExtern      bool // true for extern forward declarations (may be overridden by a definition)
	isDefined     bool // true for a global that a declaration so far has initialized
	isConst       bool
	isThread      bool // thread-local: the address is not a constant
	constVal      int
}

// charPtee is the canonical CType for a char pointee (shared singleton).
var charPtee = leafCType(TypeChar)

// normalizePtrType converts TypeCharPtr to (TypePtr, charPtee) so that legacy
// string-literal char* nodes are interchangeable with TypePtr+TypeChar pointee
// variables in type-compatibility checks. TypeIntArray decays to (TypePtr, ptee)
// where ptee describes the element. All other types pass through unchanged.
func normalizePtrType(t TypeKind, ptee *CType) (TypeKind, *CType) {
	if t == TypeCharPtr {
		return TypePtr, charPtee
	}
	return t, ptee
}

func newSymTable() *symTable {
	voidPtee := leafCType(TypeVoid) // pointee for void*
	st := &symTable{
		globals:    make(map[string]*symEntry),
		funcs:      make(map[string]*FuncSig),
		structDefs: make(map[string]*StructDef),
	}
	// Standard C library functions — provided by libgastonc.a at link time.
	st.funcs["input"] = &FuncSig{Name: "input", ReturnType: TypeInt, IsExtern: true}
	st.funcs["output"] = &FuncSig{Name: "output", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeLong}, ParamPointees: []*CType{nil}}
	st.funcs["print_char"] = &FuncSig{Name: "print_char", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeInt}, ParamPointees: []*CType{nil}}
	st.funcs["print_string"] = &FuncSig{Name: "print_string", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeCharPtr}, ParamPointees: []*CType{nil}}
	st.funcs["malloc"] = &FuncSig{Name: "malloc", ReturnType: TypePtr,
		ReturnPointee: voidPtee, IsExtern: true,
		Params: []TypeKind{TypeUnsignedLong}, ParamPointees: []*CType{nil}}
	st.funcs["free"] = &FuncSig{Name: "free", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypePtr}, ParamPointees: []*CType{voidPtee}}
	st.funcs["realloc"] = &FuncSig{Name: "realloc", ReturnType: TypePtr,
		ReturnPointee: voidPtee, IsExtern: true,
		Params: []TypeKind{TypePtr, TypeUnsignedLong}, ParamPointees: []*CType{voidPtee, nil}}
	st.funcs["calloc"] = &FuncSig{Name: "calloc", ReturnType: TypePtr,
		ReturnPointee: voidPtee, IsExtern: true,
		Params: []TypeKind{TypeUnsignedLong, TypeUnsignedLong}, ParamPointees: []*CType{nil, nil}}
	st.funcs["print_double"] = &FuncSig{Name: "print_double", ReturnType: TypeVoid, IsExtern: true,
		Params: []TypeKind{TypeDouble}, ParamPointees: []*CType{nil}}
	st.funcs["fflush"] = &FuncSig{Name: "fflush", ReturnType: TypeInt, IsExtern: true,
		Params: []TypeKind{TypePtr}, ParamPointees: []*CType{voidPtee}}
	for _, name := range []string{"__builtin_va_start", "__builtin_va_end", "__builtin_va_copy"} {
		st.funcs[name] = &FuncSig{Name: name, ReturnType: TypeVoid, IsExtern: true, IsVariadic: true}
	}
	declareQuietCompares(st.funcs)
	st.structDefs[vaListTag] = vaListDef()
	for name, t := range map[string]TypeKind{
		"__builtin_fma": TypeDouble, "__builtin_fmaf": TypeFloat, "__builtin_fmal": longDoubleCType().Kind,
	} {
		st.funcs[name] = &FuncSig{Name: name, ReturnType: t, IsExtern: true,
			Params: []TypeKind{t, t, t}, ParamPointees: []*CType{nil, nil, nil}}
	}
	// Compiler built-in: returns a pointer to the first unnamed integer argument.
	st.funcs["__va_start"] = &FuncSig{Name: "__va_start", ReturnType: TypePtr,
		ReturnPointee: leafCType(TypeLong)}
	// __builtin_expect(expr, hint) — returns expr; used for branch prediction hints.
	st.funcs["__builtin_expect"] = &FuncSig{Name: "__builtin_expect", ReturnType: TypeLong,
		Params: []TypeKind{TypeLong, TypeLong}, ParamPointees: []*CType{nil, nil}}
	// __builtin_signbit family — takes a floating-point arg, returns int.
	// Marked IsExtern so libc can provide actual implementations.
	for _, name := range []string{
		"__builtin_signbit", "__builtin_signbitf", "__builtin_signbitl",
	} {
		st.funcs[name] = &FuncSig{
			Name:          name,
			IsExtern:      true,
			ReturnType:    TypeInt,
			Params:        []TypeKind{TypeDouble},
			ParamPointees: []*CType{nil},
		}
	}
	// __builtin_isnan / __builtin_isinf — floating-point classification,
	// return int. Handled natively by irgen (no libc call).
	for _, name := range []string{"__builtin_isnan", "__builtin_isinf"} {
		st.funcs[name] = &FuncSig{
			Name:          name,
			ReturnType:    TypeInt,
			Params:        []TypeKind{TypeDouble},
			ParamPointees: []*CType{nil},
		}
	}
	// __builtin_copysign(mag, sign) — returns a DOUBLE; without this
	// registration the call was typed int and no FP conversions were emitted
	// anywhere downstream (GAST-4).
	st.funcs["__builtin_copysign"] = &FuncSig{
		Name:          "__builtin_copysign",
		ReturnType:    TypeDouble,
		Params:        []TypeKind{TypeDouble, TypeDouble},
		ParamPointees: []*CType{nil, nil},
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
	for _, name := range []string{"alloca", "__builtin_alloca"} {
		st.funcs[name] = &FuncSig{Name: name, ReturnType: TypePtr,
			ReturnPointee: leafCType(TypeVoid),
			Params:        []TypeKind{TypeUnsignedLong}, ParamPointees: []*CType{nil}}
	}
	// __builtin_{add,sub,mul}_overflow(a, b, p) take any integer types.
	for _, name := range []string{
		"__builtin_add_overflow", "__builtin_sub_overflow", "__builtin_mul_overflow",
	} {
		st.funcs[name] = &FuncSig{
			Name:          name,
			ReturnType:    TypeInt,
			Params:        []TypeKind{TypeLong, TypeLong, TypePtr},
			ParamPointees: []*CType{nil, nil, voidPtee},
		}
	}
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
		paramType := TypeUnsignedInt
		if strings.HasSuffix(name, "ll") || strings.HasSuffix(name, "l") {
			paramType = TypeUnsignedLong
		}
		st.funcs[name] = &FuncSig{
			Name:          name,
			ReturnType:    TypeInt,
			Params:        []TypeKind{paramType},
			ParamPointees: []*CType{nil},
		}
	}
	registerBuiltins(st)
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
	hasInit := len(n.Children) > 0
	ct := typeOf(n)
	defined := hasInit && !n.IsExtern
	if existing, ok := st.globals[n.Name]; ok {
		if existing.isConst || existing.isDefined && defined {
			return fmt.Errorf("redeclaration of global '%s'", n.Name)
		}
		// Any number of declarations and tentative definitions may accompany the definition.
		defined = defined || existing.isDefined
		if existing.typ == TypeIntArray && ct.Kind == TypeIntArray && ct.Len < 0 {
			ct = existing.ct // keep the bound that an earlier declaration gave
		}
	}
	e := &symEntry{name: n.Name, typ: n.Type, isGlobal: true, isExtern: n.IsExtern,
		isDefined: defined, isThread: n.IsThread,
		ct:        ct}
	st.globals[n.Name] = e
	return nil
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
	if _, ok := st.locals[n.Name]; ok {
		// Allow re-declaration in inner blocks (C99 block scope); just update the entry.
	}
	e := &symEntry{name: n.Name, typ: n.Type, isParam: isParam,
		ct: typeOf(n)}
	st.locals[n.Name] = e
	return nil
}

func (st *symTable) declareFunc(sig *FuncSig) error {
	if existing, ok := st.funcs[sig.Name]; ok {
		// Allow replacing an extern declaration with a full definition.
		if existing.IsExtern && !sig.IsExtern {
			st.funcs[sig.Name] = sig
			return nil
		}
		// Allow extern re-declaration of an already-defined function.
		if sig.IsExtern {
			return nil
		}
		// GNU C90 "extern inline" is a definition only for inlining, which the
		// real one may follow.
		if existing.InlineOnly {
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

// permissive accepts calls of undeclared functions, which C99 removed, as calls
// of "extern int f()". Set by -fpermissive, after the gcc option.
var permissive bool

// semCheck type-checks the AST rooted at prog.
// requireMain: when false (-c compile), skip the 'main' requirement.
// Returns a multi-line error string if any errors are found.
func semCheck(prog *Node, requireMain bool) error {
	st := newSymTable()
	var errs []string
	resolveBlockScopes(prog, &errs)

	for _, decl := range prog.Children {
		switch decl.Kind {
		case KindStructDef:
			sd := buildStructDef(decl, &errs, st.structDefs)
			if sd != nil {
				st.structDefs[sd.Name] = sd
			}
		case KindVarDecl:
			resolveTypeof(decl, st, &errs)
			if decl.Kind == KindFunDecl {
				checkFunDecl(decl, st, &errs)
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
				if err := st.declareGlobalFull(decl); err != nil {
					errs = append(errs, err.Error())
				} else {
					e := st.globals[decl.Name]
					if len(decl.Children) > 0 {
						decl.Init = planInit(decl, decl.Children[0], true, st, &errs)
						e.ct = typeOf(decl) // the initializer may complete the type
					}
				}
			}
		case KindFunDecl:
			checkFunDecl(decl, st, &errs)
		}
	}
	if requireMain && st.funcs["main"] == nil {
		errs = append(errs, "no 'main' function defined")
	}
	if len(errs) == 0 {
		checkValues(prog, &errs)
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "\n"))
	}
	return nil
}

func checkFunDecl(n *Node, st *symTable, errs *[]string) {
	if n.IsExtern {
		sig := &FuncSig{Name: n.Name, ReturnType: n.Type, ReturnPointee: n.Pointee, IsExtern: true, ReturnStructTag: n.StructTag, NoProto: n.NoProto}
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
	sig := &FuncSig{Name: n.Name, ReturnType: n.Type, ReturnPointee: n.Pointee, ReturnStructTag: n.StructTag, IsStatic: n.IsStatic, InlineOnly: n.InlineOnly, NoProto: n.NoProto}
	for i := 0; i < nparams; i++ {
		p := n.Children[i]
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
		return
	}

	st.enterFunc()
	defer st.leaveFunc()

	for i := 0; i < nparams; i++ {
		p := n.Children[i]
		if p.Name == "..." {
			continue
		}
		if err := st.declareLocalFull(p, true); err != nil {
			*errs = append(*errs, err.Error())
		}
	}
	body := n.Children[len(n.Children)-1]
	st.currentFunc = n
	defer func() { st.currentFunc = nil }()
	checkCompound(body, st, n, errs)
	checkJumps(body, errs)
}

func checkCompound(n *Node, st *symTable, fn *Node, errs *[]string) {
	for _, child := range n.Children {
		switch child.Kind {
		case KindStructDef:
			// Inline struct/union defined inside a function body (e.g. "union { float f; uint32_t i; } u;")
			sd := buildStructDef(child, errs, st.structDefs)
			if sd != nil {
				st.structDefs[sd.Name] = sd
			}
		case KindFunDecl:
			// Local function prototype (e.g. "void f(int, void *);") — register as extern.
			checkFunDecl(child, st, errs)
		case KindVarDecl:
			resolveTypeof(child, st, errs)
			if child.Kind == KindFunDecl {
				checkFunDecl(child, st, errs)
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
					ct: typeOf(child)}
				st.locals[child.Name] = e
				if len(child.Children) > 0 {
					child.Init = planInit(child, child.Children[0], true, st, errs)
					e.ct = typeOf(child)
				}
			} else {
				if child.Type == TypeStruct {
					if _, ok := st.structDefs[child.StructTag]; !ok {
						*errs = append(*errs, fmt.Sprintf("undefined struct '%s'", child.StructTag))
					}
				} else if child.Type == TypeIntArray {
					if err := st.sized(typeOf(child).Pointee); err != nil {
						*errs = append(*errs, fmt.Sprintf("array '%s': %v", child.Name, err))
					}
				}
				if err := st.declareLocalFull(child, false); err != nil {
					*errs = append(*errs, err.Error())
				} else {
					e := st.locals[child.Name]
					if len(child.Children) == 0 {
						break
					}
					init := child.Children[0]
					switch {
					case child.Type == TypeIntArray || child.Type == TypeStruct:
						child.Init = planInit(child, init, false, st, errs)
						e.ct = typeOf(child)
					default:
						child.Children[0] = scalarInit(init, errs)
						checkExpr(child.Children[0], st, errs)
					}
				}
			}
		default:
			checkStmt(child, st, fn, errs)
		}
	}
}

func checkStmt(n *Node, st *symTable, fn *Node, errs *[]string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case KindExprStmt:
		if len(n.Children) > 0 {
			checkExpr(n.Children[0], st, errs)
		}
	case KindCompound:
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
				checkExpr(n.Children[0], st, errs)
			}
		}
		if n.Children[1] != nil {
			checkCond(n.Children[1], st, errs)
		}
		if n.Children[2] != nil {
			if n.Children[2].Kind == KindCompound {
				checkStmt(n.Children[2], st, fn, errs)
			} else {
				checkExpr(n.Children[2], st, errs)
			}
		}
		checkStmt(n.Children[3], st, fn, errs)
	case KindAsmTies:
		checkAsmTies(n, st, errs)
	case KindDoWhile:
		checkStmt(n.Children[0], st, fn, errs)
		checkExpr(n.Children[1], st, errs)
	case KindSwitch:
		// Children: [expr, body]
		checkExpr(n.Children[0], st, errs)
		checkStmt(n.Children[1], st, fn, errs)
		checkCases(n, st, errs)
	case KindCase:
		// Children: [value, stmt], or [stmt] for default (Val == -1). The
		// value is folded by checkCases, called for the enclosing switch.
		if n.Val != -1 {
			checkExpr(n.Children[0], st, errs)
		}
		checkStmt(n.Children[len(n.Children)-1], st, fn, errs)
	case KindBreak, KindContinue:
		// valid anywhere inside a loop; runtime check in irgen
	case KindGoto:
		// target label is function-scoped; validated at assembly time
	case KindIndirectGoto:
		// goto *expr; validate the expression
		checkExpr(n.Children[0], st, errs)
	case KindLabel:
		checkStmt(n.Children[0], st, fn, errs)
	case KindReturn:
		if fn.Type == TypeVoid && len(n.Children) > 0 {
			// Allow "return void_expr;" (GCC extension: return from void func with void call).
			retType := checkExpr(n.Children[0], st, errs)
			if retType != TypeVoid {
				*errs = append(*errs, fmt.Sprintf("void function '%s' cannot return a value", fn.Name))
			}
		} else {
			if fn.Type != TypeVoid && len(n.Children) == 0 {
				*errs = append(*errs, fmt.Sprintf("non-void function '%s' missing return value", fn.Name))
			}
			if len(n.Children) > 0 {
				checkExpr(n.Children[0], st, errs)
			}
		}
	case KindVarDecl, KindFunDecl, KindStructDef:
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
// promoted type of its controlling expression, and rejects values that are not
// constant and labels that occur twice.
func checkCases(sw *Node, st *symTable, errs *[]string) {
	ctlType := promoted(sw.Children[0])
	seen := make(map[int]bool)
	hasDefault := false
	for _, c := range switchCases(sw.Children[1]) {
		if c.Val == -1 {
			if hasDefault {
				*errs = append(*errs, "multiple default labels in one switch")
			}
			hasDefault = true
			continue
		}
		v, ok := st.evalConst(c.Children[0])
		if !ok || v.isFP || v.isAddr() {
			*errs = append(*errs, "case label is not an integer constant expression")
			continue
		}
		val := int(ctlType.constant(v.ival))
		if seen[val] {
			*errs = append(*errs, fmt.Sprintf("duplicate case value %d", val))
		}
		seen[val] = true
		c.Children[0] = &Node{Kind: KindNum, Type: ctlType.kind, Val: val}
	}
}

// sized returns an error if the size of ct is not known, even at run time.
func (st *symTable) sized(ct *CType) error {
	if ct.SizeVar != "" {
		return nil
	}
	_, _, err := layoutOf(ct, st.structDefs)
	return err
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
// constant 0, possibly cast to void*.
func isNullPointerConst(n *Node) bool {
	if n.Kind == KindCast && n.Type == TypePtr && ctypeIsVoidPtr(n.Pointee) {
		n = n.Children[0]
	}
	for n.Kind == KindCast && !isFPType(n.Type) && !isPtrType(n.Type) {
		n = n.Children[0]
	}
	return n.Kind == KindNum && n.Val == 0
}

// checkExpr determines the type of an expression.
func checkExpr(n *Node, st *symTable, errs *[]string) TypeKind {
	if n == nil {
		return TypeVoid
	}
	t := exprType(n, st, errs)
	if n.ReadOnly && !isLvalueForm(n) {
		n.ReadOnly = false // a value has no qualifiers
	}
	return t
}

func exprType(n *Node, st *symTable, errs *[]string) TypeKind {
	switch n.Kind {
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
		if checkExpr(child, st, errs) == TypeFuncPtr && isFuncName(child, st) {
			// &f and f are equivalent for function names.
			n.Type = TypeFuncPtr
			n.Pointee = child.Pointee
			return TypeFuncPtr
		}
		return setType(n, ptrCType(typeOf(child)))

	case KindDeref:
		t := checkExpr(n.Children[0], st, errs)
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
		return setType(n, st.pointee(n.Children[0], errs))

	case KindVar:
		e := st.lookup(n.Name)
		if e == nil {
			// Not a variable — check if it's a function name used as a value (func ptr assignment).
			if sig, ok := st.funcs[n.Name]; ok {
				n.Type = TypeFuncPtr
				n.Pointee = &CType{Kind: TypeFuncPtr, IsFuncType: true, Fn: sig.funcType()}
				return TypeFuncPtr
			}
			*errs = append(*errs, fmt.Sprintf("undefined variable '%s'", n.Name))
			n.Type = TypeInt
			return TypeInt
		}
		if e.isConst {
			n.Kind = KindNum
			n.Val = e.constVal
			n.Type = enumConstType(e.constVal)
			return n.Type
		}
		return setType(n, e.ct)

	case KindArrayVar:
		// name[i]
		*n = Node{Kind: KindIndexExpr, Line: n.Line,
			Children: []*Node{{Kind: KindVar, Name: n.Name, Line: n.Line}, n.Children[0]}}
		return checkExpr(n, st, errs)

	case KindArray2D:
		// name[i][j]
		row := &Node{Kind: KindArrayVar, Name: n.Name, Line: n.Line, Children: n.Children[:1:1]}
		*n = Node{Kind: KindIndexExpr, Line: n.Line, Children: []*Node{row, n.Children[1]}}
		return checkExpr(n, st, errs)

	case KindIndexExpr:
		// base[index], which is *(base + index); either operand may be the pointer.
		checkExpr(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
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
		return setType(n, st.pointee(n.Children[0], errs))

	case KindAssign:
		rhs := n.Children[1]
		rhsType := checkExpr(rhs, st, errs)
		lhsType := checkExpr(n.Children[0], st, errs)
		st.checkWritable(n.Children[0], "assignment", errs)
		if lhsType == TypeStruct && rhsType != TypeStruct {
			*errs = append(*errs, "assignment of a non-struct value to a struct")
		}
		// Pointer assignment compatibility check.
		if isPtrType(lhsType) {
			// TypeIntArray used as a value decays to pointer to its element type.
			rhsCT := decay(typeOf(rhs))
			effectiveRhs := rhsCT.Kind
			effectiveRhsPtee := rhsCT.Pointee
			if isPtrType(effectiveRhs) {
				// Both pointers: must have compatible pointees, or one side is void*.
				// Normalize TypeCharPtr (legacy string-literal type) to TypePtr(TypeChar).
				// Also treat raw string literals (TypeCharPtr before normalization) as void*:
				// L"..." wide literals are lexed as char* but assigned to wchar_t* — suppress.
				rawRhsIsStringLit := rhsType == TypeCharPtr
				normLhs, lhsPtee := normalizePtrType(lhsType, n.Children[0].Pointee)
				normRhs, rhsPtee := effectiveRhs, effectiveRhsPtee
				if stripArrays(lhsPtee) != lhsPtee || stripArrays(rhsPtee) != rhsPtee {
					lhsPtee, rhsPtee = stripArrays(lhsPtee), stripArrays(rhsPtee)
				}
				isLhsVoid := normLhs == TypePtr && ctypeIsVoidPtr(lhsPtee)
				isRhsVoid := normRhs == TypePtr && (ctypeIsVoidPtr(rhsPtee) || rawRhsIsStringLit)
				if !isLhsVoid && !isRhsVoid {
					if normLhs != normRhs || !ctypeEq(lhsPtee, rhsPtee) {
						// Allow struct pointer assignment when tags match (ignore const qualifiers),
						// or when one side lost struct tag info through array decay.
						lTag := ctypeStructTag(lhsPtee)
						rTag := ctypeStructTag(rhsPtee)
						bothStruct := lTag != "" && rTag != "" && lTag == rTag
						arrayDecayLostTag := (lTag != "" && rhsPtee != nil && rhsPtee.Kind == TypeStruct && rTag == "") ||
							(rTag != "" && lhsPtee != nil && lhsPtee.Kind == TypeStruct && lTag == "")
						if !bothStruct && !arrayDecayLostTag {
							*errs = append(*errs, "assignment of incompatible pointer types")
						}
					}
				}
			} else {
				// Non-pointer rhs to pointer lhs: reject non-zero integer literals.
				// Other non-pointer expressions (e.g. deref of long* for variadic args)
				// are allowed — the programmer is responsible for the cast-free conversion.
				if rhs.Kind == KindNum && rhs.Val != 0 {
					*errs = append(*errs, "assignment of non-pointer to pointer type")
				}
			}
		}
		// Assignment expression has the type of the LHS (C standard).
		// Propagate pointer metadata so callers (e.g. f(a = b)) see the correct pointee.
		n.sameBits(n.Children[0])
		return setType(n, typeOf(n.Children[0]))

	case KindCompoundAssign:
		lt := checkExpr(n.Children[0], st, errs)
		st.checkWritable(n.Children[0], "assignment", errs)
		if n.Children[1] != nil {
			checkExpr(n.Children[1], st, errs)
		}
		if isPtrType(lt) {
			st.pointee(n.Children[0], errs) // the stride must be known
		}
		n.sameBits(n.Children[0])
		return setType(n, typeOf(n.Children[0])) // result type matches lhs

	case KindPostInc, KindPostDec, KindPreInc, KindPreDec:
		if isPtrType(checkExpr(n.Children[0], st, errs)) {
			st.pointee(n.Children[0], errs) // the stride must be known
		}
		n.sameBits(n.Children[0])
		what := "increment"
		if n.Kind == KindPostDec || n.Kind == KindPreDec {
			what = "decrement"
		}
		st.checkWritable(n.Children[0], what, errs)
		return setType(n, typeOf(n.Children[0]))

	case KindLogAnd, KindLogOr:
		checkCond(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		n.Type = TypeInt
		return TypeInt

	case KindCommaExpr:
		checkExpr(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		n.sameBits(n.Children[1])
		return setType(n, decay(typeOf(n.Children[1])))

	case KindTernary:
		checkCond(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		checkExpr(n.Children[2], st, errs)
		then, els := n.Children[1], n.Children[2]
		thenType, elseType := then.Type, els.Type
		thenCT, elseCT := decay(typeOf(then)), decay(typeOf(els))
		switch {
		case isPtrType(thenCT.Kind) || isPtrType(elseCT.Kind):
			// C11 §6.5.15p6: a null pointer constant takes the type of the
			// other arm, and void* absorbs any object pointer type.
			useElse := !isPtrType(thenCT.Kind) || isNullPointerConst(then) && isPtrType(elseCT.Kind) ||
				isPtrType(elseCT.Kind) && ctypeIsVoidPtr(elseCT.Pointee) && !isNullPointerConst(els)
			ct, other := thenCT, elseCT
			if useElse {
				ct, other = elseCT, thenCT
			}
			// The result points to a const type if either arm does.
			if other.Pointee != nil && other.Pointee.Const && ct.Kind == TypePtr && ct.Pointee != nil {
				ct = ptrCType(constType(ct.Pointee))
			}
			return setType(n, ct)
		case thenType == TypeStruct && elseType == TypeStruct:
			if n.Children[1].StructTag != n.Children[2].StructTag {
				*errs = append(*errs, "operands of ?: are different struct types")
			}
			return setType(n, thenCT)
		case thenType == TypeVoid || elseType == TypeVoid:
			n.Type = TypeVoid
		default:
			n.setArithType(commonType(promoted(then), promoted(els)))
		}
		return n.Type

	case KindBinOp:
		checkExpr(n.Children[0], st, errs)
		checkExpr(n.Children[1], st, errs)
		lCT, rCT := decay(typeOf(n.Children[0])), decay(typeOf(n.Children[1]))
		lt, rt := lCT.Kind, rCT.Kind
		// Comparison operators always yield int (0 or 1); the operand types
		// determine signed vs unsigned comparison in irgen via Children[0].Type.
		switch n.Op {
		case "<", "<=", ">", ">=", "==", "!=":
			// Pointer comparison type checking.
			if isPtrType(lt) && isPtrType(rt) {
				// If either side is a raw function pointer (TypeFuncPtr), we don't
				// track the full signature, so skip the pointee compatibility check.
				if lt != TypeFuncPtr && rt != TypeFuncPtr {
					lPtee, rPtee := stripArrays(lCT.Pointee), stripArrays(rCT.Pointee)
					isLVoid := lt == TypePtr && ctypeIsVoidPtr(lPtee)
					isRVoid := rt == TypePtr && ctypeIsVoidPtr(rPtee)
					if !isLVoid && !isRVoid && !ctypeEq(lPtee, rPtee) {
						*errs = append(*errs, "comparison of incompatible pointer types")
					}
				}
			}
			n.Type = TypeInt
		default:
			// Pointer arithmetic: pointer ± integer → same pointer type (preserve Pointee).
			if isPtrType(lt) && !isPtrType(rt) && (n.Op == "+" || n.Op == "-") {
				st.pointee(n.Children[0], errs) // the stride must be known
				return setType(n, lCT)
			} else if isPtrType(rt) && !isPtrType(lt) && n.Op == "+" {
				st.pointee(n.Children[1], errs)
				return setType(n, rCT)
			} else if isPtrType(lt) && isPtrType(rt) && n.Op == "-" {
				st.pointee(n.Children[0], errs)
				n.Type = TypeLong // ptrdiff_t
			} else {
				n.setArithType(binOpType(n.Op, n.Children[0], n.Children[1]))
			}
		}
		return n.Type

	case KindUnary:
		checkExpr(n.Children[0], st, errs)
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
			*errs = append(*errs, fmt.Sprintf("unknown struct '%s'", baseTag))
			n.Type = TypeInt
			return TypeInt
		}
		f := sd.FindFieldDeep(n.Name, st.structDefs)
		if f == nil {
			*errs = append(*errs, fmt.Sprintf("struct '%s' has no field '%s'", baseTag, n.Name))
			n.Type = TypeInt
			return TypeInt
		}
		n.BitWidth, n.UnsignedBits = f.BitWidth, f.UnsignedBits
		ct := fieldCType(f)
		if baseCT.Const {
			ct = constType(ct)
		}
		return setType(n, ct)

	case KindSizeof:
		resolveTypeof(n, st, errs)
		var ct *CType
		if len(n.Children) > 0 {
			child := n.Children[0]
			if child.Kind == KindStrLit {
				ct = strLitType(child.Name, strElem(child))
			} else {
				checkExpr(child, st, errs)
				ct = typeOf(child)
			}
		} else {
			ct = typeOf(n)
		}
		if ct.SizeVar != "" {
			*n = Node{Kind: KindVar, Name: ct.SizeVar, Line: n.Line}
			return checkExpr(n, st, errs)
		}
		size, _, err := layoutOf(ct, st.structDefs)
		if err != nil {
			*errs = append(*errs, fmt.Sprintf("sizeof: %v", err))
		}
		// Fold to integer literal — irgen never sees KindSizeof.
		*n = Node{Kind: KindNum, Val: size, Type: TypeUnsignedLong, Line: n.Line} // size_t
		return n.Type

	case KindAlignof:
		resolveTypeof(n, st, errs)
		var ct *CType
		if len(n.Children) > 0 {
			checkExpr(n.Children[0], st, errs)
			ct = typeOf(n.Children[0])
		} else {
			ct = typeOf(n)
		}
		for ct.Kind == TypeIntArray && ct.Align == 0 {
			ct = ct.Pointee
		}
		_, align, err := layoutOf(ct, st.structDefs)
		if err != nil {
			*errs = append(*errs, fmt.Sprintf("_Alignof: %v", err))
		}
		*n = Node{Kind: KindNum, Val: align, Type: TypeUnsignedLong, Line: n.Line} // size_t
		return n.Type

	case KindGeneric:
		if len(n.Children) == 0 {
			return TypeInt
		}
		ctrlType := checkExpr(n.Children[0], st, errs)
		// Find the first matching association, then the default.
		var matched *Node
		var deflt *Node
		for _, assoc := range n.Children[1:] {
			if assoc.Name == "default" {
				deflt = assoc.Children[0]
			} else if assoc.Type == ctrlType {
				if matched == nil {
					matched = assoc.Children[0]
				}
			}
		}
		if matched == nil {
			matched = deflt
		}
		if matched == nil {
			*errs = append(*errs, "_Generic: no matching association for controlling expression")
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
		// (type)expr — target type already set by the grammar action.
		resolveTypeof(n, st, errs)
		checkExpr(n.Children[0], st, errs)
		return setType(n, typeOf(n))

	case KindCompoundLit:
		// (Type){ init_list } — type already annotated by grammar action.
		if n.Init == nil && len(n.Children) > 0 {
			n.Init = planInit(n, n.Children[0], false, st, errs)
		}
		return n.Type

	case KindStmtExpr:
		// ({ local_decls... stmts... }) — GCC statement expression.
		if st.locals == nil {
			*errs = append(*errs, "statement expression not allowed at file scope")
			return TypeVoid
		}
		fn := st.currentFunc
		// Check the body in order, noting the type of the last expression.
		last := leafCType(TypeVoid)
		for _, child := range n.Children {
			if child.Kind == KindExprStmt && len(child.Children) > 0 {
				checkExpr(child.Children[0], st, errs)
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
		// Check if the callee name is a TypeFuncPtr variable (not a direct function).
		// Also handle pointer-to-function-type (e.g. cmp_t *cmp where cmp_t is a function typedef).
		if e := st.lookup(n.Name); e != nil && (e.typ == TypeFuncPtr ||
			(e.typ == TypePtr && e.ct.Pointee != nil && e.ct.Pointee.Kind == TypeFuncPtr)) {
			// Rewrite as function-pointer call.
			n.Kind = KindFuncPtrCall
			for _, arg := range n.Children {
				checkExpr(arg, st, errs)
			}
			return setCallType(n, signatureOf(e.typ, e.ct.Pointee))
		}
		if strings.HasPrefix(n.Name, builtinPrefix) {
			if t, done := st.checkBuiltin(n, errs); done {
				return t
			}
		}
		sig := st.funcs[n.Name]
		if sig == nil {
			if !permissive {
				*errs = append(*errs, fmt.Sprintf("implicit declaration of function '%s'", n.Name))
				n.Type = TypeInt
				return TypeInt
			}
			sig = &FuncSig{Name: n.Name, ReturnType: TypeInt, IsExtern: true, IsVariadic: true, NoProto: true}
			st.funcs[n.Name] = sig
		}
		// Variadic and built-in functions skip strict arity check.
		if !sig.IsVariadic && n.Name != "input" && n.Name != "output" &&
			n.Name != "print_char" && n.Name != "print_string" && n.Name != "print_double" {
			if len(n.Children) < len(sig.Params) {
				*errs = append(*errs, fmt.Sprintf("'%s' expects %d args, got %d",
					n.Name, len(sig.Params), len(n.Children)))
			}
		}
		for i, arg := range n.Children {
			argType := checkExpr(arg, st, errs)
			// Per-param pointer type checking: skip variadic functions and
			// builtins whose signatures are simplified (accept both ptr and int).
			isBuiltin := n.Name == "input" || n.Name == "output" ||
				n.Name == "print_char" || n.Name == "print_string" || n.Name == "print_double"
			if i < len(sig.Params) && !sig.IsVariadic && !isBuiltin {
				paramType := sig.Params[i]
				paramPtee := (*CType)(nil)
				if i < len(sig.ParamPointees) {
					paramPtee = sig.ParamPointees[i]
				}
				// Array-to-pointer decay: TypeIntArray passed as arg decays to a pointer.
				// Treat it as TypePtr for the purpose of compatibility checking.
				argCT := decay(typeOf(arg))
				effectiveArgType := argCT.Kind
				effectiveArgPtee := argCT.Pointee
				// Array-to-pointer decay on the param side: int arr[] params behave as int*.
				effectiveParamType := paramType
				if effectiveParamType == TypeIntArray {
					effectiveParamType = TypePtr
					if paramPtee == nil {
						paramPtee = leafCType(TypeInt)
					}
				}
				// Normalize TypeCharPtr (legacy string-literal type) to TypePtr(TypeChar)
				// on both sides so that char* variables and string literals compare equal.
				// Also remember if the raw arg was a string literal — L"..." wide string
				// literals are lexed as char* but used where wchar_t* is expected; treat
				// string literals as void* for pointer-compatibility purposes.
				rawArgIsStringLit := argType == TypeCharPtr
				effectiveArgType, effectiveArgPtee = normalizePtrType(effectiveArgType, effectiveArgPtee)
				effectiveParamType, paramPtee = normalizePtrType(effectiveParamType, paramPtee)
				// Flag: pointer passed where non-pointer expected, or vice versa.
				argIsPtr := isPtrType(effectiveArgType)
				paramIsPtr := isPtrType(effectiveParamType)
				if argIsPtr && !paramIsPtr && effectiveParamType != TypeVoid {
					*errs = append(*errs, fmt.Sprintf("'%s' arg %d: pointer passed where non-pointer expected",
						n.Name, i+1))
				} else if !argIsPtr && paramIsPtr && argType != TypeVoid &&
					!(arg.Kind == KindNum && arg.Val == 0) {
					// Null pointer constant (0) is always valid.
					*errs = append(*errs, fmt.Sprintf("'%s' arg %d: non-pointer passed where pointer expected",
						n.Name, i+1))
				} else if argIsPtr && paramIsPtr && effectiveParamType == TypePtr && effectiveArgType == TypePtr {
					// Both pointer: check compatibility (void* is universal).
					// String literals (TypeCharPtr before normalization) are treated as
					// void* for this check: L"..." wide literals are lexed as char* but
					// passed to wchar_t* params — suppress the false mismatch.
					isArgVoid := ctypeIsVoidPtr(effectiveArgPtee) || rawArgIsStringLit
					isParamVoid := ctypeIsVoidPtr(paramPtee)
					if !isArgVoid && !isParamVoid && !ctypeCharCompatible(stripArrays(effectiveArgPtee), stripArrays(paramPtee)) {
						*errs = append(*errs, fmt.Sprintf("'%s' arg %d: incompatible pointer types",
							n.Name, i+1))
					}
				}
			}
		}
		switch n.Name {
		case "__builtin_va_start", "__builtin_va_end", "__builtin_va_copy":
			checkVABuiltin(n, st, errs)
		}
		return setCallType(n, sig.funcType())

	case KindIndirectCall:
		// Children[0] is the callee expression; rest are arguments.
		callee := n.Children[0]
		checkExpr(callee, st, errs)
		for _, arg := range n.Children[1:] {
			checkExpr(arg, st, errs)
		}
		return setCallType(n, signatureOf(callee.Type, callee.Pointee))
	}
	return TypeVoid
}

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
	checkExpr(expr, st, errs)
	if n.Type == TypeTypeof && n.Kind == KindVarDecl && isFuncName(expr, st) {
		fn := expr.Pointee.Fn
		n.Kind, n.IsExtern = KindFunDecl, true
		n.Type, n.StructTag, n.Pointee = fn.Ret.Kind, fn.Ret.Tag, fn.Ret.Pointee
		n.Children = fn.paramNodes()
		return
	}
	t := typeOf(expr)
	if n.Type != TypeTypeof && n.Type != TypeIntArray && isFuncName(expr, st) {
		t = expr.Pointee // "typeof(f) *p" points to the function type itself
	}
	setDeclType(n, substTypeof(typeOf(n), t))
}

// checkWritable reports a store, described by what, into the read-only lvalue n.
func (st *symTable) checkWritable(n *Node, what string, errs *[]string) {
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
	if ct.Kind == TypeTypeof {
		if ct.Const {
			return constType(t)
		}
		return t
	}
	c := *ct
	c.Pointee = substTypeof(ct.Pointee, t)
	return &c
}

// enumConstType returns the type of an enumeration constant: int, or the
// first wider type that holds the value (GNU C).
func enumConstType(v int) TypeKind {
	switch int64(v) {
	case canonConst(int64(v), TypeInt):
		return TypeInt
	case canonConst(int64(v), TypeUnsignedInt):
		return TypeUnsignedInt
	}
	return TypeLong
}

// isFuncName reports whether n names a function (not a variable).
func isFuncName(n *Node, st *symTable) bool {
	return n.Kind == KindVar && st.lookup(n.Name) == nil && st.funcs[n.Name] != nil
}

// setCallType records the callee's signature on a call node and gives the node
// the callee's return type. fn is nil when the callee's type is unknown; the
// result is then typed long, so that no bits of the returned register are lost.
func setCallType(n *Node, fn *FuncType) TypeKind {
	n.Callee = fn
	if fn == nil {
		n.Type = TypeLong
		return n.Type
	}
	return setType(n, fn.Ret)
}
