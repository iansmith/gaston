package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"maps"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// asmEncodings are instructions with the ends of the ranges of their operands,
// and ways to write them. TestAsmRows has some of each row.
const asmEncodings = `
nop; yield; wfe; wfi; sev; sevl; clrex
dmb sy; dmb ish; dmb ishst; dmb ishld; dmb osh; dmb oshst; dmb oshld; dmb nsh; dmb nshst; dmb nshld; dmb ld; dmb st; dmb #0; dmb #11
dsb sy; dsb ish; dsb ishst; dsb ld; dsb st; dsb #7
isb; isb sy; isb #15
mrs x0, cntvct_el0; mrs x30, cntfrq_el0; mrs x5, tpidr_el0; mrs x5, tpidrro_el0; mrs x1, ctr_el0; mrs x1, dczid_el0
mrs x2, fpcr; mrs x2, fpsr; mrs x2, nzcv

mov x0, x1; mov w0, w1; mov x30, xzr; mov xzr, x3; mov w3, wzr; mov lr, fp; mov ip0, ip1
mov x0, sp; mov sp, x9; mov w0, wsp; mov wsp, w9; mov sp, sp
mov x0, #0; mov x0, 1; mov x0, #65535; mov x0, #0x10000; mov x0, #0xffff0000; mov x0, #0xffff000000000000; mov x0, #-1; mov x0, #-65536
mov x0, #-65537; mov x0, #0xffff0000ffffffff; mov x0, #0x5555555555555555; mov x0, #0x0ff00ff00ff00ff0; mov x0, #0x1fffe; mov x0, 0x7fffffffffffffff
mov w0, #0; mov w0, #0xffff; mov w0, #0x12340000; mov w0, #-1; mov w0, #0xffffffff; mov w0, #-2; mov w0, #0xffff1234; mov w0, #0x55555555; mov w0, #0x7fffe
movz x1, #1; movz x1, #0xffff, lsl #48; movz w1, #7, lsl #16; movz w1, #7, lsl #0
movn x1, #1; movn x1, #0xffff, lsl #32; movn w1, #7, lsl #16
movk x1, #1; movk x1, #0xffff, lsl #48; movk w1, #7, lsl #16

add x0, x1, x2; add w0, w1, w2; add x0, x1, xzr; add xzr, xzr, xzr; add x0, x1, x2, lsl #1; add x0, x1, x2, lsr #63; add w0, w1, w2, asr #31; add x0, x1, x2, lsl #0
add x0, x1, #0; add x0, x1, #4095; add x0, x1, #4096; add x0, x1, #0xfff000; add x0, x1, #1, lsl #12; add x0, x1, #1, lsl #0; add w0, w1, 12
add sp, sp, #16; add x0, sp, #16; add sp, x0, #16; add wsp, wsp, #16; add x0, x1, #-5; add x0, x1, #-4096; add w0, w1, #-1
add x0, x1, w2, uxtw; add x0, x1, w2, sxtw #2; add x0, x1, w2, uxtb #4; add x0, x1, w2, sxth; add x0, x1, x2, uxtx #3; add x0, x1, x2, sxtx; add w0, w1, w2, uxth #1; add w0, w1, w2, sxtb
add sp, sp, x0; add x0, sp, x1; add x0, sp, x1, lsl #4; add wsp, w0, w1; add sp, x0, w1, uxtw #3
adds x0, x1, x2; adds x5, x5, #1; adds w0, w1, w2, lsl #3; adds x0, sp, #1; adds xzr, x1, #1; adds x0, x1, #-1; adds x0, sp, x1; adds x0, x1, w2, uxtw
sub x0, x1, x2; sub w0, w1, w2, lsr #2; sub sp, sp, #4080; sub x0, x1, #-7; sub x0, sp, x1; sub x0, x1, w2, sxtw #1
subs x0, x1, x2; subs x5, x5, #1; subs w0, w1, #4095; subs x0, sp, #1; subs x0, sp, x2, lsl #2; subs x0, x1, w2, sxtw; subs xzr, xzr, x2, asr #5
cmp x0, x1; cmp w0, w1, lsl #3; cmp x0, #0; cmp w0, #4095; cmp x0, #8192; cmp sp, #16; cmp x0, #-1; cmp sp, x1; cmp x0, w1, uxtw; cmp x0, w1, sxtb #2; cmp xzr, x1; cmp x0, #1, lsl #12
cmn x0, x1; cmn w0, w1, asr #3; cmn x0, #1; cmn w0, #-4095; cmn sp, x1; cmn x0, w1, uxtw
adc x0, x1, x2; adc w0, w1, w2; adc x7, x7, xzr; adcs x0, x1, x2; adcs w0, w1, w2
sbc x0, x1, x2; sbc w0, w1, w2; sbcs x0, x1, x2; sbcs w0, w1, w2; ngc x0, x1; ngc w0, w1; ngcs x0, x1; ngcs w0, w1
neg x0, x1; neg w0, w1; neg x0, x1, lsl #3; neg w0, w1, asr #31; negs x0, x1; negs w0, w1, lsr #1

and x0, x1, x2; and w0, w1, w2, ror #3; and x0, x1, #1; and x0, x1, #0xff; and x0, x1, #-2; and sp, x1, #-16; and w0, w1, #0xfffffff0; and w0, w1, #-2; and x0, x1, #0x8000000000000001
and x0, x1, #0xaaaaaaaaaaaaaaaa; and x0, x1, #0x3333333333333333; and x0, x1, #0x0f0f0f0f0f0f0f0f; and x0, x1, #0x00ff00ff00ff00ff; and x0, x1, #0x0000ffff0000ffff; and x0, x1, #0xffffffff; and w0, w1, #0x80000000; and w0, w1, #0x7fffffff; and w0, w1, #0xe0e0e0e0
ands x0, x1, x2, lsl #7; ands x0, x1, #0x7f0; ands w0, w1, w2; tst x0, x1; tst w0, w1, lsr #4; tst x0, #1; tst w0, #0x80000000; ands xzr, x1, #4
orr x0, x1, x2; orr w0, w1, w2, lsl #31; orr x0, x1, #0x10; orr sp, xzr, #0x10; orr w0, w1, #6; orr x0, xzr, #3
eor x0, x1, x2, asr #2; eor w0, w1, w2; eor x0, x1, #-256; eor w0, w1, #1
bic x0, x1, x2; bic w0, w1, w2, ror #31; bics x0, x1, x2; bics w0, w1, w2; orn x0, x1, x2; orn w0, w1, w2, lsl #1; eon x0, x1, x2; eon w0, w1, w2
mvn x0, x1; mvn w0, w1; mvn x0, x1, ror #9; mvn w0, w1, lsl #2

lsl x0, x1, x2; lsl w0, w1, w2; lsr x0, x1, x2; lsr w0, w1, w2; asr x0, x1, x2; asr w0, w1, w2; ror x0, x1, x2; ror w0, w1, w2
lsl x0, x1, #0; lsl x0, x1, #1; lsl x0, x1, #63; lsl w0, w1, #0; lsl w0, w1, #31; lsr x0, x1, #0; lsr x0, x1, #63; lsr w0, w1, #1; lsr w0, w1, #31
asr x0, x1, 63; asr x0, x1, #0; asr w0, w1, #31; ror x0, x1, #63; ror x0, x1, #0; ror w0, w1, #31; extr x0, x1, x2, #17; extr w0, w1, w2, #31
ubfx x0, x1, #0, #64; ubfx x0, x1, #63, #1; ubfx w0, w1, #8, #8; sbfx x0, x1, #5, #20; sbfx w0, w1, #0, #32; bfxil x0, x1, #4, #4; bfxil w0, w1, #4, #4
bfi x0, x1, #0, #1; bfi x0, x1, #60, #4; bfi w0, w1, #8, #24; ubfiz x0, x1, #3, #7; ubfiz w0, w1, #3, #7; sbfiz x0, x1, #3, #7; sbfiz w0, w1, #3, #7
uxtb w0, w1; uxth w0, w1; sxtb x0, w1; sxtb w0, w1; sxth x0, w1; sxth w0, w1; sxtw x0, w1

mul x0, x1, x2; mul w0, w1, w2; mneg x0, x1, x2; mneg w0, w1, w2; madd x0, x1, x2, x3; madd w0, w1, w2, w3; msub x0, x1, x2, x3; msub w0, w1, w2, w3
umull x0, w1, w2; smull x0, w1, w2; umnegl x0, w1, w2; smnegl x0, w1, w2; umaddl x0, w1, w2, x3; smaddl x0, w1, w2, x3; umsubl x0, w1, w2, x3; smsubl x0, w1, w2, x3
umulh x0, x1, x2; smulh x0, x1, x2; udiv x0, x1, x2; udiv w0, w1, w2; sdiv x0, x1, x2; sdiv w0, w1, w2
rbit x0, x1; rbit w0, w1; clz x0, x1; clz w0, w1; cls x0, x1; cls w0, w1; rev x0, x1; rev w0, w1; rev16 x0, x1; rev16 w0, w1; rev32 x0, x1

csel x0, x1, x2, eq; csel w0, w1, w2, ne; csinc x0, x1, x2, cs; csinc w0, w1, w2, hs; csinv x0, x1, x2, cc; csinv w0, w1, w2, lo; csneg x0, x1, x2, mi; csneg w0, w1, w2, pl; csel x0, x1, x2, al; csel x0, x1, x2, nv
cset x0, vs; cset w0, vc; csetm x0, hi; csetm w0, ls; cinc x0, x1, ge; cinc w0, w1, lt; cinv x0, x1, gt; cinv w0, w1, le; cneg x0, x1, eq; cneg w0, w1, ne

ldr x0, [x1]; ldr w0, [x1]; ldr x0, [sp]; ldr x0, [x1, #0]; ldr x0, [x1, #8]; ldr x0, [x1, #32760]; ldr w0, [x1, #16380]; ldr x0, [x1, #-1]; ldr x0, [x1, #255]; ldr x0, [x1, #-256]; ldr xzr, [x1]
ldr x4, [x2], #8; ldr x4, [x2], #-256; ldr x4, [x2, #255]!; ldr w4, [sp], #16; ldr w4, [sp, #-16]!; ldr x0, [x1, #0]!
ldr x0, [x1, x2]; ldr x0, [x1, x2, lsl #3]; ldr x0, [x1, x2, lsl #0]; ldr w0, [x1, x2, lsl #2]; ldr x0, [x1, w2, uxtw]; ldr x0, [x1, w2, sxtw #3]; ldr x0, [x1, x2, sxtx]; ldr x0, [x1, x2, sxtx #3]; ldr x0, [x1, xzr]
ldrb w0, [x1]; ldrb w0, [x1, #4095]; ldrb w0, [x1, x2]; ldrb w0, [x1, x2, lsl #0]; ldrb w0, [x1, w2, uxtw #0]; ldrb w0, [x1, w2, uxtw]; ldrb w0, [x1], #1; ldrh w0, [x1, #2]; ldrh w0, [x1, #1]; ldrh w0, [x1, x2, lsl #1]
ldrsb x0, [x1, #1]; ldrsb w0, [x1, #1]; ldrsh x0, [x1, #2]; ldrsh w0, [x1, #2]; ldrsw x0, [x1, #4]; ldrsw x0, [x1], #4; ldrsw x0, [x1, x2, lsl #2]
str x5, [x1], #8; str x5, [x1, #8]; str w5, [x1, #4]!; str w5, [x1, x2]; str xzr, [sp, #8]; strb w0, [x1, #1]; strb wzr, [x1], #1; strh w0, [x1, #2]; strh w0, [x1, #-2]!
ldp x0, x1, [x2]; ldp w0, w1, [x2, #252]; ldp x0, x1, [x2, #-512]; ldp x0, x1, [x2, #504]; ldp x0, x1, [sp], #16; ldp x0, x1, [sp, #16]!; stp x0, x1, [sp, #-16]!; stp w0, w1, [x2, #-256]; stp x0, xzr, [x2], #-16
ldar x0, [x1]; ldar w0, [x1]; stlr x0, [x1]; stlr w0, [sp]; ldxr x0, [x1]; ldxr w0, [x1]; ldaxr x0, [x1]; ldaxr w0, [x1, #0]; stxr w2, x0, [x1]; stxr w2, w0, [x1]; stlxr w2, x0, [x1]; stlxr w2, w0, [x1]

	ADD	X0 , X1,#( 1 + 2*3 )	// blanks, capitals and comments
# a comment
mov x0, #1 + 2 << 3; mov x0, #0x10 | 3 + 1; mov x0, #~5; mov x0, #-(3 - 8); mov x0, #010; mov x0, #0b101; mov /* here */ x0, #7 / 2 * 2; mov x0, #-7 % 4; mov x0, #1 << 4 >> 2 & 6 ^ 1; mov x0, 100-1-1
`

// hostAssemble returns the machine words that the host's assembler makes of
// text, or an error with its message.
func hostAssemble(t *testing.T, text string) ([]uint32, error) {
	t.Helper()
	dir := t.TempDir()
	src, obj := filepath.Join(dir, "a.s"), filepath.Join(dir, "a.o")
	if err := os.WriteFile(src, []byte(text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("as", "-o", obj, src).CombinedOutput(); err != nil {
		return nil, &asmError{msg: string(out)}
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := f.Section(".text").Data()
	if err != nil {
		t.Fatal(err)
	}
	words := make([]uint32, len(data)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(data[4*i:])
	}
	return words, nil
}

func requireAssembler(t *testing.T) {
	t.Helper()
	requireInterop(t)
	if _, err := exec.LookPath("as"); err != nil {
		t.Skip("as not found in PATH")
	}
}

// asmWords assembles text, which has instructions only.
func asmWords(text string) ([]uint32, *asmError) {
	src, err := newAsmSource("t.s", text, formatELF)
	if err != nil {
		return nil, err
	}
	a := newAssembler(formatELF)
	a.run(src)
	a.finish()
	for _, d := range a.diags {
		if !d.warning {
			return nil, asmErrorf(d.pos.off, "%s", d.msg)
		}
	}
	code := a.sections[0].out.data
	words := make([]uint32, len(code)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(code[4*i:])
	}
	return words, nil
}

// TestAsmEncodings compares the encoding of each instruction of asmEncodings
// with that of the host's assembler.
func TestAsmEncodings(t *testing.T) {
	requireAssembler(t)
	for _, line := range strings.Split(asmEncodings, "\n") {
		want, err := hostAssemble(t, line)
		if err != nil {
			t.Fatal(err)
		}
		got, bad := asmWords(line)
		if bad != nil {
			t.Errorf("%s: %s", line, bad.msg)
		} else if !slices.Equal(got, want) {
			t.Errorf("%s: %08x, want %08x", line, got, want)
		}
	}
}

// asmLines assembles each of the lines, one instruction, with the host's
// assembler. words has -1 for one that it refuses, and -2 for one of an
// extension that it does not know.
func asmLines(t *testing.T, lines []string) []int64 {
	t.Helper()
	dir := t.TempDir()
	obj, empty := filepath.Join(dir, "a.o"), filepath.Join(dir, "empty.s")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var march []string
	for _, arch := range []string{
		"armv9.4-a+crypto+sha3+sm4+fp16+fp16fml+bf16+i8mm+memtag+rng+sb+predres+pauth+compnum+dotprod+rdma+lse128+ls64+cssc+mops+hbc+gcs+ssbs+flagm+rcpc+tme+profile",
		"armv8.6-a+crypto+sha3+sm4+fp16+fp16fml+memtag+rng+predres", "armv8.2-a+crypto+fp16",
	} {
		if exec.Command("as", "-march="+arch, "-o", obj, empty).Run() == nil {
			march = []string{"-march=" + arch}
			break
		}
	}
	words := make([]int64, len(lines))
	message := regexp.MustCompile(`(?m)^[^:\n]*:(\d+): Error: (.*)`)
	for {
		var text strings.Builder
		for i, line := range lines {
			if words[i] < 0 {
				line = "nop"
			}
			text.WriteString(line + "\n")
		}
		src := filepath.Join(dir, "a.s")
		if err := os.WriteFile(src, []byte(text.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("as", append(march, "-o", obj, src)...).CombinedOutput()
		if err == nil {
			break
		}
		found := false
		for _, m := range message.FindAllStringSubmatch(string(out), -1) {
			n, _ := strconv.Atoi(m[1])
			if n--; words[n] == 0 {
				words[n], found = -1, true
				if strings.Contains(m[2], "selected processor does not support") || strings.Contains(m[2], "unknown mnemonic") {
					words[n] = -2
				}
			}
		}
		if !found {
			t.Fatalf("as: %v\n%s", err, out[:min(len(out), 2000)])
		}
	}
	f, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := f.Section(".text").Data()
	if err != nil || len(data) != 4*len(lines) {
		t.Fatalf("%d bytes of %d instructions: %v", len(data), len(lines), err)
	}
	for i := range words {
		if words[i] == 0 {
			words[i] = int64(binary.LittleEndian.Uint32(data[4*i:]))
		}
	}
	return words
}

// asmOperandOf writes an operand of a form of the table. Most are right and
// some, in their numbers, are not.
func asmOperandOf(rng *rand.Rand, name, form string) string {
	pick := func(of ...string) string { return of[rng.Intn(len(of))] }
	number := func() string {
		if rng.Intn(3) == 0 {
			return pick("0", "1", "-1", "2", "3", "4", "7", "8", "9", "12", "15", "16", "24", "31", "32", "33", "48", "63", "64", "65", "90", "127", "128", "180", "255", "256", "270",
				"-128", "-129", "-256", "-257", "504", "4095", "4096", "0xfff000", "65535", "65536", "0xff00ff00ff00ff00", "0xffffffff", "0x5555555555555555", "0x80000000", "0x7fffffff")
		}
		return strconv.Itoa(rng.Intn(1 << rng.Intn(9)))
	}
	n := func(max int) string { return strconv.Itoa(rng.Intn(max)) }
	r := func(kind string) string {
		switch rng.Intn(12) {
		case 0:
			return kind + "zr"
		case 1:
			return map[string]string{"x": "sp", "w": "wsp"}[kind]
		}
		return kind + n(31)
	}
	form, optional := strings.CutSuffix(form, "?")
	if optional && rng.Intn(2) == 0 {
		return ""
	}
	if form == "#" {
		switch {
		case strings.HasPrefix(name, "ld") || strings.HasPrefix(name, "st"):
			if rng.Intn(4) > 0 {
				return "#" + strconv.Itoa((rng.Intn(4)+1)<<rng.Intn(5))
			}
			return "#" + pick("255", "256", "-256", "-257", "504", "512", "0")
		case strings.HasPrefix(name, "fcm") || name == "fcadd":
			return "#" + pick("0", "90", "180", "270", "45")
		case strings.HasPrefix(name, "shll"):
			return "#" + pick("8", "16", "32", "7")
		}
	}
	switch form {
	case "x", "w", "xs", "ws":
		return r(form[:1])
	case "#":
		return "#" + number()
	case "label":
		return pick("0", "4", "-4", "1024", "-1024", "32764", "32768", "-32768", "1048572", "1048576", "-1048576", "134217724", "134217728", "2", "3")
	case "f#":
		if strings.HasPrefix(name, "fc") && rng.Intn(4) > 0 {
			return "#0.0"
		}
		return "#" + pick("0.0", "1.0", "-1.0", "2.0", "0.5", "31.0", "32.0", "0.125", "0.1", "1.9375", "-0.0", "1.96875", "0.0625", "1", "1e1")
	case "shift":
		return pick("lsl", "lsr", "asr", "ror") + " #" + pick("0", "1", "12", "16", "31", "32", "48", "63", "64")
	case "ext":
		op := pick("uxtb", "uxth", "uxtw", "uxtx", "sxtb", "sxth", "sxtw", "sxtx", "lsl #1", "lsl #0")
		if strings.Contains(op, "#") || rng.Intn(2) == 0 {
			return op
		}
		return op + " #" + n(6)
	case "lsl", "msl":
		return form + " #" + pick("0", "8", "16", "24", "32", "4")
	case "mem":
		base := pick("sp", "x"+n(31), "x"+n(31), "x"+n(31))
		switch rng.Intn(9) {
		case 0, 1, 2:
			return "[" + base + "]"
		case 3:
			return "[" + base + ", x" + n(31) + "]"
		case 4:
			return "[" + base + ", x" + n(31) + ", " + pick("lsl", "sxtx") + " #" + n(5) + "]"
		case 5:
			return "[" + base + ", w" + n(31) + ", " + pick("uxtw", "sxtw") + " #" + n(5) + "]"
		case 6:
			return "[" + base + ", w" + n(31) + ", " + pick("uxtw", "sxtw") + "]"
		}
		off := strconv.Itoa((rng.Intn(1<<rng.Intn(13)) - rng.Intn(256)) &^ (1<<rng.Intn(5) - 1))
		return "[" + base + ", #" + off + "]" + pick("", "", "!")
	case "cond":
		return pick("eq", "ne", "cs", "hs", "cc", "lo", "mi", "pl", "vs", "vc", "hi", "ls", "ge", "lt", "gt", "le", "al", "nv")
	case "name":
		words := []string{"sy", "ish", "ishst", "ishld", "osh", "nshst", "ld", "st", "csync", "c", "j", "jc", "synch", "rctx", "synxs", "oshnxs"}
		if strings.HasPrefix(name, "sys") {
			return "c" + n(17)
		}
		switch {
		case name == "mrs" || name == "msr":
			words = strings.Fields(asmSysRegNames)
			words = append(words[:len(words)/2*2:len(words)/2*2], "spsel", "daifset", "daifclr", "pan", "uao", "dit", "ssbs", "tco")
			i := rng.Intn(len(words)-8) &^ 1
			if rng.Intn(8) == 0 {
				i = len(words) - 1 - rng.Intn(8)
			}
			return words[i]
		case strings.HasPrefix(name, "prf"):
			return pick("pld", "pli", "pst") + pick("l1", "l2", "l3") + pick("keep", "strm")
		case asmSysOpNames[name] != "":
			words = strings.Fields(asmSysOpNames[name])
			return words[rng.Intn(len(words)/2)*2]
		}
		return pick(words...)
	case "B", "H", "S", "D", "Q":
		return strings.ToLower(form) + n(32)
	}
	form, lane := strings.CutSuffix(form, "[]")
	suffix := ""
	if lane {
		suffix = "[" + strconv.Itoa(rng.Intn(1<<rng.Intn(5))) + "]"
	}
	if list, ok := strings.CutPrefix(form, "{"); ok {
		arr, count, _ := strings.Cut(strings.TrimSuffix(list, "}"), "*")
		regs, first, many := []string{}, rng.Intn(32), int(count[0]-'0')
		for i := range many {
			regs = append(regs, fmt.Sprintf("v%d.%s", (first+i)%32, arr))
		}
		if many > 1 && rng.Intn(3) == 0 {
			regs = []string{regs[0] + "-" + regs[many-1]}
		}
		return "{" + strings.Join(regs, ", ") + "}" + suffix
	}
	return "v" + n(32) + "." + form + suffix
}

// TestAsmRows writes instructions of every row of the table with operands taken
// at random, in and out of their ranges, and compares what the host's assembler
// makes of them: the words, and what it refuses.
func TestAsmRows(t *testing.T) {
	requireAssembler(t)
	names := slices.Sorted(maps.Keys(asmTable()))
	const parts = 4
	for part := range parts {
		t.Run(strconv.Itoa(part), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(int64(part)))
			var lines, rows []string
			for i, name := range names {
				if i%parts != part {
					continue
				}
				for _, row := range asmTable()[name] {
					if strings.Contains(row.form, ":#") || name == "adrp" {
						continue // a relocation; of a number as makes page 0
					}
					count := 60
					if name == "mrs" || name == "msr" {
						count = 1500
					} else if asmSysOpNames[name] != "" {
						count = 200
					} else if strings.HasPrefix(name, "casp") || name == "sys" || strings.Contains(row.form, "},mem,#") || strings.Contains(row.form, "[],mem,#") {
						count = 600
					}
					for range count {
						size := []string{"x", "w"}[rng.Intn(2)]
						var ops []string
						for _, form := range strings.Split(row.form, ",") {
							if f := strings.TrimSuffix(form, "?"); f == "r" || f == "s" {
								form = size + form[1:]
							}
							if form == "" {
								break
							}
							if op := asmOperandOf(rng, name, form); op != "" {
								ops = append(ops, op)
							} else {
								break
							}
						}
						if strings.HasPrefix(name, "casp") { // pairs
							for i, first := range []int{2 * rng.Intn(16), 2 * rng.Intn(16)} {
								for j := range 2 {
									if ops[2*i+j] = size + strconv.Itoa(first+j); first+j == 31 {
										ops[2*i+j] = size + "zr"
									}
								}
							}
							ops[4] = "[x1]"
						}
						lines = append(lines, name+" "+strings.Join(ops, ", "))
						rows = append(rows, row.name+" "+row.form)
					}
				}
			}
			want := asmLines(t, lines)
			good, bad := map[string]bool{}, 0
			for i, line := range lines {
				got, err := asmWords(line)
				switch {
				case want[i] == -2:
					good[rows[i]] = true // not known here
				case err == nil && want[i] == -1:
					t.Errorf("%s: %08x, and as refuses it", line, got[0])
				case err != nil && want[i] >= 0:
					t.Errorf("%s: %s, want %08x", line, err.msg, want[i])
				case err == nil && int64(got[0]) != want[i]:
					t.Errorf("%s: %08x, want %08x", line, got[0], want[i])
				default:
					good[rows[i]] = good[rows[i]] || err == nil
					continue
				}
				if bad++; bad > 200 && want[i] != -2 {
					t.Fatal("too many differences")
				}
			}
			for _, row := range rows {
				if !good[row] {
					t.Errorf("no instruction for the row %s", row)
					good[row] = true
				}
			}
			t.Logf("%d instructions", len(lines))
		})
	}
}

// TestAsmRefused: what the host's assembler does not take, the table does not
// take either.
func TestAsmRefused(t *testing.T) {
	requireAssembler(t)
	for _, text := range []string{
		"nop x0", "yield #1", "dmb", "dmb foo", "dmb #16", "isb ish", "mrs w0, cntvct_el0", "mrs x0, foo_el0", "mrs cntvct_el0, x0",
		"mov x0, w1", "mov w0, x1", "mov x0", "mov x0, x1, x2", "mov x0, #0x12345", "mov w0, #0x100000000", "mov x31, x0", "mov x0, x01", "mov xzr, sp", "mov xzr, #0xfff000", "mov sp, #0",
		"movz x0, #65536", "movz x0, #-1", "movz w0, #1, lsl #32", "movk x0, #1, lsl #8", "movk x0, #1, lsr #16",
		"add x0, x1", "add x0, x1, w2", "add x0, w1, x2", "add x0, x1, #4097", "add w0, w1, #0xffffffff", "add x0, x1, #0x1000000", "add x0, x1, #1, lsl #1", "add x0, x1, x2, lsl #64", "add w0, w1, w2, lsl #32", "add x0, x1, x2, ror #1",
		"add x0, x1, w2, uxtw #5", "add xzr, sp, #1", "add x0, x1, sp", "add x0, xzr, #1", "adds sp, x0, #1", "add x0, x1, [x2]", "add x0, x1, x2, lsl",
		"adc x0, x1, #1", "adc x0, x1, x2, lsl #1", "adc sp, x1, x2", "cmp x0, w1", "cmp x0, x1, x2",
		"and x0, x1, #0", "and x0, x1, #-1", "and x0, x1, #5", "and w0, w1, #0xffffffff", "and w0, w1, #0x1ffffffff", "ands sp, x1, #1", "bic x0, x1, x2, lsl #64", "and x0, sp, #1",
		"lsl x0, x1, #64", "lsl w0, w1, #32", "lsl x0, x1, #-1", "ubfx x0, x1, #60, #5", "ubfx x0, x1, #0, #0", "ubfx w0, w1, #64, #1", "uxtb x0, x1", "sxtw w0, w1", "sxtw x0, x1",
		"mul x0, x1, w2", "umull x0, x1, x2", "umaddl x0, w1, w2, w3", "umulh w0, w1, w2", "madd x0, x1, x2", "rbit x0, w1", "rbit x0, #1", "rev32 w0, w1", "clz sp, x0",
		"csel x0, x1, x2", "csel x0, x1, x2, foo", "cset x0, al", "cset x0, #1", "cinc x0, x1, nv",
		"ldr x0, [w1]", "ldr x0, [xzr]", "ldr x0, [x1", "ldr x0, x1]", "ldr x0, [x1, #32768]", "ldr x0, [x1, #257]", "ldr x0, [x1], #256", "ldr x0, [x1, #256]!", "ldr x0, [x1, #8], #8", "ldr x0, [x1, x2, lsl #2]", "ldr x0, [x1, w2]", "ldr x0, [x1, w2, lsl #3]",
		"ldr x0, [x1, x2, uxtw]", "ldr x0, [x1, x2]!", "ldr sp, [x1]", "ldr x0, [x1, sp]", "ldrb x0, [x1]", "ldrsw w0, [x1]", "ldr x0, [x1, x2, asr #3]", "ldr x0, [x1, x2, lsl]",
		"ldp x0, w1, [x2]", "ldp x0, x1, [x2, #4]", "ldp x0, x1, [x2, #512]", "ldp x0, x1, [x2, x3]", "stp x0, x1, [x2, #8], #8", "ldar x0, [x1, #8]", "stxr x2, x0, [x1]", "ldxr x0, [x1], #8",
		"foo x0", "add x0 x1 x2", "add x0, x1, x2 x3", "add x0,, x1", "add , x0", "add x0, x1, #", "add x0, x1, #(1", "mov x0, #0x", "mov x0, #12ab", "mov x0, #08", "mov x0, %0", "mov x0, {x1}", "%0 x1",
	} {
		if _, err := hostAssemble(t, text); err == nil {
			t.Errorf("%s: the assembler takes this", text)
		}
		if words, err := asmWords(text); err == nil {
			t.Errorf("%s: encoded as %08x", text, words)
		}
	}
}

// TestAsmTextErrors: the message and the place of an error.
func TestAsmTextErrors(t *testing.T) {
	for _, tt := range []struct{ text, at, msg string }{
		{"nop\n\tsha256x q0, q0, v0.4s", "sha256x", "unknown instruction 'sha256x'"},
		{"nop; rbit x0, #1", "rbit", "'rbit': these operands are not supported"},
		{"lsl x0, x1, #64", "lsl", "'lsl': shift by 64 in a 64-bit register"},
		{"Loop: nop\nLoop: nop", "Loop: nop", "symbol 'Loop' is already defined"},
		{"nop\nb 1f", "b 1f", "there is no label '1' after this"},
		{"nop\n.syntax unified", ".syntax", "unknown directive '.syntax'"},
		{"mov x0, 1f", "mov", "'mov': the value of '1f' is not a constant"},
		{"mov x0, #foo", "mov", "'mov': the value of 'foo' is not a constant"},
		{"add x0, x1, x2 x3", "x3", "unexpected 'x'"},
		{"ldr x0, [x1", "", "an operand is missing"},
		{"ldr x0, [w1]", "w1", "the base of an address is a 64-bit register"},
		{"nop /* x", "/*", "unterminated comment"},
	} {
		_, err := asmWords(tt.text)
		if err == nil {
			t.Errorf("%q: no error", tt.text)
		} else if err.msg != tt.msg || !strings.HasPrefix(tt.text[err.pos:], tt.at) {
			t.Errorf("%q: %q at %q, want %q at %q", tt.text, err.msg, tt.text[err.pos:], tt.msg, tt.at)
		}
	}
}
