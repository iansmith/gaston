package main

import (
	"slices"
	"strings"
)

// comments.go: what gcc 13 says about a backslash that white space separates
// from the end of its line, and the two warnings of -Wcomment, which -Wall
// asks for. None is given in a system header; all are given in the lines that
// #if skips, which gcc reads like the others.

const (
	spacedSplice     = "backslash and newline separated by space"
	multiLineComment = "multi-line comment"
	commentInComment = `"/*" within comment`
)

func init() {
	offByDefault["comment"] = []string{"all"}
	warningClasses = append(warningClasses, []struct{ text, class string }{
		{multiLineComment, "comment"},
		{commentInComment, "comment"},
	}...)
}

// commentsOption gives the -W option opt, without its dash, the name that gcc
// knows -Wcomments by: it is another spelling of -Wcomment in all its forms.
func commentsOption(opt string) string {
	if form, found := strings.CutSuffix(opt, "comments"); found && slices.Contains([]string{"W", "Wno-", "Werror=", "Wno-error="}, form) {
		return form + "comment"
	}
	return opt
}

// spliced is called when the reader passes the first of the splices of f, on
// line f.line, and takes its entry off f.spaced. gcc joins the lines when
// white space follows the backslash, and warns: the two would not be joined by
// another compiler. In a comment it makes no difference and gcc says nothing;
// lineComment and blockComment have cleared the entry there.
func (p *preprocessor) spliced(f *ppFile) {
	if f.spaced[0] {
		p.warnAt(f.line, spacedSplice)
	}
	f.spaced = f.spaced[1:]
}

// lineComment is called for the "//" comment f.src[start:end], which begins on
// line f.line. A backslash at the end of its line has made the next line part
// of the comment, which is seldom what was meant: gcc's "multi-line comment".
func (p *preprocessor) lineComment(f *ppFile, start, end int) {
	if p.inComment(f, end) > 0 {
		p.as("comment", func() { p.warnAt(f.line, multiLineComment) })
	}
}

// blockComment is called for the comment f.src[start:end], with its "/*" and
// "*/", which begins on line f.line. gcc warns about each "/*" in it, which
// looks like the start of a comment that the first "*/" will not end; not
// about the "/*/" that some put at the end of one. The line is the one gcc
// names, which is not the line of the "/*" after a backslash that joins two
// lines of the comment.
func (p *preprocessor) blockComment(f *ppFile, start, end int) {
	p.inComment(f, end)
	body := f.src[start:end]
	for at := 3; at+2 < len(body); at++ {
		if body[at] != '/' || body[at+1] != '*' || body[at+2] == '/' {
			continue
		}
		// gcc counts the joined lines of the comment at each end of line.
		line, last := f.line+strings.Count(body[:at], "\n"), strings.LastIndexByte(body[:at], '\n')
		for _, splice := range f.splices {
			if splice <= start+last {
				line++
			}
		}
		p.as("comment", func() { p.warnAt(line, commentInComment) })
	}
}

// inComment counts the splices of f in the comment that ends at offset end of
// f.src; those before the comment are gone from f.splices. One at its end is
// part of it for gcc too. It clears their entries in f.spaced.
func (p *preprocessor) inComment(f *ppFile, end int) int {
	n := 0
	for n < len(f.splices) && f.splices[n] <= end {
		f.spaced[n] = false
		n++
	}
	return n
}
