// arm64target.go — AArch64 as a target: the interfaces of target.go in terms of
// the code that there is.
package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"sort"

	"gaston/internal/muslsrc"
)

var arm64Target = &target{
	name:       "aarch64",
	title:      "AArch64",
	machine:    elf.EM_AARCH64,
	emulations: []string{"aarch64linux", "aarch64elf"},
	codeAlign:  4,
	maxPage:    dynPageSize,
	facts:      typeFacts{charSigned: plainCharSigned},
	code:       arm64Code{},
	asm:        arm64Asm{},
	link:       arm64Link{},
	front:      arm64Front{},
}

// ── code ──────────────────────────────────────────────────────────────────

type arm64Code struct{}

func (arm64Code) checkText(irp *IRProgram) error { return checkPlan9(irp) }

func (arm64Code) genText(irp *IRProgram, w io.Writer) error {
	genARM64(irp, w)
	return nil
}

func (arm64Code) genCode(in *codeInput) (*codeResult, error) {
	cb := newCodeBuilder(in.irp.Globals)
	cb.refs = in.refs
	gen := &elfGen{
		cb:            cb,
		pendingParams: make([]paramArg, 0, 8),
		globalKind:    globalKinds(in.irp),
		isObjMode:     true,
		localFuncs:    in.local,
		structDefs:    in.irp.StructDefs,
		unit:          in.unit,
		asms:          in.irp.Asms,
	}
	for _, fn := range in.funcs {
		if err := gen.genFunc(fn); err != nil {
			return nil, err
		}
	}
	if err := cb.applyFixups(); err != nil {
		return nil, err
	}
	res := cb.result()
	res.align = sectionAlign(in.funcs)
	return res, nil
}

// result is the code of cb as the neutral parts take it.
func (cb *codeBuilder) result() *codeResult {
	res := &codeResult{align: 4, labels: map[string]uint64{}, ends: map[string]uint64{}, used: cb.addrUsed}
	for _, w := range cb.instrs {
		res.text = binary.LittleEndian.AppendUint32(res.text, w)
	}
	for name, at := range cb.labels {
		res.labels[name] = uint64(at) * 4
	}
	for name, at := range cb.funcEnds {
		res.ends[name] = uint64(at) * 4
	}
	add := func(at int, rtype uint32, kind refKind, name string) {
		res.refs = append(res.refs, codeRef{off: uint64(at) * 4, rtype: rtype, kind: kind, name: name})
	}
	for _, ref := range cb.tlsRefs {
		for _, r := range ref.relocs() {
			add(ref.at+r.at, r.rtype, refThread, ref.sym)
		}
	}
	kinds := map[addrKind]refKind{addrOfGlobal: refVar, addrOfString: refString, addrOfFunc: refFunc}
	for _, ref := range cb.addrRefs {
		for _, r := range ref.relocs() {
			add(ref.at+r.at, r.rtype, kinds[ref.kind], ref.name)
		}
	}
	for _, ref := range cb.externBLs {
		add(ref.at, rAArch64Call26, refCall, ref.sym)
	}
	sort.SliceStable(res.refs, func(i, j int) bool { return res.refs[i].off < res.refs[j].off })
	return res
}

// ── the assembler ─────────────────────────────────────────────────────────

type arm64Asm struct{}

// arm64Insn is an instruction of asmtable.go.
type arm64Insn struct{ asmInst }

func (arm64Asm) instruction(s *asmScanner, at int, name string) (asmInsn, *asmError) {
	inst, err := s.instruction(at, name)
	return &arm64Insn{inst}, err
}

func (*arm64Insn) sizes() []int { return []int{4} }

func (i *arm64Insn) encode(int) ([]byte, []asmFix, *asmError) {
	word, fix, err := encodeAsm(i.asmInst)
	if err != nil {
		return nil, nil, err
	}
	code := binary.LittleEndian.AppendUint32(nil, word)
	if fix == nil {
		return code, nil, nil
	}
	return code, []asmFix{{0, fix.typ, fix.val}}, nil
}

// arm64Directives are those of asmdirective.go and asmcfi.go that another
// target does not have, or has in its own way.
var arm64Directives = []string{
	".word", ".xword", ".inst", ".ltorg", ".pool", ".unreq", ".arch", ".cpu", ".arch_extension", ".variant_pcs",
	".tlsdesccall", ".tlsdescldr", ".tlsdescadd", ".cfi_negate_ra_state", ".cfi_b_key_frame",
}

func (arm64Asm) directives() map[string]asmDirective {
	m := map[string]asmDirective{}
	for _, name := range arm64Directives {
		m[name] = asmDirectives[name]
	}
	return m
}

func (arm64Asm) dataReloc(size int, pcrel bool) (uint32, bool) {
	types := map[int]elf.R_AARCH64{2: elf.R_AARCH64_ABS16, 4: elf.R_AARCH64_ABS32, 8: elf.R_AARCH64_ABS64}
	if pcrel {
		types = map[int]elf.R_AARCH64{2: elf.R_AARCH64_PREL16, 4: elf.R_AARCH64_PREL32, 8: elf.R_AARCH64_PREL64}
	}
	typ, ok := types[size]
	return uint32(typ), ok
}

func (arm64Asm) relocNamed(name string) (uint32, bool) {
	for t := elf.R_AARCH64(1); t < 1100; t++ {
		if t.String() == name {
			return uint32(t), true
		}
	}
	return 0, name == "R_AARCH64_NONE"
}

func (arm64Asm) nops(from uint64, n int) []byte { return asmNops(from, n) }

var arm64CFI = cfiFacts{
	codeAlign: 4, dataAlign: -8, column: 30, cfaReg: 31,
	register: func(s *asmScanner, word string) (int64, bool) {
		if r, ok := s.register(word); !ok {
			return 0, false
		} else if r.kind == opndReg {
			return int64(r.reg), true
		} else {
			return int64(64 + r.reg), true
		}
	},
}

func (arm64Asm) cfi() *cfiFacts { return &arm64CFI }

func (arm64Asm) operands() asmOperandRules { return arm64Operands{} }

type arm64Operands struct{}

func (arm64Operands) constraint(text string, isOutput bool, output func(string) int) (asmConstraint, string) {
	return parseConstraint(text, isOutput, output)
}
func (arm64Operands) fits(letter rune, v int64) bool { return asmImmediateFits(letter, v) }
func (arm64Operands) text(p asmPlace, modifier byte) (string, bool) {
	return p.text(modifier)
}
func (arm64Operands) register(name string) (int, bool) { return boundRegister(name) }
func (arm64Operands) bindable(reg int) bool {
	return slices.Contains(asmRegs, reg) || reg == 18 || reg == 30
}
func (arm64Operands) choice() (general, vector []int) { return asmRegs, asmVecs }
func (arm64Operands) preserved(reg int) bool          { return calleeSaved(reg) }

// ── the linker ────────────────────────────────────────────────────────────

type arm64Link struct{}

func (arm64Link) classify(rtype uint32) relocInfo {
	info := relocInfo{size: 4, align: 4}
	switch rtype {
	case rAArch64Abs64:
		return relocInfo{class: relocAbs, size: 8, align: 1, plain: true}
	case rAArch64Prel32:
		return relocInfo{class: relocPC, size: 4, align: 1, plain: true}
	case rAArch64Call26, rAArch64Jump26:
		info.class, info.near = relocCall, true
	case rAArch64CondBr19, rAArch64TstBr14:
		info.class, info.near = relocBranch, true
	case rAArch64LdPrelLo19, rAArch64AdrPrelLo21:
		info.class, info.near = relocPC, true
	case rAArch64AdrGotPage, rAArch64Ld64GotLo12NC:
		info.class = relocGOT
	case rAArch64Ld64GotPage15:
		info.class = relocGOTBase
	case rAArch64TLSLEAddHi12, rAArch64TLSLEAddLo12NC:
		info.class = relocTPLocal
	case rAArch64TLSIEAdrPage21, rAArch64TLSIELd64Lo12NC:
		info.class = relocTPSlot
	default:
		switch {
		case isTLSDesc(rtype):
			info.class = relocTLSDesc
		case isMovwUabs(rtype):
			info.class = relocAbsPart
		case isInsnReloc(rtype): // ADRP, and the low 12 bits that go with it
			info.class = relocPC
		default:
			return relocInfo{}
		}
	}
	return info
}

func (arm64Link) relocName(rtype uint32) string { return relocName(rtype) }

func (arm64Link) canApply(_ []byte, _ uint64, rtype uint32, form linkForm) bool {
	class := arm64Link{}.classify(rtype).class
	switch form {
	case formDirect:
		return class == relocGOT
	case formTPLocal:
		return class.thread()
	case formTPSlot:
		return class == relocTLSDesc
	case formNothing:
		return class == relocCall || class == relocBranch || rtype == rAArch64AdrPrelPgHi21 || rtype == rAArch64AdrPrelPgHi21NC
	}
	return class != relocUnknown
}

func (arm64Link) apply(text []byte, off uint64, rtype uint32, form linkForm, place, target uint64) error {
	switch rtype {
	case rAArch64Abs64:
		binary.LittleEndian.PutUint64(text[off:], target)
		return nil
	case rAArch64Prel32:
		d := target - place
		if n := int64(d); n < -1<<31 || n >= 1<<32 {
			return fmt.Errorf("the distance is out of range (%d bytes)", n)
		}
		binary.LittleEndian.PutUint32(text[off:], uint32(d))
		return nil
	}
	insn := binary.LittleEndian.Uint32(text[off:])
	insn, err := arm64Apply(insn, rtype, form, place, target)
	if err == nil {
		binary.LittleEndian.PutUint32(text[off:], insn)
	}
	return err
}

// arm64Apply is apply for one instruction. relocInsn has the direct and the
// local form of the types that load from the GOT; as given they are those of an
// ordinary load.
func arm64Apply(insn, rtype uint32, form linkForm, place, target uint64) (uint32, error) {
	switch form {
	case formDirect, formTPLocal:
		return relocInsn(insn, rtype, place, target)
	case formNothing:
		switch rtype {
		case rAArch64Call26, rAArch64Jump26:
			return encNOP(), nil
		case rAArch64CondBr19, rAArch64TstBr14:
			return relocInsn(insn, rtype, place, place+4)
		}
		return encMOVZ(int(insn&31), 0, 0), nil
	}
	switch rtype {
	case rAArch64TLSIEAdrPage21, rAArch64TLSDescAdrPage21:
		rtype = rAArch64AdrPrelPgHi21
	case rAArch64Ld64GotLo12NC, rAArch64TLSIELd64Lo12NC:
		rtype = rAArch64Ldst64AbsLo12NC
	case rAArch64TLSDescLd64Lo12:
		if form == formTPSlot {
			insn = insn&^31 | insn>>5&31 // into X0, where the function returns it
		}
		rtype = rAArch64Ldst64AbsLo12NC
	case rAArch64TLSDescAddLo12:
		if form == formTPSlot {
			return encNOP(), nil
		}
		rtype = rAArch64AddAbsLo12NC
	case rAArch64TLSDescCall:
		if form == formTPSlot {
			return encNOP(), nil
		}
		return insn, nil
	case rAArch64Ld64GotPage15:
		d := target - place&^0xfff
		if d >= 1<<15 {
			return 0, fmt.Errorf("the global offset table is too large for -fpic; recompile with -fPIC")
		}
		return insn&^(0xfff<<10) | uint32(d>>3)<<10, nil
	}
	return relocInsn(insn, rtype, place, target)
}

var arm64Dyn = dynRelocs{
	abs: rAArch64Abs64, globDat: rAArch64GlobDat, jumpSlot: rAArch64JumpSlot, relative: rAArch64Relative,
	copy: rAArch64Copy, tpOffset: rAArch64TLSTPRel64, tlsDesc: rAArch64TLSDesc,
}

func (arm64Link) dyn() *dynRelocs { return &arm64Dyn }

var arm64PLT = pltShape{header: pltHeader, entry: pltEntrySize, gotHeader: gotPltHeader, write: writeArm64PLT,
	lazy: func(plt uint64, _ int) uint64 { return plt }}

func (arm64Link) plt() *pltShape { return &arm64PLT }

func writeArm64PLT(text []byte, plt, got uint64, n int) error {
	put := func(at uint64, code []uint32, first uint64, slot uint64) error {
		for i, insn := range code {
			var err error
			switch here := at + uint64(i)*4; uint64(i) - first {
			case 0:
				insn, err = relocInsn(insn, rAArch64AdrPrelPgHi21, plt+here, slot)
			case 1:
				insn, err = relocInsn(insn, rAArch64Ldst64AbsLo12NC, plt+here, slot)
			case 2:
				insn, err = relocInsn(insn, rAArch64AddAbsLo12NC, plt+here, slot)
			}
			if err != nil {
				return fmt.Errorf("linker: the PLT: %w", err)
			}
			binary.LittleEndian.PutUint32(text[at+uint64(i)*4:], insn)
		}
		return nil
	}
	if err := put(0, pltHeaderCode[:], 1, got+16); err != nil {
		return err
	}
	for i := range uint64(n) {
		if err := put(pltHeader+i*pltEntrySize, pltEntryCode[:], 0, got+gotPltHeader+8*i); err != nil {
			return err
		}
	}
	return nil
}

func (arm64Link) tpOffset(vaddr, _, align uint64) uint64 { return tpOffset(vaddr, align) }

func (arm64Link) loader() string { return muslsrc.DefaultLoader }

func (arm64Link) routines(set routineSet, needs routineNeeds) []linkRoutine {
	flagged := func(prims []muslPrim) (out []linkRoutine) {
		for _, p := range prims {
			out = append(out, p.routine())
			out[len(out)-1].flag = lseFlagName
		}
		return out
	}
	var out []linkRoutine
	plain := func(prims []muslPrim) {
		for _, p := range prims {
			out = append(out, p.routine())
		}
	}
	switch set {
	case routinesDefault:
		return []linkRoutine{{name: muslEntry, refs: []string{"main", "exit", "__posix_stdio_init"}, code: func() (*codeResult, error) {
			return emitPicolibcRuntime(needs.threads, needs.flag, needs.environ).linked()
		}}}
	case routinesMusl:
		prims := slices.Clone(muslPrims)
		if needs.dynamic {
			for i := range prims {
				if prims[i].name == muslEntry {
					prims[i].emit = new(dynLinker).emitStart
				}
			}
		}
		if needs.flag {
			prims = withLSEInit(prims)
		}
		plain(prims)
	case routinesLoader:
		plain(ldsoPrims)
	case routinesHelpers:
		out = flagged(lsePrims)
		plain(cachePrims)
		plain(quadPrims())
		out = append(out, linkRoutine{name: lseInit, flag: lseFlagName, code: func() (*codeResult, error) {
			cb := newCodeBuilder(nil)
			cb.defineLabel(lseInit)
			emitLSELibInit(cb)
			return cb.linked()
		}})
	}
	return out
}

func (p muslPrim) routine() linkRoutine {
	return linkRoutine{name: p.name, aliases: p.aliases, inner: p.inner, refs: p.refs, code: func() (*codeResult, error) {
		cb := newCodeBuilder(nil)
		cb.defineLabel(p.name)
		for _, alias := range p.aliases {
			cb.defineLabel(alias)
		}
		p.emit(cb)
		return cb.linked()
	}}
}

// linked is result for a routine of the linker: a branch to what it does not
// define itself is a relocation.
func (cb *codeBuilder) linked() (*codeResult, error) {
	var inside []branchFixup
	var outside []codeRef
	for _, fx := range cb.fixups {
		if _, ok := cb.labels[fx.label]; ok {
			inside = append(inside, fx)
			continue
		}
		types := map[fixupKind]uint32{fixB: rAArch64Jump26, fixBL: rAArch64Call26, fixBcond: rAArch64CondBr19, fixCBZ: rAArch64CondBr19, fixCBNZ: rAArch64CondBr19}
		if types[fx.kind] == 0 {
			return nil, fmt.Errorf("undefined label %q", fx.label)
		}
		outside = append(outside, codeRef{off: uint64(fx.at) * 4, rtype: types[fx.kind], kind: refCall, name: fx.label})
	}
	cb.fixups = inside
	if err := cb.applyFixups(); err != nil {
		return nil, err
	}
	res := cb.result()
	res.refs = append(res.refs, outside...)
	sort.SliceStable(res.refs, func(i, j int) bool { return res.refs[i].off < res.refs[j].off })
	return res, nil
}

func arm64Words(text []byte) []uint32 {
	words := make([]uint32, len(text)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(text[4*i:])
	}
	return words
}

func (arm64Link) room(text []byte, base uint64, objs []*objFile, mode repairMode) uint64 {
	if a53Fix(mode) == a53Off {
		return 0
	}
	return 4 * veneerWords * uint64(len(erratumSites(arm64Words(text), base, objs)))
}

func (arm64Link) repair(text []byte, base uint64, objs []*objFile, spare uint64, mode repairMode) (uint64, error) {
	if a53Fix(mode) == a53Off {
		return uint64(len(text)), nil
	}
	words, err := fixErratum843419(arm64Words(text), base, objs, int(spare/4), a53Fix(mode))
	if err != nil {
		return 0, err
	}
	for i, w := range words {
		binary.LittleEndian.PutUint32(text[4*i:], w)
	}
	return uint64(len(words)) * 4, nil
}

// ── the front end ─────────────────────────────────────────────────────────

type arm64Front struct{}

func (arm64Front) reset() { commandTarget = archTarget("armv8-a") }

func (arm64Front) machineOption(o *options, arg, rest string) error {
	return o.machineOption(arg, rest)
}

func (arm64Front) macros() string { return commandTarget.macros() }

func (arm64Front) headers() map[string]string {
	return map[string]string{"arm_neon.h": armNeonHeader, "arm_fp16.h": armFP16Header, "arm_bf16.h": armBF16Header, "arm_acle.h": armACLEHeader}
}

func (arm64Front) vaList() *StructDef { return vaListDef() }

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
