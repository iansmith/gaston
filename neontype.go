package main

import (
	_ "embed"
	"fmt"
	"strings"
	"sync"
)

// neontype.go: the types of <arm_neon.h>.

// neonElems are the element types: the short name in an intrinsic's, the names
// of the vector and the scalar type without the size, and the C type.
var neonElems = []struct {
	short, vector, scalar string
	kind                  TypeKind
}{
	{"s8", "int8", "int8_t", TypeSignedChar}, {"s16", "int16", "int16_t", TypeShort},
	{"s32", "int32", "int32_t", TypeInt}, {"s64", "int64", "int64_t", TypeLong},
	{"u8", "uint8", "uint8_t", TypeUnsignedChar}, {"u16", "uint16", "uint16_t", TypeUnsignedShort},
	{"u32", "uint32", "uint32_t", TypeUnsignedInt}, {"u64", "uint64", "uint64_t", TypeUnsignedLong},
	// gcc has distinct scalar types for the polynomials as well, which here are
	// the unsigned integers.
	{"p8", "poly8", "poly8_t", TypeUnsignedChar}, {"p16", "poly16", "poly16_t", TypeUnsignedShort},
	{"p64", "poly64", "poly64_t", TypeUnsignedLong}, {"p128", "", "poly128_t", TypeUint128},
	{"f16", "float16", "float16_t", TypeFP16}, {"bf16", "bfloat16", "bfloat16_t", TypeBF16},
	{"f32", "float32", "float32_t", TypeFloat}, {"f64", "float64", "float64_t", TypeDouble},
}

// neonTypes are the vector types by name, "int32x4_t".
var neonTypes = sync.OnceValue(func() map[string]*vecType {
	types := make(map[string]*vecType)
	for _, e := range neonElems {
		if e.vector == "" {
			continue
		}
		size, _ := scalarSize(e.kind)
		for _, bytes := range []int{8, 16} {
			name := fmt.Sprintf("%sx%d_t", e.vector, bytes/size)
			types[name] = &vecType{elem: leafCType(e.kind), n: bytes / size, own: name, ownElem: strings.HasPrefix(name, "poly")}
		}
	}
	return types
})

// neonType returns the type of <arm_neon.h> with the given name.
func neonType(name string) *vecType { return neonTypes()[name] }

// neonTypeName returns the name that gcc has for the type without the header:
// "__Int32x4_t", "__Bfloat16x4_t".
func neonTypeName(name string) string { return "__" + strings.ToUpper(name[:1]) + name[1:] }

// The headers, which declare one of the markers to make their functions known.
var (
	//go:embed third-party/musl/overlay/compiler/arm_neon.h
	armNeonHeader string
	//go:embed third-party/musl/overlay/compiler/arm_fp16.h
	armFP16Header string
	//go:embed third-party/musl/overlay/compiler/arm_bf16.h
	armBF16Header string
	//go:embed third-party/musl/overlay/compiler/arm_acle.h
	armACLEHeader string
)

const (
	neonMarker = "__gaston_arm_neon"
	acleMarker = "__gaston_arm_acle"
)

// declareNeonTypes gives the lexer gcc's internal names of the vector types.
func (l *lexer) declareNeonTypes() {
	for name := range neonTypes() {
		l.typedefs[neonTypeName(name)] = structCType(ownVectorPrefix + name)
	}
}

// usesNeonType is called with a typedef name that the program uses.
func (l *lexer) usesNeonType(name string, ct *CType) {
	if v := vectorCT(ct); v != nil && v.own != "" {
		l.sym.useVector(ct.Tag)
	}
}

// knowIntrinsics tells the later phases which headers the program included.
func (l *lexer) knowIntrinsics() {
	for _, marker := range []string{neonMarker, acleMarker} {
		if l.fileTypedefs[marker] != nil {
			l.sym.useVector(marker)
		}
	}
}
