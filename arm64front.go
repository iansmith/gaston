// arm64front.go — what the C front end has to know about AArch64: va_list and
// the signedness of char (AAPCS64).
package main

// Offsets of the members of va_list.
const (
	vaStack  = 0  // void *__stack: next stack argument
	vaGrTop  = 8  // void *__gr_top: end of the general register save area
	vaVrTop  = 16 // void *__vr_top: end of the FP register save area
	vaGrOffs = 24 // int __gr_offs: offset from __gr_top of the next register, >= 0 if none
	vaVrOffs = 28 // int __vr_offs
)

// Sizes of the save areas.
const (
	grSaveBytes = 8 * 8
	vrSaveBytes = 8 * 16
)

// vaListDef defines the struct behind __builtin_va_list.
func vaListDef() *StructDef {
	ptr := ptrCType(leafCType(TypeVoid))
	def := &Node{Kind: KindStructDef, Name: vaListTag, Children: []*Node{
		ctNode(KindVarDecl, ptr, "__stack"),
		ctNode(KindVarDecl, ptr, "__gr_top"),
		ctNode(KindVarDecl, ptr, "__vr_top"),
		ctNode(KindVarDecl, leafCType(TypeInt), "__gr_offs"),
		ctNode(KindVarDecl, leafCType(TypeInt), "__vr_offs"),
	}}
	return buildStructDef(def, nil, nil)
}

// neonTag begins the tag of a type of <arm_neon.h>: "neon int32x4_t".
const neonTag = "neon "

// arm64Facts are what AAPCS64 says of types, and which vectors have registers.
var arm64Facts = typeFacts{
	charSigned:  plainCharSigned,
	charFixed:   true,
	wcharSigned: false,
	quad:        true,
	halfTypes:   []TypeKind{TypeFP16, TypeFloat16, TypeBF16},
	unnamedBits: true,
	argWords:    true, // the general registers are saved right below the stack arguments
	vectorModes: []int{8, 16},
	vectorTag:   neonTag,
}

// plainCharSigned is the signedness of a char-typed object in memory. AAPCS64
// makes plain char unsigned.
const plainCharSigned = false

// arm64Macros are those that no option changes, but for -mstrict-align.
const arm64Macros = `
#define __aarch64__             1
#define __AARCH64EL__           1
#define __ARM_64BIT_STATE       1
/* Loads and stores need no alignment; -mstrict-align takes this away. */
#define __ARM_FEATURE_UNALIGNED 1
#define __ARM_ARCH_8A           1
#define __ARM_FEATURE_CLZ       1
#define __ARM_FEATURE_IDIV      1
#define __ARM_ARCH_ISA_A64      1
#define __ARM_PCS_AAPCS64       1
#define __ARM_SIZEOF_WCHAR_T    4
#define __ARM_SIZEOF_MINIMAL_ENUM 4
/* The largest alignments that are kept, as powers of two. */
#define __ARM_ALIGN_MAX_PWR     28
#define __ARM_ALIGN_MAX_STACK_PWR 16
/* fmadd. */
#define __FP_FAST_FMA           1
#define __FP_FAST_FMAF          1
#define _HAVE_FAST_FMA                  1
#define __HAVE_FAST_FMA                 1
`

func (arm64Front) macros() string {
	out := arm64Macros
	if floatingState().unsafe {
		out += "#define __ARM_FP_FAST 1\n"
	}
	// Code that asks then takes its path for aligned data: gaston's code is the
	// same either way. GCC 13 keeps the macro.
	if alignStrictly {
		out += "#undef __ARM_FEATURE_UNALIGNED\n"
	}
	return out + commandTarget.macros()
}
