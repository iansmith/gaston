// arm64target.go — AArch64 as a target. Its four parts are in
// arm64targetcode.go, arm64targetasm.go, arm64targetlink.go and
// arm64targetfront.go.
package main

import "debug/elf"

var arm64Target = &target{
	stack: stackLayout{record: 16, align: 16, slot: 8, vectorSave: vrSaveBytes, generalSave: grSaveBytes, trampoline: 32},
	name:  "aarch64", alias: "arm64",
	title:        "AArch64",
	machine:      elf.EM_AARCH64,
	emulations:   []string{"aarch64linux", "aarch64elf"},
	codeAlign:    4,
	maxPage:      dynPageSize,
	personality4: true,
	staticPage:   4096,
	mapping:      true,
	facts:        arm64Facts,
	code:         arm64Code{},
	asm:          arm64Asm{},
	syntax:       arm64Syntax,
	link:         arm64Link{},
	front:        arm64Front{},
}
