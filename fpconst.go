package main

import (
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

// fpconst.go — floating-point constants and the builtins that are constants.
//
// What is computed at translation time follows gcc -frounding-math, the flag
// musl and libc-test are built with. A program can observe the exception flags
// and the rounding mode, so an operation that raises a flag has to run:
//
//   - inf, huge_val, nan and nans builtins, literals and their negation are
//     constants;
//   - a conversion of a constant between arithmetic types is done here if it is
//     exact, or if it goes to an integer type;
//   - a comparison of two constants is done here;
//   - every other operation on constants runs, 1.0/0.0 and 0.0/0.0 included
//     (Annex F, F.8.4). For an exact one that makes no difference: it raises
//     nothing and gives the same value.
//
// The initializer of an object with static storage duration has no run time:
// all of it is computed here, in round-to-nearest, and raises nothing.

// quietNaN is the NaN that the hardware and gcc produce for an invalid
// operation. math.NaN has another payload.
var quietNaN = math.Float64frombits(0x7FF8000000000000)

// roundFP rounds a double to the floating type kind.
func roundFP(v float64, kind TypeKind) float64 {
	if kind == TypeFloat {
		return float64(float32(v))
	}
	return v
}

// foldFP computes "a op b", op one of + - * /, in the floating type kind, for a
// static initializer. The result is the one of gcc's own arithmetic (real.cc),
// whose NaN for an invalid product or quotient is not the hardware's: it has
// the signs of the operands multiplied. A NaN operand is the result, the left
// one first.
func foldFP(op string, kind TypeKind, a, b float64) float64 {
	quiet := func(v float64) float64 {
		return roundFP(math.Float64frombits(math.Float64bits(v)|1<<51), kind)
	}
	switch {
	case math.IsNaN(a):
		return quiet(a)
	case math.IsNaN(b):
		return quiet(b)
	}
	var v float64
	switch op {
	case "+":
		v = a + b
	case "-":
		v = a - b
	case "*":
		v = a * b
	case "/":
		v = a / b
	}
	if math.IsNaN(v) {
		// 0*inf, 0/0 and inf/inf; inf - inf is positive.
		return math.Copysign(quietNaN, sign(op != "+" && op != "-" && math.Signbit(a) != math.Signbit(b)))
	}
	return roundFP(v, kind)
}

// sign returns -1 if negative, else 1.
func sign(negative bool) float64 {
	if negative {
		return -1
	}
	return 1
}

// fnumNode builds the floating constant v, whose suffix selected the type kind.
// With the suffix L that is the long double of the mode, a double under
// -mlong-double-64.
func fnumNode(pos srcPos, v float64, kind TypeKind) *Node {
	n := &Node{Pos: pos, Kind: KindFNum, FVal: v, Type: kind}
	if kind == TypeLongDouble {
		setType(n, longDoubleCType())
	}
	return n
}

// fpBuiltinType returns the type selected by the suffix of a builtin's name.
func fpBuiltinType(suffix string) (TypeKind, bool) {
	switch suffix {
	case "":
		return TypeDouble, true
	case "f":
		return TypeFloat, true
	case "l":
		return longDoubleCType().Kind, true
	}
	return TypeVoid, false
}

// foldFPBuiltin turns a call of __builtin_inf, __builtin_huge_val,
// __builtin_nan or __builtin_nans (or their f and l forms) into a literal. It
// reports whether n was such a call.
func foldFPBuiltin(n *Node, errs *[]string) bool {
	for _, b := range []struct {
		prefix     string
		args       int
		signalling bool
	}{
		{"__builtin_inf", 0, false},
		{"__builtin_huge_val", 0, false},
		{"__builtin_nans", 1, true}, // before its prefix __builtin_nan
		{"__builtin_nan", 1, false},
	} {
		suffix, ok := strings.CutPrefix(n.Name, b.prefix)
		if !ok {
			continue
		}
		t, ok := fpBuiltinType(suffix)
		if !ok {
			continue
		}
		v := math.Inf(1)
		if len(n.Children) != b.args {
			*errs = append(*errs, fmt.Sprintf("'%s' expects %d args, got %d", n.Name, b.args, len(n.Children)))
		} else if b.args == 1 {
			if v, ok = nanValue(n.Children[0], t, b.signalling); !ok {
				*errs = append(*errs, fmt.Sprintf("argument of '%s' is not a string literal holding a number", n.Name))
			}
		}
		n.Kind, n.Type, n.FVal = KindFNum, t, v
		n.Name, n.Children = "", nil
		return true
	}
	return false
}

// nanValue returns the NaN whose payload is given by a string literal, read
// like the argument of strtoull; the empty string is payload 0. The payload of
// a float is kept where conversion to double puts it.
func nanValue(arg *Node, t TypeKind, signalling bool) (float64, bool) {
	if arg.Kind != KindStrLit {
		return 0, false
	}
	var payload uint64
	if s := strings.TrimRight(arg.Name, "\x00"); s != "" {
		var err error
		if payload, err = strconv.ParseUint(s, 0, 64); err != nil || strings.Contains(s, "_") {
			return 0, false
		}
	}
	const quietBit = 1 << 51
	if t == TypeFloat {
		payload <<= 29
	}
	payload &= quietBit - 1
	switch {
	case !signalling:
		payload |= quietBit
	case payload == 0:
		payload = quietBit >> 1
	}
	return math.Float64frombits(0x7FF<<52 | payload), true
}

// fpPrecision returns the number of significant bits of floating-point type t.
func fpPrecision(t TypeKind) int {
	if t == TypeFloat {
		return 24
	}
	return 53 // long double has the precision of double
}

// intFitsFP reports whether floating-point type to has the value of the
// canonical integer v exactly.
func intFitsFP(v int64, unsigned bool, to TypeKind) bool {
	u := uint64(v)
	if !unsigned && v < 0 {
		u = -u
	}
	return bits.Len64(u)-bits.TrailingZeros64(u) <= fpPrecision(to)
}

// fpCompare evaluates a comparison operator on two constants.
func fpCompare(op string, a, b float64) bool {
	switch op {
	case "<":
		return a < b
	case "<=":
		return a <= b
	case ">":
		return a > b
	case ">=":
		return a >= b
	case "==":
		return a == b
	case "!=":
		return a != b
	}
	panic("not a comparison: " + op)
}
