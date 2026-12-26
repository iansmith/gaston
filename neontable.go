package main

// neontable.go: the intrinsics of <arm_neon.h>, <arm_fp16.h>, <arm_bf16.h> and
// <arm_acle.h>, a line for each family. The names, the types and what the
// functions do are those of Arm's "Arm C Language Extensions" and "Neon
// Intrinsics Reference". neon.go reads the lines when an intrinsic is used.
//
// A line has the fields: name | forms | element types | signature |
// instructions | feature.
//
// A family has a function for each form and each element type T:
//
//	D  on vectors of 64 bits, with the name as it is
//	Q  on vectors of 128 bits, with "q" behind the first part of the name
//	H  on vectors of 128 bits, with the name as it is
//	S  on scalars, with b, h, s or d for the size behind the first part
//	E  on scalars, with the name as it is
//
// "_$" goes to the end of a name without a "$"; "$" is T, and "$u", "$s", "$f",
// "$w", "$n" the types that the letters stand for below.
//
// The signature has the types of the result and the parameters:
//
//	T      what the form says: a vector of T, or T itself
//	W, N   the same with elements of twice, half the size: of T from a vector
//	       of 64 bits W is one of 128, and N the reverse
//	M      a vector of 128 bits of such halves
//	L, Z   as long as T, with elements of twice, a quarter of the size
//	D, Q   vectors of 64 and 128 bits of T, in every form
//	e, eW  T itself, the type of twice the size
//	B      as long as T, of bf16
//	u s f i  in front of one of these: with unsigned, signed or floating
//	       elements; i is unsigned for a polynomial and else as T
//	T2     a structure of two of them, as D2, Q4
//	p, cp  a pointer to T, to const T
//	=u32   the type named
//	-      void
//	l lD lQ   the number of an element: of T, D, Q; "lD/2" of a pair of them
//	< >    a shift to the left (from 0) or to the right (from 1) by at most the
//	       bits of T; ">n" by at most half of them, "<=" from 0 to all of them
//	0:7    a constant between the two
//
// In the instructions a number is an operand, 0 the result, and it is written
// as its type says, "v1.4s", "s1" or "d1"; an integer goes to a vector
// register. A type behind ":" replaces that, "1:16b" or "1:x" for a general
// register, "b" stands for the bytes of the vector and "<" for its lower half.
// "1+2" is the third register of the structure 1. "[3]" behind an operand is
// the element whose number is the constant argument 3, "[#0]" a fixed one.
// "%3" is the constant 3 as an operand, "%3*" the same in bytes. "[1]" alone is
// the memory at pointer 1, "{1}" a list of registers, and t, t2, t3 are free
// registers with the type T. "?" is s or u, for signed or unsigned T, "=1"
// says that operand 1 is the result, not v0, and "=x" that x0 is.
//
// Where a product has two NaNs, the order of the operands is the one of gcc 13;
// vmaxh_f16 and vminh_f16 are the instructions that it has for them.
//
// Element types: see neonTypeLists. A family needs the feature given and, for
// f16, fp16 as well, except with the feature "-".
const neonTable = `
vadd | DQ | i | T T T | add 0 1 2
vadd | S | i64 | T T T | add 0 1 2
vadd | DQ | F | T T T | fadd 0 1 2
vadd | S | f16 | T T T | fadd 0 1 2
vadd | DQ | p | T T T | eor 0b 1b 2b
vaddq | E | p128 | T T T | eor 0:16b 1:16b 2:16b
vsub | DQ | i | T T T | sub 0 1 2
vsub | S | i64 | T T T | sub 0 1 2
vsub | DQ | F | T T T | fsub 0 1 2
vsub | S | f16 | T T T | fsub 0 1 2
vmul | DQ | i3 | T T T | mul 0 1 2
vmul | DQ | F | T T T | fmul 0 1 2
vmul | S | f16 | T T T | fmul 0 1 2
vmul | DQ | p8 | T T T | pmul 0 1 2
vdiv | DQ | F | T T T | fdiv 0 1 2
vdiv | S | f16 | T T T | fdiv 0 1 2
vmulx | DQS | F | T T T | fmulx 0 1 2
vabs | DQ | s | T T | abs 0 1
vabs | S | s64 | T T | abs 0 1
vabs | DQ | F | T T | fabs 0 1
vabs | S | f16 | T T | fabs 0 1
vneg | DQ | s | T T | neg 0 1
vneg | S | s64 | T T | neg 0 1
vneg | DQ | F | T T | fneg 0 1
vneg | S | f16 | T T | fneg 0 1
vabd | DQ | i3 | T T T | ?abd 0 1 2
vabd | DQS | F | T T T | fabd 0 1 2
vmax | DQ | i3 | T T T | ?max 0 1 2
vmax | DQ | F | T T T | fmax 0 1 2
vmax | S | f16 | T T T | fmaxnm 0 1 2
vmin | DQ | i3 | T T T | ?min 0 1 2
vmin | DQ | F | T T T | fmin 0 1 2
vmin | S | f16 | T T T | fminnm 0 1 2
vmaxnm | DQ | F | T T T | fmaxnm 0 1 2
vmaxnm | S | f16 | T T T | fmaxnm 0 1 2
vminnm | DQ | F | T T T | fminnm 0 1 2
vminnm | S | f16 | T T T | fminnm 0 1 2
vhadd | DQ | i3 | T T T | ?hadd 0 1 2
vrhadd | DQ | i3 | T T T | ?rhadd 0 1 2
vhsub | DQ | i3 | T T T | ?hsub 0 1 2
vqadd | DQS | i | T T T | ?qadd 0 1 2
vqsub | DQS | i | T T T | ?qsub 0 1 2
vuqadd | DQS | s | T T uT | =1; suqadd 1 2
vsqadd | DQS | u | T T sT | =1; usqadd 1 2
vqabs | DQS | s | T T | sqabs 0 1
vqneg | DQS | s | T T | sqneg 0 1

vmla | DQ | i3 | T T T T | =1; mla 1 2 3
vmla | DQ | f | T T T T | fmul t 2 3; fadd 0 1 t
vmls | DQ | i3 | T T T T | =1; mls 1 2 3
vmls | DQ | f | T T T T | fmul t 2 3; fsub 0 1 t
vaba | DQ | i3 | T T T T | =1; ?aba 1 2 3
vfma | Q | F | T T T T | =1; fmla 1 2 3
vfma | D | f32 f16 | T T T T | =1; fmla 1 2 3
vfma | D | f64 | T T T T | fmadd 0 2 3 1
vfma | S | f16 | T T T T | fmadd 0 2 3 1
vfms | Q | F | T T T T | =1; fmls 1 2 3
vfms | D | f32 f16 | T T T T | =1; fmls 1 2 3
vfms | D | f64 | T T T T | fmsub 0 2 3 1
vfms | S | f16 | T T T T | fmsub 0 2 3 1

vmul_n | DQ | hs | T T e | mul 0 1 2[#0]
vmul_n | DQ | f16 | T T e | fmul 0 1 2[#0]
vmul_n | D | f64 | T T e | fmul 0 1 2[#0]
vmul_n | DQ | f32 | T T e | dup t 2[#0]; fmul 0 t 1
vmul_n | Q | f64 | T T e | dup t 2[#0]; fmul 0 t 1
vmul_lane | DQ | hs | T T D lD | mul 0 1 2[3]
vmul_laneq | DQ | hs | T T Q lQ | mul 0 1 2[3]
vmul_lane | DQ | f16 | T T D lD | fmul 0 1 2[3]
vmul_lane | DS | f64 | T T D lD | fmul 0 1 2[3]
vmul_lane | DQS | f32 | T T D lD | dup t 2[3]; fmul 0 t 1
vmul_lane | Q | f64 | T T D lD | dup t 2[3]; fmul 0 t 1
vmul_lane | S | f16 | T T D lD | fmul 0 1 2[3]
vmul_laneq | DQ | f16 | T T Q lQ | fmul 0 1 2[3]
vmul_laneq | D | f64 | T T Q lQ | fmul 0 1 2[3]
vmul_laneq | DQS | f32 | T T Q lQ | dup t 2[3]; fmul 0 t 1
vmul_laneq | QS | f64 | T T Q lQ | dup t 2[3]; fmul 0 t 1
vmul_laneq | S | f16 | T T Q lQ | fmul 0 1 2[3]
vmulx_n | DQ | f16 | T T e | fmulx 0 1 2[#0]
vmulx_lane | DQS | F | T T D lD | fmulx 0 1 2[3]
vmulx_laneq | DQS | F | T T Q lQ | fmulx 0 1 2[3]
vmla_n | DQ | hs | T T T e | =1; mla 1 2 3[#0]
vmla_lane | DQ | hs | T T T D lD | =1; mla 1 2 3[4]
vmla_laneq | DQ | hs | T T T Q lQ | =1; mla 1 2 3[4]
vmls_n | DQ | hs | T T T e | =1; mls 1 2 3[#0]
vmls_lane | DQ | hs | T T T D lD | =1; mls 1 2 3[4]
vmls_laneq | DQ | hs | T T T Q lQ | =1; mls 1 2 3[4]
vmla_n | DQ | f32 | T T T e | fmul t 2 3[#0]; fadd 0 1 t
vmla_lane | DQ | f32 | T T T D lD | fmul t 2 3[4]; fadd 0 1 t
vmla_laneq | DQ | f32 | T T T Q lQ | fmul t 2 3[4]; fadd 0 1 t
vmls_n | DQ | f32 | T T T e | fmul t 2 3[#0]; fsub 0 1 t
vmls_lane | DQ | f32 | T T T D lD | fmul t 2 3[4]; fsub 0 1 t
vmls_laneq | DQ | f32 | T T T Q lQ | fmul t 2 3[4]; fsub 0 1 t
vfma_n | DQ | f16 f32 | T T T e | =1; fmla 1 2 3[#0]
vfma_n | Q | f64 | T T T e | =1; fmla 1 2 3[#0]
vfma_n | D | f64 | T T T e | fmadd 0 3 2 1
vfma_lane | DQS | F | T T T D lD | =1; fmla 1 2 3[4]
vfma_laneq | DQS | f16 f32 | T T T Q lQ | =1; fmla 1 2 3[4]
vfma_laneq | QS | f64 | T T T Q lQ | =1; fmla 1 2 3[4]
vfma_laneq | D | f64 | T T T Q lQ | dup t 3[4]; fmadd 0 t 2 1
vfms_n | DQ | f16 f32 | T T T e | =1; fmls 1 2 3[#0]
vfms_n | Q | f64 | T T T e | =1; fmls 1 2 3[#0]
vfms_n | D | f64 | T T T e | fneg t 2; fmadd 0 3 t 1
vfms_lane | DQS | F | T T T D lD | =1; fmls 1 2 3[4]
vfms_laneq | DQS | f16 f32 | T T T Q lQ | =1; fmls 1 2 3[4]
vfms_laneq | QS | f64 | T T T Q lQ | =1; fmls 1 2 3[4]
vfms_laneq | D | f64 | T T T Q lQ | dup t 3[4]; fneg t2 2; fmadd 0 t t2 1

vaddl | D | i3 | W T T | ?addl 0 1 2
vaddl_high | H | i3 | W T T | ?addl2 0 1 2
vaddw | D | i3 | W W T | ?addw 0 1 2
vaddw_high | H | i3 | W W T | ?addw2 0 1 2
vsubl | D | i3 | W T T | ?subl 0 1 2
vsubl_high | H | i3 | W T T | ?subl2 0 1 2
vsubw | D | i3 | W W T | ?subw 0 1 2
vsubw_high | H | i3 | W W T | ?subw2 0 1 2
vabdl | D | i3 | W T T | ?abdl 0 1 2
vabdl_high | H | i3 | W T T | ?abdl2 0 1 2
vabal | D | i3 | W W T T | =1; ?abal 1 2 3
vabal_high | H | i3 | W W T T | =1; ?abal2 1 2 3
vmull | D | i3 | W T T | ?mull 0 1 2
vmull | D | p8 | W T T | pmull 0 1 2
vmull | E | p64 | =p128 T T | pmull 0:1q 1:1d 2:1d | aes
vmull_high | H | i3 | W T T | ?mull2 0 1 2
vmull_high | H | p8 | W T T | pmull2 0 1 2
vmull_high | H | p64 | =p128 T T | pmull2 0:1q 1 2 | aes
vmull_n | D | hs | W T e | ?mull 0 1 2[#0]
vmull_lane | D | hs | W T D lD | ?mull 0 1 2[3]
vmull_laneq | D | hs | W T Q lQ | ?mull 0 1 2[3]
vmull_high_n | H | hs | W T e | ?mull2 0 1 2[#0]
vmull_high_lane | H | hs | W T D lD | ?mull2 0 1 2[3]
vmull_high_laneq | H | hs | W T Q lQ | ?mull2 0 1 2[3]
vmlal | D | i3 | W W T T | =1; ?mlal 1 2 3
vmlal_high | H | i3 | W W T T | =1; ?mlal2 1 2 3
vmlal_n | D | hs | W W T e | =1; ?mlal 1 2 3[#0]
vmlal_lane | D | hs | W W T D lD | =1; ?mlal 1 2 3[4]
vmlal_laneq | D | hs | W W T Q lQ | =1; ?mlal 1 2 3[4]
vmlal_high_n | H | hs | W W T e | =1; ?mlal2 1 2 3[#0]
vmlal_high_lane | H | hs | W W T D lD | =1; ?mlal2 1 2 3[4]
vmlal_high_laneq | H | hs | W W T Q lQ | =1; ?mlal2 1 2 3[4]
vmlsl | D | i3 | W W T T | =1; ?mlsl 1 2 3
vmlsl_high | H | i3 | W W T T | =1; ?mlsl2 1 2 3
vmlsl_n | D | hs | W W T e | =1; ?mlsl 1 2 3[#0]
vmlsl_lane | D | hs | W W T D lD | =1; ?mlsl 1 2 3[4]
vmlsl_laneq | D | hs | W W T Q lQ | =1; ?mlsl 1 2 3[4]
vmlsl_high_n | H | hs | W W T e | =1; ?mlsl2 1 2 3[#0]
vmlsl_high_lane | H | hs | W W T D lD | =1; ?mlsl2 1 2 3[4]
vmlsl_high_laneq | H | hs | W W T Q lQ | =1; ?mlsl2 1 2 3[4]
vqdmull | DS | s16 s32 | W T T | sqdmull 0 1 2
vqdmull_high | H | s16 s32 | W T T | sqdmull2 0 1 2
vqdmull_n | D | s16 s32 | W T e | sqdmull 0 1 2[#0]
vqdmull_lane | DS | s16 s32 | W T D lD | sqdmull 0 1 2[3]
vqdmull_laneq | DS | s16 s32 | W T Q lQ | sqdmull 0 1 2[3]
vqdmull_high_n | H | s16 s32 | W T e | sqdmull2 0 1 2[#0]
vqdmull_high_lane | H | s16 s32 | W T D lD | sqdmull2 0 1 2[3]
vqdmull_high_laneq | H | s16 s32 | W T Q lQ | sqdmull2 0 1 2[3]
vqdmlal | DS | s16 s32 | W W T T | =1; sqdmlal 1 2 3
vqdmlal_high | H | s16 s32 | W W T T | =1; sqdmlal2 1 2 3
vqdmlal_n | D | s16 s32 | W W T e | =1; sqdmlal 1 2 3[#0]
vqdmlal_lane | DS | s16 s32 | W W T D lD | =1; sqdmlal 1 2 3[4]
vqdmlal_laneq | DS | s16 s32 | W W T Q lQ | =1; sqdmlal 1 2 3[4]
vqdmlal_high_n | H | s16 s32 | W W T e | =1; sqdmlal2 1 2 3[#0]
vqdmlal_high_lane | H | s16 s32 | W W T D lD | =1; sqdmlal2 1 2 3[4]
vqdmlal_high_laneq | H | s16 s32 | W W T Q lQ | =1; sqdmlal2 1 2 3[4]
vqdmlsl | DS | s16 s32 | W W T T | =1; sqdmlsl 1 2 3
vqdmlsl_high | H | s16 s32 | W W T T | =1; sqdmlsl2 1 2 3
vqdmlsl_n | D | s16 s32 | W W T e | =1; sqdmlsl 1 2 3[#0]
vqdmlsl_lane | DS | s16 s32 | W W T D lD | =1; sqdmlsl 1 2 3[4]
vqdmlsl_laneq | DS | s16 s32 | W W T Q lQ | =1; sqdmlsl 1 2 3[4]
vqdmlsl_high_n | H | s16 s32 | W W T e | =1; sqdmlsl2 1 2 3[#0]
vqdmlsl_high_lane | H | s16 s32 | W W T D lD | =1; sqdmlsl2 1 2 3[4]
vqdmlsl_high_laneq | H | s16 s32 | W W T Q lQ | =1; sqdmlsl2 1 2 3[4]
vqdmulh | DQS | s16 s32 | T T T | sqdmulh 0 1 2
vqdmulh_n | DQ | s16 s32 | T T e | sqdmulh 0 1 2[#0]
vqdmulh_lane | DQS | s16 s32 | T T D lD | sqdmulh 0 1 2[3]
vqdmulh_laneq | DQS | s16 s32 | T T Q lQ | sqdmulh 0 1 2[3]
vqrdmulh | DQS | s16 s32 | T T T | sqrdmulh 0 1 2
vqrdmulh_n | DQ | s16 s32 | T T e | sqrdmulh 0 1 2[#0]
vqrdmulh_lane | DQS | s16 s32 | T T D lD | sqrdmulh 0 1 2[3]
vqrdmulh_laneq | DQS | s16 s32 | T T Q lQ | sqrdmulh 0 1 2[3]
vqrdmlah | DQS | s16 s32 | T T T T | =1; sqrdmlah 1 2 3 | rdma
vqrdmlah_lane | DQS | s16 s32 | T T T D lD | =1; sqrdmlah 1 2 3[4] | rdma
vqrdmlah_laneq | DQS | s16 s32 | T T T Q lQ | =1; sqrdmlah 1 2 3[4] | rdma
vqrdmlsh | DQS | s16 s32 | T T T T | =1; sqrdmlsh 1 2 3 | rdma
vqrdmlsh_lane | DQS | s16 s32 | T T T D lD | =1; sqrdmlsh 1 2 3[4] | rdma
vqrdmlsh_laneq | DQS | s16 s32 | T T T Q lQ | =1; sqrdmlsh 1 2 3[4] | rdma

vaddhn | H | iw | N T T | addhn 0 1 2
vaddhn_high | H | iw | M N T T | addhn2 0 2 3
vraddhn | H | iw | N T T | raddhn 0 1 2
vraddhn_high | H | iw | M N T T | raddhn2 0 2 3
vsubhn | H | iw | N T T | subhn 0 1 2
vsubhn_high | H | iw | M N T T | subhn2 0 2 3
vrsubhn | H | iw | N T T | rsubhn 0 1 2
vrsubhn_high | H | iw | M N T T | rsubhn2 0 2 3
vmovn | H | iw | N T | xtn 0 1
vmovn_high | H | iw | M N T | xtn2 0 2
vqmovn | HS | iw | N T | ?qxtn 0 1
vqmovn_high | H | iw | M N T | ?qxtn2 0 2
vqmovun | HS | s16 s32 s64 | uN T | sqxtun 0 1
vqmovun_high | H | s16 s32 s64 | uM uN T | sqxtun2 0 2
vmovl | D | i3 | W T | ?shll 0 1 #0
vmovl_high | H | i3 | W T | ?shll2 0 1 #0

vpadd | D | i3 | T T T | addp 0 1 2
vpadd | Q | i | T T T | addp 0 1 2
vpadd | D | f32 f16 | T T T | faddp 0 1 2
vpadd | Q | F | T T T | faddp 0 1 2
vpaddd | E | i64 | T Q | addp 0 1
vpaddd | E | f64 | T Q | faddp 0 1
vpadds | E | f32 | T D | faddp 0 1
vpmax | DQ | i3 | T T T | ?maxp 0 1 2
vpmax | D | f32 f16 | T T T | fmaxp 0 1 2
vpmax | Q | F | T T T | fmaxp 0 1 2
vpmaxqd | E | f64 | T Q | fmaxp 0 1
vpmaxs | E | f32 | T D | fmaxp 0 1
vpmin | DQ | i3 | T T T | ?minp 0 1 2
vpmin | D | f32 f16 | T T T | fminp 0 1 2
vpmin | Q | F | T T T | fminp 0 1 2
vpminqd | E | f64 | T Q | fminp 0 1
vpmins | E | f32 | T D | fminp 0 1
vpmaxnm | D | f32 f16 | T T T | fmaxnmp 0 1 2
vpmaxnm | Q | F | T T T | fmaxnmp 0 1 2
vpmaxnmqd | E | f64 | T Q | fmaxnmp 0 1
vpmaxnms | E | f32 | T D | fmaxnmp 0 1
vpminnm | D | f32 f16 | T T T | fminnmp 0 1 2
vpminnm | Q | F | T T T | fminnmp 0 1 2
vpminnmqd | E | f64 | T Q | fminnmp 0 1
vpminnms | E | f32 | T D | fminnmp 0 1
vpaddl | DQ | i3 | L T | ?addlp 0 1
vpadal | DQ | i3 | L L T | =1; ?adalp 1 2
vaddv | D | s8 s16 u8 u16 | e T | addv 0 1
vaddv | D | s32 u32 | e T | addp 0:2s 1 1
vaddv | Q | i3 | e T | addv 0 1
vaddv | Q | i64 | e T | addp 0 1
vaddv | D | f32 | e T | faddp 0 1
vaddv | Q | f32 | e T | faddp t 1 1; faddp 0 t:2s
vaddv | Q | f64 | e T | faddp 0 1
vaddlv | D | s8 s16 u8 u16 | eW T | ?addlv 0 1
vaddlv | D | s32 u32 | eW T | ?addlp 0:1d 1
vaddlv | Q | i3 | eW T | ?addlv 0 1
vmaxv | D | s8 s16 u8 u16 | e T | ?maxv 0 1
vmaxv | D | s32 u32 | e T | ?maxp 0:2s 1 1
vmaxv | Q | i3 | e T | ?maxv 0 1
vmaxv | D | f32 | e T | fmaxp 0 1
vmaxv | Q | f32 | e T | fmaxv 0 1
vmaxv | Q | f64 | e T | fmaxp 0 1
vmaxv | DQ | f16 | e T | fmaxv 0 1
vminv | D | s8 s16 u8 u16 | e T | ?minv 0 1
vminv | D | s32 u32 | e T | ?minp 0:2s 1 1
vminv | Q | i3 | e T | ?minv 0 1
vminv | D | f32 | e T | fminp 0 1
vminv | Q | f32 | e T | fminv 0 1
vminv | Q | f64 | e T | fminp 0 1
vminv | DQ | f16 | e T | fminv 0 1
vmaxnmv | D | f32 | e T | fmaxnmp 0 1
vmaxnmv | Q | f32 | e T | fmaxnmv 0 1
vmaxnmv | Q | f64 | e T | fmaxnmp 0 1
vmaxnmv | DQ | f16 | e T | fmaxnmv 0 1
vminnmv | D | f32 | e T | fminnmp 0 1
vminnmv | Q | f32 | e T | fminnmv 0 1
vminnmv | Q | f64 | e T | fminnmp 0 1
vminnmv | DQ | f16 | e T | fminnmv 0 1

vand | DQ | i | T T T | and 0b 1b 2b
vorr | DQ | i | T T T | orr 0b 1b 2b
veor | DQ | i | T T T | eor 0b 1b 2b
vbic | DQ | i | T T T | bic 0b 1b 2b
vorn | DQ | i | T T T | orn 0b 1b 2b
vmvn | DQ | i3 p8 | T T | mvn 0b 1b
vbsl | DQ | all | T uT T T | =1; bsl 1b 2b 3b | -
veor3 | Q | i | T T T T | eor3 0b 1b 2b 3b | sha3
vbcax | Q | i | T T T T | bcax 0b 1b 2b 3b | sha3
vrax1 | Q | u64 | T T T | rax1 0 1 2 | sha3
vxar | Q | u64 | T T T 0:63 | xar 0 1 2 %3 | sha3
vcls | DQ | i3 | sT T | cls 0 1
vclz | DQ | i3 | T T | clz 0 1
vcnt | DQ | p8 s8 u8 | T T | cnt 0 1
vrbit | DQ | p8 s8 u8 | T T | rbit 0 1

vceq | DQ | i p8 p64 | uT T T | cmeq 0 1 2
vceq | S | i64 | uT T T | cmeq 0 1 2
vceq | DQS | F | uT T T | fcmeq 0 1 2
vceqz | DQ | i p8 p64 | uT T | cmeq 0 1 #0
vceqz | S | i64 | uT T | cmeq 0 1 #0
vceqz | DQS | F | uT T | fcmeq 0 1 #0.0
vcgt | DQ | s | uT T T | cmgt 0 1 2
vcgt | DQ | u | uT T T | cmhi 0 1 2
vcgt | S | s64 | uT T T | cmgt 0 1 2
vcgt | S | u64 | uT T T | cmhi 0 1 2
vcgt | DQS | F | uT T T | fcmgt 0 1 2
vcge | DQ | s | uT T T | cmge 0 1 2
vcge | DQ | u | uT T T | cmhs 0 1 2
vcge | S | s64 | uT T T | cmge 0 1 2
vcge | S | u64 | uT T T | cmhs 0 1 2
vcge | DQS | F | uT T T | fcmge 0 1 2
vclt | DQ | s | uT T T | cmgt 0 2 1
vclt | DQ | u | uT T T | cmhi 0 2 1
vclt | S | s64 | uT T T | cmgt 0 2 1
vclt | S | u64 | uT T T | cmhi 0 2 1
vclt | DQS | F | uT T T | fcmgt 0 2 1
vcle | DQ | s | uT T T | cmge 0 2 1
vcle | DQ | u | uT T T | cmhs 0 2 1
vcle | S | s64 | uT T T | cmge 0 2 1
vcle | S | u64 | uT T T | cmhs 0 2 1
vcle | DQS | F | uT T T | fcmge 0 2 1
vcgtz | DQ | s | uT T | cmgt 0 1 #0
vcgtz | S | s64 | uT T | cmgt 0 1 #0
vcgtz | DQS | F | uT T | fcmgt 0 1 #0.0
vcgez | DQ | s | uT T | cmge 0 1 #0
vcgez | S | s64 | uT T | cmge 0 1 #0
vcgez | DQS | F | uT T | fcmge 0 1 #0.0
vcltz | DQ | s | uT T | cmlt 0 1 #0
vcltz | S | s64 | uT T | cmlt 0 1 #0
vcltz | DQS | F | uT T | fcmlt 0 1 #0.0
vclez | DQ | s | uT T | cmle 0 1 #0
vclez | S | s64 | uT T | cmle 0 1 #0
vclez | DQS | F | uT T | fcmle 0 1 #0.0
vcagt | DQS | F | uT T T | facgt 0 1 2
vcage | DQS | F | uT T T | facge 0 1 2
vcalt | DQS | F | uT T T | facgt 0 2 1
vcale | DQS | F | uT T T | facge 0 2 1
vtst | DQ | i p | uT T T | cmtst 0 1 2
vtst | S | i64 | uT T T | cmtst 0 1 2

vshl | DQ | i | T T sT | ?shl 0 1 2
vshl | S | i64 | T T sT | ?shl 0 1 2
vrshl | DQ | i | T T sT | ?rshl 0 1 2
vrshl | S | i64 | T T sT | ?rshl 0 1 2
vqshl | DQS | i | T T sT | ?qshl 0 1 2
vqrshl | DQS | i | T T sT | ?qrshl 0 1 2
vshl_n | DQ | i | T T < | shl 0 1 %2
vshl_n | S | i64 | T T < | shl 0 1 %2
vshr_n | DQ | i | T T > | ?shr 0 1 %2
vshr_n | S | i64 | T T > | ?shr 0 1 %2
vrshr_n | DQ | i | T T > | ?rshr 0 1 %2
vrshr_n | S | i64 | T T > | ?rshr 0 1 %2
vsra_n | DQ | i | T T T > | =1; ?sra 1 2 %3
vsra_n | S | i64 | T T T > | =1; ?sra 1 2 %3
vrsra_n | DQ | i | T T T > | =1; ?rsra 1 2 %3
vrsra_n | S | i64 | T T T > | =1; ?rsra 1 2 %3
vsli_n | DQ | i p | T T T < | =1; sli 1 2 %3
vsli_n | S | i64 | T T T < | =1; sli 1 2 %3
vsri_n | DQ | i p | T T T > | =1; sri 1 2 %3
vsri_n | S | i64 | T T T > | =1; sri 1 2 %3
vqshl_n | DQS | i | T T < | ?qshl 0 1 %2
vqshlu_n | DQ | s | uT T < | sqshlu 0 1 %2
vqshlu_n | S | s8 s16 s32 | T T < | sqshlu 0 1 %2
vqshlu_n | S | s64 | uT T < | sqshlu 0 1 %2
vshll_n | D | i3 | W T <= | ?shll 0 1 %2
vshll_high_n | H | i3 | W T <= | ?shll2 0 1 %2
vshrn_n | H | iw | N T >n | shrn 0 1 %2
vshrn_high_n | H | iw | M N T >n | shrn2 0 2 %3
vrshrn_n | H | iw | N T >n | rshrn 0 1 %2
vrshrn_high_n | H | iw | M N T >n | rshrn2 0 2 %3
vqshrn_n | HS | iw | N T >n | ?qshrn 0 1 %2
vqshrn_high_n | H | iw | M N T >n | ?qshrn2 0 2 %3
vqrshrn_n | HS | iw | N T >n | ?qrshrn 0 1 %2
vqrshrn_high_n | H | iw | M N T >n | ?qrshrn2 0 2 %3
vqshrun_n | H | s16 s32 s64 | uN T >n | sqshrun 0 1 %2
vqshrun_n | S | s16 s32 s64 | N T >n | sqshrun 0 1 %2
vqshrun_high_n | H | s16 s32 s64 | uM uN T >n | sqshrun2 0 2 %3
vqrshrun_n | H | s16 s32 s64 | uN T >n | sqrshrun 0 1 %2
vqrshrun_n | S | s16 s32 s64 | N T >n | sqrshrun 0 1 %2
vqrshrun_high_n | H | s16 s32 s64 | uM uN T >n | sqrshrun2 0 2 %3

vcvt_$_$f | DQS | is4 | T fT | fcvtz? 0 1
vcvt_$_$f | DQS | hh | T fT | fcvtz? 0 1 | fp16
vcvt_$f_$ | DQS | is4 | fT T | ?cvtf 0 1
vcvt_$f_$ | DQS | hh | fT T | ?cvtf 0 1 | fp16
vcvt_n_$_$f | DQS | is4 | T fT > | fcvtz? 0 1 %2
vcvt_n_$_$f | DQS | hh | T fT > | fcvtz? 0 1 %2 | fp16
vcvt_n_$f_$ | DQS | is4 | fT T > | ?cvtf 0 1 %2
vcvt_n_$f_$ | DQS | hh | fT T > | ?cvtf 0 1 %2 | fp16
vcvta_$_$f | DQS | is4 | T fT | fcvta? 0 1
vcvta_$_$f | DQS | hh | T fT | fcvta? 0 1 | fp16
vcvtm_$_$f | DQS | is4 | T fT | fcvtm? 0 1
vcvtm_$_$f | DQS | hh | T fT | fcvtm? 0 1 | fp16
vcvtn_$_$f | DQS | is4 | T fT | fcvtn? 0 1
vcvtn_$_$f | DQS | hh | T fT | fcvtn? 0 1 | fp16
vcvtp_$_$f | DQS | is4 | T fT | fcvtp? 0 1
vcvtp_$_$f | DQS | hh | T fT | fcvtp? 0 1 | fp16
vcvth_$_f16 | E | s32 u32 | T =f16 | =x; fcvtz? 0:w 1 | fp16
vcvth_$_f16 | E | i64 | T =f16 | =x; fcvtz? 0:x 1 | fp16
vcvtah_$_f16 | E | s32 u32 | T =f16 | =x; fcvta? 0:w 1 | fp16
vcvtah_$_f16 | E | i64 | T =f16 | =x; fcvta? 0:x 1 | fp16
vcvtmh_$_f16 | E | s32 u32 | T =f16 | =x; fcvtm? 0:w 1 | fp16
vcvtmh_$_f16 | E | i64 | T =f16 | =x; fcvtm? 0:x 1 | fp16
vcvtnh_$_f16 | E | s32 u32 | T =f16 | =x; fcvtn? 0:w 1 | fp16
vcvtnh_$_f16 | E | i64 | T =f16 | =x; fcvtn? 0:x 1 | fp16
vcvtph_$_f16 | E | s32 u32 | T =f16 | =x; fcvtp? 0:w 1 | fp16
vcvtph_$_f16 | E | i64 | T =f16 | =x; fcvtp? 0:x 1 | fp16
vcvth_f16_$ | E | s32 u32 | =f16 T | ?cvtf 0 1:w | fp16
vcvth_f16_$ | E | i64 | =f16 T | ?cvtf 0 1:x | fp16
vcvth_n_$_f16 | E | s32 u32 | T =f16 1:16 | =x; fcvtz? 0:w 1 %2 | fp16
vcvth_n_$_f16 | E | i64 | T =f16 1:16 | =x; fcvtz? 0:x 1 %2 | fp16
vcvth_n_f16_$ | E | s32 u32 | =f16 T 1:16 | ?cvtf 0 1:w %2 | fp16
vcvth_n_f16_$ | E | i64 | =f16 T 1:16 | ?cvtf 0 1:x %2 | fp16
vcvt_$n_$ | H | f | N T | fcvtn 0 1
vcvt_high_$n_$ | H | f | M N T | fcvtn2 0 2
vcvt_$w_$ | D | f16 f32 | W T | fcvtl 0 1 | -
vcvt_high_$w_$ | H | f16 f32 | W T | fcvtl2 0 1 | -
vcvtx_$n_$ | H | f64 | N T | fcvtxn 0 1
vcvtx_high_$n_$ | H | f64 | M N T | fcvtxn2 0 2
vcvtxd_$n_$ | E | f64 | N T | fcvtxn 0 1
vcvt_f32_bf16 | D | bf16 | =f32x4 T | shll 0 1 #16 | bf16
vcvtq_low_f32_bf16 | H | bf16 | =f32x4 T | shll 0 1< #16 | bf16
vcvtq_high_f32_bf16 | H | bf16 | =f32x4 T | shll2 0 1 #16 | bf16
vcvt_bf16_f32 | H | f32 | =bf16x4 T | bfcvtn 0 1 | bf16
vcvtq_low_bf16_f32 | H | f32 | =bf16x8 T | bfcvtn 0< 1 | bf16
vcvtq_high_bf16_f32 | H | f32 | =bf16x8 =bf16x8 T | =1; bfcvtn2 1 2 | bf16
vcvth_bf16_f32 | E | f32 | =bf16 T | bfcvt 0 1 | bf16
vcvtah_f32_bf16 | E | bf16 | =f32 T | shl 0:d 1:d #16 | bf16

vrnd | DQ | F | T T | frintz 0 1
vrnd | S | f16 | T T | frintz 0 1
vrnda | DQ | F | T T | frinta 0 1
vrnda | S | f16 | T T | frinta 0 1
vrndi | DQ | F | T T | frinti 0 1
vrndi | S | f16 | T T | frinti 0 1
vrndm | DQ | F | T T | frintm 0 1
vrndm | S | f16 | T T | frintm 0 1
vrndn | DQ | F | T T | frintn 0 1
vrndn | S | f16 f32 | T T | frintn 0 1
vrndp | DQ | F | T T | frintp 0 1
vrndp | S | f16 | T T | frintp 0 1
vrndx | DQ | F | T T | frintx 0 1
vrndx | S | f16 | T T | frintx 0 1
vrnd32x | DQ | f | T T | frint32x 0 1 | frintts
vrnd32z | DQ | f | T T | frint32z 0 1 | frintts
vrnd64x | DQ | f | T T | frint64x 0 1 | frintts
vrnd64z | DQ | f | T T | frint64z 0 1 | frintts
vsqrt | DQ | F | T T | fsqrt 0 1
vsqrt | S | f16 | T T | fsqrt 0 1
vrecpe | DQ | u32 | T T | urecpe 0 1
vrecpe | DQS | F | T T | frecpe 0 1
vrecps | DQS | F | T T T | frecps 0 1 2
vrecpx | S | F | T T | frecpx 0 1
vrsqrte | DQ | u32 | T T | ursqrte 0 1
vrsqrte | DQS | F | T T | frsqrte 0 1
vrsqrts | DQS | F | T T T | frsqrts 0 1 2

vdup_n | DQ | allb | T e | dup 0 1[#0] | -
vmov_n | DQ | all | T e | dup 0 1[#0] | -
vdup_lane | DQ | allb | T D lD | dup 0 1[2] | -
vdup_laneq | DQ | allb | T Q lQ | dup 0 1[2] | -
vdup_lane | S | allbs | T D lD | dup 0 1[2] | -
vdup_laneq | S | allbs | T Q lQ | dup 0 1[2] | -
vget_lane | DQ | allb | e T l | dup 0 1[2] | -
vset_lane | DQ | allb | T e T l | =2; mov 2[3] 1[#0] | -
vcopy_lane | DQ | allnh | T T l D lD | =1; mov 1[2] 3[4] | -
vcopy_laneq | DQ | allnh | T T l Q lQ | =1; mov 1[2] 3[4] | -
vcreate | D | allb | T =u64 | fmov 0:d 1:x | -
vcombine | H | allb | T D D | =1; mov 1:d[#1] 2:d[#0] | -
vget_high | H | allb | D T | dup 0:d 1:d[#1] | -
vget_low | H | allb | D T | =1 | -
vext | DQ | all | T T T l | ext 0b 1b 2b %3* | -
vrev16 | DQ | p8 s8 u8 | T T | rev16 0 1
vrev32 | DQ | p8 p16 s8 s16 u8 u16 | T T | rev32 0 1
vrev64 | DQ | i3 p8 p16 f16 f32 | T T | rev64 0 1 | -
vtrn1 | D | i3 p8 p16 f16 f32 | T T T | trn1 0 1 2 | -
vtrn1 | Q | all | T T T | trn1 0 1 2 | -
vtrn2 | D | i3 p8 p16 f16 f32 | T T T | trn2 0 1 2 | -
vtrn2 | Q | all | T T T | trn2 0 1 2 | -
vtrn | DQ | i3 p8 p16 f16 f32 | T2 T T | trn1 t 1 2; trn2 0+1 1 2; mov 0b tb | -
vzip1 | D | i3 p8 p16 f16 f32 | T T T | zip1 0 1 2 | -
vzip1 | Q | all | T T T | zip1 0 1 2 | -
vzip2 | D | i3 p8 p16 f16 f32 | T T T | zip2 0 1 2 | -
vzip2 | Q | all | T T T | zip2 0 1 2 | -
vzip | DQ | i3 p8 p16 f16 f32 | T2 T T | zip1 t 1 2; zip2 0+1 1 2; mov 0b tb | -
vuzp1 | D | i3 p8 p16 f16 f32 | T T T | uzp1 0 1 2 | -
vuzp1 | Q | all | T T T | uzp1 0 1 2 | -
vuzp2 | D | i3 p8 p16 f16 f32 | T T T | uzp2 0 1 2 | -
vuzp2 | Q | all | T T T | uzp2 0 1 2 | -
vuzp | DQ | i3 p8 p16 f16 f32 | T2 T T | uzp1 t 1 2; uzp2 0+1 1 2; mov 0b tb | -

vtbl1 | D | p8 s8 u8 | T T iT | tbl 0 {1:16b} 2
vtbl2 | D | p8 s8 u8 | T T2 iT | mov 1:d[#1] 1+1:d[#0]; tbl 0 {1:16b} 2
vtbl3 | D | p8 s8 u8 | T T3 iT | mov 1:d[#1] 1+1:d[#0]; mov 1+1:8b 1+2:8b; tbl 0 {1:16b*2} 2
vtbl4 | D | p8 s8 u8 | T T4 iT | mov 1:d[#1] 1+1:d[#0]; mov 1+1:16b 1+2:16b; mov 1+1:d[#1] 1+3:d[#0]; tbl 0 {1:16b*2} 2
vtbx1 | D | p8 s8 u8 | T T T iT | movi t #8; cmhi t t 3; tbl t2 {2:16b} 3; =t; bsl tb t2b 1b
vtbx2 | D | p8 s8 u8 | T T T2 iT | =1; mov 2:d[#1] 2+1:d[#0]; tbx 1 {2:16b} 3
vtbx3 | D | p8 s8 u8 | T T T3 iT | mov 2:d[#1] 2+1:d[#0]; mov 2+1:8b 2+2:8b; movi t #24; cmhi t t 3; tbl t2 {2:16b*2} 3; =t; bsl tb t2b 1b
vtbx4 | D | p8 s8 u8 | T T T4 iT | =1; mov 2:d[#1] 2+1:d[#0]; mov 2+1:16b 2+2:16b; mov 2+1:d[#1] 2+3:d[#0]; tbx 1 {2:16b*2} 3
vqtbl1 | DQ | p8 s8 u8 | T Q uT | tbl 0 {1} 2
vqtbl2 | DQ | p8 s8 u8 | T Q2 uT | tbl 0 {1} 2
vqtbl3 | DQ | p8 s8 u8 | T Q3 uT | tbl 0 {1} 2
vqtbl4 | DQ | p8 s8 u8 | T Q4 uT | tbl 0 {1} 2
vqtbx1 | DQ | p8 s8 u8 | T T Q uT | =1; tbx 1 {2} 3
vqtbx2 | DQ | p8 s8 u8 | T T Q2 uT | =1; tbx 1 {2} 3
vqtbx3 | DQ | p8 s8 u8 | T T Q3 uT | =1; tbx 1 {2} 3
vqtbx4 | DQ | p8 s8 u8 | T T Q4 uT | =1; tbx 1 {2} 3

vld1 | DQ | allb | T cp | ld1 {0} [1] | -
vld1_$_x2 | DQ | allb | T2 cp | ld1 {0} [1] | -
vld1_$_x3 | DQ | allb | T3 cp | ld1 {0} [1] | -
vld1_$_x4 | DQ | allb | T4 cp | ld1 {0} [1] | -
vld1_dup | DQ | allb | T cp | ld1r {0} [1] | -
vld1_lane | DQ | allb | T cp T l | =2; ld1 {2}[3] [1] | -
vld2 | D | all64 | T2 cp | ld1 {0} [1] | -
vld2 | D | all32 | T2 cp | ld2 {0} [1] | -
vld2 | Q | allb | T2 cp | ld2 {0} [1] | -
vld2_dup | DQ | allb | T2 cp | ld2r {0} [1] | -
vld2_lane | DQ | allb | T2 cp T2 l | =2; ld2 {2}[3] [1] | -
vld3 | D | all64 | T3 cp | ld1 {0} [1] | -
vld3 | D | all32 | T3 cp | ld3 {0} [1] | -
vld3 | Q | allb | T3 cp | ld3 {0} [1] | -
vld3_dup | DQ | allb | T3 cp | ld3r {0} [1] | -
vld3_lane | DQ | allb | T3 cp T3 l | =2; ld3 {2}[3] [1] | -
vld4 | D | all64 | T4 cp | ld1 {0} [1] | -
vld4 | D | all32 | T4 cp | ld4 {0} [1] | -
vld4 | Q | allb | T4 cp | ld4 {0} [1] | -
vld4_dup | DQ | allb | T4 cp | ld4r {0} [1] | -
vld4_lane | DQ | allb | T4 cp T4 l | =2; ld4 {2}[3] [1] | -
vldrq | E | p128 | T cp | ldr 0:q [1]
vst1 | DQ | allb | - p T | st1 {2} [1] | -
vst1_$_x2 | DQ | allb | - p T2 | st1 {2} [1] | -
vst1_$_x3 | DQ | allb | - p T3 | st1 {2} [1] | -
vst1_$_x4 | DQ | allb | - p T4 | st1 {2} [1] | -
vst1_lane | DQ | allb | - p T l | st1 {2}[3] [1] | -
vst2 | D | all64 | - p T2 | st1 {2} [1] | -
vst2 | D | all32 | - p T2 | st2 {2} [1] | -
vst2 | Q | allb | - p T2 | st2 {2} [1] | -
vst2_lane | DQ | allb | - p T2 l | st2 {2}[3] [1] | -
vst3 | D | all64 | - p T3 | st1 {2} [1] | -
vst3 | D | all32 | - p T3 | st3 {2} [1] | -
vst3 | Q | allb | - p T3 | st3 {2} [1] | -
vst3_lane | DQ | allb | - p T3 l | st3 {2}[3] [1] | -
vst4 | D | all64 | - p T4 | st1 {2} [1] | -
vst4 | D | all32 | - p T4 | st4 {2} [1] | -
vst4 | Q | allb | - p T4 | st4 {2} [1] | -
vst4_lane | DQ | allb | - p T4 l | st4 {2}[3] [1] | -
vstrq | E | p128 | - p T | str 2:q [1]

vaese | Q | u8 | T T T | =1; aese 1 2 | aes
vaesd | Q | u8 | T T T | =1; aesd 1 2 | aes
vaesmc | Q | u8 | T T | aesmc 0 1 | aes
vaesimc | Q | u8 | T T | aesimc 0 1 | aes
vsha1c | Q | u32 | T T e T | =1; sha1c 1:q 2 3 | sha2
vsha1m | Q | u32 | T T e T | =1; sha1m 1:q 2 3 | sha2
vsha1p | Q | u32 | T T e T | =1; sha1p 1:q 2 3 | sha2
vsha1h | E | u32 | T T | sha1h 0 1 | sha2
vsha1su0 | Q | u32 | T T T T | =1; sha1su0 1 2 3 | sha2
vsha1su1 | Q | u32 | T T T | =1; sha1su1 1 2 | sha2
vsha256h | Q | u32 | T T T T | =1; sha256h 1:q 2:q 3 | sha2
vsha256h2 | Q | u32 | T T T T | =1; sha256h2 1:q 2:q 3 | sha2
vsha256su0 | Q | u32 | T T T | =1; sha256su0 1 2 | sha2
vsha256su1 | Q | u32 | T T T T | =1; sha256su1 1 2 3 | sha2
vsha512h | Q | u64 | T T T T | =1; sha512h 1:q 2:q 3 | sha3
vsha512h2 | Q | u64 | T T T T | =1; sha512h2 1:q 2:q 3 | sha3
vsha512su0 | Q | u64 | T T T | =1; sha512su0 1 2 | sha3
vsha512su1 | Q | u64 | T T T T | =1; sha512su1 1 2 3 | sha3
vsm3ss1 | Q | u32 | T T T T | sm3ss1 0 1 2 3 | sm4
vsm3tt1a | Q | u32 | T T T T 0:3 | =1; sm3tt1a 1 2 3[4] | sm4
vsm3tt1b | Q | u32 | T T T T 0:3 | =1; sm3tt1b 1 2 3[4] | sm4
vsm3tt2a | Q | u32 | T T T T 0:3 | =1; sm3tt2a 1 2 3[4] | sm4
vsm3tt2b | Q | u32 | T T T T 0:3 | =1; sm3tt2b 1 2 3[4] | sm4
vsm3partw1 | Q | u32 | T T T T | =1; sm3partw1 1 2 3 | sm4
vsm3partw2 | Q | u32 | T T T T | =1; sm3partw2 1 2 3 | sm4
vsm4e | Q | u32 | T T T | =1; sm4e 1 2 | sm4
vsm4ekey | Q | u32 | T T T | sm4ekey 0 1 2 | sm4

vdot | DQ | s32 u32 | T T Z Z | =1; ?dot 1 2 3 | dotprod
vdot_lane | DQ | s32 u32 | T T Z iZD lD | =1; ?dot 1 2 3:4b[4] | dotprod
vdot_laneq | DQ | s32 u32 | T T Z iZQ lQ | =1; ?dot 1 2 3:4b[4] | dotprod
vusdot | DQ | s32 | T T uZ Z | =1; usdot 1 2 3 | i8mm
vusdot_lane | DQ | s32 | T T uZ ZD lD | =1; usdot 1 2 3:4b[4] | i8mm
vusdot_laneq | DQ | s32 | T T uZ ZQ lQ | =1; usdot 1 2 3:4b[4] | i8mm
vsudot_lane | DQ | s32 | T T Z uZD lD | =1; sudot 1 2 3:4b[4] | i8mm
vsudot_laneq | DQ | s32 | T T Z uZQ lQ | =1; sudot 1 2 3:4b[4] | i8mm
vmmla | Q | s32 u32 | T T Z Z | =1; ?mmla 1 2 3 | i8mm
vusmmla | Q | s32 | T T uZ Z | =1; usmmla 1 2 3 | i8mm
vbfdot | DQ | f32 | T T B B | =1; bfdot 1 2 3 | bf16
vbfdot_lane | DQ | f32 | T T B =bf16x4 lD | =1; bfdot 1 2 3:2h[4] | bf16
vbfdot_laneq | DQ | f32 | T T B =bf16x8 lQ | =1; bfdot 1 2 3:2h[4] | bf16
vbfmmla | Q | f32 | T T B B | =1; bfmmla 1 2 3 | bf16
vbfmlalb | Q | f32 | T T B B | =1; bfmlalb 1 2 3 | bf16
vbfmlalb_lane | Q | f32 | T T B =bf16x4 0:3 | =1; bfmlalb 1 2 3[4] | bf16
vbfmlalb_laneq | Q | f32 | T T B =bf16x8 0:7 | =1; bfmlalb 1 2 3[4] | bf16
vbfmlalt | Q | f32 | T T B B | =1; bfmlalt 1 2 3 | bf16
vbfmlalt_lane | Q | f32 | T T B =bf16x4 0:3 | =1; bfmlalt 1 2 3[4] | bf16
vbfmlalt_laneq | Q | f32 | T T B =bf16x8 0:7 | =1; bfmlalt 1 2 3[4] | bf16
vfmlal_low | DQ | f16 | L L T T | =1; fmlal 1 2< 3< | fp16fml
vfmlal_high | DQ | f16 | L L T T | =1; fmlal2 1 2< 3< | fp16fml
vfmlal_lane_low | DQ | f16 | L L T D lD | =1; fmlal 1 2< 3[4] | fp16fml
vfmlal_laneq_low | DQ | f16 | L L T Q lQ | =1; fmlal 1 2< 3[4] | fp16fml
vfmlal_lane_high | DQ | f16 | L L T D lD | =1; fmlal2 1 2< 3[4] | fp16fml
vfmlal_laneq_high | DQ | f16 | L L T Q lQ | =1; fmlal2 1 2< 3[4] | fp16fml
vfmlsl_low | DQ | f16 | L L T T | =1; fmlsl 1 2< 3< | fp16fml
vfmlsl_high | DQ | f16 | L L T T | =1; fmlsl2 1 2< 3< | fp16fml
vfmlsl_lane_low | DQ | f16 | L L T D lD | =1; fmlsl 1 2< 3[4] | fp16fml
vfmlsl_laneq_low | DQ | f16 | L L T Q lQ | =1; fmlsl 1 2< 3[4] | fp16fml
vfmlsl_lane_high | DQ | f16 | L L T D lD | =1; fmlsl2 1 2< 3[4] | fp16fml
vfmlsl_laneq_high | DQ | f16 | L L T Q lQ | =1; fmlsl2 1 2< 3[4] | fp16fml

vcadd_rot90 | D | f16 f32 | T T T | fcadd 0 1 2 #90 | fcma
vcadd_rot90 | Q | F | T T T | fcadd 0 1 2 #90 | fcma
vcadd_rot270 | D | f16 f32 | T T T | fcadd 0 1 2 #270 | fcma
vcadd_rot270 | Q | F | T T T | fcadd 0 1 2 #270 | fcma
vcmla | D | f16 f32 | T T T T | =1; fcmla 1 2 3 #0 | fcma
vcmla | Q | F | T T T T | =1; fcmla 1 2 3 #0 | fcma
vcmla_lane | D | f32 | T T T D lD/2 | =1; fcmla 1 2 3 #0 | fcma
vcmla_lane | D | f16 | T T T D lD/2 | =1; fcmla 1 2 3[4] #0 | fcma
vcmla_lane | Q | f16 f32 | T T T D lD/2 | =1; fcmla 1 2 3[4] #0 | fcma
vcmla_laneq | D | f16 | T T T Q lQ/2 | =1; dup t:2s 3:s[4]; fcmla 1 2 t #0 | fcma
vcmla_laneq | D | f32 | T T T Q lQ/2 | =1; dup t:2d 3:d[4]; fcmla 1 2 t #0 | fcma
vcmla_laneq | Q | f16 f32 | T T T Q lQ/2 | =1; fcmla 1 2 3[4] #0 | fcma
vcmla_rot90 | D | f16 f32 | T T T T | =1; fcmla 1 2 3 #90 | fcma
vcmla_rot90 | Q | F | T T T T | =1; fcmla 1 2 3 #90 | fcma
vcmla_rot90_lane | D | f32 | T T T D lD/2 | =1; fcmla 1 2 3 #90 | fcma
vcmla_rot90_lane | D | f16 | T T T D lD/2 | =1; fcmla 1 2 3[4] #90 | fcma
vcmla_rot90_lane | Q | f16 f32 | T T T D lD/2 | =1; fcmla 1 2 3[4] #90 | fcma
vcmla_rot90_laneq | D | f16 | T T T Q lQ/2 | =1; dup t:2s 3:s[4]; fcmla 1 2 t #90 | fcma
vcmla_rot90_laneq | D | f32 | T T T Q lQ/2 | =1; dup t:2d 3:d[4]; fcmla 1 2 t #90 | fcma
vcmla_rot90_laneq | Q | f16 f32 | T T T Q lQ/2 | =1; fcmla 1 2 3[4] #90 | fcma
vcmla_rot180 | D | f16 f32 | T T T T | =1; fcmla 1 2 3 #180 | fcma
vcmla_rot180 | Q | F | T T T T | =1; fcmla 1 2 3 #180 | fcma
vcmla_rot180_lane | D | f32 | T T T D lD/2 | =1; fcmla 1 2 3 #180 | fcma
vcmla_rot180_lane | D | f16 | T T T D lD/2 | =1; fcmla 1 2 3[4] #180 | fcma
vcmla_rot180_lane | Q | f16 f32 | T T T D lD/2 | =1; fcmla 1 2 3[4] #180 | fcma
vcmla_rot180_laneq | D | f16 | T T T Q lQ/2 | =1; dup t:2s 3:s[4]; fcmla 1 2 t #180 | fcma
vcmla_rot180_laneq | D | f32 | T T T Q lQ/2 | =1; dup t:2d 3:d[4]; fcmla 1 2 t #180 | fcma
vcmla_rot180_laneq | Q | f16 f32 | T T T Q lQ/2 | =1; fcmla 1 2 3[4] #180 | fcma
vcmla_rot270 | D | f16 f32 | T T T T | =1; fcmla 1 2 3 #270 | fcma
vcmla_rot270 | Q | F | T T T T | =1; fcmla 1 2 3 #270 | fcma
vcmla_rot270_lane | D | f32 | T T T D lD/2 | =1; fcmla 1 2 3 #270 | fcma
vcmla_rot270_lane | D | f16 | T T T D lD/2 | =1; fcmla 1 2 3[4] #270 | fcma
vcmla_rot270_lane | Q | f16 f32 | T T T D lD/2 | =1; fcmla 1 2 3[4] #270 | fcma
vcmla_rot270_laneq | D | f16 | T T T Q lQ/2 | =1; dup t:2s 3:s[4]; fcmla 1 2 t #270 | fcma
vcmla_rot270_laneq | D | f32 | T T T Q lQ/2 | =1; dup t:2d 3:d[4]; fcmla 1 2 t #270 | fcma
vcmla_rot270_laneq | Q | f16 f32 | T T T Q lQ/2 | =1; fcmla 1 2 3[4] #270 | fcma
`

// acleTable has the functions of <arm_acle.h>, whose names end in "!".
const acleTable = `
__ror! | E | u32 | T T =u32 | =x; ror 0:w 1:w 2:w
__rorl! | E | u64 | T T =u32 | =x; ror 0:x 1:x 2:x
__rorll! | E | u64 | T T =u32 | =x; ror 0:x 1:x 2:x
__clz! | E | u32 | T T | =x; clz 0:w 1:w
__clzl! | E | u64 | =u32 T | =x; clz 0:x 1:x
__clzll! | E | u64 | =u32 T | =x; clz 0:x 1:x
__cls! | E | u32 | T T | =x; cls 0:w 1:w
__clsl! | E | u64 | =u32 T | =x; cls 0:x 1:x
__clsll! | E | u64 | =u32 T | =x; cls 0:x 1:x
__rev! | E | u32 | T T | =x; rev 0:w 1:w
__revl! | E | u64 | T T | =x; rev 0:x 1:x
__revll! | E | u64 | T T | =x; rev 0:x 1:x
__rev16! | E | u32 | T T | =x; rev16 0:w 1:w
__rev16l! | E | u64 | T T | =x; rev16 0:x 1:x
__rev16ll! | E | u64 | T T | =x; rev16 0:x 1:x
__revsh! | E | s16 | T T | =x; rev16 0:w 1:w
__rbit! | E | u32 | T T | =x; rbit 0:w 1:w
__rbitl! | E | u64 | T T | =x; rbit 0:x 1:x
__rbitll! | E | u64 | T T | =x; rbit 0:x 1:x
__crc32b! | E | u32 | T T =u8 | =x; crc32b 0:w 1:w 2:w | crc
__crc32h! | E | u32 | T T =u16 | =x; crc32h 0:w 1:w 2:w | crc
__crc32w! | E | u32 | T T =u32 | =x; crc32w 0:w 1:w 2:w | crc
__crc32d! | E | u32 | T T =u64 | =x; crc32x 0:w 1:w 2:x | crc
__crc32cb! | E | u32 | T T =u8 | =x; crc32cb 0:w 1:w 2:w | crc
__crc32ch! | E | u32 | T T =u16 | =x; crc32ch 0:w 1:w 2:w | crc
__crc32cw! | E | u32 | T T =u32 | =x; crc32cw 0:w 1:w 2:w | crc
__crc32cd! | E | u32 | T T =u64 | =x; crc32cx 0:w 1:w 2:x | crc
__jcvt! | E | f64 | =s32 T | =x; fjcvtzs 0:w 1 | jscvt
__rint32zf! | E | f32 | T T | frint32z 0 1 | frintts
__rint32z! | E | f64 | T T | frint32z 0 1 | frintts
__rint32xf! | E | f32 | T T | frint32x 0 1 | frintts
__rint32x! | E | f64 | T T | frint32x 0 1 | frintts
__rint64zf! | E | f32 | T T | frint64z 0 1 | frintts
__rint64z! | E | f64 | T T | frint64z 0 1 | frintts
__rint64xf! | E | f32 | T T | frint64x 0 1 | frintts
__rint64x! | E | f64 | T T | frint64x 0 1 | frintts
__rndr! | E | u64 | =s32 p | =x; mrs x9 s3_3_c2_c4_0; cset x10 eq; str x9 [1]; mov 0:x x10 | rng
__rndrrs! | E | u64 | =s32 p | =x; mrs x9 s3_3_c2_c4_1; cset x10 eq; str x9 [1]; mov 0:x x10 | rng
__tstart! | E | u64 | T | =x; tstart 0:x | tme
__ttest! | E | u64 | T | =x; ttest 0:x | tme
__tcommit! | E | u64 | - | tcommit | tme
__tcancel! | E | u64 | - 0:65535 | tcancel %1 | tme
`
