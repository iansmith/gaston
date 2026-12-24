package main

// third-party/picolibc/missing-from-musl.txt: the functions that musl's headers
// declare and a program built for the default runtime cannot call, because
// neither libgastonc.a nor the linker's own runtime defines them. It is made
// here, from the headers, third-party/musl/reference/libc-symbols.txt and the
// tracked archive:
//
//	GASTON_UPDATE_MISSING=1 go test -run DefaultRuntimeMissing .

import (
	"bufio"
	"bytes"
	"debug/elf"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

const missingList = "third-party/picolibc/missing-from-musl.txt"

// defaultDefines is what a link of the default runtime can resolve.
func defaultDefines(t *testing.T) map[string]bool {
	t.Helper()
	defined := archiveFunctions(t)
	for name := range linkerSupplies() {
		defined[name] = true
	}
	return defined
}

// linkerSupplies are the names that the default link mode has without the
// archive: the runtime's own, <fenv.h>'s access to FPCR and FPSR, and
// __clear_cache.
func linkerSupplies() map[string]bool {
	names := map[string]bool{}
	for label := range emitPicolibcRuntime(false, false, false).labels {
		names[label] = true
	}
	for name := range fenvPrims {
		names[name] = true
	}
	for _, name := range cacheNames {
		names[name] = true
	}
	return names
}

// muslFunctions are the functions that musl defines for others, by name.
func muslFunctions(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open("third-party/musl/reference/libc-symbols.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	names := map[string]bool{}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if name, kind, _ := strings.Cut(sc.Text(), " "); kind == "T" || kind == "W" {
			names[name] = true
		}
	}
	return names
}

var (
	auxLine = regexp.MustCompile(`^/\* (.*?):\d+:\w+ \*/ (.*)$`)
	auxName = regexp.MustCompile(`([A-Za-z_]\w*) \(`)
)

// declaredByMusl asks gcc what the headers of musl declare: for each function
// of functions, the first header by name that declares it.
func declaredByMusl(t *testing.T, functions map[string]bool) map[string]string {
	t.Helper()
	var headers []string
	err := filepath.WalkDir("musl/include", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".h") {
			return err
		}
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// sys/kd.h and its like only pass on a header of the kernel.
		if name := strings.TrimPrefix(path, "musl/include/"); !strings.Contains(string(text), "#include <linux/") &&
			name != "sys/kd.h" && name != "sys/soundcard.h" && name != "sys/vt.h" {
			headers = append(headers, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	all, aux := filepath.Join(dir, "all.c"), filepath.Join(dir, "aux.txt")
	var src strings.Builder
	for _, h := range headers {
		fmt.Fprintf(&src, "#include <%s>\n", h)
	}
	if err := os.WriteFile(all, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"-nostdinc", "-w", "-D_GNU_SOURCE", "-D_BSD_SOURCE", "-D_LARGEFILE64_SOURCE"}
	for _, inc := range muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay") {
		args = append(args, "-I", inc)
	}
	args = append(args, "-c", "-o", filepath.Join(dir, "all.o"), "-aux-info", aux, all)
	if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	text, err := os.ReadFile(aux)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]string{}
	for _, line := range strings.Split(string(text), "\n") {
		m := auxLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		_, header, ok := strings.Cut(m[1], "include/")
		if !ok {
			continue
		}
		// A function that returns a pointer to a function has its name
		// after that type.
		for _, n := range auxName.FindAllStringSubmatch(m[2], -1) {
			if functions[n[1]] {
				if old, seen := declared[n[1]]; !seen || header < old {
					declared[n[1]] = header
				}
				break
			}
		}
	}
	return declared
}

// unlinkable are the functions that the archive defines and that still do not
// link: their member, or one it needs, refers to a name that nothing defines.
// The value is those names.
func unlinkable(t *testing.T) map[string][]string {
	t.Helper()
	members, index, err := archiveRead(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	supplied := linkerSupplies()
	needs := make([][]string, len(members))
	for i, m := range members {
		f, err := elf.NewFile(bytes.NewReader(m.data))
		if err != nil {
			t.Fatal(err)
		}
		symbols, err := f.Symbols()
		f.Close()
		if err != nil && !errors.Is(err, elf.ErrNoSymbols) {
			t.Fatal(err)
		}
		for _, sym := range symbols {
			if sym.Section == elf.SHN_UNDEF && elf.ST_BIND(sym.Info) == elf.STB_GLOBAL && sym.Name != "" && !supplied[sym.Name] {
				needs[i] = append(needs[i], sym.Name)
			}
		}
	}
	// A member lacks what nothing defines, and what the members that it
	// needs lack.
	lacks := make([]map[string]bool, len(members))
	for i := range lacks {
		lacks[i] = map[string]bool{}
	}
	for changed := true; changed; {
		changed = false
		for i := range members {
			for _, name := range needs[i] {
				var missing []string
				if j, ok := index[name]; ok {
					for n := range lacks[j] {
						missing = append(missing, n)
					}
				} else {
					missing = []string{name}
				}
				for _, n := range missing {
					if !lacks[i][n] {
						lacks[i][n], changed = true, true
					}
				}
			}
		}
	}
	functions := map[string][]string{}
	for name, i := range index {
		for n := range lacks[i] {
			functions[name] = append(functions[name], n)
		}
		sort.Strings(functions[name])
	}
	return functions
}

// missingText is the tracked file: "header function", sorted, and after those
// "header function: what it lacks".
func missingText(declared map[string]string, defined map[string]bool, broken map[string][]string) string {
	var lines, unlinked []string
	for name, header := range declared {
		if !defined[name] {
			lines = append(lines, header+" "+name)
		} else if len(broken[name]) > 0 {
			unlinked = append(unlinked, header+" "+name+": "+strings.Join(broken[name], " "))
		}
	}
	sort.Strings(lines)
	sort.Strings(unlinked)
	return fmt.Sprintf(`# Functions that musl's headers declare and the default runtime does not have:
# "header function", %d of %d. A program that calls one does not link without
# -musl. Made by default_missing_test.go, which says how; do not edit.
%s
# Defined by the archive, %d more do not link either, because of what follows the
# colon, which nothing defines.
%s
`, len(lines), len(declared), strings.Join(lines, "\n"), len(unlinked), strings.Join(unlinked, "\n"))
}

func missingEntries(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

// Nothing that is listed has appeared in the runtime. This needs neither gcc
// nor the musl sources.
func TestDefaultRuntimeMissingIsMissing(t *testing.T) {
	text, err := os.ReadFile(missingList)
	if err != nil {
		t.Fatal(err)
	}
	defined, musl := defaultDefines(t), muslFunctions(t)
	entries := missingEntries(string(text))
	if len(entries) == 0 {
		t.Fatalf("%s lists nothing", missingList)
	}
	for _, line := range entries {
		header, name, ok := strings.Cut(line, " ")
		if strings.Contains(name, ":") {
			continue // defined, and checked with the whole file
		}
		switch {
		case !ok || header == "" || !musl[name]:
			t.Errorf("%q is not a header and a function of musl", line)
		case defined[name]:
			t.Errorf("the default runtime has %s now: update %s", name, missingList)
		}
	}
}

// The file is what the headers and the archive say, so that a function the
// archive loses is noticed too.
func TestDefaultRuntimeMissingList(t *testing.T) {
	requireInterop(t)
	if _, err := os.Stat("musl/include"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	want := missingText(declaredByMusl(t, muslFunctions(t)), defaultDefines(t), unlinkable(t))
	if os.Getenv("GASTON_UPDATE_MISSING") != "" {
		if err := os.WriteFile(missingList, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(missingList)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) == want {
		return
	}
	now, listed := missingEntries(want), missingEntries(string(got))
	for _, line := range now {
		if !slices.Contains(listed, line) {
			t.Errorf("missing and not listed: %s", line)
		}
	}
	for _, line := range listed {
		if !slices.Contains(now, line) {
			t.Errorf("listed and not missing: %s", line)
		}
	}
	t.Errorf("%s is out of date; see default_missing_test.go", missingList)
}
