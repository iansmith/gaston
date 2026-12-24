package main

import "strings"

// tagname.go: the tag of a struct or union as a diagnostic names it. A tag
// that is declared in a block has a name of its own inside the compiler,
// "tag.N" (resolveTag), so that it is another type than the one an enclosing
// scope declares, and a struct without a tag has a made-up one (nextAnon).
// An object with static storage that a block declares is "name.N" in the same
// way. A diagnostic names what the program wrote.

// anonTag is how the made-up tags begin.
const anonTag = "__anon_"

// writtenTag returns the tag that the program wrote for the struct or union
// that the compiler knows as tag; "<anonymous>", as in GCC, if it wrote none.
func writtenTag(tag string) string {
	if strings.HasPrefix(tag, anonTag) {
		return "<anonymous>"
	}
	return writtenName(tag)
}

// writtenName returns the identifier that the program wrote for what the
// compiler knows as name.
func writtenName(name string) string {
	written, n, scoped := strings.Cut(name, ".")
	if !scoped || written == "" || n == "" || strings.Trim(n, "0123456789") != "" {
		return name
	}
	return written
}
