package main

// mainfn.go: what GCC 13 says of a main that is not the function of a hosted
// program (C11 5.1.2.2.1). These are the warnings of -Wmain, which -Wall and
// -pedantic ask for unless the program is freestanding, and errors with
// -pedantic-errors:
//
//	static int main(void) { }       'main' is normally a non-static function
//	void main(void) { }             return type of 'main' is not 'int'
//	int main(long c, char *v) { }   first argument of 'main' should be 'int'
//	                                second argument of 'main' should be 'char **'
//	int main(int c, char **v, int e) { }
//	                                third argument of 'main' should probably be 'char **'
//	int main(int c) { }             'main' takes only zero or two arguments
//	int main(int c, ...) { }        'main' declared as variadic function
//	int main;                       'main' is usually a function
//
// The first seven are about a definition, as it is written: a declaration
// before it does not count, and a definition in the old style has no
// parameter types to check. The last is about an object with external
// linkage. One more has no option and is given without -Wmain, at every
// declaration that says so in a hosted program (noreturnFunction, gnuc.go):
//
//	_Noreturn int main(void);       'main' declared '_Noreturn'

func init() {
	offByDefault["main"] = []string{"all", "pedantic"}
	for _, text := range []string{
		"'main' is normally a non-static function",
		"return type of 'main'",
		"argument of 'main' should",
		"'main' takes only zero or two arguments",
		"'main' declared as variadic function",
		"'main' is usually a function",
	} {
		warningClasses = append(warningClasses, struct{ text, class string }{text, "main"})
	}
}

// mainWarnings reports whether the options ask for -Wmain: a freestanding
// program gets it only by its own name.
func mainWarnings() bool {
	if on, set := warnOpts.on["main"]; set {
		return on
	}
	return !freestanding && warnOpts.enabled("main")
}

// mainType reports whether ct is int or char, whatever its qualifiers: an
// enumeration is another type.
func mainType(ct *CType, kind TypeKind) bool {
	return ct != nil && ct.Kind == kind && ct.Enum == "" && !ct.IsFuncType
}

// mainStrings reports whether ct is char **, the type of argv.
func mainStrings(ct *CType) bool {
	for range 2 {
		if ct == nil || ct.Kind != TypePtr && ct.Kind != TypeCharPtr {
			return false
		}
		ct = pointeeOf(ct)
	}
	return mainType(ct, TypeChar)
}

// mainNoreturn is called with a declaration at d of the function main in a
// hosted program that says _Noreturn. GCC has this in place of what it says
// of the word before C11.
func (l *lexer) mainNoreturn(d *Declarator) {
	l.inlinePedwarn(d.pos, "'main' declared '_Noreturn'")
}

// mainDeclared is called with every declaration that is not a definition of a
// function, nor of a parameter or a member.
func (l *lexer) mainDeclared(ds *DeclSpec, d *Declarator, ct *CType) {
	switch {
	case d.Name != "main" || ds.IsTypedef || ct == nil:
	case ct.IsFuncType:
	case mainWarnings() && (ds.IsExtern || l.atFileScope() && !ds.IsStatic):
		l.inlinePedwarn(d.pos, "'main' is usually a function")
	}
}

// mainDefinition is called with the definition of a function, of type ct.
func (l *lexer) mainDefinition(ds *DeclSpec, d *Declarator, ct *CType) {
	if d.Name != "main" {
		return
	}
	fn := ct.Fn
	if fn == nil || !mainWarnings() {
		return
	}
	says := func(wrong bool, msg string) {
		if wrong {
			l.inlinePedwarn(d.pos, msg)
		}
	}
	says(!mainType(fn.Ret, TypeInt), "return type of 'main' is not 'int'")
	says(mainType(fn.Ret, TypeInt) && fn.Ret.Atomic, "'_Atomic'-qualified return type of 'main'")
	for i, p := range fn.Params {
		switch i {
		case 0:
			says(!mainType(p, TypeInt), "first argument of 'main' should be 'int'")
		case 1:
			says(!mainStrings(p), "second argument of 'main' should be 'char **'")
		case 2:
			says(!mainStrings(p), "third argument of 'main' should probably be 'char **'")
		}
	}
	says(len(fn.Params) == 1 || len(fn.Params) > 3, "'main' takes only zero or two arguments")
	says(fn.Variadic, "'main' declared as variadic function")
	says(ds.IsStatic, "'main' is normally a non-static function")
}
