// macdyn_test.go — libraries and plug-ins for macOS (GAST-156).
//
// The program of testdata/mac/dyn.h is five files: two libraries, of which
// one uses the other, a plug-in in two links (one that names the program
// which loads it, and one that looks for everything when it is loaded), and
// the program. On Linux each is linked by gaston's linker and checked: by the
// checker of the tests, by LLVM's tools, and against LLVM's linker, which
// links the same files against the libraries that gaston made. On a Mac the
// program runs, with every part made by gaston, by Apple's tools, and by one
// for the other.
package main

import (
	"bytes"
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

// The names that programs name the two libraries by: one is looked for in
// the directories that the program says (LC_RPATH), the other beside what
// loads it.
const (
	macDynInnerName = "@rpath/libdyninner.dylib"
	macDynOuterName = "@loader_path/lib/libdynouter.dylib"
	macDynExports   = "testdata/mac/dyn_outer.exp"
)

// macDynObjects compiles the four sources of the program with cc, once for
// all the tests, and returns the object files by the name of each part.
func macDynObjects(t *testing.T, cc abiCC) map[string]string {
	t.Helper()
	macDynMade.Lock()
	defer macDynMade.Unlock()
	if objs := macDynMade.by[cc.name]; objs != nil {
		return objs
	}
	dir, err := os.MkdirTemp(testTmp, "dyn-")
	if err != nil {
		t.Fatal(err)
	}
	objs := map[string]string{}
	for _, part := range []string{"inner", "outer", "plugin", "main"} {
		objs[part] = filepath.Join(dir, part+".o")
		if err := cc.compile("testdata/mac/dyn_"+part+".c", objs[part]); err != nil {
			t.Fatal(err)
		}
	}
	macDynMade.by[cc.name] = objs
	return objs
}

var macDynMade = struct {
	sync.Mutex
	by map[string]map[string]string // by the name of the compiler
}{by: map[string]map[string]string{}}

// wantLibraryID checks what the library at path says of itself.
func wantLibraryID(t *testing.T, path, name string, current, compat uint32) *macLibrary {
	t.Helper()
	lib, err := loadMacDylib(path)
	if err != nil {
		t.Fatal(err)
	}
	if lib.installName != name || lib.currentVersion != current || lib.compatVersion != compat {
		t.Errorf("%s says that it is %s, version %#x, compatible from %#x: want %s, %#x and %#x", filepath.Base(path),
			lib.installName, lib.currentVersion, lib.compatVersion, name, current, compat)
	}
	return lib
}

// exportLines is what the file at path exports, as the reader of libraries
// finds it, without the name of the library.
func exportLines(t *testing.T, p *macProgram) []string {
	t.Helper()
	w := p.edit[machoLCDyldExportsTrie]
	var names []string
	for name, e := range readTrie(t, p.data[w[0]:][:w[1]]) {
		if e[0]&machoExportKindMask == machoExportKindTLV {
			name += " (thread-local)"
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// TestMacOSLinkLibraries links the two libraries, the plug-ins and the
// program on any host.
func TestMacOSLinkLibraries(t *testing.T) {
	llvmTool(t, "clang")
	list, err := macSymbolList("-exported_symbols_list", macDynExports)
	if err != nil {
		t.Fatal(err)
	}
	for _, cc := range []abiCC{abiGastonMachO(t), abiClangMachO("-O2")} {
		t.Run(cc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "lib"), 0o777); err != nil {
				t.Fatal(err)
			}
			objs := macDynObjects(t, cc)
			inner, outer := filepath.Join(dir, "lib/libdyninner.dylib"), filepath.Join(dir, "lib/libdynouter.dylib")
			prog := filepath.Join(dir, "prog")
			system := "/usr/lib/libSystem.B.dylib"
			for _, step := range []struct {
				file  string
				opts  macLinkOptions
				files []string
				lld   []string // the same for LLVM's linker
				// What the file has to say: the libraries that it names,
				// what it exports, and of some symbols where they are
				// found.
				libs, exports, bound []string
			}{
				{inner, macLinkOptions{kind: macDylibFile, installName: macDynInnerName}, []string{objs["inner"]},
					[]string{"-dylib", "-install_name", macDynInnerName},
					[]string{system},
					[]string{"_inner_add", "_inner_bump", "_inner_count", "_inner_note", "_inner_order", "_inner_tls (thread-local)", "_inner_tls_address"},
					[]string{"___cxa_atexit " + system, "__tlv_bootstrap " + system}},
				{outer, macLinkOptions{kind: macDylibFile, installName: macDynOuterName, currentVersion: 2<<16 | 3<<8 | 4,
					compatVersion: 1 << 16, exportOnly: list}, []string{objs["outer"], inner},
					[]string{"-dylib", "-install_name", macDynOuterName, "-current_version", "2.3.4", "-compatibility_version", "1",
						"-exported_symbols_list", macDynExports},
					[]string{macDynInnerName, system},
					[]string{"_outer_make", "_outer_pointer", "_outer_sum", "_outer_table", "_outer_tls_of_inner", "_outer_twice"},
					[]string{"_inner_add " + macDynInnerName, "_inner_tls " + macDynInnerName}},
				{prog, macLinkOptions{rpaths: []string{"@executable_path/lib"}}, []string{objs["main"], outer, inner},
					[]string{"-rpath", "@executable_path/lib"},
					[]string{macDynOuterName, macDynInnerName, system},
					[]string{"__mh_execute_header", "_host_callback", "_host_value", "_main"},
					[]string{"_inner_count " + macDynInnerName, "_inner_tls " + macDynInnerName, "_outer_twice " + macDynOuterName}},
				{filepath.Join(dir, "plugin-of-prog.bundle"), macLinkOptions{kind: macBundleFile, bundleLoader: prog},
					[]string{objs["plugin"], outer, inner}, []string{"-bundle", "-bundle_loader", prog},
					[]string{macDynOuterName, macDynInnerName, system},
					[]string{"_plugin_address", "_plugin_run"},
					[]string{"_host_callback (the program that loads it)", "_host_value (the program that loads it)",
						"_inner_note " + macDynInnerName, "_outer_twice " + macDynOuterName}},
				{filepath.Join(dir, "plugin-any.bundle"), macLinkOptions{kind: macBundleFile, dynamicLookup: true},
					[]string{objs["plugin"]}, []string{"-bundle", "-undefined", "dynamic_lookup"},
					[]string{system},
					[]string{"_plugin_address", "_plugin_run"},
					[]string{"_host_callback (any library)", "_host_value (any library)", "_inner_note (any library)",
						"_outer_twice (any library)", "_printf " + system}},
			} {
				t.Run(filepath.Base(step.file), func(t *testing.T) {
					step.opts.output = step.file
					im, data := linkForTest(t, step.opts, step.files...)
					p := checkMacProgram(t, im, data)
					if err := os.WriteFile(step.file, data, 0o777); err != nil {
						t.Fatal(err)
					}
					if _, again := linkForTest(t, step.opts, step.files...); !bytes.Equal(again, data) {
						t.Error("the same link, a second time, gives another file")
					}
					if !slices.Equal(p.libs, step.libs) {
						t.Errorf("it names the libraries %v, want %v", p.libs, step.libs)
					}
					sameLines(t, "what it exports", exportLines(t, p), step.exports)
					bound := im.link.bindings()
					for _, want := range step.bound {
						if !slices.Contains(bound, want) {
							t.Errorf("where its symbols are found: no %q among\n  %s", want, strings.Join(bound, "\n  "))
						}
					}

					// LLVM's tools read it, and LLVM's linker makes the
					// same of the same files.
					llvmReads(t, step.file, []string{"llvm-otool", "-l"}, []string{"llvm-objdump", "--macho", "--chained-fixups"},
						[]string{"llvm-objdump", "--macho", "--exports-trie"}, []string{"llvm-objdump", "--macho", "--function-starts"},
						[]string{"llvm-objdump", "--macho", "--indirect-symbols"}, []string{"llvm-objdump", "--macho", "-d"})
					ref := step.file + ".lld"
					macLD(t, append(append(step.lld, "-syslibroot", macLinkSDK, "-fixup_chains", "-lSystem", "-o", ref), step.files...)...)
					sameLines(t, "the words that dyld sets (gaston's linker, LLVM's)", dyldInfoLines(t, step.file), dyldInfoLines(t, ref))
					sameLines(t, "the symbols (gaston's linker, LLVM's)", programSymbolLines(t, step.file), programSymbolLines(t, ref))
				})
			}

			// The library says of itself what the command said, and the
			// reader of libraries, which the next link uses, finds it.
			lib := wantLibraryID(t, outer, macDynOuterName, 2<<16|3<<8|4, 1<<16)
			if _, ok := lib.exports["_outer_internal"]; ok || len(lib.exports) != 6 {
				t.Errorf("libdynouter exports %v", lib.exports)
			}
		})
	}
}

// TestMacOSLinkLibraryOptions: what a command can say of a library and of
// what is exported, and what the linker refuses.
func TestMacOSLinkLibraryOptions(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	objs := macDynObjects(t, abiClangMachO("-O2"))
	inner := filepath.Join(dir, "libdyninner.dylib")
	link := func(t *testing.T, opts macLinkOptions, files ...string) (*macImage, *macProgram) {
		t.Helper()
		if opts.output == "" {
			opts.output = filepath.Join(dir, "out")
		}
		im, data := linkForTest(t, opts, files...)
		return im, checkMacProgram(t, im, data)
	}

	// Without -install_name a library is named as the command names its
	// file.
	_, data := linkForTest(t, macLinkOptions{kind: macDylibFile, output: inner}, objs["inner"])
	if err := os.WriteFile(inner, data, 0o777); err != nil {
		t.Fatal(err)
	}
	wantLibraryID(t, inner, inner, 0, 0)

	t.Run("room for names", func(t *testing.T) {
		// -headerpad_max_install_names: after the load commands there is
		// room for each name of a library to become a path of 1024
		// bytes.
		room := func(p *macProgram) uint64 {
			return uint64(p.file.Sections[0].Offset) - machoHeaderLen - uint64(p.file.Cmdsz)
		}
		opts := macLinkOptions{kind: macDylibFile, installName: macDynOuterName, rpaths: []string{"@loader_path"}}
		_, plain := link(t, opts, objs["outer"], inner)
		opts.headerPadNames = true
		_, padded := link(t, opts, objs["outer"], inner)
		names := []string{macDynOuterName, inner, "/usr/lib/libSystem.B.dylib", "@loader_path"}
		var want uint64
		for _, n := range names {
			want += uint64(macMaxPath - len(n))
		}
		if got := room(padded); room(plain) >= want || got < want || got > want+16 {
			t.Errorf("the room after the load commands is %d bytes, and %d without the option: want %d", got, room(plain), want)
		}
	})

	t.Run("lists", func(t *testing.T) {
		// What is left out of the exports is still in the library, as a
		// symbol of its own; a pattern stands for every name that it
		// fits.
		_, p := link(t, macLinkOptions{kind: macDylibFile, exportNot: []string{"_inner_tls*", "_inner_note"}}, objs["inner"])
		sameLines(t, "the exports with two kept in", exportLines(t, p), []string{"_inner_add", "_inner_bump", "_inner_count", "_inner_order"})
		syms, err := machoSymtab(p.file, p.data)
		if err != nil {
			t.Fatal(err)
		}
		own := func(syms []macho.Symbol, name string) {
			t.Helper()
			i := slices.IndexFunc(syms, func(s macho.Symbol) bool { return s.Name == name })
			if i < 0 {
				t.Errorf("%s is no symbol of the library", name)
			} else if s := syms[i]; s.Type&machoNExt != 0 || s.Type&machoNPExt == 0 || s.Type&machoNTypeMask != machoNSect {
				t.Errorf("%s is a symbol of type %#x, want one of the file's own that files shared", name, s.Type)
			}
		}
		own(syms, "_inner_note")
		// Both lists: what the first has and the second has not.
		_, p = link(t, macLinkOptions{kind: macDylibFile, exportOnly: []string{"_inner_[ab]*", "_inner_count"}, exportNot: []string{"_inner_bump"}}, objs["inner"])
		sameLines(t, "the exports of both lists", exportLines(t, p), []string{"_inner_add", "_inner_count"})
		// A list that names nothing, or whose pattern fits nothing:
		// the library exports nothing, has no trie, and LLVM's tool
		// reads that. A tentative definition that is not exported is
		// a symbol of the library's own like the others.
		tentative := filepath.Join(dir, "tentative.o")
		src := filepath.Join(dir, "tentative.c")
		if err := os.WriteFile(src, []byte("int tentative;\nint uses(void) { return tentative; }\n"), 0o666); err != nil {
			t.Fatal(err)
		}
		clangMachO(t, src, tentative, "-fcommon")
		for name, opts := range map[string]macLinkOptions{
			"empty":   {kind: macDylibFile, exportListed: true},
			"pattern": {kind: macBundleFile, exportOnly: []string{"_zz*"}},
		} {
			opts.output = filepath.Join(dir, "nothing-"+name)
			im, data := linkForTest(t, opts, tentative)
			p := checkMacProgram(t, im, data)
			if w := p.edit[machoLCDyldExportsTrie]; w[1] != 0 {
				t.Errorf("%s: the file exports nothing and has a trie of %d bytes", name, w[1])
			}
			syms, err := machoSymtab(p.file, p.data)
			if err != nil {
				t.Fatal(err)
			}
			own(syms, "_tentative")
			own(syms, "_uses")
			if err := os.WriteFile(opts.output, data, 0o777); err != nil {
				t.Fatal(err)
			}
			llvmReads(t, opts.output, []string{"llvm-objdump", "--macho", "--exports-trie"}, []string{"llvm-nm", "-m"})
		}
		// A program has the lists too, and exports its start whatever
		// they say.
		_, p = link(t, macLinkOptions{exportOnly: []string{"_host_value"}, rpaths: []string{"@loader_path"}}, objs["main"], objs["outer"], objs["inner"])
		sameLines(t, "the exports of a program", exportLines(t, p), []string{"__mh_execute_header", "_host_value"})
		// A symbol that is listed and hidden is not exported, and the
		// link says so.
		var said []string
		opts := macLinkOptions{kind: macDylibFile, exportOnly: []string{"_outer_hidden", "_outer_sum"}, dynamicLookup: true}
		opts.warn = func(format string, args ...any) { said = append(said, format) }
		_, p = link(t, opts, objs["outer"])
		sameLines(t, "the exports where the list names a hidden symbol", exportLines(t, p), []string{"_outer_sum"})
		if len(said) != 1 || !strings.Contains(said[0], "hides it") {
			t.Errorf("of the hidden symbol in the list the link says %q", said)
		}
	})

	t.Run("a library's own start", func(t *testing.T) {
		// Each kind of file has its own symbol for where it begins, and
		// not that of another kind.
		src := filepath.Join(dir, "start.c")
		text := "extern char header __asm(\"__mh_dylib_header\");\nextern void *__dso_handle;\n" +
			"char *start = &header;\nvoid *handle(void) { return &__dso_handle; }\n"
		if err := os.WriteFile(src, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
		obj := filepath.Join(dir, "start.o")
		clangMachO(t, src, obj)
		im, p := link(t, macLinkOptions{kind: macDylibFile}, obj)
		at, _, err := im.addrOf(macRef{sym: im.link.globals["_start"].def})
		if err != nil {
			t.Fatal(err)
		}
		if fx, ok := p.fixups[at]; !ok || fx.bind || fx.target != 0 {
			t.Errorf("the address of the start of the library is set to %v, want the address 0", fx)
		}
		for _, kind := range []macOutputKind{macBundleFile, macProgramFile} {
			opts := macLinkOptions{kind: kind, sysroot: macLinkSDK, output: filepath.Join(dir, "out"), inputs: []macInput{{file: obj}}}
			if kind == macProgramFile {
				opts.entry = "_handle"
			}
			if _, err := macLinkProgram(opts); err == nil || !strings.Contains(err.Error(), "undefined symbols") ||
				!strings.Contains(err.Error(), "'__mh_dylib_header'") {
				t.Errorf("in a %s the error is %v, want that __mh_dylib_header is undefined", kind, err)
			}
		}
	})

	for _, tt := range []struct {
		name  string
		opts  macLinkOptions
		files []string
		want  string
	}{
		{"a start", macLinkOptions{kind: macDylibFile, entry: "_inner_add"}, []string{objs["inner"]},
			"-e _inner_add: a library has no place where it starts"},
		{"listed and nowhere", macLinkOptions{kind: macDylibFile, exportOnly: []string{"_inner_add", "_nowhere"}}, []string{objs["inner"]},
			"'_nowhere' (referenced by the list of exported symbols)"},
		{"listed and another library's", macLinkOptions{kind: macDylibFile, exportOnly: []string{"_printf"}}, []string{objs["inner"]},
			"'_printf' is to be exported, and it is /usr/lib/libSystem.B.dylib that has it"},
		{"a stack", macLinkOptions{kind: macBundleFile, stackSize: 1 << 20, dynamicLookup: true}, []string{objs["plugin"]},
			"-stack_size: a plug-in has no stack of its own"},
		{"a pattern is no name", macLinkOptions{roots: []string{"_no_such[1]"}}, []string{objs["main"], objs["outer"], objs["inner"]},
			"'_no_such[1]' (referenced by the command)"},
		{"a plug-in's program for a library", macLinkOptions{kind: macDylibFile, bundleLoader: inner}, []string{objs["inner"]},
			"-bundle_loader " + inner + ": it names the program that loads a plug-in, and the link makes a library"},
		{"loaded by a library", macLinkOptions{kind: macBundleFile, bundleLoader: inner}, []string{objs["plugin"]},
			"-bundle_loader " + inner + ": is not a program"},
		{"loaded by nothing", macLinkOptions{kind: macBundleFile, bundleLoader: filepath.Join(dir, "none")}, []string{objs["plugin"]},
			"no such file"},
		{"undefined in a library", macLinkOptions{kind: macDylibFile}, []string{objs["outer"]},
			"undefined symbols:\n  '_inner_add'"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := tt.opts
			for _, f := range tt.files {
				opts.inputs = append(opts.inputs, macInput{file: f})
			}
			opts.sysroot, opts.output = macLinkSDK, filepath.Join(dir, "bad")
			_, err := macLinkProgram(opts)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the error is %v, want one with %q", err, tt.want)
			}
		})
	}
}

// TestMacOSLinkLibraryCommand: the command makes a library and a plug-in, with
// the options that clang has for them.
func TestMacOSLinkLibraryCommand(t *testing.T) {
	dir := tree(t, map[string]string{
		"one.c":    "int two(int);\nint three(int);\nint main(void) { return two(40) + three(1); }\n",
		"two.c":    "int two(int x) { return x + 2; }\nint kept_in(int x) { return x; }\n",
		"three.c":  "int three(int x) { return x + 3; }\n",
		"plug.c":   "int two(int);\nint main(void);\nint plug(void) { return two(1) + (main != 0); }\n",
		"two.list": "# of libtwo\n_two\n",
		"h.c":      "__attribute__((visibility(\"hidden\"))) int h(void) { return 1; }\nint g(void) { return h(); }\n",
		"h.list":   "_h\n_g\n",
	})
	run := macCommandIn(t, dir)
	read := func(name string, want uint32) *macProgram {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		p := readMacProgram(t, data)
		if uint32(p.file.Type) != want {
			t.Errorf("%s is a file of type %v, want %d", name, p.file.Type, want)
		}
		return p
	}
	ok := func(r ran) { t.Helper(); ranClean(t, r) }

	// A library, as clang's driver takes the options and as the linker
	// does; -shared is -dynamiclib.
	ok(run("-dynamiclib", "two.c", "-o", "libtwo.dylib", "-install_name", "@rpath/libtwo.1.dylib", "-current_version", "1.2.3",
		"-compatibility_version", "1", "-exported_symbols_list", "two.list", "-headerpad_max_install_names", "-single_module"))
	wantLibraryID(t, filepath.Join(dir, "libtwo.dylib"), "@rpath/libtwo.1.dylib", 1<<16|2<<8|3, 1<<16)
	sameLines(t, "what libtwo exports", exportLines(t, read("libtwo.dylib", machoTypeDylib)), []string{"_two"})
	ok(run("-shared", "-fPIC", "three.c", "-o", "libthree.dylib", "-Wl,-dylib_install_name,/opt/lib/libthree.dylib",
		"-Wl,-dylib_current_version,4", "-Wl,-unexported_symbol,_none"))
	wantLibraryID(t, filepath.Join(dir, "libthree.dylib"), "/opt/lib/libthree.dylib", 4<<16, 0)
	// A list that names nothing: a library that exports nothing.
	ok(run("-dynamiclib", "two.c", "-o", "libnone.dylib", "-exported_symbols_list", "/dev/null"))
	sameLines(t, "what a library exports whose list is empty", exportLines(t, read("libnone.dylib", machoTypeDylib)), nil)
	// A program that is linked with them names them as they name
	// themselves.
	ok(run("one.c", "-L.", "-ltwo", "libthree.dylib", "-o", "prog", "-Wl,-rpath,@executable_path"))
	if p := read("prog", machoTypeExecute); !slices.Equal(p.libs, []string{"@rpath/libtwo.1.dylib", "/opt/lib/libthree.dylib", "/usr/lib/libSystem.B.dylib"}) {
		t.Errorf("the program names the libraries %v", p.libs)
	}
	// A plug-in: of that program, and of whatever loads it.
	ok(run("-bundle", "plug.c", "-o", "of-prog.bundle", "-bundle_loader", "prog", "-L.", "-ltwo"))
	if p := read("of-prog.bundle", machoTypeBundle); !slices.Equal(p.libs, []string{"@rpath/libtwo.1.dylib", "/usr/lib/libSystem.B.dylib"}) {
		t.Errorf("the plug-in names the libraries %v", p.libs)
	}
	ok(run("-bundle", "plug.c", "-o", "any.bundle", "-undefined", "dynamic_lookup"))
	read("any.bundle", machoTypeBundle)

	for _, tt := range []struct{ args, want string }{
		{"two.c -dynamiclib -bundle", "'-bundle': the command asks for a library too"},
		{"two.c -bundle -shared", "'-bundle': the command asks for a library too"},
		{"one.c -L. -ltwo libthree.dylib -install_name x", "'-install_name': it says something of a library, and the command makes a program"},
		{"plug.c -bundle -L. -ltwo -bundle_loader prog -current_version 2", "'-current_version': it says something of a library, and the command makes a plug-in"},
		{"two.c -dynamiclib -bundle_loader prog", "-bundle_loader prog: it names the program that loads a plug-in, and the link makes a library"},
		{"plug.c -bundle -L. -ltwo -bundle_loader libtwo.dylib", "-bundle_loader libtwo.dylib: is not a program"},
		{"two.c -dynamiclib -current_version 1.2.3.4", "'-current_version 1.2.3.4': a version has up to three numbers"},
		{"two.c -dynamiclib -current_version 70000", "'-current_version 70000': 70000 is more than 65535"},
		{"two.c -dynamiclib -compatibility_version 1.x", "'-compatibility_version 1.x': 'x' is not a number"},
		{"two.c -dynamiclib -Wl,-undefined,suppress", "'-undefined suppress': only with -flat_namespace"},
		{"two.c -dynamiclib -exported_symbols_list none.list", "'-exported_symbols_list none.list': open none.list"},
		{"two.c -dynamiclib -Wl,-exported_symbol,_three", "'_three' (referenced by the list of exported symbols)"},
		{"two.c -dynamiclib -Wl,-e,_two", "-e _two: a library has no place where it starts"},
		{"plug.c -dynamiclib", "undefined symbols:\n  '_main' (referenced by plug.c)"},
	} {
		r := run(append(strings.Fields(tt.args), "-o", "bad")...)
		if r.status != 1 || !strings.Contains(r.stderr, tt.want) {
			t.Errorf("%s: status %d and %q, want an error with %q", tt.args, r.status, r.stderr, tt.want)
		}
		if fileExists(filepath.Join(dir, "bad")) {
			t.Errorf("%s: a file was written", tt.args)
			os.Remove(filepath.Join(dir, "bad"))
		}
	}
	// A symbol that the list names and a file hides: a warning, and the
	// library is made.
	r := run("-dynamiclib", "h.c", "-o", "libh.dylib", "-exported_symbols_list", "h.list")
	if r.status != 0 || !strings.Contains(r.stderr, "warning: linker: '_h' is to be exported, and h.c hides it") {
		t.Errorf("a hidden symbol in the list: status %d and %q", r.status, r.stderr)
	}
}

// ── on a Mac ─────────────────────────────────────────────────────────────────

// macDynMaker is who makes a part of the test program: the compiler of its
// object files, and what links them.
type macDynMaker struct {
	cc abiCC
	ld macDynLinker
}

// macDynLinker links what the test program is made of: the cc of the Mac, or
// gaston. loud is that the linker may have something to say of the command,
// which is then written down and no failure.
type macDynLinker struct {
	name string
	link func(t *testing.T, out string, loud bool, args ...string)
}

func macDynLinkers() (cc, gaston macDynLinker) {
	cc = macDynLinker{"cc", func(t *testing.T, out string, loud bool, args ...string) {
		t.Helper()
		said, err := exec.Command("cc", append([]string{"-o", out}, args...)...).CombinedOutput()
		if err != nil || len(said) > 0 && !loud {
			t.Fatalf("cc links %s: %v\n%s", filepath.Base(out), err, said)
		}
		if len(said) > 0 {
			t.Logf("cc links %s, and says:\n%s", filepath.Base(out), said)
		}
	}}
	gaston = macDynLinker{"gaston", func(t *testing.T, out string, loud bool, args ...string) {
		t.Helper()
		gastonLinks(t, out, args...)
	}}
	return cc, gaston
}

// macDynBuilt is the test program in a directory.
type macDynBuilt struct {
	dir, inner, outer, prog string
	plugins                 []string
	// byGaston are the files that gaston's linker made.
	byGaston []string
}

// buildLibraries makes the two libraries in dir/lib, from objs.
func (b *macDynBuilt) buildLibraries(t *testing.T, objs map[string]string, ld macDynLinker, more ...string) {
	t.Helper()
	lib := filepath.Join(b.dir, "lib")
	if err := os.MkdirAll(lib, 0o777); err != nil {
		t.Fatal(err)
	}
	b.inner, b.outer = filepath.Join(lib, "libdyninner.dylib"), filepath.Join(lib, "libdynouter.dylib")
	ld.link(t, b.inner, false, append([]string{"-dynamiclib", "-install_name", macDynInnerName, objs["inner"]}, more...)...)
	ld.link(t, b.outer, false, "-dynamiclib", "-install_name", macDynOuterName, "-current_version", "2.3.4", "-compatibility_version", "1",
		"-exported_symbols_list", macDynExports, objs["outer"], "-L"+lib, "-ldyninner")
	if ld.name == "gaston" {
		b.byGaston = append(b.byGaston, b.inner, b.outer)
	}
}

// buildProgram makes the program and the two plug-ins in dir, from objs and
// the libraries.
func (b *macDynBuilt) buildProgram(t *testing.T, objs map[string]string, ld macDynLinker) {
	t.Helper()
	lib := filepath.Join(b.dir, "lib")
	b.prog = filepath.Join(b.dir, "prog")
	ld.link(t, b.prog, false, objs["main"], "-L"+lib, "-ldynouter", "-ldyninner", "-Wl,-rpath,@executable_path/lib")
	b.plugins = []string{filepath.Join(b.dir, "plugin-of-prog.bundle"), filepath.Join(b.dir, "plugin-any.bundle")}
	ld.link(t, b.plugins[0], false, "-bundle", "-bundle_loader", b.prog, objs["plugin"], "-L"+lib, "-ldynouter", "-ldyninner")
	// The linker of a Mac has had a warning for this, by its version.
	ld.link(t, b.plugins[1], true, "-bundle", "-undefined", "dynamic_lookup", objs["plugin"])
	if ld.name == "gaston" {
		b.byGaston = append(b.byGaston, b.prog, b.plugins[0], b.plugins[1])
	}
}

// macDynWant is what the program prints when it loads the first plugins of
// its two plug-ins: dyn.want without what it prints of the others.
func macDynWant(t *testing.T, plugins int) string {
	t.Helper()
	want, err := os.ReadFile("testdata/mac/dyn.want")
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	of := 0 // the plug-in that a line is about, 0 for none
	for _, line := range strings.SplitAfter(string(want), "\n") {
		switch rest, ok := strings.CutPrefix(line, "plug-in "); {
		case ok:
			of = int(rest[0] - '0')
		case !strings.HasPrefix(line, "plug-in:"): // what a plug-in says itself, as it is closed
			of = 0
		}
		if of <= plugins {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "")
}

// TestMacOSDynWant: what macDynWant leaves of dyn.want, on any host.
func TestMacOSDynWant(t *testing.T) {
	all, err := os.ReadFile("testdata/mac/dyn.want")
	if err != nil {
		t.Fatal(err)
	}
	if macDynWant(t, 2) != string(all) {
		t.Error("with both plug-ins it is not all of dyn.want")
	}
	for plugins, lines := range []int{0, 5} {
		got := macDynWant(t, plugins)
		if n := strings.Count(got, "plug-in"); n != lines || strings.Count(string(all), "\n")-strings.Count(got, "\n") != 10-lines {
			t.Errorf("with %d plug-ins, %d lines of plug-ins are left, want %d:\n%s", plugins, n, lines, got)
		}
	}
}

// TestMacOSRunLibraries: the program with its libraries and plug-ins on a Mac.
// Every part is made by gaston alone and by Apple's tools alone; gaston's
// libraries are used by Apple's program, and Apple's by gaston's; and each
// compiler's object files are linked by the other's linker. The program
// prints the same every time, and the tools of the Mac take every file that
// gaston's linker made.
func TestMacOSRunLibraries(t *testing.T) {
	needMac(t)
	cc, gaston := macDynLinkers()
	type maker = macDynMaker
	byGaston, byApple := maker{abiGastonMachO(t), gaston}, maker{abiClangMachO("-O2"), cc}
	for _, tt := range []struct {
		name            string
		libraries, rest maker
	}{
		{"gaston", byGaston, byGaston},
		{"apple", byApple, byApple},
		{"gaston's libraries, apple's program", byGaston, byApple},
		{"apple's libraries, gaston's program", byApple, byGaston},
		{"gaston's object files, apple's linker", maker{byGaston.cc, cc}, maker{byGaston.cc, cc}},
		{"apple's object files, gaston's linker", maker{abiClangMachO("-O0"), gaston}, maker{abiClangMachO("-O0"), gaston}},
	} {
		t.Run(strings.NewReplacer(" ", "_", ",", "", "'", "").Replace(tt.name), func(t *testing.T) {
			b := &macDynBuilt{dir: t.TempDir()}
			b.buildLibraries(t, macDynObjects(t, tt.libraries.cc), tt.libraries.ld)
			b.buildProgram(t, macDynObjects(t, tt.rest.cc), tt.rest.ld)
			if got, want := runProgram(t, b.prog, b.plugins...), macDynWant(t, 2); got != want {
				t.Errorf("not what is wanted: %s\nthe program prints:\n%s", firstDifference(got, want), got)
			}
			for _, file := range b.byGaston {
				said := appleReads(t, file)
				switch file {
				case b.outer:
					got := runIn(t, b.dir, "otool", "-L", file).stdout
					for _, want := range []string{macDynOuterName + " (compatibility version 1.0.0, current version 2.3.4)", macDynInnerName, "/usr/lib/libSystem.B.dylib"} {
						if !strings.Contains(got, want) {
							t.Errorf("otool -L of libdynouter does not say %q:\n%s", want, got)
						}
					}
					if got := said["dyld_info -exports"]; strings.Contains(got, "_outer_internal") || !strings.Contains(got, "_outer_twice") {
						t.Errorf("dyld_info -exports of libdynouter:\n%s", got)
					}
				case b.plugins[0]:
					if got := said["dyld_info -fixups"]; !strings.Contains(got, "_host_callback") {
						t.Errorf("dyld_info -fixups of the plug-in does not name _host_callback:\n%s", got)
					}
					t.Logf("dyld_info -fixups of the plug-in:\n%s", said["dyld_info -fixups"])
				}
			}
		})
	}
}

// TestMacOSRunRenamedLibrary: install_name_tool gives a library of gaston's
// another name. The tool changes a load command and signs the file again;
// the library still loads, and a program that is linked with it afterwards
// names it by the new name.
func TestMacOSRunRenamedLibrary(t *testing.T) {
	needMac(t)
	_, gaston := macDynLinkers()
	b := &macDynBuilt{dir: t.TempDir()}
	objs := macDynObjects(t, abiGastonMachO(t))
	b.buildLibraries(t, objs, gaston, "-headerpad_max_install_names")
	b.buildProgram(t, objs, gaston)
	want := macDynWant(t, 1)
	if got := runProgram(t, b.prog, b.plugins[0]); got != want {
		t.Fatalf("before the name is changed: %s", firstDifference(got, want))
	}
	// The new name is the path of the file: longer than the old one, so
	// that it needs the room that the option left.
	if r := runIn(t, b.dir, "install_name_tool", "-id", b.inner, b.inner); r.status != 0 || r.stdout+r.stderr != "" {
		t.Fatalf("install_name_tool -id: status %d\n%s%s", r.status, r.stdout, r.stderr)
	}
	if r := runIn(t, b.dir, "otool", "-D", b.inner); !strings.Contains(r.stdout, "\n"+b.inner+"\n") {
		t.Errorf("otool -D says of the library:\n%s", r.stdout)
	}
	appleReads(t, b.inner)
	if got := runProgram(t, b.prog, b.plugins[0]); got != want {
		t.Errorf("after the name is changed: %s", firstDifference(got, want))
	}
	again := filepath.Join(b.dir, "prog-again")
	gastonLinks(t, again, objs["main"], "-L"+filepath.Join(b.dir, "lib"), "-ldynouter", "-ldyninner", "-Wl,-rpath,@executable_path/lib")
	if r := runIn(t, b.dir, "otool", "-L", again); !strings.Contains(r.stdout, "\t"+b.inner+" ") {
		t.Errorf("the program that is linked afterwards names the libraries:\n%s", r.stdout)
	}
	if got, want := runProgram(t, again), macDynWant(t, 0); got != want {
		t.Errorf("the program that is linked afterwards: %s", firstDifference(got, want))
	}
}

// TestMacOSRunChangedLibrary: that the system holds a library to its
// signature, asked as it is asked of a program (TestMacOSLinkRuns): beside
// the same library made by Apple's tools. One byte of a string of libdyninner
// is changed, in a copy. codesign must refuse both, and the system must do
// with gaston's what it does with Apple's; whether it runs the program is the
// system's to say.
func TestMacOSRunChangedLibrary(t *testing.T) {
	needMac(t)
	cc, gaston := macDynLinkers()
	ran := map[string]bool{}
	for _, m := range []macDynMaker{{abiGastonMachO(t), gaston}, {abiClangMachO("-O2"), cc}} {
		b := &macDynBuilt{dir: t.TempDir()}
		objs := macDynObjects(t, m.cc)
		b.buildLibraries(t, objs, m.ld)
		b.buildProgram(t, objs, m.ld)
		// In files that the system has not seen: it remembers what it
		// knew of a file that it ran.
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "lib"), 0o777); err != nil {
			t.Fatal(err)
		}
		changed := changedCopy(t, b.inner, filepath.Join(dir, "lib/libdyninner.dylib"), "inner: done")
		for _, file := range []string{b.prog, b.outer} {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(b.dir, file)
			if err := os.WriteFile(filepath.Join(dir, rel), data, 0o777); err != nil {
				t.Fatal(err)
			}
		}
		if r := runIn(t, dir, "codesign", "--verify", changed); r.status == 0 {
			t.Errorf("%s: codesign takes the signature of the library, which has a byte changed", m.ld.name)
		}
		out, err := exec.Command(filepath.Join(dir, "prog")).CombinedOutput()
		ran[m.ld.name] = err == nil
		t.Logf("with a byte of the library changed, made by %s: the program ends with %v, and prints:\n%s", m.ld.name, err, out)
	}
	if ran["gaston"] != ran["cc"] {
		t.Errorf("the system does not treat gaston's library as it treats the library of the cc of the Mac: that the program runs is %v and %v",
			ran["gaston"], ran["cc"])
	}
}

// TestMacOSRunFramework: a program that uses a framework of the system,
// CoreFoundation, which C programs do use. The functions are declared in the
// file, and in a second one by the header of the framework.
func TestMacOSRunFramework(t *testing.T) {
	needMac(t)
	const body = `
int main(void)
{
	CFStringRef s = CFStringCreateWithCString(0, "gaston", 0x08000100 /* UTF-8 */);
	printf("%ld\n", (long)CFStringGetLength(s));
	CFRelease(s);
	return 0;
}
`
	dir := tree(t, map[string]string{
		"declared.c": "int printf(const char *, ...);\ntypedef const struct __CFString *CFStringRef;\n" +
			"CFStringRef CFStringCreateWithCString(const void *, const char *, unsigned);\n" +
			"long CFStringGetLength(CFStringRef);\nvoid CFRelease(const void *);\n" + body,
		"header.c": "#include <stdio.h>\n#include <CoreFoundation/CoreFoundation.h>\n" + body,
	})
	ccs := []abiCC{abiClangMachO("-O0"), abiGastonMachO(t), abiClangMachO("-O2")}
	for _, name := range []string{"declared", "header"} {
		t.Run(name, func(t *testing.T) {
			runEach(t, ccs, filepath.Join(dir, name+".c"), "6\n", "-framework", "CoreFoundation")
		})
	}
}
