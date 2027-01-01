package main

// dwarf.go: the numbers of DWARF that gaston reads (macldwarf.go) and writes
// (dwarf5.go).

// dwarfSec is a debug section. The linker for macOS writes them in this order.
type dwarfSec uint8

const (
	dwarfNone dwarfSec = iota
	dwarfAbbrev
	dwarfInfo
	dwarfLine
	dwarfLineStr
	dwarfStr
	dwarfStrOffs
	dwarfAddr
	dwarfAranges
	dwarfRnglists
	dwarfRanges
	dwarfLoclists
	dwarfLoc
	dwarfMacinfo
	dwarfFrame
	dwarfSecs // how many
)

// The names of an object file of macOS, which are cut at 16 bytes.
var dwarfSecNames = [dwarfSecs]string{
	dwarfAbbrev: "__debug_abbrev", dwarfInfo: "__debug_info", dwarfLine: "__debug_line", dwarfLineStr: "__debug_line_str",
	dwarfStr: "__debug_str", dwarfStrOffs: "__debug_str_offs", dwarfAddr: "__debug_addr", dwarfAranges: "__debug_aranges",
	dwarfRnglists: "__debug_rnglists", dwarfRanges: "__debug_ranges", dwarfLoclists: "__debug_loclists", dwarfLoc: "__debug_loc",
	dwarfMacinfo: "__debug_macinfo", dwarfFrame: "__debug_frame",
}

func (s dwarfSec) String() string { return dwarfSecNames[s] }

// Forms, by their names without DW_FORM_.
const (
	dwFormAddr          = 0x01
	dwFormBlock2        = 0x03
	dwFormBlock4        = 0x04
	dwFormData2         = 0x05
	dwFormData4         = 0x06
	dwFormData8         = 0x07
	dwFormString        = 0x08
	dwFormBlock         = 0x09
	dwFormBlock1        = 0x0a
	dwFormData1         = 0x0b
	dwFormFlag          = 0x0c
	dwFormSdata         = 0x0d
	dwFormStrp          = 0x0e
	dwFormUdata         = 0x0f
	dwFormRefAddr       = 0x10
	dwFormRef1          = 0x11
	dwFormRef2          = 0x12
	dwFormRef4          = 0x13
	dwFormRef8          = 0x14
	dwFormRefUdata      = 0x15
	dwFormIndirect      = 0x16
	dwFormSecOffset     = 0x17
	dwFormExprloc       = 0x18
	dwFormFlagPresent   = 0x19
	dwFormStrx          = 0x1a
	dwFormAddrx         = 0x1b
	dwFormData16        = 0x1e
	dwFormLineStrp      = 0x1f
	dwFormRefSig8       = 0x20
	dwFormImplicitConst = 0x21
	dwFormLoclistx      = 0x22
	dwFormRnglistx      = 0x23
	dwFormStrx1         = 0x25
	dwFormStrx2         = 0x26
	dwFormStrx3         = 0x27
	dwFormStrx4         = 0x28
	dwFormAddrx1        = 0x29
	dwFormAddrx2        = 0x2a
	dwFormAddrx3        = 0x2b
	dwFormAddrx4        = 0x2c

	dwUnitCompile      = 0x01 // DW_UT_compile
	dwUnitType         = 0x02 // DW_UT_type
	dwUnitSkeleton     = 0x04
	dwUnitSplitCompile = 0x05
	dwUnitSplitType    = 0x06
)

// Tags, attributes and the rest, by their names without DW_TAG_ and the like.
const (
	dwTagArrayType             = 0x01
	dwTagEnumerationType       = 0x04
	dwTagFormalParameter       = 0x05
	dwTagLabel                 = 0x0a
	dwTagLexicalBlock          = 0x0b
	dwTagMember                = 0x0d
	dwTagPointerType           = 0x0f
	dwTagCompileUnit           = 0x11
	dwTagStructureType         = 0x13
	dwTagSubroutineType        = 0x15
	dwTagTypedef               = 0x16
	dwTagUnionType             = 0x17
	dwTagUnspecifiedParameters = 0x18
	dwTagSubrangeType          = 0x21
	dwTagBaseType              = 0x24
	dwTagConstType             = 0x26
	dwTagEnumerator            = 0x28
	dwTagSubprogram            = 0x2e
	dwTagVariable              = 0x34
	dwTagVolatileType          = 0x35
	dwTagRestrictType          = 0x37
	dwTagUnspecifiedType       = 0x3b
	dwTagAtomicType            = 0x47

	dwAtLocation           = 0x02
	dwAtName               = 0x03
	dwAtByteSize           = 0x0b
	dwAtBitSize            = 0x0d
	dwAtStmtList           = 0x10
	dwAtLowPC              = 0x11
	dwAtHighPC             = 0x12
	dwAtLanguage           = 0x13
	dwAtCompDir            = 0x1b
	dwAtConstValue         = 0x1c
	dwAtProducer           = 0x25
	dwAtPrototyped         = 0x27
	dwAtArtificial         = 0x34
	dwAtCount              = 0x37
	dwAtDataMemberLocation = 0x38
	dwAtDeclFile           = 0x3a
	dwAtDeclLine           = 0x3b
	dwAtDeclaration        = 0x3c
	dwAtEncoding           = 0x3e
	dwAtExternal           = 0x3f
	dwAtFrameBase          = 0x40
	dwAtType               = 0x49
	dwAtStaticLink         = 0x48
	dwAtByteStride         = 0x51
	dwAtRanges             = 0x55
	dwAtDataBitOffset      = 0x6b
	dwAtLinkageName        = 0x6e
	dwAtGNUVector          = 0x2107

	dwLangC89       = 0x01
	dwLangC99       = 0x0c
	dwLangC11       = 0x1d
	dwLangAssembler = 0x8001 // DW_LANG_Mips_Assembler, which all assemblers use

	dwATEBoolean      = 0x02
	dwATEComplexFloat = 0x03
	dwATEFloat        = 0x04
	dwATESigned       = 0x05
	dwATESignedChar   = 0x06
	dwATEUnsigned     = 0x07
	dwATEUnsignedChar = 0x08

	dwOpAddr           = 0x03
	dwOpConst8u        = 0x0e
	dwOpConstu         = 0x10
	dwOpConsts         = 0x11
	dwOpDiv            = 0x1b
	dwOpPlus           = 0x22
	dwOpFbreg          = 0x91
	dwOpFormTLSAddress = 0x9b
	dwOpStackValue     = 0x9f

	dwRLEEndOfList   = 0x00
	dwRLEStartLength = 0x07

	dwLNCTPath           = 0x01
	dwLNCTDirectoryIndex = 0x02

	dwLNSAdvancePC        = 0x02
	dwLNSAdvanceLine      = 0x03
	dwLNSSetFile          = 0x04
	dwLNSSetColumn        = 0x05
	dwLNSNegateStatement  = 0x06
	dwLNSSetPrologueEnd   = 0x0a
	dwLNSSetEpilogueBegin = 0x0b

	dwLNEEndSequence = 0x01
	dwLNESetAddress  = 0x02
)
