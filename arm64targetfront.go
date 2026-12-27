// arm64targetfront.go — the C front end of AArch64 as target.go wants it (frontArch),
// in terms of the code that there is.
package main

type arm64Front struct{}

func (arm64Front) reset() { commandTarget = archTarget("armv8-a") }

func (arm64Front) machineOption(o *options, arg, rest string) error {
	switch rest { // these are the linker's (erratum.go)
	case "fix-cortex-a53-843419":
		o.machineRepair = a53Full
		return nil
	case "no-fix-cortex-a53-843419":
		o.machineRepair = a53Off
		return nil
	}
	return o.machineOption(arg, rest)
}

func (arm64Front) macros() string { return commandTarget.macros() }

func (arm64Front) features() targetFeatures { return commandTarget }

func (arm64Front) featuresOf(text string) (targetFeatures, bool) { return parseTarget(text) }

func (t armTarget) change(s string) (targetFeatures, []string) { return t.targetAttribute(s) }

func (t armTarget) half() bool { return t.with("fp16") }

// armFeaturesOf is what f, features of this target, has in it.
func armFeaturesOf(f targetFeatures) armTarget {
	t, _ := f.(armTarget)
	return t
}

func (arm64Front) headers() (texts, missing map[string]string) {
	return map[string]string{"arm_neon.h": armNeonHeader, "arm_fp16.h": armFP16Header, "arm_bf16.h": armBF16Header, "arm_acle.h": armACLEHeader}, nil
}

func (arm64Front) vaList() (*CType, *StructDef) { return structCType(vaListTag), vaListDef() }

// AAPCS64 has the same limit for both.
func (arm64Front) argByRef(tag string, defs map[string]*StructDef) bool {
	return abiTypeOf(TypeStruct, tag, defs).byRef
}

func (arm64Front) resultByRef(tag string, defs map[string]*StructDef) bool {
	return abiTypeOf(TypeStruct, tag, defs).byRef
}

func (arm64Front) builtins() targetBuiltins { return neonBuiltins{} }

// neonBuiltins are the intrinsics of ACLE (neon.go).
type neonBuiltins struct{}

func (neonBuiltins) declare(l *lexer)                          { l.declareNeonTypes() }
func (neonBuiltins) typeUsed(l *lexer, name string, ct *CType) { l.usesNeonType(name, ct) }
func (neonBuiltins) parsed(l *lexer)                           { l.knowIntrinsics() }

func (neonBuiltins) check(st *symTable, n *Node, errs *[]string) (TypeKind, bool) {
	f := st.intrinsic(n.Name)
	if f == nil {
		return 0, false
	}
	for _, arg := range n.Children {
		checkExpr(arg, st, errs)
	}
	return st.checkIntrinsic(n, f, errs), true
}

func (neonBuiltins) gen(g *irGen, n *Node) (IRAddr, bool) {
	if n.Op != neonOp {
		return IRAddr{}, false
	}
	return g.genIntrinsic(n), true
}
