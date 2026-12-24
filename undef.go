package main

import "strings"

// undef.go: -U NAME on the command line. As in GCC, the -D and -U options take
// effect in the order they are written, after the predefined macros, so that
// "-DX -UX" leaves X undefined and "-U__GNUC__" removes a predefined macro.
// A -U is kept in the list of the -D options, marked.

const undefMark = "\x00"

// undefFlags is the flag.Value of -U: it adds to the list of the -D options.
type undefFlags struct{ defines *defineFlags }

func (u undefFlags) String() string { return "" }

func (u undefFlags) Set(name string) error {
	*u.defines = append(*u.defines, undefMark+name)
	return nil
}

// macroDirective returns the directive that the -D or -U option d stands for.
func macroDirective(d string) string {
	if assertion, ok := strings.CutPrefix(d, assertMark); ok {
		return assertionDirective(assertion)
	}
	if name, ok := strings.CutPrefix(d, undefMark); ok {
		return "#undef " + name + "\n"
	}
	if name, value, ok := strings.Cut(d, "="); ok {
		return "#define " + name + " " + value + "\n"
	}
	return "#define " + d + " 1\n"
}

// macroArgs returns the -D and -U options of defines as GCC takes them, after
// the option that changes a predefined macro.
func macroArgs(defines []string) []string {
	var args []string
	if freestanding {
		args = append(args, "-ffreestanding")
	}
	for _, d := range defines {
		if assertion, ok := strings.CutPrefix(d, assertMark); ok {
			args = append(args, "-A", assertion)
		} else if name, ok := strings.CutPrefix(d, undefMark); ok {
			args = append(args, "-U", name)
		} else {
			args = append(args, "-D", d)
		}
	}
	return args
}
