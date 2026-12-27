package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// warnopts.go: what -w, -Werror and the -W options make of a warning. The
// checks report a message; its class, GCC's name for it, is read off the
// message here, so that the checks need no knowledge of the options.

type warningOptions struct {
	inhibit bool            // -w
	all     bool            // -Werror
	on      map[string]bool // -Wname and -Wno-name
	asError map[string]bool // -Werror=name and -Wno-error=name
}

// warnOpts holds the options of the command line.
var warnOpts warningOptions

// systemHeaders are the files whose warnings are not shown, as with GCC. The
// tests compile files side by side.
var systemHeaders headerSet

// headerSet has, for each file, the line from which it is a system header: 0,
// or behind its own pragma (pragmacpp.go).
type headerSet struct{ from sync.Map }

func (h *headerSet) add(file string, from int) { h.from.LoadOrStore(file, from) }

func (h *headerSet) line(file string) (from int, ok bool) {
	v, ok := h.from.Load(file)
	from, _ = v.(int)
	return from, ok
}

// gastonWarnings are the names of warnings that GCC does not have.
//
//   - default-runtime-wide-format: a printf or scanf of the default runtime
//     whose format asks for wide characters (wideformat.go).
const gastonWarnings = "default-runtime-wide-format"

// warningClasses names the warnings by a part of their text. A warning that is
// not here has no name in GCC either: only -w and -Werror change it.
var warningClasses = []struct{ text, class string }{
	{"does not convert wide characters", "default-runtime-wide-format"},
	{"#warning", "cpp"},
	{"invalid #pragma", "pragmas"},
	{"#pragma pack", "pragmas"},
	{"#pragma GCC visibility", "pragmas"},
	{"alignment must be a small power of two", "pragmas"},
	{"attribute directive ignored", "attributes"},
	{"attribute does not apply to types", "attributes"},
	{"initializer element is not a constant expression", "pedantic"},
	{"ISO C forbids subscripting 'register' array", "pedantic"},
	{"implicit declaration of function", "implicit-function-declaration"},
	{"incompatible implicit declaration of built-in function", "builtin-declaration-mismatch"},
	{"defaults to 'int'", "implicit-int"},
	{"'return' with no value", "return-type"},
	{"'return' with a value", "return-type"},
	{"ISO C forbids 'return' with expression", "pedantic"},
	{"cannot have a variably modified type", "pedantic"},
	{"obsolete use of designated initializer", "pedantic"},
	{"empty declaration of 'enum' type", "pedantic"},
	{"promoted argument", "pedantic"},
	{"trigraph ??", "trigraphs"},
	{"multi-character character constant", "multichar"},
	{"deprecated GCC extension", "deprecated"},
	{"are a deprecated extension", "deprecated"},
	{"extra tokens at end of #else", "endif-labels"},
	{"extra tokens at end of #endif", "endif-labels"},
	{"of incompatible pointer types", "incompatible-pointer-types"},
	{"pointer type mismatch in conditional expression", "incompatible-pointer-types"},
	{"of non-pointer to pointer type", "int-conversion"},
	{"of pointer to non-pointer type", "int-conversion"},
	{"pointer/integer type mismatch", "int-conversion"},
	{"differ in signedness", "pointer-sign"},
	{"due to enum/integer mismatch", "enum-int-mismatch"},
	{"qualifier from pointer target type", "discarded-qualifiers"},
	{"function pointer and 'void *'", "pedantic"},
	{"are 'void *' and a pointer to another type", "pedantic"},
	{"conditional expr with only one void side", "pedantic"},
	{"invalid application of", "pointer-arith"},
	{"used in arithmetic", "pointer-arith"},
	{"used in subtraction", "pointer-arith"},
	{"conflicting types for built-in function", "builtin-declaration-mismatch"},
	{"arguments to built-in function", "builtin-declaration-mismatch"},
	{"declared as non-function", "builtin-declaration-mismatch"},
	{"initialization of a flexible array member", "pedantic"},
	{"initializer element is not constant", "pedantic"},
	{"a shift by the width of the type or more", "pedantic"},
	{"an operation in it overflows", "pedantic"},
	{"ordered comparison of pointer with integer zero", "extra"},
	{"' attribute ignored", "attributes"},
	{"' attribute on function returning 'void'", "attributes"},
	{"union cannot be made transparent", "attributes"},
	{"ISO C prohibits argument conversion to union type", "pedantic"},
	{"ignoring attribute '", "attributes"},
	{"' declared weak", "attributes"},
	{"attribute at top level", "attributes"},
	{"attribute can only be applied to", "attributes"},
	{"with void return type", "attributes"},
	{"function might not be inlinable", "attributes"},
	{"ignoring return value of", "unused-result"},
	{"attribute not followed by ';'", "attributes"},
	{"type attributes ignored after type is already defined", "attributes"},
	{"ignoring attributes applied to", "attributes"},
	{parameterBrackets, "attributes"},
	{nullStatement, "attributes"},
	{attrsOfLabel, "attributes"},
	{"case label value is less than minimum value for type", "switch-outside-range"},
	{"case label value exceeds maximum value for type", "switch-outside-range"},
	{"in case label range", "switch-outside-range"},
	{"division by zero", "div-by-zero"},
	{"shift count is negative", "shift-count-negative"},
	{"shift count >= width of type", "shift-count-overflow"},
	{"conversion from '", "overflow"},
	{"integer overflow in expression", "overflow"},
	{"floating constant exceeds range", "overflow"},
	{"floating constant truncated to zero", "overflow"},
	{"overflow in constant expression", "overflow"},
	{"function returns address of", "return-local-addr"},
	{"'sizeof' on array function parameter", "sizeof-array-argument"},
}

func warningClass(msg string) string {
	for _, c := range warningClasses {
		if strings.Contains(msg, c.text) {
			return warnOpts.classIn(msg, c.class)
		}
	}
	return ""
}

// warningClass is that of msg where st is checking: GCC has another name for a
// qualifier that an array loses.
func (st *symTable) warningClass(msg string) string {
	class := warningClass(msg)
	if class == "discarded-qualifiers" && st.arrayQuals {
		class = "discarded-array-qualifiers"
	}
	return class
}

// parse reads a -W option, without its dash.
func (w *warningOptions) parse(opt string) error {
	opt = commentsOption(opt)
	if w.on == nil {
		w.on, w.asError = map[string]bool{}, map[string]bool{}
	}
	// A value goes only with the names that gcc gives one: -Wall=1 is as
	// unknown as -Wfoo. The value itself is not checked.
	known := func(name string) bool {
		if base, _, valued := strings.Cut(name, "="); valued {
			return gccWarnings[base+"="]
		}
		return gccWarnings[name] || slices.Contains(strings.Fields(gastonWarnings), name)
	}
	switch {
	case opt == "w":
		w.inhibit = true
	case opt == "Werror":
		w.all = true
	case opt == "Wno-error":
		w.all = false
	case strings.HasPrefix(opt, "Werror=") || strings.HasPrefix(opt, "Wno-error="):
		_, name, _ := strings.Cut(opt, "=")
		if !known(name) {
			return fmt.Errorf("'-%s': no option '-W%s'", opt, name)
		}
		isError := !strings.HasPrefix(opt, "Wno-")
		w.asError[name] = isError
		if isError {
			w.on[name] = true
			w.spread(name)
		}
	// An unknown -Wno- name is taken, but no -Wno- form of gcc's own names
	// has a value.
	case strings.HasPrefix(opt, "Wno-"):
		name, _, valued := strings.Cut(opt[len("Wno-"):], "=")
		if valued && known(name) {
			return fmt.Errorf("unrecognized command-line option '-%s'", opt)
		}
		w.on[opt[len("Wno-"):]] = false
	// The old spelling of -Wlarger-than=N.
	case strings.HasPrefix(opt, "Wlarger-than-"):
		w.on["larger-than"] = true
	case known(opt[1:]):
		w.on[opt[1:]] = true
	default:
		return fmt.Errorf("unrecognized command-line option '-%s'", opt)
	}
	return nil
}

// offByDefault are the classes that GCC 13 gives only when asked, each with the
// options besides its own name that ask: GCC's -Wall and -pedantic, as far as
// they concern the warnings that gaston has. -Wextra adds one, which is its
// own. Every other class is on.
var offByDefault = map[string][]string{
	"pointer-sign":      {"all", "pedantic"},
	"enum-int-mismatch": {"all"},
	"pointer-arith":     {"pedantic"},
	"pedantic":          nil,
	"extra":             {"pedantic"},
}

// enabled reports whether the options ask for the warnings of class. What
// names the class goes before what names a group.
func (w *warningOptions) enabled(class string) bool {
	if on, set := w.named(class); set {
		return on
	}
	groups, off := offByDefault[class]
	if !off || slices.ContainsFunc(groups, func(g string) bool { return w.on[g] }) {
		return true
	}
	// -pedantic-errors asks for what -pedantic does, unless a later
	// -Wno-pedantic took that back.
	_, set := w.on["pedantic"]
	return !set && pedanticErrors && (class == "pedantic" || slices.Contains(groups, "pedantic"))
}

// decide says whether a warning of class is shown, and whether it is an error.
// Whatever is shown as a warning is an error with -Werror.
func (w *warningOptions) decide(class string) (show, isError bool) {
	if w.inhibit || !w.enabled(class) {
		return false, false
	}
	if isError, set := w.forced(class); set {
		return true, isError
	}
	// GCC's signedness complaint is one that ISO C requires.
	if class == "pointer-sign" && w.asError["pedantic"] {
		return true, true
	}
	return true, w.all
}

// pedanticError reports whether, with -pedantic-errors, a diagnostic of class
// that ISO C requires is an error. The option makes errors of the warnings
// that are given: -w, -Wno-name and -Wno-error=name act on it as on any other.
func (w *warningOptions) pedanticError(class string) bool {
	if w.inhibit || !w.enabled(class) {
		return false
	}
	switch class {
	case "pointer-sign":
		return true // GCC 13 keeps it an error after -Wno-error=pointer-sign
	case "discarded-array-qualifiers":
		if cStd.version < c2x {
			return false // its error is that of the pedantic message beside it
		}
	}
	isError, set := w.forced(class)
	return !set || isError
}

// lenient reports that the options make a warning of what is an error without
// them: -Wno-error=name or -Wno-name.
func (w *warningOptions) lenient(class string) bool {
	if class == "" {
		return false
	}
	on, set := w.on[class]
	isError, setError := w.asError[class]
	return set && !on || setError && !isError
}

// diagnostic returns the line to print for a warning of class about file, ""
// for none, and whether it is an error. tail follows the message.
func (w *warningOptions) diagnostic(class, file, prefix, msg, tail string) (line string, isError bool) {
	show, isError := w.decide(class)
	switch {
	case !show || systemDiagnostic(file, prefix):
		return "", false
	case !isError:
		return prefix + "warning: " + msg + tail, false
	case class == "":
		return prefix + "error: " + msg + " [-Werror]" + tail, true
	}
	return prefix + "error: " + msg + " [-Werror=" + class + "]" + tail, true
}
