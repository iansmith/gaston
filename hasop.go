package main

import (
	"fmt"
	"strconv"
	"strings"
)

// hasop.go — the operators __has_builtin, __has_attribute, __has_c_attribute
// and __has_cpp_attribute of the preprocessor. gcc 13 has them as macros that
// work in #if and in ordinary text, with the operand macro-expanded; a header
// asks them whether to use a built-in function or an attribute, and takes
// its own fallback if the answer is 0.
//
// The answers are gcc 13's where gaston has what is asked for, and 0 where it
// does not: a program that believes a 1 uses the thing. So a name that gcc
// has and gaston lacks answers 0, and no name answers more than gcc says
// (TestHasBuiltin and TestHasAttribute compare with gcc's answers, and compile
// a use of everything that is claimed).

// ownBuiltins are the built-in functions that gaston has itself, without
// "__builtin_": the ones that are not a library function by another name
// (libraryDecls) and not an atomic operation (atomicBuiltins). Two that gaston
// has are not here because gcc answers 0 for them: __builtin_va_arg and
// __builtin_complex.
var ownBuiltins = attrSet(
	"add_overflow", "add_overflow_p", "assume_aligned", "bswap16", "bswap32", "bswap64",
	"choose_expr", "convertvector", "classify_type", "clear_padding", "clrsb", "clrsbl", "clrsbll", "clz", "clzl", "clzll",
	"constant_p", "ctz", "ctzl", "ctzll", "dynamic_object_size", "expect",
	"expect_with_probability", "extract_return_addr", "fpclassify", "frame_address", "frob_return_addr", "has_attribute", "huge_val", "huge_valf", "huge_valf16",
	"huge_vall", "inf", "inff", "inff16", "infl", "isfinite", "isgreater", "isgreaterequal", "isinf_sign",
	"isless", "islessequal", "islessgreater", "isnormal", "isunordered", "longjmp", "mul_overflow",
	"mul_overflow_p", "nanf16", "nans", "nansf", "nansf16", "nansf16b", "nansl", "object_size", "offsetof", "parity", "parityl",
	"parityll", "popcount", "popcountl", "popcountll", "prefetch", "return_address",
	"sadd_overflow", "saddl_overflow", "saddll_overflow", "smul_overflow", "smull_overflow",
	"setjmp", "shuffle", "shufflevector", "smulll_overflow", "ssub_overflow", "stack_restore", "stack_save", "ssubl_overflow", "ssubll_overflow", "sub_overflow",
	"sub_overflow_p", "trap", "types_compatible_p", "uadd_overflow", "uaddl_overflow",
	"uaddll_overflow", "umul_overflow", "umull_overflow", "umulll_overflow", "unreachable",
	"usub_overflow", "usubl_overflow", "usubll_overflow", "va_copy", "va_end", "va_start",
	"iceil", "iceilf", "iceill", "ifloor", "ifloorf", "ifloorl", "irint", "irintf", "irintl",
	"iround", "iroundf", "iroundl", "lceil", "lceilf", "lceill", "lfloor", "lfloorf", "lfloorl",
	"llceil", "llceilf", "llceill", "llfloor", "llfloorf", "llfloorl", "powi", "powif", "powil",
)

// hasBuiltin is the answer of __has_builtin(name): whether a call of name is
// a call of a built-in function. That holds for the __builtin_ names always,
// and for the name of a library function where gcc has it built in under the
// options and the standard in force (plainBuiltin).
func hasBuiltin(name string) bool {
	if own, ok := strings.CutPrefix(name, builtinPrefix); ok && ownBuiltins[own] {
		return true
	}
	if _, ok := librarySymbol(name); ok {
		return true
	}
	if b := atomicBuiltins[name]; b != nil {
		return b.size != 16 || b.sync // every call of an __atomic_ name for 16 bytes is an error: atomicObject
	}
	return plainBuiltin(name)
}

// standardAttributes are the attributes of the C standard that gcc 13 has,
// with the value that all three attribute operators have for each: the date
// of the paper. "[[nodiscard]]" and the others are accepted here, and say
// nothing that changes a program.
var standardAttributes = map[string]int{
	"deprecated": 201904, "fallthrough": 201910, "maybe_unused": 202106,
	"nodiscard": 202003, "noreturn": 202202, "_Noreturn": 202202,
}

// hasAttribute is the answer of the attribute operator op for the attribute
// name in the scope scope ("gnu" in "gnu::weak"), "" if it has none.
//
// Without a scope, __has_attribute is about __attribute__((name)): 1 for an
// attribute that gaston acts on (attrKinds) and for one that it drops because
// a program means the same without it (ignoredAttrs), and 0 for the ones that
// are an error because it does not (unsupportedAttrs) and for a name that is
// no attribute. gcc's __has_cpp_attribute answers the same in C.
// __has_c_attribute is about "[[name]]", where only the standard's attributes
// have no scope.
//
// With the scope "gnu" all three are about "[[gnu::name]]", which means what
// __attribute__((name)) means (stdattr.go): the answer is that of
// __has_attribute without a scope, 1 or 0, also for a name that the standard
// has too. A strict standard before C2X has no "::": gcc reads two colons
// there and answers 0, though it takes the attribute. Any other scope is 0.
func hasAttribute(op, scope, name string) int {
	if n := len(name); n > 4 && strings.HasPrefix(name, "__") && strings.HasSuffix(name, "__") {
		name = name[2 : n-2]
	}
	_, acts := attrKinds[name]
	gnu := acts || name == "mode" || name == "vector_size" || ignoredAttrs[name] || macosAttr(name)
	switch {
	case scope == "gnu" || scope == "__gnu__":
		if gnu && !(cStd.strict && cStd.version < c2x) {
			return 1
		}
		return 0
	case scope != "":
		return 0
	case standardAttributes[name] != 0:
		return standardAttributes[name]
	case op != "__has_c_attribute" && gnu:
		return 1
	}
	return 0
}

// hasOperatorValue evaluates the operator op on its operand arg, the tokens
// between its parentheses after macro expansion. The errors are gcc's.
func hasOperatorValue(op string, arg []ppTok) (int, error) {
	if len(arg) == 0 || arg[0].kind != ppIdent {
		return 0, fmt.Errorf("macro %q requires an identifier", op)
	}
	name, rest := arg[0].text, arg[1:]
	if op == "__has_builtin" {
		if len(rest) > 0 {
			return 0, fmt.Errorf("expected ')' after %q", name)
		}
		if hasBuiltin(name) {
			return 1, nil
		}
		return 0, nil
	}
	scope := ""
	if colons := scopeColons(rest); colons > 0 {
		if rest = rest[colons:]; len(rest) == 0 || rest[0].kind != ppIdent {
			return 0, fmt.Errorf("attribute identifier required after scope")
		}
		scope, name, rest = name, rest[0].text, rest[1:]
	}
	if len(rest) > 0 {
		return 0, fmt.Errorf("missing ')' after %q", op)
	}
	return hasAttribute(op, scope, name), nil
}

// scopeColons returns the number of tokens that the "::" at the start of toks
// is, 0 if there is none.
func scopeColons(toks []ppTok) int {
	switch {
	case len(toks) > 0 && toks[0].is("::"):
		return 1
	case len(toks) > 1 && toks[0].is(":") && toks[1].is(":") && toks[1].ws == "":
		return 2
	}
	return 0
}

// hasOperand reads the operand of the operator op, whose name has just been
// read: the tokens between the parentheses that follow, macro-expanded.
func (p *preprocessor) hasOperand(op ppTok) ([]ppTok, error) {
	defer func(saved bool) { p.operand = saved }(p.operand)
	p.operand = true
	open := p.next()
	if !open.is("(") {
		if open.kind != ppEOF {
			p.pushTokens([]ppTok{open}, nil)
		}
		return nil, fmt.Errorf("missing '(' after %q", op.text)
	}
	var arg []ppTok
	for depth := 0; ; {
		t := p.next()
		switch {
		case t.kind == ppEOF && op.text == "__has_builtin" && len(arg) == 1 && arg[0].kind == ppIdent:
			return nil, fmt.Errorf("expected ')' after %q", arg[0].text)
		case t.kind == ppEOF && len(arg) > 0:
			return nil, fmt.Errorf("missing ')' after %q", op.text)
		case t.kind == ppEOF:
			return nil, fmt.Errorf("macro %q requires an identifier", op.text)
		case t.is(")") && depth == 0:
			return arg, nil
		case t.is(")"):
			depth--
		case t.is("("):
			depth++
		}
		arg = append(arg, t)
	}
}

// hasOperator replaces the operator op and its operand in ordinary text by
// the answer. An operand that is wrong is an error, and the answer 0. (In the
// expression of #if expandCondition does the same.)
func (p *preprocessor) hasOperator(op ppTok) {
	arg, err := p.hasOperand(op)
	val := 0
	if err == nil {
		val, err = hasOperatorValue(op.text, arg)
	}
	if err != nil {
		p.errorAt(op.line, "%v", err)
	}
	op.kind, op.text = ppNumber, strconv.Itoa(val)
	p.pushTokens([]ppTok{op}, nil)
}
