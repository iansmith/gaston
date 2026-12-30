package main

// What configure answered. A build that passes its tests may still be another
// build than the reference compiler's: a feature it did not find, a flag it did
// not use. So the answers of each package are compared with those of the
// reference build, which are tracked in third-party/programs/config, and the
// differences with third-party/programs/buildsys-config.txt.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// For macOS they are others (macos.go).
var (
	configBaseline = "third-party/programs/buildsys-config.txt"
	configRefs     = "third-party/programs/config"
)

// A configSource says where a package's answers are, besides config.status and
// the cache variables of config.log, which every autoconf package has.
type configSource struct {
	dir      string   // where they are, when not in the package's directory; may be a pattern
	headers  []string // files whose #define lines are answers
	makefile string   // a Makefile and the variables of it that are
	makeVars []string
	log      string // a log with lines "Checking ... Yes."
}

// answers maps "kind name" to what configure answered.
type answers map[string]string

var (
	substLine  = regexp.MustCompile(`^([SD])\["([^"]+)"\]=(".*")$`)
	cacheLine  = regexp.MustCompile(`^([A-Za-z0-9_]*_cv_[A-Za-z0-9_]*)=(.*)$`)
	defineLine = regexp.MustCompile(`^#\s*define\s+([A-Za-z_]\w*)(?:\s+(.*))?$`)
	checkLine  = regexp.MustCompile(`^(Checking .*?)\.\.\. (.*)$`)
	defsOption = regexp.MustCompile(`-D([A-Za-z_]\w*)=((?:\\.|[^ \\])*)`)
	// -mno-outline-atomics keeps out a part of libgcc.a that needs glibc.
	// cc-musl is what workloads/buildsys-python-config.sh calls the reference by.
	// For macOS: gaston with its target, and the cc of the Mac.
	compilers = regexp.MustCompile(`[^ "'=]*/(gaston -musl( --sysroot=[^ "']*)?|musl-gcc -mno-outline-atomics|musl-gcc-static|musl-gcc -static|cc-musl|gaston --target=arm64-apple-macos|usr/bin/cc\b)`)
)

// noise are the answers that say nothing about the compiler.
var noise = regexp.MustCompile(`^(cache ac_cv_env_.*|cache am_cv_filesystem_timestamp_resolution|define OSVERS)$`)

// readAnswers reads what configure answered in work. A file that is not there
// gives none. replace takes the paths of this build out of the values.
func readAnswers(work string, src configSource, replace *strings.Replacer) (answers, error) {
	found := answers{}
	add := func(kind, name, value string) {
		key := kind + " " + name
		value = compilers.ReplaceAllString(replace.Replace(value), "$$CC")
		if !noise.MatchString(key) && (value != "" || kind == "define") {
			found[key] = value
		}
	}
	// The directory may be a pattern, where its name is the system's: one
	// of the names in work, whose own path is not part of the pattern.
	dir := filepath.Join(work, src.dir)
	if strings.ContainsAny(src.dir, "*?[") {
		entries, _ := os.ReadDir(work)
		var match []string
		for _, e := range entries {
			if ok, _ := filepath.Match(src.dir, e.Name()); ok {
				match = append(match, e.Name())
			}
		}
		switch len(match) {
		case 0:
			return found, nil // not built
		case 1:
			dir = filepath.Join(work, match[0])
		default:
			return nil, fmt.Errorf("%s: the directory of configure is %s, and there are %s", work, src.dir, strings.Join(match, ", "))
		}
	}
	lines := func(file string, each func(string)) error {
		data, err := os.ReadFile(filepath.Join(dir, file))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			each(line)
		}
		return nil
	}

	// config.status breaks a long value into several strings.
	whole := ""
	err := lines("config.status", func(line string) {
		if whole != "" {
			// A further string of the same value.
			line = strings.TrimPrefix(line, `"`)
		} else if !strings.HasPrefix(line, `S["`) && !strings.HasPrefix(line, `D["`) {
			return
		}
		whole += line
		if rest, ok := strings.CutSuffix(whole, `"\`); ok {
			whole = rest
			return
		}
		m := substLine.FindStringSubmatch(whole)
		whole = ""
		if m == nil {
			return
		}
		// The strings are awk's, whose escapes are Go's here.
		value, err := strconv.Unquote(m[3])
		if err != nil {
			value = m[3][1 : len(m[3])-1]
		}
		switch {
		case m[1] == "D":
			add("define", m[2], strings.TrimSpace(value))
		case m[2] == "DEFS":
			// Without a header the defines are options.
			for _, d := range defsOption.FindAllStringSubmatch(value, -1) {
				add("define", d[1], d[2])
			}
		default:
			add("subst", m[2], value)
		}
	})
	if err != nil {
		return nil, err
	}

	inCache := false
	err = lines("config.log", func(line string) {
		switch {
		case line == "## Cache variables. ##":
			inCache = true
		case line == "## Output variables. ##":
			inCache = false
		case inCache:
			if m := cacheLine.FindStringSubmatch(line); m != nil {
				add("cache", m[1], strings.Trim(m[2], "'"))
			}
		}
	})
	if err != nil {
		return nil, err
	}

	for _, header := range src.headers {
		if err := lines(header, func(line string) {
			if m := defineLine.FindStringSubmatch(line); m != nil {
				add("define", m[1], strings.TrimSpace(m[2]))
			}
		}); err != nil {
			return nil, err
		}
	}
	if src.makefile != "" {
		if err := lines(src.makefile, func(line string) {
			name, value, ok := strings.Cut(line, "=")
			if name = strings.TrimSpace(name); ok && slices.Contains(src.makeVars, name) {
				add("make", name, strings.TrimSpace(value))
			}
		}); err != nil {
			return nil, err
		}
	}
	if src.log != "" {
		if err := lines(src.log, func(line string) {
			if m := checkLine.FindStringSubmatch(line); m != nil {
				add("check", strings.ReplaceAll(m[1], " ", "_"), m[2])
			}
		}); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// A difference is an answer that is not the reference's. A side that did not
// answer is nil.
type difference struct {
	pkg, key    string
	gaston, ref *string
}

// shortValue is the length above which only the words that differ are kept.
const shortValue = 80

// differences lists, in order, how got differs from the reference.
func differences(pkg string, got, ref answers) []difference {
	keys := slices.Collect(maps.Keys(ref))
	for key := range got {
		if _, ok := ref[key]; !ok {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	var out []difference
	for _, key := range keys {
		g, inGot := got[key]
		r, inRef := ref[key]
		if inGot == inRef && g == r {
			continue
		}
		if len(g) > shortValue || len(r) > shortValue {
			if only, other := wordsOnlyIn(g, r), wordsOnlyIn(r, g); only != "" || other != "" {
				g, r = only, other
			}
		}
		d := difference{pkg: pkg, key: key}
		if inGot {
			d.gaston = &g
		}
		if inRef {
			d.ref = &r
		}
		out = append(out, d)
	}
	return out
}

func wordsOnlyIn(a, b string) string {
	there := strings.Fields(b)
	return strings.Join(slices.DeleteFunc(strings.Fields(a), func(w string) bool { return slices.Contains(there, w) }), " ")
}

// String is the line of a difference in the baseline, without its cause:
// package, kind, name, gaston's answer and the reference's, - for none.
func (d difference) String() string {
	quote := func(s *string) string {
		if s == nil {
			return "-"
		}
		return strconv.Quote(*s)
	}
	return fmt.Sprintf("%s %s %s %s", d.pkg, d.key, quote(d.gaston), quote(d.ref))
}

// id identifies a difference whatever its values are.
func (d difference) id() string { return d.pkg + " " + d.key }

// readConfigBaseline reads lines "difference # cause", by id.
func readConfigBaseline(path string) (lines, causes map[string]string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	lines, causes = map[string]string{}, map[string]string{}
	s := bufio.NewScanner(f)
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		text := s.Text()
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		fields := strings.SplitN(text, " ", 4)
		if len(fields) != 4 {
			return nil, nil, fmt.Errorf("%s: not \"package kind name answers\": %q", path, text)
		}
		rest, end := fields[3], 0
		for range 2 {
			if strings.HasPrefix(rest[end:], "-") {
				end++
			} else {
				quoted, err := strconv.QuotedPrefix(rest[end:])
				if err != nil {
					return nil, nil, fmt.Errorf("%s: %q: %v", path, text, err)
				}
				end += len(quoted)
			}
			if strings.HasPrefix(rest[end:], " ") {
				end++
			}
		}
		id := strings.Join(fields[:3], " ")
		lines[id] = strings.TrimSpace(id + " " + rest[:end])
		if cause, ok := strings.CutPrefix(strings.TrimSpace(rest[end:]), "#"); ok {
			causes[id] = strings.TrimSpace(cause)
		}
	}
	return lines, causes, s.Err()
}

func formatDifferences(found []difference, causes map[string]string) string {
	var b strings.Builder
	b.WriteString("# Where configure answers gaston " + target + " otherwise than the reference compiler:\n" +
		"# package, kind, name, gaston's answer, the reference's (- for none), cause.\n" +
		"# Written by cmd/buildsys.\n")
	for _, d := range found {
		b.WriteString(d.String())
		if cause := causes[d.id()]; cause != "" {
			b.WriteString("  # " + cause)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// compareConfig prints how the differences found differ from the baseline and
// returns how many are new or changed. packages are those whose answers were
// read; of the others nothing is said.
func compareConfig(w io.Writer, tracked map[string]string, found []difference, packages map[string]bool) int {
	worse := 0
	seen := map[string]bool{}
	for _, d := range found {
		seen[d.id()] = true
		switch old, ok := tracked[d.id()]; {
		case !ok:
			worse++
			fmt.Fprintf(w, "worse: configure: new difference: %s\n", d)
		case old != d.String():
			worse++
			fmt.Fprintf(w, "worse: configure: changed: %s (was: %s)\n", d, old)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(tracked)) {
		if pkg, _, _ := strings.Cut(id, " "); packages[pkg] && !seen[id] {
			fmt.Fprintf(w, "better: configure: no longer differs: %s\n", tracked[id])
		}
	}
	fmt.Fprintf(w, "against %s: %d worse\n", configBaseline, worse)
	return worse
}

// The reference answers of a package, one line "kind name value" each.
func writeReference(path string, a answers) error {
	var b strings.Builder
	b.WriteString("# What configure answered the reference compiler. cmd/buildsys -cc CC -refresh writes this.\n")
	for _, key := range slices.Sorted(maps.Keys(a)) {
		fmt.Fprintf(&b, "%s %s\n", key, strconv.Quote(a[key]))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func readReference(path string) (answers, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	a := answers{}
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, " ", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("%s: not \"kind name value\": %q", path, line)
		}
		value, err := strconv.Unquote(fields[2])
		if err != nil {
			return nil, fmt.Errorf("%s: %q: %v", path, line, err)
		}
		a[fields[0]+" "+fields[1]] = value
	}
	return a, nil
}
