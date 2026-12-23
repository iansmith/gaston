package main

import (
	"fmt"
	"strconv"
	"strings"
)

// srcpos.go: the source positions of semantic errors.
//
// The lexer gives every token its position, grammar.y passes it on to the
// nodes. semCheck and what it calls append plain messages to one list; enter
// and leave say which node is being checked and put its position in front of
// the messages that were added meanwhile.

// srcPos is a line of a source file, the zero value an unknown one. A token
// from the replacement list of a macro is on its line in the definition, as gcc
// has it, and call says where the program uses the macro.
type srcPos struct {
	file string
	line int
	call *macroCall
}

// macroCall is a macro name in the source, outside of any other macro's
// replacement list.
type macroCall struct {
	macro string
	pos   srcPos
}

// usedIn returns a line that names the macro call pos comes from, if any.
func (p srcPos) usedIn() string {
	if p.call == nil {
		return ""
	}
	return fmt.Sprintf("\n%snote: in expansion of macro '%s'", p.call.pos.prefix(), p.call.macro)
}

// marker returns the line that tells the lexer the position of what follows.
func (p srcPos) marker() string {
	s := fmt.Sprintf("# %d %q", p.line, p.file)
	if p.call != nil {
		s += fmt.Sprintf(" %d %q %s", p.call.pos.line, p.call.pos.file, p.call.macro)
	}
	return s + "\n"
}

// parseMarker is the reverse of marker, without the newline.
func parseMarker(s string) (p srcPos, ok bool) {
	s, ok = strings.CutPrefix(s, "# ")
	if !ok {
		return p, false
	}
	if p, s, ok = cutPos(s); !ok || s == "" {
		return p, ok
	}
	call := &macroCall{}
	call.pos, call.macro, ok = cutPos(s)
	p.call = call
	return p, ok
}

// withoutMarkers removes the line markers from preprocessed text.
func withoutMarkers(s string) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if _, isMarker := parseMarker(line); !isMarker {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// cutPos splits a line number and quoted file name off s.
func cutPos(s string) (p srcPos, rest string, ok bool) {
	num, rest, _ := strings.Cut(s, " ")
	line, err := strconv.Atoi(num)
	if err != nil {
		return p, "", false
	}
	quoted, err := strconv.QuotedPrefix(rest)
	if err != nil {
		return p, "", false
	}
	file, err := strconv.Unquote(quoted)
	return srcPos{file: file, line: line}, strings.TrimPrefix(rest[len(quoted):], " "), err == nil
}

// enter makes pos the current position. The caller passes the result, the
// position until then, to leave. Without a position of its own, as in nodes
// that the compiler made, a node has that of the node around it.
func (st *symTable) enter(pos srcPos, errs *[]string) (outer srcPos) {
	st.locate(errs)
	outer = st.pos
	if pos.line > 0 {
		st.pos = pos
	}
	return outer
}

func (st *symTable) leave(outer srcPos, errs *[]string) {
	st.locate(errs)
	st.pos = outer
}

// locate puts the current position in front of the new messages in errs. Lists
// other than semCheck's belong to expressions checked on trial.
func (st *symTable) locate(errs *[]string) {
	if errs != st.errs {
		return
	}
	for ; st.located < len(*errs); st.located++ {
		(*errs)[st.located] = st.pos.prefix() + (*errs)[st.located] + st.pos.usedIn()
	}
}

func (p srcPos) prefix() string {
	if p.line == 0 {
		return "gaston: "
	}
	return fmt.Sprintf("%s:%d: ", p.file, p.line)
}

// errorAt reports an error at n.
func (st *symTable) errorAt(n *Node, errs *[]string, format string, args ...any) {
	outer := st.enter(n.Pos, errs)
	*errs = append(*errs, fmt.Sprintf(format, args...))
	st.leave(outer, errs)
}

// warn reports something that does not stop the compilation.
func (st *symTable) warn(msg string) {
	if line, isError := warnOpts.diagnostic(st.warningClass(msg), st.pos.file, st.pos.prefix(), msg, st.pos.usedIn()); line != "" {
		st.warnings = append(st.warnings, line)
		st.werror = st.werror || isError
	}
}
