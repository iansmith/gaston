package main

// vlawarn.go: -Wvla, which -pedantic asks for in C90 (see c90Said).

const (
	vlaC90       = "ISO C90 forbids variable length array"
	vlaFoldedC90 = "ISO C90 forbids array" // whose size is a value that is no constant expression
)

func init() {
	offByDefault["vla"] = []string{"pedantic"}
	warningClasses = append([]struct{ text, class string }{{vlaC90, "vla"}, {vlaFoldedC90, "vla"}}, warningClasses...)
}

// variableBound is called for every array derivation of the declarator d that
// has a bound, which tryConstInt has just looked at: it has a value, as far as
// isConst goes, but may be no integer constant expression. GCC reports the end
// of the declarator. At file scope there is an error for a bound without value.
func (l *lexer) variableBound(d *Declarator, isConst bool) {
	folded := isConst && !l.strict || !isConst && l.folded
	if isConst && !folded || !isConst && !folded && l.atFileScope() && l.fileParams() == nil {
		return
	}
	name := ""
	if d.Name != "" {
		name = " '" + d.Name + "'"
	}
	if folded {
		l.c90Feature(srcPos{}, "vla", vlaFoldedC90+name+" whose size cannot be evaluated")
		return
	}
	l.c90Feature(srcPos{}, "vla", vlaC90+name)
}
