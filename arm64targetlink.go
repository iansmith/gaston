// arm64targetlink.go — the linker of AArch64 as target.go wants it (linkArch),
// in terms of the code that there is.
package main

import (
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"

	"gaston/internal/muslsrc"
)

type arm64Link struct{}

func (arm64Link) classify(rtype uint32) relocInfo {
	info := relocInfo{size: 4, align: 4, code: true, thread: isTLSReloc(rtype), mark: rtype == rAArch64TLSDescCall}
	switch rtype {
	case rAArch64Abs64:
		return relocInfo{class: relocAbs, size: 8, align: 1, plain: true, code: true}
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
			return relocInfo{thread: info.thread}
		}
	}
	return info
}

// rAArch64TLSDTPRel64 (R_AARCH64_TLS_DTPREL64) is how far a thread-local
// variable is from the start of the storage of its file.
const rAArch64TLSDTPRel64 = 1029

func (arm64Link) debugReloc(rtype uint32) relocInfo {
	plain := func(class relocClass, size uint64) relocInfo {
		return relocInfo{class: class, size: size, align: 1, plain: true}
	}
	switch rtype {
	case rAArch64Abs64:
		return plain(relocAbs, 8)
	case uint32(elf.R_AARCH64_ABS32):
		return plain(relocAbs, 4)
	case uint32(elf.R_AARCH64_ABS16):
		return plain(relocAbs, 2)
	case rAArch64TLSDTPRel64:
		return plain(relocDTPOff, 8)
	case uint32(elf.R_AARCH64_PREL64):
		return plain(relocPC, 8)
	case rAArch64Prel32:
		return plain(relocPC, 4)
	}
	return relocInfo{}
}

// isTLSReloc reports whether a type of an object file is about thread-local
// storage, whatever the model.
func isTLSReloc(rtype uint32) bool { return rtype >= 512 && rtype <= 573 }

func (arm64Link) relocName(rtype uint32) string { return relocName(rtype) }

// No relocation covers another: each has an instruction of its own.
func (l arm64Link) canApply(_ []byte, _ uint64, use relocUse) (bool, int) {
	return l.hasForm(use.rtype, use.form), 0
}

func (l arm64Link) hasForm(rtype uint32, form linkForm) bool {
	class := l.classify(rtype).class
	switch form {
	case formDirect:
		return class == relocGOT
	case formTPLocal:
		return class == relocTPLocal || class == relocTPSlot || class == relocTLSDesc
	case formTPSlot:
		return class == relocTLSDesc
	case formNothing:
		return class == relocCall || class == relocBranch || rtype == rAArch64AdrPrelPgHi21 || rtype == rAArch64AdrPrelPgHi21NC
	}
	return class != relocUnknown
}

func (arm64Link) apply(text []byte, off uint64, use relocUse, place, sym uint64) error {
	target := sym + uint64(use.addend)
	switch use.rtype {
	case rAArch64Abs64:
		binary.LittleEndian.PutUint64(text[off:], target)
		return nil
	case rAArch64Prel32:
		d := target - place
		if n := int64(d); n < -1<<31 || n >= 1<<32 {
			return relocRange(n)
		}
		binary.LittleEndian.PutUint32(text[off:], uint32(d))
		return nil
	}
	insn := binary.LittleEndian.Uint32(text[off:])
	insn, err := arm64Apply(insn, use.rtype, use.form, place, target)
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
	dtpMod: uint32(elf.R_AARCH64_TLS_DTPMOD64), dtpOff: uint32(elf.R_AARCH64_TLS_DTPREL64),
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

func (arm64Link) routines(set routineSet) []linkRoutine {
	var out []linkRoutine
	add := func(flag string, prims []muslPrim) {
		for _, p := range prims {
			out = append(out, p.routine())
			out[len(out)-1].flag = flag
		}
	}
	switch set {
	case routinesDefault:
		start := linkRoutine{name: muslEntry, refs: []string{"main", "exit", "__posix_stdio_init"},
			inner:    []string{"_exit", exitFini, noExit, noStdioInit},
			fallback: map[string]string{"exit": noExit, "__posix_stdio_init": noStdioInit},
			noMain:   "_exit", flag: lseFlagName, start: func(needs routineNeeds) (*codeResult, error) {
				return emitPicolibcRuntime(needs.threads, needs.flag, needs.environ).linked()
			}}
		out = append(out, start)
		// What <fenv.h> needs to reach FPCR and FPSR.
		for _, p := range muslPrims {
			if fenvPrims[p.name] {
				add("", []muslPrim{p})
			}
		}
	case routinesMusl:
		add("", muslPrims)
		for i, p := range muslPrims {
			if p.name != muslEntry {
				continue
			}
			out[i].flag = lseFlagName
			out[i].start = func(needs routineNeeds) (*codeResult, error) {
				entry := p
				body := p.emit
				if needs.dynamic {
					body = emitDynamicStart
				}
				entry.emit = func(cb *codeBuilder) {
					if needs.flag {
						emitLSEInit(cb)
					}
					body(cb)
				}
				return entry.routine().code()
			}
		}
	case routinesLoader:
		add("", ldsoPrims)
	case routinesHelpers:
		add(lseFlagName, lsePrims)
		add("", cachePrims)
		add("", quadPrims())
		add(lseFlagName, []muslPrim{{name: lseLibInit, emit: emitLSELibInit}})
		out[len(out)-1].slots, out[len(out)-1].init = []string{"getauxval"}, true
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
	res.labelOrder = cb.labelLog
	for i := range res.refs {
		if name, ok := strings.CutPrefix(res.refs[i].name, "GOT:"); ok {
			res.refs[i].kind, res.refs[i].name = refSlot, name
		}
	}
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

func (arm64Link) repairOption(name, value string) (mode repairMode, known bool, err error) {
	if name != "fix-cortex-a53-843419" {
		return 0, false, nil
	}
	mode, ok := a53FixNames[value]
	if !ok {
		return 0, true, errors.New("the value is full, adr or adrp")
	}
	return mode, true, nil
}

func (arm64Link) room(text []byte, base uint64, objs []*objFile, mode repairMode) uint64 {
	if mode == a53Off {
		return 0
	}
	return 4 * veneerWords * uint64(len(erratumSites(arm64Words(text), base, objs)))
}

func (arm64Link) repair(text []byte, base uint64, objs []*objFile, spare uint64, mode repairMode) (uint64, error) {
	if mode == a53Off {
		return uint64(len(text)), nil
	}
	words, err := fixErratum843419(arm64Words(text), base, objs, int(spare/4), mode)
	if err != nil {
		return 0, err
	}
	for i, w := range words {
		binary.LittleEndian.PutUint32(text[4*i:], w)
	}
	return uint64(len(words)) * 4, nil
}
