package main

// The printf and scanf of the default runtime (libgastonc.a) do not know the l
// of %ls and %lc, nor %S and %C, and nothing says so when the program runs: see
// third-party/picolibc/README.md. Where the format is a string literal, the
// compiler says it.

import (
	"fmt"
	"strings"
)

// warnWideFormats is set where the program is for the default runtime: not with
// -musl, -nostdinc or -ffreestanding.
var warnWideFormats bool

// formatArgument are the printf and scanf functions of the archive, and which
// of their arguments is the format.
var formatArgument = map[string]int{
	"printf": 0, "vprintf": 0,
	"fprintf": 1, "vfprintf": 1, "sprintf": 1, "vsprintf": 1, "asprintf": 1, "vasprintf": 1,
	"snprintf": 2, "vsnprintf": 2,
	"scanf": 0, "vscanf": 0,
	"fscanf": 1, "vfscanf": 1, "sscanf": 1, "vsscanf": 1,
}

// wideConversion returns the first conversion of format that takes wide
// characters, as "%ls", "%lc", "%l[", "%S" or "%C", or "". scanf's formats
// differ in having sets and no precision, neither of which is in the way.
func wideConversion(format string, scanf bool) string {
	at := func(i int) byte {
		if i < len(format) {
			return format[i]
		}
		return 0
	}
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		if at(i) == '%' {
			continue
		}
		// Flags, width, precision and the number of an argument.
		for c := at(i); c != 0 && strings.IndexByte("-+ #0123456789.*$'", c) >= 0; c = at(i) {
			i++
		}
		length := i
		for c := at(i); c != 0 && strings.IndexByte("hljztLqm", c) >= 0; c = at(i) {
			i++
		}
		switch c := at(i); {
		case c == 'S' || c == 'C':
			return "%" + string(c)
		case strings.Contains(format[length:i], "l") && !strings.Contains(format[length:i], "ll") &&
			(c == 's' || c == 'c' || c == '['):
			return "%l" + string(c)
		}
		if scanf && at(i) == '[' {
			// What is in a set is no conversion; a ']' that comes first is
			// a member.
			i++
			if at(i) == '^' {
				i++
			}
			if at(i) == ']' {
				i++
			}
			for i < len(format) && format[i] != ']' {
				i++
			}
		}
	}
	return ""
}

// checkWideFormat warns of a call n of the library function that sig declares
// whose literal format asks for wide characters.
func (st *symTable) checkWideFormat(n *Node, sig *FuncSig) {
	if !warnWideFormats || sig == nil || sig.IsStatic || !sig.IsExtern && !sig.NoProto && !sig.Predeclared {
		return // another runtime, or the program's own function
	}
	name := strings.TrimPrefix(n.Name, "__builtin_")
	i, ok := formatArgument[name]
	if !ok || i >= len(n.Children) || n.Children[i].Kind != KindStrLit {
		return
	}
	scanf := strings.HasSuffix(name, "scanf")
	conversion := wideConversion(n.Children[i].Name, scanf)
	if conversion == "" {
		return
	}
	family, wrong := "printf", "the output is wrong"
	if scanf {
		family, wrong = "scanf", "the result is wrong"
	}
	st.warn(fmt.Sprintf("the default runtime's %s does not convert wide characters ('%s'); %s. Use -musl", family, conversion, wrong))
}
