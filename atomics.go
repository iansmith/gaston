// atomics.go — the __sync_ and __atomic_ builtins of gcc, expanded inline.
//
// Every name gcc documents is here: the type-generic forms, which take their
// operand size from the type the first argument points to; the forms ending
// in _1, _2, _4 and _8, which work on an unsigned integer of that many bytes
// whatever the pointer; and the generic __atomic_load, __atomic_store,
// __atomic_exchange and __atomic_compare_exchange, which pass values by
// pointer and work on any object of 1, 2, 4 or 8 bytes. An object of any other
// size needs a lock, which gcc leaves to libatomic; gaston has no libatomic,
// so such a call is a compile error. The one exception is gcc's too: the
// __sync_ forms work on __int128 (and have the names ending in _16), each as a
// loop around the 16-byte compare-and-swap helper, so
// __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16 is predefined.
//
// Loads and stores are LDAR and STLR. Exchange, fetch-and-modify and
// compare-and-swap are calls to the helpers gcc calls by default (lseatomics.go),
// which use the ARMv8.1 instructions where the processor has them and
// otherwise a loop of LDAXR, the operation, STLXR and a branch back if the
// store did not take place; NAND, which has no instruction, is that loop
// inline. Between LDAXR and STLXR there are only register operations and
// branches. Every operation is sequentially consistent, the strongest of the
// memory orders, so the order arguments are evaluated and otherwise not used;
// a compare and exchange is always the strong one. The __sync_ forms are
// followed by a full barrier.
//
// semcheck.go calls checkAtomic for a call of one of the names, unless the
// program has declared the name as a function of another type
// (declareAtomicName, atomicBuiltin); checkAtomic marks the call
// (Node.AtomicCall), irgen.go calls genAtomic for a marked call, and elfgen.go
// calls emitAtomic for the operations of the IR.
package main

import (
	"fmt"
	"strings"
)

type atomicForm int

const (
	atomLoad     atomicForm = iota // the value of the object
	atomStore                      // stores a value, 0 if there is none
	atomRMW                        // replaces the object by "old op value"; the result is the old value
	atomRMWNew                     // the same; the result is the new value
	atomCAS                        // stores a value if the object has the expected one
	atomBarrier                    // a full barrier
	atomNothing                    // __atomic_signal_fence: one thread needs no barrier
	atomLockFree                   // whether an object of a size is handled without a lock
)

// atomicBuiltin describes one name. args has one letter for each argument:
//
//	p  a pointer to the object
//	v  a value, converted to the type of the object
//	q  a pointer to a value
//	e  a pointer to the expected value, which receives the object's on failure
//	r  a pointer to where the result is stored
//	o  a number that is evaluated and not used: a memory order, or "weak"
//	z  a size
//	a  the address of an object, or 0
type atomicBuiltin struct {
	name    string
	form    atomicForm
	op      string // of atomRMW and atomRMWNew: add, sub, or, and, xor, nand, xchg
	args    string
	result  byte // T the type of the object, b _Bool, v void
	barrier bool // a __sync_ name: a full barrier follows
	sync    bool // a __sync_ name: it also works on 16 bytes
	size    int  // of a name ending in _1, _2, _4 or _8; else the pointer decides
	bytes   bool // the object is of any type with a size of 1, 2, 4 or 8 bytes
	flag    bool // the object is one byte whatever the pointer
}

var atomicBuiltins = func() map[string]*atomicBuiltin {
	m := make(map[string]*atomicBuiltin)
	add := func(name string, b atomicBuiltin) {
		b.name = name
		m[name] = &b
	}
	// sized also adds the names for 1, 2, 4, 8 and 16 bytes. Those of the
	// __atomic_ forms for 16 are names only: a call is an error.
	sized := func(name string, b atomicBuiltin) {
		add(name, b)
		for _, size := range []int{1, 2, 4, 8, 16} {
			b.size = size
			add(fmt.Sprintf("%s_%d", strings.TrimSuffix(name, "_n"), size), b)
		}
	}
	for _, op := range []string{"add", "sub", "or", "and", "xor", "nand"} {
		sized("__sync_fetch_and_"+op, atomicBuiltin{form: atomRMW, op: op, args: "pv", result: 'T', barrier: true, sync: true})
		sized("__sync_"+op+"_and_fetch", atomicBuiltin{form: atomRMWNew, op: op, args: "pv", result: 'T', barrier: true, sync: true})
		sized("__atomic_fetch_"+op, atomicBuiltin{form: atomRMW, op: op, args: "pvo", result: 'T'})
		sized("__atomic_"+op+"_fetch", atomicBuiltin{form: atomRMWNew, op: op, args: "pvo", result: 'T'})
	}
	sized("__sync_bool_compare_and_swap", atomicBuiltin{form: atomCAS, args: "pvv", result: 'b', barrier: true, sync: true})
	sized("__sync_val_compare_and_swap", atomicBuiltin{form: atomCAS, args: "pvv", result: 'T', barrier: true, sync: true})
	sized("__sync_lock_test_and_set", atomicBuiltin{form: atomRMW, op: "xchg", args: "pv", result: 'T', barrier: true, sync: true})
	sized("__sync_lock_release", atomicBuiltin{form: atomStore, args: "p", result: 'v', sync: true})
	add("__sync_synchronize", atomicBuiltin{form: atomBarrier, result: 'v'})

	sized("__atomic_load_n", atomicBuiltin{form: atomLoad, args: "po", result: 'T'})
	sized("__atomic_store_n", atomicBuiltin{form: atomStore, args: "pvo", result: 'v'})
	sized("__atomic_exchange_n", atomicBuiltin{form: atomRMW, op: "xchg", args: "pvo", result: 'T'})
	sized("__atomic_compare_exchange_n", atomicBuiltin{form: atomCAS, args: "pevooo", result: 'b'})
	add("__atomic_load", atomicBuiltin{form: atomLoad, args: "pro", result: 'v', bytes: true})
	add("__atomic_store", atomicBuiltin{form: atomStore, args: "pqo", result: 'v', bytes: true})
	add("__atomic_exchange", atomicBuiltin{form: atomRMW, op: "xchg", args: "pqro", result: 'v', bytes: true})
	add("__atomic_compare_exchange", atomicBuiltin{form: atomCAS, args: "peqooo", result: 'b', bytes: true})
	add("__atomic_test_and_set", atomicBuiltin{form: atomRMW, op: "xchg", args: "po", result: 'b', flag: true})
	add("__atomic_clear", atomicBuiltin{form: atomStore, args: "po", result: 'v', flag: true})
	add("__atomic_thread_fence", atomicBuiltin{form: atomBarrier, args: "o", result: 'v'})
	add("__atomic_signal_fence", atomicBuiltin{form: atomNothing, args: "o", result: 'v'})
	add("__atomic_always_lock_free", atomicBuiltin{form: atomLockFree, args: "za", result: 'b'})
	add("__atomic_is_lock_free", atomicBuiltin{form: atomLockFree, args: "za", result: 'b'})
	return m
}()

// atomicUnsigned is the unsigned integer type of size bytes.
func atomicUnsigned(size int) TypeKind {
	switch size {
	case 1:
		return TypeUnsignedChar
	case 2:
		return TypeUnsignedShort
	case 4:
		return TypeUnsignedInt
	case 16:
		return TypeUint128
	}
	return TypeUnsignedLong
}

// atomicInline reports whether an object of size bytes is handled inline.
func atomicInline(size int) bool { return size == 1 || size == 2 || size == 4 || size == 8 }

// atomicObject returns the type as which the call n of b works on its object,
// nil if b has none, or what is wrong with the first argument.
func atomicObject(n *Node, b *atomicBuiltin, defs map[string]*StructDef) (obj *CType, problem string) {
	if !strings.HasPrefix(b.args, "p") {
		return nil, ""
	}
	if len(n.Children) == 0 {
		return nil, "no arguments"
	}
	ptr := decay(typeOf(n.Children[0]))
	if (ptr.Kind != TypePtr && ptr.Kind != TypeCharPtr) || ptr.Pointee == nil || ptr.Pointee.IsFuncType {
		return nil, "argument 1 is not a pointer to an object"
	}
	switch {
	case b.flag:
		return leafCType(TypeUnsignedChar), ""
	case b.size == 16 && !b.sync:
		return nil, needsLibatomic(16)
	case b.size != 0:
		return leafCType(atomicUnsigned(b.size)), ""
	}
	t := ptr.Pointee
	size, _, err := layoutOf(t, defs)
	switch {
	case t.Kind == TypeVoid || err != nil:
		return nil, "argument 1 points to a type without a size"
	case !b.bytes && !isIntegerType(t.Kind) && !isPtrType(t.Kind):
		return nil, "argument 1 points to neither an integer nor a pointer"
	case !b.bytes && t.Kind == TypeBool && b.op != "" && b.op != "xchg":
		return nil, "argument 1 points to a _Bool, which has no arithmetic"
	case b.sync && is128(t.Kind):
		// As in gcc, which has a 16-byte compare-and-swap.
	case !atomicInline(size):
		return nil, needsLibatomic(size)
	case b.bytes:
		return leafCType(atomicUnsigned(size)), ""
	}
	return unqualified(t), ""
}

// ── a declaration of a builtin's name ────────────────────────────────────────
//
// A program may declare a function with the name of a builtin, as it may for
// any function the compiler knows. gcc compares the declaration with the type
// it has for the builtin. A declaration that is close to it changes nothing:
// libatomic's "void __atomic_load(size_t, void *, void *, int)" is such a
// one, because that is the type gcc gives the generic __atomic_load, and calls
// keep the builtin's three arguments. Any other declaration takes the
// builtin's place from there on (gcc warns: "conflicting types for built-in
// function"): the name is then the program's function, and calls are ordinary
// calls of it. gaston does the same.

// protoType is one type of a builtin's prototype.
type protoType struct {
	kind byte // v void, p a pointer to void, i an integer of size bytes
	size int
	text string
}

var (
	protoVoid = protoType{'v', 0, "void"}
	protoPtr  = protoType{'p', 8, "volatile void *"}
	protoBool = protoType{'i', 1, "_Bool"}
	protoInt  = protoType{'i', 4, "int"}
	protoSize = protoType{'i', 8, "long unsigned int"}
)

func protoUnsigned(size int) protoType {
	return protoType{'i', size, map[int]string{1: "unsigned char", 2: "short unsigned int", 4: "unsigned int",
		8: "long unsigned int", 16: "__int128 unsigned"}[size]}
}

// prototype returns the type gcc has for b. The type-generic builtins, which
// take their operand type from the call, have none: generic is set.
func (b *atomicBuiltin) prototype() (ret protoType, params []protoType, generic bool) {
	ret = protoVoid
	if b.result == 'b' {
		ret = protoBool
	}
	switch {
	case b.bytes:
		// As libatomic declares them: the size comes first, and the compare
		// and exchange has no "weak".
		params = []protoType{protoSize}
		orders := strings.Count(b.args, "o")
		if b.form == atomCAS {
			orders--
		}
		for range strings.TrimRight(b.args, "o") {
			params = append(params, protoPtr)
		}
		for ; orders > 0; orders-- {
			params = append(params, protoInt)
		}
		return ret, params, false
	case b.size == 0 && !b.flag && strings.HasPrefix(b.args, "p"):
		return ret, nil, true
	}
	if b.result == 'T' {
		ret = protoUnsigned(b.size)
	}
	for i, role := range b.args {
		switch role {
		case 'p', 'e', 'a':
			params = append(params, protoPtr)
		case 'v':
			params = append(params, protoUnsigned(b.size))
		case 'z':
			params = append(params, protoSize)
		case 'o':
			if b.form == atomCAS && b.args[i-1] == 'v' {
				params = append(params, protoBool) // weak
			} else {
				params = append(params, protoInt)
			}
		}
	}
	return ret, params, false
}

// expects describes the prototype for a message.
func (b *atomicBuiltin) expects() string {
	ret, params, generic := b.prototype()
	if generic {
		return "a type-generic builtin, which has no prototype"
	}
	var list []string
	for _, p := range params {
		list = append(list, p.text)
	}
	if len(list) == 0 {
		list = []string{"void"}
	}
	return "'" + ret.text + "(" + strings.Join(list, ", ") + ")'"
}

// keeps reports whether the declared type fn leaves b in place: gcc's rule
// (match_builtin_function_types). The types need not be the same, but each
// must be of the same size and kind as the builtin's, a pointer must point to
// void (its qualifiers do not count), and the numbers of parameters agree. A
// declaration without a prototype must return the very type, and suits only
// parameters that the default promotions leave alone.
func (b *atomicBuiltin) keeps(fn *FuncType) bool {
	ret, params, generic := b.prototype()
	if generic {
		return fn.NoProto && fn.Ret != nil && fn.Ret.Kind == TypeVoid
	}
	close := func(want protoType, got *CType) bool {
		if got == nil {
			return false
		}
		switch want.kind {
		case 'v':
			return got.Kind == TypeVoid
		case 'p':
			return got.Kind == TypePtr && got.Pointee != nil && got.Pointee.Kind == TypeVoid
		}
		size, ok := scalarSize(got.Kind)
		return ok && isIntegerType(got.Kind) && got.Kind != TypeVoid && size == want.size
	}
	if fn.NoProto {
		for _, p := range params {
			if p.kind == 'i' && p.size < 4 {
				return false
			}
		}
		same := close(ret, fn.Ret)
		if same && ret.kind == 'i' {
			// Not merely close: the type itself.
			same = fn.Ret.Kind == atomicUnsigned(ret.size) || ret == protoBool && fn.Ret.Kind == TypeBool
		}
		return same
	}
	if fn.Variadic || len(fn.Params) != len(params) || !close(ret, fn.Ret) {
		return false
	}
	for i, p := range params {
		if !close(p, fn.Params[i]) {
			return false
		}
	}
	return true
}

// declareAtomicName is called for every declaration of a function: one that
// has the name of a builtin and another type gets gcc's warning.
func (st *symTable) declareAtomicName(sig *FuncSig) {
	if b := atomicBuiltins[sig.Name]; b != nil && sig.typ != nil && !b.keeps(sig.typ) {
		st.warn(fmt.Sprintf("conflicting types for built-in function '%s'; expected %s; the declaration takes its place", sig.Name, b.expects()))
	}
}

// atomicBuiltin returns the builtin that a call of name is: none once the
// program has declared the name with another type.
func (st *symTable) atomicBuiltin(name string) *atomicBuiltin {
	b := atomicBuiltins[name]
	if b == nil {
		return nil
	}
	if sig := st.funcs[name]; sig != nil && sig.typ != nil && !b.keeps(sig.typ) {
		return nil
	}
	return b
}

// needsLibatomic is the error for an object of a size that gcc leaves to
// libatomic.
func needsLibatomic(size int) string {
	also := ""
	if size == 16 {
		also = " (the __sync_ builtins work on __int128)"
	}
	return fmt.Sprintf("an object of %d bytes needs the locks of libatomic, which is not provided; 1, 2, 4 and 8 bytes are done inline%s", size, also)
}

// checkAtomic checks the call n of b and gives it its type.
func (st *symTable) checkAtomic(n *Node, b *atomicBuiltin, errs *[]string) TypeKind {
	n.AtomicCall = b
	fail := func(format string, args ...any) TypeKind {
		*errs = append(*errs, fmt.Sprintf("'%s': ", n.Name)+fmt.Sprintf(format, args...))
		n.Type = TypeInt
		return TypeInt
	}
	before := len(*errs)
	for _, arg := range n.Children {
		checkExpr(arg, st, errs)
	}
	if len(*errs) > before {
		n.Type = TypeInt
		return TypeInt
	}
	if len(n.Children) != len(b.args) {
		return fail("expects %d arguments, has %d", len(b.args), len(n.Children))
	}
	obj, problem := atomicObject(n, b, st.structDefs)
	if problem != "" {
		return fail("%s", problem)
	}
	if problem := b.checkNullptrArgs(n, obj); problem != "" {
		return fail("%s", problem)
	}
	for i, arg := range n.Children {
		ct := decay(typeOf(arg))
		switch b.args[i] {
		case 'v':
			if !isIntegerType(ct.Kind) && !isPtrType(ct.Kind) && !isFPType(ct.Kind) {
				return fail("argument %d is not a scalar", i+1)
			}
		case 'o':
			if !isIntegerType(ct.Kind) && !isFPType(ct.Kind) && !isNullptrT(ct) {
				return fail("argument %d is not a number", i+1)
			}
		case 'z':
			if !isIntegerType(ct.Kind) {
				return fail("argument %d is not an integer", i+1)
			}
		case 'a':
			if !isIntegerType(ct.Kind) && !isPtrType(ct.Kind) {
				return fail("argument %d is neither an address nor 0", i+1)
			}
		case 'q', 'e', 'r':
			if (ct.Kind != TypePtr && ct.Kind != TypeCharPtr) || ct.Pointee == nil || ct.Pointee.IsFuncType {
				return fail("argument %d is not a pointer to an object", i+1)
			}
			// A void pointer says nothing about the size; gcc's sized forms take one.
			if ct.Pointee.Kind == TypeVoid {
				break
			}
			size, _, err := layoutOf(ct.Pointee, st.structDefs)
			if err != nil || size != sizeofCT(obj, st.structDefs) {
				return fail("size mismatch in argument %d", i+1)
			}
		}
	}
	if b.form == atomLockFree {
		if v, ok := st.evalConst(n.Children[0]); ok && !v.isFP && !v.isAddr() {
			answer := 0
			if v.ival >= 0 && atomicInline(int(v.ival)) && st.atomicAligned(n.Children[1], int(v.ival)) {
				answer = 1
			}
			*n = Node{Kind: KindNum, Val: answer, Type: TypeInt, Pos: n.Pos}
			return TypeInt
		}
		if n.Name == "__atomic_always_lock_free" {
			return fail("the size is not a constant")
		}
	}
	switch b.result {
	case 'T':
		return setType(n, obj)
	case 'b':
		return setType(n, leafCType(TypeBool))
	}
	return setType(n, leafCType(TypeVoid))
}

// atomicAligned reports whether the object that the second argument of a
// lock-free query names is aligned for an access of size bytes: an exclusive
// access that is not aligned traps. As in gcc, 0 stands for an object of a
// type of that size, and otherwise the type decides that the address points
// to before any cast.
func (st *symTable) atomicAligned(addr *Node, size int) bool {
	if v, ok := st.evalConst(addr); ok && !v.isFP && !v.isAddr() && v.ival == 0 {
		return true
	}
	isPointer := func(n *Node) bool {
		ct := decay(typeOf(n))
		return (ct.Kind == TypePtr || ct.Kind == TypeCharPtr) && ct.Pointee != nil
	}
	if !isPointer(addr) {
		return true
	}
	for addr.Kind == KindCast && isPointer(addr.Children[0]) {
		addr = addr.Children[0]
	}
	to := decay(typeOf(addr)).Pointee
	if to.Kind == TypeVoid || to.Kind == TypeFuncPtr {
		return size == 1
	}
	_, align, err := layoutOf(to, st.structDefs)
	return err == nil && align >= size
}

// genAtomic emits the call n of b.
func (g *irGen) genAtomic(n *Node, b *atomicBuiltin) IRAddr {
	obj, _ := atomicObject(n, b, g.prog.StructDefs)
	kind := TypeVoid
	if obj != nil {
		kind = obj.Kind
	}
	args := make([]IRAddr, len(n.Children))
	for i, arg := range n.Children {
		switch b.args[i] {
		case 'v':
			// The operand can name a variable that is the object itself.
			args[i] = g.snapshot(g.genExprAs(arg, kind), kind)
		case 'z':
			args[i] = g.genExprAs(arg, TypeUnsignedLong)
		default:
			args[i] = g.genExpr(arg)
		}
	}
	// operand is the value that argument i holds or points to.
	operand := func(i int) IRAddr {
		if b.args[i] == 'v' {
			return args[i]
		}
		return g.loadMem(args[i], 0, kind)
	}

	if is128(kind) {
		return g.genAtomic16(b, kind, args)
	}

	var result IRAddr
	switch b.form {
	case atomBarrier:
		g.emit(Quad{Op: IRBarrier})
		return IRAddr{}
	case atomNothing:
		return IRAddr{}
	case atomLockFree:
		// The sizes done inline are the powers of two up to 8.
		size := args[0]
		pow2 := g.binTemp(IREq, g.binTemp(IRBitAnd, size, g.binTemp(IRSub, size, constAddr(1))), constAddr(0))
		inRange := g.binTemp(IRULt, g.binTemp(IRSub, size, constAddr(1)), constAddr(8))
		return g.binTemp(IRBitAnd, pow2, inRange)

	case atomLoad:
		result = g.newTemp()
		g.emit(Quad{Op: IRAtomicLoad, Dst: result, Src1: args[0], TypeHint: kind})

	case atomStore:
		val := constAddr(0)
		if i := strings.IndexAny(b.args, "vq"); i >= 0 {
			val = operand(i)
		}
		g.emit(Quad{Op: IRAtomicStore, Dst: args[0], Src1: val, TypeHint: kind})

	case atomRMW, atomRMWNew:
		val := constAddr(1) // __atomic_test_and_set
		if i := strings.IndexAny(b.args, "vq"); i >= 0 {
			val = operand(i)
		}
		result = g.newTemp()
		g.emit(Quad{Op: IRAtomicRMW, Dst: result, Src1: args[0], Src2: val, Extra: b.op, TypeHint: kind})
		if b.form == atomRMWNew {
			var after IRAddr
			switch b.op {
			case "add":
				after = g.binTemp(IRAdd, result, val)
			case "sub":
				after = g.binTemp(IRSub, result, val)
			case "or":
				after = g.binTemp(IRBitOr, result, val)
			case "xor":
				after = g.binTemp(IRBitXor, result, val)
			default: // and, nand
				after = g.binTemp(IRBitAnd, result, val)
				if b.op == "nand" {
					not := g.newTemp()
					g.emit(Quad{Op: IRBitNot, Dst: not, Src1: after})
					after = not
				}
			}
			result = g.canonical(after, kind)
		}
		if b.flag {
			result = g.binTemp(IRNe, result, constAddr(0))
		}

	case atomCAS:
		expected, desired := operand(1), operand(2)
		old := g.newTemp()
		g.emit(Quad{Op: IRCopy, Dst: old, Src1: expected})
		g.emit(Quad{Op: IRAtomicCAS, Dst: old, Src1: args[0], Src2: desired, TypeHint: kind})
		swapped := g.binTemp(IREq, old, expected)
		if b.args[1] == 'e' {
			done := g.newLabel()
			g.emit(Quad{Op: IRJumpT, Src1: swapped, Extra: done})
			g.storeMem(args[1], 0, kind, old)
			g.emitLabel(done)
		}
		result = old
		if b.result == 'b' {
			result = swapped
		}
	}
	if b.barrier {
		g.emit(Quad{Op: IRBarrier})
	}
	if i := strings.IndexByte(b.args, 'r'); i >= 0 {
		g.storeMem(args[i], 0, kind, result)
	}
	if b.result == 'v' {
		return IRAddr{}
	}
	return result
}

// genAtomic16 emits a __sync_ builtin on an __int128: the compare-and-swap
// itself, or, as gcc does it, a loop that reads the object, computes what it
// is to hold and swaps that in unless the object has changed. The helper is
// the _sync one, which includes the barrier. args are the pointer and the
// operands, each a 16-byte slot.
func (g *irGen) genAtomic16(b *atomicBuiltin, kind TypeKind, args []IRAddr) IRAddr {
	ptr := args[0]
	// swap stores desired if the object equals seen, which receives what the
	// object held.
	swap := func(seen, desired IRAddr) {
		g.emit(Quad{Op: IRAtomicCAS, Dst: seen, Src1: ptr, Src2: desired, TypeHint: kind})
	}
	if b.form == atomCAS {
		expected, desired := args[1], args[2]
		old := g.snapshot(expected, kind)
		swap(old, desired)
		if b.result == 'b' {
			return g.gen128Arith("==", kind, old, expected)
		}
		return old
	}

	seen := g.alloc128Slot()
	g.emit(Quad{Op: IRStructCopy, Dst: seen, Src1: ptr, Src2: constAddr(16)})
	retry := g.newLabel()
	g.emitLabel(retry)
	old := g.snapshot(seen, kind)
	var next IRAddr
	switch {
	case b.form == atomStore: // __sync_lock_release
		next = g.widen128(constAddr(0), TypeInt)
	case b.op == "xchg":
		next = args[1]
	case b.op == "add":
		next = g.gen128Arith("+", kind, old, args[1])
	case b.op == "sub":
		next = g.gen128Arith("-", kind, old, args[1])
	case b.op == "or":
		next = g.gen128Arith("|", kind, old, args[1])
	case b.op == "xor":
		next = g.gen128Arith("^", kind, old, args[1])
	case b.op == "and":
		next = g.gen128Arith("&", kind, old, args[1])
	case b.op == "nand":
		ones := g.widen128(constAddr(-1), TypeInt)
		next = g.gen128Arith("^", kind, g.gen128Arith("&", kind, old, args[1]), ones)
	default:
		panic("irgen: " + b.name + " on 16 bytes")
	}
	swap(seen, next)
	g.emit(Quad{Op: IRJumpT, Src1: g.gen128Arith("!=", kind, seen, old), Extra: retry})
	switch b.form {
	case atomStore:
		return IRAddr{}
	case atomRMWNew:
		return next
	}
	return old
}

// ── instructions ─────────────────────────────────────────────────────────────

// atomicSize is the size field of an exclusive or ordered access.
func atomicSize(size int) uint32 {
	switch size {
	case 1:
		return 0 << 30
	case 2:
		return 1 << 30
	case 4:
		return 2 << 30
	case 8:
		return 3 << 30
	}
	return encFail("atomic access of %d bytes", size)
}

// encLDAXRn encodes LDAXR{B,H} Wt, [Xn], LDAXR Wt, [Xn] or LDAXR Xt, [Xn]:
// the load of size bytes that starts an exclusive sequence; it zero-extends.
func encLDAXRn(size, rt, rn int) uint32 {
	return 0x085FFC00 | atomicSize(size) | reg(rn)<<5 | reg(rt)
}

// encSTLXRn encodes STLXR{B,H} Ws, Wt, [Xn] and its 4 and 8 byte forms: the
// store that ends an exclusive sequence. Ws receives 0 if it took place, else
// 1; it must differ from Rt and Xn.
func encSTLXRn(size, rs, rt, rn int) uint32 {
	if rs == rt || rs == rn {
		return encFail("STLXR: the status register is an operand")
	}
	return 0x0800FC00 | atomicSize(size) | reg(rs)<<16 | reg(rn)<<5 | reg(rt)
}

// encLDARn encodes LDAR{B,H} Wt, [Xn] and its 4 and 8 byte forms.
func encLDARn(size, rt, rn int) uint32 {
	return 0x08DFFC00 | atomicSize(size) | reg(rn)<<5 | reg(rt)
}

// encSTLRn encodes STLR{B,H} Wt, [Xn] and its 4 and 8 byte forms.
func encSTLRn(size, rt, rn int) uint32 {
	return 0x089FFC00 | atomicSize(size) | reg(rn)<<5 | reg(rt)
}

// emitAtomic emits IRAtomicLoad, IRAtomicStore, IRAtomicRMW, IRAtomicCAS and
// IRBarrier. Exchange, fetch-and-modify and compare-and-swap are calls to the
// helpers of lseatomics.go, which leave the previous value in x0, or the
// instructions that those helpers choose (emitAtomicCall). Where an
// exclusive sequence is inline, the operands are in registers before it
// starts: a load or store inside one could end it every time.
func (g *elfGen) emitAtomic(q Quad) {
	if q.Op == IRBarrier {
		g.cb.emit(encDMBISH())
		return
	}
	if q.Op == IRAtomicCAS && is128(q.TypeHint) {
		// x0, x1 = expected, x2, x3 = new, x4 = address; the result is in x0
		// and x1, with the ordering of the __sync_ forms.
		g.load128(q.Dst, regX0, regX1)
		g.load128(q.Src2, regX2, regX3)
		g.load(q.Src1, regX4)
		g.emitCAS16()
		g.store128(regX0, regX1, q.Dst)
		return
	}
	size := memSize(q.TypeHint)
	switch q.Op {
	case IRAtomicLoad:
		g.load(q.Src1, regX1)
		g.cb.emit(encLDARn(size, regX0, regX1))

	case IRAtomicStore:
		g.load(q.Dst, regX1)
		g.load(q.Src1, regX2)
		g.cb.emit(encSTLRn(size, regX2, regX1))
		return

	case IRAtomicRMW:
		g.load(q.Src1, regX1)
		if q.Extra == "nand" {
			// No instruction does this, so no helper either (as in gcc).
			g.load(q.Src2, regX2)
			retry := g.newLabel()
			g.cb.defineLabel(retry)
			g.cb.emit(encLDAXRn(size, regX0, regX1))
			g.cb.emit(encAND(regX3, regX0, regX2))
			g.cb.emit(encMVN(regX3, regX3))
			g.cb.emit(encSTLXRn(size, regX4, regX3, regX1))
			g.cb.emitCBNZ(regX4, retry)
			break
		}
		// The helpers take the operand in x0 and the address in x1.
		g.load(q.Src2, regX0)
		switch q.Extra {
		case "xchg":
			g.emitAtomicCall("swp", size)
		case "add":
			g.emitAtomicCall("ldadd", size)
		case "sub":
			g.cb.emit(encNEG(regX0, regX0))
			g.emitAtomicCall("ldadd", size)
		case "or":
			g.emitAtomicCall("ldset", size)
		case "xor":
			g.emitAtomicCall("ldeor", size)
		case "and":
			g.cb.emit(encMVN(regX0, regX0))
			g.emitAtomicCall("ldclr", size) // clears the bits set in x0
		default:
			panic(fmt.Sprintf("elfgen: atomic operation %q in %s", q.Extra, g.fn.Name))
		}

	case IRAtomicCAS:
		// x0 = expected, x1 = new, x2 = address; the helper compares the
		// object's bytes only.
		g.load(q.Src1, regX2)
		g.load(q.Dst, regX0)
		g.load(q.Src2, regX1)
		g.emitAtomicCall("cas", size)
	}
	g.extend(regX0, q.TypeHint)
	g.store(regX0, q.Dst)
}
