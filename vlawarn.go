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
// of the declarator. At file scope a bound that is not constant is an error.
func (l *lexer) variableBound(d *Declarator, isConst bool) {
	folded := l.lax != ""
	if isConst && !folded || !isConst && l.atFileScope() && len(l.scope.protos) == 0 && (!folded || d.Name != "") {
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
