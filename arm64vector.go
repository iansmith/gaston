// arm64vector.go — the A64 instructions of the operators on vectors
// (vectorgen.go).
package main

import (
	"fmt"
	"strings"
)

// arrangement returns the suffix of a vector register with bytes bytes of
// elements of size bytes: "4s".
func arrangement(bytes, size int) string {
	return fmt.Sprintf("%d%c", bytes/size, "bhsd"[log2(size)])
}

func log2(n int) int {
	k := 0
	for ; n > 1; n >>= 1 {
		k++
	}
	return k
}

// simdOperators are the instructions of the operators on two vectors, for
// signed integers, unsigned integers and floating-point elements: "%" stands
// for the arrangement, and "@" for that of the same register as bytes. The
// operands are v0 and v1.
var simdOperators = map[string][3]string{
	"+":  {"add v0.%, v0.%, v1.%", "add v0.%, v0.%, v1.%", "fadd v0.%, v0.%, v1.%"},
	"-":  {"sub v0.%, v0.%, v1.%", "sub v0.%, v0.%, v1.%", "fsub v0.%, v0.%, v1.%"},
	"*":  {"mul v0.%, v0.%, v1.%", "mul v0.%, v0.%, v1.%", "fmul v0.%, v0.%, v1.%"},
	"/":  {"", "", "fdiv v0.%, v0.%, v1.%"},
	"&":  {"and v0.@, v0.@, v1.@", "and v0.@, v0.@, v1.@", ""},
	"|":  {"orr v0.@, v0.@, v1.@", "orr v0.@, v0.@, v1.@", ""},
	"^":  {"eor v0.@, v0.@, v1.@", "eor v0.@, v0.@, v1.@", ""},
	"<<": {"sshl v0.%, v0.%, v1.%", "ushl v0.%, v0.%, v1.%", ""},
	">>": {"neg v1.%, v1.%; sshl v0.%, v0.%, v1.%", "neg v1.%, v1.%; ushl v0.%, v0.%, v1.%", ""},
	"==": {"cmeq v0.%, v0.%, v1.%", "cmeq v0.%, v0.%, v1.%", "fcmeq v0.%, v0.%, v1.%"},
	"!=": {"cmeq v0.%, v0.%, v1.%; not v0.@, v0.@", "cmeq v0.%, v0.%, v1.%; not v0.@, v0.@", "fcmeq v0.%, v0.%, v1.%; not v0.@, v0.@"},
	">":  {"cmgt v0.%, v0.%, v1.%", "cmhi v0.%, v0.%, v1.%", "fcmgt v0.%, v0.%, v1.%"},
	">=": {"cmge v0.%, v0.%, v1.%", "cmhs v0.%, v0.%, v1.%", "fcmge v0.%, v0.%, v1.%"},
	"<":  {"cmgt v0.%, v1.%, v0.%", "cmhi v0.%, v1.%, v0.%", "fcmgt v0.%, v1.%, v0.%"},
	"<=": {"cmge v0.%, v1.%, v0.%", "cmhs v0.%, v1.%, v0.%", "fcmge v0.%, v1.%, v0.%"},

	"unary -": {"neg v0.%, v0.%", "neg v0.%, v0.%", "fneg v0.%, v0.%"},
	"unary ~": {"not v0.@, v0.@", "not v0.@, v0.@", ""},
}

// simdOperator returns the instructions of the operator op for bytes bytes of
// elements of the type kind, "" if there are none.
func simdOperator(op string, kind TypeKind, bytes int) string {
	size, _ := scalarSize(kind)
	if size > 8 || bytes < 8 || isHalf(kind) || op == "*" && size == 8 && !isFPType(kind) {
		return ""
	}
	class := 0
	switch {
	case isFPType(kind):
		class = 2
	case partUnsigned(kind):
		class = 1
	}
	text := simdOperators[op][class]
	text = strings.ReplaceAll(text, "@", arrangement(bytes, 1))
	if bytes == size { // one element: the register as a scalar, "d0"
		for _, r := range []string{"0", "1"} {
			text = strings.ReplaceAll(text, "v"+r+".%", "d"+r)
		}
	}
	return strings.ReplaceAll(text, "%", arrangement(bytes, size))
}

// splatText returns the instruction that makes a vector of bytes bytes of
// copies of an element of the type kind, "" if there is none.
func splatText(kind TypeKind, bytes int) string {
	size, _ := scalarSize(kind)
	switch {
	case size > 8 || bytes < 8 || bytes == size:
		return ""
	case isFPType(kind):
		return fmt.Sprintf("dup v0.%s, v0.%c[0]", arrangement(bytes, size), "bhsd"[log2(size)])
	}
	return fmt.Sprintf("dup v0.%s, %c0", arrangement(bytes, size), "wwwx"[log2(size)])
}
