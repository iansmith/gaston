package main

import (
	"fmt"
	"maps"
	"strings"
)

// loopLabels holds the break/continue targets for one loop level.
// isSwitch is true for switch statements: in C, `continue` inside a switch
// targets the enclosing loop, not the switch itself.
type loopLabels struct {
	breakLabel    string
	continueLabel string
	isSwitch      bool
	vlas          int // number of variable length arrays live at both labels
	cleanups      int // and of variables with a cleanup in scope there
}

// irGen holds state for IR generation from a type-checked AST.
type irGen struct {
	prog            *IRProgram
	fn              *IRFunc // current function being generated
	globals         map[string]*IRGlobal
	sections        map[string]sectionUser // the named ones that hold variables (rodata.go)
	locals          map[string]localInfo
	target          targetFeatures    // of the function
	inlineOnly      map[string]*Node  // functions with an inline definition only (globals.go)
	inlineCopies    []*Node           // local copies of them to generate
	funcEnds        map[*Node]funcEnd // see noreturnwarn.go
	flow            flowMarks         // of the current function
	defined, aliased map[string]bool  // names, for condfold.go
	ownReturns      map[string]bool   // see there
	funcNames       map[string]bool   // names of user-defined functions (for IRFuncAddr detection)
	destructors     map[string][]string // by the section of ELF that would list them, where the system has no list: macinit.go
	tempN           int
	labelN          int
	loopStack       []loopLabels
	currentFuncName string
	pos             srcPos // of the code being generated
	condValues      map[*Node]IRAddr // the value of x in "x ?: y", by its KindCondValue
	staticLocals    map[string]string // local name → mangled global name
	staticLabels    map[string]string // mangled global name of a static local → the name its asm label gives the symbol
	staticLabelPos  map[string]srcPos // that name → where the last static local with it is declared
	caseLabels      map[*Node]string  // KindCase node → label of its statement
	dead            deadEntry         // the statement about to be compiled whose start nothing reaches (deadcode.go)
	asmErrs         asmErrors         // of asm statements that something reaches
	asmShared       bool              // the text of an asm may depend on an earlier one
	vmHeld          int                 // the values of statement expressions that are allocated until a user releases them (vmir.go)
	vmHold          bool                // the user of the expression being generated releases what it leaves in vlas (vmir.go)
	vmResults       map[*Node]IRAddr    // where the calls being generated have their results that are VM structures (vmreturn.go)
	nest            *nestInfo           // of the current function, if it is nested or has nested ones (nestedgen.go)
	nestUsed        []*nestInfo         // nested functions to generate without a reference
	nestTaken       map[string]srcPos   // where the address of each nested function is first taken
	vlas            []IRAddr            // live variable length arrays, oldest first: where SP was saved
	labelVLAs       map[string][]IRAddr // user label → vlas there
	gotos           []userGoto
	cleanup         cleanupState // cleanup.go
	staticLits      map[*Node]string  // compound literals with static storage → global name
	staticStrs      map[IRStrLit]string // string literals in static initializers, without Label → label
	ownSource       bool              // the function is one that gaston wrote (genOwnFunc)
	complexHelpers  map[string]bool   // routines of complexrt.go that the program calls
	lattices        partLattices      // of the current function: see localLattices
	lives           slotLives         // of the temporaries in the frame (frameshare.go)
	globalLattices  partLattices
}

// localInfo tracks what we know about a local name during IR gen.
type localInfo struct {
	isArray  bool // storage is inline (array, struct, 128-bit integer) or a VLA
	isParam  bool
	isStatic bool // true for static locals (allocated as globals)
}

func newIRGen() *irGen {
	defs := map[string]*StructDef{}
	addVAList(defs)
	addComplexDefs(defs)
	return &irGen{
		prog:           &IRProgram{StructDefs: defs},
		globals:        make(map[string]*IRGlobal),
		funcNames:      make(map[string]bool),
		inlineOnly:     make(map[string]*Node),
		caseLabels:     make(map[*Node]string),
		condValues:     make(map[*Node]IRAddr),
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

func (g *irGen) emit(q Quad) {
	if g.fn.Debug != nil {
		g.fn.Debug.note(len(g.fn.Quads), q, g.pos)
	}
	g.fn.Quads = append(g.fn.Quads, q)
}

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
		panic(layoutError{err: fmt.Errorf("'%s': %v", decl.Name, err)})
	}
	if decl.Align > align {
		align = decl.Align
	}
	gbl := &IRGlobal{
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
		IsThread:    decl.IsThread,
		SectionName: decl.SectionName,
		ReadOnly:    readOnlyType(ct) && !decl.IsThread,
		Align:       align,
		Size:        size,
	}
	g.noteGlobal(gbl, decl, ct)
	return gbl
}

// noteGlobal notes what the debug information says of gbl, which decl declares
// with the type ct.
func (g *irGen) noteGlobal(gbl *IRGlobal, decl *Node, ct *CType) {
	if g.prog.Debug != nil && !g.ownSource && decl.Kind == KindVarDecl {
		gbl.Debug = &debugVar{made: decl.Name, ct: ct, decl: lineOf(decl.Pos)}
	}
}

// genIR traverses a type-checked AST and returns the IR program.
func genIR(prog *Node) *IRProgram {
	g := newIRGen()
	defer func() {
		if r := recover(); r != nil {
			if err, ok := r.(layoutError); ok {
				err.pos = g.pos
				r = err
			}
			panic(r)
		}
	}()
	g.prog.SymAttrs, g.funcEnds, g.prog.FileAsm = prog.SymAttrs, prog.FuncEnds, prog.FileAsm
	g.prog.Debug = newUnitDebug(prog)
	for tag := range prog.Vectors {
		defineVector(g.prog.StructDefs, tag)
	}
	g.ownReturns = ownReturns(prog.Children, func(*Node) {})
	g.defined, g.aliased = declaredObjects(prog.Children)

	// First pass: collect struct definitions (semcheck has reported any errors).
	var defErrs []string
	for _, decl := range prog.Children {
		if decl.Kind == KindStructDef {
			sd := buildStructDef(decl, &defErrs, g.prog.StructDefs)
			g.prog.StructDefs[sd.Name] = sd
		}
	}

	aliases := aliasNodes(prog)
	if pos, err := checkAliases(prog, aliases); err != nil {
		g.pos = pos
		panic(layoutError{err: err})
	}

	g.globalLattices = globalLattices(prog)
	for name := range aliases {
		delete(g.globalLattices, name)
	}

	// Second pass: register global variable declarations.
	for _, decl := range prog.Children {
		if decl.Kind == KindVarDecl && !decl.IsConst {
			// Variable alias: register as extern for codegen but record the alias target
			// so objgen can emit a defined symbol instead of an SHN_UNDEF reference.
			if alias := aliases[decl.Name]; alias != nil {
				if alias != decl {
					continue // what it declares or defines too: see alias.go
				}
				g.prog.Aliases = append(g.prog.Aliases, IRAlias{Name: decl.Name, Target: decl.AliasTarget, IsStatic: decl.IsStatic})
				// Register as extern so code can reference it via pool/reloc.
				gbl := &IRGlobal{Name: decl.Name, IsExtern: true, IsThread: decl.IsThread, Type: decl.Type, Size: 8, Align: 8}
				if g.noteGlobal(gbl, decl, typeOf(decl)); gbl.Debug != nil {
					gbl.Debug.alias = true
				}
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
			if decl.AliasTarget != "" && aliases[decl.Name] == decl {
				g.prog.Aliases = append(g.prog.Aliases, IRAlias{Name: decl.Name, Target: decl.AliasTarget, IsStatic: decl.IsStatic})
			}
		}
	}
	for _, decl := range prog.Children {
		if decl.Kind == KindFunDecl && !decl.IsExtern {
			if decl.InlineOnly {
				g.inlineOnly[decl.Name] = decl
			} else {
				delete(g.inlineOnly, decl.Name) // the real definition follows
			}
		}
	}
	later := &demand{waiting: map[string]*Node{}}
	for _, decl := range prog.Children {
		if decl.Kind == KindFunDecl && !decl.IsExtern && !decl.InlineOnly {
			if decl.OnDemand {
				later.waiting[decl.Name] = decl
				continue
			}
			g.warnUnused(decl)
			g.genFunc(decl)
			if a := prog.SymAttrs[decl.Name]; a != nil {
				g.runAtStartAndEnd(a, decl.Name)
			}
		}
	}
	g.genOnDemand(later, prog.AsmLabels)
	g.genDestructors()
	if len(g.asmErrs) > 0 {
		panic(g.asmErrs)
	}
	g.inFileOrder(prog.Children)
	g.genComplexHelpers()
	g.prog.Globals = mergeGlobals(g.prog.Globals)
	labels := prog.AsmLabels
	if len(g.staticLabels) > 0 {
		labels = maps.Clone(g.staticLabels)
		maps.Copy(labels, prog.AsmLabels)
	}
	if targetSystem.symbolPrefix != "" && len(labels) > 0 {
		// An asm label is the symbol as it is, with what the system puts
		// before a C name or without.
		labels = maps.Clone(labels)
		for name, label := range labels {
			labels[name] = nameOfSymbol(label)
		}
	}
	if err := g.prog.renameSymbols(labels); err != nil {
		if targetSystem.symbolPrefix != "" {
			err.symbol = machoName(err.symbol) // as the labels spell it
		}
		g.pos = prog.declaredAs(err.symbol)
		if pos, ok := g.staticLabelPos[err.symbol]; ok {
			g.pos = pos
		}
		panic(layoutError{err: err})
	}
	if name := linkNests(g.prog); name != "" {
		// A trampoline is code on the stack, and the stack of a program for
		// macOS is never executable.
		g.pos = g.nestTaken[name]
		panic(layoutError{err: fmt.Errorf("the address of the nested function %s is taken, which is not supported for macOS: "+
			"it uses a variable of the function around it, and is reached through code on the stack, which macOS does not run", sourceName(name))})
	}
	return g.prog
}

// addFuncPointer puts a pointer to the function fn into section, one of the
// arrays the C library runs at start and exit.
func (g *irGen) addFuncPointer(section, fn string) {
	if section == "" {
		return
	}
	g.useSection(section, "", false)
	g.prog.Globals = append(g.prog.Globals, IRGlobal{
		Name: section + "." + fn, // not a C identifier, so it is unique
		Type: TypePtr, IsPtr: true, IsStatic: true, SectionName: section, Size: 8, Align: 8,
		InitData: make([]byte, 8), InitRelocs: []InitReloc{{Label: fn}},
	})
}

// addGlobal allocates the object declared by decl, a file-scope variable, a
// static local or a static compound literal, under the given symbol name.
func (g *irGen) addGlobal(decl *Node, name string) {
	g.pos = decl.Pos
	gbl := g.newGlobal(decl, name)
	if !decl.IsExtern {
		g.useSection(gbl.SectionName, decl.Name, gbl.ReadOnly)
	}
	if !decl.IsExtern && decl.Init != nil {
		g.genInitData(gbl, decl.Init)
	}
	g.prog.Globals = append(g.prog.Globals, *gbl)
	g.globals[name] = gbl
}

// resultSlot is the local that holds the address where a function puts a result
// that frontArch.resultByRef is true for. The prologue stores it there.
const resultSlot = "__x8_save"

func (g *irGen) genFunc(n *Node) {
	g.pos = n.Pos
	g.fn = &IRFunc{Name: n.Name, ReturnType: n.Type, ReturnPointee: n.Pointee,
		ReturnStructTag: n.StructTag, IsStatic: n.IsStatic, IsWeak: n.IsWeak, SectionName: n.SectionName,
		Align: funcAlignOf(g.prog.SymAttrs, n.Name), Debug: g.newFuncDebug(n)}
	g.tempN = 0
	g.labelN = 0
	g.lives, g.flow = slotLives{}, flowMarks{noReturn: g.promisedNoReturn(n)}
	g.locals = make(map[string]localInfo)
	g.currentFuncName, g.target = n.Name, targetOf(n)
	g.staticLocals = make(map[string]string)
	g.enterNest(n)
	g.lattices = localLattices(n, g.globalLattices)

	// A struct returned in memory: the caller passes the destination address,
	// which the prologue saves in the frame.
	if n.Type == TypeStruct && tgt.front.resultByRef(n.StructTag, g.prog.StructDefs) {
		g.addLocal(resultSlot, ptrCType(leafCType(TypeVoid)), 0)
	}

	nparams := len(n.Children) - 1
	realParams := 0
	for i := 0; i < nparams; i++ {
		p := n.Children[i]
		if p.Name == "..." {
			g.fn.IsVariadic = true
			continue
		}
		if d := g.fn.Debug; d != nil {
			d.params = append(d.params, g.frameVar(p, typeOf(p)))
		}
		if sizeVarOf(typeOf(p), g.prog.StructDefs) != "" { // a pointer to a copy: vmir.go
			p = &Node{Name: p.Name, Pos: p.Pos, Type: TypePtr, Pointee: typeOf(p)}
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
	g.vlas = nil
	g.enterNonlocal()
	g.fn.Instrumented = g.instrumented(n)
	g.profileCall("__cyg_profile_func_enter")

	for _, def := range n.RunTimeStructs {
		// An expression may have the type of one that it defines.
		var reported []string
		sd := buildStructDef(def, &reported, g.prog.StructDefs)
		g.prog.StructDefs[sd.Name] = sd
	}

	body := n.Children[len(n.Children)-1]
	g.vlas, g.labelVLAs, g.gotos = nil, map[string][]IRAddr{}, nil
	g.cleanup = cleanupState{atLabel: map[string][]liveCleanup{}}
	g.genItems(body)
	if d := g.fn.Debug; d != nil {
		d.open = nil
	}

	// Implicit void return at end of function, if something reaches it.
	if g.ends(body, true) {
		g.flow.end = true
		at := g.pos
		if d := g.fn.Debug; d != nil && d.end.line > 0 {
			g.pos = srcPos{file: d.end.file, line: d.end.line}
		}
		g.emitReturn(Quad{Op: IRReturn})
		g.pos = at // an error names the same line with -g and without
	}
	g.genGotoPads()
	g.resolveGotos()
	g.leaveNest()
	g.warnReturns(n)
	g.prog.Funcs = append(g.prog.Funcs, g.fn)
}

// genCompound generates a block.
func (g *irGen) genCompound(n *Node) {
	g.openBlock()
	g.genItems(n)
	g.closeBlock()
}

// genItems generates what is in a block.
func (g *irGen) genItems(n *Node) {
	g.noteBlock(n)
	// A statement that nothing reaches is left out, and one that only a
	// label in it leads into is compiled from there on (deadcode.go).
	entry, dead := g.takeDead(n)
	reached := !dead
	for _, child := range n.Children {
		enters := !reached && entry.enters(child)
		switch {
		case reached || entry.selects(child) || enters && !isStatement(child):
			g.genBlockItem(child, true)
		case enters:
			g.genDead(child, entry.noCases)
		case !isStatement(child):
			g.genBlockItem(child, false)
		}
		if reached || enters {
			reached = g.ends(child, reached)
		}
	}
}

// genBlockItem generates one declaration or statement of a block. An object
// whose declaration nothing reaches exists all the same, for the statements
// after a label that name it, but is not initialized (initialized is false).
func (g *irGen) genBlockItem(child *Node, initialized bool) {
	defer g.endLives(g.beginLives(&g.lives.stmt))
	{
		g.pos = child.Pos
		defer g.fn.Debug.finish(g.fn.Debug.begin())
		if child.Kind == KindStructDef {
			// Inline struct/union type defined inside a function body.
			var defErrs []string // reported by semcheck
			sd := buildStructDef(child, &defErrs, g.prog.StructDefs)
			g.prog.StructDefs[sd.Name] = sd
			g.noteDecl(child)
			return
		}
		if child.Kind == KindFunDecl || child.Kind == KindEnumDef {
			g.noteDecl(child) // no codegen needed
			return
		}
		if child.Kind == KindVarDecl && child.IsConst {
			return // const locals are folded away by semcheck; no storage needed
		}
		if child.Kind == KindVarDecl {
			// Static locals are allocated as globals with a mangled name.
			if child.IsStatic {
				mangledName := fmt.Sprintf("__static_%s_%s", g.currentFuncName, child.Name)
				g.staticLocals[child.Name] = mangledName
				if child.AsmLabel != "" {
					if g.staticLabels == nil {
						g.staticLabels, g.staticLabelPos = make(map[string]string), make(map[string]srcPos)
					}
					g.staticLabels[mangledName] = child.AsmLabel
					g.staticLabelPos[child.AsmLabel] = child.Pos
				}
				g.locals[child.Name] = localInfo{isArray: child.Type == TypeIntArray, isStatic: true}
				g.addGlobal(child, mangledName)
				if v, d := g.globals[mangledName].Debug, g.fn.Debug; v != nil && d != nil {
					v.local = true
					d.declare(v)
				}
				if child.Kept {
					// For the object file of macOS: the linker keeps it.
					if g.prog.SymAttrs == nil {
						g.prog.SymAttrs = map[string]*SymbolAttrs{}
					}
					g.prog.SymAttrs[mangledName] = &SymbolAttrs{Kept: true}
				}
				return
			}
			ct := typeOf(child)
			g.declareLocal(child, ct)
			if size := sizeVarOf(ct, g.prog.StructDefs); size != "" {
				g.allocVLA(child.Name, g.addrOf(size), max(child.Align, alignofCT(ct, g.prog.StructDefs)))
				if child.Zeroed {
					g.clearVLA(child.Name, g.addrOf(size))
				}
				g.declareCleanup(child)
				return
			}
			addr := g.addLocal(child.Name, ct, child.Align)
			g.bornInBlock()
			for _, size := range selfSizes(child) {
				g.genBlockItem(size, initialized)
			}
			switch {
			case len(child.Children) == 0 && readsPlatformRegister(child):
				g.storeLVal(lval{ct: ct, direct: addr}, g.platformRegister())
			case len(child.Children) == 0 || !initialized:
			case child.Init != nil && !(ct.Kind == TypeStruct && child.Children[0].Kind != KindInitList):
				g.genInitPlan(child.Init, g.aggregatePtr(addr))
			case ct.Kind == TypeStruct:
				g.storeLVal(lval{ct: ct, base: g.aggregatePtr(addr)}, g.genStructValue(child.Children[0]))
			default:
				g.storeLVal(lval{ct: ct, direct: addr}, g.genExprAs(child.Children[0], ct.Kind))
			}
			g.enterBody(child)
			g.declareCleanup(child)
		} else {
			g.genStmt(child)
		}
	}
}

// genStructValue evaluates a struct-typed expression and returns the address of
// its value.
func (g *irGen) genStructValue(n *Node) IRAddr {
	if n.Type != TypeStruct {
		panic(layoutError{err: fmt.Errorf("struct initialized or assigned from a non-struct expression")})
	}
	return g.genExpr(n)
}

func (g *irGen) genStmt(n *Node) {
	if n == nil {
		return
	}
	outer := g.pos
	if n.Pos.line > 0 {
		g.pos = n.Pos
	}
	begun := g.fn.Debug.begin()
	g.stmt(n)
	g.fn.Debug.finish(begun)
	g.pos = outer // what follows is of the statement that n is in; not on a panic, as in genExpr
}

func (g *irGen) stmt(n *Node) {
	defer g.endLives(g.beginLives(&g.lives.stmt))
	switch n.Kind {
	case KindExprStmt:
		if len(n.Children) > 0 && n.Name != "" {
			g.genExpr(n.Children[0]) // the operand of an asm without instructions
		} else if len(n.Children) > 0 {
			g.genDiscard(n.Children[0])
		}
	case KindCompound:
		defer g.endLives(g.beginLives(&g.lives.block))
		depth := g.scopeDepth()
		g.genCompound(n)
		g.leaveScope(depth)
	case KindSelection:
		g.genIf(n)
	case KindIteration:
		g.genWhile(n)
	case KindFor:
		g.genFor(n)
	case KindAsm:
		g.genAsm(n)
	case KindAsmTies:
		g.genAsmTies(n)
	case KindDoWhile:
		g.genDoWhile(n)
	case KindSwitch:
		g.genSwitch(n)
	case KindCase:
		// The label is the way in, but not that of a switch whose dispatch
		// is known or not reached (deadcode.go).
		entry, dead := g.takeDead(n)
		g.emitLabel(g.caseLabels[n])
		if stmt := n.Children[len(n.Children)-1]; dead && entry.noCases {
			g.genDead(stmt, true)
		} else {
			g.genStmt(stmt)
		}
	case KindBreak:
		if len(g.loopStack) == 0 {
			panic("break outside loop")
		}
		loop := g.loopStack[len(g.loopStack)-1]
		g.runCleanups(loop.cleanups)
		g.releaseVLAs(loop.vlas)
		g.emitJump(loop.breakLabel)
	case KindContinue:
		// In C, `continue` targets the enclosing loop, skipping any
		// intervening switch statements on the loop stack.
		found := false
		for i := len(g.loopStack) - 1; i >= 0; i-- {
			if !g.loopStack[i].isSwitch {
				g.runCleanups(g.loopStack[i].cleanups)
				g.releaseVLAs(g.loopStack[i].vlas)
				g.emitJump(g.loopStack[i].continueLabel)
				found = true
				break
			}
		}
		if !found {
			panic("continue outside loop")
		}
	case KindGoto:
		g.genGoto(n.Name)
	case KindIndirectGoto:
		addr := g.genExpr(n.Children[0])
		g.emit(Quad{Op: IRIndirectJump, Src1: addr})
	case KindLabel:
		g.takeDead(n) // the label is the way in
		g.genLabel(n.Name)
		g.genStmt(n.Children[0])
	case KindReturn:
		g.flow.returns = append(g.flow.returns, returnPos(n))
		if len(n.Children) > 0 && g.fn.ReturnType == TypeVoid {
			// "return void_expr;" in a void function: evaluate for side effects, then return.
			g.genDiscard(n.Children[0])
			g.emitReturn(Quad{Op: IRReturn})
			return
		}
		if len(n.Children) > 0 {
			// Struct-by-value return: emit IRReturn with TypeHint=TypeStruct.
			if g.fn.ReturnType == TypeStruct {
				if g.returnRunTime(n.Children[0]) {
					return
				}
				g.emitReturn(Quad{Op: IRReturn, TypeHint: TypeStruct,
					Src1: g.genStructValue(n.Children[0]), StructTag: g.fn.ReturnStructTag})
				return
			}
			v := g.genExprAs(n.Children[0], g.fn.ReturnType)
			g.emitReturn(Quad{Op: IRReturn, Src1: v})
		} else {
			g.emitReturn(Quad{Op: IRReturn})
		}
	case KindVarDecl, KindStructDef, KindFunDecl, KindEnumDef:
		// C99 declarations in statement position (e.g. inside switch cases).
		// Wrap in a synthetic compound and delegate to genItems.
		synth := &Node{Kind: KindCompound, Children: []*Node{n}}
		g.genItems(synth)
	}
}

func (g *irGen) genIf(n *Node) {
	cond, then, els := n.Children[0], n.Children[1], (*Node)(nil)
	if len(n.Children) > 2 {
		els = n.Children[2]
	}
	elseLabel := g.newLabel()
	endLabel := g.newLabel()
	entry, dead := g.takeDead(n)
	if !dead && g.neverReturns(cond) {
		g.genExpr(cond)
		dead = true
	}
	if dead {
		// Neither the condition nor the start of an arm is reached.
		g.genDead(then, entry.noCases)
		if g.ends(then, false) {
			g.emitJump(endLabel)
		}
		g.genDead(els, entry.noCases)
		g.emitLabel(endLabel)
		return
	}
	if excluded(cond, condTrue, then) {
		g.genDecided(cond)
		g.genStmt(els)
		return
	}
	if els != nil && excluded(cond, condFalse, els) {
		g.genDecided(cond)
		g.genStmt(then)
		return
	}

	// An arm that the condition excludes and a label leads into is compiled
	// from the label on.
	known := cond.Cond.value()
	switch known {
	case condFalse:
		g.genDecided(cond)
		g.emitJump(elseLabel)
		g.genDead(then, false)
	case condTrue:
		g.genDecided(cond)
		g.genStmt(then)
	default:
		g.branch(IRJumpF, cond, elseLabel)
		g.genStmt(then)
	}
	if els == nil {
		g.emitLabel(elseLabel)
		return
	}
	// The jump past the other arm, if something reaches it.
	if g.ends(then, known != condFalse) {
		g.emitJump(endLabel)
	}
	g.emitLabel(elseLabel)
	if known == condTrue {
		g.genDead(els, false)
	} else {
		g.genStmt(els)
	}
	g.emitLabel(endLabel)
}

func (g *irGen) genWhile(n *Node) {
	cond, body := n.Children[0], n.Children[1]
	entry, dead := g.takeDead(n)
	if excluded(cond, condTrue, body) {
		if !dead {
			g.genDecided(cond)
		}
		return
	}
	startLabel := g.newLabel()
	endLabel := g.newLabel()

	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, continueLabel: startLabel, vlas: len(g.vlas), cleanups: len(g.cleanup.live)})
	g.emitLabel(startLabel)
	if dead && !g.loopsBack(body) {
		g.genDead(body, entry.noCases) // nothing reaches the condition
	} else if g.genLoopBody(cond, body, endLabel) {
		g.emitJump(startLabel)
	}
	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

func (g *irGen) genFor(n *Node) {
	// Children: [init|nil, cond|nil, post|nil, body]
	condLabel := g.newLabel()
	postLabel := g.newLabel()
	endLabel := g.newLabel()

	// init — may be a compound (comma-init) or a plain expression. Its
	// declarations are in scope until the end of the loop.
	depth := g.scopeDepth()
	entry, dead := g.takeDead(n)
	g.openBlock()
	defer g.closeBlock()
	switch init := n.Children[0]; {
	case init == nil:
	case init.Kind != KindCompound && !dead:
		g.genDiscard(init)
	case init.Kind == KindCompound:
		if dead {
			g.dead = deadEntry{stmt: init} // declared, not initialized
		}
		g.genItems(init)
	}
	dead = dead || g.forInitNeverReturns(n)

	if excluded(n.Children[1], condTrue, n.Children[2], n.Children[3]) {
		if !dead {
			g.genDecided(n.Children[1])
		}
		g.leaveScope(depth)
		return
	}

	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, continueLabel: postLabel, vlas: len(g.vlas), cleanups: len(g.cleanup.live)})
	if dead && !g.loopsBack(n.Children[3]) {
		// Nothing reaches the condition or what follows the body.
		g.genDead(n.Children[3], entry.noCases)
		g.emitLabel(endLabel)
		g.loopStack = g.loopStack[:len(g.loopStack)-1]
		g.leaveScope(depth)
		return
	}
	g.emitLabel(condLabel)

	// cond (nil = loop forever), body
	back := g.genLoopBody(n.Children[1], n.Children[3], endLabel)

	// post — may be a compound (comma-post) or a plain expression
	if post := n.Children[2]; back {
		g.emitLabel(postLabel)
		if post != nil && post.Kind == KindCompound {
			g.genStmt(post)
		} else if post != nil {
			g.genDiscard(post)
		}
		g.emitJump(condLabel)
	}
	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
	g.leaveScope(depth)
}

func (g *irGen) genDoWhile(n *Node) {
	body, cond := n.Children[0], n.Children[1]
	startLabel := g.newLabel()
	contLabel := g.newLabel()
	endLabel := g.newLabel()

	// Where nothing reaches the start of the statement, it is the condition
	// that leads to the start of the body, if something reaches that and it
	// is not known to be false. back: something reaches the condition.
	entry, dead := g.takeDead(n)
	back := g.ends(body, !dead) || hasJump(body, KindContinue)
	known := cond.Cond.value()
	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, continueLabel: contLabel, vlas: len(g.vlas), cleanups: len(g.cleanup.live)})
	g.emitLabel(startLabel)
	if dead && (!back || known == condFalse) {
		g.genDead(body, entry.noCases)
	} else {
		g.genStmt(body)
	}
	g.emitLabel(contLabel)
	switch {
	case !back:
	case dead && known == condFalse:
		g.genDecided(cond)
	default:
		g.branch(IRJumpT, cond, startLabel)
	}
	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

func (g *irGen) genSwitch(n *Node) {
	// Children: [switchExpr, body]
	endLabel := g.newLabel()
	g.loopStack = append(g.loopStack, loopLabels{breakLabel: endLabel, isSwitch: true, vlas: len(g.vlas), cleanups: len(g.cleanup.live)})

	cases := switchCases(n.Children[1])
	_, dead := g.takeDead(n)
	if !dead && g.neverReturns(n.Children[0]) {
		g.genExpr(n.Children[0])
		dead = true
	}
	if dead {
		// The dispatch is not reached, so no case label is.
		for _, c := range cases {
			g.caseLabels[c] = g.newLabel()
		}
		g.genDead(n.Children[1], true)
		g.emitLabel(endLabel)
		g.loopStack = g.loopStack[:len(g.loopStack)-1]
		return
	}
	if selected, ok := knownDispatch(n, cases); ok {
		// The value is the same in every execution (decideSwitch): no
		// comparisons, and the body without what the label does not reach.
		if n.Cond.evaluated() {
			g.genDiscard(n.Children[0])
		}
		target := endLabel
		for _, c := range cases {
			g.caseLabels[c] = g.newLabel()
			if c == selected {
				target = g.caseLabels[c]
			}
		}
		g.emitJump(target)
		g.dead = deadEntry{stmt: n.Children[1], noCases: true, selected: selected}
		g.genStmt(n.Children[1])
		g.emitLabel(endLabel)
		g.loopStack = g.loopStack[:len(g.loopStack)-1]
		return
	}

	// The case constants already have this type (checkCases), or convert to
	// it where it has 128 bits.
	ctlType := promotedType(n.Children[0])
	fold := g.foldSwitch(n.Children[0])
	val := g.genExprAs(n.Children[0], ctlType) // canonical also for a wide bit-field

	// Emit the comparison chain, then the body with its labels.
	defaultLabel := endLabel
	for _, c := range cases {
		label := g.newLabel()
		g.caseLabels[c] = label
		if c.Val == -1 {
			defaultLabel = label
			continue
		}
		if c.Val == caseRange {
			// low <= val && val <= high, in the type of val; a range with
			// high below low has no values.
			below := g.newLabel()
			low := g.genArith(">=", ctlType, val, g.genExprAs(c.Children[0], ctlType))
			g.emit(Quad{Op: IRJumpF, Src1: low, Extra: below})
			high := g.genArith("<=", ctlType, val, g.genExprAs(c.Children[1], ctlType))
			g.decided(IRJumpT, fold.has(c.Children[:2], ctlType))
			g.emit(Quad{Op: IRJumpT, Src1: high, Extra: label})
			g.emitLabel(below)
			continue
		}
		cmp := g.genArith("==", ctlType, val, g.genExprAs(c.Children[0], ctlType))
		g.decided(IRJumpT, fold.has(c.Children[:1], ctlType))
		g.emit(Quad{Op: IRJumpT, Src1: cmp, Extra: label})
	}
	g.noDefault(fold)
	g.emitJump(defaultLabel)
	g.genDead(n.Children[1], false)

	g.emitLabel(endLabel)
	g.loopStack = g.loopStack[:len(g.loopStack)-1]
}

// genExpr generates IR for an expression and returns the address of its result.
func (g *irGen) genExpr(n *Node) IRAddr {
	outer := g.pos
	if n.Pos.line > 0 {
		g.pos = n.Pos
	}
	v := g.exprValue(n)
	g.pos = outer // not on a panic: genIR reports the innermost position
	return v
}

func (g *irGen) exprValue(n *Node) IRAddr {
	if n.Folded != nil {
		n = n.Folded
	}
	switch n.Kind {

	case KindNum:
		return IRAddr{Kind: AddrConst, IVal: n.Val}

	case KindCharLit:
		return IRAddr{Kind: AddrConst, IVal: n.Val}

	case KindFNum:
		return g.fpConst(n.FVal)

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
		if child.Kind == KindVar && g.isFuncName(child) || child.Kind == KindStrLit {
			return g.genExpr(child)
		}
		return g.lvalAddr(g.genLVal(child))

	case KindDeref:
		// Dereferencing a function pointer yields the function, whose value is
		// again its address.
		if pt := n.Children[0]; pt.Type == TypeFuncPtr || pt.Pointee != nil && pt.Pointee.IsFuncType {
			return g.genExpr(pt)
		}
		if g.usesHeld(n) {
			return g.partOfHeld(n)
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
			if _, ok := g.nestTaken[n.Name]; !ok && strings.Contains(n.Name, ".") {
				if g.nestTaken == nil {
					g.nestTaken = map[string]srcPos{}
				}
				g.nestTaken[n.Name] = g.pos
			}
			g.emit(Quad{Op: IRFuncAddr, Dst: dst, Extra: n.Name})
			return dst
		}
		if n.CT != nil && n.CT.Atomic {
			return g.loadLVal(g.genLVal(n))
		}
		if n.CT != nil && n.CT.Volatile && n.Type != TypeIntArray && n.Type != TypeStruct {
			// A volatile object is read where it is evaluated, also if
			// nothing uses the value: "v;" is an access.
			return g.snapshot(g.addrOf(n.Name), n.Type)
		}
		addr := g.addrOf(n.Name)
		if n.Type == TypeIntArray { // decays to a pointer to the first element
			tmp := g.newTemp()
			g.emit(Quad{Op: IRGetAddr, Dst: tmp, Src1: addr})
			return tmp
		}
		return addr // the back end loads it with the width of its type

	case KindIndexExpr, KindFieldAccess:
		if g.usesHeld(n) {
			return g.partOfHeld(n)
		}
		return g.loadLVal(g.genLVal(n))

	case KindAssign:
		return g.genAssign(n)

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
		return g.genBinOp(n)

	case KindLogAnd:
		if excluded(n.Children[0], condTrue, n.Children[1]) {
			g.genDecided(n.Children[0])
			return constAddr(0)
		}
		dst := g.newTemp()
		doneL := g.newLabel()
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 0}})
		g.branch(IRJumpF, n.Children[0], doneL)
		g.branch(IRJumpF, n.Children[1], doneL)
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 1}})
		g.emitLabel(doneL)
		return dst

	case KindLogOr:
		if excluded(n.Children[0], condFalse, n.Children[1]) {
			g.genDecided(n.Children[0])
			return constAddr(1)
		}
		dst := g.newTemp()
		doneL := g.newLabel()
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 1}})
		g.branch(IRJumpT, n.Children[0], doneL)
		g.branch(IRJumpT, n.Children[1], doneL)
		g.emit(Quad{Op: IRCopy, Dst: dst, Src1: IRAddr{Kind: AddrConst, IVal: 0}})
		g.emitLabel(doneL)
		return dst

	case KindCommaExpr:
		// C comma operator: evaluate left for side effects, return value of right.
		g.genDiscard(n.Children[0])
		return g.genExpr(n.Children[1])

	case KindTernary:
		return g.genTernary(n)

	case KindCondValue:
		return g.condValues[n] // genTernary evaluated it

	case KindUnary:
		return g.genUnary(n)

	case KindCall, KindFuncPtrCall, KindIndirectCall:
		return g.genAnyCall(n)

	case KindVAArg:
		return g.genVAArg(n)

	case KindCast:
		if n.Type == TypeVoid {
			g.genDiscard(n.Children[0])
			return IRAddr{Kind: AddrNone}
		}
		if vectorNode(n) != nil || vectorNode(n.Children[0]) != nil {
			return g.genVectorCast(n)
		}
		if isComplex(n) || isComplex(n.Children[0]) {
			return g.genComplexCast(n)
		}
		return g.genExprAs(n.Children[0], n.Type)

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
	unnamed   bool     // the "..." of a variadic function takes it
	runTime   *CType   // for the address of a VM structure (vmir.go): its type
	use       heldUse  // and what was allocated before the arguments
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
	use := g.beginUse()
	for i, arg := range children {
		unnamed := callee != nil && callee.Variadic && i >= len(params)
		if isRunTimeStruct(arg, g.prog.StructDefs) {
			val := g.holding(func() IRAddr { return g.aggregatePtr(g.genStructValue(arg)) })
			slots = append(slots, callArgSlot{addr: val, typ: TypePtr, unnamed: unnamed, runTime: typeOf(arg), use: use})
			continue
		}
		if arg.Type == TypeStruct {
			slots = append(slots, callArgSlot{addr: g.genStructArg(arg), typ: TypeStruct, structTag: arg.StructTag, unnamed: unnamed})
			continue
		}
		val := g.genExpr(arg)
		typ := decay(typeOf(arg)).Kind
		if i < len(params) {
			typ = params[i].Kind
			val = g.convert(val, arg.Type, typ)
		} else if typ == TypeFloat || typ == TypeFP16 {
			typ = TypeDouble
		}
		slots = append(slots, callArgSlot{addr: val, typ: typ, unnamed: unnamed})
	}
	return slots
}

// callResult returns fresh storage for the scalar result of a call.
func (g *irGen) callResult(t TypeKind) IRAddr {
	if isWide(t) {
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
		g.emit(Quad{Op: op, Src1: s.addr, TypeHint: s.typ, StructTag: s.structTag, Quiet: s.unnamed})
	}
}

func (g *irGen) genCall(n *Node) IRAddr {
	if n.AtomicCall != nil {
		return g.genAtomic(n, n.AtomicCall)
	}
	// Intercept GCC bit-manipulation intrinsics — emit inline IR, no call.
	switch n.Name {
	case "__builtin_clz", "__builtin_clzl", "__builtin_clzll",
		"__builtin_ctz", "__builtin_ctzl", "__builtin_ctzll",
		"__builtin_popcount", "__builtin_popcountl", "__builtin_popcountll",
		"__builtin_ffs", "__builtin_ffsl", "__builtin_ffsll":
		return g.genBuiltinBitop(n)
	case "__builtin_expect", "__builtin_expect_with_probability":
		// The value is the first argument as a long; the hints are
		// evaluated for their side effects.
		v := g.builtinArg(n, 0)
		for _, hint := range n.Children[1:] {
			g.genDiscard(hint)
		}
		return v
	case "__builtin_isless", "__builtin_islessequal", "__builtin_isgreater",
		"__builtin_isgreaterequal", "__builtin_islessgreater", "__builtin_isunordered":
		return g.genQuietCompare(n)
	case "__builtin_fma", "__builtin_fmaf", "__builtin_fmal":
		if n.Type == TypeQuad {
			return g.quadCall("fmal", TypeQuad, TypeQuad, g.builtinArg(n, 0), g.builtinArg(n, 1), g.builtinArg(n, 2))
		}
		g.emitCallArgParams(g.collectCallArgs(n.Children, n.Callee))
		dst := g.newTemp()
		g.emit(Quad{Op: IRFMA, Dst: dst, TypeHint: n.Type})
		return dst
	case "__va_start":
		dst := g.newTemp()
		g.emit(Quad{Op: IRVAStart, Dst: dst, Src1: g.aggregatePtr(g.rawVAList())})
		return dst
	case "__builtin_va_start":
		g.emit(Quad{Op: IRVAStart, Src1: g.vaListAddr(n.Children[0])})
		return IRAddr{}
	case "__builtin_va_copy":
		g.genVACopy(n.Children[0], n.Children[1])
		return IRAddr{}
	case "__builtin_va_end":
		g.genDiscard(n.Children[0])
		return IRAddr{}
	case "__builtin_unreachable":
		// No-op: generates no code. Returns a dummy temp.
		return g.newTemp()
	case "__builtin_frame_address":
		// __builtin_frame_address(0) — return current frame pointer as void*.
		dst := g.newTemp()
		g.emit(Quad{Op: IRFrameAddr, Dst: dst})
		return dst
	case "__builtin_bswap16", "__builtin_bswap32", "__builtin_bswap64":
		dst := g.newTemp()
		g.emit(Quad{Op: IRBswap, Dst: dst, Src1: g.builtinArg(n, 0), TypeHint: n.Callee.Params[0].Kind})
		return dst
	case "__builtin_alloca":
		// alloca(size): allocate size bytes on the stack.
		arg := g.builtinArg(n, 0)
		if g.vmHeld > 0 {
			// It would go with the value; gcc keeps it.
			panic(layoutError{err: fmt.Errorf("alloca beside a statement expression whose value has a size known only at run time is not supported")})
		}
		slotName := fmt.Sprintf("#alloca%d", g.tempN)
		g.tempN++
		slotAddr := g.addVLA(slotName, arg, 16)
		// The slot holds the allocated pointer. Load it via IRCopy (FP-relative slot → temp).
		result := g.newTemp()
		g.emit(Quad{Op: IRCopy, Dst: result, Src1: slotAddr})
		return result
	case "__builtin_copysign":
		mag := g.builtinArg(n, 0)
		sgn := g.builtinArg(n, 1)
		dst := g.newTemp()
		g.emit(Quad{Op: IRFCopySign, Dst: dst, Src1: mag, Src2: sgn})
		return dst
	case "__builtin_copysignl": // with binary128 only, else a macro
		return g.quadCopySign(g.builtinArg(n, 0), g.builtinArg(n, 1))
	}
	if dst, ok := g.genBuiltin(n); ok {
		return dst
	}
	if g.returnsTwice(n.Name) {
		g.fn.ReturnsTwice = true
	}
	g.runTimeResult(n)
	// Phase 1: materialize all args (inner calls complete here, draining pendingParams).
	slots := g.collectCallArgs(n.Children, n.Callee)
	// Phase 2: emit IRParams for THIS call only, and the call.
	return g.finishCall(Quad{Op: IRCall, Extra: g.inlineCopy(n.Name), Src1: constAddr(len(n.Children))}, n, slots)
}

// builtinArg evaluates argument i of a builtin that is expanded inline,
// converted to the type of the parameter.
func (g *irGen) builtinArg(n *Node, i int) IRAddr {
	if n.Callee == nil || i >= len(n.Callee.Params) {
		return g.genExpr(n.Children[i])
	}
	return g.genExprAs(n.Children[i], n.Callee.Params[i].Kind)
}

func (g *irGen) genBuiltinBitop(n *Node) IRAddr {
	arg := g.builtinArg(n, 0)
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
	return g.bornNow(&g.lives.stmt, g.addLocal(name, leafCType(TypeInt128), 0))
}

// widen128 converts an integer of type srcType to a 128-bit slot, extending it
// according to the signedness of srcType. A pointer is sign-extended, as with GCC.
func (g *irGen) widen128(addr IRAddr, srcType TypeKind) IRAddr {
	if is128(srcType) {
		return addr
	}
	slot := g.alloc128Slot()
	op := IR128FromI64
	if srcType == TypeUnsignedLong {
		op = IR128FromU64
	}
	g.emit(Quad{Op: op, Dst: slot, Src1: addr})
	return slot
}

// gen128Arith emits "l op r" on operands of 128-bit type t. A shift count is a
// 64-bit integer.
func (g *irGen) gen128Arith(op string, t TypeKind, l, r IRAddr) IRAddr {
	unsigned := t == TypeUint128
	if op == "/" || op == "%" {
		return g.divMod128(op, l, r, !unsigned)
	}
	var irOp IROpCode
	switch op {
	case "==":
		irOp = IR128Eq
	case "!=":
		irOp = IR128Ne
	case "<":
		irOp = IR128SLt
		if unsigned {
			irOp = IR128ULt
		}
	case "<=":
		irOp = IR128SLe
		if unsigned {
			irOp = IR128ULe
		}
	case ">":
		irOp = IR128SGt
		if unsigned {
			irOp = IR128UGt
		}
	case ">=":
		irOp = IR128SGe
		if unsigned {
			irOp = IR128UGe
		}
	case "+":
		irOp = IR128Add
	case "-":
		irOp = IR128Sub
	case "*":
		irOp = IR128Mul
	case "&":
		irOp = IR128And
	case "|":
		irOp = IR128Or
	case "^":
		irOp = IR128Xor
	case "<<":
		irOp = IR128Shl
	case ">>":
		irOp = IR128AShr
		if unsigned {
			irOp = IR128LShr
		}
	default:
		panic("irgen: operator " + op + " is not supported on __int128")
	}
	var dst IRAddr
	if isComparison(op) {
		dst = g.newTemp()
	} else {
		dst = g.alloc128Slot()
	}
	g.emit(Quad{Op: irOp, Dst: dst, Src1: l, Src2: r, TypeHint: t})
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
	zero := g.widen128(constAddr(0), TypeInt)
	one := g.widen128(constAddr(1), TypeInt)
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
	shifted := g.gen128Arith("<<", u, rem, constAddr(1))
	set(rem, g.gen128Arith("|", u, shifted, g.widen128(topBit(num), TypeInt)))
	set(num, g.gen128Arith("<<", u, num, constAddr(1)))
	when(g.binTemp(IRBitOr, carry, g.gen128Arith(">=", u, rem, den)), func() {
		set(rem, g.gen128Arith("-", u, rem, den))
		set(num, g.gen128Arith("|", u, num, one))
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
	return g.bornNow(&g.lives.stmt, g.addLocal(name, structCType(tag), 0))
}

// genCompoundLit emits IR for a (Type){init_list} compound literal.
// It allocates an anonymous local slot, zero-fills it, applies the init entries,
// and returns the IRAddr of the slot.
// For structs/arrays the return value is a pointer temp (IRAddr of AddrTemp holding address).
// For scalars the return value is the AddrLocal of the slot.
func (g *irGen) genCompoundLit(n *Node) IRAddr {
	if n.IsStatic {
		return g.genStaticLit(n)
	}
	name := fmt.Sprintf("#clit%d", g.tempN)
	g.tempN++

	ct := typeOf(n)
	baseAddr := g.bornNow(&g.lives.block, g.addLocal(name, ct, 0))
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
	// Its value outlives its statements.
	g.lives.held++
	defer func() { g.lives.held-- }()
	if isRunTimeStruct(n, g.prog.StructDefs) {
		return g.runTimeStmtExpr(n)
	}
	depth := g.scopeDepth()
	val := g.genStmtExprBody(n)
	if len(g.vlas) > depth.vlas && n.Type == TypeStruct {
		// The value may be an element of an array that is about to go.
		dst := g.allocStructSlot(n.StructTag)
		g.emit(Quad{Op: IRStructCopy, Dst: dst, Src1: val, Src2: constAddr(g.sizeof(typeOf(n)))})
		val = dst
	}
	if len(g.cleanup.live) > depth.cleanups && n.Type != TypeVoid {
		val = g.holdValue(val, typeOf(n)) // a cleanup may change the variable it is
	}
	g.leaveScope(depth)
	return val
}

func (g *irGen) genStmtExprBody(n *Node) IRAddr {
	g.openBlock()
	defer g.closeBlock()
	g.noteBlock(n)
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
		g.genItems(synth)
		return IRAddr{Kind: AddrConst, IVal: 0}
	}

	// Process everything up to (but not including) the last statement via genItems.
	// This registers var decls and emits intermediate statements.
	synth := &Node{Kind: KindCompound, Children: children[:lastStmtIdx]}
	g.genItems(synth)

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

	g.runTimeResult(n)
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

	g.runTimeResult(n)
	args := n.Children[1:]
	slots := g.collectCallArgs(args, n.Callee)
	return g.finishCall(Quad{Op: IRFuncPtrCall, Src1: fpVal}, n, slots)
}

// genPtrArith emits IR for pointer ± integer with automatic element-size scaling.
// ptrExpr is the pointer operand, idxExpr is the integer operand.
// pointee is the CType that the pointer points to (used to compute element size).
func (g *irGen) genPtrArith(ptrExpr, idxExpr *Node, pointee *CType, op string) IRAddr {
	ptrVal := g.genExpr(ptrExpr)
	idx := g.scaleBy(g.genExprAs(idxExpr, TypeLong), pointee)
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
