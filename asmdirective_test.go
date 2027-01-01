package main

import (
	"strings"
	"testing"
)

// asmSnippets are short texts, each in its own object. TestAsmSnippets checks
// that gaston makes the same of them as the host's assembler, or refuses them
// as that does.
const asmSnippets = `
.byte 1, 2, -1, 'a, '\n', 0x10, 010, 0b11, 255, -128
.byte 256
.byte undef
.byte
.hword 1, -1, 65535; .short 2; .2byte 3
.word 1; .long -1; .int 0xffffffff; .4byte 5, 6
.quad 1, -1; .xword 0xffffffffffffffff; .8byte 2; .dword 3
.octa 0x0123456789abcdef0123456789abcdef
.octa -1
.quad a - b; a: .word 0; b:
.quad a - b
.word a - ., . - a; a:
.text; a: nop; .data; .word a - .; .quad a - .; .hword a - .
.text; a: nop; .data; b: .word b - a
.half 1
.ascii "abc", "d\n\t\"\\\0\101\x41g\e"; .asciz "x" ; .string "y", "z"
.ascii "a" "b"
.asciz "a" "b"
.string8 "ab"; .string16 "ab"
.ascii abc
.zero 5; .skip 3, 0xff; .space 2; .space 4, 1
.skip -1
.zero x
.skip b - a; a: nop; nop; b:
.fill 3; .fill 2, 1, 7; .fill 2, 4, 0x12345678; .fill 1, 8, 0x1122334455667788; .fill 2, 3, 0x010203
.fill 1, 9, 1
.fill -1
.org 16; .word 1
.word 1, 2; .org 4
.word 1; .org . + 4, 0xaa; .word 2
.data; a: .byte 1; .org a + 8; .byte 2
.byte 1; .align 2; .byte 2
.data; .byte 1; .align 2; .byte 2; .align 3, 0xff; .byte 3; .p2align 4,,15; .byte 4; .p2align 4,,3; .byte 5; .balign 16; .byte 6; .balign 8, 1
.byte 1; .p2align 4,,15; nop; .p2align 3; nop; .p2align 5,,11; .p2align 3,,7; nop
.balign 3
.data; .p2alignw 3, 0x1234; .byte 1,2; .p2alignw 3, 0x1234; .balignl 8, 0x12345678
.byte 1; nop; .byte 2; .hword 3; ldr x0, a; a:
nop; .byte 1; a: nop
.inst 0xd503201f; .inst 0xd503201f, 0xd65f03c0
.inst x
.set a, 5; .byte a; a = 6; .byte a; .equ b, a + 1; .byte b; .set c, d; d = 7; .byte c
.equiv a, 1; .equiv a, 2
a == 1; a == 1
.set a, b; .set b, a; .word a
.set a, 1; a: nop
a: nop; a: nop
a: a: nop
.word later; later = 5
.word later; .set later, 5; .set later, 6; .word later
.set x, y + 4; .quad x; .globl x
.global g; g: b g; bl g; cbz x0, g; tbz x0, #1, g; b.eq g; adr x0, g; ldr x0, g; adrp x0, g
.weak g; g: b g; .word g - .
.hidden g; g: b g; bl u; .hidden u
.protected p; p: .internal i; i:
.local l; l: .quad l; .local m
.weak w
.globl w
.type f, %function; .type o, @object; .type n, #notype; .type t, "tls_object"; f: o: n: t:
.type f, STT_FUNC; .type i, %gnu_indirect_function; f: i: bl i; .quad i
.type c, %common; .comm c, 4, 4
.type f, %wrong
.size f, . - f; f: nop; .size g, 8; g:
.size f, x
.comm a, 8; .comm b, 100; .comm c, 3, 2; .comm d, 5, 32; .common e, 7
.comm a, 8, x
.comm a, 8; a: nop
.lcomm a, 8; .lcomm b, 3; .lcomm c, 1
.bss; .byte 1
.bss; .zero 4; .byte 0; .word 0
.section .foo; .byte 1; .section .foo,"a"; .byte 2
.section .foo,"a"; .byte 1; .section .foo; .byte 2
.section .foo,"aw",@nobits; .zero 8
.section .foo,"aw",%progbits; .byte 1
.section .foo,"aMS",@progbits,1; .asciz "x"; a: .asciz "y"; .data; .quad a, a+1; .section .foo2,"aM",@progbits,8; b: .quad 1; .data; .quad b
.section .foo,"axG",@progbits,sig,comdat; nop; .section .bar,"awG",@progbits,sig; .word 1
.section .foo,"axG",@progbits,sig,comdat; sig: nop; .weak sig; .text; bl sig
.section .foo,"ax",@progbits,unique,1; nop; .section .foo,"ax",@progbits,unique,2; ret; .section .foo,"ax",@progbits,unique,1; nop
.section .foo,"ao",@progbits,.text; .word 1
.section .foo,"axq"
.section .init_array,"aw"; .quad f; .section .fini_array; .quad f; .section .init_array.5,"aw",@init_array; .quad f
.section .note.x,"a",@note; .word 1; .section .note.y; .word 1; .section .note.z,"",@note
.section .rodata; .byte 1; .section .rodata.str,"a"; .byte 1; .section .tbss,"awT",@nobits; t: .zero 4; .section .tdata; u: .word 1
.section .text.hot; nop; .section .bss.x; .zero 1; .section .data.y; .byte 1; .section .debug_x; .byte 1; .section .comment; .byte 1
.section "name with, blanks","a"; .byte 1
.section .eh_frame,"a",@progbits; .word 0
.data; .byte 1; .previous; nop; .previous; .byte 2
.pushsection .data; .byte 1; .pushsection .rodata; .byte 2; .popsection; .byte 3; .popsection; nop
.popsection
.data 1; .byte 1; .data 0; .byte 2; .data; .byte 3; .subsection 2; .byte 4; .text 1; nop; .text 2; ret
.data; .subsection 1; .byte 1; .previous; .byte 2
1: b 1b; b 1f; 1: b 1b; 2: b 2f; 2: nop
b 1f
b 1b
1: nop; .quad 1b, 1b - 1b; 10: b 10b
.L1: b .L1; .Lx: .quad .L1, .Lx + 4; .data; .quad .Lx
b b; b: bl x0
"quoted name": b "quoted name"; .globl "a b"; "a b":
.quad a@b
.quad a$b; a$b: _x: a.b:
a.b.c = 1; .byte a.b.c
.byte 1 + 2 * 3, (1 + 2) * 3, 7 / 2, -7 / 2, 7 % 3, 1 << 4, 256 >> 4, 5 & 3, 5 | 3, 5 ^ 3, ~0 & 15, !0, !5, 5 ! 3
.byte 1 == 1, 1 != 1, 1 < 2, 2 > 3, 1 <= 1, 1 >= 2, 1 && 2, 0 || 0, 1 <> 2
.byte 1 + 2 << 3, 1 | 2 == 3, 2 + 3 & 1, 10 - 2 - 3
.byte -(-3), - -3, +3, --3
.quad 0x8000000000000000 / 2, -1 >> 60, 1 << 63
.byte 08
.byte 1 2
.byte 1,
.byte (1
.float 1.0, -2.5, 1e10, 0.1, 1e-40; .double 1.0, 0.1, 1e300, -0.0; .single 3; .hword 1
.float16 1.0, 0.1
.double nan, inf, -inf
.float 0x1p3
.double 0f1.5, 0d2.5
.uleb128 0, 127, 128, 300, 0xffffffffffffffff; .sleb128 0, 63, 64, -1, -64, -65, 1000000
.uleb128 b - a; a: .zero 200; b: .byte 1; .align 2; .word . - a
.data; a: .uleb128 c - b; b: .zero 127; c: .uleb128 c - a; .word c - a
.uleb128 undef
.if 1; .byte 1; .else; .byte 2; .endif; .if 0; .byte 3; .elseif 1; .byte 4; .else; .byte 5; .endif
.if 0; junk !!; .if 1; .endif; .else; .byte 1; .endif
.if 1; .byte 1
.else
.endif
.if x; .endif
.if 1; .else; .else; .endif
.ifdef a; .byte 1; .else; .byte 2; .endif; a: .ifdef a; .byte 3; .endif; .ifndef b; .byte 4; .endif; .ifnotdef a; .byte 5; .endif
.word u; .ifdef u; .byte 1; .else; .byte 2; .endif
.ifb; .byte 1; .endif; .ifb x; .byte 2; .endif; .ifnb x; .byte 3; .endif
.ifc a,a; .byte 1; .endif; .ifc a, b; .byte 2; .endif; .ifnc a,b; .byte 3; .endif; .ifc "a b","a b"; .byte 4; .endif
.ifeqs "a","a"; .byte 1; .endif; .ifnes "a","a"; .byte 2; .endif
.ifeq 0; .byte 1; .endif; .ifne 1; .byte 2; .endif; .ifgt 1; .byte 3; .endif; .ifge 0; .byte 4; .endif; .iflt 0; .byte 5; .endif; .ifle 0; .byte 6; .endif
.rept 3; .byte 1; .endr; .rept 0; .byte 2; .endr; .rept 2; .rept 2; .byte 3; .endr; .byte 4; .endr
.rept 2; .byte 1
.rept -1; .byte 1; .endr
.irp x, 1, 2, 3; .byte \x; .endr; .irp r,x0,x1; mov \r, #0; .endr; .irpc c, 123; .byte \c; .endr
.irp x; .byte 1\x; .endr
.irp x, a, b; \x\(): .quad \x; .endr
.endr
.endm
.error "stop"
.err
.warning "careful"
.print "text"
.ident "x"; .ident "yy"
.file "a.c"; .file "b.c"; nop
.arch armv8-a; .arch armv8.2-a+crypto; .cpu cortex-a72; .arch_extension crc; .arch_extension nocrc; .arch armv8-a+nosimd
.arch wrong
.cpu wrong
.arch_extension wrong
.tlsdesccall x; blr x1
.end; junk
.nosuch 1
.weakref a, b; bl a
.weakref a, b; bl a; bl b
.req x
r .req x5; mov r, #1; ldr r, [r]; .unreq r
v .req v3; w0 .req x1
val .req w3; add val, val, #1; vec .req v2.4s; add vec, vec, vec; q9x .req q9; ldr q9x, [x0]
foo .req bar
.unreq zz
ldr x0, =5; ldr w0, =5; ldr x1, =0x123456789; ldr x2, =sym; ldr x3, =sym+8; ldr x4, =sym; ldr w5, =sym; ldr x0, =-1
ldr x0, =0x123456789; .ltorg; nop; ldr x0, =0x123456789; .pool; ret
ldr s0, =1; ldr d0, =0x3ff0000000000000; ldr q0, =0x0123456789abcdef0123456789abcdef; ldr x1, =1; ldr x3, =1 << 20
ldr w0, =0x100000000
ldr x0, =1f; 1: nop; ldrsw x0, =123456789
.ltorg
mov x0, #:abs_g0:sym; movz x0, #:abs_g3:sym; movk x0, #:abs_g2_nc:sym; movk x0, :abs_g1_nc:sym+4; movz x0, #:abs_g0_nc:sym; movn x0, #:abs_g0_s:sym; movz x0, #:abs_g1_s:sym
movk x0, #:abs_g0:sym
movz w0, #:abs_g2:sym
movz x0, #:prel_g0:sym; movk x0, #:prel_g1_nc:sym; movz x0, #:prel_g3:sym
adrp x0, :got:sym; ldr x0, [x0, #:got_lo12:sym]; ldr x0, [x0, :gotpage_lo15:sym]; adrp x0, :pg_hi21:sym; adrp x0, :pg_hi21_nc:sym; ldr x0, :got:sym
adrp x0, :gottprel:t; ldr x0, [x0, :gottprel_lo12:t]; ldr x0, :gottprel:t; add x0, x0, #:tprel_hi12:t; add x0, x0, #:tprel_lo12_nc:t, lsl #0; add x0, x0, :tprel_lo12:t
add x0, x1, #:tprel_hi12:t, lsl #12; ldr x0, [x1, #:tprel_lo12:t]; ldrb w0, [x1, #:tprel_lo12_nc:t]; movz x0, #:tprel_g1:t; movk x0, #:tprel_g0_nc:t; movz x0, #:tprel_g2:t
adrp x0, :tlsdesc:t; ldr x1, [x0, #:tlsdesc_lo12:t]; add x0, x0, #:tlsdesc_lo12:t; .tlsdesccall t; blr x1; adr x0, :tlsdesc:t; ldr x0, :tlsdesc:t
adrp x0, :tlsgd:t; add x0, x0, :tlsgd_lo12:t; adr x0, :tlsgd:t; adrp x0, :tlsldm:t; add x0, x0, :tlsldm_lo12_nc:t; adr x0, :tlsldm:t
add x0, x0, :dtprel_hi12:t; add x0, x0, :dtprel_lo12:t; add x0, x0, :dtprel_lo12_nc:t; movz x0, #:dtprel_g1:t; ldr w0, [x0, :dtprel_lo12:t]
add x0, x0, :lo12:sym; add x0, x0, #:lo12:sym+16; ldr x0, [x0, :lo12:sym]; ldrb w0, [x0, #:lo12:sym]; ldrh w0, [x0, :lo12:sym]; ldr w0, [x0, :lo12:sym]; ldr q0, [x0, :lo12:sym+16]; str s0, [x0, :lo12:sym]; prfm pldl1keep, [x0, :lo12:sym]
adds x0, x0, :lo12:sym
sub x0, x0, :lo12:sym
ldp x0, x1, [x0, :lo12:sym]
ldr x0, [x0, :lo12:sym]!
add x0, x0, :nosuch:sym
add x0, x0, sym
add x0, x0, #sym
add x0, x0, #b - a; a: nop; nop; b:
mov x0, #b - a; a: nop; nop; b: ldr x0, [x1, #b - a]
add x0, x0, #k; .set k, 4095
add x0, x0, #k; .set k, 4097
b sym; bl sym+4; b.ne sym; cbnz w0, sym; tbnz x0, #63, sym; adr x0, sym; adrp x0, sym+4096; ldr x0, sym; ldr q0, sym; prfm pldl1keep, sym; ldrsw x0, sym
b .; b . + 8; b . - 4; adr x0, .; cbz x0, . + 4; b.eq .-0
b a + 2; a: nop
.space 0x100000; b.eq a; .space 0x10; a:
b.eq a; .space 0x100000; a:
tbz x0, #1, a; .space 32768; a:
tbz x0, #64, a; a:
a: .space 0x100000; adr x0, a; ldr x0, a; cbz x0, a
adr x0, b; .org 0x200000; b:
.macro m; nop; .endm; m; M; m ; m
.macro m a, b; .byte \a, \b; .endm; m 1, 2; m 3 4; m a=5, b=6; m b=7, a=8; m b = 1, a = 2
.macro m a, b; .byte \a, \b; .endm; m 1, 2, 3
.macro m a, b; .byte \a, \b; .endm; m 1
.macro m a, b; .byte \a, \b; .endm; m a=1, 2
.macro m a=1, b=2; .byte \a, \b; .endm; m; m 3; m , 4; m b=5
.macro m a:req, b; .byte \a\b; .endm; m 1; m 2, 3
.macro m a:req; .byte \a; .endm; m
.macro m a:vararg; .byte \a; .endm; m 1, 2, 3; m 4
.macro m a, b:vararg; .byte \a; .ifnb \b; m \b; .endif; .endm; m 1, 2, 3
.macro m p; l\@: b l\@; \p\()x: .byte \@; .endm; m a; m b
.macro m r; ldr \r, [x1, #8]; mov w\r, #1; .endm; m x0
.macro m r; add x\r, x\r, #\r; .endm; m 1; m 2
.macro m a; .ascii "\a"; .endm; m "x y"; m xy; m "x, y"
.macro m a; .if \a; .byte \a; m \a-1; .endif; .endm; m 3
.macro m a; .if \a; .exitm; .endif; .byte 9; .endm; m 1; m 0
.macro outer; .macro inner x; .byte \x; .endm; .endm; outer; inner 5
.macro m; nop; .endm; .purgem m; m
.macro m; nop; .endm; .macro m; ret; .endm
.macro m; nop
.macro; .endm
.macro m a b; .byte \a, \b; .endm; m 1 2
.macro m, a, b; .byte \a, \b; .endm; m 1, 2
.macro m a; \a; .endm; m "add x0, x1, x2"
.macro m a; add x0, x0, \a; .endm; m #5; m x1; m (3+4)
.macro m a,b; add x0, x1, \a, \b; .endm; m x2, <lsl 3>
.macro m a,b; add x0, x1, \a, \b; .endm; m x2, lsl#3
.macro add2 d, s:vararg; add \d, \d, \s; .endm; add2 x0, x1, lsl #2
.macro nop; ret; .endm; nop
.macro m n; .rept \n; .byte \n; .endr; .irp i, 1, 2; .byte \i + \n; .endr; .endm; m 3
.macro m n; .set cnt, \n; .rept 2; .byte cnt; .set cnt, cnt + 1; .endr; .endm; m 1; m 4
.macro m a; .byte \unknown; .endm; m 1
.macro m a, a; .endm
.macro m a; .byte \a + 1; .endm; m 1 + 2; m (1 + 2); m 1+2
.macro m a, b; ldp \a, \b, [sp], #16; .endm; m x0, x1; m a=x2, b=x3
.macro m x; .long \x; .endm; m 1; .endm
f: .cfi_startproc; stp x29, x30, [sp, #-16]!; .cfi_def_cfa_offset 16; .cfi_offset 29, -16; .cfi_offset x30, -8; mov x29, sp; .cfi_def_cfa_register 29; ldp x29, x30, [sp], 16; .cfi_restore 29; .cfi_restore 30; .cfi_def_cfa 31, 0; ret; .cfi_endproc
f: .cfi_startproc; nop; .cfi_remember_state; .cfi_adjust_cfa_offset 32; nop; .cfi_restore_state; .cfi_rel_offset 19, 8; .cfi_undefined 20; .cfi_same_value 21; .cfi_register 22, 23; .cfi_escape 0x2e, 0x10; .cfi_window_save; .cfi_negate_ra_state; ret; .cfi_endproc
f: .cfi_startproc; .cfi_personality 0x9b, pers; .cfi_lsda 0x1b, .Ll; nop; .cfi_endproc; .Ll: .word 0; g: .cfi_startproc; ret; .cfi_endproc; h: .cfi_startproc simple; ret; .cfi_endproc
f: .cfi_startproc; .cfi_signal_frame; .cfi_return_column 16; nop; .cfi_endproc
f: .cfi_startproc; .cfi_offset d8, -16; .cfi_offset v9, -24; .cfi_offset 72, -8; .cfi_offset sp, -32; nop; .cfi_endproc
.cfi_sections .eh_frame, .debug_frame; f: .cfi_startproc; nop; .cfi_def_cfa_offset 16; .cfi_endproc
.cfi_sections .debug_frame; f: .cfi_startproc; nop; .cfi_endproc
f: .cfi_startproc; .zero 300; .cfi_def_cfa_offset 16; .zero 70000; .cfi_def_cfa_offset 0; .cfi_endproc
.cfi_startproc
.cfi_endproc
.cfi_def_cfa_offset 1
.cfi_startproc; .cfi_restore_state; .cfi_endproc
.section .text.a,"ax"; .cfi_startproc; nop; .cfi_endproc; .text; .cfi_startproc; nop; nop; .cfi_endproc
.cfi_startproc; .cfi_startproc
.variant_pcs f; bl f
# 5 "x.c"; nop
nop # x
nop // x; junk
nop /* a; b */; ret
lsl:x0
a:b:c: nop
add x0, x1, #'a'; mov w0, 'b'; .byte '\\', '''
.p2align 2; .bundle_align_mode 4
.sleb128 -128; .byte -129
.long 0x1ffffffff, -0x1ffffffff
.globl a, b, c; .hidden a, b; a: b: c:
.globl
.section
.type
.size x
`

// asmStricter are texts that the host's assembler takes, most of them with a
// warning, and gaston does not: what they would make is not what they say.
const asmStricter = `
.byte 0x, 1
.quad 0x1ffffffffffffffff
.align 65
.ascii "abc
.section .foo,"a",@wrong
/* a
.bss; nop
.byte 1 / 0
.quad 1 << 64
.comm a, 8, 3
.symver a, b@V
.altmacro
`

func TestAsmStricter(t *testing.T) {
	requireAssembler(t)
	for _, text := range strings.Split(strings.TrimSpace(asmStricter), "\n") {
		if src, err := newAsmSource("t.s", text+"\n", formatELF); err == nil {
			if out, _ := assembleObject(src, false); out != nil {
				t.Errorf("%s: taken", text)
			}
		}
		if diff := assembleBoth(t, "t.s", []byte(text+"\n")); strings.HasPrefix(diff, "as: ") {
			t.Errorf("%s: %s", text, diff)
		}
	}
}

func TestAsmSnippets(t *testing.T) {
	requireAssembler(t)
	for _, text := range strings.Split(asmSnippets, "\n") {
		if text == "" {
			continue
		}
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			src, bad := newAsmSource("t.s", text+"\n", formatELF)
			var got []byte
			messages := ""
			if bad == nil {
				got, messages = assembleObject(src, false)
			}
			diff := assembleBoth(t, "t.s", []byte(text+"\n"))
			if strings.HasPrefix(diff, "as: ") {
				if got != nil {
					t.Errorf("gaston takes this; %s", diff)
				}
			} else if diff != "" {
				t.Errorf("%s\n%s", diff, messages)
			}
		})
	}
}
