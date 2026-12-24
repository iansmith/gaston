package main

import (
	"fmt"
	"sort"
	"strings"
)

// A profile turns csmith towards a part of the language. Its options follow
// those of -float and -packed, and checksums stay on, so that the two builds
// can be compared. csmith 2.3.0 has no 128-bit integers.
type profile struct {
	doc  string
	args []string
	// probs changes some of csmith's probabilities, in the format of
	// --dump-default-probabilities; what it leaves out keeps its default.
	probs string
	// cflags go to both compilers.
	cflags []string
}

var profiles = map[string]profile{
	"default": {doc: "csmith's own choices"},
	"bitfields": {doc: "many structs and unions, full of bit-fields",
		args: []string{"--max-struct-fields", "20", "--max-union-fields", "10", "--max-struct-nested-level", "4"},
		probs: "more_struct_union_type_prob=90\nbitfields_creation_prob=100\nbitfields_signed_prob=50\n" +
			"bitfield_in_normal_struct_prob=60\nscalar_field_in_full_bitfields_struct_prob=30\n" +
			"exhaustive_bitfield_prob=30\nstruct_as_ltype_prob=60\nunion_as_ltype_prob=60\n"},
	"arith": {doc: "integer arithmetic in deep expressions and blocks, without pointers, structs or unions",
		args: []string{"--no-pointers", "--no-structs", "--no-unions",
			"--max-expr-complexity", "30", "--max-block-depth", "5", "--max-block-size", "6"}},
	"calls": {doc: "many small functions with struct and union arguments and results",
		args: []string{"--max-funcs", "30", "--max-block-size", "2", "--max-block-depth", "3",
			"--max-expr-complexity", "20", "--arg-structs", "--return-structs", "--arg-unions", "--return-unions"},
		probs: "more_struct_union_type_prob=80\nstruct_as_ltype_prob=70\nunion_as_ltype_prob=50\n"},
	"pointers": {doc: "deep pointers into large arrays",
		args: []string{"--max-pointer-depth", "5", "--max-array-dim", "5", "--max-array-len-per-dim", "6"}},
	"volatile": {doc: "mostly volatile and const objects and fields",
		probs: "regular_volatile_prob=95\nfield_volatile_prob=80\nregular_const_prob=40\nfield_const_prob=40\n" +
			"access_once_var_prob=50\n"},
	"builtins": {doc: "inline functions and calls of builtins",
		args: []string{"--inline-function", "--inline-function-prob", "80",
			"--builtins", "--builtin-function-prob", "40"},
		// csmith takes all its builtins for x86's, and one of them is: the
		// rest cannot be asked for without it.
		cflags: []string{"-D__builtin_ia32_crc32qi(c,v)=((unsigned)(c)*31u+(unsigned char)(v))"}},
}

func profileHelp() string {
	var names []string
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "\n%s: %s", name, profiles[name].doc)
	}
	return b.String()
}
