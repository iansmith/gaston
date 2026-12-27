package main

// grepPackage builds GNU grep with the PCRE2 of this run, for -P, and runs
// "make check". Its configure takes the library from two variables.
func grepPackage() pkg {
	p := gnu("grep", "grep-3.11")
	p.needs = []string{"pcre2-shared"}
	p.steps[0].env = []string{"CC={cc}", "PCRE_CFLAGS=-I{pcre2-shared}/src",
		"PCRE_LIBS=-L{pcre2-shared}/.libs -Wl,-rpath,{pcre2-shared}/.libs -lpcre2-8"}
	return p
}
