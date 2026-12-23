package main

import "testing"

// lexString returns the value of the string literal at the start of src.
func lexString(t *testing.T, l *lexer) string {
	t.Helper()
	var v yySymType
	if tok := l.Lex(&v); tok != STRING_LIT || l.errors != 0 {
		t.Fatalf("token %d with %d errors, want a string literal", tok, l.errors)
	}
	return v.sval
}

// TestAdjacentStrings: every literal of a concatenation decodes the same
// escapes, an escape never runs into the next literal, and a line marker
// between two literals does not separate them.
func TestAdjacentStrings(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{`"" "\0\50\240"`, "\x00(\xa0"},
		{`"x" "\a\b\f\n\r\t\v\\\'\"\?"`, "x\a\b\f\n\r\t\v\\'\"?"},
		{`"\1" "1" "\x4" "1"`, "\x011\x041"},
		{"\"a\"\n# 7 \"b.h\"\n\"b\"\n\n# 3 \"a.c\"\n\"c\"", "abc"},
	} {
		if got := lexString(t, newLexer(tt.src, "a.c")); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.src, got, tt.want)
		}
	}
}

// TestLineAfterString: looking past a literal for another one does not count
// the newlines twice.
func TestLineAfterString(t *testing.T) {
	l := newLexer("\"a\"\n\n;\n;", "a.c")
	lexString(t, l)
	var v yySymType
	if l.line != 1 {
		t.Errorf("line %d after the literal, want 1", l.line)
	}
	if l.Lex(&v); l.line != 3 {
		t.Errorf("line %d at the first ';', want 3", l.line)
	}
}
