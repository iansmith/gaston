package main

import "fmt"

// IROpCode is a three-address IR instruction opcode.
type IROpCode int

const (
	IRAdd  IROpCode = iota // Dst = Src1 + Src2
	IRSub                  // Dst = Src1 - Src2
	IRMul                  // Dst = Src1 * Src2
	IRDiv                  // Dst = Src1 / Src2
	IRMod                  // Dst = Src1 % Src2
	IRBitAnd               // Dst = Src1 & Src2
	IRBitOr                // Dst = Src1 | Src2
	IRBitXor               // Dst = Src1 ^ Src2
	IRBitNot               // Dst = ~Src1
	IRShl                  // Dst = Src1 << Src2
	IRShr                  // Dst = Src1 >> Src2 (arithmetic)
	IRCopy                 // Dst = Src1
	IRGetAddr              // Dst = &Src1        (base address of array; of a pointer variable, the pointer itself)
	IRLabel                // Extra: label name
	IRJump                 // goto Extra
	IRJumpT                // if Src1 != 0 goto Extra
	IRJumpF                // if Src1 == 0 goto Extra
	IRLabelAddr            // Dst = address of user label; Extra = label name (without prefix)
	IRIndirectJump         // goto *Src1 (branch to address in Src1; computed goto)
	IRFrameAddr            // Dst = current frame pointer (__builtin_frame_address(0))
	IRLt                   // Dst = (Src1 < Src2)
	IRLe                   // Dst = (Src1 <= Src2)
	IRGt                   // Dst = (Src1 > Src2)
	IRGe                   // Dst = (Src1 >= Src2)
	IREq                   // Dst = (Src1 == Src2)
	IRNe                   // Dst = (Src1 != Src2)
	IRParam                // push Src1 as next call argument
	IRCall                 // Dst = Extra(Src1.IVal args)
	IRReturn               // return Src1 (Src1.Kind==AddrNone → void)
	IREnter                // function entry marker; Extra = name
	IRStrAddr              // Dst = address of string literal; Extra = label

	// Unsigned integer operations (operands treated as unsigned).
	IRUDiv  // Dst = Src1 / Src2   (unsigned divide)
	IRUMod  // Dst = Src1 % Src2   (unsigned modulo)
	IRUShr  // Dst = Src1 >> Src2  (logical/unsigned shift right)
	IRULt   // Dst = (Src1 <  Src2) unsigned
	IRULe   // Dst = (Src1 <= Src2) unsigned
	IRUGt   // Dst = (Src1 >  Src2) unsigned
	IRUGe   // Dst = (Src1 >= Src2) unsigned

	// Floating-point operations (64-bit double precision).
	IRFAdd        // Dst = Src1 + Src2  (double)
	IRFSub        // Dst = Src1 - Src2  (double)
	IRFMul        // Dst = Src1 * Src2  (double)
	IRFDiv        // Dst = Src1 / Src2  (double)
	IRFNeg        // Dst = -Src1        (double)
	IRFCopy       // Dst = Src1         (FP copy via D registers)
	IRFLt         // Dst = (Src1 <  Src2) → int (ordered, false for NaN)
	IRFLe         // Dst = (Src1 <= Src2) → int (ordered, false for NaN)
	IRFGt         // Dst = (Src1 >  Src2) → int (ordered, false for NaN)
	IRFGe         // Dst = (Src1 >= Src2) → int (ordered, false for NaN)
	IRFEq         // Dst = (Src1 == Src2) → int (false for NaN)
	IRFNe         // Dst = (Src1 != Src2) → int (true  for NaN)
	IRIntToDouble  // Dst = (double)Src1  (int64 → double; TypeHint == TypeFloat: rounded once, to single)
	IRUintToDouble // Dst = (double)Src1  (uint64 → double; TypeHint as for IRIntToDouble)
	IRFloorToInt   // Dst = the largest integer <= Src1, in the signed type TypeHint; ARM64: FCVTMS
	IRCeilToInt    // Dst = the smallest integer >= Src1, likewise; ARM64: FCVTPS
	IRDoubleToInt  // Dst = Src1 as an integer of type TypeHint (truncated toward zero, canonical)
	IRFRound       // Dst = (float)Src1   (rounded to single precision, still held as a double)
	IRFParam      // push Src1 as next FP call argument (into D0-D7)

	// Struct field operations.
	// IRFieldLoad:  Dst = *(Src1 + Src2.IVal)  — load field at byte offset Src2.IVal
	// IRFieldStore: *(Dst + Src2.IVal) = Src1  — store value Src1 at field byte offset Src2.IVal
	IRFieldLoad   // Dst = field load (int): base ptr in Src1, byte offset in Src2.IVal
	IRFieldStore  // field store (int): base ptr in Dst, value in Src1, byte offset in Src2.IVal
	IRFFieldLoad  // Dst = field load (double): base ptr in Src1, byte offset in Src2.IVal
	IRFFieldStore // field store (double): base ptr in Dst, value in Src1, byte offset in Src2.IVal

	// IRAddrOf: Dst = storage-address of Src1 — always SP/FP+offset for locals,
	// global VA for globals. Unlike IRGetAddr, never loads through a pointer slot.
	// Used exclusively by KindAddrOf (&var) in irgen.go.
	IRAddrOf

	// Integer promotion (C usual arithmetic conversions).
	// Src2.IVal is the bit width: 8, 16 or 32.
	// IRSignExtend: Dst = sign_extend(Src1, Src2.IVal) — signed promotion to 64-bit int
	// IRZeroExtend: Dst = zero_extend(Src1, Src2.IVal) — unsigned promotion to 64-bit int
	IRSignExtend
	IRZeroExtend

	// Function pointer operations.
	// IRFuncAddr:    Dst = VA of function named Extra (for fp = funcname; assignments)
	// IRFuncPtrCall: Dst = (*Src1)(args); Src1 holds the function pointer value
	// For IRCall and IRFuncPtrCall, TypeHint is the result type. A struct
	// result goes to the frame slot Src2 instead of Dst; StructTag names it.
	IRFuncAddr
	IRFuncPtrCall

	// Variadic arguments (varargs.go). Src1 holds the address of a va_list, the
	// object itself, be that a structure, an array or a pointer.
	// IRVAStart: initialise it; Dst, if any, = address of the first unnamed
	//            integer argument
	// IRVAArg:   Dst = next argument, of type TypeHint; a struct goes to the
	//            frame slot Src2 and StructTag names it
	IRVAStart
	IRVAArg

	// IRFMA: Dst = a*b + c, rounded once in the precision of TypeHint. The
	// operands are the three preceding IRFParam quads.
	IRFMA

	// IRSimd: the vector instructions in Extra, assembler text separated by
	// ";", which only the target reads. The operands are the preceding IRParam and IRFParam quads, in the
	// registers that a call would pass them in, and the result is that of a
	// call: Dst, or for a vector the object at Src2 (vectorgen.go).
	IRSimd

	// Atomic operations on the object of TypeHint that a pointer points to
	// (atomics.go). All are sequentially consistent.
	// IRAtomicLoad:  Dst = *Src1
	// IRAtomicStore: *Dst = Src1
	// IRAtomicRMW:   Dst = *Src1; *Src1 = Dst Extra Src2, where Extra is add,
	//                sub, or, and, xor, nand, or xchg for *Src1 = Src2
	// IRAtomicCAS:   if *Src1 == Dst then *Src1 = Src2; Dst = what *Src1 was
	// IRBarrier:     a full memory barrier
	IRAtomicLoad
	IRAtomicStore
	IRAtomicRMW
	IRAtomicCAS
	IRBarrier

	// Struct-to-struct copy (struct assignment: x = y).
	// Dst and Src1 are struct storage (AddrLocal/AddrGlobal) or hold its address.
	// Exactly Src2.IVal bytes are copied.
	IRStructCopy

	// Bit-manipulation intrinsics — emit inline ARM64 instructions.
	// Src1 is the input value. Dst receives the result (TypeInt).
	// For IRCLZ/IRCTZ of 32-bit __builtin_clz (non-l/ll): TypeHint==TypeUnsignedInt
	//   signals that the upper 32 bits must be zeroed before CLZ (GCC compat).
	IRCLZ      // count leading zeros  — ARM64: CLZ Xd, Xn (or Wd, Wn for 32-bit)
	IRCTZ      // count trailing zeros — ARM64: RBIT Xd, Xn; CLZ Xd, Xd
	IRPopcount // population count     — ARM64: FMOV D0,X0; CNT V0.8B,V0.8B; ADDV B0,V0.8B; UMOV X0,V0.B[0]
	IRFfs      // find first set bit   — ARM64: CMP X0,#0; RBIT X1,X0; CLZ X1,X1; ADD X1,X1,#1; CSEL X0,XZR,X1,EQ
	IRTrap     // __builtin_trap(): BRK #1000

	// An asm statement (asmstmt.go): Src2 is the number of a general register.
	// Between the first IRRegLoad and the last IRRegStore of a statement there
	// is no other operation.
	IRRegLoad  // register = Src1, 64 bits
	IRAsm      // the instructions in Extra
	IRRegStore // Dst = register, 64 bits
	IRVecLoad  // SIMD&FP register number Src2 = the object of type TypeHint at the address Src1
	IRVecStore // the object = the register

	// ── 128-bit integer arithmetic ─────────────────────────────────────────────
	// All Dst, Src1, Src2 refer to the lo-half IRAddr of a 128-bit local.
	// elfgen derives the hi-half address as offsets[addr.Name] + 8.

	// Arithmetic (result is 128-bit)
	IR128Add  // Dst = Src1 + Src2   (ADDS lo; ADC hi)
	IR128Sub  // Dst = Src1 - Src2   (SUBS lo; SBC hi)
	IR128Mul  // Dst = Src1 * Src2   (MUL lo; UMULH/SMULH hi for unsigned/signed)
	IR128And  // Dst = Src1 & Src2   (AND both halves)
	IR128Or   // Dst = Src1 | Src2   (ORR both halves)
	IR128Xor  // Dst = Src1 ^ Src2   (EOR both halves)
	IR128Neg  // Dst = -Src1         (NEGS lo; NGC hi)

	// Shifts — Src2 is the shift count, a 64-bit integer
	IR128Shl  // Dst = Src1 << Src2  (logical left)
	IR128LShr // Dst = Src1 >> Src2  (logical right, for unsigned)
	IR128AShr // Dst = Src1 >> Src2  (arithmetic right, for signed)

	// Comparisons → 32-bit int result (0 or 1)
	IR128Eq  // Dst = (Src1 == Src2)   signed/unsigned same
	IR128Ne  // Dst = (Src1 != Src2)
	IR128ULt // Dst = (Src1 < Src2)    unsigned
	IR128ULe // Dst = (Src1 <= Src2)   unsigned
	IR128UGt // Dst = (Src1 > Src2)    unsigned
	IR128UGe // Dst = (Src1 >= Src2)   unsigned
	IR128SLt // Dst = (Src1 < Src2)    signed (hi half is sign-extended)
	IR128SLe // Dst = (Src1 <= Src2)   signed
	IR128SGt // Dst = (Src1 > Src2)    signed
	IR128SGe // Dst = (Src1 >= Src2)   signed

	// Copy
	IR128Copy // Dst = Src1  (copies both halves)

	// Widening / narrowing casts
	IR128FromI64 // Dst (128-bit) = sign_extend(Src1 (int64)): lo = Src1; hi = ASR Src1, 63
	IR128FromU64 // Dst (128-bit) = zero_extend(Src1 (uint64)): lo = Src1; hi = 0
	IR64From128  // Dst (int64/uint64) = Src1_lo  (narrow; hi discarded)

	// 128-bit integer ↔ floating point
	IRI128ToFP // Dst (FP) = Src1 (signed 128-bit), rounded once to type TypeHint
	IRU128ToFP // Dst (FP) = Src1 (unsigned 128-bit), rounded once to type TypeHint
	IRFPTo128  // Dst (128-bit) = Src1 (FP), truncated toward zero

	// Stack allocation for alloca() and variable-length arrays.
	// Src1 = byte count. Dst = frame slot that receives the allocated pointer.
	// The function's HasVLA flag is set so FP-relative addressing is used.
	IRAllocaAlloc
	IRStackSave    // Dst = SP
	IRStackRestore // SP = Src1; nothing if Src1 is absent

	// __builtin_setjmp and __builtin_longjmp (setjmpbuiltin.go).
	IRSaveRegs    // the local Src1 = the registers that a function preserves
	IRRestoreRegs // and back
	IRNonlocalGoto // go to the label Extra of an enclosing function (nestedgen.go)
	IRTrampoline   // write the trampoline of the nested function Extra into the local Dst
	IRLongjmp     // FP and SP = the words 0 and 2 at Src1; continue at word 1

	// Byte-swap (bswap) intrinsics — emit REV16/REV32/REV64 instructions.
	// Src1 = input value. Dst = result.
	// TypeHint distinguishes: TypeUnsignedShort=16-bit, TypeUnsignedInt=32-bit, TypeUnsignedLong=64-bit.
	IRBswap

	// Floating-point classification and manipulation intrinsics.
	// IRFIsNaN:    Dst(int) = 1 if Src1(double) is NaN, else 0.
	//              ARM64: FCMP Dn,Dn; CSET Xd,VS
	// IRFBits:     Dst(long) = the bits of Src1(double).
	//              ARM64: FMOV Xd,Dn
	// IRFCopySign: Dst(double) = magnitude of Src1 with sign of Src2.
	//              ARM64: bit-level sign-bit splice via FMOV(to GP), AND/ORR masks, FMOV(from GP)
	IRFIsNaN
	IRFBits
	IRFCopySign
	IRFAbs    // Dst(double) = |Src1|; ARM64: FABS
	IRFMaxNum // Dst(double) = the larger of Src1 and Src2, a number over a NaN; ARM64: FMAXNM

	irOpCount // the number of opcodes: frameshare.go says of each what it reads and writes
)

// AddrKind identifies what an IR address refers to.
type AddrKind int

const (
	AddrNone   AddrKind = iota // unused / void
	AddrConst                  // integer constant (IVal)
	AddrTemp                   // compiler-generated temporary (Name = "tN")
	AddrLocal                  // local variable or parameter (Name = identifier)
	AddrGlobal                 // global variable (Name = identifier)
	AddrFConst                 // floating-point constant (FVal = value, Name = pool label)
)

// IRAddr is one operand in a three-address IR instruction.
type IRAddr struct {
	Kind AddrKind
	IVal int     // for AddrConst
	FVal quad   // for AddrFConst
	Name string  // for AddrTemp, AddrLocal, AddrGlobal, AddrFConst (pool label)
}

func (a IRAddr) String() string {
	switch a.Kind {
	case AddrNone:
		return "_"
	case AddrConst:
		return fmt.Sprintf("%d", a.IVal)
	case AddrFConst:
		return fmt.Sprintf("%v(%s)", a.FVal, a.Name)
	default:
		return a.Name
	}
}

// Quad is one three-address IR instruction.
type Quad struct {
	Op        IROpCode
	Dst       IRAddr
	Src1      IRAddr
	Src2      IRAddr
	Extra     string   // label name (IRLabel/IRJump/IRJumpT/IRJumpF) or function name (IRCall/IREnter)
	TypeHint  TypeKind // for loads and stores: the object's type; for IRCall/IRReturn: TypeStruct signals struct-by-value; for integer arithmetic: the narrow type to extend the result from; for FP arithmetic: TypeFloat rounds the result to single
	StructTag string   // non-empty when TypeHint == TypeStruct: the struct type name for size lookup
	Quiet     bool     // for IRFLt, IRFLe, IRFGt, IRFGe: a quiet NaN raises no exception; for IRFuncAddr: of the code, not of a trampoline; for IRParam, IRFParam: an argument that the "..." of a variadic function takes
}

// IRGlobal describes one global variable declaration.
type IRGlobal struct {
	Name       string
	IsArr      bool
	IsPtr      bool    // true for TypePtr globals
	IsStruct   bool    // true for TypeStruct globals
	Pointee    *CType  // non-nil when IsPtr: full pointee type
	StructTag  string  // struct type name (when IsStruct)
	IsExtern    bool   // true for extern-declared globals (no storage allocated)
	IsStatic    bool   // true for static globals (internal linkage; STB_LOCAL in ELF)
	IsWeak      bool   // true for __attribute__((weak)) globals
	IsThread    bool   // thread-local: storage is a template in .tdata or .tbss
	SectionName string // non-empty for __attribute__((section("name")))
	ReadOnly    bool   // const-qualified: in a section that is not writable (rodata.go)
	Align       int    // required alignment in bytes
	Type        TypeKind // declared type: gives the width of loads and stores of a scalar
	Size        int      // size in bytes
	InitData   []byte // byte-buffer constant initializer (struct/array init list; nil = zero-filled)
	InitRelocs []InitReloc // pointer relocations within InitData (string literals, etc.)
	Debug      *debugVar   // with -g, of a variable of the program (debugtypes.go)
}

// InitReloc records that the address of Label should be stored at ByteOff
// within a global's InitData during _start initialization.
type InitReloc struct {
	ByteOff int    // byte offset within the global's storage
	Label   string // label whose address should be stored (e.g. "str0")
	Addend  int64  // constant addend (e.g. for &arr[i] - N)
	Code    string // if not "", store the address of this IR label in the function Label
	// If not "", an IR label in the function Label, as Code is: what is
	// stored, in Size bytes, is the distance from Minus to Code plus Addend.
	Minus string
	Size  int
}

// IRLocal describes one local variable in a function (not a parameter).
type IRLocal struct {
	Name      string
	Type      TypeKind // declared type: gives the width of loads and stores of a scalar
	StructTag string   // struct type name, when Type is TypeStruct
	Size      int      // size in bytes
	Align     int      // required alignment in bytes
	Inline    bool     // aggregate or 16-byte scalar: an operand naming it means its address
	IsVLA     bool     // the slot holds the address of storage allocated at run time

	// A local that may share its storage is used, by name or through a
	// pointer, by the quads from Born up to Dies only (frameshare.go). Dies
	// is 0 for every other local.
	Born, Dies int
}

// IRFunc is the IR for one function.
type IRFunc struct {
	Name            string
	ReturnType      TypeKind   // return type (TypeVoid if void)
	ReturnPointee   *CType     // non-nil when ReturnType == TypePtr: full pointee type
	ReturnStructTag string     // non-empty when ReturnType == TypeStruct: struct type name
	Params          []string   // parameter names in declaration order (no "..." marker)
	ParamType       []TypeKind // corresponding types
	ParamPointee    []*CType   // per-param pointee CType (nil for non-pointer params)
	ParamStructTag  []string   // parallel to ParamType; non-empty when ParamType[i]==TypeStruct
	IsVariadic   bool       // true if this function accepts variadic arguments
	HasVLA       bool       // true if any local is a VLA (requires FP-relative frame addressing)
	Align int // of the first instruction's address: funcalign.go
	Instrumented bool // calls the hooks of -finstrument-functions: instrument.go
	ReturnsTwice bool       // calls setjmp, vfork or another function that returns twice: no storage is shared
	IsStatic     bool       // true for static functions (internal linkage; STB_LOCAL in ELF)
	IsWeak       bool       // true for __attribute__((weak)) functions
	SectionName  string     // non-empty for __attribute__((section("name")))
	Locals       []IRLocal  // local variables declared inside the function body
	Quads        []Quad
	Debug        *funcDebug // nil without -g (debugline.go)
	nest         *nestInfo // of a function nested in another or with one in it (nested.go)
}

// IRStrLit is one string literal in the rodata section.
type IRStrLit struct {
	Label   string   // synthetic label (e.g. "str0")
	Content string   // the object's bytes less the last, which is 0 (see scanString)
	Elem    TypeKind // element type
}

// IRFConst is one floating-point constant in the literal pool.
type IRFConst struct {
	Label string  // synthetic pool label (e.g. "fc0")
	Value quad   // one that its type has
}

// IRProgram is the complete IR for a program.
// IRAlias records one __attribute__((alias("target"))) declaration.
// The alias symbol will be emitted in the ELF object with the same value
// and section as the target, rather than as an undefined (SHN_UNDEF) reference.
type IRAlias struct {
	Name     string // the alias symbol name
	Target   string // the target symbol name (must be defined in the same translation unit)
	IsStatic bool
}

type IRProgram struct {
	Globals    []IRGlobal
	Funcs      []*IRFunc
	Aliases    []IRAlias  // __attribute__((alias(...))) declarations
	Werror     bool       // a warning of genIR is an error
	SymAttrs   map[string]*SymbolAttrs // weak and visibility, by symbol name
	StrLits    []IRStrLit // string literals (rodata)
	FConsts    []IRFConst // floating-point constants (literal pool entries)
	FuncRefs   []string   // names of user functions whose addresses are taken (IRFuncAddr)
	StructDefs map[string]*StructDef // struct type definitions (from ast.go)
	FileAsm    []*asmText // asm at file scope (asmunit.go)
	Debug      *unitDebug // nil without -g (debugline.go)
	ExecStack  bool       // a function writes a trampoline on the stack (nestedgen.go)
	Asms       []*asmText // asm statements that the assembler of the file has: IRAsm with Src2 n is Asms[n-1]
}
