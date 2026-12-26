package main

import (
	"fmt"
	"os"
	"strings"
)

// dynversion.go: version scripts and dynamic lists, which say what symbols a
// library shows, under which versions, and which another library may replace.
//
// Of the language of GNU ld's scripts these are the VERSION command, whose
// contents a version script is, and nothing else.

// versionNode is one version, or the anonymous one of a script without names.
type versionNode struct {
	name    string
	parents []string
	global  []string // patterns; one that begins with quotedName is a name
	local   []string
}

// versionScript is a version script.
type versionScript struct{ nodes []*versionNode }

// quotedName begins a name that a script has in quotes, where '*' and the like
// have no meaning.
const quotedName = "\x00"

// scriptTokens splits a script into names, those in quotes with quotedName in
// the place of the quotes, and the signs { } ; and :.
func scriptTokens(src string) ([]string, error) {
	var toks []string
	for i := 0; i < len(src); {
		switch c := src[i]; {
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return nil, fmt.Errorf("unterminated comment")
			}
			i += end + 4
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case strings.IndexByte(" \t\r\n\f\v", c) >= 0:
			i++
		case strings.IndexByte("{};(),", c) >= 0:
			toks = append(toks, string(c))
			i++
		case c == ':' && !strings.HasPrefix(src[i:], "::"):
			toks = append(toks, ":")
			i++
		case c == '"':
			end := strings.IndexByte(src[i+1:], '"')
			if end < 0 {
				return nil, fmt.Errorf("unterminated string")
			}
			toks = append(toks, quotedName+src[i+1:i+1+end])
			i += end + 2
		default:
			start := i
			for i < len(src) && strings.IndexByte(" \t\r\n\f\v{};(),\"", src[i]) < 0 {
				if src[i] == ':' {
					if !strings.HasPrefix(src[i:], "::") {
						break
					}
					i++
				}
				i++
			}
			toks = append(toks, src[start:min(i, len(src))])
		}
	}
	return toks, nil
}

// parseVersionScript reads a version script, or with list a dynamic list: the
// same without versions and scopes.
func parseVersionScript(src string) (*versionScript, error) {
	toks, err := scriptTokens(src)
	if err != nil {
		return nil, err
	}
	next := func() string {
		if len(toks) == 0 {
			return ""
		}
		t := toks[0]
		toks = toks[1:]
		return t
	}
	peek := func(i int) string {
		if i < len(toks) {
			return toks[i]
		}
		return ""
	}
	s := &versionScript{}
	for len(toks) > 0 {
		n := &versionNode{}
		if peek(0) != "{" {
			n.name = next()
		}
		if t := next(); t != "{" {
			return nil, fmt.Errorf("'{' expected, not '%s'", t)
		}
		to := &n.global
		depth := 0 // of extern "C" { }
		for {
			if len(toks) == 0 {
				return nil, fmt.Errorf("'}' missing")
			}
			t := next()
			switch {
			case t == ";":
			case t == "}" && depth > 0:
				depth--
			case t == "}":
				goto closed
			case (t == "global" || t == "local") && peek(0) == ":":
				next()
				to = &n.global
				if t == "local" {
					to = &n.local
				}
			case t == "extern" && peek(1) == "{":
				if lang := strings.TrimPrefix(next(), quotedName); lang != "C" {
					return nil, fmt.Errorf("extern \"%s\": only C names are supported", lang)
				}
				next()
				depth++
			case strings.Contains("{():,", t):
				return nil, fmt.Errorf("unexpected '%s'", t)
			default:
				*to = append(*to, t)
			}
		}
	closed:
		for {
			t := next()
			if t == ";" {
				break
			}
			if t == "" || t == "{" || t == "}" {
				return nil, fmt.Errorf("';' expected behind '}'")
			}
			n.parents = append(n.parents, t)
		}
		if n.name == "" && (len(s.nodes) > 0 || len(toks) > 0) {
			return nil, fmt.Errorf("an anonymous version cannot be combined with others")
		}
		s.nodes = append(s.nodes, n)
	}
	return s, nil
}

// readVersionScript reads the script in a file.
func readVersionScript(path string) (*versionScript, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("linker: %w", err)
	}
	s, err := parseVersionScript(string(src))
	if err != nil {
		return nil, fmt.Errorf("linker: %s: %w", path, err)
	}
	return s, nil
}

// lookup returns the version that the script gives a symbol and whether it
// makes it local. A name that is written out counts before a pattern, and a
// pattern before "*"; among equals global before local, and a later version
// before an earlier one, as with GNU ld. found is false if nothing matches.
func (s *versionScript) lookup(name string) (node *versionNode, local, found bool) {
	const (
		none = iota
		star
		pattern
		exact
	)
	match := func(patterns []string) int {
		best := none
		for _, p := range patterns {
			switch {
			case p == name || p == quotedName+name:
				return exact
			case p == "*":
				best = max(best, star)
			case strings.ContainsAny(p, "*?[") && globMatch(p, name):
				best = pattern
			}
		}
		return best
	}
	best := none
	for _, n := range s.nodes {
		if m := match(n.local); m > best || m == best && m != none && local {
			node, local, best = n, true, m
		}
		if m := match(n.global); m > best || m == best && m != none {
			node, local, best = n, false, m
		}
	}
	return node, local, best != none
}

// hides reports whether the version makes one of its own symbols local, whose
// object names the version.
func (n *versionNode) hides(name string) bool {
	one := versionScript{[]*versionNode{n}}
	_, local, _ := one.lookup(name)
	return local
}

// matches reports whether any pattern of a dynamic list has the name.
func (s *versionScript) matches(name string) bool {
	_, local, found := s.lookup(name)
	return found && !local
}

// globMatch is fnmatch without flags: '*' matches a slash too.
func globMatch(p, s string) bool {
	for len(p) > 0 {
		switch p[0] {
		case '*':
			for i := 0; i <= len(s); i++ {
				if globMatch(p[1:], s[i:]) {
					return true
				}
			}
			return false
		case '[':
			end := strings.IndexByte(p[min(2, len(p)):], ']')
			if end < 0 || s == "" {
				return p == s
			}
			set := p[1 : end+2]
			p = p[end+3:]
			negate := set[0] == '!' || set[0] == '^'
			if negate {
				set = set[1:]
			}
			in := false
			for i := 0; i < len(set); i++ {
				if i+2 < len(set) && set[i+1] == '-' {
					in = in || set[i] <= s[0] && s[0] <= set[i+2]
					i += 2
				} else {
					in = in || set[i] == s[0]
				}
			}
			if in == negate {
				return false
			}
			s = s[1:]
			continue
		case '\\':
			if len(p) > 1 {
				p = p[1:]
			}
		}
		if s == "" || p[0] != '?' && p[0] != s[0] {
			return false
		}
		p, s = p[1:], s[1:]
	}
	return s == ""
}

// linkerScriptInputs returns what a text file in the place of a library names:
// GNU ld's INPUT and GROUP commands, with AS_NEEDED in them. ok is false if the
// file is not such a script.
func linkerScriptInputs(path string) (names []scriptInput, ok bool) {
	src, err := os.ReadFile(path)
	if err != nil || len(src) > 1<<16 || strings.IndexByte(string(src), 0) >= 0 {
		return nil, false
	}
	toks, err := scriptTokens(string(src))
	if err != nil {
		return nil, false
	}
	for i := 0; i < len(toks); {
		if i+1 >= len(toks) || toks[i+1] != "(" {
			if toks[i] == ";" {
				i++
				continue
			}
			return nil, false
		}
		command := toks[i]
		i += 2
		depth, asNeeded := 1, false
		for ; depth > 0; i++ {
			if i >= len(toks) {
				return nil, false
			}
			switch t := toks[i]; t {
			case ")":
				depth--
				asNeeded = false
			case ",":
			case "AS_NEEDED":
				if i++; i >= len(toks) || toks[i] != "(" {
					return nil, false
				}
				depth, asNeeded = depth+1, true
			default:
				t = strings.TrimPrefix(t, quotedName)
				if command == "INPUT" || command == "GROUP" {
					names = append(names, scriptInput{t, asNeeded})
				} else if command != "OUTPUT_FORMAT" {
					return nil, false
				}
			}
		}
	}
	return names, len(names) > 0
}

// scriptInput is an input that a linker script names.
type scriptInput struct {
	name     string
	asNeeded bool
}
