// arm64target.go — AArch64 as a target. Its four parts are in
// arm64targetcode.go, arm64targetasm.go, arm64targetlink.go and
// arm64targetfront.go.
package main

import "debug/elf"

var arm64Target = &target{
	name:       "aarch64",
	title:      "AArch64",
	machine:    elf.EM_AARCH64,
	emulations: []string{"aarch64linux", "aarch64elf"},
	codeAlign:  4,
	maxPage:    dynPageSize,
	mapping:    true,
	facts:      typeFacts{charSigned: plainCharSigned, vectorModes: []int{8, 16}},
	code:       arm64Code{},
	asm:        arm64Asm{},
	link:       arm64Link{},
	front:      arm64Front{},
}
