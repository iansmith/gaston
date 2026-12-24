package main

import (
	"errors"
	"fmt"
)

// alias.go: a declaration with __attribute__((alias("target"))) declares a
// second name of what the symbol target is in this file. A variable may also
// be defined, with or without an initializer: the alias is what counts then,
// as in gcc, and the last one if there are several.

// aliasNodes returns the declaration that makes each name an alias.
func aliasNodes(prog *Node) map[string]*Node {
	out := map[string]*Node{}
	for _, n := range prog.Children {
		if n.AliasTarget != "" {
			out[n.Name] = n
		}
	}
	return out
}

// checkAliases reports an alias that gcc has no symbol for when it has read
// the whole file, with the place of its declaration.
func checkAliases(prog *Node, aliases map[string]*Node) (srcPos, error) {
	if len(aliases) == 0 {
		return srcPos{}, nil
	}
	symbol := func(n *Node) string {
		if label := prog.AsmLabels[n.Name]; label != "" {
			return label
		}
		return n.Name
	}
	section := func(n *Node) string {
		if s := prog.SymAttrs[n.Name]; s != nil {
			return s.Section
		}
		return ""
	}
	defined, bySymbol := map[string]*Node{}, map[string]*Node{}
	for _, n := range prog.Children {
		switch {
		case n.Kind != KindVarDecl && n.Kind != KindFunDecl:
		case aliases[n.Name] == nil && !n.IsExtern && !n.InlineOnly:
			defined[symbol(n)] = n
		case aliases[n.Name] == n:
			bySymbol[symbol(n)] = n
		case n.Kind == KindFunDecl && !n.IsExtern && !n.InlineOnly:
			return n.Pos, fmt.Errorf("redefinition of '%s'", n.Name)
		}
	}
	for _, n := range prog.Children {
		if n.AliasTarget == "" || aliases[n.Name] != n {
			continue
		}
		target, seen := n.AliasTarget, map[string]bool{}
		for bySymbol[target] != nil && !seen[target] {
			seen[target] = true
			target = bySymbol[target].AliasTarget
		}
		t, what := defined[target], "variable"
		if n.Kind == KindFunDecl {
			what = "function"
		}
		switch {
		case seen[target]:
			return n.Pos, fmt.Errorf("%s '%s' part of alias cycle", what, n.Name)
		case t == nil:
			return n.Pos, fmt.Errorf("'%s' aliased to undefined symbol '%s'", n.Name, n.AliasTarget)
		case t.Kind != n.Kind:
			return n.Pos, fmt.Errorf("'%s' alias between function and variable is not supported", n.Name)
		case section(n) != "" && section(n) != section(t):
			return n.Pos, errors.New("section of alias '" + n.Name + "' must match section of its target")
		}
	}
	return srcPos{}, nil
}
