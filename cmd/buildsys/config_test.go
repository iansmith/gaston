package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadAnswers(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"config.status": `S["CC"]="` + dir + `/gaston -musl"
S["CFLAGS"]="-g -O2 -DX=\"a\" -Wimp"\
"licit "
S["EMPTY"]=""
S["DEFS"]="-DPACKAGE=\\\"x\\\" -DHAVE_X=1"
D["HAVE_INLINE"]=" 1"
ac_cs_success=:
`,
		"config.log": "ac_cv_x=outside\n## Cache variables. ##\nac_cv_env_CC_set=set\n" +
			"ac_cv_prog_CC='/w/build/musl-gcc-static'\ngl_cv_y='yes, a keyword'\nplain=1\n## Output variables. ##\ngl_cv_z=no\n",
		"z.h":      "#define A 1\n# define B\n#undef C\n#define F(x) x\n",
		"Makefile": "CFLAGS=-O3\nLDFLAGS=-s\n",
		"c.log":    "Checking for off64_t... Yes.\nnoise\n",
	})
	got, err := readAnswers(dir, configSource{headers: []string{"z.h", "none.h"}, makefile: "Makefile",
		makeVars: []string{"CFLAGS"}, log: "c.log"}, strings.NewReplacer(dir, "$SRC"))
	if err != nil {
		t.Fatal(err)
	}
	// "F(x)" is a macro with parameters, of which the name alone is kept.
	delete(got, "define F")
	want := answers{
		"subst CC": "$CC", "subst CFLAGS": `-g -O2 -DX="a" -Wimp`,
		"define PACKAGE": `\"x\"`, "define HAVE_X": "1", "define HAVE_INLINE": "1",
		"cache ac_cv_prog_CC": "$CC", "cache gl_cv_y": "yes, a keyword",
		"define A": "1", "define B": "", "make CFLAGS": "-O3", "check Checking_for_off64_t": "Yes.",
	}
	// The continuation of a string is part of the value.
	want["subst CFLAGS"] += "licit "
	if !maps.Equal(got, want) {
		for _, k := range slices.Sorted(maps.Keys(got)) {
			if got[k] != want[k] {
				t.Errorf("%s: %q, want %q", k, got[k], want[k])
			}
		}
		t.Errorf("got %d answers, want %d: %q", len(got), len(want), got)
	}
}

// The directory of configure may be a pattern for one name in the build,
// whatever the path of the build is.
func TestReadAnswersPattern(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "odd[1]")
	src := configSource{dir: "aarch64-*"}
	got, err := readAnswers(dir, src, strings.NewReplacer())
	if err != nil || len(got) != 0 {
		t.Errorf("before the build: %v, %v", got, err)
	}
	write(t, dir, map[string]string{"aarch64-apple-darwin24/config.log": "## Cache variables. ##\nac_cv_x=yes\n"})
	got, err = readAnswers(dir, src, strings.NewReplacer())
	if err != nil || !maps.Equal(got, answers{"cache ac_cv_x": "yes"}) {
		t.Errorf("one directory: %v, %v", got, err)
	}
	write(t, dir, map[string]string{"aarch64-apple-darwin25/config.log": ""})
	if got, err = readAnswers(dir, src, strings.NewReplacer()); err == nil {
		t.Errorf("two directories: %v and no error", got)
	}
}

func TestDifferences(t *testing.T) {
	long := strings.Repeat("-Wsame ", 20)
	got := answers{"define A": "1", "define NEW": "1", "cache x": "no", "subst W": long + "-Wmine"}
	ref := answers{"define A": "1", "define GONE": "", "cache x": "yes", "subst W": long + "-Wtheirs -Wmore"}
	var lines []string
	for _, d := range differences("p", got, ref) {
		lines = append(lines, d.String())
	}
	want := []string{`p cache x "no" "yes"`, `p define GONE - ""`, `p define NEW "1" -`, `p subst W "-Wmine" "-Wtheirs -Wmore"`}
	if !slices.Equal(lines, want) {
		t.Errorf("differences:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// A new or changed difference is worse, and one that is gone is reported.
func TestCompareConfig(t *testing.T) {
	yes, no, hash := "yes", "no", `a # "b" -`
	found := []difference{{"p", "cache same", &no, &yes}, {"p", "cache changed", &no, nil}, {"p", "define odd", &hash, nil}}
	path := filepath.Join(t.TempDir(), "base")
	causes := map[string]string{"p cache same": "why # not", "p define odd": "so"}
	text := formatDifferences(found, causes) + "p cache gone \"a\" -  # old\nq cache unread \"a\" -  # other\n"
	text = strings.Replace(text, `p cache changed "no" -`, `p cache changed "maybe" -`, 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	tracked, read, err := readConfigBaseline(path)
	if err != nil || read["p cache same"] != "why # not" || read["p define odd"] != "so" {
		t.Fatalf("readConfigBaseline: %v, causes %q", err, read)
	}
	found = append(found, difference{"p", "cache new", &no, &yes})
	var out strings.Builder
	if worse := compareConfig(&out, tracked, found, map[string]bool{"p": true}); worse != 2 {
		t.Errorf("%d worse, want 2\n%s", worse, out.String())
	}
	for _, line := range []string{"new difference: p cache new", "changed: p cache changed", "no longer differs: p cache gone"} {
		if !strings.Contains(out.String(), line) {
			t.Errorf("no %q in:\n%s", line, out.String())
		}
	}
	if strings.Contains(out.String(), "unread") || strings.Contains(out.String(), "cache same") {
		t.Errorf("unexpected lines:\n%s", out.String())
	}
}

func TestReferenceFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.txt")
	a := answers{"define A": "", "subst B": "x \"y\" # z\n"}
	if err := writeReference(path, a); err != nil {
		t.Fatal(err)
	}
	if got, err := readReference(path); err != nil || !maps.Equal(got, a) {
		t.Errorf("readReference = %q, %v", got, err)
	}
}

// The tracked files agree: every difference is of a package of the list, has a
// cause, and tells the reference's answer as it is cached.
func TestTrackedConfigBaseline(t *testing.T) {
	root := filepath.Join("..", "..")
	lines, causes, err := readConfigBaseline(filepath.Join(root, configBaseline))
	if err != nil {
		t.Fatal(err)
	}
	for id, line := range lines {
		if causes[id] == "" {
			t.Errorf("no cause: %s", line)
		}
		fields := strings.SplitN(id, " ", 3)
		if !slices.ContainsFunc(packages, func(p pkg) bool { return p.name == fields[0] }) {
			t.Errorf("no such package: %s", line)
			continue
		}
		ref, err := readReference(filepath.Join(root, configRefs, fields[0]+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		value, ok := ref[fields[1]+" "+fields[2]]
		if !ok {
			if !strings.HasSuffix(line, " -") {
				t.Errorf("the reference did not answer: %s", line)
			}
		} else if len(value) <= shortValue && !strings.HasSuffix(line, " "+strconv.Quote(value)) &&
			// Of a long answer on the other side only the words are told.
			!strings.Contains(line, `"-W`) && !strings.Contains(line, "stdbuf") {
			t.Errorf("the reference answered %q: %s", value, line)
		}
	}
}

// However a run names its compiler, the answer is the same.
func TestCompilerNames(t *testing.T) {
	for _, cc := range []string{"/w/build/buildsys/gaston -musl", "/w/gaston -musl --sysroot=/w/musl-sysroot",
		"/w/bin/musl-gcc -static", "$SRC/cc-musl",
		// On a Mac: gaston for macOS, and the reference.
		"/w/build/buildsys-macos/gaston " + macTarget, "/usr/bin/cc"} {
		if got := compilers.ReplaceAllString("'CC="+cc+"' "+cc+" -E", "$$CC"); got != "'CC=$CC' $CC -E" {
			t.Errorf("%s: %s", cc, got)
		}
	}
	if other := "/usr/bin/ccache -E"; compilers.ReplaceAllString(other, "$$CC") != other {
		t.Errorf("%s is taken for a compiler of a run", other)
	}
}
