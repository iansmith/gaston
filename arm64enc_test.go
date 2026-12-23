package main

import "testing"

// TestEncodersMatchAssembler pins encoder output to the words GNU as 2.42
// (gcc 13) produces for the instruction in the name. Registers differ within
// an instruction so that swapped fields are caught.
func TestEncodersMatchAssembler(t *testing.T) {
	for _, tt := range []struct {
		asm       string
		got, want uint32
	}{
		{"ldaxr w8, [x0]", encLDAXRW(8, 0), 0x885ffc08},
		{"ldaxr w3, [x19]", encLDAXRW(3, 19), 0x885ffe63},
		{"ldaxr x8, [x0]", encLDAXR(8, 0), 0xc85ffc08},
		{"ldaxr x3, [x19]", encLDAXR(3, 19), 0xc85ffe63},
		{"stlxr w9, w2, [x0]", encSTLXRW(9, 2, 0), 0x8809fc02},
		{"stlxr w16, w3, [x19]", encSTLXRW(16, 3, 19), 0x8810fe63},
		{"stlxr w9, x2, [x0]", encSTLXR(9, 2, 0), 0xc809fc02},
		{"stlxr w16, x3, [x19]", encSTLXR(16, 3, 19), 0xc810fe63},
		{"dmb ish", encDMBISH(), 0xd5033bbf},
		{"mrs x0, tpidr_el0", encMRSTPIDR(0), 0xd53bd040},
		{"mrs x19, tpidr_el0", encMRSTPIDR(19), 0xd53bd053},
		{"msr tpidr_el0, x0", encMSRTPIDR(0), 0xd51bd040},
		{"msr tpidr_el0, x19", encMSRTPIDR(19), 0xd51bd053},
		{"clz x3, x19", encCLZ(3, 19), 0xdac01263},
		{"rbit x3, x19", encRBIT(3, 19), 0xdac00263},
		{"sxtw x0, w8", encSXTW(0, 8), 0x93407d00},
		{"sxtw x3, w19", encSXTW(3, 19), 0x93407e63},
		{"cmp w8, w1", encCMPregW(8, 1), 0x6b01011f},
		{"cmp w3, w19", encCMPregW(3, 19), 0x6b13007f},
		{"and sp, x0, #-16", encANDimmAlign16(regSP, 0), 0x927cec1f},
		{"and sp, x9, #-16", encANDimmAlign16(regSP, 9), 0x927ced3f},
		{"nop", encNOP(), 0xd503201f},
		{"mov x29, #0", encMOVZ(29, 0, 0), 0xd280001d},
		{"mov x30, #0", encMOVZ(30, 0, 0), 0xd280001e},
		{"mov x0, sp", encADDimm(0, regSP, 0), 0x910003e0},
		{"add x3, x19, #0x123, lsl #12", encADDimmLSL12(3, 19, 0x123), 0x91448e63},
		{"svc #0", encSVC(0), 0xd4000001},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: got %#08x, want %#08x", tt.asm, tt.got, tt.want)
		}
	}
}
