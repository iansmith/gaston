package main

import (
	"fmt"
	"strings"
)

// loopLabels holds the break/continue targets for one loop level.
// isSwitch is true for switch statements: in C, `continue` inside a switch
// targets the enclosing loop, not the switch itself.
type loopLabels struct {
	breakLabel    string
	continueLabel string
	isSwitch      bool
}

// irGen holds state for IR generation from a type-checked AST.
type irGen struct {
	prog            *IRProgram
	fn              *IRFunc // current function being generated
	globals         map[string]*IRGlobal
	locals          map[string]localInfo
	funcNames       map[string]bool   // names of user-defined functions (for IRFuncAddr detection)
	tempN           int
	labelN          int
	loopStack       []loopLabels
	currentFuncName string
	staticLocals    map[string]string // local name → mangled global name
	caseLabels      map[*Node]string  // KindCase node → label of its statement
	staticLits      map[*Node]string  // compound literals with static storage → global name
}

// localInfo tracks what we know about a local name during IR gen.
type localInfo struct {
	isArray  bool // storage is inline (array, struct, 128-bit integer) or a VLA
	isParam  bool
	isStatic bool // true for static locals (allocated as globals)
}

func newIRGen() *irGen {
	return &irGen{
		prog:           &IRProgram{StructDefs: map[string]*StructDef{vaListTag: vaListDef()}},
		globals:        make(map[string]*IRGlobal),
		funcNames:      make(map[string]bool),
		caseLabels:     make(map[*Node]string),
		staticLits:     make(map[*Node]string),
	}
}

func (g *irGen) newTemp() IRAddr {
	// Use "#t" prefix: '#' is not a valid C identifier character, so these
	// names can never collide with user-declared local variables (e.g. "t1").
	t := IRAddr{Kind: AddrTemp, Name: fmt.Sprintf("#t%d", g.tempN)}
	g.tempN++
	return t
}

func (g *irGen) newLabel() string {
	l := fmt.Sprintf("L%d", g.labelN)
	g.labelN++
	return l
}

func (g *irGen) emit(q Quad)        { g.fn.Quads = append(g.fn.Quads, q) }
func (g *irGen) emitLabel(l string) { g.emit(Quad{Op: IRLabel, Extra: l}) }
func (g *irGen) emitJump(l string)  { g.emit(Quad{Op: IRJump, Extra: l}) }

func (g *irGen) addrOf(name string) IRAddr {
	// Static locals are mapped to a mangled global name.
	if g.staticLocals != nil {
		if mangled, ok := g.staticLocals[name]; ok {
			return IRAddr{Kind: AddrGlobal, Name: mangled}
		}
	}
	if li, ok := g.locals[name]; ok {
		if li.isStatic {
			// Shouldn't reach here if staticLocals is set, but handle defensively.
			return IRAddr{Kind: AddrGlobal, Name: name}
		}
		return IRAddr{Kind: AddrLocal, Name: name}
	}
	return IRAddr{Kind: AddrGlobal, Name: name}
}

// newGlobal returns the storage description of the object declared by decl,
// without its initializer.
func (g *irGen) newGlobal(decl *Node, name string) *IRGlobal {
	ct := typeOf(decl)
	if ct.Kind == TypeIntArray && ct.Len < 0 && !decl.IsExtern {
		ct = arrayCType(ct.Pointee, 1) // tentative "T a[];" is completed as one element
	}
	size, align, err := layoutOf(ct, g.prog.StructDefs)
	if err != nil && !decl.IsExtern {
		panic(layoutError{fmt.Errorf("'%s': %v", decl.Name, err)})
	}
	if decl.Align > align {
		align = decl.Align
	}
	return &IRGlobal{
		Name:        name,
		Type:        ct.Kind,
		IsArr:       ct.Kind == TypeIntArray,
		IsPtr:       isPtrType(ct.Kind),
		IsStruct:    ct.Kind == TypeStruct,
		Pointee:     decl.Pointee,
		StructTag:   decl.StructTag,
		IsExtern:    decl.IsExtern,
		IsStatic:    decl.IsStatic,
		IsWeak:      decl.IsWeak,
		SectionName: decl.SectionName,
		Align:       align,
		Size:        size,
	}
}

// genIR traverses a type-checked AST and returns the IR program.
func genIR(prog *Node) *IRProgram {
	g := newIRGen()
	g.prog.SymAttrs = prog.SymAttrs

	// First pass: collect struct definitions (semcheck has reported any errors).
	var defErrs []string
	for _, decl := range prog.Children {
		if decl.Kind == KindStructDef {
			sd := buildStructDef(decl, &defErrs, g.prog.StructDefs)
			g.prog.StructDefs[sd.Name] = sd
		}
	}

	// Second pass: register global variable declarations.
	for _, decl := range prog.Children {
		if decl.Kind == KindVarDecl && !decl.IsConst {
			// Variable alias: register as extern for codegen but record the alias target
			// so objgen can emit a defined symbol instead of an SHN_UNDEF reference.
			// TypeFuncPtr means the alias target is a function (e.g. __typeof(free)).
			if decl.AliasTarget != "" {
				g.prog.Aliases = append(g.prog.Aliases, IRAlias{
					Name:   decl.Name,
					Target: decl.AliasTarget,
					IsFunc: decl.Type == TypeFuncPtr,
				})
				// Register as extern so code can reference it via pool/reloc.
				gbl := &IRGlobal{Name: decl.Name, IsExtern: true, Type: decl.Type, Size: 8, Align: 8}
				g.prog.Globals = append(g.prog.Globals, *gbl)
				g.globals[decl.Name] = gbl
				continue
			}
			g.addGlobal(decl, decl.Name)
		}
	}

	// Third pass: collect function names, then generate IR for each function.
	for _, decl := range prog.Children {
		if decl.Kind == KindFunDecl {
			g.funcNames[decl.Name] = true
			// Function alias: record for ELF symbol emission.
			if decl.AliasTarget != "" {
				g.prog.Aliases = append(g.prog.Aliases, IRAlias{
					Name:   decl.Name,
					Target: decl.AliasTarget,
					IsFunc: true,
				})
			}
		}
	}
	for _, decl := range prog.Children {
		if decl.Kind == KindFunDecl && !decl.IsExtern {
			g.genFunc(decl)
		}
	}
	return g.prog
}

// addGlobal allocates the object declared by decl, a file-scope variable, a
// static local or a static compound literal, under the given symbol name.
func (g *irGen) addGlobal(decl *Node, name string) {
	gbl := g.newGlobal(decl, name)
	if !decl.IsExtern && decl.Init != nil {
		g.genInitData(gbl, decl.Init)
	}
	g.prog.Globals = append(g.prog.Globals, *gbl)
	g.globals[name] = gbl
}

func (g *irGen) genFunc(n *Node) {
	g.fn = &IRFunc{Name: n.Name, ReturnType: n.Type, ReturnPointee: n.Pointee,
		ReturnStructTag: n.StructTag, IsStatic: n.IsStatic, IsWeak: n.IsWeak, SectionName: n.SectionName}
	g.tempN = 0
	g.labelN = 0
	g.locals = make(map[string]localInfo)
	g.currentFuncName = n.Name
	g.staticLocals = make(map[string]string)

	// A struct returned in memory: the caller passes the destination address in
	// X8, which any inner call clobbers, so it is saved in the frame on entry.
	if n.Type == TypeStruct && abiTypeOf(n.Type, n.StructTag, g.prog.StructDefs).byRef {
		g.addLocal("__x8_save", ptrCType(leafCType(TypeVoid)), 0)
	}

	nparams := len(n.Children) - 1
	realParams := 0
	for i := 0; i < nparams; i++ {
		p := n.Children[i]
		if p.Name == "..." {
			g.fn.IsVariadic = true
			continue
		}
		if size, _ := scalarSize(p.Type); p.Type == TypeStruct || size == 16 {
			// Too large for a parameter slot: storage is a local that the
			// prologue fills.
			g.addLocal(p.Name, typeOf(p), 0)
		} else {
			g.locals[p.Name] = localInfo{isParam: true}
		}
		g.fn.Params = append(g.fn.Params, p.Name)
		g.fn.ParamType = append(g.fn.ParamType, p.Type)
		g.fn.ParamPointee = append(g.fn.ParamPointee, p.Pointee)
		g.fn.ParamStructTag = append(g.fn.ParamStructTag, p.StructTag)
		realParams++
	}

	g.emit(Quad{Op: IREnter, Extra: n.Name,
		Src1: IRAddr{Kind: AddrConst, IVal: realParams}})

	body := n.Children[len(n.Children)-1]
	g.genCompound(body)

	// Implicit void return at end of function.
	g.emit(Quad{Op: IRReturn})
	g.prog.Funcs = append(g.prog.Funcs, g.fn)
}

func (g *irGen) genCompound(n *Node) {
	for _, child := range n.Children {
		if child.Kind == KindStructDef {
			// Inline struct/union type defined inside a function body.
			var defErrs []string // reported by semcheck
			sd := buildStructDef(child, &defErrs, g.prog.StructDefs)
			g.prog.StructDefs[sd.Name] = sd
			continue
		}
		if child.Kind == KindFunDecl {
			// Local function prototype — no codegen needed.
			continue
		}
		if child.Kind == KindVarDecl && child.IsConst {
			continue // const locals are folded away by semcheck; no storage needed
		}
		if child.Kind == KindVarDecl {
			// Static locals are allocated as globals with a mangled name.
			if child.IsStatic {
				mangledName := fmt.Sprintf("__static_%s_%s", g.currentFuncName, child.Name)
				g.staticLocals[child.Name] = mangledName
				g.locals[child.Name] = localInfo{isArray: child.Type == TypeIntArray, isStatic: true}
				g.addGlobal(child, mangledName)
				continue
			}
			ct := typeOf(child)
			if child.IsVLA {
				n := g.coerce(g.genExpr(child.Children[0]), child.Children[0].Type, TypeLong)
				size := g.addLocal(vlaSizeVar(child.Name), leafCType(TypeUnsignedLong), 0)
				g.emit(Quad{Op: IRCopy, Dst: size, Src1: g.scale(n, g.stride(ct.Pointee))})
				g.addVLA(child.Name, size)
				continue
			}
			addr := g.addLocal(child.Name, ct, child.Align)
			switch {
			case len(child.Children) == 0:
			case child.Init != nil && !(ct.Kind == TypeStruct && child.Children[0].Kind != KindInitList):
				g.genInitPlan(child.Init, g.aggregatePtr(addr))
			case ct.Kind == TypeStruct:
				g.storeLVal(lval{ct: ct, base: g.aggregatePtr(addr)}, g.genStructValue(child.Children[0]), TypeStruct)
			default:
				init := child.Children[0]
				g.storeLVal(lval{ct: ct, direct: addr}, g.genExpr(init), init.Type)
			}
		} else {
			g.genStmt(child)
		}
	}
}

// genStructValue evaluates a struct-typed expression and returns the address of
// its value.
func (g *irGen) genStructValue(n *Node) IRAddr {
	if n.Type != TypeStruct {
		panic(layoutError{fmt.Errorf("struct initialized or assigned from a non-struct expression")})
	}
	return g.genExpr(n)
}

func (g *irGen) genStmt(n *Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case KindExprStmt:
		if len(n.Children) > 0 {
			g.genExpr(n.Children[0])
		}
	case KindCompound:
		g.genCompound(n)
	case KindSelection:
		g.genIf(n)
	case KindIteration:
		g.genWhile(n)
	case KindFor:
		g.genFor(n)
	case KindDoWhile:
		g.genDoWhile(n)
	case KindSwitch:
		g.genSwitch(n)
	case KindCase:
		g.emitLabel(g.caseLabels[n])
		g.genStmt(n.Children[len(n.Children)-1])
	case KindBreak:
		if len(g.loopStack) == 0 {
			panic("break outside loop")
		}
		g.emitJump(g.loopStack[len(g.loopStack)-1].breakLabel)
	case KindContinue:
		// In C, `continue` targets the enclosing loop, skipping any
		// intervening switch statements on the loop stack.
		found := false
		for i := len(g.loopStack) - 1; i >= 0; i-- {
			if !g.loopStack[i].isSwitch {
				g.emitJump(g.loopStack[i].continueLabel)
				found = true
				break
			}
		}
		if !found {
			panic("continue outside loop")
		}
	case KindGoto:
		g.emitJump("user_" + n.Name)
	case KindIndirectGoto:
		addr := g.genExpr(n.Children[0])
		g.emit(Quad{Op: IRIndirectJump, Src1: addr})
	case KindLabel:
		g.emitLabel("user_" + n.Name)
		g.genStmt(n.Children[0])
	case KindReturn:
		if len(n.Children) > 0 && g.fn.ReturnType == TypeVoid {
			// "return void_expr;" in a void function: evaluate for side effects, then return.
			g.genExpr(n.Children[0])
			g.emit(Quad{Op: IRReturn})
			return
		}
		if len(n.Children) > 0 {
			// Struct-by-value return: emit IRReturn with TypeHint=TypeStruct.
			if g.fn.ReturnType == TypeStruct {
				g.emit(Quad{Op: IRReturn, TypeHint: TypeStruct,
					Src1: g.genStructValue(n.Children[0]), StructTag: g.fn.ReturnStructTag})
				return
			}
			v := g.coerce(g.genExpr(n.Children[0]), n.Children[0].Type, g.fn.ReturnType)
			g.emit(Quad{Op: IRReturn, Src1: v})
		} else {
			g.emit(Quad{Op: IRReturn})
		}
	case KindVarDecl, KindStructDef, KindFunDecl:
		// C99 declarations in statement position (e.g. inside switch cases).
		// Wrap in a synthetic compound and delegate to genCompound.
		synth := &Node{Kind: KindCompound, Children: []*Node{n}}
		g.genCompound(synth)
	}
}

func (g *irGen) genIf(n *Node) {
	elseLabel := g.newLabel()
	endLabel := g.newLabel()

	cond := g.genCond(n.Children[0])
	g.emit(Quad{Op: IRJumpF, Src1: cond, Extra: elseLabel})
	g.genStmt(n.Children[1])
	if len(n.Children) > 2 {
		g.emitJump(endLabel)
		g.emitLabel(elseLabel)
		g.genStmt(n.Children[2])
		g.emitLabel(endLabel)
	} else {
		g.emitLabel(elseLabel)
	}
}

func (g *irGen) genWhile(n *Node) {
	startLabel := g.newLabel()
	endLabel := g.newLabel()

	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, continueLabel: startLabel})
	g.emitLabel(startLabel)
	cond := g.genCond(n.Children[0])
	g.emit(Quad{Op: IRJumpF, Src1: cond, Extra: endLabel})
	g.genStmt(n.Children[1])
	g.emitJump(startLabel)
	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

func (g *irGen) genFor(n *Node) {
	// Children: [init|nil, cond|nil, post|nil, body]
	condLabel := g.newLabel()
	postLabel := g.newLabel()
	endLabel := g.newLabel()

	// init — may be a compound (comma-init) or a plain expression
	if n.Children[0] != nil {
		if n.Children[0].Kind == KindCompound {
			g.genStmt(n.Children[0])
		} else {
			g.genExpr(n.Children[0])
		}
	}

	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, continueLabel: postLabel})
	g.emitLabel(condLabel)

	// cond (nil = loop forever)
	if n.Children[1] != nil {
		cond := g.genCond(n.Children[1])
		g.emit(Quad{Op: IRJumpF, Src1: cond, Extra: endLabel})
	}

	// body
	g.genStmt(n.Children[3])

	// post — may be a compound (comma-post) or a plain expression
	g.emitLabel(postLabel)
	if n.Children[2] != nil {
		if n.Children[2].Kind == KindCompound {
			g.genStmt(n.Children[2])
		} else {
			g.genExpr(n.Children[2])
		}
	}

	g.emitJump(condLabel)
	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

func (g *irGen) genDoWhile(n *Node) {
	// Children: [body, cond]
	startLabel := g.newLabel()
	contLabel := g.newLabel()
	endLabel := g.newLabel()

	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, continueLabel: contLabel})
	g.emitLabel(startLabel)
	g.genStmt(n.Children[0]) // body
	g.emitLabel(contLabel)
	cond := g.genCond(n.Children[1])
	g.emit(Quad{Op: IRJumpT, Src1: cond, Extra: startLabel})
	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

func (g *irGen) genSwitch(n *Node) {
	// Children: [switchExpr, body]
	endLabel := g.newLabel()
	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, isSwitch: true})

	val := g.genExpr(n.Children[0])

	// Emit the comparison chain, then the body with its labels.
	defaultLabel := endLabel
	for _, c := range switchCases(n.Children[1]) {
		label := g.newLabel()
		g.caseLabels[c] = label
		if c.Val == -1 {
			defaultLabel = label
			continue
		}
		cmp := g.newTemp()
		g.emit(Quad{Op: IREq, Dst: cmp, Src1: val, Src2: g.genExpr(c.Children[0])})
		g.emit(Quad{Op: IRJumpT, Src1: cmp, Extra: label})
	}
	g.emitJump(defaultLabel)
	g.genStmt(n.Children[1])

	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

// genExpr generates IR for an expression and returns the address of its result.
func (g *irGen) genExpr(n *Node) IRAddr {
	switch n.Kind {

	case KindNum:
		return IRAddr{Kind: AddrConst, IVal: n.Val}

	case KindCharLit:
		return IRAddr{Kind: AddrConst, IVal: n.Val}

	case KindFNum:
		label := fmt.Sprintf("fc%d", len(g.prog.FConsts))
		g.prog.FConsts = append(g.prog.FConsts, IRFConst{Label: label, Value: n.FVal})
		return IRAddr{Kind: AddrFConst, FVal: n.FVal, Name: label}

	case KindStrLit:
		label := fmt.Sprintf("str%d", len(g.prog.StrLits))
		g.prog.StrLits = append(g.prog.StrLits, IRStrLit{Label: label, Content: n.Name, Elem: strElem(n)})
		dst := g.newTemp()
		g.emit(Quad{Op: IRStrAddr, Dst: dst, Extra: label})
		return dst

	case KindLabelAddr:
		// &&label — load PC-relative address of a user label.
		dst := g.newTemp()
		g.emit(Quad{Op: IRLabelAddr, Dst: dst, Extra: "user_" + n.Name})
		return dst

	case KindAddrOf:
		child := n.Children[0]
		if child.Kind == KindVar && g.isFuncName(child) {
			return g.genExpr(child)
		}
		return g.lvalAddr(g.genLVal(child))

	case KindDeref:
		// Dereferencing a function pointer yields the function, whose value is
		// again its address.
		if pt := n.Children[0]; pt.Type == TypeFuncPtr || pt.Pointee != nil && pt.Pointee.IsFuncType {
			return g.genExpr(pt)
		}
		return g.loadLVal(g.genLVal(n))

	case KindVar:
		// If the name is a function (not a variable), emit IRFuncAddr to get its address.
		if g.isFuncName(n) {
			dst := g.newTemp()
			// Register in FuncRefs if not already there.
			alreadyRef := false
			for _, ref := range g.prog.FuncRefs {
				if ref == n.Name {
					alreadyRef = true
					break
				}
			}
			if !alreadyRef {
				g.prog.FuncRefs = append(g.prog.FuncRefs, n.Name)
			}
			g.emit(Quad{Op: IRFuncAddr, Dst: dst, Extra: n.Name})
			return dst
		}
		addr := g.addrOf(n.Name)
		if n.Type == TypeIntArray { // decays to a pointer to the first element
			tmp := g.newTemp()
			g.emit(Quad{Op: IRGetAddr, Dst: tmp, Src1: addr})
			return tmp
		}
		return addr // the back end loads it with the width of its type

	case KindIndexExpr, KindFieldAccess:
		return g.loadLVal(g.genLVal(n))

	case KindAssign:
		lhs, rhs := n.Children[0], n.Children[1]
		var val IRAddr
		if lhs.Type == TypeStruct {
			val = g.genStructValue(rhs)
		} else {
			val = g.genExpr(rhs)
		}
		return g.storeLVal(g.genLVal(lhs), val, rhs.Type)

	case KindCompoundAssign:
		return g.genCompoundAssign(n)

	case KindPostInc:
		return g.genIncDec(n.Children[0], true, true)
	case KindPostDec:
		return g.genIncDec(n.Children[0], false, true)
	case KindPreInc:
		return g.genIncDec(n.Children[0], true, false)
	case KindPreDec:
		return g.genIncDec(n.Children[0], false, false)

	case KindBinOp:
		if isFPType(n.Type) || isFPType(n.Children[0].Type) || isFPType(n.Children[1].Type) {
			return g.genFPBinOp(n)
		}
		// 128-bit arithmetic dispatch.
		if n.Type == TypeInt128 || n.Type == TypeUint128 ||
			n.Children[0].Type == TypeInt128 || n.Children[0].Type == TypeUint128 ||
			n.Children[1].Type == TypeInt128 || n.Children[1].Type == TypeUint128 {
			return g.gen128BinOp(n)
		}
		// Pointer arithmetic: scale the integer operand by element size.
		leftCT, rightCT := decay(typeOf(n.Children[0])), decay(typeOf(n.Children[1]))
		leftPtr, rightPtr := isPtrType(leftCT.Kind), isPtrType(rightCT.Kind)
		if leftPtr && !rightPtr && (n.Op == "+" || n.Op == "-") {
			return g.genPtrArith(n.Children[0], n.Children[1], leftCT.Pointee, n.Op)
		}
		if rightPtr && !leftPtr && n.Op == "+" {
			return g.genPtrArith(n.Children[1], n.Children[0], rightCT.Pointee, "+")
		}
		if leftPtr && rightPtr && n.Op == "-" {
			left := g.genExpr(n.Children[0])
			diff := g.binTemp(IRSub, left, g.genExpr(n.Children[1]))
			if size := g.stride(leftCT.Pointee); size > 1 {
				diff = g.binTemp(IRDiv, diff, constAddr(size))
			}
			return diff
		}
		left := g.genExpr(n.Children[0])
		right := g.genExpr(n.Children[1])
		dst := g.newTemp()
		op := binOpToIRTyped(n.Op, n.Children[0].Type)
		g.emit(Quad{Op: op, Dst: dst, Src1: left, Src2: right})
		return dst

	case KindLogAnd:
		dst := g.newTemp()
		doneL := g.newLabel()
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 0}})
		left := g.genCond(n.Children[0])
		g.emit(Quad{Op: IRJumpF, Src1: left, Extra: doneL})
		right := g.genCond(n.Children[1])
		g.emit(Quad{Op: IRJumpF, Src1: right, Extra: doneL})
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 1}})
		g.emitLabel(doneL)
		return dst

	case KindLogOr:
		dst := g.newTemp()
		doneL := g.newLabel()
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 1}})
		left := g.genCond(n.Children[0])
		g.emit(Quad{Op: IRJumpT, Src1: left, Extra: doneL})
		right := g.genCond(n.Children[1])
		g.emit(Quad{Op: IRJumpT, Src1: right, Extra: doneL})
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 0}})
		g.emitLabel(doneL)
		return dst

	case KindCommaExpr:
		// C comma operator: evaluate left for side effects, return value of right.
		g.genExpr(n.Children[0])
		return g.genExpr(n.Children[1])

	case KindTernary:
		condVal := g.genCond(n.Children[0])
		thenLbl := g.newLabel()
		elseLbl := g.newLabel()
		endLbl := g.newLabel()
		result := g.newTemp()
		g.emit(Quad{Op: IRJumpT, Src1: condVal, Extra: thenLbl})
		g.emitJump(elseLbl)
		g.emitLabel(thenLbl)
		thenVal := g.genExpr(n.Children[1])
		if isFPType(n.Type) {
			thenVal = g.coerceToFP(thenVal, n.Children[1].Type)
			g.emit(Quad{Op: IRFCopy, Dst: result, Src1: thenVal})
		} else {
			if n.Type == TypeStruct {
				thenVal = g.aggregatePtr(thenVal)
			}
			g.emit(Quad{Op: IRCopy, Dst: result, Src1: thenVal})
		}
		g.emitJump(endLbl)
		g.emitLabel(elseLbl)
		elseVal := g.genExpr(n.Children[2])
		if isFPType(n.Type) {
			elseVal = g.coerceToFP(elseVal, n.Children[2].Type)
			g.emit(Quad{Op: IRFCopy, Dst: result, Src1: elseVal})
		} else {
			if n.Type == TypeStruct {
				elseVal = g.aggregatePtr(elseVal)
			}
			g.emit(Quad{Op: IRCopy, Dst: result, Src1: elseVal})
		}
		g.emitLabel(endLbl)
		return result

	case KindUnary:
		operand := g.genExpr(n.Children[0])
		if n.Op == "+" {
			return operand
		}
		dst := g.newTemp()
		zero := IRAddr{Kind: AddrConst, IVal: 0}
		if isFPType(n.Children[0].Type) {
			switch n.Op {
			case "-":
				g.emit(Quad{Op: IRFNeg, Dst: dst, Src1: operand})
			case "!":
				// !fp: fp == 0.0
				zeroFP := g.fpZero()
				g.emit(Quad{Op: IRFEq, Dst: dst, Src1: operand, Src2: zeroFP})
			}
			return dst
		}
		switch n.Op {
		case "-": // 0 - operand
			if n.Children[0].Type == TypeInt128 || n.Children[0].Type == TypeUint128 {
				dst128 := g.alloc128Slot()
				g.emit(Quad{Op: IR128Neg, Dst: dst128, Src1: operand})
				return dst128
			}
			g.emit(Quad{Op: IRSub, Dst: dst, Src1: zero, Src2: operand})
		case "!": // operand == 0
			g.emit(Quad{Op: IREq, Dst: dst, Src1: operand, Src2: zero})
		case "~": // bitwise NOT
			g.emit(Quad{Op: IRBitNot, Dst: dst, Src1: operand})
		}
		return dst

	case KindCall:
		return g.genCall(n)

	case KindFuncPtrCall:
		return g.genFuncPtrCall(n)

	case KindIndirectCall:
		return g.genIndirectCall(n)

	case KindVAArg:
		return g.genVAArg(n)

	case KindCast:
		src := g.genExpr(n.Children[0])
		srcType := n.Children[0].Type
		dstType := n.Type
		// Same type → identity.
		if srcType == dstType {
			return src
		}
		if dstType == TypeBool {
			return g.coerce(src, srcType, dstType)
		}
		// → 128-bit widening cast.
		if dstType == TypeInt128 || dstType == TypeUint128 {
			return g.widen128(src, srcType, dstType == TypeUint128)
		}
		// Narrowing from 128-bit to 64-bit (or smaller).
		if srcType == TypeInt128 || srcType == TypeUint128 {
			dst := g.newTemp()
			g.emit(Quad{Op: IR64From128, Dst: dst, Src1: src})
			src = dst
			srcType = TypeLong // treat as 64-bit for further narrowing below
		}
		// → double/float: promote via IRIntToDouble.
		if isFPType(dstType) {
			return g.coerceToFP(src, srcType)
		}
		// double/float → int or ptr: truncate.
		if isFPType(srcType) {
			dst := g.newTemp()
			g.emit(Quad{Op: IRDoubleToInt, Dst: dst, Src1: src})
			return dst
		}
		switch dstType {
		case TypeChar, TypeSignedChar, TypeUnsignedChar, TypeShort, TypeUnsignedShort:
			return g.canonical(src, dstType)
		}
		// All other casts (int↔unsigned, ptr↔int, ptr↔ptr): identity (all 64-bit).
		return src

	case KindCompoundLit:
		return g.genCompoundLit(n)

	case KindStmtExpr:
		return g.genStmtExpr(n)
	}
	return IRAddr{Kind: AddrNone}
}

// lookupStructField returns the StructField for a KindFieldAccess node, or nil.
// Searches anonymous (nameless) embedded members via FindFieldDeep.
func (g *irGen) lookupStructField(n *Node) *StructField {
	base := typeOf(n.Children[0])
	if base.Kind != TypeStruct {
		base = base.Pointee
	}
	structTag := ctypeStructTag(base)
	sd := g.prog.StructDefs[structTag]
	if sd == nil {
		return nil
	}
	return sd.FindFieldDeep(n.Name, g.prog.StructDefs)
}

// callArgSlot holds a fully-materialized argument ready for IRParam emission.
// Separating materialization from emission prevents inner calls (which drain
// pendingParams) from consuming params that belong to the outer call.
type callArgSlot struct {
	addr      IRAddr
	typ       TypeKind // type the argument is passed as
	structTag string   // when typ is TypeStruct
}

// collectCallArgs evaluates every argument expression (possibly triggering
// inner calls that drain pendingParams), then returns a slice of ready slots.
// IRParam quads must be emitted only AFTER all args are collected.
//
// callee is the called function's signature, or nil when unknown. A declared
// parameter's type, not the argument's, decides where the argument travels;
// arguments beyond them get C's default promotion from float to double.
func (g *irGen) collectCallArgs(children []*Node, callee *FuncType) []callArgSlot {
	var params []*CType
	if callee != nil {
		params = callee.Params
	}
	slots := make([]callArgSlot, 0, len(children))
	for i, arg := range children {
		if arg.Type == TypeStruct {
			slots = append(slots, callArgSlot{addr: g.genStructArg(arg), typ: TypeStruct, structTag: arg.StructTag})
			continue
		}
		val := g.genExpr(arg)
		typ := decay(typeOf(arg)).Kind
		if i < len(params) {
			typ = params[i].Kind
			val = g.coerce(val, arg.Type, typ)
		} else if typ == TypeFloat {
			typ = TypeDouble
		}
		slots = append(slots, callArgSlot{addr: val, typ: typ})
	}
	return slots
}

// callResult returns fresh storage for the scalar result of a call.
func (g *irGen) callResult(t TypeKind) IRAddr {
	if is128(t) {
		return g.alloc128Slot()
	}
	return g.newTemp()
}

// emitCallArgParams emits IRParam / IRFParam quads for the given slots.
func (g *irGen) emitCallArgParams(slots []callArgSlot) {
	for _, s := range slots {
		op := IRParam
		if isFPType(s.typ) {
			op = IRFParam
		}
		g.emit(Quad{Op: op, Src1: s.addr, TypeHint: s.typ, StructTag: s.structTag})
	}
}

func (g *irGen) genCall(n *Node) IRAddr {
	// Intercept GCC bit-manipulation intrinsics — emit inline IR, no call.
	switch n.Name {
	case "__builtin_clz", "__builtin_clzl", "__builtin_clzll",
		"__builtin_ctz", "__builtin_ctzl", "__builtin_ctzll",
		"__builtin_popcount", "__builtin_popcountl", "__builtin_popcountll",
		"__builtin_ffs", "__builtin_ffsl", "__builtin_ffsll":
		return g.genBuiltinBitop(n)
	case "__builtin_expect":
		// __builtin_expect(expr, hint) — just return expr, ignore hint.
		if len(n.Children) >= 1 {
			return g.genExpr(n.Children[0])
		}
		return g.newTemp()
	case "__builtin_fma", "__builtin_fmaf", "__builtin_fmal":
		g.emitCallArgParams(g.collectCallArgs(n.Children, n.Callee))
		dst := g.newTemp()
		g.emit(Quad{Op: IRFMA, Dst: dst, TypeHint: n.Type})
		return dst
	case "__va_start":
		dst := g.newTemp()
		g.emit(Quad{Op: IRVAStart, Dst: dst, Src1: g.aggregatePtr(g.rawVAList())})
		return dst
	case "__builtin_va_start":
		g.emit(Quad{Op: IRVAStart, Src1: g.aggregatePtr(g.genExpr(n.Children[0]))})
		return IRAddr{}
	case "__builtin_va_copy":
		dst := g.genExpr(n.Children[0])
		g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: g.genExpr(n.Children[1]), Src2: constAddr(vaListDef().Size)})
		return IRAddr{}
	case "__builtin_va_end":
		g.genExpr(n.Children[0]) // for side effects
		return IRAddr{}
	case "__builtin_unreachable":
		// No-op: generates no code. Returns a dummy temp.
		return g.newTemp()
	case "__builtin_frame_address":
		// __builtin_frame_address(0) — return current frame pointer as void*.
		dst := g.newTemp()
		g.emit(Quad{Op: IRFrameAddr, Dst: dst})
		return dst
	case "__builtin_bswap16":
		arg := g.genExpr(n.Children[0])
		dst := g.newTemp()
		g.emit(Quad{Op: IRBswap, Dst: dst, Src1: arg, TypeHint: TypeUnsignedShort})
		return dst
	case "__builtin_bswap32":
		arg := g.genExpr(n.Children[0])
		dst := g.newTemp()
		g.emit(Quad{Op: IRBswap, Dst: dst, Src1: arg, TypeHint: TypeUnsignedInt})
		return dst
	case "__builtin_bswap64":
		arg := g.genExpr(n.Children[0])
		dst := g.newTemp()
		g.emit(Quad{Op: IRBswap, Dst: dst, Src1: arg, TypeHint: TypeUnsignedLong})
		return dst
	case "alloca", "__builtin_alloca":
		// alloca(size): allocate size bytes on the stack.
		arg := g.genExpr(n.Children[0])
		slotName := fmt.Sprintf("#alloca%d", g.tempN)
		g.tempN++
		slotAddr := g.addVLA(slotName, arg)
		// The slot holds the allocated pointer. Load it via IRCopy (FP-relative slot → temp).
		result := g.newTemp()
		g.emit(Quad{Op: IRCopy, Dst: result, Src1: slotAddr})
		return result
	case "__builtin_isnan":
		arg := g.genExpr(n.Children[0])
		dst := g.newTemp()
		g.emit(Quad{Op: IRFIsNaN, Dst: dst, Src1: arg})
		return dst
	case "__builtin_isinf":
		arg := g.genExpr(n.Children[0])
		dst := g.newTemp()
		g.emit(Quad{Op: IRFIsInf, Dst: dst, Src1: arg})
		return dst
	case "__builtin_copysign":
		mag := g.genExpr(n.Children[0])
		sgn := g.genExpr(n.Children[1])
		dst := g.newTemp()
		g.emit(Quad{Op: IRFCopySign, Dst: dst, Src1: mag, Src2: sgn})
		return dst
	case "__builtin_add_overflow", "__builtin_sub_overflow", "__builtin_mul_overflow":
		aAddr := g.genExpr(n.Children[0])
		bAddr := g.genExpr(n.Children[1])
		ptrAddr := g.genExpr(n.Children[2])
		sumTmp := g.newTemp()
		overflowTmp := g.newTemp()
		var op IROpCode
		switch n.Name {
		case "__builtin_add_overflow":
			op = IRAddOverflow
		case "__builtin_sub_overflow":
			op = IRSubOverflow
		default:
			op = IRMulOverflow
		}
		// Dst=sumTmp, Src1=a, Src2=b, Extra=overflowTmp.Name
		// elfgen: computes sum+overflow, stores both.
		// We must ensure overflowTmp gets a frame slot: it is stored below.
		g.emit(Quad{Op: op, Dst: sumTmp, Src1: aAddr, Src2: bAddr, Extra: overflowTmp.Name})
		// The operation is done in 64 bits; for a narrower result it also
		// overflows when the value does not survive narrowing.
		kind := TypeLong
		if pt := decay(typeOf(n.Children[2])).Pointee; pt != nil {
			kind = pt.Kind
		}
		if size, ok := scalarSize(kind); ok && size < 8 {
			lost := g.binTemp(IRNe, sumTmp, g.canonical(sumTmp, kind))
			g.storeMem(ptrAddr, 0, kind, sumTmp)
			return g.binTemp(IRBitOr, overflowTmp, lost)
		}
		g.storeMem(ptrAddr, 0, TypeLong, sumTmp)
		return overflowTmp
	}
	// Phase 1: materialize all args (inner calls complete here, draining pendingParams).
	slots := g.collectCallArgs(n.Children, n.Callee)
	// Phase 2: emit IRParams for THIS call only, and the call.
	return g.finishCall(Quad{Op: IRCall, Extra: n.Name, Src1: constAddr(len(n.Children))}, n, slots)
}

func (g *irGen) genBuiltinBitop(n *Node) IRAddr {
	arg := g.genExpr(n.Children[0])
	dst := g.newTemp()
	var op IROpCode
	switch {
	case strings.HasPrefix(n.Name, "__builtin_clz"):
		op = IRCLZ
	case strings.HasPrefix(n.Name, "__builtin_ctz"):
		op = IRCTZ
	case strings.HasPrefix(n.Name, "__builtin_ffs"):
		op = IRFfs
	default:
		op = IRPopcount
	}
	hint := TypeUnsignedLong
	if n.Name == "__builtin_clz" || n.Name == "__builtin_popcount" || n.Name == "__builtin_ctz" ||
		n.Name == "__builtin_ffs" {
		hint = TypeUnsignedInt // 32-bit variant: zero-extend before operating
	}
	g.emit(Quad{Op: op, Dst: dst, Src1: arg, TypeHint: hint})
	return dst
}

// alloc128Slot allocates an anonymous 128-bit frame slot (2 × 8-byte) and returns its IRAddr.
func (g *irGen) alloc128Slot() IRAddr {
	name := fmt.Sprintf("#w%d", g.tempN)
	g.tempN++
	return g.addLocal(name, leafCType(TypeInt128), 0)
}

// widen128 zero-extends or sign-extends a 64-bit value to a 128-bit slot.
// If srcType is already TypeInt128/TypeUint128, addr is returned unchanged.
func (g *irGen) widen128(addr IRAddr, srcType TypeKind, unsigned bool) IRAddr {
	if srcType == TypeInt128 || srcType == TypeUint128 {
		return addr
	}
	slot := g.alloc128Slot()
	op := IR128FromI64
	if unsigned || isUnsignedType(srcType) {
		op = IR128FromU64
	}
	g.emit(Quad{Op: op, Dst: slot, Src1: addr})
	return slot
}

// gen128BinOp emits IR for a binary operation on 128-bit operands.
func (g *irGen) gen128BinOp(n *Node) IRAddr {
	left := g.genExpr(n.Children[0])
	right := g.genExpr(n.Children[1])
	return g.gen128Op(n.Op, left, n.Children[0].Type, right, n.Children[1].Type, n.Type)
}

// gen128Op emits a 128-bit operation on already evaluated operands.
func (g *irGen) gen128Op(opName string, left IRAddr, leftType TypeKind, right IRAddr, rightType, resultType TypeKind) IRAddr {
	unsigned := resultType == TypeUint128 || leftType == TypeUint128 || rightType == TypeUint128
	shiftVal := right

	// Widen 64-bit inputs to 128-bit if needed.
	left = g.widen128(left, leftType, unsigned)
	if opName != "<<" && opName != ">>" {
		right = g.widen128(right, rightType, unsigned)
	}

	hint := TypeInt128
	if unsigned {
		hint = TypeUint128
	}

	switch opName {
	case "/", "%":
		return g.divMod128(opName, left, right, !unsigned)
	case "==":
		dst := g.newTemp()
		g.emit(Quad{Op: IR128Eq, Dst: dst, Src1: left, Src2: right})
		return dst
	case "!=":
		dst := g.newTemp()
		g.emit(Quad{Op: IR128Ne, Dst: dst, Src1: left, Src2: right})
		return dst
	case "<":
		dst := g.newTemp()
		cmpOp := IR128SLt
		if unsigned {
			cmpOp = IR128ULt
		}
		g.emit(Quad{Op: cmpOp, Dst: dst, Src1: left, Src2: right})
		return dst
	case "<=":
		dst := g.newTemp()
		cmpOp := IR128SLe
		if unsigned {
			cmpOp = IR128ULe
		}
		g.emit(Quad{Op: cmpOp, Dst: dst, Src1: left, Src2: right})
		return dst
	case ">":
		dst := g.newTemp()
		cmpOp := IR128SGt
		if unsigned {
			cmpOp = IR128UGt
		}
		g.emit(Quad{Op: cmpOp, Dst: dst, Src1: left, Src2: right})
		return dst
	case ">=":
		dst := g.newTemp()
		cmpOp := IR128SGe
		if unsigned {
			cmpOp = IR128UGe
		}
		g.emit(Quad{Op: cmpOp, Dst: dst, Src1: left, Src2: right})
		return dst
	}

	dst := g.alloc128Slot()
	var op IROpCode
	switch opName {
	case "+":
		op = IR128Add
	case "-":
		op = IR128Sub
	case "*":
		op = IR128Mul
	case "&":
		op = IR128And
	case "|":
		op = IR128Or
	case "^":
		op = IR128Xor
	case "<<":
		g.emit(Quad{Op: IR128Shl, Dst: dst, Src1: left, Src2: shiftVal, TypeHint: hint})
		return dst
	case ">>":
		if unsigned {
			g.emit(Quad{Op: IR128LShr, Dst: dst, Src1: left, Src2: shiftVal, TypeHint: hint})
		} else {
			g.emit(Quad{Op: IR128AShr, Dst: dst, Src1: left, Src2: shiftVal, TypeHint: hint})
		}
		return dst
	default:
		panic("irgen: 128-bit operator " + opName)
	}
	g.emit(Quad{Op: op, Dst: dst, Src1: left, Src2: right, TypeHint: hint})
	return dst
}

// divMod128 generates the quotient or remainder of two 128-bit integers, by
// shift and subtract: num holds the bits of the dividend still to come above
// those of the quotient already found.
func (g *irGen) divMod128(op string, left, right IRAddr, signed bool) IRAddr {
	const u = TypeUint128
	set := func(dst, src IRAddr) { g.emit(Quad{Op: IR128Copy, Dst: dst, Src1: src}) }
	copyOf := func(src IRAddr) IRAddr {
		dst := g.alloc128Slot()
		set(dst, src)
		return dst
	}
	when := func(cond IRAddr, body func()) {
		skip := g.newLabel()
		g.emit(Quad{Op: IRJumpF, Src1: cond, Extra: skip})
		body()
		g.emitLabel(skip)
	}
	negate := func(v, cond IRAddr) {
		when(cond, func() {
			neg := g.alloc128Slot()
			g.emit(Quad{Op: IR128Neg, Dst: neg, Src1: v})
			set(v, neg)
		})
	}
	zero := g.widen128(constAddr(0), TypeInt, false)
	one := g.widen128(constAddr(1), TypeInt, false)
	topBit := func(v IRAddr) IRAddr { return g.binTemp(IR128SLt, v, zero) }

	num, den, rem := copyOf(left), copyOf(right), copyOf(zero)
	var negQuot, negRem IRAddr
	if signed {
		negRem = topBit(num)
		negDen := topBit(den)
		negQuot = g.binTemp(IRBitXor, negRem, negDen)
		negate(num, negRem)
		negate(den, negDen)
	}
	count := g.newTemp()
	g.emit(Quad{Op: IRCopy, Dst: count, Src1: constAddr(128)})
	loop := g.newLabel()
	g.emitLabel(loop)
	carry := topBit(rem)
	shifted := g.gen128Op("<<", rem, u, constAddr(1), TypeInt, u)
	set(rem, g.gen128Op("|", shifted, u, topBit(num), TypeUnsignedInt, u))
	set(num, g.gen128Op("<<", num, u, constAddr(1), TypeInt, u))
	when(g.binTemp(IRBitOr, carry, g.gen128Op(">=", rem, u, den, u, u)), func() {
		set(rem, g.gen128Op("-", rem, u, den, u, u))
		set(num, g.gen128Op("|", num, u, one, u, u))
	})
	g.emit(Quad{Op: IRSub, Dst: count, Src1: count, Src2: constAddr(1)})
	g.emit(Quad{Op: IRJumpT, Src1: count, Extra: loop})

	result, neg := num, negQuot
	if op == "%" {
		result, neg = rem, negRem
	}
	if signed {
		negate(result, neg)
	}
	return result
}

// allocStructSlot allocates an anonymous frame slot for a temporary struct value
// and returns its IR address.  Used when a struct-returning call result is needed
// in a context where the final destination is not yet known (e.g. return expr).
func (g *irGen) allocStructSlot(tag string) IRAddr {
	name := fmt.Sprintf("#sr%d", g.tempN)
	g.tempN++
	return g.addLocal(name, structCType(tag), 0)
}

// genCompoundLit emits IR for a (Type){init_list} compound literal.
// It allocates an anonymous local slot, zero-fills it, applies the init entries,
// and returns the IRAddr of the slot.
// For structs/arrays the return value is a pointer temp (IRAddr of AddrTemp holding address).
// For scalars the return value is the AddrLocal of the slot.
func (g *irGen) genCompoundLit(n *Node) IRAddr {
	name := fmt.Sprintf("#clit%d", g.tempN)
	g.tempN++

	ct := typeOf(n)
	baseAddr := g.addLocal(name, ct, 0)
	ptrTmp := g.newTemp()
	g.emit(Quad{Op: IRAddrOf, Dst: ptrTmp, Src1: baseAddr})

	if n.Init != nil {
		g.genInitPlan(n.Init, ptrTmp)
	}

	if ct.Kind == TypeStruct || ct.Kind == TypeIntArray {
		return ptrTmp
	}
	return baseAddr
}

// genStmtExpr emits IR for a ({ ... }) statement expression.
// It processes the body exactly like genCompound — var decls are registered into the
// function frame, intermediate statements are emitted normally. The last statement
// must be a KindExprStmt; its expression's IRAddr is the return value.
// If the body is empty or ends in a non-expression statement, AddrConst{0} is returned.
func (g *irGen) genStmtExpr(n *Node) IRAddr {
	children := n.Children

	// Find the index of the last non-VarDecl child (the final statement).
	lastStmtIdx := -1
	for i := len(children) - 1; i >= 0; i-- {
		if children[i].Kind != KindVarDecl {
			lastStmtIdx = i
			break
		}
	}

	if lastStmtIdx < 0 {
		// Body is all var decls (or empty) — no value.
		synth := &Node{Kind: KindCompound, Children: children}
		g.genCompound(synth)
		return IRAddr{Kind: AddrConst, IVal: 0}
	}

	// Process everything up to (but not including) the last statement via genCompound.
	// This registers var decls and emits intermediate statements.
	synth := &Node{Kind: KindCompound, Children: children[:lastStmtIdx]}
	g.genCompound(synth)

	// Emit the last statement and capture its value.
	last := children[lastStmtIdx]
	if last.Kind == KindExprStmt && len(last.Children) > 0 {
		return g.genExpr(last.Children[0])
	}
	// Last child is not a value-producing expression statement (e.g. an if/while).
	g.genStmt(last)
	return IRAddr{Kind: AddrConst, IVal: 0}
}

// genFuncPtrCall generates IR for a function-pointer call: (*fp)(args...).
// n.Name is the function-pointer variable; n.Children are the arguments.
func (g *irGen) genFuncPtrCall(n *Node) IRAddr {
	// Load the function pointer value into a temporary.
	fpAddr := g.addrOf(n.Name)
	fpVal := g.newTemp()
	g.emit(Quad{Op: IRCopy, Dst: fpVal, Src1: fpAddr})

	// Phase 1: materialize all args (inner calls complete here).
	slots := g.collectCallArgs(n.Children, n.Callee)
	// Phase 2: emit IRParams for THIS call only, and the call.
	return g.finishCall(Quad{Op: IRFuncPtrCall, Src1: fpVal}, n, slots)
}

// genIndirectCall generates IR for an indirect call through an arbitrary expression.
// n.Children[0] is the callee expression; n.Children[1:] are the arguments.
func (g *irGen) genIndirectCall(n *Node) IRAddr {
	if len(n.Children) == 0 {
		dst := g.newTemp()
		return dst
	}
	// Evaluate callee expression to get the function pointer value.
	fpVal := g.genExpr(n.Children[0])

	args := n.Children[1:]
	slots := g.collectCallArgs(args, n.Callee)
	return g.finishCall(Quad{Op: IRFuncPtrCall, Src1: fpVal}, n, slots)
}

// coerceToFP ensures val is an FP IR address; emits IRIntToDouble if needed.
func (g *irGen) coerceToFP(val IRAddr, fromType TypeKind) IRAddr {
	if isFPType(fromType) || val.Kind == AddrFConst {
		return val
	}
	tmp := g.newTemp()
	g.emit(Quad{Op: IRIntToDouble, Dst: tmp, Src1: val})
	return tmp
}

// fpZero returns an IR address for the floating-point constant 0.0.
func (g *irGen) fpZero() IRAddr {
	label := fmt.Sprintf("fc%d", len(g.prog.FConsts))
	g.prog.FConsts = append(g.prog.FConsts, IRFConst{Label: label, Value: 0.0})
	return IRAddr{Kind: AddrFConst, FVal: 0.0, Name: label}
}

// genFPBinOp generates IR for a binary operation involving at least one FP operand.
func (g *irGen) genFPBinOp(n *Node) IRAddr {
	left := g.genExpr(n.Children[0])
	left = g.coerceToFP(left, n.Children[0].Type)
	right := g.genExpr(n.Children[1])
	right = g.coerceToFP(right, n.Children[1].Type)
	dst := g.newTemp()
	op := fpBinOpToIR(n.Op)
	g.emit(Quad{Op: op, Dst: dst, Src1: left, Src2: right})
	return dst
}

// genPtrArith emits IR for pointer ± integer with automatic element-size scaling.
// ptrExpr is the pointer operand, idxExpr is the integer operand.
// pointee is the CType that the pointer points to (used to compute element size).
func (g *irGen) genPtrArith(ptrExpr, idxExpr *Node, pointee *CType, op string) IRAddr {
	ptrVal := g.genExpr(ptrExpr)
	idx := g.scale(g.genExpr(idxExpr), g.stride(pointee))
	dst := g.newTemp()
	irOp := IRAdd
	if op == "-" {
		irOp = IRSub
	}
	g.emit(Quad{Op: irOp, Dst: dst, Src1: ptrVal, Src2: idx})
	return dst
}

// fpBinOpToIR maps a binary operator string to the corresponding FP IR opcode.
func fpBinOpToIR(op string) IROpCode {
	switch op {
	case "+":
		return IRFAdd
	case "-":
		return IRFSub
	case "*":
		return IRFMul
	case "/":
		return IRFDiv
	case "<":
		return IRFLt
	case "<=":
		return IRFLe
	case ">":
		return IRFGt
	case ">=":
		return IRFGe
	case "==":
		return IRFEq
	case "!=":
		return IRFNe
	}
	panic("unknown FP op: " + op)
}

// binOpToIRTyped maps a binary operator to the correct IR opcode,
// choosing signed vs unsigned variants based on the left-operand type.
func binOpToIRTyped(op string, leftType TypeKind) IROpCode {
	u := isUnsignedType(leftType)
	switch op {
	case "+":
		return IRAdd
	case "-":
		return IRSub
	case "*":
		return IRMul
	case "/":
		if u {
			return IRUDiv
		}
		return IRDiv
	case "%":
		if u {
			return IRUMod
		}
		return IRMod
	case "&":
		return IRBitAnd
	case "|":
		return IRBitOr
	case "^":
		return IRBitXor
	case "<<":
		return IRShl
	case ">>":
		if u {
			return IRUShr
		}
		return IRShr
	case "<":
		if u {
			return IRULt
		}
		return IRLt
	case "<=":
		if u {
			return IRULe
		}
		return IRLe
	case ">":
		if u {
			return IRUGt
		}
		return IRGt
	case ">=":
		if u {
			return IRUGe
		}
		return IRGe
	case "==":
		return IREq // sign-independent
	case "!=":
		return IRNe // sign-independent
	}
	panic("unknown op: " + op)
}

func binOpToIR(op string) IROpCode { return binOpToIRTyped(op, TypeInt) }

