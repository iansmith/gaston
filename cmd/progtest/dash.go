package main

import (
	"path/filepath"
	"strings"
)

// The Debian Almquist shell. Its tarball has no generated source: the build
// rules write eleven files with two shell scripts, the preprocessor and four
// C programs of the package, and so does dashGenerated here. config.h is
// ours: the package's comes out of configure.

const dashFiles = "alias arith_yacc arith_yylex cd error eval exec expand histedit input jobs mail main memalloc " +
	"miscbltin mystring options parser redir show trap output bltin/printf system bltin/test bltin/times var"

var dashFlags = []string{"-DBSD=1", "-DSHELL"}

// dashGenerated does what src/Makefile.am does before it compiles dash, the
// first step only if all is false.
func dashGenerated(all bool) func(g generator) error {
	return func(g generator) error {
		if err := g.run("", "sh", g.source("src/mktokens")); err != nil || !all {
			return err
		}
		for _, t := range []string{"mkinit", "mknodes", "mksyntax", "mksignames"} {
			if err := g.tool(t, append(dashFlags, "-I", g.source("src"), "src/"+t+".c")...); err != nil {
				return err
			}
		}
		config := filepath.Join(g.dir, "config.h")
		cpp := append([]string{g.cc, "-E", "-x", "c", "-include", config}, dashFlags...)
		steps := [][]string{
			append(cpp, "-o", "builtins.def", g.source("src/builtins.def.in")),
			{"sh", g.source("src/mkbuiltins"), "builtins.def"},
			append([]string{"./mkinit"}, prefixed(g.source("src"), dashFiles)...),
			{"./mknodes", g.source("src/nodetypes"), g.source("src/nodes.c.pat")},
			{"./mksyntax"},
			{"./mksignames"},
		}
		for _, s := range steps {
			if err := g.run("", s...); err != nil {
				return err
			}
		}
		return nil
	}
}

// dash is the shell on a script of ours.
func dash() program {
	sources := prefixed("src", dashFiles)
	for _, g := range strings.Fields("builtins init nodes signames syntax") {
		sources = append(sources, "gen/"+g+".c")
	}
	return program{
		name: "dash", dir: "dash-0.5.12", cflags: append([]string{"-include", "config.h"}, dashFlags...),
		incs: []string{"gen", "src"}, gen: map[string]string{"config.h": "ours/dash-config.h"}, generate: dashGenerated(true),
		bins:  []binary{{"dash", sources}},
		setup: func(_, workloads, work string) error { return copyFiles(filepath.Join(workloads, "dash-run.sh"), work) },
		steps: []step{
			run("dash", "dash-run.sh", "./dash").failing(),
			run("dash", "-c", `echo "$0: $*"; echo "flags $-"; shift; echo "$# left"`, "name", "x", "y"),
			run("dash", "-n", "dash-run.sh"),
			run("dash", "-c", "if then fi").failing(),
			run("dash", "-e", "-u", "-c", `echo "before"; echo "$unset_variable"; echo "not reached"`).failing(),
			run("dash", "-x", "-c", `for i in 1 2; do echo "$((i * 21))"; done`),
			run("dash", "-s", "./dash").from("dash-run.sh").failing(),
			run("dash", "no-such-script.sh").failing(),
		},
		outputs: []string{"sh.out", "sh.fd", "sh.rw", "sh.both", "sh.empty"},
	}
}

// dashTools is the four C programs that write sources of dash, each run as
// the build rules run it: what a compiler makes of them decides what dash is
// compiled from.
func dashTools() program {
	p := program{
		name: "dash-tools", dir: "dash-0.5.12", cflags: dashFlags, incs: []string{"gen", "src"}, generate: dashGenerated(false),
		setup: func(src, _, work string) error {
			for _, dir := range []string{"src", "src/bltin"} {
				if err := copyFiles(filepath.Join(src, dir, "*.c"), filepath.Join(work, dir)); err != nil {
					return err
				}
			}
			return copyFiles(filepath.Join(src, "src", "node*"), filepath.Join(work, "src"))
		},
		steps: []step{
			run("mkinit", prefixed("src", dashFiles)...),
			run("mknodes", "src/nodetypes", "src/nodes.c.pat"),
			run("mksyntax"),
			run("mksignames"),
		},
		outputs: []string{"init.c", "nodes.c", "nodes.h", "syntax.c", "syntax.h", "signames.c"},
	}
	for _, t := range []string{"mkinit", "mknodes", "mksyntax", "mksignames"} {
		p.bins = append(p.bins, binary{t, []string{"src/" + t + ".c"}})
	}
	return p
}
