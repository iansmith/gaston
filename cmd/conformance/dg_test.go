package main

import (
	"slices"
	"strings"
	"testing"
)

func TestParseDg(t *testing.T) {
	// The lines are those of files of the suite.
	for _, c := range []struct {
		src, flags, skip string
	}{
		{`/* { dg-options "-fgnu89-inline" } */`, "-fgnu89-inline", ""},
		{`/* { dg-options "-msse" { target { i?86-*-* x86_64-*-* } } } */`, "", ""},
		{`/* { dg-additional-options "-fpie" { target pie } } */`, "-fpie", ""},
		{`/* { dg-options "--param ggc-min-expand=0" } */`, "--param ggc-min-expand=0", ""},
		{`/* { dg-do compile } */`, "", ""},
		{`/* { dg-do compile { target arm*-*-* aarch64*-*-* } } */`, "", ""},
		{`/* { dg-do compile { target mips*-*-* } } */`, "", "dg-do"},
		{`/* { dg-do compile { target { { i?86-*-* x86_64-*-* } && { ! ia32 } } } } */`, "", "dg-do"},
		{`/* { dg-do compile { target { ptr32plus && { ! llp64 } } } } */`, "", ""},
		{`/* { dg-require-effective-target label_values } */`, "", ""},
		{`/* { dg-require-effective-target ia32 } */`, "", "requires ia32"},
		{`/* { dg-require-dll "" } */`, "", "requires dll"},
		{`/* { dg-skip-if "too big" { nvptx-*-* } } */`, "", ""},
		{`/* { dg-skip-if "Array too big" { "pdp11-*-*" } { "-mint32" } } */`, "", ""},
		{`/* { dg-skip-if "requires alloca" { ! alloca } { "-O0" } { "" } } */`, "", ""},
		{`/* { dg-skip-if "" { *-*-* } { "-flto" } { "" } } */`, "", ""},
		{`/* { dg-skip-if "no" { aarch64*-*-* } { "-O0" } { "" } } */`, "", "dg-skip-if: no"},
		{`/* { dg-skip-if "no" { *-*-* } { "*" } { "-O0" } } */`, "", ""},
	} {
		got := parseDg(c.src)
		if strings.Join(got.flags, " ") != c.flags || !strings.HasPrefix(got.skip, c.skip) || (c.skip == "") != (got.skip == "") {
			t.Errorf("%s: flags %q skip %q, want %q and %q", c.src, got.flags, got.skip, c.flags, c.skip)
		}
	}
	got := parseDg(`/* { dg-require-weak "" } */ /* { dg-final { scan-assembler "x" } } */`)
	if !slices.Equal(got.ignored, []string{"dg-require-weak", "dg-final"}) {
		t.Errorf("ignored: %q", got.ignored)
	}
}
