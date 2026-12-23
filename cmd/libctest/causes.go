package main

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Grouping and ranking of failures.

var (
	syntaxContext = regexp.MustCompile(`syntax error \[before: "((?:[^"\\]|\\.)*)" after: "((?:[^"\\]|\\.)*)"`)
	location      = regexp.MustCompile(`(^|\s)[^\s:'"]+\.(c|h):(\d+:)*\s*`)
	quotedName    = regexp.MustCompile(`'[^']*'`)
	digits        = regexp.MustCompile(`\b\d+\b`)
	cToken        = regexp.MustCompile(`[A-Za-z_]\w*|\d[\w.]*|\.\.\.|->|[^\s]`)
)

// cKeywords are kept as they are in a token pattern; other words become T.
var cKeywords = map[string]bool{
	"sizeof": true, "return": true, "if": true, "else": true, "for": true, "while": true,
	"do": true, "switch": true, "case": true, "default": true, "goto": true, "static": true,
	"extern": true, "typedef": true, "const": true, "volatile": true, "restrict": true,
	"__extension__": true, "__attribute__": true, "_Complex": true, "_Alignof": true,
	"_Alignas": true, "_Generic": true, "_Noreturn": true, "_Static_assert": true,
	"__typeof__": true, "typeof": true, "inline": true, "register": true,
}

// normalize reduces gaston's error message to a key that the same defect
// yields in any file.
func normalize(msg string) string {
	msg, _, _ = strings.Cut(msg, "\n")
	if m := syntaxContext.FindStringSubmatch(msg); m != nil {
		// A quote inside a literal: the text around it cannot be split into
		// tokens reliably.
		if strings.Contains(m[1]+m[2], `\\\"`) {
			return "syntax error near a string literal with escaped quotes"
		}
		before, after := tokens(unescape(m[1])), tokens(unescape(m[2]))
		before = before[max(len(before)-3, 0):]
		after = after[:min(len(after), 2)]
		return "syntax error at: " + strings.Join(before, " ") + " ‸ " + strings.Join(after, " ")
	}
	msg = location.ReplaceAllString(msg, " ")
	msg = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(msg), "gaston:"))
	// Which name is missing matters; which name has the wrong type does not.
	if !strings.HasPrefix(msg, "undefined ") && !strings.HasPrefix(msg, "#include") {
		msg = quotedName.ReplaceAllString(msg, "'…'")
		msg = digits.ReplaceAllString(msg, "N")
	}
	return clip(msg, 120)
}

func unescape(s string) string {
	return strings.NewReplacer(`\t`, " ", `\n`, " ", `\"`, `"`, `\\`, `\`).Replace(s)
}

func tokens(s string) []string {
	var out []string
	for _, t := range cToken.FindAllString(s, -1) {
		c := t[0]
		switch {
		case cKeywords[t]:
		case c >= '0' && c <= '9':
			t = "N"
		case c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			t = "T"
		}
		if t == "T" && len(out) > 0 && out[len(out)-1] == "T" {
			continue // "struct x" and "unsigned long" are one type
		}
		out = append(out, t)
	}
	return out
}

// firstError picks the line of compiler or linker output that names a failure.
func firstError(out []byte) string {
	for _, line := range strings.Split(string(out), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.Contains(s, "warning:") || strings.HasPrefix(s, "linker: pulled ") {
			continue
		}
		return s
	}
	return "no diagnostic"
}

var (
	gastonUndef = regexp.MustCompile(`(?m)^\s*'([^']+)' \(referenced by `)
	primUndef   = regexp.MustCompile(`undefined symbol '([^']+)' \(referenced by linker-emitted`)
	gnuUndef    = regexp.MustCompile("undefined reference to [`']([^']+)'")
)

// undefinedSymbols lists the symbols a failed link could not resolve, from
// gaston's linker or GNU ld.
func undefinedSymbols(out []byte) []string {
	var syms []string
	for _, re := range []*regexp.Regexp{gastonUndef, primUndef, gnuUndef} {
		for _, m := range re.FindAllSubmatch(out, -1) {
			syms = append(syms, string(m[1]))
		}
	}
	slices.Sort(syms)
	return slices.Compact(syms)
}

// cause is one reason for failure and the tests it blocks.
type cause struct {
	Key     string
	Tests   []string // sorted, unique
	Sole    int      // tests this cause alone blocks
	Example string
	Details []string // sorted, unique
}

// ranking collects causes.
type ranking struct {
	causes map[string]*cause
	byTest map[string]map[string]bool
}

func newRanking() *ranking {
	return &ranking{causes: map[string]*cause{}, byTest: map[string]map[string]bool{}}
}

// add records that key blocks test. The example kept is the smallest, so the
// report does not depend on the order of the calls.
func (r *ranking) add(key, test, example string, details ...string) {
	c := r.causes[key]
	if c == nil {
		c = &cause{Key: key}
		r.causes[key] = c
	}
	c.Tests = append(c.Tests, test)
	if example != "" && (c.Example == "" || example < c.Example) {
		c.Example = example
	}
	c.Details = append(c.Details, details...)
	if r.byTest[test] == nil {
		r.byTest[test] = map[string]bool{}
	}
	r.byTest[test][key] = true
}

// ranked returns the causes, most tests blocked first.
func (r *ranking) ranked() []cause {
	var out []cause
	for _, c := range r.causes {
		slices.Sort(c.Tests)
		c.Tests = slices.Compact(c.Tests)
		slices.Sort(c.Details)
		c.Details = slices.Compact(c.Details)
		c.Sole = 0
		for _, t := range c.Tests {
			if len(r.byTest[t]) == 1 {
				c.Sole++
			}
		}
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.Tests) != len(b.Tests) {
			return len(a.Tests) > len(b.Tests)
		}
		if a.Sole != b.Sole {
			return a.Sole > b.Sole
		}
		return a.Key < b.Key
	})
	return out
}
