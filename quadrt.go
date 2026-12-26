package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// quadrt.go — the functions behind binary128 arithmetic, which the linker
// supplies as it does those of lseatomics.go: where an object refers to one and
// none defines it, in every link mode. They have the names, the calling
// convention and the results of libgcc's for AArch64: the value, rounded once
// in the direction that FPCR asks for, and the exceptions, which are flags set
// in FPSR and nothing else. So an object of gcc's works with them, and one of
// gaston's with libgcc's.
//
// What libgcc 13 does where IEEE 754 leaves a choice, as measured:
//
//   - the result of an invalid operation is the NaN with every bit set but the
//     sign;
//   - a NaN operand is the result, made quiet: a signaling one before a quiet
//     one, else the first;
//   - a result is tiny, for the underflow exception, if it is before rounding;
//   - a conversion to an integer that has no such value gives the one nearest,
//     and for a NaN the greatest or the least by the NaN's sign;
//   - < <= > >= raise invalid for every NaN, == and != for a signaling one, and
//     so does __unordtf2.
//
// The text is assembled when a program first needs a routine (quadasm.go). The
// routines use x0 to x15 and v0 and v1, and the names that begin with
// __gaston_tf are shared parts of them, reached by a branch with the values in
// general registers. A binary128 value in registers is a pair hi:lo of 64 bits.
//
// A significand on its way to __gaston_tfpack is 128 bits with the leading one
// at bit 127 and 15 bits below the last place of the result; whatever is below
// those is ORed into bit 0, "sticky", which leaves every rounding what it is.

const (
	quadSignMask = "#0x8000000000000000"
	quadMagMask  = "#0x7fffffffffffffff"
	quadInfWord  = "#0x7fff000000000000"
)

// Flags of FPSR.
const (
	flagInvalid   = "#0x01"
	flagDivZero   = "#0x02"
	flagOverflow  = "#0x14" // and inexact
	flagUnderflow = "#0x18" // and inexact
	flagInexact   = "#0x10"
)

// quadPrim is a routine: its text, and the symbols the text branches to.
type quadPrim struct {
	name string
	refs []string
	text string
}

// quadText fills in a routine's text: $NAME{a,b} is a macro of quadMacro.
func quadText(text string) string {
	n := 0
	for {
		start := strings.IndexByte(text, '$')
		if start < 0 {
			return text
		}
		open := start + strings.IndexByte(text[start:], '{')
		end := open + strings.IndexByte(text[open:], '}')
		n++
		body := quadAsmMacros[text[start+1:open]]
		if body == "" {
			panic("quadrt: no macro " + text[start:open])
		}
		for i, arg := range strings.Split(text[open+1:end], ",") {
			body = strings.ReplaceAll(body, fmt.Sprintf("%%%d", i+1), strings.TrimSpace(arg))
		}
		body = strings.ReplaceAll(body, "@", fmt.Sprintf("m%d", n)) // makes its labels unique
		text = text[:start] + body + text[end+1:]
	}
}

// quadFrame puts a frame around text, with a place of 16 bytes for each of
// names. x19 and x20 are saved, and there are 8 free bytes at sp + 40.
func quadFrame(names, text string) string {
	size := 48
	for _, name := range strings.Fields(names) {
		text = strings.ReplaceAll(text, "<"+name+">", fmt.Sprintf("#%d", size))
		size += 16
	}
	return fmt.Sprintf(`
	stp x29, x30, [sp, #-%d]!
	mov x29, sp
	stp x19, x20, [sp, #16]
%s
	ldp x19, x20, [sp, #16]
	ldp x29, x30, [sp], #%d
	ret
`, size, text, size)
}

// quadAsmMacros are the pieces that occur more than once. "@" stands for a part
// of a label that is different at each use.
var quadAsmMacros = map[string]string{
	// The arguments of a function of two values: x1:x0 and x3:x2.
	"ARGS": `
	fmov x0, d0
	fmov x1, v0.d[1]
	fmov x2, d1
	fmov x3, v1.d[1]
`,
	// RAISE{flags}: sets flags, a register, in FPSR. Uses x9 and x10. Writing
	// the register is slow, and mostly the flags are set.
	"RAISE": `
	mrs x9, fpsr
	bics x10, %1, x9
	b.eq .Lset@
	orr x9, x9, %1
	msr fpsr, x9
.Lset@:
`,
	// RETURN{hi, lo}: returns a binary128 value.
	"RETURN": `
	fmov d0, %2
	fmov v0.d[1], %1
	ret
`,
	// NORM{hi, lo, e, t, u}: shifts hi:lo, which is not zero, left until bit 127
	// is set, and takes the distance from e.
	"NORM": `
	cbnz %1, .Lhigh@
	mov %1, %2
	mov %2, #0
	sub %3, %3, #64
.Lhigh@:
	clz %4, %1
	sub %3, %3, %4
	mvn %5, %4
	lsl %1, %1, %4
	lsr %4, %2, #1
	lsr %4, %4, %5       // lo >> (64 - distance), and 0 for no distance
	orr %1, %1, %4
	mvn %5, %5
	lsl %2, %2, %5
`,
	// JAM{hi, lo, n, t, u}: shifts hi:lo right by n >= 1. Bit 0 is set if a one
	// went out.
	"JAM": `
	cmp %3, #64
	b.hs .Lfar@
	neg %4, %3
	lsl %5, %2, %4        // what goes out
	lsr %2, %2, %3
	lsl %4, %1, %4
	orr %2, %2, %4
	lsr %1, %1, %3
	b .Lsticky@
.Lfar@:
	cmp %3, #128
	b.hs .Lall@
	lsr %4, %1, %3        // by n - 64
	lsl %5, %4, %3
	eor %5, %5, %1
	orr %5, %5, %2
	mov %2, %4
	mov %1, #0
	b .Lsticky@
.Lall@:
	orr %5, %1, %2
	mov %1, #0
	mov %2, #0
.Lsticky@:
	cmp %5, #0
	cset %5, ne
	orr %2, %2, %5
`,
	// CHECK{hi, lo, t, inf}: compares the magnitude of hi:lo with infinity: "hi"
	// for a NaN, "eq" for infinity. t gets the high word without its sign, with
	// bit 0 set if lo is not zero, and inf is quadInfWord.
	"CHECK": `
	cmp %2, #0
	cset %3, ne
	orr %3, %3, %1
	and %3, %3, ` + quadMagMask + `
	cmp %3, %4
`,
	// SPLIT{hi, lo, e}: takes a finite number that is not zero apart: e gets the
	// biased exponent, below 1 for a subnormal number, and hi:lo the
	// significand with its leading one at bit 127. Uses x9 and x10.
	"SPLIT": `
	ubfx %3, %1, #48, #15
	and %1, %1, #0xffffffffffff
	cbz %3, .Lsub@
	orr %1, %1, #0x1000000000000
	extr %1, %1, %2, #49
	lsl %2, %2, #15
	b .Lsplit@
.Lsub@:
	mov %3, #16
	$NORM{%1, %2, %3, x9, x10}
.Lsplit@:
`,
	// DIGIT{q}: q = floor(x1:x0:0 / x3:x2), and x1:x0 the remainder, with the
	// reciprocal x5. Uses x6 to x10 and x14.
	"DIGIT": `
	mul x6, x5, x1       // q0
	umulh %1, x5, x1
	adds x6, x6, x0
	adc %1, %1, x1       // q1
	msub x7, %1, x3, x0  // r1
	mul x8, x2, %1
	umulh x9, x2, %1
	negs x8, x8          // r1:0 - x2*q1 - d
	sbc x7, x7, x9
	subs x0, x8, x2
	sbc x1, x7, x3
	add %1, %1, #1
	cmp x1, x6
	b.lo .Lhigh@
	sub %1, %1, #1
	adds x0, x0, x2
	adc x1, x1, x3
.Lhigh@:
	cmp x0, x2
	sbcs xzr, x1, x3
	b.lo .Ldigit@
	add %1, %1, #1
	subs x0, x0, x2
	sbc x1, x1, x3
.Ldigit@:
`,

	// The rest is for the routines that call others, which keep their values in
	// the frame: <a> is the place of the value a, see quadFrame.

	// CALL{function, to, x, y}: to = function(x, y).
	"CALL": `
	ldr q0, [sp, %3]
	ldr q1, [sp, %4]
	bl %1
	str q0, [sp, %2]
`,
	// COPY{to, from}.
	"COPY": `
	ldr q0, [sp, %2]
	str q0, [sp, %1]
`,
	// CLASS{x}: "hi" if x is a NaN, "eq" if it is infinite, "lo" if finite. The
	// value is in x1:x0 then, and x2 is 0 for a zero.
	"CLASS": `
	ldp x0, x1, [sp, %1]
	mov x3, ` + quadInfWord + `
	$CHECK{x1, x0, x2, x3}
`,
	// BOX{x}: makes x 1 if it is infinite, else 0, with its sign.
	"BOX": `
	$CLASS{%1}
	mov x2, #0x3fff000000000000
	csel x2, x2, xzr, eq
	and x1, x1, ` + quadSignMask + `
	orr x1, x1, x2
	stp xzr, x1, [sp, %1]
`,
	// UNNAN{x}: makes x 0 with its sign if it is a NaN.
	"UNNAN": `
	$CLASS{%1}
	b.ls .Lnumber@
	and x1, x1, ` + quadSignMask + `
	stp xzr, x1, [sp, %1]
.Lnumber@:
`,
	// ABS{function, x, hi, lo}: compares |x| with the constant hi:lo by a
	// comparison function, and sets the flags for its result against 0.
	"ABS": `
	ldp x0, x1, [sp, %2]
	and x1, x1, ` + quadMagMask + `
	fmov d0, x0
	fmov v0.d[1], x1
	mov x2, %4
	fmov d1, x2
	mov x2, %3
	fmov v1.d[1], x2
	bl %1
	cmp w0, #0
`,
	// TIMES{x, hi}: multiplies x by the constant hi:0.
	"TIMES": `
	ldr q0, [sp, %1]
	fmov d1, xzr
	mov x2, %2
	fmov v1.d[1], x2
	bl __multf3
	str q0, [sp, %1]
`,
}

// quadPrimTexts are the routines.
var quadPrimTexts = []quadPrim{
	// Rounds and packs a finite result: x1:x0 is the significand, x2 the biased
	// exponent of its leading one, any integer, and bit 63 of x3 the sign.
	{name: "__gaston_tfpack", text: `
	cmp x2, #0
	b.le .Ltiny
	mov x4, #0x7ffe
	cmp x2, x4
	b.gt .Loverflow
	sub x2, x2, #1       // the leading one adds 1 to the exponent
	mov x5, ` + flagInexact + `
.Lround:
	mov x8, #0           // the carry out of the significand
	ands x6, x0, #0x7fff
	b.eq .Lpack
	mrs x7, fpcr
	ands x7, x7, #0xc00000
	b.ne .Ldirected
	adds x0, x0, #0x4000
	adcs x1, x1, xzr
	cset x8, cs
	mov x9, #0x4000
	cmp x6, x9
	b.ne .Lraise
	and x0, x0, #0xffffffffffff7fff // a tie: to even
.Lraise:
	$RAISE{x5}
.Lpack:
	extr x0, x1, x0, #15
	lsr x1, x1, #15
	add x1, x1, x8, lsl #49
	add x1, x1, x2, lsl #48
	mov x4, ` + quadInfWord + `
	cmp x1, x4
	b.hs .Loverflow
	and x3, x3, ` + quadSignMask + `
	orr x1, x1, x3
	$RETURN{x1, x0}
.Ldirected:              // 1: up, 2: down, 3: to zero
	lsr x7, x7, #22
	lsr x9, x3, #63
	add x9, x9, #1       // the direction that is away from zero
	cmp x7, x9
	b.ne .Lraise
	mov x9, #0x7fff
	adds x0, x0, x9
	adcs x1, x1, xzr
	cset x8, cs
	b .Lraise
.Ltiny:
	mov x4, #1
	sub x4, x4, x2
	$JAM{x1, x0, x4, x5, x6}
	mov x2, #0
	mov x5, ` + flagUnderflow + `
	b .Lround
.Loverflow:              // infinity, or the greatest number
	mov x5, ` + flagOverflow + `
	$RAISE{x5}
	mov x1, ` + quadInfWord + `
	mov x0, #0
	mrs x7, fpcr
	ands x7, x7, #0xc00000
	b.eq .Lgiven
	lsr x7, x7, #22
	lsr x9, x3, #63
	add x9, x9, #1
	cmp x7, x9
	b.eq .Lgiven
	sub x1, x1, #1
	mov x0, #-1
.Lgiven:
	and x3, x3, ` + quadSignMask + `
	orr x1, x1, x3
	$RETURN{x1, x0}
`},

	// The result of an operation on x1:x0 and x3:x2, one of which is a NaN.
	{name: "__gaston_tfnan", text: `
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x4, x8}
	cset x6, hi
	$CHECK{x3, x2, x5, x8}
	cset x7, hi
	ubfx x4, x1, #47, #1
	bic x4, x6, x4       // the first is signaling
	ubfx x5, x3, #47, #1
	bic x5, x7, x5       // the second is
	orr x9, x4, x5
	cbz x9, .Lquiet
	mov x11, ` + flagInvalid + `
	$RAISE{x11}
	cbnz x4, .Lfirst
	b .Lsecond
.Lquiet:
	cbnz x6, .Lfirst
.Lsecond:
	mov x0, x2
	mov x1, x3
.Lfirst:
	orr x1, x1, #0x800000000000
	$RETURN{x1, x0}
`},

	// The result of an invalid operation.
	{name: "__gaston_tfinvalid", text: `
	mov x11, ` + flagInvalid + `
	$RAISE{x11}
	mov x1, ` + quadMagMask + `
	mov x0, #-1
	$RETURN{x1, x0}
`},

	// x1:x0 + x3:x2.
	{name: "__gaston_tfadd", refs: []string{"__gaston_tfnan", "__gaston_tfinvalid", "__gaston_tfpack"}, text: `
	ubfx x6, x1, #48, #15
	ubfx x7, x3, #48, #15
	mov x8, #0x7fff
	cmp x6, x8
	b.eq .Lspecial
	cmp x7, x8
	b.eq .Lspecial
	and x4, x1, ` + quadMagMask + `
	and x5, x3, ` + quadMagMask + `
	cmp x0, x2
	sbcs xzr, x4, x5
	b.hs .Lordered       // the first has the greater magnitude
	mov x9, x0
	mov x0, x2
	mov x2, x9
	mov x9, x1
	mov x1, x3
	mov x3, x9
	mov x9, x6
	mov x6, x7
	mov x7, x9
.Lordered:
	eor x11, x1, x3      // bit 63: the magnitudes are subtracted
	and x4, x3, #0xffffffffffff
	mov x3, x1           // the sign of the result
	and x1, x1, #0xffffffffffff
	// The significands get their leading one at bit 126: room for a carry.
	cmp x6, #0
	cset x9, ne
	orr x1, x1, x9, lsl #48
	cinc x6, x6, eq
	cmp x7, #0
	cset x9, ne
	orr x4, x4, x9, lsl #48
	cinc x7, x7, eq
	extr x1, x1, x0, #50
	lsl x0, x0, #14
	extr x4, x4, x2, #50
	lsl x2, x2, #14
	subs x7, x6, x7
	b.eq .Laligned
	$JAM{x4, x2, x7, x9, x10}
.Laligned:
	tbnz x11, #63, .Lsubtract
	adds x0, x0, x2
	adc x1, x1, x4
	orr x9, x0, x1
	cbz x9, .Lzero
	b .Lnormalize
.Lsubtract:
	subs x0, x0, x2
	sbc x1, x1, x4
	orr x9, x0, x1
	cbz x9, .Lcancelled
.Lnormalize:
	add x2, x6, #1
	$NORM{x1, x0, x2, x9, x10}
	b __gaston_tfpack
.Lcancelled:             // +0, but -0 when rounding down
	mrs x9, fpcr
	and x9, x9, #0xc00000
	mov x10, #0x800000
	cmp x9, x10
	cset x3, eq
	lsl x3, x3, #63
.Lzero:
	and x1, x3, ` + quadSignMask + `
	$RETURN{x1, xzr}
.Lspecial:
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x4, x8}
	b.hi .Ltotfnan
	cset x6, eq
	$CHECK{x3, x2, x5, x8}
	b.hi .Ltotfnan
	cset x7, eq
	and x9, x6, x7
	eor x10, x1, x3
	and x9, x9, x10, lsr #63
	cbnz x9, .Ltotfinvalid // infinities of different signs
	cbnz x6, .Linf
	mov x1, x3
.Linf:
	$RETURN{x1, xzr}
.Ltotfnan:
	b __gaston_tfnan
.Ltotfinvalid:
	b __gaston_tfinvalid
`},
	{name: "__addtf3", refs: []string{"__gaston_tfadd"}, text: `
	$ARGS{}
	b __gaston_tfadd
`},
	{name: "__subtf3", refs: []string{"__gaston_tfadd"}, text: `
	$ARGS{}
	mov x8, ` + quadInfWord + `
	$CHECK{x3, x2, x4, x8}
	b.hi .Lnan           // keeps its sign
	eor x3, x3, ` + quadSignMask + `
.Lnan:
	b __gaston_tfadd
`},
	{name: "__negtf2", text: `
	fmov x1, v0.d[1]
	eor x1, x1, ` + quadSignMask + `
	fmov v0.d[1], x1
	ret
`},

	{name: "__multf3", refs: []string{"__gaston_tfnan", "__gaston_tfinvalid", "__gaston_tfpack"}, text: `
	$ARGS{}
	eor x11, x1, x3      // the sign
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x4, x8}
	b.hs .Lspecial
	$CHECK{x3, x2, x5, x8}
	b.hs .Lspecial
	cbz x4, .Lzero
	cbz x5, .Lzero
	$SPLIT{x1, x0, x4}
	$SPLIT{x3, x2, x5}
	add x4, x4, x5
	// x15:x14:x9:x8 = x1:x0 * x3:x2
	mul x8, x0, x2
	umulh x9, x0, x2
	mul x10, x0, x3
	umulh x5, x0, x3
	mul x14, x1, x3
	umulh x15, x1, x3
	adds x9, x9, x10
	adcs x14, x14, x5
	adc x15, x15, xzr
	mul x10, x1, x2
	umulh x5, x1, x2
	adds x9, x9, x10
	adcs x14, x14, x5
	adc x15, x15, xzr
	mov x2, #0x3ffe
	sub x2, x4, x2       // the exponent for a leading one at bit 255
	tbnz x15, #63, .Lhigh
	extr x15, x15, x14, #63
	extr x14, x14, x9, #63
	lsl x9, x9, #1
	sub x2, x2, #1
.Lhigh:
	orr x8, x8, x9
	cmp x8, #0
	cset x8, ne
	orr x0, x14, x8
	mov x1, x15
	mov x3, x11
	b __gaston_tfpack
.Lzero:
	and x1, x11, ` + quadSignMask + `
	$RETURN{x1, xzr}
.Lspecial:
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x4, x8}
	b.hi .Ltotfnan
	$CHECK{x3, x2, x5, x8}
	b.hi .Ltotfnan
	cbz x4, .Ltotfinvalid // 0 * infinity
	cbz x5, .Ltotfinvalid
	and x1, x11, ` + quadSignMask + `
	orr x1, x1, x8
	$RETURN{x1, xzr}
.Ltotfnan:
	b __gaston_tfnan
.Ltotfinvalid:
	b __gaston_tfinvalid
`},

	// The quotient of the significands is found in two digits of 64 bits, each
	// from three words of the remainder, with a reciprocal of the divisor:
	// Möller and Granlund, "Improved division by invariant integers", IEEE
	// Transactions on Computers 60 (2011), algorithms 3, 6 and 4.
	{name: "__divtf3", refs: []string{"__gaston_tfnan", "__gaston_tfinvalid", "__gaston_tfpack"}, text: `
	$ARGS{}
	eor x11, x1, x3      // the sign
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x4, x8}
	b.hs .Lspecial
	$CHECK{x3, x2, x5, x8}
	b.hs .Lspecial
	cbz x5, .Lbyzero
	cbz x4, .Lzero
	$SPLIT{x1, x0, x4}
	$SPLIT{x3, x2, x5}
	sub x4, x4, x5
	mov x5, #0x3ffe
	add x4, x4, x5       // the exponent of a quotient below 1
	cmp x0, x2
	sbcs xzr, x1, x3
	b.lo .Lbelow
	extr x0, x1, x0, #1  // nothing goes out
	lsr x1, x1, #1
	add x4, x4, #1
.Lbelow:
	// x5 = floor((2^128 - 1) / x3) - 2^64
	lsr x6, x3, #55
	mov x7, #0xfd00
	movk x7, #7, lsl #16  // 0x7fd00
	udiv x6, x7, x6      // 11 bits
	lsr x7, x3, #24
	add x7, x7, #1       // d40
	mul x8, x6, x6
	mul x8, x8, x7
	lsl x6, x6, #11
	sub x6, x6, x8, lsr #40
	sub x6, x6, #1       // 21 bits
	mov x8, #0x1000000000000000
	msub x8, x6, x7, x8
	mul x8, x8, x6
	lsl x6, x6, #13
	add x6, x6, x8, lsr #47 // 34 bits
	lsr x7, x3, #1
	and x8, x3, #1
	add x7, x7, x8       // d63
	neg x8, x8
	and x8, x8, x6, lsr #1
	msub x8, x6, x7, x8
	umulh x8, x8, x6
	lsl x6, x6, #31
	add x6, x6, x8, lsr #1 // 65 bits
	mul x7, x6, x3
	umulh x8, x6, x3
	adds x7, x7, x3
	adc x8, x8, x3
	sub x5, x6, x8
	// x5 = floor((2^192 - 1) / x3:x2) - 2^64
	mul x6, x3, x5
	adds x6, x6, x2
	b.cc .Lnocarry
	sub x5, x5, #1
	cmp x6, x3
	b.lo .Lonce
	sub x5, x5, #1
	sub x6, x6, x3
.Lonce:
	sub x6, x6, x3
.Lnocarry:
	mul x7, x5, x2
	umulh x8, x5, x2
	adds x6, x6, x8
	b.cc .Lreciprocal
	sub x5, x5, #1
	cmp x7, x2
	sbcs xzr, x6, x3
	b.lo .Lreciprocal
	sub x5, x5, #1
.Lreciprocal:
	$DIGIT{x12}
	$DIGIT{x13}
	orr x6, x0, x1       // the remainder
	cmp x6, #0
	cset x6, ne
	mov x1, x12
	orr x0, x13, x6
	mov x2, x4
	mov x3, x11
	b __gaston_tfpack
.Lzero:
	and x1, x11, ` + quadSignMask + `
	$RETURN{x1, xzr}
.Lbyzero:
	cbz x4, .Ltotfinvalid // 0 / 0
	mov x4, ` + flagDivZero + `
	$RAISE{x4}
.Linf:
	and x1, x11, ` + quadSignMask + `
	orr x1, x1, ` + quadInfWord + `
	$RETURN{x1, xzr}
.Lspecial:
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x4, x8}
	b.hi .Ltotfnan
	$CHECK{x3, x2, x5, x8}
	b.hi .Ltotfnan
	b.ne .Linf           // infinity / a number
	cmp x4, x8
	b.eq .Ltotfinvalid
	b .Lzero
.Ltotfinvalid:
	b __gaston_tfinvalid
.Ltotfnan:
	b __gaston_tfnan
`},

	// Compares x1:x0 with x3:x2: w0 is -1, 0 or 1, or w4 if one is a NaN, which
	// raises invalid if it is signaling or w5 is not zero.
	{name: "__gaston_tfcmp", text: `
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x6, x8}
	b.hi .Lnan
	$CHECK{x3, x2, x7, x8}
	b.hi .Lnan
	orr x9, x6, x7
	cbz x9, .Lequal      // zeros of any sign
	eor x9, x1, x3
	tbnz x9, #63, .Lsigns
	cmp x0, x2
	sbcs xzr, x1, x3
	cset x9, lo          // x1:x0 < x3:x2 as unsigned numbers
	cmp x2, x0
	sbcs xzr, x3, x1
	cset x10, lo
	sub w0, w10, w9
	tbz x1, #63, .Ldone
	neg w0, w0
	b .Ldone
.Lequal:
	mov w0, #0
	ret
.Lsigns:
	asr x0, x1, #63
	orr w0, w0, #1
.Ldone:
	cbnz w5, .Lordered
	and w0, w0, #1       // for == and !=: 1 for every other number
.Lordered:
	ret
.Lnan:
	cbnz w5, .Linvalid
	$CHECK{x1, x0, x6, x8}
	cset x6, hi
	bic x6, x6, x1, lsr #47
	$CHECK{x3, x2, x7, x8}
	cset x7, hi
	bic x7, x7, x3, lsr #47
	orr x6, x6, x7
	cbz x6, .Lunordered
.Linvalid:
	mov x6, ` + flagInvalid + `
	$RAISE{x6}
.Lunordered:
	mov w0, w4
	ret
`},
	{name: "__unordtf2", text: `
	$ARGS{}
	mov x8, ` + quadInfWord + `
	$CHECK{x1, x0, x6, x8}
	cset x4, hi
	$CHECK{x3, x2, x7, x8}
	cset x5, hi
	orr w0, w4, w5
	cbz w0, .Ldone
	bic x4, x4, x1, lsr #47
	bic x5, x5, x3, lsr #47
	orr x4, x4, x5
	cbz x4, .Ldone
	$RAISE{x4}           // invalid is 1
.Ldone:
	ret
`},

	// The integer part of x1:x0, in x1:x0. x3:x2 is the greatest value of the
	// type and x4 is 1 if it is signed.
	{name: "__gaston_tffix", text: `
	lsr x5, x1, #63      // the sign
	ubfx x6, x1, #48, #15
	and x1, x1, #0xffffffffffff
	mov x7, #0x3fff
	subs x6, x6, x7
	b.lt .Lsmall
	// The greatest magnitude: one more for a negative number of a signed
	// type, 0 for one of an unsigned type.
	cbz x5, .Llimit
	cbnz x4, .Lleast
	mov x2, #0
	mov x3, #0
	b .Llimit
.Lleast:
	adds x2, x2, #1
	adc x3, x3, xzr
.Llimit:
	cmp x6, #127
	b.gt .Linvalid
	orr x1, x1, #0x1000000000000
	extr x1, x1, x0, #49
	lsl x0, x0, #15
	mov x7, #127
	subs x7, x7, x6
	mov x10, #0          // what goes out
	b.eq .Lwhole
	cmp x7, #64
	b.hs .Lfar
	neg x8, x7
	lsl x10, x0, x8
	lsr x0, x0, x7
	lsl x8, x1, x8
	orr x0, x0, x8
	lsr x1, x1, x7
	b .Lwhole
.Lfar:
	lsr x8, x1, x7
	lsl x10, x8, x7
	eor x10, x10, x1
	orr x10, x10, x0
	mov x0, x8
	mov x1, #0
.Lwhole:
	cmp x2, x0
	sbcs xzr, x3, x1
	b.lo .Linvalid
	cbz x10, .Lsign
	mov x7, ` + flagInexact + `
	$RAISE{x7}
.Lsign:
	cbz x5, .Ldone
	negs x0, x0
	ngc x1, x1
.Ldone:
	ret
.Linvalid:
	mov x0, x2
	mov x1, x3
	mov x7, ` + flagInvalid + `
	$RAISE{x7}
	b .Lsign
.Lsmall:
	add x6, x6, x7
	orr x0, x0, x1
	orr x0, x0, x6
	mov x1, #0
	cbz x0, .Ldone
	mov x0, #0
	mov x7, ` + flagInexact + `
	$RAISE{x7}
	ret
`},

	{name: "__floatditf", text: `
	cbz x0, .Lzero
	and x3, x0, ` + quadSignMask + `
	cmp x0, #0
	cneg x0, x0, lt
.Lnumber:
	clz x4, x0
	lsl x0, x0, x4
	mov x5, #0x403d      // the exponent of 2^63, less 1
	sub x5, x5, x4
	lsr x1, x0, #15
	add x1, x1, x5, lsl #48
	orr x1, x1, x3
	lsl x0, x0, #49
	$RETURN{x1, x0}
.Lzero:
	fmov d0, xzr
	ret
`},
	{name: "__floatunditf", text: `
	cbz x0, .Lzero
	clz x4, x0
	lsl x0, x0, x4
	mov x5, #0x403d
	sub x5, x5, x4
	lsr x1, x0, #15
	add x1, x1, x5, lsl #48
	lsl x0, x0, #49
	$RETURN{x1, x0}
.Lzero:
	fmov d0, xzr
	ret
`},
	{name: "__floatsitf", refs: []string{"__floatditf"}, text: `
	sxtw x0, w0
	b __floatditf
`},
	{name: "__floatunsitf", refs: []string{"__floatunditf"}, text: `
	mov w0, w0
	b __floatunditf
`},
	{name: "__floattitf", refs: []string{"__gaston_tffloat"}, text: `
	and x3, x1, ` + quadSignMask + `
	tbz x1, #63, .Lnumber
	negs x0, x0
	ngc x1, x1
.Lnumber:
	b __gaston_tffloat
`},
	{name: "__floatuntitf", refs: []string{"__gaston_tffloat"}, text: `
	mov x3, #0
	b __gaston_tffloat
`},
	{name: "__gaston_tffloat", refs: []string{"__gaston_tfpack"}, text: `
	orr x4, x0, x1
	cbz x4, .Lzero
	mov x2, #0x407e
	$NORM{x1, x0, x2, x9, x10}
	b __gaston_tfpack
.Lzero:
	fmov d0, xzr
	ret
`},

	// Widens a number: x1 is its sign in bit 63, x2 the exponent, x3 the
	// fraction from bit 63 down, x4 the greatest exponent, and x5 the
	// difference of the biases.
	{name: "__gaston_tfextend", text: `
	and x1, x1, ` + quadSignMask + `
	cbz x2, .Lsub
	cmp x2, x4
	b.eq .Lspecial
	add x2, x2, x5
.Lpack:
	orr x1, x1, x2, lsl #48
	orr x1, x1, x3, lsr #16
	lsl x0, x3, #48
	$RETURN{x1, x0}
.Lsub:
	cbz x3, .Lpack       // zero
	clz x6, x3
	add x6, x6, #1
	lsl x3, x3, x6       // the leading one goes out
	add x2, x5, #1
	sub x2, x2, x6
	b .Lpack
.Lspecial:
	mov x2, #0x7fff
	cbz x3, .Lpack
	tbnz x3, #63, .Lpack
	orr x3, x3, ` + quadSignMask + `
	mov x7, ` + flagInvalid + `
	$RAISE{x7}
	b .Lpack
`},

	// Narrows x1:x0, to a type with x4 bits of fraction, the greatest exponent
	// x5, and a sign x6 bits below bit 63. The result is in x0. The exponent
	// loses x7.
	{name: "__gaston_tfnarrow", text: `
	and x3, x1, ` + quadSignMask + `
	ubfx x2, x1, #48, #15
	and x1, x1, #0xffffffffffff
	mov x8, #0x7fff
	cmp x2, x8
	b.eq .Lspecial
	orr x9, x0, x1
	orr x9, x9, x2
	cbz x9, .Lzero
	// 64 bits of the significand hold every bit that counts, with the last
	// one sticky.
	cmp x2, #0
	cset x9, ne
	orr x1, x1, x9, lsl #48
	lsl x8, x0, #15
	extr x1, x1, x0, #49
	cmp x8, #0
	cset x9, ne
	orr x1, x1, x9
	subs x2, x2, x7
	b.le .Ltiny
	cmp x2, x5
	b.ge .Loverflow
	sub x2, x2, #1
	mov x11, ` + flagInexact + `
.Lround:
	mov x12, #63
	sub x12, x12, x4     // the bits below the last place
	mov x13, #1
	lsl x13, x13, x12    // the last place
	sub x14, x13, #1
	mov x8, #0
	ands x15, x1, x14
	b.eq .Lpack
	mrs x0, fpcr
	ands x0, x0, #0xc00000
	b.ne .Ldirected
	lsr x0, x13, #1
	adds x1, x1, x0
	cset x8, cs
	cmp x15, x0
	b.ne .Lraise
	bic x1, x1, x13
.Lraise:
	$RAISE{x11}
.Lpack:
	lsr x0, x1, x12
	add x12, x4, #1
	lsl x8, x8, x12
	add x0, x0, x8
	lsl x2, x2, x4
	add x0, x0, x2
	lsr x8, x0, x4
	cmp x8, x5
	b.ge .Loverflow
.Lsign:
	lsr x3, x3, x6
	orr x0, x0, x3
	ret
.Ldirected:
	lsr x0, x0, #22
	lsr x9, x3, #63
	add x9, x9, #1
	cmp x0, x9
	b.ne .Lraise
	adds x1, x1, x14
	cset x8, cs
	b .Lraise
.Ltiny:
	mov x8, #1
	sub x8, x8, x2
	mov x2, #0
	mov x11, ` + flagUnderflow + `
	cmp x8, #64
	b.hs .Lall
	lsr x9, x1, x8
	lsl x10, x9, x8
	cmp x10, x1
	cset x10, ne
	orr x1, x9, x10
	b .Lround
.Lall:
	mov x1, #1
	b .Lround
.Lzero:
	mov x0, #0
	b .Lsign
.Loverflow:
	mov x11, ` + flagOverflow + `
	$RAISE{x11}
	lsl x0, x5, x4
	mrs x7, fpcr
	ands x7, x7, #0xc00000
	b.eq .Lsign
	lsr x7, x7, #22
	lsr x9, x3, #63
	add x9, x9, #1
	cmp x7, x9
	b.eq .Lsign
	sub x0, x0, #1
	b .Lsign
.Lspecial:
	orr x9, x0, x1
	extr x1, x1, x0, #48 // the fraction from bit 63 down
	mov x12, #64
	sub x12, x12, x4
	lsr x0, x1, x12
	lsl x8, x5, x4
	orr x0, x0, x8
	cbz x9, .Lsign       // infinity
	mov x8, #1
	sub x12, x4, #1
	lsl x8, x8, x12
	orr x0, x0, x8
	tbnz x1, #63, .Lsign
	mov x7, ` + flagInvalid + `
	$RAISE{x7}
	b .Lsign
`},

	// libgcc's algorithm, whose roundings show in the result.
	{name: "__powitf2", refs: []string{"__multf3", "__divtf3"}, text: quadFrame("x product one", `
	str q0, [sp, <x>]
	mov w19, w0          // the exponent
	cmp w0, #0
	cneg w20, w0, lt     // its magnitude, unsigned
	mov x1, #0x3fff000000000000
	stp xzr, x1, [sp, <one>]
	stp xzr, x1, [sp, <product>]
	tbz w20, #0, .Lnext
	str q0, [sp, <product>]
.Lnext:
	lsr w20, w20, #1
	cbz w20, .Lpower
	$CALL{__multf3, <x>, <x>, <x>}
	tbz w20, #0, .Lnext
	$CALL{__multf3, <product>, <product>, <x>}
	b .Lnext
.Lpower:
	tbz w19, #31, .Ldone
	$CALL{__divtf3, <product>, <one>, <product>}
.Ldone:
	ldr q0, [sp, <product>]
`)},

	// (a + ib) * (c + id) and (a + ib) / (c + id): the algorithms are those of
	// complexrt.go, whose comments apply.
	{name: "__multc3", refs: []string{"__multf3", "__addtf3", "__subtf3"}, text: quadFrame("a b c d ac bd ad bc x y", `
	str q0, [sp, <a>]
	str q1, [sp, <b>]
	str q2, [sp, <c>]
	str q3, [sp, <d>]
	$CALL{__multf3, <ac>, <a>, <c>}
	$CALL{__multf3, <bd>, <b>, <d>}
	$CALL{__multf3, <ad>, <a>, <d>}
	$CALL{__multf3, <bc>, <c>, <b>}
	$CALL{__subtf3, <x>, <ac>, <bd>}
	$CALL{__addtf3, <y>, <ad>, <bc>}
	$CLASS{<x>}
	b.ls .Ldone
	$CLASS{<y>}
	b.ls .Ldone
	mov x19, #0          // 1: compute again
	$CLASS{<a>}
	b.eq .Lfirst
	$CLASS{<b>}
	b.ne .Lnotfirst
.Lfirst:
	$BOX{<a>}
	$BOX{<b>}
	$UNNAN{<c>}
	$UNNAN{<d>}
	mov x19, #1
.Lnotfirst:
	$CLASS{<c>}
	b.eq .Lsecond
	$CLASS{<d>}
	b.ne .Lnotsecond
.Lsecond:
	$BOX{<c>}
	$BOX{<d>}
	$UNNAN{<a>}
	$UNNAN{<b>}
	b .Lagain
.Lnotsecond:
	cbnz x19, .Lagain
	$CLASS{<ac>}
	b.eq .Loverflow
	$CLASS{<bd>}
	b.eq .Loverflow
	$CLASS{<ad>}
	b.eq .Loverflow
	$CLASS{<bc>}
	b.ne .Ldone
.Loverflow:
	$UNNAN{<a>}
	$UNNAN{<b>}
	$UNNAN{<c>}
	$UNNAN{<d>}
.Lagain:
	$CALL{__multf3, <ac>, <a>, <c>}
	$CALL{__multf3, <bd>, <b>, <d>}
	$CALL{__multf3, <ad>, <a>, <d>}
	$CALL{__multf3, <bc>, <b>, <c>}
	$CALL{__subtf3, <x>, <ac>, <bd>}
	$CALL{__addtf3, <y>, <ad>, <bc>}
	$TIMES{<x>, `+quadInfWord+`}
	$TIMES{<y>, `+quadInfWord+`}
.Ldone:
	ldr q0, [sp, <x>]
	ldr q1, [sp, <y>]
`)},

	// "large" is the one of c and d with the greater magnitude and "small" the
	// other. p goes with small in the real part, p*small + q*large, and q with
	// large: a and b if |c| < |d|, for which x19 is 1, else b and a. RMAX2 is
	// 0x7f8dffffffffffff:ffffffffffffffff, and 2**112 is the scale.
	{name: "__divtc3", refs: []string{"__multf3", "__divtf3", "__addtf3", "__subtf3", "__lttf2", "__gttf2", "__getf2"},
		text: quadFrame("a b c d p q small large ratio denom t u x y", `
	str q0, [sp, <a>]
	str q1, [sp, <b>]
	str q2, [sp, <c>]
	str q3, [sp, <d>]
	ldp x0, x1, [sp, <d>]
	and x1, x1, `+quadMagMask+`
	stp x0, x1, [sp, <t>]
	ldp x0, x1, [sp, <c>]
	and x1, x1, `+quadMagMask+`
	stp x0, x1, [sp, <u>]
	ldr q0, [sp, <u>]
	ldr q1, [sp, <t>]
	bl __lttf2
	lsr w19, w0, #31
	cmp w0, #2           // unordered
	csel w19, wzr, w19, eq
	cbz x19, .Lreal
	$COPY{<p>, <a>}
	$COPY{<q>, <b>}
	$COPY{<small>, <c>}
	$COPY{<large>, <d>}
	b .Lscale
.Lreal:
	$COPY{<p>, <b>}
	$COPY{<q>, <a>}
	$COPY{<small>, <d>}
	$COPY{<large>, <c>}
.Lscale:
	$ABS{__getf2, <large>, #0x7ffdffffffffffff, #-1}
	b.lt .Lnothuge
	mov x20, #0x3ffe000000000000
	bl .Ltimes
.Lnothuge:
	mov x20, #0x406f000000000000
	$ABS{__lttf2, <large>, #0x3f8f000000000000, #0}
	b.lt .Lup
	$ABS{__lttf2, <p>, #0x0001000000000000, #0}
	b.ge .Lother
	$ABS{__lttf2, <q>, #0x7f8dffffffffffff, #-1}
	b.ge .Lother
	$ABS{__lttf2, <large>, #0x7f8dffffffffffff, #-1}
	b.lt .Lup
.Lother:
	$ABS{__lttf2, <q>, #0x0001000000000000, #0}
	b.ge .Lscaled
	$ABS{__lttf2, <p>, #0x7f8dffffffffffff, #-1}
	b.ge .Lscaled
	$ABS{__lttf2, <large>, #0x7f8dffffffffffff, #-1}
	b.ge .Lscaled
.Lup:
	bl .Ltimes
.Lscaled:
	$CALL{__divtf3, <ratio>, <small>, <large>}
	$CALL{__multf3, <t>, <small>, <ratio>}
	$CALL{__addtf3, <denom>, <t>, <large>}
	$ABS{__gttf2, <ratio>, #0x0001000000000000, #0}
	b.le .Lsubnormal
	$CALL{__multf3, <t>, <p>, <ratio>}
	$CALL{__multf3, <u>, <q>, <ratio>}
	b .Lsum
.Lsubnormal:
	$CALL{__divtf3, <t>, <p>, <large>}
	$CALL{__multf3, <t>, <t>, <small>}
	$CALL{__divtf3, <u>, <q>, <large>}
	$CALL{__multf3, <u>, <u>, <small>}
.Lsum:
	$CALL{__addtf3, <x>, <t>, <q>}
	cbz x19, .Lrealsum
	$CALL{__subtf3, <y>, <u>, <p>}
	b .Lquotient
.Lrealsum:
	$CALL{__subtf3, <y>, <p>, <u>}
.Lquotient:
	$CALL{__divtf3, <x>, <x>, <denom>}
	$CALL{__divtf3, <y>, <y>, <denom>}
	$CLASS{<x>}
	b.ls .Ldone
	$CLASS{<y>}
	b.ls .Ldone
	cbz x19, .Lrealback
	$COPY{<a>, <p>}
	$COPY{<b>, <q>}
	$COPY{<c>, <small>}
	$COPY{<d>, <large>}
	b .Lrecover
.Lrealback:
	$COPY{<b>, <p>}
	$COPY{<a>, <q>}
	$COPY{<d>, <small>}
	$COPY{<c>, <large>}
.Lrecover:
	$CLASS{<c>}
	cbnz x2, .Lnotzero
	$CLASS{<d>}
	cbnz x2, .Lnotzero
	$CLASS{<a>}
	b.ls .Lbyzero
	$CLASS{<b>}
	b.hi .Lnotzero
.Lbyzero:
	ldp x0, x1, [sp, <c>]
	orr x1, x1, `+quadInfWord+`
	stp x0, x1, [sp, <t>]
	$CALL{__multf3, <x>, <t>, <a>}
	$CALL{__multf3, <y>, <t>, <b>}
	b .Ldone
.Lnotzero:
	$CLASS{<a>}
	b.eq .Linfinite
	$CLASS{<b>}
	b.ne .Lnotinfinite
.Linfinite:
	$CLASS{<c>}
	b.hs .Lnotinfinite
	$CLASS{<d>}
	b.hs .Lnotinfinite
	$BOX{<a>}
	$BOX{<b>}
	mov x20, `+quadInfWord+`
	b .Lagain
.Lnotinfinite:
	$CLASS{<c>}
	b.eq .Lbyinfinity
	$CLASS{<d>}
	b.ne .Ldone
.Lbyinfinity:
	$CLASS{<a>}
	b.hs .Ldone
	$CLASS{<b>}
	b.hs .Ldone
	$BOX{<c>}
	$BOX{<d>}
	mov x20, #0
.Lagain:                 // x20 * ((a + ib) * (c - id))
	$CALL{__multf3, <t>, <a>, <c>}
	$CALL{__multf3, <u>, <b>, <d>}
	$CALL{__addtf3, <x>, <t>, <u>}
	$CALL{__multf3, <t>, <b>, <c>}
	$CALL{__multf3, <u>, <a>, <d>}
	$CALL{__subtf3, <y>, <t>, <u>}
	$TIMES{<x>, x20}
	$TIMES{<y>, x20}
	b .Ldone
.Ltimes:                 // multiplies the operands by x20:0
	str x30, [sp, #40]
	$TIMES{<p>, x20}
	$TIMES{<q>, x20}
	$TIMES{<small>, x20}
	$TIMES{<large>, x20}
	ldr x30, [sp, #40]
	ret
.Ldone:
	ldr q0, [sp, <x>]
	ldr q1, [sp, <y>]
`)},
}

// quadRoutines returns every routine.
func quadRoutines() []quadPrim {
	out := slices.Clone(quadPrimTexts)
	add := func(name, text string, refs ...string) {
		out = append(out, quadPrim{name, refs, text})
	}
	for _, c := range []struct {
		name             string
		unordered, quiet int
	}{
		{"__eqtf2", 1, 0}, {"__netf2", 1, 0},
		{"__lttf2", 2, 1}, {"__letf2", 2, 1}, {"__gttf2", -2, 1}, {"__getf2", -2, 1},
	} {
		add(c.name, fmt.Sprintf("$ARGS{}\n mov w4, #%d\n mov w5, #%d\n b __gaston_tfcmp\n", c.unordered, c.quiet), "__gaston_tfcmp")
	}
	for _, c := range []struct {
		name   string
		lo, hi string
		signed int
	}{
		{"__fixtfsi", "0x7fffffff", "0", 1}, {"__fixunstfsi", "0xffffffff", "0", 0},
		{"__fixtfdi", "0x7fffffffffffffff", "0", 1}, {"__fixunstfdi", "-1", "0", 0},
		{"__fixtfti", "-1", "0x7fffffffffffffff", 1}, {"__fixunstfti", "-1", "-1", 0},
	} {
		add(c.name, fmt.Sprintf("fmov x0, d0\n fmov x1, v0.d[1]\n mov x2, #%s\n mov x3, #%s\n mov x4, #%d\n b __gaston_tffix\n",
			c.lo, c.hi, c.signed), "__gaston_tffix")
	}
	for _, c := range []struct {
		name string
		move string // the argument's bits to x0
		bits int    // of the fraction
		size int
		bias int
	}{
		{"__extenddftf2", "fmov x0, d0", 52, 64, 1023}, {"__extendsftf2", "fmov w0, s0", 23, 32, 127},
		{"__extendhftf2", "umov w0, v0.h[0]", 10, 16, 15},
	} {
		add(c.name, fmt.Sprintf("%s\n lsl x1, x0, #%d\n ubfx x2, x0, #%d, #%d\n lsl x3, x0, #%d\n mov x4, #%d\n mov x5, #%d\n b __gaston_tfextend\n",
			c.move, 64-c.size, c.bits, c.size-1-c.bits, 64-c.bits, 2*c.bias+1, quadBias-c.bias), "__gaston_tfextend")
	}
	for _, c := range []struct {
		name string
		move string // the result from x0
		bits int
		size int
		bias int
	}{
		{"__trunctfdf2", "fmov d0, x0", 52, 64, 1023}, {"__trunctfsf2", "fmov s0, w0", 23, 32, 127},
		{"__trunctfhf2", "fmov s0, w0", 10, 16, 15}, {"__trunctfbf2", "fmov s0, w0", 7, 16, 127},
	} {
		add(c.name, fmt.Sprintf(`
	stp x29, x30, [sp, #-16]!
	mov x29, sp
	fmov x0, d0
	fmov x1, v0.d[1]
	mov x4, #%d
	mov x5, #%d
	mov x6, #%d
	mov x7, #%d
	bl __gaston_tfnarrow
	%s
	ldp x29, x30, [sp], #16
	ret
`, c.bits, 2*c.bias+1, 64-c.size, quadBias-c.bias, c.move), "__gaston_tfnarrow")
	}
	return out
}

// quadPrims are the routines for the linker.
var quadPrims = sync.OnceValue(func() []muslPrim {
	var prims []muslPrim
	for _, p := range quadRoutines() {
		prims = append(prims, muslPrim{name: p.name, refs: p.refs, emit: func(cb *codeBuilder) {
			assemble(quadText(p.text)).emit(cb)
		}})
	}
	return prims
})

// selectQuadPrims returns the routines that objs, or another that they need,
// refer to and that no object defines.
func selectQuadPrims(objs []*objFile) []muslPrim {
	defined, referenced := linkNames(objs)
	var needed []string
	for name := range referenced {
		needed = append(needed, name)
	}
	prims := quadPrims()
	wanted := make([]bool, len(prims))
	for len(needed) > 0 {
		name := needed[0]
		needed = needed[1:]
		i := slices.IndexFunc(prims, func(p muslPrim) bool { return p.name == name })
		if i < 0 || defined[name] || wanted[i] {
			continue
		}
		wanted[i] = true
		needed = append(needed, prims[i].refs...)
	}
	var out []muslPrim
	for i, p := range prims {
		if wanted[i] {
			out = append(out, p)
		}
	}
	return out
}
