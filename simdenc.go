package main

import (
	"fmt"
	"strconv"
	"strings"
)

// simdenc.go: the words of the vector instructions that the compiler emits.

// simdWord returns the word of the instruction text. The texts are the
// compiler's own, so that one it cannot encode is a bug in it.
func simdWord(text string) uint32 {
	name, rest, _ := strings.Cut(text, " ")
	var regs []int
	arr := ""
	for i, op := range strings.Split(rest, ", ") {
		if len(op) < 2 {
			panic("simdWord: " + text)
		}
		num, a, _ := strings.Cut(op[1:], ".")
		r, err := strconv.Atoi(num)
		if err != nil {
			panic("simdWord: " + text)
		}
		if op[0] == 'd' {
			a = "1d"
		}
		regs = append(regs, r)
		if i == 0 {
			arr = a
		}
	}
	var q, size uint32
	scalar := arr == "1d"
	switch arr {
	case "16b", "8h", "4s", "2d":
		q = 1 << 30
	}
	size = uint32(strings.IndexByte("bhsd", arr[len(arr)-1]))
	three := map[string][2]uint32{ // U and opcode; of the FP ones with bit 23
		"add": {0, 16}, "sub": {1, 16}, "mul": {0, 19}, "sshl": {0, 8}, "ushl": {1, 8}, "cmeq": {1, 17}, "cmgt": {0, 6},
		"cmhi": {1, 6}, "cmge": {0, 7}, "cmhs": {1, 7},
	}
	fp := map[string]uint32{
		"fadd": 0x0e20d400, "fsub": 0x0ea0d400, "fmul": 0x2e20dc00, "fdiv": 0x2e20fc00,
		"fcmeq": 0x0e20e400, "fcmgt": 0x2ea0e400, "fcmge": 0x2e20e400,
	}
	scalarFP := map[string]uint32{"fadd": 0x1e602800, "fsub": 0x1e603800, "fmul": 0x1e600800, "fdiv": 0x1e601800,
		"fcmeq": 0x5e60e400, "fcmgt": 0x7ee0e400, "fcmge": 0x7e60e400}
	logical := map[string]uint32{"and": 0x0e201c00, "orr": 0x0ea01c00, "eor": 0x2e201c00}
	r3 := func() uint32 { return uint32(regs[2]<<16 | regs[1]<<5 | regs[0]) }
	r2 := func() uint32 { return uint32(regs[1]<<5 | regs[0]) }
	base := uint32(0x0e200000)
	if scalar {
		base = 0x5e200000
	}
	if e, ok := three[name]; ok {
		return base | 1<<10 | q | e[0]<<29 | size<<22 | e[1]<<11 | r3()
	}
	if w, ok := scalarFP[name]; ok && scalar {
		return w | r3()
	}
	if w, ok := fp[name]; ok {
		return w | q | (size&1)<<22 | r3()
	}
	if w, ok := logical[name]; ok {
		return w | q | r3()
	}
	switch name {
	case "neg":
		return base | 1<<29 | q | size<<22 | 0xb800 | r2()
	case "not":
		return 0x2e205800 | q | r2()
	case "fneg":
		if scalar {
			return 0x1e614000 | r2()
		}
		return 0x2ea0f800 | q | (size&1)<<22 | r2()
	case "dup":
		if strings.Contains(text, "[") {
			return 0x0e000400 | q | 1<<(16+size) | r2()
		}
		return 0x0e000c00 | q | 1<<(16+size) | r2()
	}
	panic(fmt.Sprintf("simdWord: unknown instruction %q", text))
}
