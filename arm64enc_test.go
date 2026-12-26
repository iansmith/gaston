package main

import (
	"strings"
	"testing"
)

// TestEncodersMatchAssembler pins encoder output to the words GNU as 2.42
// (gcc 13) produces for the instruction in the name. Registers differ within
// an instruction so that swapped fields are caught.
func TestEncodersMatchAssembler(t *testing.T) {
	for _, tt := range []struct {
		asm       string
		got, want uint32
	}{
		{"ldaxr w8, [x0]", encLDAXRW(8, 0), 0x885ffc08},
		{"ldaxr w3, [x19]", encLDAXRW(3, 19), 0x885ffe63},
		{"ldaxr x8, [x0]", encLDAXR(8, 0), 0xc85ffc08},
		{"ldaxr x3, [x19]", encLDAXR(3, 19), 0xc85ffe63},
		{"stlxr w9, w2, [x0]", encSTLXRW(9, 2, 0), 0x8809fc02},
		{"stlxr w16, w3, [x19]", encSTLXRW(16, 3, 19), 0x8810fe63},
		{"stlxr w9, x2, [x0]", encSTLXR(9, 2, 0), 0xc809fc02},
		{"stlxr w16, x3, [x19]", encSTLXR(16, 3, 19), 0xc810fe63},
		{"dmb ish", encDMBISH(), 0xd5033bbf},
		{"mrs x0, tpidr_el0", encMRSTPIDR(0), 0xd53bd040},
		{"mrs x19, tpidr_el0", encMRSTPIDR(19), 0xd53bd053},
		{"msr tpidr_el0, x0", encMSRTPIDR(0), 0xd51bd040},
		{"msr tpidr_el0, x19", encMSRTPIDR(19), 0xd51bd053},
		{"clz x3, x19", encCLZ(3, 19), 0xdac01263},
		{"rbit x3, x19", encRBIT(3, 19), 0xdac00263},
		{"sxtw x0, w8", encSXTW(0, 8), 0x93407d00},
		{"sxtw x3, w19", encSXTW(3, 19), 0x93407e63},
		{"cmp w8, w1", encCMPregW(8, 1), 0x6b01011f},
		{"cmp w3, w19", encCMPregW(3, 19), 0x6b13007f},
		{"and sp, x0, #-16", encANDimmAlign16(regSP, 0), 0x927cec1f},
		{"and sp, x9, #-16", encANDimmAlign16(regSP, 9), 0x927ced3f},
		{"and sp, x17, #-32", encANDimmAlign(regSP, 17, 32), 0x927bea3f},
		{"and sp, x17, #-4096", encANDimmAlign(regSP, 17, 4096), 0x9274ce3f},
		{"nop", encNOP(), 0xd503201f},
		{"mov x29, #0", encMOVZ(29, 0, 0), 0xd280001d},
		{"mov x30, #0", encMOVZ(30, 0, 0), 0xd280001e},
		{"mov x0, sp", encADDimm(0, regSP, 0), 0x910003e0},
		{"add x3, x19, #0x123, lsl #12", encADDimmLSL12(3, 19, 0x123), 0x91448e63},
		{"svc #0", encSVC(0), 0xd4000001},
		{"fmov v3.d[1], x19", encFMOVtoTop(3, 19), 0x9eaf0263},
		{"fabs d3, d19", encFP1(fpFABS, true, 3, 19), 0x1e60c263},
		{"fabs s3, s19", encFP1(fpFABS, false, 3, 19), 0x1e20c263},
		{"fsqrt d3, d19", encFP1(fpFSQRT, true, 3, 19), 0x1e61c263},
		{"fsqrt s3, s19", encFP1(fpFSQRT, false, 3, 19), 0x1e21c263},
		{"frintp d3, d19", encFP1(fpFRINTP, true, 3, 19), 0x1e64c263},
		{"frintp s3, s19", encFP1(fpFRINTP, false, 3, 19), 0x1e24c263},
		{"frintm d3, d19", encFP1(fpFRINTM, true, 3, 19), 0x1e654263},
		{"frintm s3, s19", encFP1(fpFRINTM, false, 3, 19), 0x1e254263},
		{"frintz d3, d19", encFP1(fpFRINTZ, true, 3, 19), 0x1e65c263},
		{"frintz s3, s19", encFP1(fpFRINTZ, false, 3, 19), 0x1e25c263},
		{"frinta d3, d19", encFP1(fpFRINTA, true, 3, 19), 0x1e664263},
		{"frinta s3, s19", encFP1(fpFRINTA, false, 3, 19), 0x1e264263},
		{"frintx d3, d19", encFP1(fpFRINTX, true, 3, 19), 0x1e674263},
		{"frintx s3, s19", encFP1(fpFRINTX, false, 3, 19), 0x1e274263},
		{"frinti d3, d19", encFP1(fpFRINTI, true, 3, 19), 0x1e67c263},
		{"frinti s3, s19", encFP1(fpFRINTI, false, 3, 19), 0x1e27c263},
		{"fcvtas x3, d19", encFP1(fpFCVTAS, true, 3, 19), 0x9e640263},
		{"fcvtas x3, s19", encFP1(fpFCVTAS, false, 3, 19), 0x9e240263},
		{"fcvtzs x3, d19", encFP1(fpFCVTZS, true, 3, 19), 0x9e780263},
		{"fcvtzs x3, s19", encFP1(fpFCVTZS, false, 3, 19), 0x9e380263},
		{"fmaxnm d3, d19, d10", encFP2(fpFMAXNM, true, 3, 19, 10), 0x1e6a6a63},
		{"fmaxnm s3, s19, s10", encFP2(fpFMAXNM, false, 3, 19, 10), 0x1e2a6a63},
		{"fminnm d3, d19, d10", encFP2(fpFMINNM, true, 3, 19, 10), 0x1e6a7a63},
		{"fminnm s3, s19, s10", encFP2(fpFMINNM, false, 3, 19, 10), 0x1e2a7a63},
		{"fmadd d3, d19, d10, d21", encFMADDD(3, 19, 10, 21), 0x1f4a5663},
		{"fmadd s3, s19, s10, s21", encFMADDS(3, 19, 10, 21), 0x1f0a5663},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: got %#08x, want %#08x", tt.asm, tt.got, tt.want)
		}
	}
}

// TestEncoderLimits: at the ends of the range of a field the encoders give the
// words of GNU as 2.42, and one step beyond they refuse.
func TestEncoderLimits(t *testing.T) {
	for _, tt := range []struct {
		asm       string
		got, want uint32
	}{
		{"ldr x1, [x2, #32760]", encLDRuoff(1, 2, 32760), 0xf97ffc41},
		{"str w1, [x2, #16380]", encSTRWuoff(1, 2, 16380), 0xb93ffc41},
		{"ldrb w1, [x2, #4095]", encLDRBuoff(1, 2, 4095), 0x397ffc41},
		{"ldr q1, [x2, #65520]", encLDRQuoff(1, 2, 65520), 0x3dfffc41},
		{"add x1, x2, #4095", encADDimm(1, 2, 4095), 0x913ffc41},
		{"sub sp, sp, #0xfff, lsl #12", encSUBimmLSL12(regSP, regSP, 4095), 0xd17fffff},
		{"add x0, x0, w17, sxtw", encADDsxtw(0, 0, 17), 0x8b31c000},
		{"add sp, sp, w17, sxtw", encADDsxtw(regSP, regSP, 17), 0x8b31c3ff},
		{"adr x3, .+0xffffc", encADR(3, 0xffffc), 0x107fffe3},
		{"adr x3, .-0x100000", encADR(3, -0x100000), 0x10800003},
		{"adr x3, .+3", encADR(3, 3), 0x70000003},
		{"stp x1, x2, [sp, #-512]", encSTP(1, 2, regSP, -512), 0xa9200be1},
		{"ldp x1, x2, [x3, #504]", encLDP(1, 2, 3, 504), 0xa95f8861},
		{"stp w1, w2, [x3, #252]", encSTPW(1, 2, 3, 252), 0x291f8861},
		{"ldr x1, [x2], #-256", encLDRpost(1, 2, -256), 0xf8500441},
		{"str x1, [x2], #255", encSTRpost(1, 2, 255), 0xf80ff441},
		{"lsl x1, x2, #63", encLSLimm(1, 2, 63), 0xd3410041},
		{"lsr x1, x2, #63", encLSRimm(1, 2, 63), 0xd37ffc41},
		{"asr x1, x2, #63", encASR(1, 2, 63), 0x937ffc41},
		{"movk x1, #0xffff, lsl #48", encMOVK(1, 0xffff, 48), 0xf2ffffe1},
		{"movn x1, #0xffff, lsl #32", encMOVN(1, 0xffff, 32), 0x92dfffe1},
		{"b.eq .-0x100000", encBcond(condEQ, -0x40000), 0x54800000},
		{"cbz x5, .+0xffffc", encCBZ(5, 0x3ffff), 0xb47fffe5},
		{"cbnz w5, .-4", encCBNZW(5, -1), 0x35ffffe5},
		{"b .+0x7fffffc", encB(0x1ffffff), 0x15ffffff},
		{"bl .-0x8000000", encBL(-0x2000000), 0x96000000},
		{"svc #0xffff", encSVC(0xffff), 0xd41fffe1},
		{"cmp w3, #4095", encCMPimmW(3, 4095), 0x713ffc7f},
		{"cmn x3, #4095", encCMNimm(3, 4095), 0xb13ffc7f},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: got %#08x, want %#08x", tt.asm, tt.got, tt.want)
		}
	}

	// ADRP against the linker's relocation, which is tested against GNU ld.
	for _, pages := range []int{0, 1, -1, 0x12345, -1 << 20, 1<<20 - 1} {
		const place = 1 << 40
		want, err := relocInsn(encADRP(9, 0), rAArch64AdrPrelPgHi21, place, uint64(place+pages<<12))
		if got := encADRP(9, pages); err != nil || got != want {
			t.Errorf("adrp x9, %d pages: got %#08x, want %#08x (%v)", pages, got, want, err)
		}
	}

	for name, enc := range map[string]func() uint32{
		"register 32":           func() uint32 { return encMOVreg(32, 0) },
		"register -1":           func() uint32 { return encADDreg(0, -1, 0) },
		"ldr offset 32768":      func() uint32 { return encLDRuoff(1, 2, 32768) },
		"ldr offset 4":          func() uint32 { return encLDRuoff(1, 2, 4) },
		"ldr offset -8":         func() uint32 { return encLDRuoff(1, 2, -8) },
		"str w offset 16384":    func() uint32 { return encSTRWuoff(1, 2, 16384) },
		"ldrh offset 1":         func() uint32 { return encLDRH(1, 2, 1) },
		"ldrb offset 4096":      func() uint32 { return encLDRBuoff(1, 2, 4096) },
		"ldr d offset 32768":    func() uint32 { return encLDRDuoff(1, 2, 32768) },
		"ldr s offset 16384":    func() uint32 { return encLDRSuoff(1, 2, 16384) },
		"str q offset 65536":    func() uint32 { return encSTRQuoff(1, 2, 65536) },
		"add 4096":              func() uint32 { return encADDimm(1, 2, 4096) },
		"sub -1":                func() uint32 { return encSUBimm(1, 2, -1) },
		"add lsl 12 4096":       func() uint32 { return encADDimmLSL12(1, 2, 4096) },
		"cmp w 4096":            func() uint32 { return encCMPimmW(1, 4096) },
		"cmn 4096":              func() uint32 { return encCMNimm(1, 4096) },
		"adr 1 MiB":             func() uint32 { return encADR(3, 1<<20) },
		"adr below -1 MiB":      func() uint32 { return encADR(3, -1<<20-1) },
		"adrp 4 GiB":            func() uint32 { return encADRP(3, 1<<20) },
		"stp 512":               func() uint32 { return encSTP(1, 2, 3, 512) },
		"stp -520":              func() uint32 { return encSTP(1, 2, 3, -520) },
		"stp 4":                 func() uint32 { return encSTP(1, 2, 3, 4) },
		"ldp post 512":          func() uint32 { return encLDPpost(1, 2, 3, 512) },
		"stp d 512":             func() uint32 { return encSTPD(1, 2, 3, 512) },
		"stp w 256":             func() uint32 { return encSTPW(1, 2, 3, 256) },
		"post-index 256":        func() uint32 { return encLDRpost(1, 2, 256) },
		"post-index -257":       func() uint32 { return encSTRpost(1, 2, -257) },
		"lsl 64":                func() uint32 { return encLSLimm(1, 2, 64) },
		"lsl -1":                func() uint32 { return encLSLimm(1, 2, -1) },
		"lsr 64":                func() uint32 { return encLSRimm(1, 2, 64) },
		"asr 64":                func() uint32 { return encASR(1, 2, 64) },
		"ubfm 64":               func() uint32 { return encUBFM(1, 2, 0, 64) },
		"sbfm 64":               func() uint32 { return encSBFM(1, 2, 64, 0) },
		"movz 0x10000":          func() uint32 { return encMOVZ(1, 0x10000, 0) },
		"movz shift 8":          func() uint32 { return encMOVZ(1, 1, 8) },
		"movk shift 64":         func() uint32 { return encMOVK(1, 1, 64) },
		"movn -1":               func() uint32 { return encMOVN(1, -1, 0) },
		"movz w 0x10000":        func() uint32 { return encMOVZW(1, 0x10000) },
		"b.cond 1 MiB":          func() uint32 { return encBcond(condEQ, 1<<18) },
		"b.cond below -1 MiB":   func() uint32 { return encBcond(condEQ, -1<<18-1) },
		"condition 16":          func() uint32 { return encBcond(16, 0) },
		"cset al":               func() uint32 { return encCSET(1, 14) },
		"cbz 1 MiB":             func() uint32 { return encCBZ(1, 1<<18) },
		"cbnz 1 MiB":            func() uint32 { return encCBNZ(1, 1<<18) },
		"cbnz w 1 MiB":          func() uint32 { return encCBNZW(1, 1<<18) },
		"b 128 MiB":             func() uint32 { return encB(1 << 25) },
		"bl below -128 MiB":     func() uint32 { return encBL(-1<<25 - 1) },
		"svc 0x10000":           func() uint32 { return encSVC(0x10000) },
		"and align 24":          func() uint32 { return encANDimmAlign(1, 2, 24) },
		"and align 1":           func() uint32 { return encANDimmAlign(1, 2, 1) },
		"and w bitmask 0x1000":  func() uint32 { return encANDimmW(1, 2, 0x1000) },
		"ccmp nzcv 16":          func() uint32 { return encCCMP(1, 2, 16, condEQ) },
		"system register field": func() uint32 { return encMRS(1, 1<<20) },
	} {
		func() {
			defer func() {
				if _, ok := recover().(encError); !ok {
					t.Errorf("%s: the encoder did not refuse", name)
				}
			}()
			t.Logf("%s: %#08x", name, enc())
		}()
	}
}

// TestFixupRanges: a branch that does not reach its label is never truncated.
// The conditional forms ask for far code, the unconditional ones are an error.
func TestFixupRanges(t *testing.T) {
	emit := map[fixupKind]func(cb *codeBuilder){
		fixB:     func(cb *codeBuilder) { cb.emitB("l") },
		fixBL:    func(cb *codeBuilder) { cb.emitBL("l") },
		fixBcond: func(cb *codeBuilder) { cb.emitBcond(condLT, "l") },
		fixCBZ:   func(cb *codeBuilder) { cb.emitCBZ(3, "l") },
		fixCBNZ:  func(cb *codeBuilder) { cb.emitCBNZ(3, "l") },
		fixADR:   func(cb *codeBuilder) { cb.emitADR(3, "l") },
	}
	for kind, limit := range map[fixupKind]int{fixB: 1 << 25, fixBL: 1 << 25, fixBcond: 1 << 18, fixCBZ: 1 << 18, fixCBNZ: 1 << 18, fixADR: 1 << 18} {
		for _, tt := range []struct {
			distance int
			fits     bool
		}{{limit - 1, true}, {limit, false}, {-limit, true}, {-limit - 1, false}} {
			cb := newCodeBuilder(nil)
			cb.emit(encNOP())
			m := cb.mark()
			emit[kind](cb)
			cb.labels["l"] = 1 + tt.distance
			if far := kind != fixB && kind != fixBL; cb.needsFar(m) != (far && !tt.fits) {
				t.Errorf("kind %d at %d words: needsFar is %v", kind, tt.distance, cb.needsFar(m))
			}
			if err := cb.applyFixups(); (err == nil) != tt.fits {
				t.Errorf("kind %d at %d words: applyFixups: %v", kind, tt.distance, err)
			}
			if !tt.fits && cb.instrs[1] != func() uint32 { c := newCodeBuilder(nil); emit[kind](c); return c.instrs[0] }() {
				t.Errorf("kind %d at %d words: the instruction was changed although it does not reach", kind, tt.distance)
			}
		}
	}

	// Far code reaches every label that a B does.
	for _, distance := range []int{1 << 18, -1<<18 - 1, 1<<25 - 2, -1 << 25} {
		cb := newCodeBuilder(nil)
		cb.far = true
		cb.emit(encNOP())
		cb.emitBcond(condLT, "l")
		cb.emitCBZ(3, "m")
		cb.emitADR(4, "n")
		cb.labels["l"], cb.labels["m"], cb.labels["n"] = 2+distance, 4+distance, 5+distance
		if err := cb.applyFixups(); err != nil {
			t.Fatalf("%d words: %v", distance, err)
		}
		d := uint32(int32(distance * 4))
		want := []uint32{encNOP(),
			encBcond(condGE, 2), encB(distance),
			encCBNZ(3, 2), encB(distance),
			encADR(4, 0), encMOVZ(regX17, int(d&0xFFFF), 0), encMOVK(regX17, int(d>>16), 16), encADDsxtw(4, 4, regX17)}
		for i, w := range want {
			if cb.instrs[i] != w {
				t.Errorf("%d words: instruction %d is %#08x, want %#08x", distance, i, cb.instrs[i], w)
			}
		}
	}
}

// TestEncodeErrorNamesFunction: an operand that no instruction can encode is
// an error of the function, not a truncated field.
func TestEncodeErrorNamesFunction(t *testing.T) {
	tmp := IRAddr{Kind: AddrTemp, Name: "t0"}
	irp := &IRProgram{StructDefs: map[string]*StructDef{}, Funcs: []*IRFunc{{
		Name: "wide",
		Quads: []Quad{
			{Op: IREnter, Extra: "wide"},
			{Op: IRSignExtend, Dst: tmp, Src1: constAddr(1), Src2: constAddr(200)},
			{Op: IRReturn},
		},
	}}}
	_, err := genObjectBytes(irp)
	if err == nil || !strings.Contains(err.Error(), "function 'wide'") || !strings.Contains(err.Error(), "199") {
		t.Errorf("got error %v, want one that names the function 'wide' and the bit position 199", err)
	}
}
