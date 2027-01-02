package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const corpus = "third-party/conformance/corpus"

// minLines is what a complete list has at least. It is set a little below what
// the list has: raise it with new checks.
const minLines = 38700

// checks are the parts of the list. Their directories have their names.
var checks = []struct {
	name string
	run  func(w *work)
}{
	{"corpus-pic", corpusMode("-fPIC")},
	{"corpus-pie", corpusMode("-musl", "-fPIE")},
	{"corpus-noplt", noPLT},
	{"testdata", testdataC},
	{"modes", modes},
	{"text", textMode},
	{"programs", programs},
	{"dynamic", dynamicLinks},
	{"symbols", symbolLinks},
	{"copies", copyLinks},
	{"static", staticLinks},
	{"relocatable", relocatableLinks},
	{"relocs", relocations},
	{"relocnames", relocationNames},
	{"absolute", absoluteSymbols},
	{"far", farCode},
	{"foreign", foreignObjects},
	{"erratum", erratum},
	{"routines", routines},
	{"asm-rows", instructionRows},
	{"asm-text", assemblerTexts},
	{"asm-files", assemblerFiles},
	{"asm-stmts", asmStatements},
	{"neon", neon},
	{"target", targetFacts},
}

// filesWith returns the files under a directory of the repository whose name
// matches, in order.
func (w *work) filesWith(dir, pattern string) []string {
	out := w.walkMatching(dir, pattern, true)
	if len(out) == 0 {
		fatal("%s: no file in %s matches %s", w.name, dir, pattern)
	}
	return out
}

// filesWithout is filesWith for a directory that may have none.
func (w *work) filesWithout(dir, pattern string) []string {
	return w.walkMatching(dir, pattern, false)
}

func (w *work) walkMatching(dir, pattern string, strict bool) []string {
	var out []string
	re := regexp.MustCompile(pattern)
	err := filepath.WalkDir(filepath.Join(w.root, dir), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if strict {
				return err
			}
			return nil
		}
		if d.Type().IsRegular() && re.MatchString(d.Name()) {
			out = append(out, path)
		}
		return nil
	})
	if strict {
		check(err)
	}
	return out
}

func (w *work) rel(path string) string {
	rel, err := filepath.Rel(w.root, path)
	check(err)
	return rel
}

func fields(s string) []string { return strings.Fields(s) }

// args puts lists of arguments, each a text with blanks, after each other.
func args(lists ...string) []string { return strings.Fields(strings.Join(lists, " ")) }

// ── code of C ─────────────────────────────────────────────────────────────

// corpusMode compiles the conformance corpora with some options.
func corpusMode(options ...string) func(w *work) {
	return func(w *work) { w.compileAll(w.filesWith(corpus, `\.c$`), options...) }
}

// noPLT is a third mode of code, for the programs that have calls.
func noPLT(w *work) {
	var files []string
	for _, dir := range fields("c-testsuite tinycc gcc/gcc/testsuite/gcc.c-torture/execute") {
		files = append(files, w.filesWith(corpus+"/"+dir, `\.c$`)...)
	}
	w.compileAll(files, "-fPIC", "-fno-plt")
}

// compileAll compiles each file and writes a line for it.
func (w *work) compileAll(files []string, options ...string) {
	w.each(len(files), func(i int) {
		dir := w.sub(fmt.Sprint(strings.Join(options, ""), i))
		w.do(dir, strings.Join(options, " ")+" "+w.rel(files[i]), slices.Concat(options, []string{"-c", "-o", "out.o", files[i]}))
		if !w.keep {
			os.RemoveAll(dir)
		}
	})
}

// testdataC compiles the C files of the tests, which no other check does.
func testdataC(w *work) {
	files := w.filesWith("testdata", `\.c$`)
	w.compileAll(files)
	w.compileAll(files, "-musl", "-fPIC")
}

// modes compiles the files that have to do with symbols, thread-local storage
// and calls in every mode there is, and in some that are refused.
func modes(w *work) {
	var files []string
	for _, dir := range fields("abi alias atomics attrs ctor dyn initfini link_foreign nested pic pragma_visibility relink rodata tls musl_thread instrument") {
		files = append(files, w.filesWith("testdata/"+dir, `\.c$`)...)
	}
	thread := regexp.MustCompile(`__thread|_Thread_local`)
	for _, f := range w.filesWith(corpus, `\.c$`) {
		if data, err := os.ReadFile(f); err == nil && thread.Match(data) {
			files = append(files, f)
		}
	}
	for _, mode := range []string{
		"-musl", "-fpic", "-fpie", "-fPIE", "-fPIE -fno-plt", "-fno-plt", "-musl -fPIC -fno-plt", "-fPIC -fvisibility=hidden", "-fPIE -fvisibility=protected",
		"-fPIC -fvisibility=internal", "-fvisibility=hidden", "-fPIC -ftls-model=global-dynamic", "-fPIC -ftls-model=local-dynamic", "-fPIC -ftls-model=initial-exec", "-fPIC -ftls-model=local-exec",
		"-fPIE -ftls-model=global-dynamic", "-fPIE -ftls-model=local-exec", "-fPIE -ftls-model=initial-exec", "-ftls-model=initial-exec", "-ftls-model=local-exec",
		"-fcommon", "-fPIC -fcommon", "-finstrument-functions", "-mstrict-align", "-mlong-double-64", "-musl -mlong-double-64", "-fno-inline-asm", "-fPIC -fno-PIC",
	} {
		w.compileAll(files, fields(mode)...)
	}
}

// textMode writes the Plan 9 assembly of the programs that need no library.
func textMode(w *work) {
	var files []string
	for _, dir := range []string{corpus + "/c-testsuite", corpus + "/gcc/gcc/testsuite/gcc.c-torture/execute", "testdata"} {
		files = append(files, w.filesWith(dir, `\.c$`)...)
	}
	w.each(len(files), func(i int) {
		// The outputs go beside the source.
		dir := w.sub(fmt.Sprint(i))
		info, err := os.Stat(files[i])
		check(err)
		text, err := os.ReadFile(files[i])
		check(err)
		dst := filepath.Join(dir, "x.c")
		write(dir, "x.c", string(text))
		check(os.Chtimes(dst, info.ModTime(), info.ModTime()))
		w.do(dir, w.rel(files[i]), []string{"-asm", "-I", filepath.Dir(files[i]), "x.c"}, "x.s")
		if i == 0 {
			names, err := os.ReadDir(dir)
			check(err)
			for _, n := range names { // the runtime is the same each time
				w.line("%s writes %s %s", w.rel(files[i]), n.Name(), w.fileDigest(filepath.Join(dir, n.Name())))
			}
		}
		if !w.keep {
			os.RemoveAll(dir)
		}
	})
}

// ── links ─────────────────────────────────────────────────────────────────

// programs compiles and links the small programs of the corpora in each way.
func programs(w *work) {
	files := w.filesWith(corpus+"/c-testsuite", `\.c$`)
	for i, f := range w.filesWith(corpus+"/gcc/gcc/testsuite/gcc.c-torture/execute", `\.c$`) {
		if i%8 == 0 {
			files = append(files, f)
		}
	}
	kinds := []string{"", "-musl", "-musl -pie -fPIE", "-musl -static-pie -fPIE", "-musl -no-pie -Wl,-Bdynamic", "-musl -shared -fPIC -Wl,-z,now"}
	w.each(len(files)*len(kinds), func(i int) {
		f, kind := files[i/len(kinds)], kinds[i%len(kinds)]
		dir := w.sub(fmt.Sprint(i))
		w.do(dir, kind+" "+w.rel(f), args(kind, "-w -o prog", f))
		if !w.keep {
			os.RemoveAll(dir)
		}
	})
}

// must compiles or links what the commands after it use. It is a line too, and
// has to succeed: the ones that follow would say nothing.
func (w *work) must(dir string, command string) {
	a := fields(command)
	for i := range a {
		if rest, ok := strings.CutPrefix(a[i], "@"); ok { // a file of the repository
			a[i] = filepath.Join(w.root, rest)
		}
	}
	if !w.do(dir, command, a) {
		status, text := w.gastonIn(dir, a...)
		fatal("%s: gaston %s: exit status %d: %s", w.name, command, status, text)
	}
}

// links runs link commands in a directory, each with an output of its own.
func (w *work) links(dir string, commands []string) {
	w.each(len(commands), func(i int) {
		out := fmt.Sprint("out", i)
		a := append(fields(commands[i]), "-o", out)
		var more []string
		if strings.Contains(commands[i], "@map") {
			for j := range a {
				a[j] = strings.ReplaceAll(a[j], "@map", out+".map")
			}
			more = []string{out + ".map"}
		}
		w.do(dir, commands[i], a, more...)
		if !w.keep {
			os.Remove(filepath.Join(dir, out))
		}
	})
}

// scripts are the files that linker options name.
func scripts(dir string) {
	write(dir, "v.map", "/* one */\nV_1.0 { global: next; f*; tv; counter; one; \"fun\"; extern \"C\" { from_library; }; local: *; };\nV_1.1 { global: tv_address; hidd[a-m]n; guarded; fun2; } V_1.0; # two\n")
	write(dir, "anon.map", "{ global: next; tv; fdef; one; local: *; };")
	write(dir, "all.map", "ALL { global: *; };")
	write(dir, "bad.map", "V { global one; }")
	write(dir, "list", "{ next; tv*; fdef; one; fun; };")
}

// dynOptions are the options of a dynamic link, for libraries and programs.
var dynOptions = []string{
	"", "-Wl,-Bsymbolic", "-Wl,-Bsymbolic-functions", "-Wl,-Bsymbolic -Wl,-Bno-symbolic", "-Wl,--version-script=v.map", "-Wl,--version-script=anon.map", "-Wl,--version-script,all.map -Wl,-soname,named.so.1",
	"-Wl,--version-script=bad.map", "-Wl,--version-script=none.map", "-Wl,--dynamic-list=list", "-Wl,--dynamic-list=list -Wl,-Bsymbolic", "-Wl,-z,now", "-Wl,-z,lazy", "-Wl,-z,now -Wl,-z,lazy",
	"-Wl,-z,norelro", "-Wl,-z,norelro,-z,now", "-Wl,-z,nocopyreloc", "-Wl,-z,defs", "-Wl,--no-undefined", "-Wl,-z,origin -Wl,-rpath,$ORIGIN", "-Wl,-z,nodelete,-z,nodlopen,-z,initfirst,-z,global,-z,nodefaultlib",
	"-Wl,--hash-style=sysv", "-Wl,--hash-style=gnu", "-Wl,--hash-style=both", "-Wl,--hash-style=none", "-Wl,-soname,x.so -Wl,-rpath,/a:/b,-rpath,/c", "-Wl,-rpath,/a -Wl,--disable-new-dtags", "-rdynamic",
	"-Wl,-E -Wl,--exclude-libs,ALL", "-Wl,--export-dynamic-symbol=h*", "-Wl,-z,max-page-size=0x1000", "-Wl,-z,max-page-size=0x200000", "-Wl,-z,max-page-size=3", "-Wl,-Map,@map", "-Wl,-e,next", "-Wl,-e,nowhere", "-Wl,-u,nowhere", "-Wl,-u,malloc",
	"-Wl,--no-eh-frame-hdr", "-s", "-z execstack", "-z noexecstack", "-Wl,--as-needed", "-v", "-Wl,--verbose", "-Wl,-z,nosuch", "-Wl,--nosuch", "-mno-fix-cortex-a53-843419",
	"-Wl,-dynamic-linker,/lib/other.so.1", "-Wl,-no-dynamic-linker", "-Wl,-m,aarch64linux", "-Wl,-m,elf_x86_64", "-static", "-Wl,--gc-sections", "-Wl,--build-id",
}

// otherLoader makes dir a sysroot that names a loader of its own.
func otherLoader(w *work, dir string) {
	names := func(dir string) (out []string) {
		entries, err := os.ReadDir(dir)
		check(err)
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	from := filepath.Join(w.installed, "musl-sysroot")
	check(os.MkdirAll(filepath.Join(dir, "lib/gaston"), 0o755))
	for _, sub := range []string{"", "lib", "lib/gaston"} {
		for _, name := range names(filepath.Join(from, sub)) {
			if name != "lib" && name != "gaston" && name != "dynamic-linker" {
				check(os.Symlink(filepath.Join(from, sub, name), filepath.Join(dir, sub, name)))
			}
		}
	}
	write(dir, "lib/gaston/dynamic-linker", "/opt/ld-other.so.1\n")
}

// dynamicLinks links the library and the program of testdata/dyn, from code of
// every mode, with every option.
func dynamicLinks(w *work) {
	dir := w.dir
	scripts(dir)
	for _, src := range fields("lib prog start load plug") {
		for _, mode := range []string{"", "-fPIE", "-fPIC", "-fPIC -fno-plt", "-fPIC -ftls-model=initial-exec", "-fPIE -ftls-model=global-dynamic"} {
			w.must(dir, fmt.Sprintf("-musl %s -c -o %s%s.o @testdata/dyn/%s.c", mode, src, strings.ReplaceAll(mode, " ", ""), src))
		}
	}
	w.must(dir, "-musl -shared -o lib.so lib-fPIC.o -Wl,-soname,lib.so")
	w.must(dir, "-musl -shared -o vlib.so lib-fPIC.o -Wl,--version-script=v.map -Wl,-soname,vlib.so")
	w.must(dir, "-musl -shared -o plug1.so plug-fPIC.o")
	w.must(dir, "-musl -shared -o unneeded.so start-fPIC.o -Wl,-soname,unneeded.so -nostdlib")
	w.must(dir, "-ar -o liblib.a lib-fPIC.o")
	w.must(dir, "-ar -o libpie.a lib-fPIE.o")
	var commands []string
	add := func(format string, a ...any) { commands = append(commands, fmt.Sprintf(format, a...)) }
	for _, o := range dynOptions {
		add("-musl -shared lib-fPIC.o %s", o)
		add("-musl -shared lib-fPIC.o plug-fPIC.o -nostdlib %s", o)
		add("-musl -no-pie prog.o lib.so %s", o)
		add("-musl -pie prog-fPIE.o lib.so %s", o)
		add("-musl -pie prog-fPIC.o unneeded.so liblib.a %s", o)
		add("-musl -static-pie prog-fPIE.o libpie.a %s", o)
		add("-musl prog.o liblib.a %s", o)
	}
	for _, mode := range []string{"", "-fPIE", "-fPIC", "-fPIC-fno-plt", "-fPIC-ftls-model=initial-exec", "-fPIE-ftls-model=global-dynamic"} {
		for _, kind := range []string{"-no-pie", "-pie", "-static-pie", "-shared", "-static", "-no-pie -Wl,-z,now"} {
			add("-musl %s prog%s.o lib.so", kind, mode)
			add("-musl %s prog%s.o vlib.so", kind, mode)
			add("-musl %s prog%s.o lib%s.o", kind, mode, mode)
			add("-musl %s load%s.o", kind, mode)
			add("-musl %s prog%s.o", kind, mode)
			add("-musl %s lib%s.o start%s.o -nostdlib", kind, mode, mode)
		}
	}
	for _, in := range []string{
		"-Wl,--as-needed unneeded.so lib.so", "-Wl,--as-needed unneeded.so -Wl,--no-as-needed lib.so", "-Wl,--push-state,--as-needed unneeded.so -Wl,--pop-state lib.so", "-Wl,--pop-state lib.so",
		"-L. -llib", "-L. -l:lib.so", "-L. -l:liblib.a", "-L. -Wl,-Bstatic -llib -Wl,-Bdynamic", "-L. -lnosuch", "-Wl,--whole-archive liblib.a -Wl,--no-whole-archive", "lib.so lib.so", "lib.so liblib.a", "liblib.a lib.so",
		"lib.so -lm -lpthread -ldl", "lib.so -Wl,-R,/x -Wl,-rpath-link,/y", "lib.so -Wl,--allow-shlib-undefined", "lib.so -Wl,--no-allow-shlib-undefined", "lib.so -nostartfiles", "lib.so -nodefaultlibs", "lib.so -nostdlib",
	} {
		add("-musl -pie prog-fPIE.o %s", in)
		add("-musl prog.o %s", in)
	}
	for _, o := range []string{"-shared", "-static-pie", "-pie", "-Wl,-dynamic-linker,/x", "-Wl,--version-script=v.map", "-Wl,-u,x", "-Wl,--whole-archive", "-static", "-no-pie", "-rdynamic"} {
		add("prog.o lib.o %s", o) // the default runtime
	}
	otherLoader(w, w.sub("sysroot"))
	for _, o := range []string{"-pie prog-fPIE.o", "prog.o", "prog.o -Wl,-dynamic-linker,/x", "-shared lib-fPIC.o", "-static-pie prog-fPIE.o liblib.a", "prog.o -print-file-name=libc.so"} {
		add("--sysroot sysroot -musl %s lib.so", o)
	}
	w.links(dir, commands)
}

// symbolLinks links code that refers to every kind of symbol in every way.
func symbolLinks(w *work) {
	dir := w.dir
	scripts(dir)
	write(dir, "defs.c", input("defs.c"))
	codes := map[string]string{"no": "", "pie": "-fPIE", "pic": "-fPIC", "hid": "-fPIC -fvisibility=hidden", "noplt": "-fPIC -fno-plt", "ie": "-fPIC -ftls-model=initial-exec", "le": "-fPIE -ftls-model=local-exec", "gd": "-fPIE -ftls-model=global-dynamic"}
	for _, code := range fields("no pie pic hid noplt ie le gd") {
		w.must(dir, fmt.Sprintf("-musl -c %s -o syms-%s.o @testdata/pic/symbols.c", codes[code], code))
		w.must(dir, fmt.Sprintf("-musl -c %s -DHIDDEN -o hidden-%s.o defs.c", codes[code], code))
		w.must(dir, fmt.Sprintf("-musl -c %s -DSHOWN -o shown-%s.o defs.c", codes[code], code))
		w.must(dir, fmt.Sprintf("-musl -c %s -DMAIN -o main-%s.o defs.c", codes[code], code))
	}
	w.must(dir, "-musl -shared -o shown.so shown-pic.o -Wl,-soname,shown.so -nostdlib")
	var commands []string
	for _, code := range fields("no pie pic hid noplt ie le gd") {
		for _, kind := range []string{"-static", "-no-pie -Wl,-Bdynamic", "-pie", "-static-pie", "-shared", "-shared -Wl,-Bsymbolic", "-shared -Wl,-Bsymbolic-functions", "-shared -Wl,--dynamic-list=list", "-r"} {
			for _, from := range []string{"shown.so", "shown-" + code + ".o", ""} {
				commands = append(commands, strings.TrimRight(fmt.Sprintf("-musl %s syms-%s.o hidden-%s.o main-%s.o %s", kind, code, code, code, from), " "))
			}
		}
		commands = append(commands, fmt.Sprintf("-musl -shared syms-%s.o -nostdlib", code))
	}
	w.links(dir, commands)
}

// copyLinks are of programs that copy objects of a library.
func copyLinks(w *work) {
	dir := w.dir
	scripts(dir)
	write(dir, "copies.c", input("copies.c"))
	w.must(dir, "-musl -fPIC -c -o lib.o copies.c")
	w.must(dir, "-musl -shared -o lib.so lib.o -Wl,-soname,lib.so")
	w.must(dir, "-musl -shared -o versions.so lib.o -Wl,--version-script=all.map -Wl,-soname,versions.so")
	var commands []string
	for i, code := range []string{"", "-fPIE", "-fPIC", "-fPIE -fno-plt", "-fPIE -ftls-model=global-dynamic"} {
		w.must(dir, fmt.Sprintf("-musl %s -DUSE -c -o use%d.o copies.c", code, i))
		w.must(dir, fmt.Sprintf("-musl %s -DUSEALSO -c -o also%d.o copies.c", code, i))
		for _, kind := range []string{"-no-pie", "-pie", "-no-pie -rdynamic", "-no-pie -Wl,-z,now", "-no-pie -Wl,-z,nocopyreloc", "-pie -Wl,-z,nocopyreloc", "-no-pie -Wl,-z,norelro", "-no-pie -Wl,-Map,@map", "-pie -Wl,-Map,@map"} {
			for _, lib := range []string{"lib.so", "versions.so", "lib.o"} {
				commands = append(commands, fmt.Sprintf("-musl %s use%d.o also%d.o %s", kind, i, i, lib))
			}
		}
	}
	w.links(dir, commands)
}

// staticLinks have the options of a link at a fixed address, with either
// library.
func staticLinks(w *work) {
	dir := w.dir
	write(dir, "defs.c", input("defs.c"))
	w.must(dir, "-c -o syms.o @testdata/pic/symbols.c")
	w.must(dir, "-c -DHIDDEN -DSHOWN -DMAIN -o defs.o defs.c")
	w.must(dir, "-c -DSTART -o start.o defs.c")
	w.must(dir, "-ar -o libsyms.a syms.o")
	var commands []string
	for _, lib := range []string{"", "-musl "} {
		for _, o := range []string{
			"", " -static", " -s", " -Wl,-Map,@map", " -Wl,-Map=@map -s", " -Wl,--gc-sections", " -z execstack", " -z noexecstack", " -mno-fix-cortex-a53-843419", " -Wl,--fix-cortex-a53-843419=adrp",
			" -Wl,--fix-cortex-a53-843419=nosuch", " -Wl,-z,now", " -Wl,-e,main", " -nostartfiles", " -nodefaultlibs", " -nostdlib", " -nostdlib start.o", " -Wl,--start-group", " -v", " -Wl,--verbose", " -Wl,--nosuch", " -lm", " -lnosuch",
		} {
			commands = append(commands, lib+"syms.o defs.o"+o, lib+"defs.o libsyms.a"+o, "-link "+lib+"syms.o defs.o"+o)
		}
	}
	w.links(dir, commands)
	src := w.filesWith("testdata/tls", `\.c$`)
	w.each(2*len(src), func(i int) {
		lib := []string{"-w", "-musl"}[i%2]
		w.do(w.sub(fmt.Sprint(i)), lib+" "+w.rel(src[i/2]), []string{lib, "-o", "prog", src[i/2]})
	})
	for _, pair := range []string{"extern_main extern_defs", "weak_main weak_defs"} {
		a, b, _ := strings.Cut(pair, " ")
		for _, o := range []string{"-w", "-musl", "-musl -pie -fPIE", "-musl -static-pie -fPIE", "-musl -shared -fPIC"} {
			w.do(dir, o+" "+pair, args(o, "-o pair", w.root+"/testdata/tls/"+a+".c", w.root+"/testdata/tls/"+b+".c"))
		}
	}
}

// relocatableLinks are those of -r, and links of what they make.
func relocatableLinks(w *work) {
	dir := w.dir
	write(dir, "defs.c", input("defs.c"))
	write(dir, "relocs.s", input("relocs.s"))
	w.must(dir, "-c -fPIC -o syms.o @testdata/pic/symbols.c")
	w.must(dir, "-c -fPIC -DHIDDEN -DSHOWN -DMAIN -o defs.o defs.c")
	w.must(dir, "-c -o relocs.o relocs.s")
	w.must(dir, "-c -o sites.o @testdata/erratum/sites.s")
	for _, f := range fields("main member part1 part2 unused") {
		w.must(dir, fmt.Sprintf("-c -fcommon -o %s.o @testdata/relink/%s.c", f, f))
		w.must(dir, fmt.Sprintf("-c -fcommon -fPIC -o %s-pic.o @testdata/relink/%s.c", f, f))
	}
	w.must(dir, "-ar -o lib.a member.o unused.o")
	w.must(dir, "-r -o r1.o syms.o defs.o")
	w.must(dir, "-r -o r2.o part1.o part2.o lib.a")
	w.must(dir, "-r -o r3.o part1-pic.o part2-pic.o member-pic.o main-pic.o")
	w.links(dir, []string{
		"-r syms.o", "-r defs.o syms.o", "-r syms.o syms.o", "-r r1.o relocs.o sites.o", "-r r1.o r2.o", "-r part1.o part2.o main.o lib.a", "-r -Wl,-r part1.o part2.o", "-link -r part1.o part2.o lib.a",
		"-r -s syms.o", "-r -Wl,-Map,@map syms.o", "-r -shared syms.o", "-musl -r -shared syms.o", "-musl -r syms.o defs.o", "-r -Wl,--gc-sections syms.o", "-r part1.o -L. -l:lib.a", "-r nosuch.o",
		"r1.o", "-musl r1.o", "-musl -pie r1.o", "-musl -static-pie r1.o", "-musl -shared r1.o", "r2.o main.o", "-musl r2.o main.o", "-musl -pie r3.o", "-musl -shared r3.o", "-musl -shared r1.o r3.o -Wl,-Bsymbolic",
	})
	// Two files that see one symbol differently.
	sees := []string{"globl", "hidden", "protected", "internal", "weak"}
	for i, a := range sees {
		write(dir, fmt.Sprintf("def%d.s", i), "\t."+a+" v\n\t.globl v, _start_c\n\t.data\nv:\t.quad 1\n\t.text\n_start_c:\tret\n")
		write(dir, fmt.Sprintf("use%d.s", i), "\t."+a+" v\n\tadrp x0, v\n\tldr x0, [x0, :lo12:v]\n\tret\n")
		w.must(dir, fmt.Sprintf("-c -o def%d.o def%d.s", i, i))
		w.must(dir, fmt.Sprintf("-c -o use%d.o use%d.s", i, i))
	}
	var pairs []string
	for i := range sees {
		for j := range sees {
			for _, kind := range []string{"-r", "-musl -nostdlib -static", "-musl -nostdlib -shared", "-musl -nostdlib -shared -Wl,-Bsymbolic"} {
				pairs = append(pairs, fmt.Sprintf("%s def%d.o use%d.o", kind, i, j), fmt.Sprintf("%s use%d.o def%d.o", kind, i, j))
			}
			pairs = append(pairs, fmt.Sprintf("-r use%d.o use%d.o", i, j))
		}
	}
	w.links(dir, pairs)
}

// relocForms are the ways to write a relocation in code; OP is the operator
// and SYM the symbol.
var relocForms = []string{
	"adr x3, :OP:SYM", "adrp x4, :OP:SYM", "add x5, x6, #:OP:SYM", "ldr x7, :OP:SYM", "ldrb w8, [x9, #:OP:SYM]", "ldrh w10, [x11, #:OP:SYM]",
	"ldr w12, [x13, #:OP:SYM]", "ldr x14, [x14, #:OP:SYM]", "ldr x14, [x15, #:OP:SYM]", "ldr q16, [x17, #:OP:SYM]", "movz x18, #:OP:SYM", "movk x19, #:OP:SYM", "movn x20, #:OP:SYM",
}

var relocOperators = fields(`lo12 pg_hi21 pg_hi21_nc abs_g0 abs_g0_nc abs_g1 abs_g1_nc abs_g2 abs_g2_nc abs_g3 abs_g0_s abs_g1_s abs_g2_s
	prel_g0 prel_g0_nc prel_g1 prel_g1_nc prel_g2 prel_g2_nc prel_g3 got got_lo12 gotpage_lo15 gotoff_lo15 gotoff_g1 gotoff_g0_nc
	tlsgd tlsgd_lo12 tlsgd_g1 tlsgd_g0_nc tlsldm tlsldm_lo12_nc dtprel_g2 dtprel_g1 dtprel_g1_nc dtprel_g0 dtprel_g0_nc dtprel_hi12 dtprel_lo12 dtprel_lo12_nc
	gottprel gottprel_lo12 gottprel_g1 gottprel_g0_nc tprel_g2 tprel_g1 tprel_g1_nc tprel_g0 tprel_g0_nc tprel_hi12 tprel_lo12 tprel_lo12_nc
	tlsdesc tlsdesc_lo12 tlsdesc_off_g1 tlsdesc_off_g0_nc`)

// plainRelocs are those without an operator.
var plainRelocs = []string{
	"b SYM", "bl SYM", "b.ne SYM", "cbz x3, SYM", "cbnz w3, SYM", "tbz x3, #33, SYM", "tbnz w3, #3, SYM", "adr x3, SYM", "adrp x3, SYM", "ldr x3, SYM", "ldr w3, SYM", "ldr q3, SYM", "ldrsw x3, SYM",
	"bl SYM+8", "adrp x3, SYM+0x3001", "add x3, x3, #:lo12:SYM+0x3001", "adrp x3, :got:SYM+8", ".tlsdesccall SYM; blr x1", "ldr x3, =SYM",
	".quad SYM", ".quad SYM+24", ".word SYM - .", ".word SYM", ".hword SYM", ".hword SYM - .", ".quad SYM - .", ".data; .quad SYM, SYM+8", ".data; .word SYM - .", ".data; .hword SYM", ".data; .byte 1; .quad SYM",
	`.section .rodata; .quad SYM`, `.section .init_array,"aw"; .quad SYM`, `.section own,"a"; .quad SYM; .word SYM - .`, `.section .data.rel.ro,"aw"; .quad SYM`,
}

// relocations has every relocation of the assembler against every kind of
// symbol in every kind of link.
func relocations(w *work) {
	dir := w.dir
	write(dir, "relocs.s", input("relocs.s"))
	write(dir, "ext.s", ".globl ext, fext, text, _start_c; .data; .balign 16; .zero 0x238; ext: .quad 1, 2; .type ext, %object; .size ext, 16; .text; fext: ret; .type fext, %function; "+
		".section .tdata,\"awT\"; .zero 48; text: .quad 3; .size text, 8\n")
	w.must(dir, "-c -o relocs.o relocs.s")
	w.must(dir, "-c -o ext.o ext.s")
	w.must(dir, "-musl -shared -nostdlib -o ext.so ext.o -Wl,-soname,ext.so")
	normal := fields("local ldef hdef pdef wdef fdef wundef absolute ext fext nowhere")
	thread := fields("tlocal tdef twundef text")
	kinds := []string{"-static", "-no-pie -Wl,-dynamic-linker,/x ext.so", "-pie ext.so", "-static-pie", "-shared ext.so", "-shared -Wl,-Bsymbolic"}
	type item struct{ code, sym string }
	var items []item
	for _, op := range relocOperators {
		syms := normal
		if strings.HasPrefix(op, "tls") || strings.Contains(op, "tprel") {
			syms = thread
		}
		for _, f := range relocForms {
			// Most cannot stand there: one try is enough to know.
			if status, msg := w.gastonProbe(strings.NewReplacer("OP", op, "SYM", "x").Replace(f)); status != 0 {
				w.line("%s refused status=%d %s", strings.ReplaceAll(f, "OP", op), status, digest([]byte(msg)))
				continue
			}
			for _, s := range syms {
				items = append(items, item{strings.ReplaceAll(f, "OP", op), s})
			}
		}
		// And the wrong kind of symbol.
		items = append(items, item{"adrp x4, :" + op + ":SYM", map[bool]string{true: "ldef", false: "tdef"}[syms[0] == "tlocal"]})
	}
	for _, code := range plainRelocs {
		for _, s := range slices.Concat(normal, thread) {
			items = append(items, item{code, s})
		}
	}
	w.each(len(items), func(i int) {
		it := items[i]
		text := strings.ReplaceAll(it.code, "SYM", it.sym)
		sub := w.sub(fmt.Sprint(i))
		if !w.keep {
			defer os.RemoveAll(sub)
		}
		// Local names are of the same file.
		source := input("relocs.s") + "\tnop\n\t" + strings.ReplaceAll(text, "; ", "\n\t") + "\n\t.text\n\tret\n"
		write(sub, "x.s", source)
		if !w.do(sub, text, args("-c -o x.o x.s")) {
			return
		}
		for k, kind := range kinds {
			// Two kinds differ from the others for a few symbols only.
			if k == 3 && !slices.Contains(fields("ldef fdef wundef fext tdef twundef"), it.sym) || k == 5 && !slices.Contains(fields("ldef fdef wdef ext tdef"), it.sym) {
				continue
			}
			w.do(sub, text+" "+kind, args("-musl -nostdlib -o out x.o", strings.ReplaceAll(kind, "ext.so", "../ext.so")))
		}
	})
}

// gastonProbe assembles a text and says whether it is taken.
func (w *work) gastonProbe(text string) (int, string) {
	write(w.dir, "probe.s", text+"\n")
	return w.gastonIn(w.dir, "-c", "-o", "probe.o", "probe.s")
}

// absoluteSymbols are relocations against numbers that another object defines:
// near zero, where a page is still in reach of the code, and beyond the range
// of one instruction after the other.
func absoluteSymbols(w *work) {
	dir := w.dir
	write(dir, "abs.s", ".globl small, far, group2, group3; .set small, 0x120; .set far, 0x140000010; .set group2, 0x300000010; .set group3, 0x2000000000010\n")
	w.must(dir, "-c -o abs.o abs.s")
	forms := []string{
		"adrp x4, SYM", "adrp x4, :pg_hi21_nc:SYM", "add x4, x4, :lo12:SYM", "ldr x4, [x4, :lo12:SYM]", "ldr q4, [x4, :lo12:SYM]", "adr x4, SYM", "ldr x4, SYM", "ldr x4, =SYM",
		"b SYM", "bl SYM", "b.eq SYM", "tbz x1, 3, SYM", "adrp x4, :got:SYM; ldr x4, [x4, :got_lo12:SYM]", "adrp x4, :got:SYM; ldr x4, [x4, :gotpage_lo15:SYM]",
		".data; .quad SYM", ".data; .word SYM", ".data; .hword SYM", ".data; .quad SYM - .", ".data; .word SYM - .",
	}
	for _, g := range fields("abs_g0 abs_g0_nc abs_g1 abs_g1_nc abs_g2 abs_g2_nc abs_g3") {
		forms = append(forms, "movz x4, :"+g+":SYM", "movk x4, :"+g+":SYM")
	}
	syms, kinds := fields("small far group2 group3"), []string{"-static", "-no-pie -Wl,-dynamic-linker,/x", "-pie", "-shared", "-shared -Wl,-Bsymbolic"}
	w.each(len(forms)*len(syms), func(i int) {
		text := strings.ReplaceAll(forms[i/len(syms)], "SYM", syms[i%len(syms)])
		x := fmt.Sprintf("x%d", i)
		write(dir, x+".s", "\t.globl _start_c\n_start_c:\n\t"+strings.ReplaceAll(text, "; ", "\n\t")+"\n\t.text\n\tret\n")
		if !w.do(dir, text, args("-c -o", x+".o", x+".s")) {
			return
		}
		for _, kind := range kinds {
			w.do(dir, text+" "+kind, args("-musl -nostdlib -o", x, x+".o abs.o", kind))
		}
	})
}

func farCode(w *work) {
	dir := w.dir
	write(dir, "far.c", input("far.c"))
	modes := []string{"", "-DBIG", "-DBIG -fPIC", "-DBIG -musl -fPIE"}
	w.each(len(modes), func(i int) { w.do(dir, modes[i], args(modes[i], fmt.Sprintf("-c -o far%d.o far.c", i))) })
}

// relocationNames has every relocation that .reloc can name, and links it.
func relocationNames(w *work) {
	var names []string
	for i := range 1100 {
		if s := elf.R_AARCH64(i).String(); strings.HasPrefix(s, "R_AARCH64_") && !strings.Contains(s, "+") {
			names = append(names, s)
		}
	}
	w.each(len(names), func(i int) {
		dir := w.sub(names[i])
		for _, in := range []string{".text", ".data"} {
			write(dir, "x.s", input("relocs.s")+"\tret\n\t"+in+"\n\t.balign 8\nhere:\t.word 0x90000000, 0xf9400000\n\t.reloc here, "+names[i]+", ldef + 8\n\t.reloc here + 4, "+names[i]+", tdef\n")
			if w.do(dir, names[i]+" "+in, args("-c -o x.o x.s")) {
				for _, kind := range []string{"-static", "-pie", "-shared"} {
					w.do(dir, names[i]+" "+in+" "+kind, args("-musl -nostdlib -o out x.o", kind))
				}
			}
		}
	})
}

// foreignObjects are of another machine, class or kind, or damaged.
func foreignObjects(w *work) {
	dir := w.dir
	w.must(dir, "-musl -c -fPIC -o good.o @testdata/dyn/start.c")
	w.must(dir, "-musl -c -fPIC -o main.o @testdata/dyn/prog.c")
	w.must(dir, "-musl -c -fPIC -o lib.o @testdata/dyn/lib.c")
	w.must(dir, "-musl -shared -o good.so lib.o")
	le := binary.LittleEndian
	for _, src := range []string{"good.o", "good.so"} {
		data, err := os.ReadFile(filepath.Join(dir, src))
		check(err)
		for _, damage := range []struct {
			name string
			do   func(b []byte) []byte
		}{
			{"x86-64", func(b []byte) []byte { le.PutUint16(b[18:], uint16(elf.EM_X86_64)); return b }},
			{"riscv", func(b []byte) []byte { le.PutUint16(b[18:], uint16(elf.EM_RISCV)); return b }},
			{"none", func(b []byte) []byte { le.PutUint16(b[18:], 0); return b }},
			{"class32", func(b []byte) []byte { b[4] = 1; return b }},
			{"big-endian", func(b []byte) []byte { b[5] = 2; return b }},
			{"exec", func(b []byte) []byte { le.PutUint16(b[16:], uint16(elf.ET_EXEC)); return b }},
			{"short", func(b []byte) []byte { return b[:len(b)/2] }},
			{"empty", func(b []byte) []byte { return nil }},
		} {
			name := damage.name + "-" + src
			check(os.WriteFile(filepath.Join(dir, name), damage.do(slices.Clone(data)), 0o644))
			for _, kind := range []string{"", "-musl", "-musl -pie", "-musl -shared", "-r", "-link"} {
				w.do(dir, "", args(kind, "-o out main.o", name))
			}
			w.do(dir, "", args("-ar -o out.a", name))
			w.do(dir, "", args("-c -o out.o", name))
		}
	}
}

// erratum links the sequences of erratum 843419 with each repair.
func erratum(w *work) {
	dir := w.dir
	w.must(dir, "-c -o sites.o @testdata/erratum/sites.s")
	w.must(dir, "-c -o plain.o @testdata/erratum/plain.s")
	// The sequence as data and as code, by both kinds of names. The assembler
	// has names of its own, so these are written into the object.
	for _, d := range []string{"$d", "$d.7", "$x", "$x.7"} {
		label, o := "Z"+d[1:], "data"+strings.ReplaceAll(d[1:], ".", "")+".o"
		write(dir, "data.s", ".text; .globl _start_c; _start_c: ret; .balign 4096; .rept 1022; nop; .endr; "+label+": adrp x9, v; ldr x2, [x0]; ldr x3, [x9, :lo12:v]; Zx.8: ret; .data; .balign 4096; .zero 0x200000; v: .quad 1\n")
		w.must(dir, "-c -o "+o+" data.s")
		object, err := os.ReadFile(filepath.Join(dir, o))
		check(err)
		write(dir, o, strings.ReplaceAll(strings.ReplaceAll(string(object), "\x00"+label+"\x00", "\x00"+d+"\x00"), "\x00Zx.8\x00", "\x00$x.8\x00"))
		w.links(dir, []string{"-musl -nostdlib -static " + o, "-musl -nostdlib -pie " + o})
	}
	w.must(dir, "-c -fPIE -o main.o @testdata/erratum/main.c")
	w.must(dir, "-musl -c -fPIE -o mmain.o @testdata/erratum/main.c")
	var commands []string
	for _, fix := range []string{"", "-Wl,--fix-cortex-a53-843419", "-Wl,--fix-cortex-a53-843419=full", "-Wl,--fix-cortex-a53-843419=adr", "-Wl,--fix-cortex-a53-843419=adrp", "-mno-fix-cortex-a53-843419", "-mfix-cortex-a53-843419"} {
		for _, link := range []string{"main.o sites.o", "-musl mmain.o sites.o", "-musl -pie mmain.o sites.o", "-musl -static-pie mmain.o sites.o", "-musl -shared -Wl,-Bsymbolic sites.o", "-r main.o sites.o", "main.o sites.o plain.o"} {
			commands = append(commands, strings.TrimRight(link+" "+fix, " "))
		}
	}
	w.links(dir, commands)
}

// routines are those that the linker supplies.
func routines(w *work) {
	dir := w.dir
	write(dir, "routines.c", input("routines.c"))
	write(dir, "one.c", "extern char NAME[]; int main(void) { return NAME == 0; }\n")
	for _, code := range []string{"", "-fPIC", "-march=armv8.1-a", "-mno-outline-atomics"} {
		for _, all := range []string{"", "-DALL"} {
			for _, lib := range []string{"", "-musl"} {
				name := strings.NewReplacer(" ", "", "=", "", "-", "").Replace("o" + code + all + lib)
				w.must(dir, strings.Join(args(lib, code, all, "-c -o", name+".o routines.c"), " "))
				kinds := []string{"-musl", "-musl -pie", "-musl -static-pie", "-musl -shared", "-musl -no-pie -Wl,-Bdynamic", "-musl -shared -nostdlib"}
				if lib == "" {
					kinds = []string{"", "-static"}
				}
				for _, kind := range kinds {
					w.do(dir, "", args(kind, "-o out", name+".o"))
				}
			}
		}
	}
	// Each alone.
	names := fields(`a_cas a_cas_p a_barrier a_ctz_64 a_clz_64 __get_tp __set_thread_area _init _fini setjmp longjmp sigsetjmp __restore_rt vfork __clone __unmapself
		__syscall_cp_asm __cp_cancel fegetround __fesetround fetestexcept feclearexcept feraiseexcept fegetenv fesetenv __syscall0 __syscall6 __crtjmp dlsym __tlsdesc_static __tlsdesc_dynamic
		__clear_cache __aarch64_sync_cache_range __aarch64_have_lse_atomics __aarch64_cas16_acq_rel __addtf3 __subtf3 __multf3 __divtf3 __negtf2 __eqtf2 __netf2 __lttf2 __letf2 __gttf2 __getf2 __unordtf2
		__extendsftf2 __extenddftf2 __extendhftf2 __trunctfsf2 __trunctfdf2 __trunctfhf2 __trunctfbf2 __fixtfsi __fixtfdi __fixtfti __fixunstfsi __fixunstfdi __fixunstfti __floatsitf __floatditf __floattitf
		__floatunsitf __floatunditf __floatuntitf __multc3 __divtc3 __powitf2 sqrt fabs fabsf ceil floorf rint lrint llrintf lround fma fmaf fmax fminf trunc round nearbyint copysign memcpy strlen printf read exit sbrk`)
	kinds := []string{"-w", "-musl", "-musl -pie -fPIE", "-musl -shared -fPIC"}
	w.each(len(names)*len(kinds), func(i int) {
		w.do(dir, names[i/len(kinds)]+" "+kinds[i%len(kinds)], args(kinds[i%len(kinds)], fmt.Sprintf("-DNAME=%s -o one%d one.c", names[i/len(kinds)], i)))
	})
}

// ── the assembler ─────────────────────────────────────────────────────────

// instructionRows are instructions of each row of the table, by their names:
// those that are taken in one file, those that are refused in others.
// testdata/instructions.txt is made by generate.go.txt.
func instructionRows(w *work) {
	type group struct {
		name      string
		good, bad []string
	}
	var groups []*group
	for _, l := range inputLines("instructions.txt") {
		switch l[0] {
		case '#':
			groups = append(groups, &group{name: l[2:]})
		case '+':
			g := groups[len(groups)-1]
			g.good = append(g.good, l[1:])
		case '-':
			g := groups[len(groups)-1]
			g.bad = append(g.bad, l[1:])
		}
	}
	w.each(len(groups), func(i int) {
		g := groups[i]
		dir := w.sub(fmt.Sprint(i))
		write(dir, "good.s", strings.Join(g.good, "\n")+"\n")
		if !w.do(dir, g.name, args("-c -o out.o good.s")) {
			w.line("%s: REFUSED", g.name) // it is another line already
		}
		for n := 0; len(g.bad) > 0; n++ { // the assembler stops after 100 errors
			k := min(len(g.bad), 80)
			write(dir, "bad.s", strings.Join(g.bad[:k], "\n")+"\n")
			w.do(dir, fmt.Sprint(g.name, " bad ", n), args("-c -o out.o bad.s"))
			g.bad = g.bad[k:]
		}
	})
}

// assemblerTexts are short texts of directives, expressions, macros and errors,
// each by itself.
func assemblerTexts(w *work) {
	lines := slices.Concat(inputLines("snippets.txt"), inputLines("directives.txt"))
	w.each(len(lines), func(i int) {
		dir := w.sub(fmt.Sprint(i))
		write(dir, "t.s", lines[i]+"\n")
		write(dir, "inc.s", ".byte 1; nop\n")
		w.do(dir, lines[i], args("-c -o out.o t.s"))
	})
	dir := w.sub("all")
	write(dir, "encodings.s", input("encodings.s"))
	w.do(dir, "", args("-c -o out.o encodings.s"))
	// The same place in every file and message, over several lines.
	write(dir, "lines.s", "nop\n\tbork x0\n\n.macro m a\n\tbork \\a\n.endm\n\tm x1\n.rept 2\n\tadd x0, x1\n.endr\n.include \"in.s\"\n# 70 \"other.S\"\n\tldr x0, [w1]\n\t.warning \"w\"\n")
	write(dir, "in.s", "nop\n nosuch\n")
	for _, o := range []string{"", "-Wa,-W", "-Wa,--fatal-warnings", "-w"} {
		w.do(dir, "", args(o, "-c -o out.o lines.s"))
	}
	write(dir, "x.S", "#include \"in.h\"\n#define F(n) .globl n; n: mov x0, NUMBER; ret\n#ifdef __ASSEMBLER__\nF(one)\n#endif\n#ifdef __aarch64__\nF(two)\n.byte VALUE\n#endif\n#if __PIC__\n.byte 2\n#endif\n# a comment\n\t.p2align 5\n\tb one // x\n")
	write(dir, "in.h", "#define NUMBER 12\n")
	for _, o := range []string{
		"", "-DVALUE=3", "-DVALUE=3 -fPIC", "-Wa,--defsym,VALUE=4", "-Wa,--defsym,VALUE=x", "-Wa,--noexecstack -DVALUE=1", "-Wa,--execstack -DVALUE=1", "-Wa,-march=armv8.2-a -DVALUE=1", "-Wa,-nosuch", "-DVALUE=1 -march=armv8-a+crc", "-DVALUE=1 -MD -MF -",
	} {
		w.do(dir, "", args(o, "-c -o out.o x.S"))
	}
	w.do(dir, "", args("-E x.S"))
	w.do(dir, "", args("-x assembler -c -o out.o x.S"))
	w.do(dir, "", args("-x assembler-with-cpp -DVALUE=1 -c -o out.o x.S"))
	// Distances that decide between the forms of what is after them.
	for _, n := range []string{"32760", "32764", "32768", "1048568", "1048572", "1048576"} {
		for _, insn := range []string{"tbz x1, #3, l", "tbnz w1, #3, l", "cbz x1, l", "b.eq l", "adr x1, l", "ldr x1, l", "b l", "bl l"} {
			write(dir, "far.s", insn+"\n.space "+n+"\nl: "+strings.TrimSuffix(insn, "l")+"l - "+n+"\n")
			w.do(dir, insn+" over "+n, args("-c -o out.o far.s"))
		}
	}
}

// assemblerFiles are whole files: those of the tests, of musl and of programs.
func assemblerFiles(w *work) {
	files := w.filesWith("testdata", `\.[sS]$`)
	for _, dir := range fields("musl/src musl/crt musl/arch/aarch64 third-party") {
		files = append(files, w.filesWithout(dir, `\.[sS]$`)...)
	}
	files = slices.DeleteFunc(files, func(f string) bool {
		// Of other machines there are a great many, which are all errors.
		return strings.Contains(f, "/programs/src/") && !regexp.MustCompile(`(?i)aarch64|arm64|armv8`).MatchString(f) ||
			strings.Contains(f, "/musl/") && !strings.Contains(f, "aarch64")
	})
	if len(files) < 20 {
		fatal("%s: only %d files", w.name, len(files))
	}
	w.each(len(files), func(i int) {
		dir := w.sub(fmt.Sprint(i))
		for _, o := range []string{"-w", "-w -fPIC -DPIC -DSHARED"} {
			w.do(dir, o+" "+w.rel(files[i]), args(o, "-I", filepath.Dir(files[i]), "-I", filepath.Dir(files[i])+"/../../include", "-c -o out.o", files[i]))
		}
	})
}

// asmStatements are asm statements that are errors, most of them, and in
// testdata/asmgood.txt some that are none, in each mode.
func asmStatements(w *work) {
	stmts := inputLines("asmstmts.txt")
	w.each(len(stmts), func(i int) {
		dir := w.sub(fmt.Sprint(i))
		write(dir, "a.c", "void f(long x, long *p, double d, const long k) {\n struct { int a, b : 3; } s = { 0, 0 }; (void)s;\n "+stmts[i]+"\n}\n")
		w.do(dir, stmts[i], args("-c -o a.o a.c"))
	})
	dir := w.sub("good")
	good := inputLines("asmgood.txt")
	w.each(len(good), func(i int) {
		name := fmt.Sprintf("a%d", i)
		write(dir, name+".c", "extern int ext; static int here; int g(void);\n"+good[i]+"\n")
		for _, mode := range []string{"-w", "-w -fPIC", "-w -musl -fPIE", "-w -march=armv8.2-a+sve", "-fno-inline-asm"} {
			w.do(dir, mode+" "+good[i], args(mode, "-c -o", name+".o", name+".c"))
		}
	})
}

// ── the front end ─────────────────────────────────────────────────────────

// neon calls each intrinsic of <arm_neon.h> and <arm_acle.h>.
func neon(w *work) {
	lines := inputLines("neon.txt")
	const size = 40
	const arch = "-march=armv8.6-a+crypto+sha3+sm4+fp16+fp16fml+bf16+i8mm+rng+rdma+dotprod+tme"
	n := (len(lines) + size - 1) / size
	w.each(n, func(i int) {
		dir := w.sub(fmt.Sprint(i))
		write(dir, "n.c", "#include <arm_neon.h>\n#include <arm_acle.h>\n"+strings.Join(lines[i*size:min(len(lines), (i+1)*size)], "\n")+"\n")
		w.do(dir, fmt.Sprint("part ", i), args(arch, "-c -o n.o n.c"))
		w.do(dir, fmt.Sprint("part ", i, " armv8-a"), args("-musl -c -o n.o n.c"))
	})
}

// targetFacts is what the front end says of the machine: macros, the layout of
// va_list, how arguments are passed, the target attribute and options.
func targetFacts(w *work) {
	dir := w.dir
	write(dir, "empty.c", "")
	write(dir, "int.c", "int v;\n")
	write(dir, "target.c", input("target.c"))
	arches := fields(`armv8-a armv8.1-a armv8.2-a armv8.3-a armv8.4-a armv8.5-a armv8.6-a armv8.7-a armv8.8-a armv8-r armv9-a armv9.1-a armv9.2-a armv9.3-a armv7-a`)
	extensions := fields(`fp simd crc lse fp16 rcpc rdma dotprod aes sha2 crypto sha3 sm4 fp16fml sve profile rng memtag sb ssbs predres sve2 sve2-sm4 sve2-aes sve2-sha3
		sve2-bitperm tme i8mm f32mm f64mm bf16 flagm pauth ls64 mops cssc nosuch`)
	cpus := fields(`cortex-a34 cortex-a53 cortex-a57 cortex-a72 cortex-a73 thunderx xgene1 exynos-m1 thunderx2t99 cortex-a55 cortex-a76 cortex-a78c cortex-x1 neoverse-n1 neoverse-e1 octeontx2 a64fx
		thunderx3t110 neoverse-v1 neoverse-512tvb saphira cortex-a57.cortex-a53 cortex-r82 cortex-a510 cortex-a710 cortex-x2 cortex-x3 neoverse-n2 neoverse-v2 demeter ampere1 generic nosuch`)
	options := []string{"", "-musl", "-fPIC", "-fpic", "-fPIE", "-fpie", "-mlong-double-64", "-musl -mlong-double-64", "-std=c11", "-std=c90", "-std=gnu2x", "-Ofast", "-ffast-math", "-O2", "-mstrict-align", "-undef",
		"-mcmodel=small", "-mcmodel=tiny", "-mcmodel=large", "-mcmodel=huge", "-mgeneral-regs-only", "-mabi=lp64", "-mabi=ilp32", "-mbranch-protection=standard", "-mtls-dialect=desc", "-moutline-atomics", "-mtune=cortex-a72", "-mtune=nosuch",
		"-mbig-endian", "-mlittle-endian", "-m64", "-m32", "-fsigned-char", "-funsigned-char", "-fshort-enums", "-ffreestanding", "-nostdinc", "-trigraphs", "-mlong-double-128", "--target=nosuch"}
	for _, a := range arches {
		options = append(options, "-march="+a)
	}
	for _, e := range extensions {
		options = append(options, "-march=armv8-a+"+e, "-march=armv8.6-a+sve2+sm4+sha3+no"+e, "-mcpu=cortex-a76+"+e)
	}
	for _, c := range cpus {
		options = append(options, "-mcpu="+c)
	}
	w.each(len(options), func(i int) {
		w.do(dir, options[i]+" macros", args(options[i], "-dM -E empty.c"))
		w.do(dir, options[i]+" target.c", args(options[i], "-w -c -o", fmt.Sprint("t", i, ".o"), "target.c"))
	})
	for _, q := range fields("-dumpmachine -dumpversion -dumpfullversion --version -v --help -print-multiarch -print-multi-directory -print-multi-os-directory -print-search-dirs -print-libgcc-file-name -print-prog-name=ld -print-file-name=libc.a -Wl,--version") {
		w.do(dir, "", []string{q})
		w.do(dir, "", []string{"-musl", q})
	}
	w.do(dir, "", args("-musl -v -c -o v.o int.c"))
	w.do(dir, "", args("-S -o /dev/null int.c"))
	w.do(dir, "", args("-S int.c"))
	sources := strings.Split(strings.TrimRight(input("targets.txt"), "\n"), "\n%%\n")
	w.each(len(sources), func(i int) {
		sub := w.sub(fmt.Sprint("s", i))
		write(sub, "a.c", sources[i]+"\n")
		w.do(sub, fmt.Sprintf("source %d", i), args("-Wall -c -o a.o a.c"))
	})
	// Which names there are: __has_builtin, __has_attribute and __has_include.
	var ask strings.Builder
	ask.WriteString("#define HAS(x) x\n")
	for _, file := range []string{"gcc_builtins.txt", "gcc_attributes.txt"} {
		data, err := os.ReadFile(filepath.Join(w.root, "testdata/hasop", file))
		check(err)
		op := map[string]string{"gcc_builtins.txt": "__has_builtin", "gcc_attributes.txt": "__has_attribute"}[file]
		for _, name := range regexp.MustCompile(`(?m)^\w+`).FindAllString(string(data), -1) {
			fmt.Fprintf(&ask, "#if %s(%s)\nyes %s\n#endif\n", op, name, name)
		}
	}
	write(dir, "has.c", ask.String())
	w.do(dir, "names", args("-E has.c"))
	for _, h := range fields("arm_neon.h arm_acle.h arm_fp16.h arm_bf16.h arm_sve.h stdarg.h float.h stdatomic.h limits.h stddef.h stdint.h") {
		write(dir, h+".c", "#include <"+h+">\nint v;\n")
		for _, o := range []string{"-w", "-musl", "-march=armv8-a+nosimd", "-ffreestanding"} {
			w.do(dir, "", args(o, "-E", h+".c"))
			w.do(dir, "", args(o, "-dM -E", h+".c"))
			w.do(dir, "", args(o, "-c -o h.o", h+".c"))
		}
	}
}
