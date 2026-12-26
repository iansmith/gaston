package main

import (
	"bytes"
	"slices"
	"strings"
)

// strfold.go: the string builtins of constants, which gcc computes: the call
// "__builtin_strlen("abc")" is an integer constant expression.
//
// The strings are literals, and arrays of characters with static storage that
// are const and have an initializer. What returns a pointer into its argument
// ("__builtin_strchr("abc", 'b')") is no integer constant expression, but it
// may initialize a static object. A call of the library function by its own
// name may too, which ISO C does not require: gcc has a pedantic warning.
//
// The comparisons give -1, 0 and 1, as those of gcc do. Only strncmp gives in
// GCC 13 whatever the function of the host returns.

// stringArgs says what arguments a string builtin has: 's' a string, 'm' bytes
// that need not end, 'n' an integer.
var stringArgs = map[string]string{
	"strlen": "s", "strcmp": "ss", "strncmp": "ssn", "memcmp": "mmn", "bcmp": "mmn", "strspn": "ss", "strcspn": "ss",
	"strchr": "sn", "strrchr": "sn", "index": "sn", "rindex": "sn", "strstr": "ss", "strpbrk": "ss", "memchr": "mnn",
}

// foldString computes the string builtin name, given its strings, without the
// characters that end them, and its integers. Where the builtin returns a
// pointer into its first argument, the value is the offset there, or -1 for a
// null pointer.
func foldString(name string, s [2][]byte, n [2]int64) (value int, pointer, ok bool) {
	a, b := s[0], s[1]
	first := func(a []byte, n int64) []byte { return a[:min(uint64(n), uint64(len(a)))] }
	// span returns the number of characters at the start of a that are in b,
	// or are not.
	span := func(in bool) int {
		i := slices.IndexFunc(a, func(c byte) bool { return (bytes.IndexByte(b, c) >= 0) != in })
		if i < 0 {
			return len(a)
		}
		return i
	}
	switch name {
	case "strlen":
		return len(a), false, true
	case "strcmp":
		return bytes.Compare(a, b), false, true
	case "strncmp":
		return bytes.Compare(first(a, n[0]), first(b, n[0])), false, true
	case "memcmp", "bcmp":
		return bytes.Compare(first(a, n[0]), first(b, n[0])), false, uint64(n[0]) <= uint64(min(len(a), len(b)))
	case "strspn":
		return span(true), false, true
	case "strcspn":
		return span(false), false, true
	case "strchr", "index":
		if byte(n[0]) == 0 {
			return len(a), true, true
		}
		return bytes.IndexByte(a, byte(n[0])), true, true
	case "strrchr", "rindex":
		if byte(n[0]) == 0 {
			return len(a), true, true
		}
		return bytes.LastIndexByte(a, byte(n[0])), true, true
	case "strstr":
		return bytes.Index(a, b), true, true
	case "strpbrk":
		if i := span(false); i < len(a) {
			return i, true, true
		}
		return -1, true, true
	case "memchr":
		i := bytes.IndexByte(first(a, n[1]), byte(n[0]))
		return i, true, i >= 0 || uint64(n[1]) <= uint64(len(a))
	}
	return 0, false, false
}

// evalStringBuiltin evaluates the call n of a string builtin.
func (st *symTable) evalStringBuiltin(n *Node) (constVal, bool) {
	none := constVal{}
	name, builtin := strings.CutPrefix(n.Name, builtinPrefix)
	args := stringArgs[name]
	if args == "" || len(n.Children) != len(args) || !builtin && !st.libraryCall(name) {
		return none, false
	}
	defer func(no, read bool) { st.noAddrs, st.constObjects = no, read }(st.noAddrs, st.constObjects)
	pointers := st.constObjects || st.foldMore
	st.noAddrs, st.constObjects = false, false // gcc reads no const pointer here
	var s [2][]byte
	var ints [2]int64
	var str constVal // the first argument
	for i, c := range n.Children {
		v, ok := st.evalConst(c)
		if !ok || v.isFP || v.cplx {
			return none, false
		}
		if args[i] == 'n' {
			if v.isAddr() {
				return none, false
			}
			ints[strings.Count(args[:i], "n")] = v.ival
			continue
		}
		text, ok := st.constChars(v)
		if end := bytes.IndexByte(text, 0); ok && args[i] == 's' {
			ok = end >= 0
			text = text[:max(end, 0)]
		}
		if !ok {
			return none, false
		}
		if s[i] = text; i == 0 {
			str = v
		}
	}
	value, pointer, ok := foldString(name, s, ints)
	switch {
	case !ok || pointer && !pointers:
		return none, false
	case pointer && value < 0:
		return none, true // null
	case pointer:
		str.ival += int64(value)
		return str, true
	}
	return constVal{ival: int64(value)}, true
}

// libraryCall reports whether a call of name, the name of a library function,
// is folded: that is so in the initializer of a static object and where an
// integer constant is due, if the function is the one that gcc has built in.
func (st *symTable) libraryCall(name string) bool {
	sig := st.funcs[name]
	if !st.constObjects && !st.foldMore || !plainBuiltin(name) || st.replaced[name] || sig == nil || sig.IsStatic || sig.typ != nil && !declaresBuiltin(name, sig.typ) {
		return false
	}
	st.foldedCall = true
	return true
}

// constChars returns the characters from where v points to the end of the
// literal, or of the known part of the array, that it points into.
func (st *symTable) constChars(v constVal) ([]byte, bool) {
	var all []byte
	switch {
	case v.lit != nil:
		if !isByteStr(v.lit) {
			return nil, false
		}
		all = append([]byte(v.lit.Name), 0)
	case v.sym != "":
		// gcc reads no static object of a block here, __func__ included.
		e := st.globals[v.sym]
		if e == nil || st.locals[v.sym] != nil || !e.isGlobal || elemQuals(e.ct)&qualConst == 0 || elemQuals(e.ct)&qualVolatile != 0 {
			return nil, false
		}
		plan := st.constPlan(e)
		if plan == nil {
			return nil, false
		}
		all = plan.chars(e.ct, st)
	}
	if v.ival < 0 || v.ival >= int64(len(all)) {
		return nil, false
	}
	return all[v.ival:], true
}

// maxFoldedChars bounds the objects that chars looks at.
const maxFoldedChars = 1 << 16

// chars returns the bytes of the object of type ct that the folded plan
// initializes, up to the first that is no character with a known value.
func (plan *initPlan) chars(ct *CType, st *symTable) []byte {
	size, _, err := layoutOf(ct, st.structDefs)
	if err != nil || size > maxFoldedChars {
		return nil
	}
	all, end := make([]byte, size), size
	for _, l := range plan.Leaves {
		lo, hi := l.bits(st)
		off, n := lo/8, (hi-lo)/8
		switch {
		case l.IsStr && isByteStr(l.Expr) && l.Count == 0:
			clear(all[off : off+n])
			copy(all[off:off+n], l.Expr.Name)
		case n == 1 && l.Bits == nil && l.Count == 0 && l.Const != nil:
			all[off] = byte(l.Const.ival)
		default:
			end = min(end, off)
		}
	}
	return all[:end]
}

// planAhead folds the initializer of the static object e while parsing. The
// initializer has to be made of literals alone: a name in it could mean
// another object here than where e was declared.
func (st *symTable) planAhead(e *symEntry) {
	decl := e.decl
	if decl == nil || e.planned || decl.Kind != KindVarDecl || len(decl.Children) == 0 || decl.TypeofExpr != nil || !literalsOnly(decl.Children[0]) {
		return
	}
	e.planned = true
	c := *decl
	var errs []string
	if plan := planInit(&c, decl.Children[0].clone(), true, st, &errs); len(errs) == 0 {
		e.init = plan
	}
}

// literalsOnly reports whether the initializer n names nothing.
func literalsOnly(n *Node) bool {
	switch n.Kind {
	case KindNum, KindCharLit, KindFNum, KindStrLit, KindInitList, KindInitEntry, KindUnary, KindBinOp:
		return !slices.ContainsFunc(n.Children, func(c *Node) bool { return !literalsOnly(c) })
	}
	return false
}
