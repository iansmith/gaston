package main

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// The DejaGnu directives of GCC's testsuite, as far as a compile-only test on
// one target needs them. The reference compiler has the last word: a test it
// rejects is SKIP-REF, so a directive matters here only when it says what gcc
// must be given, or names a target or a feature that the comparison must not
// count.

const targetTriple = "aarch64-unknown-linux-gnu"

// effectiveTargets are the effective-target names that the torture tests use
// and that hold here. Any other name does not.
var effectiveTargets = []string{
	"alloca", "indirect_calls", "indirect_jumps", "label_values",
	"untyped_assembly", "non_strict_prototype", "int32plus", "size32plus",
	"ptr32plus", "lp64", "int128", "named_sections", "pthread", "fpic", "pie",
	"exceptions", "R_flag_in_section", "lra", "trampolines",
}

// tclWord is a word of a Tcl list, or a list of them.
type tclWord struct {
	s    string
	list []tclWord
	sub  bool // a braced list
}

// tclList reads words up to the brace that closes the list, and returns what
// follows it.
func tclList(s string) ([]tclWord, string) {
	var words []tclWord
	for {
		s = strings.TrimLeft(s, " \t\r\n")
		switch {
		case s == "":
			return words, ""
		case s[0] == '}':
			return words, s[1:]
		case s[0] == '{':
			var l []tclWord
			l, s = tclList(s[1:])
			words = append(words, tclWord{list: l, sub: true})
		case s[0] == '"':
			end := 1
			for end < len(s) && s[end] != '"' {
				if s[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end, len(s))
			words = append(words, tclWord{s: s[1:end]})
			s = strings.TrimPrefix(s[end:], `"`)
		default:
			end := strings.IndexAny(s, " \t\r\n{}")
			if end < 0 {
				end = len(s)
			}
			words = append(words, tclWord{s: s[:end]})
			s = s[end:]
		}
	}
}

// flat is the words of an option list, however they were quoted or braced.
func (w tclWord) flat() []string {
	if !w.sub {
		return strings.Fields(w.s)
	}
	var out []string
	for _, e := range w.list {
		out = append(out, e.flat()...)
	}
	return out
}

// selects evaluates a target selector: a triplet pattern or an effective
// target, negated or combined, or a list of which any may match.
func (w tclWord) selects() bool {
	if !w.sub {
		if strings.Contains(w.s, "-") {
			ok, _ := path.Match(w.s, targetTriple)
			return ok
		}
		return slices.Contains(effectiveTargets, w.s)
	}
	l := w.list
	switch {
	case len(l) == 2 && l[0].s == "target":
		return l[1].selects()
	case len(l) > 1 && l[0].s == "!":
		return !(tclWord{sub: true, list: l[1:]}).selects()
	case len(l) == 3 && l[1].s == "&&":
		return l[0].selects() && l[2].selects()
	case len(l) == 3 && l[1].s == "||":
		return l[0].selects() || l[2].selects()
	case len(l) > 1 && l[0].s == "target":
		return (tclWord{sub: true, list: l[1:]}).selects()
	}
	return slices.ContainsFunc(l, tclWord.selects)
}

// dgTest is what the directives of one file ask.
type dgTest struct {
	flags   []string // for both compilers
	skip    string   // why the test is not for this target, or ""
	ignored []string // directives that change nothing here
}

var dgStart = regexp.MustCompile(`\{\s*(dg-[a-z-]+)`)

// parseDg reads the directives of a source file. The tests are compiled with
// -O0, which is what the flag lists of dg-skip-if are held against.
func parseDg(src string) dgTest {
	var t dgTest
	for _, m := range dgStart.FindAllStringSubmatchIndex(src, -1) {
		name := src[m[2]:m[3]]
		args, _ := tclList(src[m[3]:])
		arg := func(i int) tclWord {
			if i < len(args) {
				return args[i]
			}
			return tclWord{sub: true}
		}
		// A selector {target X} after the other arguments limits a directive.
		applies := func(i int) bool { return i >= len(args) || args[i].selects() }
		switch name {
		case "dg-options", "dg-additional-options":
			if applies(1) {
				t.flags = append(t.flags, arg(0).flat()...)
			}
		case "dg-do":
			if !applies(1) {
				t.skip = "dg-do: not for this target"
			}
		case "dg-require-effective-target":
			want := arg(0)
			if applies(1) && !want.selects() {
				t.skip = "requires " + strings.Join(want.flat(), " ")
			}
		case "dg-require-dll":
			t.skip = "requires dll"
		case "dg-skip-if":
			if arg(1).selects() && flagsMatch(args, t.flags) {
				t.skip = "dg-skip-if: " + arg(0).s
			}
		case "dg-add-options", "dg-require-alias", "dg-require-weak", "dg-require-visibility",
			"dg-require-stack-size", "dg-require-stack-check", "dg-require-profiling",
			"dg-final", "dg-timeout-factor", "dg-xfail-if", "dg-error", "dg-warning",
			"dg-message", "dg-bogus", "dg-prune-output", "dg-do-what-default":
			t.ignored = append(t.ignored, name)
		default:
			t.ignored = append(t.ignored, name)
		}
	}
	return t
}

// flagsMatch applies the include and exclude lists of dg-skip-if, args 2 and
// 3, to the flags of a compile.
func flagsMatch(args []tclWord, extra []string) bool {
	flags := " " + strings.Join(append([]string{"-O0"}, extra...), " ") + " "
	match := func(patterns []tclWord) bool {
		return slices.ContainsFunc(patterns, func(p tclWord) bool {
			if p.s == "*" {
				return true
			}
			re := strings.ReplaceAll(regexp.QuoteMeta(p.s), `\*`, `\S*`)
			ok, _ := regexp.MatchString(" "+re+" ", flags)
			return p.s != "" && ok
		})
	}
	if len(args) > 2 && len(args[2].list) > 0 && !match(args[2].list) {
		return false
	}
	return len(args) <= 3 || !match(args[3].list)
}
