package main

import (
	"fmt"
	"strings"
)

// The options about floating-point arithmetic, and -fexceptions, permit what
// gaston does not do: it computes as the source is written, which is a correct
// implementation of each. What a program can see of them is the macros that
// gcc predefines, and those are gcc 13's.

// fpState is gcc's flags, as far as its predefined macros follow them.
type fpState struct {
	unsafe, finiteOnly, errno, signedZeros, trapping, associative, reciprocal bool
	rounding, signalingNaNs, limitedRange, nonCall                            bool
	// What the command says outright, which other options do not change.
	fortranRules, exceptions *bool
}

// set applies one option, without its "-f", and reports whether it is one.
func (s *fpState) set(name string) bool {
	on := true
	if rest, ok := strings.CutPrefix(name, "no-"); ok {
		name, on = rest, false
	}
	// unsafe-math-optimizations stands for four others, both ways.
	setUnsafe := func() {
		s.unsafe, s.associative, s.reciprocal = on, on, on
		s.trapping, s.signedZeros = !on, !on
	}
	switch name {
	case "fast-math":
		setUnsafe()
		s.finiteOnly, s.errno = on, !on
		// Turned off, it leaves these as they are.
		if on {
			s.limitedRange, s.rounding, s.signalingNaNs = true, false, false
		}
	case "unsafe-math-optimizations":
		setUnsafe()
	case "finite-math-only":
		s.finiteOnly = on
	case "math-errno":
		s.errno = on
	case "signed-zeros":
		s.signedZeros = on
	case "trapping-math":
		s.trapping = on
	case "associative-math":
		s.associative = on
	case "reciprocal-math":
		s.reciprocal = on
	case "rounding-math":
		s.rounding = on
	case "signaling-nans":
		s.signalingNaNs = on
	case "cx-limited-range":
		s.limitedRange = on
	case "cx-fortran-rules":
		s.fortranRules = &on
	case "exceptions", "handle-exceptions":
		s.exceptions = &on
	case "non-call-exceptions":
		s.nonCall = on
	default:
		return false
	}
	return true
}

// floatingOptions are those of the command in its order, and ofast says that
// the last -O of it is -Ofast.
var (
	floatingOptions []string
	ofast           bool
)

// floatingState returns the flags that they come to.
func floatingState() fpState {
	s := fpState{errno: true, signedZeros: true, trapping: true}
	// -Ofast is -ffast-math before anything the command says.
	if ofast {
		s.set("fast-math")
	}
	// As gcc's driver does, an option takes away an earlier one of its name,
	// or of its "no-" form: -ffast-math -fno-fast-math is -fno-fast-math.
	last := map[string]int{}
	positive := func(o string) string {
		o = strings.TrimPrefix(o, "no-")
		if o == "handle-exceptions" {
			o = "exceptions"
		}
		return o
	}
	for i, o := range floatingOptions {
		last[positive(o)] = i
	}
	for i, o := range floatingOptions {
		if last[positive(o)] == i {
			s.set(o)
		}
	}
	// What gcc does after reading them all.
	if s.signalingNaNs {
		s.trapping = true
	}
	if s.trapping || s.signedZeros {
		s.associative = false
	}
	return s
}

// floatingMacros returns the directives that adapt the predefined macros to
// them.
func floatingMacros() string {
	s := floatingState()
	var b strings.Builder
	define := func(when bool, name, value string) {
		if when {
			fmt.Fprintf(&b, "#undef %s\n#define %s %s\n", name, name, value)
		}
	}
	inexact := s.unsafe || s.associative || s.reciprocal || !s.signedZeros || s.finiteOnly
	define(s.unsafe && s.finiteOnly && !s.signedZeros && !s.trapping && !s.errno, "__FAST_MATH__", "1")
	define(s.unsafe, "__ARM_FP_FAST", "1")
	define(s.finiteOnly, "__FINITE_MATH_ONLY__", "1")
	define(!s.errno, "__NO_MATH_ERRNO__", "1")
	define(!s.signedZeros, "__NO_SIGNED_ZEROS__", "1")
	define(!s.trapping, "__NO_TRAPPING_MATH__", "1")
	define(s.associative, "__ASSOCIATIVE_MATH__", "1")
	define(s.reciprocal, "__RECIPROCAL_MATH__", "1")
	define(s.rounding, "__ROUNDING_MATH__", "1")
	define(s.signalingNaNs, "__SUPPORT_SNAN__", "1")
	define(inexact, "__GCC_IEC_559", "0")
	// -fcx-fortran-rules, and its negation, overrule the limited range.
	cheapComplex := s.limitedRange
	if s.fortranRules != nil {
		cheapComplex = *s.fortranRules
	}
	define(inexact || cheapComplex, "__GCC_IEC_559_COMPLEX", "0")
	exceptions := s.nonCall
	if s.exceptions != nil {
		exceptions = *s.exceptions
	}
	define(exceptions, "__EXCEPTIONS", "1")
	return b.String()
}

// strictAlign says that the command asks for -mstrict-align.
var strictAlign bool

// alignMacros takes __ARM_FEATURE_UNALIGNED away under -mstrict-align, so that
// code which asks takes its aligned path: gaston's code is the same either way.
// GCC 13 keeps the macro.
func alignMacros() string {
	if strictAlign {
		return "#undef __ARM_FEATURE_UNALIGNED\n"
	}
	return ""
}
