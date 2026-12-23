package main

import (
	"regexp"
	"strings"
)

// The checks of an api/ file are one per line:
//
//	{int(*p)(const char*,int) = f;}   f has this type
//	{extern char *x[2];} {int x = y;}  other declarations and expressions
//	T(type)      the type exists
//	F(type,name) x.name has the type
//	C(macro)     the macro is an integer constant expression
var (
	funcCheck   = regexp.MustCompile(`^\{(.*?)\(\*p\)\((.*)\)\s*=\s*(\w+);\}$`)
	typeCheck   = regexp.MustCompile(`^T\((.*)\)$`)
	memberCheck = regexp.MustCompile(`^F\((.*),\s*(\w+)\)$`)
	constCheck  = regexp.MustCompile(`^C\((\w+)\)$`)
	objectCheck = regexp.MustCompile(`^\{(.*?)(\bx|\bi|\bp)\s*=\s*(.*);\}$`)
)

// change is a changed check.
type change struct{ kind, line string }

// mutants returns a copy of the file for each change of a check.
func mutants(file, src string) (out []*mutant) {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		for _, c := range changes(trimmed) {
			changed := append(append(append([]string(nil), lines[:i]...), c.line), lines[i+1:]...)
			out = append(out, &mutant{file: file, kind: c.kind, line: c.line, src: strings.Join(changed, "\n")})
		}
		// The type or macro alone, without any header.
		if typeCheck.MatchString(trimmed) || constCheck.MatchString(trimmed) {
			alone := "#define T(t) (t*)0;\n#define C(n) switch(n){case n:;}\nstatic void f(void)\n{\n" + trimmed + "\n}\n"
			out = append(out, &mutant{file: file, kind: "header left out", line: trimmed, src: alone})
		}
	}
	return out
}

func changes(line string) (out []change) {
	add := func(kind, line string) { out = append(out, change{kind, line}) }
	if m := funcCheck.FindStringSubmatch(line); m != nil {
		ret, params, name := m[1], splitParams(m[2]), m[3]
		check := func(ret string, params []string) string {
			return "{" + ret + "(*p)(" + strings.Join(params, ",") + ") = " + name + ";}"
		}
		for _, t := range changeType(ret) {
			add("return: "+t.kind, check(t.line, params))
		}
		if len(params) == 1 && params[0] == "void" {
			add("one parameter more", check(ret, []string{"int"}))
			add("no prototype", check(ret, nil))
			return out
		}
		for i, p := range params {
			if p == "..." {
				add("not variadic", check(ret, params[:i]))
				continue
			}
			with := func(p string) []string {
				c := append([]string(nil), params...)
				c[i] = p
				return c
			}
			for _, t := range changeType(p) {
				add("parameter: "+t.kind, check(ret, with(t.line)))
			}
			if len(params) > 1 && !(i == 0 && params[1] == "...") {
				add("one parameter less", check(ret, append(append([]string(nil), params[:i]...), params[i+1:]...)))
			}
		}
		if params[len(params)-1] != "..." {
			add("one parameter more", check(ret, append(params[:len(params):len(params)], "int")))
			add("variadic", check(ret, append(params[:len(params):len(params)], "...")))
		}
		return out
	}
	if m := memberCheck.FindStringSubmatch(line); m != nil {
		for _, t := range changeType(m[1]) {
			add("member: "+t.kind, "F("+t.line+","+m[2]+")")
		}
		add("member: other name", "F("+m[1]+","+m[2]+"_)")
		return out
	}
	if m := constCheck.FindStringSubmatch(line); m != nil {
		add("constant: variable", "{int v = "+m[1]+"; C(v)}")
		add("constant: floating", "C("+m[1]+"+0.5)")
		add("constant: pointer", "C(&"+m[1]+")")
		return out
	}
	if m := typeCheck.FindStringSubmatch(line); m != nil {
		add("type: other name", "T("+m[1]+"_)")
		return out
	}
	if m := objectCheck.FindStringSubmatch(line); m != nil && !strings.Contains(m[1], "(") {
		for _, t := range changeType(m[1]) {
			add("object: "+t.kind, "{"+t.line+" "+m[2]+" = "+m[3]+";}")
		}
	}
	return out
}

// otherArith is a type of the same class, close enough that only the type
// system tells it from the original.
var otherArith = [][2]string{
	{"unsigned long long", "unsigned long"}, {"unsigned long", "unsigned long long"}, {"long long", "long"},
	{"long double", "double"}, {"unsigned", "int"}, {"long", "long long"}, {"int", "unsigned"},
	{"double", "float"}, {"float", "double"}, {"char", "unsigned char"}, {"void", "int"},
	{"size_t", "ssize_t"}, {"ssize_t", "size_t"}, {"wchar_t", "int"},
}

// changeType returns variants of the type name t.
func changeType(t string) (out []change) {
	t = strings.TrimSpace(t)
	add := func(kind, line string) { out = append(out, change{kind, line}) }
	if strings.ContainsAny(t, "()[]") || t == "" {
		if strings.Contains(t, "(*)(") { // a pointer to a function
			add("int instead", "int")
			add("other function", strings.Replace(t, "(*)(", "(*)(char,", 1))
		}
		return out
	}
	if t != "void" {
		add("one star more", t+"*")
	}
	if i := strings.LastIndex(t, "*"); i >= 0 {
		add("one star less", t[:i])
		add("char* instead", "char*")
		if strings.Contains(t[:i], "const ") {
			add("without const", strings.Replace(t, "const ", "", 1))
		} else {
			add("with const", "const "+t)
		}
		add("with volatile", "volatile "+t)
		if j := strings.LastIndex(t[:i], "*"); j >= 0 {
			add("const pointer below", t[:j]+"*const "+t[j+1:])
		}
	}
	for _, o := range otherArith {
		if regexp.MustCompile(`\b` + o[0] + `\b`).MatchString(t) {
			add("other arithmetic type", regexp.MustCompile(`\b`+o[0]+`\b`).ReplaceAllString(t, o[1]))
			break
		}
	}
	if strings.HasPrefix(t, "struct ") || strings.HasPrefix(t, "const struct ") {
		add("other struct", regexp.MustCompile(`struct \w+`).ReplaceAllString(t, "struct other_"))
	}
	return out
}

// splitParams splits a parameter list at its top-level commas.
func splitParams(s string) (out []string) {
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}
