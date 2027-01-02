// Package main implements the gaston C-minus compiler.
// It reads a .cm source file and emits Plan 9 ARM64 assembly (.s).
package main

// TypeKind is the C-minus type system.
// Pointer types are NOT represented as flat TypeKind constants — they are all
// TypePtr, with the pointee described by a companion *CType on the Node.
type TypeKind int

const (
	TypeVoid          TypeKind = iota
	TypeInt                    // int scalar (4-byte LP64)
	TypeIntArray               // int[] — pointer when a param, inline storage when a local
	TypeChar                   // plain char (1-byte integer; signed or not as the target says)
	TypeCharPtr                // char* — pointer to char (used for string literals; legacy alias for TypePtr+TypeChar pointee)
	TypeUnsignedInt            // unsigned int (4-byte LP64, unsigned)
	TypeUnsignedChar           // unsigned char
	TypeShort                  // short (16-bit signed; stored as 64-bit in frame)
	TypeUnsignedShort          // unsigned short
	TypeFloat                  // float (32-bit IEEE 754; stored as 64-bit double internally)
	TypeDouble                 // double (64-bit IEEE 754)
	TypeStruct                 // struct (paired with Node.StructTag for struct name)
	TypeFuncPtr                // function pointer — void (*fp)(...); all func ptrs share this type
	TypePtr                    // generic pointer — pointee described by Node.Pointee *CType
	TypeLong                   // long / long long (8-byte LP64, signed)
	TypeUnsignedLong           // unsigned long / unsigned long long (8-byte LP64, unsigned)
	TypeTypeof                 // sentinel: typeof(expr) — resolved to real type by semcheck
	TypeInt128                 // __int128 / __int128_t (signed 128-bit integer, 16 bytes)
	TypeUint128                // __uint128_t / unsigned __int128 (unsigned 128-bit integer, 16 bytes)
	TypeLongDouble             // long double of the default runtime: a double in the low half of 16 bytes
	TypeQuad                   // long double with -musl: IEEE binary128 (quad.go)
	TypeSignedChar             // signed char
	TypeBool                   // _Bool (1 byte, holds 0 or 1)
	TypeFP16                   // __fp16 (see half.go)
	TypeFloat16                // _Float16
	TypeBF16                   // __bf16
)

// CType is the full parameterised representation of a pointer type.
// For a node with Type == TypePtr, CType describes what it points to:
//   - Kind == TypeInt / TypeChar / TypeFloat / ... for scalar pointees
//   - Kind == TypeStruct, Tag = struct name for struct pointees
//   - Kind == TypePtr, Pointee = next level for double/triple pointer chains
//   - Kind == TypeVoid for void*
type CType struct {
	Kind       TypeKind   // pointee kind
	Tag        string     // struct/union name (non-empty when Kind == TypeStruct)
	Pointee    *CType     // non-nil when Kind == TypePtr (double/triple pointer chain); element type when Kind == TypeIntArray
	Len        int        // number of elements when Kind == TypeIntArray (-1 = unknown bound)
	SizeVar    string     // variable length array: the local variable that holds its size in bytes; Len is -1
	IsFuncType bool       // true for function-type typedefs (typedef int f(params)), not pointer-to-function
	Fn         *FuncType  // the signature, when IsFuncType (see functype.go)
	TypeofExpr *Node      // the operand, when Kind == TypeTypeof; resolved by semcheck
	Align      int        // alignment given to a typedef by __attribute__((aligned)), which may be less than the natural one; 0 if none
	Enum       string     // the enumeration, when the type is one: its tag or a made-up name
	Const      bool       // const-qualified; never set on an array, whose elements are const instead
	Volatile   bool       // the same for volatile
	Restrict   bool       // and restrict
	Atomic     bool       // and _Atomic, which makes another type of it (atomictype.go)
	said       []declAttr // attributes of a typedef that change nothing: hasattr.go
	Alt        bool       // the other type with this representation: long long (Kind is TypeLong or TypeUnsignedLong), or long double as TypeDouble
	// An enum that is referred to before it is defined (GNU C) is void until
	// then, and so are the copies of it, which are listed here to be completed
	// with it (see enumforward.go).
	variants *[]*CType
	// The typedef name that the program has for the type, nil if none. Only the
	// debug information reads it (debugtypes.go): a copy of the type that is
	// then changed may still have it.
	named *typedefName
}

// leafCType builds a CType for a non-pointer (leaf) type.
func leafCType(kind TypeKind) *CType { return &CType{Kind: kind} }

// structCType builds a CType for a struct/union pointee.
func structCType(tag string) *CType { return &CType{Kind: TypeStruct, Tag: tag} }

// constType returns the const-qualified version of ct.
func constType(ct *CType) *CType { return qualified(ct, qualConst) }

// ptrCType builds a CType representing a pointer to the given pointee.
func ptrCType(pointee *CType) *CType { return &CType{Kind: TypePtr, Pointee: pointee} }

// ctypeStructTag returns the struct/union tag from a CType, or "" if not a struct.
func ctypeStructTag(ct *CType) string {
	if ct == nil {
		return ""
	}
	if ct.Kind == TypeStruct {
		return ct.Tag
	}
	return ""
}

// ctypeEq reports whether two CTypes are equivalent.
// nil and nil are equal; nil and non-nil are not.
// Function types are not compared: any two are treated as compatible, and an
// absent one (nil) matches a present one.
func ctypeEq(a, b *CType) bool {
	if a != nil && a.IsFuncType {
		a = nil
	}
	if b != nil && b.IsFuncType {
		b = nil
	}
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Kind != b.Kind || a.Tag != b.Tag {
		return false
	}
	if a.Kind == TypeIntArray && a.Len != b.Len && a.Len >= 0 && b.Len >= 0 {
		return false
	}
	return ctypeEq(a.Pointee, b.Pointee)
}

// ctypeIsVoidPtr reports whether a CType represents void* (a single pointer to void).
func ctypeIsVoidPtr(ct *CType) bool {
	return ct != nil && ct.Kind == TypeVoid
}

// isUnsignedType reports whether t is an unsigned integer type.
func isUnsignedType(t TypeKind) bool {
	switch t {
	case TypeChar:
		return !tgt.facts.charSigned
	case TypeBool, TypeUnsignedChar, TypeUnsignedShort, TypeUnsignedInt, TypeUnsignedLong, TypeUint128:
		return true
	}
	return false
}

// isFPType reports whether t is a floating-point type (float, double, or long double).
func isFPType(t TypeKind) bool {
	return t == TypeFloat || t == TypeDouble || t == TypeLongDouble || t == TypeQuad || isHalf(t)
}

// isPtrType reports whether t is a pointer type (holds an address).
// TypePtr is the generic pointer; TypeFuncPtr is opaque function-pointer;
// TypeCharPtr is retained as a legacy alias for char* string literals.
func isPtrType(t TypeKind) bool {
	return t == TypePtr || t == TypeFuncPtr || t == TypeCharPtr
}

// NodeKind identifies the kind of an AST node.
type NodeKind int

const (
	// Top-level
	KindProgram NodeKind = iota

	// Declarations
	KindVarDecl // int x; or int x[N];
	KindFunDecl // type f(params) { body }
	KindParam   // int p or int p[]
	KindFNum    // floating-point literal: FVal = value

	// Statements
	KindCompound     // { decls... stmts... }
	KindExprStmt     // expr; or ;
	KindSelection    // if (cond) then [else alt]
	KindIteration    // while (cond) body
	KindFor          // for (init; cond; post) body — Children: [init|nil, cond|nil, post|nil, body]
	KindAsm          // asm statement with instructions (asmstmt.go): Children = operands, Asm = the rest
	KindAsmTies      // asm("" : "=r"(out) : "0"(in)): Children: [out, in, out, in, ...]
	KindDoWhile      // do body while (cond); — Children: [body, cond]
	KindSwitch       // switch (expr) body — Children: [expr, body]
	KindCase         // case expr: stmt — Children: [expr, stmt]; default: stmt — Val=-1, Children: [stmt]; case low ... high: stmt — Val=caseRange, Children: [low, high, stmt]
	KindReturn       // return [expr];
	KindBreak        // break;
	KindContinue     // continue;
	KindGoto         // goto label;     Name = label name
	KindIndirectGoto // goto *expr;     Children[0] = pointer expression (computed goto)
	KindLabel        // label: stmt     Name = label name; Children[0] = statement
	KindLabelAddr    // &&label (GCC):  Name = label name; Type = TypePtr (void*)

	// Expressions
	KindAssign         // var = expr
	KindCompoundAssign // var op= expr  (also x++/x--: Children[1]=nil, Val=1)
	KindBinOp          // expr op expr
	KindVar            // ID  (scalar or array-base reference)
	KindArrayVar       // ID[expr]
	KindIndexExpr      // postfix_expr[expr]; Children[0]=base pointer expr, Children[1]=index
	KindCall           // ID(args...)
	KindNum            // integer literal
	KindUnary          // unary operator: Op = "-" or "!"
	KindCharLit        // character literal: Val = rune value (e.g. 'A' = 65)
	KindStrLit         // string literal: Name = string content (NUL not included)
	KindDeref          // *expr  (pointer dereference, as lvalue or rvalue); Children[0] = pointer expr
	KindAddrOf         // &var   (address-of scalar or array); Children[0] = KindVar
	KindFieldAccess    // expr->field or expr.field; Children[0]=base; Name=field; Op="->" or "."
	KindStructDef      // struct TAG { fields }; Name=tag; Children=field KindVarDecl nodes; IsUnion=true for unions
	KindSizeof         // sizeof(type) or sizeof(expr); folded to KindNum during semcheck
	KindFuncPtrCall    // (*fp)(args) — call through a function pointer; Name=var, Children=args
	KindIndirectCall   // expr(args) — call through arbitrary expression; Children[0]=callee expr, rest=args
	// KindVAArg: va_arg(ap, type) — read next variadic argument and advance ap.
	// Children[0] = ap expression (a va_list / long* local).
	// Type / Pointee / StructTag describe the requested result type (same semantics
	// as a VarDecl node: TypeInt for integer, TypeDouble for double, TypePtr+Pointee
	// for pointer types).  Irgen emits a deref-load + raw advance of 8 bytes.
	KindVAArg
	KindArray2D   // ID[expr][expr] — 2D array subscript; Children[0]=row, Children[1]=col
	KindPostInc   // x++: Children[0]=lvalue; evaluates to old value, then increments
	KindPostDec   // x--: Children[0]=lvalue; evaluates to old value, then decrements
	KindPreInc    // ++x: Children[0]=lvalue; increments, then evaluates to new value
	KindPreDec    // --x: Children[0]=lvalue; decrements, then evaluates to new value
	KindLogAnd    // a && b: short-circuit logical AND; yields 0 or 1 (TypeInt)
	KindLogOr     // a || b: short-circuit logical OR; yields 0 or 1 (TypeInt)
	KindCommaExpr // (expr, expr) — C comma operator; Children[0]=left (side-effect), Children[1]=right (value)
	KindCast      // (type)expr — explicit type cast; Type/Pointee = target type; Children[0] = source expr
	KindTernary   // cond ? then : else — Children[0]=cond, [1]=then-expr, [2]=else-expr
	// KindCondValue stands for the omitted middle operand of GNU C's "x ?: y",
	// as Children[1] of its KindTernary: the value of the condition, which is
	// evaluated once. Semcheck gives it the condition's type.
	KindCondValue

	// Initializer lists (C99 §6.7.8 designated initializers).
	KindInitList  // { entry, entry, ... } — Children = KindInitEntry nodes in source order
	KindInitEntry // one initializer entry: Op="" plain, Op="." field designator, Op="[" index designator;
	// in a designator list like ".a.b[2]" each entry's child is the next one.
	// Name = field name when Op=="."; Val = index when Op=="["; the GNU range
	// "[first ... last]" has Val = first and Dim2 = last - first
	// Children[0] = value expression or nested KindInitList

	// KindCompoundLit: (Type){ init_list } — anonymous temporary with init list (C99 §6.5.2.5).
	// Type / Pointee / StructTag = the declared type (same semantics as a KindVarDecl node:
	//   TypeStruct+StructTag, TypeIntArray+ElemType, TypePtr+Pointee, or a scalar TypeKind).
	// Val = array size (when Type == TypeIntArray).
	// ElemType = element type (when Type == TypeIntArray).
	// Children[0] = KindInitList node (may be empty).
	// Semcheck sets node.Type; irgen returns the IRAddr of the slot.
	KindCompoundLit

	// KindStmtExpr: ({ local_decls... stmts... }) — GCC statement expression.
	// Children = body contents in order (same layout as KindCompound).
	// Type/Pointee/StructTag set by semcheck to match the last expression's type.
	// If last statement is not KindExprStmt (or body is empty), Type = TypeVoid.
	KindStmtExpr

	// KindTypesCompatible: __builtin_types_compatible_p(type, type) — folded to
	// KindNum during semcheck. Children = two KindTypeName nodes.
	KindTypesCompatible
	// KindTypeName: a type that is an operand; the type as on a KindVarDecl,
	// and CT the type as written unless it involves typeof.
	KindTypeName

	// KindAlignof: _Alignof(type) or __alignof__(expr) — folded to KindNum during semcheck.
	// Same fields as KindSizeof: Type (for type-based), StructTag (for struct type),
	// Children[0] (for expression-based).
	KindAlignof

	// KindGeneric: C11 _Generic(ctrl-expr, type: expr, ..., default: expr).
	// Children[0] = controlling expression.
	// Children[1..n] = KindGenericAssoc nodes.
	KindGeneric

	// KindGenericAssoc: one association in a _Generic expression.
	// If Name == "default": the default association (Type == TypeVoid).
	// Otherwise: Type/StructTag = the type to match; Children[0] = the value expression.
	KindGenericAssoc
	// KindEnumDef: the end of the definition of an enum that was referred to
	// before; CT is its type. See enumforward.go.
	KindEnumDef

	// TODO: struct return by value (on the stack).
	// Currently all structs must be passed/returned by pointer (printf.cm works
	// around this). Need ABI rules: small structs (≤16 bytes) in X0/X1 registers
	// on AAPCS64; larger structs via hidden pointer argument (caller allocates on
	// stack, passes address in X8).  Irgen must detect TypeStruct return type and
	// emit the appropriate load/store sequence; elfgen must handle the hidden-ptr
	// calling convention.
)

// arrayElemPtee returns the ElemPointee to store for an array whose element type
// is described by ct (the base type from a type_specifier).
//   - TypePtr element (e.g. mp_obj_t = void*): returns ct.Pointee so that
//     indexing yields TypePtr with the correct inner pointee.
//   - TypeStruct element: returns ct itself (the full struct CType).
//   - All others: returns nil.
func arrayElemPtee(ct *CType) *CType {
	if isPtrType(ct.Kind) {
		return ct.valuePointee()
	}
	if ct.Kind == TypeStruct {
		return ct
	}
	return nil
}

// setDeclType gives a declaration the type ct. For arrays, Val is the bound.
func setDeclType(n *Node, ct *CType) {
	setType(n, ct)
	for t := ct; t != nil && n.TypeofExpr == nil; t = t.Pointee {
		n.TypeofExpr = t.TypeofExpr
	}
	if ct.Kind == TypeIntArray {
		n.Val = ct.Len
	} else if ct.Kind == TypePtr {
		n.StructTag = ""
	}
}

// ctNode creates a node of the given kind with Type/Pointee/StructTag properly
// initialised from a *CType returned by type_specifier.
// For pointer types (ct.Kind == TypePtr): sets Type=TypePtr, Pointee=ct.Pointee.
// For struct types: sets Type=TypeStruct, StructTag=ct.Tag.
// For all others: sets Type=ct.Kind.
func ctNode(kind NodeKind, ct *CType, name string) *Node {
	n := &Node{Kind: kind, Name: name}
	setDeclType(n, ct)
	return n
}

// Node is a generic AST node.  Not every field is used by every kind;
// see the comment on each kind in the const block above.
//
//	KindProgram:    Children = declarations
//	KindVarDecl:    Type, Name; Val = array size (0 for scalar); Pointee != nil when Type == TypePtr
//	KindFunDecl:    Type (return type), Name; Children = params... + compound
//	KindParam:      Type (TypeInt or TypeIntArray), Name; Pointee != nil when Type == TypePtr
//	KindCompound:   Children = var_decls... + statements...
//	KindExprStmt:   Children[0] = expr (may be nil)
//	KindSelection:  Children[0]=cond [1]=then [2]=else (optional)
//	KindIteration:  Children[0]=cond [1]=body
//	KindReturn:     Children[0]=expr (optional)
//	KindAssign:     Children[0]=lvar [1]=rexpr
//	KindBinOp:      Op, Children[0]=left [1]=right
//	KindVar:        Name
//	KindArrayVar:   Name, Children[0]=index
//	KindCall:       Name, Children = args
//	KindNum:        Val
type Node struct {
	Kind           NodeKind
	Type           TypeKind // resolved type (filled by semcheck)
	Pointee        *CType   // non-nil when Type == TypePtr: describes the pointee type
	Name           string   // identifier
	Val            int      // numeric literal or array size
	FVal           quad     // floating-point literal value (KindFNum), one that Type has
	Op             string   // binary operator string: "+", "-", "*", "/", "<", "<=", ">", ">=", "==", "!="
	StructTag      string   // for TypeStruct: the struct type name; for TypePtr-to-struct nodes: propagated from Pointee.Tag
	Children       []*Node
	Pos            srcPos
	IsConst        bool                      // true for the KindVarDecl of an enumeration constant
	IsExtern       bool                      // true for extern declarations (var or fun)
	BlockLinked    bool                      // KindVarDecl: declared "extern" in a block and moved to file scope, where its name is not in scope; a use: the name refers to such a declaration (blockscope.go)
	NoPrior        bool                      // such a KindVarDecl whose block sees no declaration with linkage, because one without hides the file scope: its linkage is external (C11 6.2.2p4)
	IsUnion        bool                      // true for KindStructDef that is a union (all fields at offset 0)
	IsPacked       bool                      // true for KindStructDef with __attribute__((packed))
	Own            []ownAttr                 // KindStructDef: see StructDef
	Transparent    bool                      // KindStructDef: a union with __attribute__((transparent_union)) in effect (transparentunion.go)
	Pack           int                       // KindStructDef: the limit of #pragma pack at its closing brace, 0 for none
	MSStruct       bool                      // KindStructDef: the Microsoft layout of bit-fields, which #pragma ms_struct or the attribute asks for
	Asm            *asmStmt                  // KindAsm
	BitsTie        bool                      // an output of a KindAsmTies that gets the bits of its input
	FileAsm        []*asmText                // KindProgram: the asm at file scope
	Fn             *FuncType                 // KindFunDecl: the signature
	Nest           *nestInfo                 // KindFunDecl: of a function nested in another or with one in it (nested.go)
	InlineOnly     bool                      // KindFunDecl: a definition that provides no external one, see funcLinkage
	IsInline       bool                      // KindFunDecl: this declaration says inline
	OnDemand       bool                      // KindFunDecl: a definition that is compiled only if something refers to it (ondemand.go)
	ReadOnly       bool                      // the type of the declaration or lvalue is const-qualified
	IsStatic       bool                      // true for static storage class (local: persistent, global: internal linkage)
	IsWeak         bool                      // true for __attribute__((weak)) functions/globals
	IsThread       bool                      // KindVarDecl: __thread or _Thread_local
	Constexpr      bool                      // KindVarDecl, KindCompoundLit: declared constexpr, see constexpr23.go
	Folded         *Node                     // an lvalue that reads a constexpr object: its value
	Rounded        bool                      // KindFNum: a long double constant that no double is equal to
	IsRegister     bool                      // KindVarDecl, KindParam: declared "register", so without an address
	AliasTarget    string                    // non-empty for __attribute__((alias("target"))): the target symbol name
	AsmLabel       string                    // KindVarDecl of a static local: the name that an asm label gives its symbol
	NoProto        bool                      // for KindFunDecl: declared as f(), parameter types unknown
	Parens         bool                      // KindVar, KindCall: the name is in parentheses, so a call does not declare it
	SectionName    string                    // non-empty for __attribute__((section("name"))): the target ELF section
	Kept           bool                      // a static variable of a function that is used or retain: see lexer.applyMacOS
	Target         targetFeatures            // KindFunDecl: the architecture it is for, nil for the command's (armfeature.go)
	SymAttrs       map[string]*SymbolAttrs   // KindProgram only: attributes by symbol name
	Vectors        map[string]bool           // KindProgram only: the tags of the vector types in use (vector.go)
	Notes          *blockNotes               // KindCompound and KindStmtExpr, with -g: what only the debug information says of the block (debugtypes.go)
	Debug          *sourceTypes              // KindProgram only: what only the debug information says of types (debugtypes.go)
	Nodiscard      map[string]*nodiscardType // KindProgram only: the types with that attribute (unusedresult.go)
	FuncEnds       map[*Node]funcEnd         // KindProgram only: of the function definitions (noreturnwarn.go)
	ForwardEnums   []*CType                  // KindProgram only: the enums referred to before their definition (enumforward.go)
	AsmLabels      map[string]string         // KindProgram only: symbol names given by asm labels, by source name
	Align          int                       // non-zero for _Alignas(N): required alignment in bytes
	ElemType       TypeKind                  // for TypeIntArray: element type; TypePtr when array-of-pointers
	ElemPointee    *CType                    // for TypeIntArray with ElemType==TypePtr: the pointer's pointee CType
	CT             *CType                    // full type when Type == TypeIntArray (see typeOf); may be nil on declarations
	named          *typedefName              // of the type, for typeOf where CT is nil
	Dim2           int                       // inner dimension for 2D arrays (e.g. for int a[M][N]: Dim2=N)
	BitWidth       int                       // width of a bit-field member, and of an expression whose type is that of a bit-field (0: not a bit-field)
	Cond           condValue                 // for the condition of ?:, &&, ||, if, while and for: its constant value (set by semcheck)
	Callee         *FuncType                 // for call nodes: the callee's signature (nil when unknown); set by semcheck
	AtomicCall     *atomicBuiltin            // for call nodes: the atomic builtin that the call is; set by semcheck (atomics.go)
	TypeofExpr     *Node                     // non-nil when the declared type involves typeof(expr): the operand
	AutoType       bool                      // KindVarDecl declared with __auto_type: TypeofExpr is a copy of its initializer
	Extension      bool                      // the operand of __extension__, or a declaration after it: no pedantic diagnostics
	Infers         bool                      // AutoType, declared with auto: see underspec.go
	Zeroed         bool                      // a variable length array with the initializer {}, see vlainit.go
	Unqual         bool                      // the operand of typeof_unqual, see typeofunqual.go
	Quiet          bool                      // a comma operator whose left operand sets a size in the type name of a sizeof: evaluated, but as that operand without GCC's warnings for what is computed (evalwarn.go); or the bound of a variable length array whose warnings the parser has given
	ArrayParam     bool                      // a parameter that is declared as an array and is a pointer: GCC warns of its sizeof (evalwarn.go)
	OldDef         bool                      // for KindFunDecl: a definition whose declarator has an identifier list or "()"
	Init           *initPlan                 // for KindVarDecl and KindCompoundLit: the resolved initializer (set by semcheck)
	Cleanup        *Node                     // KindVarDecl: the call that __attribute__((cleanup)) asks for when the variable's scope ends; until semcheck a KindVar that names the function (cleanup.go)
	NamesFunc      bool                      // KindVar: the name of a function, not of an object
	CalledAs       string                    // KindCall of a builtin: the library function that the program called, "" if it wrote the builtin
	RunTimeStructs []*Node                   // KindFunDecl: the structures and unions that the body defines, if one of them has a size that only the running program knows (vmcheck.go)
	Unbound        bool                      // KindVarDecl, KindCompoundLit: an array written without a bound, which its initializer tells: Val is 0 until planInit has seen it
}

// StructField is one field in a struct definition (or union).
type StructField struct {
	Name         string
	Type         TypeKind
	Pointee      *CType   // non-nil when Type == TypePtr: describes the pointee type
	ElemType     TypeKind // for flex/array members: element type (TypePtr for array-of-pointer fields)
	ElemPointee  *CType   // for array fields with ElemType==TypePtr: the pointer's pointee CType
	StructTag    string   // non-empty when Type == TypeStruct (nested struct field name)
	fixedOffset  int      // the constant part of the byte offset within the struct: see constOffset
	OffsetVars   []string // the local variables that hold the rest, which only the running program knows; nil if there is none (vmlayout.go)
	fixedBytes   int      // byte size of this field (0 for bit-fields and flexible arrays): see mustBytes
	IsBitField   bool     // true for struct bit-field members
	BitOffset    int      // bit offset from the byte offset; the container has the declared type
	IsPackedBits bool     // bit-field of a packed struct: may straddle its container, access it bytewise
	StoreFrom    int      // a store into the bit-field may write the bytes [StoreFrom, StoreTo) from the byte offset;
	StoreTo      int      // 0: its whole container (bitRun)
	CT           *CType   // full type
	Len          int      // number of elements when Type == TypeIntArray
	BitWidth     int      // bit width (0 for normal fields)
	IsFlexArray  bool     // true for flexible array members (last field, no size)
	Dim2         int      // non-zero for 2D array fields: size of second (inner) dimension
	Align        int      // explicit _Alignas(N) on the member (0 = natural alignment)
	IsPacked     bool     // packed, or a member of a packed struct: not aligned as its type is
}

// StructDef describes one named struct or union type and its fields.
type StructDef struct {
	Name      string
	Fields    []StructField
	fixedSize int     // total size in bytes, including tail padding: see constSize
	SizeVar   string  // the local variable that holds the size, if only the running program knows it (vmlayout.go)
	Align     int     // alignment in bytes, always a constant
	IsUnion   bool    // true when this is a union (all fields at offset 0)
	IsPacked  bool    // true when declared with __attribute__((packed)): no alignment padding
	sizes     []*Node // declares the variables that SizeVar and OffsetVars name, in the order of evaluation
	Variable  bool    // a member has a variably modified type, and so has the struct

	Own         []ownAttr // the attributes that only the target knows (frontArch.attribute)
	Transparent bool      // a union that is passed as its first member is (transparentunion.go)
}

// FindField returns the field with the given name, or nil if not found.
func (sd *StructDef) FindField(name string) *StructField {
	for i := range sd.Fields {
		if sd.Fields[i].Name == name {
			return &sd.Fields[i]
		}
	}
	return nil
}
