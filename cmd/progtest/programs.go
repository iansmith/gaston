package main

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The programs, each built from a plain list of .c files with the same
// defines for both compilers. Sources are under third-party/programs/src/,
// workloads of our own under third-party/programs/workloads/.

type binary struct {
	name string
	// Relative to the program's source directory, a pattern naming every
	// file it matches; "gen/" is the program's generated directory and
	// "ours/" the workloads directory. A file is compiled once, however
	// many binaries of the program link it.
	sources []string
}

type step struct {
	argv  []string // argv[0] is a binary of the program, as ./name
	stdin string   // file of the work directory
	save  string   // file of the work directory that gets the standard output
	fails bool     // the gcc build is meant to exit with a nonzero status
	links bool     // not a binary: argv is "link", the binary to make and its objects
	// choice matches a line of the standard output that names the implementation
	// which the program chose by what the compiler has. Of it only what the
	// parentheses match is compared.
	choice *regexp.Regexp
}

type program struct {
	name   string
	dir    string // under src/
	cflags []string
	incs   []string // under dir, or "gen"
	// gen names the files that a configure step or a build rule would make:
	// each is copied into the generated directory, under the key, from a
	// file of the sources or, with "ours/", of the workloads.
	gen map[string]string
	// generate writes more of the generated directory, after gen, with the
	// program's own tools.
	generate func(g generator) error
	bins     []binary
	// setup fills a work directory with what the steps read.
	setup   func(src, workloads, work string) error
	steps   []step
	outputs []string // files the steps write, compared byte for byte
}

// run is a step that runs one binary of the program.
func run(bin string, args ...string) step { return step{argv: append([]string{"./" + bin}, args...)} }

// linked is a step that makes a binary in the work directory of objects that
// earlier steps wrote there, with the linker and the C library of the build
// that is running: gcc's and its musl, or gaston's.
func linked(bin string, objs ...string) step {
	return step{argv: append([]string{"link", bin}, objs...), links: true}
}

func (s step) from(file string) step { s.stdin = file; return s }
func (s step) to(file string) step   { s.save = file; return s }
func (s step) failing() step         { s.fails = true; return s }
func (s step) choosing(line string) step {
	s.choice = regexp.MustCompile("(?m)^" + line + "$")
	return s
}

// prefixed lists dir/name.c for each name.
func prefixed(dir, names string) []string {
	var out []string
	for _, n := range strings.Fields(names) {
		out = append(out, filepath.Join(dir, n+".c"))
	}
	return out
}

// sample writes size bytes that compress partly: words in random order, with a
// stretch of random bytes. The same seed always gives the same file.
func sample(path string, seed uint64, size int) error {
	r := rand.New(rand.NewPCG(seed, 2))
	words := strings.Fields("alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi")
	var b []byte
	for len(b) < size {
		if r.IntN(64) == 0 {
			for range 512 {
				b = append(b, byte(r.IntN(256)))
			}
		}
		b = append(b, words[r.IntN(len(words))]...)
		b = append(b, " \n"[r.IntN(12)/11])
	}
	return os.WriteFile(path, b[:size], 0o644)
}

// copyFiles copies the files matching pattern into dir.
func copyFiles(pattern, dir string) error {
	files, err := filepath.Glob(pattern)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return &os.PathError{Op: "copy", Path: pattern, Err: os.ErrNotExist}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if info, err := os.Stat(f); err != nil {
			return err
		} else if info.IsDir() {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

const (
	zlibSources = "adler32 compress crc32 deflate gzclose gzlib gzread gzwrite infback inffast inflate inftrees trees uncompr zutil"
	luaSources  = "lapi lauxlib lbaselib lcode lcorolib lctype ldblib ldebug ldo ldump lfunc lgc linit liolib llex lmathlib lmem " +
		"loadlib lobject lopcodes loslib lparser lstate lstring lstrlib ltable ltablib ltm lua lundump lutf8lib lvm lzio"
	// The files of Lua's test suite that stand alone, run by lua-run.lua.
	// literals.lua is left out: it expects setlocale to give "pt_BR" a
	// decimal comma, and musl accepts the name without doing so.
	luaTests = "bitwise bwcoercion calls closure code constructs coroutine cstack db errors events gc goto locals " +
		"math nextvar pm sort strings tpack utf8 vararg"
)

// A program that does not build as it is has a second entry that avoids the
// construct, so that the rest of it is still checked.
func programs() []program {
	return append(programs12(), programs3()...)
}

func programs12() []program {
	return []program{
		lua(), lua().with("lua-switch", "-DLUA_USE_JUMPTABLE=0"),
		sqlite(), sqlite().with("sqlite-no-barrier", "-DSQLITE_MEMORY_BARRIER=0"),
		zlib(), bzip2(), cjson(), pigz(), mujs(), monocypher(),
		zstd(), xxhash(), xxhashNoXXH3(), libpng(),
		quickjs(), quickjsStubAtomics(),
		tcc(), tccNoClearCache(), expat(), pcre2(), bearssl(), libyaml(), bc(),
	}
}

// with is the program under another name, with more defines.
func (p program) with(name string, cflags ...string) program {
	p.name, p.cflags = name, slices.Concat(p.cflags, cflags)
	return p
}

func lua() program {
	p := program{
		name: "lua", dir: "lua-5.4.7", cflags: []string{"-DLUA_USE_POSIX"},
		bins: []binary{{"lua", prefixed("src", luaSources)}},
		setup: func(src, workloads, work string) error {
			if err := copyFiles(filepath.Join(src, "..", "lua-5.4.7-tests", "*.lua"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(workloads, "*.lua"), work)
		},
		steps: []step{run("lua", "bench.lua")},
	}
	for _, t := range strings.Fields(luaTests) {
		p.steps = append(p.steps, run("lua", "lua-run.lua", t+".lua"))
	}
	return p
}

func zlib() program {
	p := program{
		name: "zlib", dir: "zlib-1.3.1", cflags: []string{"-DHAVE_UNISTD_H", "-DHAVE_STDARG_H"}, incs: []string{"."},
		bins: []binary{
			{"example", append(prefixed(".", zlibSources), "test/example.c")},
			{"minigzip", append(prefixed(".", zlibSources), "test/minigzip.c")},
		},
		setup: func(_, _, work string) error { return sample(filepath.Join(work, "in"), 1, 1<<20) },
		steps: []step{run("example", "foo.gz")},
	}
	p.outputs = []string{"foo.gz"}
	for _, level := range []string{"-1", "-6", "-9", "-f", "-h", "-r"} {
		p.steps = append(p.steps,
			run("minigzip", level).from("in").to("out"+level),
			run("minigzip", "-d").from("out"+level).to("back"+level))
		p.outputs = append(p.outputs, "out"+level, "back"+level)
	}
	return p
}

func bzip2() program {
	p := program{
		name: "bzip2", dir: "bzip2-1.0.8", cflags: []string{"-D_FILE_OFFSET_BITS=64"},
		bins: []binary{{"bzip2", prefixed(".", "blocksort huffman crctable randtable compress decompress bzlib bzip2")}},
		setup: func(src, _, work string) error {
			if err := copyFiles(filepath.Join(src, "sample*"), work); err != nil {
				return err
			}
			return sample(filepath.Join(work, "in"), 2, 3<<20)
		},
	}
	add := func(out string, s step) {
		p.steps = append(p.steps, s.to(out))
		p.outputs = append(p.outputs, out)
	}
	// The package's own test, then a larger input.
	add("sample1.rb2", run("bzip2", "-1").from("sample1.ref"))
	add("sample2.rb2", run("bzip2", "-2").from("sample2.ref"))
	add("sample3.rb2", run("bzip2", "-3").from("sample3.ref"))
	add("sample1.tst", run("bzip2", "-d").from("sample1.bz2"))
	add("sample2.tst", run("bzip2", "-d").from("sample2.bz2"))
	add("sample3.tst", run("bzip2", "-ds").from("sample3.bz2"))
	add("in.bz2", run("bzip2", "-9").from("in"))
	add("in.back", run("bzip2", "-d").from("in.bz2"))
	p.steps = append(p.steps, run("bzip2", "-tvv", "sample1.bz2", "sample2.bz2"), run("bzip2", "-d", "no-such-file.bz2").failing())
	return p
}

func sqlite() program {
	return program{
		name: "sqlite", dir: "sqlite-autoconf-3460100",
		cflags: []string{"-DSQLITE_THREADSAFE=1", "-DSQLITE_OMIT_LOAD_EXTENSION", "-DSQLITE_ENABLE_FTS5",
			"-DSQLITE_ENABLE_RTREE", "-DSQLITE_ENABLE_MATH_FUNCTIONS"},
		bins: []binary{{"sqlite3", []string{"sqlite3.c", "shell.c"}}},
		setup: func(_, workloads, work string) error {
			return copyFiles(filepath.Join(workloads, "script.sql"), work)
		},
		steps: []step{
			// The script ends in statements that must be refused.
			run("sqlite3", "-batch", "test.db").from("script.sql").failing(),
			run("sqlite3", "-batch", "-header", "-csv", "test.db", "SELECT * FROM item ORDER BY id LIMIT 20"),
		},
		outputs: []string{"test.db"},
	}
}

func cjson() program {
	p := program{
		name: "cjson", dir: "cJSON-1.7.18", incs: []string{".", "tests", "tests/unity/src"},
		setup: func(src, _, work string) error {
			for _, d := range []string{"inputs", "json-patch-tests"} {
				if err := copyFiles(filepath.Join(src, "tests", d, "*"), filepath.Join(work, d)); err != nil {
					return err
				}
			}
			return nil
		},
		bins: []binary{{"test", []string{"cJSON.c", "test.c"}}},
	}
	p.steps = []step{run("test")}
	// The tests of tests/CMakeLists.txt. Each includes common.h, which
	// compiles cJSON.c into it.
	add := func(name string, libs ...string) {
		p.bins = append(p.bins, binary{name, append([]string{"tests/" + name + ".c", "tests/unity/src/unity.c"}, libs...)})
		p.steps = append(p.steps, run(name))
	}
	for _, name := range strings.Fields("parse_examples parse_number parse_hex4 parse_string parse_array parse_object " +
		"parse_value print_string print_number print_array print_object print_value misc_tests parse_with_opts " +
		"compare_tests cjson_add readme_examples minify_tests") {
		add(name)
	}
	add("json_patch_tests", "cJSON_Utils.c")
	add("old_utils_tests", "cJSON_Utils.c")
	add("misc_utils_tests", "cJSON_Utils.c")
	return p
}

func pigz() program {
	zlibDir := "../zlib-1.3.1"
	p := program{
		name: "pigz", dir: "pigz-2.8", cflags: []string{"-DHAVE_UNISTD_H", "-DHAVE_STDARG_H"}, incs: []string{".", zlibDir},
		bins: []binary{{"pigz", slices.Concat([]string{"pigz.c", "yarn.c", "try.c"},
			prefixed("zopfli/src/zopfli", "deflate blocksplitter tree lz77 cache hash util squeeze katajainen symbols"),
			prefixed(zlibDir, zlibSources))}},
		setup: func(_, _, work string) error {
			if err := sample(filepath.Join(work, "in"), 3, 4<<20); err != nil {
				return err
			}
			small := filepath.Join(work, "small")
			if err := sample(small, 4, 40<<10); err != nil {
				return err
			}
			// A zip entry holds the time of its file.
			then := time.Date(2024, 1, 2, 3, 4, 6, 0, time.UTC)
			return os.Chtimes(small, then, then)
		},
	}
	add := func(out string, s step) {
		p.steps = append(p.steps, s.to(out))
		p.outputs = append(p.outputs, out)
	}
	add("p4.gz", run("pigz", "-p", "4", "-n", "-T", "-9", "-c", "in"))
	add("p8.gz", run("pigz", "-p", "8", "-b", "32", "-n", "-T", "-i", "-c", "in"))
	add("p1.zz", run("pigz", "-p", "1", "-z", "-c", "in"))
	// With the file's name and time: without a time, pigz writes the
	// current one into a zip entry.
	add("p4.zip", run("pigz", "-p", "4", "-K", "-c", "small"))
	add("z.gz", run("pigz", "-p", "4", "-11", "-n", "-T", "-c", "small"))
	add("back", run("pigz", "-p", "4", "-d", "-c", "p4.gz"))
	add("back8", run("pigz", "-d", "-c", "p8.gz"))
	add("backz", run("pigz", "-d", "-c", "z.gz"))
	p.steps = append(p.steps, run("pigz", "-t", "p4.gz", "p1.zz", "p4.zip"), run("pigz", "-d", "-c", "no-such-file.gz").failing())
	return p
}

func mujs() program {
	return program{
		name: "mujs", dir: "mujs-1.3.5",
		bins: []binary{{"mujs", []string{"one.c", "main.c"}}},
		setup: func(_, workloads, work string) error {
			return copyFiles(filepath.Join(workloads, "bench.js"), work)
		},
		steps: []step{run("mujs", "bench.js")},
	}
}

func monocypher() program {
	return program{
		name: "monocypher", dir: "monocypher-4.0.2", incs: []string{"src", "src/optional", "tests"},
		bins:  []binary{{"test", []string{"src/monocypher.c", "src/optional/monocypher-ed25519.c", "tests/utils.c", "tests/test.c"}}},
		setup: func(_, _, _ string) error { return nil },
		steps: []step{run("test")},
	}
}
