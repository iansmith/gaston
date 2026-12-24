package main

import (
	"os"
	"strings"
	"testing"
)

// oldCOptionCases are the diagnostics of old C that TestOldCOptions follows
// through the options: a translation unit and a part of the message.
var oldCOptionCases = map[string]struct{ src, msg string }{
	"call":       {"int f(void) { return g(1); }", "implicit declaration of function"},
	"int":        {"extern x;", "type defaults to 'int' in declaration"},
	"ret":        {"f() { return 0; }", "return type defaults to 'int'"},
	"param":      {"int f(a) { return a; }", "type of 'a' defaults to 'int'"},
	"lib":        {"int f(void) { return strlen(\"x\"); }", "implicit declaration of function"},
	"libty":      {"int f(void) { return strlen(\"x\"); }", "incompatible implicit declaration of built-in function"},
	"data":       {"x;", "data definition has no type or storage class"},
	"dint":       {"x;", "type defaults to 'int' in declaration"},
	"proto":      {"int f(char);\nint f(c) char c; { return c; }", "promoted argument 'c' doesn't match prototype"},
	"retno":      {"int f(void) { return; }", "'return' with no value"},
	"retval":     {"void f(void) { return 1; }", "'return' with a value"},
	"retvoid":    {"void g(void);\nvoid f(void) { return g(); }", "ISO C forbids 'return' with expression"},
	"colon":      {"struct s { int a; } v = { a: 1 };", "obsolete use of designated initializer with ':'"},
	"index":      {"int a[2] = { [1] 5 };", "obsolete use of designated initializer without '='"},
	"endif":      {"#if 1\n#endif X\nint x;", "extra tokens at end of #endif directive"},
	"tokens":     {"#define A 1\n#ifdef A junk\n#endif\nint x;", "extra tokens at end of #ifdef directive"},
	"redef":      {"#define A 1\n#define A 2\nint x = A;", "\"A\" redefined"},
	"ownredef":   {"#define __FILE__ \"x\"\nint x;", "\"__FILE__\" redefined"},
	"ownundef":   {"#undef __FILE__\nint x;", "undefining \"__FILE__\""},
	"bseof":      {"int x;\n\\", "backslash-newline at end of file"},
	"ident":      {"#ident \"v1\"\nint x;", "#ident is a GCC extension"},
	"assert":     {"#assert a(b)\nint x;", "#assert is a"},
	"asserted":   {"#if #a(b)\n#endif\nint x;", "assertions are a"},
	"trigraph":   {"char a[] = \"??=\";", "trigraph ??="},
	"tricomment": {"/* c ??/\n*/\nint x;", "trigraph ??/"},
	"multichar":  {"int a = 'ab';", "multi-character character constant"},
	"longchar":   {"int a = 'abcde';", "character constant too long for its type"},
	"useless":    {"int;", "useless type name in empty declaration"},
	"nomember":   {"struct s { int a; int; };", "declaration does not declare anything"},
	"qualtag":    {"const struct t { int b; };", "useless type qualifier in empty declaration"},
	"enumtag":    {"enum e { A }; enum e;", "does not redeclare tag"},
	"retstar":    {"static *q(void) { return 0; }\nvoid *g(void) { return q(); }", "return type defaults to 'int'"},
	"braced":     {"int f(int x) { return ({ x; }); }", "ISO C forbids braced-groups within expressions"},
	"escape":     {"char *s = \"\\e\";", "non-ISO-standard escape sequence"},
}

// oldCOptions says what gcc 13 makes of each message under the options at the
// end of the line: '.' nothing, 'w' a warning, 'E' an error. The columns are
// the keys of oldCOptionCases.
const oldCOptions = `
call     int      ret      param    lib      libty    data     dint     proto    retno    retval   retvoid  colon    index    endif    tokens   redef    ownredef ownundef bseof    ident    assert   asserted trigraph tricomment multichar longchar useless  nomember qualtag  enumtag  retstar  braced   escape
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        (none)
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        w        .        .        -std=c99
.        .        .        .        .        w        w        .        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -std=gnu89
.        .        .        .        .        w        w        .        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        .        .        .        -std=c89
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors
.        .        .        .        .        w        E        .        E        .        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        .        E        E        -std=gnu89 -pedantic-errors
.        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        -w
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror -Wno-error
w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        -pedantic
E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        -pedantic -Werror
.        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        -pedantic-errors -w
.        w        w        w        .        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-implicit-function-declaration
E        w        w        w        E        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror=implicit-function-declaration
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-error=implicit-function-declaration
w        .        .        .        w        w        w        .        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -Wno-implicit-int
w        E        E        E        w        w        w        E        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -Werror=implicit-int
.        .        .        .        .        w        w        .        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -Wno-implicit
E        E        E        E        E        w        w        E        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -Werror=implicit
.        .        .        .        .        w        w        .        .        .        .        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        .        .        .        -Wno-all
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wall
w        .        .        .        w        w        w        .        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -std=gnu89 -Wimplicit-function-declaration
.        w        w        .        .        w        w        w        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -std=gnu89 -Wimplicit-int
w        w        w        .        w        w        w        w        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -std=gnu89 -Wimplicit
w        w        w        .        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -std=gnu89 -Wall
.        .        .        w        .        w        w        .        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -std=gnu89 -Wextra
.        .        w        .        .        w        w        .        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -std=gnu89 -Wreturn-type
.        .        .        w        .        w        w        .        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -std=gnu89 -Wmissing-parameter-type
E        .        .        .        E        w        w        .        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        .        .        .        -std=gnu89 -Werror=implicit-function-declaration
.        E        E        .        .        w        w        E        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -std=gnu89 -Werror=implicit-int
E        E        E        .        E        w        w        E        .        .        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -std=gnu89 -Werror=implicit
.        .        E        .        .        w        w        .        .        E        E        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -std=gnu89 -Werror=return-type
.        .        .        .        .        E        E        .        .        .        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        .        .        .        -std=gnu89 -Werror
E        E        E        .        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -std=gnu89 -Wall -Werror
.        .        w        .        .        w        w        .        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -std=gnu89 -Wall -Wno-implicit
.        w        w        .        .        w        E        w        E        .        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        w        E        E        -std=gnu89 -pedantic-errors -Wimplicit-int
w        .        .        .        w        w        E        .        E        .        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        .        E        E        -std=gnu89 -pedantic-errors -Wimplicit-function-declaration
w        w        w        .        w        w        E        w        E        w        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        w        E        E        -std=gnu89 -pedantic-errors -Wall
.        E        E        E        .        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-implicit-function-declaration
E        .        .        .        E        w        E        .        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        .        E        E        -pedantic-errors -Wno-implicit-int
w        E        E        E        w        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error=implicit-function-declaration
w        E        E        E        w        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wno-error=implicit-function-declaration -pedantic-errors
E        w        w        w        E        w        E        w        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        w        E        E        -pedantic-errors -Wno-error=implicit-int
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error=implicit
.        .        .        .        .        w        E        .        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        .        E        E        -pedantic-errors -Wno-implicit
w        E        E        E        w        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=implicit-function-declaration
E        w        w        w        E        E        E        w        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        w        .        .        -Werror -Wno-error=implicit-int
E        .        .        .        E        E        E        .        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        .        .        .        -Werror -Wno-implicit-int
.        w        w        w        .        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-implicit -Wimplicit-int
.        w        w        w        .        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wimplicit-int -Wno-implicit
E        w        w        w        E        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror=implicit -Wno-error=implicit-int
.        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        .        -Werror=implicit-int -w
w        w        w        w        w        .        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-builtin-declaration-mismatch
w        w        w        w        w        E        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror=builtin-declaration-mismatch
E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-builtin-declaration-mismatch
E        E        E        E        E        w        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=builtin-declaration-mismatch
w        w        w        w        w        w        w        w        .        w        w        .        .        .        .        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-endif-labels
w        w        w        w        w        w        w        w        .        w        w        .        .        .        E        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror=endif-labels
E        E        E        E        E        w        E        E        E        E        E        E        E        E        .        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-endif-labels
E        E        E        E        E        w        E        E        E        E        E        E        E        E        w        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error=endif-labels
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wno-error=endif-labels -pedantic-errors
E        E        E        E        E        E        E        E        .        E        E        .        .        .        w        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=endif-labels
w        w        w        w        w        w        w        w        .        .        .        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-return-type
w        w        w        w        w        w        w        w        .        E        E        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror=return-type
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wreturn-type
E        E        E        E        E        w        E        E        E        .        .        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-return-type
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error=return-type
E        E        E        E        E        w        E        E        E        w        w        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wreturn-type -Wno-error=return-type
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=return-type
E        E        E        E        E        E        E        E        .        .        .        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-return-type
E        E        E        E        E        w        E        E        .        E        E        .        .        .        .        E        E        E        w        E        .        w        w        w        w        w        w        E        E        w        .        E        .        .        -pedantic-errors -Wno-pedantic
E        E        E        E        E        w        E        E        w        E        E        w        w        w        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        w        E        w        E        -pedantic-errors -Wno-error=pedantic
w        w        w        w        w        w        w        w        E        w        w        E        E        E        E        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        E        w        E        w        -Wpedantic -Werror=pedantic
w        w        w        w        w        w        w        w        .        w        w        .        .        .        .        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wpedantic -Wno-pedantic
.        .        .        .        .        w        w        .        w        .        w        w        w        w        w        w        w        w        w        w        w        w        w        .        .        w        w        w        w        w        w        .        w        w        -std=c89 -pedantic
.        .        .        .        .        w        E        .        E        .        E        E        E        E        E        E        E        E        w        E        E        E        E        .        .        w        w        E        E        w        E        .        E        E        -std=c89 -pedantic-errors
w        w        w        w        w        w        w        w        .        w        w        .        .        .        .        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-pedantic
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wno-error=pedantic -pedantic-errors
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wno-pedantic -pedantic-errors
E        E        E        E        E        w        w        E        .        E        E        .        .        .        w        w        w        w        w        w        .        w        w        E        E        w        w        w        w        w        .        E        .        .        -Wno-error=implicit-int -Werror=all
E        E        E        E        E        w        w        E        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -Wno-error=implicit-int -Werror=implicit
E        E        E        E        E        w        E        E        E        E        E        E        E        E        .        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wno-endif-labels -pedantic-errors
w        w        w        w        w        w        w        w        E        w        w        E        E        E        E        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        E        w        E        w        -Wno-error=endif-labels -Werror=pedantic
E        E        E        E        E        w        E        E        E        E        E        E        E        E        w        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wendif-labels -Wno-error=endif-labels -pedantic-errors
E        w        w        w        E        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wimplicit-int -Wno-error=implicit-int -Werror=implicit
w        E        E        E        w        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Wno-error=implicit-function-declaration -Werror
E        E        E        E        E        w        w        E        .        E        E        .        .        .        w        w        w        w        w        w        .        w        w        E        E        w        w        w        w        w        .        E        .        .        -Wno-error=return-type -Werror=all
w        E        E        E        w        w        w        E        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        E        .        .        -Wno-error=all -Werror=implicit-int
E        E        E        E        E        w        w        E        .        E        E        .        .        .        w        w        w        w        w        w        .        w        w        E        E        w        w        w        w        w        .        E        .        .        -Werror=all
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -Wno-error=all -pedantic-errors
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wextra
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Wall -Wextra -Werror
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Wno-error=pedantic -Werror
.        .        .        .        .        E        E        .        E        .        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        E        .        E        E        -std=gnu89 -pedantic -Werror
.        .        .        .        .        w        w        .        w        .        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        .        w        w        -std=gnu89 -Wpedantic
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        .        .        w        w        E        E        w        E        E        E        E        -std=c99 -pedantic-errors
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        .        .        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-builtin-macro-redefined
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        E        E        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Werror=builtin-macro-redefined
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        .        .        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-builtin-macro-redefined
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        w        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error=builtin-macro-redefined
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        w        w        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=builtin-macro-redefined
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        .        .        w        w        w        w        w        w        w        .        w        .        .        -Wno-deprecated
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        E        E        w        w        w        w        w        w        w        .        w        .        .        -Werror=deprecated
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        w        w        E        E        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=deprecated
w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        -pedantic -Wno-deprecated
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-deprecated
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        w        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-error=deprecated
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -Wno-deprecated -Wdeprecated
w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        w        .        .        w        w        w        w        w        w        w        w        w        -std=c99 -Werror=deprecated -pedantic
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        w        .        .        -trigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -trigraphs -Wall
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -trigraphs -Wtrigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        w        .        .        -Wno-trigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        w        w        w        w        w        .        w        .        .        -std=c99 -Wtrigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        E        E        w        w        w        w        w        .        w        .        .        -Werror=trigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        w        .        .        -Wall -Wno-trigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        .        .        w        w        w        w        w        .        w        .        .        -Wno-trigraphs -Wall
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        w        w        E        E        E        E        E        .        E        .        .        -Werror -Wno-error=trigraphs
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        E        E        w        w        w        w        w        .        w        .        .        -std=c99 -Werror=trigraphs
E        E        E        .        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        E        E        E        E        E        .        E        .        .        -std=gnu89 -trigraphs -Werror -Wall
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        .        w        w        w        w        .        w        .        .        -Wno-multichar
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        E        w        w        w        w        .        w        .        .        -Werror=multichar
E        E        E        E        E        E        E        E        .        E        E        .        .        .        E        E        E        E        E        E        .        E        E        E        E        w        E        E        E        E        .        E        .        .        -Werror -Wno-error=multichar
w        w        w        w        w        w        w        w        .        w        w        .        .        .        w        w        w        w        w        w        .        w        w        w        w        .        w        w        w        w        .        w        .        .        -Wno-multichar -Wall
E        E        E        E        E        w        E        E        E        E        E        E        E        E        E        E        E        E        w        E        E        E        E        w        w        .        w        E        E        w        E        E        E        E        -pedantic-errors -Wno-multichar
.        .        .        .        .        w        E        .        E        .        E        E        E        E        E        E        E        E        w        E        E        E        E        .        .        E        w        E        E        w        E        .        E        E        -std=c89 -pedantic-errors -Werror=multichar
`

// TestOldCOptions: -w, -Werror, the -W options, -pedantic and -pedantic-errors
// act on the diagnostics of old C as they do in gcc, in C90 and after.
func TestOldCOptions(t *testing.T) {
	bin := driverBin(t)
	lines := strings.Split(strings.TrimSpace(oldCOptions), "\n")
	keys := strings.Fields(lines[0])
	files := map[string]string{}
	for _, key := range keys {
		c, ok := oldCOptionCases[key]
		if !ok {
			t.Fatalf("no case %q", key)
		}
		files[key+".c"] = c.src + "\n"
	}
	if len(files) != len(oldCOptionCases) {
		t.Fatalf("%d columns for %d cases", len(files), len(oldCOptionCases))
	}
	dir := tree(t, files)
	// fate is what the compiler made of msg.
	fate := func(t *testing.T, r ran, msg string) string {
		for _, line := range strings.Split(r.stderr, "\n") {
			switch {
			case !strings.Contains(line, msg):
			case strings.Contains(line, "warning:"):
				return "w"
			case r.status == 0:
				t.Errorf("an error and status 0: %s", r.stderr)
			default:
				return "E"
			}
		}
		return "."
	}
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) <= len(keys) {
			t.Fatalf("short line %q", line)
		}
		want, options := fields[:len(keys)], fields[len(keys):]
		if options[0] == "(none)" {
			options = nil
		}
		t.Run(strings.Join(options, " "), func(t *testing.T) {
			t.Parallel()
			for i, key := range keys {
				args := append(append([]string{}, options...), "-c", "-o", os.DevNull, key+".c")
				msg := oldCOptionCases[key].msg
				if got := fate(t, runIn(t, dir, bin, args...), msg); got != want[i] {
					t.Errorf("%s %v: got %s, want %s", key, options, got, want[i])
				}
				if checkGcc() {
					if gcc := fate(t, runIn(t, dir, "gcc", args...), msg); gcc != want[i] {
						t.Errorf("%s %v: gcc has %s, the test wants %s", key, options, gcc, want[i])
					}
				}
			}
		})
	}
}
