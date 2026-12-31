// arm64targetoperands.go — what an asm statement of C may ask for on AArch64, as
// target.go wants it (asmOperandRules), in terms of arm64operands.go.
package main

import "slices"

type arm64Operands struct{}

func (arm64Operands) constraint(text string, isOutput bool, output func(string) int) (asmConstraint, string) {
	return parseConstraint(text, isOutput, output)
}
func (arm64Operands) fits(letter rune, v int64) bool { return asmImmediateFits(letter, v) }
func (arm64Operands) text(p asmPlace, modifier byte) (string, bool) {
	return p.text(modifier)
}
func (arm64Operands) register(name string) (int, bool) { return boundRegister(name) }
func (arm64Operands) reserved(name string) bool {
	reg, ok := asmRegister(name)
	return ok && reg.reg == 31
}
func (arm64Operands) special() (frame, chain int) { return regFP, platformReg }
func (arm64Operands) bindable(reg int) bool {
	return slices.Contains(asmRegs, reg) || reg == 18 || reg == 30
}
func (arm64Operands) choice() (general, vector []int) { return asmRegs, asmVecs }
func (arm64Operands) preserved(reg int) bool          { return calleeSaved(reg) }
