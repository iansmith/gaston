// arm64targetfront.go — the C front end of AArch64 as target.go wants it (frontArch),
// in terms of the code that there is.
package main

import "gaston/internal/muslsrc"

type arm64Front struct{}

func (arm64Front) reset() { commandTarget, alignStrictly = archTarget("armv8-a"), false }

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

func (arm64Front) features() targetFeatures { return commandTarget }

func (arm64Front) featuresOf(text string) (targetFeatures, bool) { return parseTarget(text) }

func (t armTarget) change(s string) (targetFeatures, []string) { return t.targetAttribute(s) }

// ldaxr and stlxr for all sizes, and casp or its loop for 16 bytes, but no load of
// 16 bytes that is atomic by itself.
func (armTarget) atomics() (cas, lockFree int) { return 1 | 2 | 4 | 8 | 16, 1 | 2 | 4 | 8 }

func (t armTarget) half() bool { return t.with("fp16") }

// armFeaturesOf is what f, features of this target, has in it.
func armFeaturesOf(f targetFeatures) armTarget {
	t, _ := f.(armTarget)
	return t
}

func (arm64Front) pragmas() []string { return []string{"aarch64"} }

func (arm64Front) attributes() map[string][2]int {
	return map[string][2]int{
		"aarch64_vector_pcs":  {0, 0}, // the callee preserves other registers
		"arm_sve_vector_bits": {1, 1}, // the type gets a fixed vector length
	}
}

func (arm64Front) libc() *muslsrc.Port { return muslsrc.AArch64 }

// Neither has a meaning yet.
func (arm64Front) attribute(string, string) (attrSites, string) { return 0, "" }

// The prologue stores x29 and x30 at the frame pointer (callconv.go).
func (arm64Front) frameRecord() (caller, ret int) { return 0, 8 }

func (arm64Front) vaList() (*CType, *StructDef) {
	if targetSystem.vaListPointer {
		return ptrCType(leafCType(TypeChar)), nil
	}
	return structCType(vaListTag), vaListDef()
}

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
func (neonBuiltins) vector(name string) *vecType               { return neonType(name) }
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
