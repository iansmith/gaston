#define FOO bar
#define CAT(a,b) a##b
#define STR(a) #a
#define NEG(x) mov x0, #x; # x
#define IMM(x) mov x0, #4 + #x
#define OBJ #7
#define P(a) a##+
#define V(...) f(__VA_ARGS__)
	// don't FOO
	/* a
	b */ nop
	# a comment don't FOO
#not a directive FOO
  #  another FOO
# 12
mov w0, 'F
don't FOO
.ascii "FOO"
.ascii "unclosed FOO
FOO
CAT(x,1)  CAT(.L,x) CAT(+,x) CAT(x,+) CAT(.,FOO)
STR(a b) NEG(3) IMM(5) OBJ
P(x) V(1,2) V()
FOO$x x$FOO $FOO
ldr x0,[x1,#8]
#if 0
don't "x
#bogus
#else
FOO: b 1f ; 1: add x0,x0,#1
#endif
#ifdef __ASSEMBLER__
yes __ASSEMBLER__
#endif
x0.FOO v0.FOO .FOO 1.FOO FOO.x
1:	b	1b /* c */ nop
	.macro m a
	\a FOO\a \FOO
	.endm
	mov x0 , \
	 x1
#pragma foo FOO
#ident "x"
#line 77
FOO __LINE__
