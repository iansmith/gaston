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

// arm64Facts are what AAPCS64 says of types, and which vectors have registers.
var arm64Facts = typeFacts{
	charSigned:  plainCharSigned,
	charFixed:   true,
	wcharSigned: false,
	quad:        true,
	halfTypes:   []TypeKind{TypeFP16, TypeFloat16, TypeBF16},
	unnamedBits: true,
	vectorModes: []int{8, 16},
}

// plainCharSigned is the signedness of a char-typed object in memory. AAPCS64
// makes plain char unsigned.
const plainCharSigned = false
