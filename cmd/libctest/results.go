package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Status is the outcome of one test, as written to a result file.
type Status string

const (
	Pass      Status = "PASS"
	Fail      Status = "FAIL"      // ran, exit status not 0
	Timeout   Status = "TIMEOUT"   // did not finish
	Crash     Status = "CRASH"     // killed by a signal
	BuildFail Status = "BUILDFAIL" // gaston could not compile the test or a helper
	LinkFail  Status = "LINKFAIL"
)

// statusRank orders statuses by how far the test got, for comparing runs.
var statusRank = map[Status]int{BuildFail: 0, LinkFail: 1, Crash: 2, Timeout: 2, Fail: 2, Pass: 3}

// formatResults renders results in the format of reference/libc-test-static.txt.
func formatResults(results map[string]Status) []byte {
	var b bytes.Buffer
	for _, name := range sortedKeys(results) {
		fmt.Fprintf(&b, "%s %s\n", name, results[name])
	}
	return b.Bytes()
}

// parseResults reads a result file. Reference files have the extra status
// FLAKY, so any status word is accepted.
func parseResults(r io.Reader) (map[string]Status, error) {
	out := map[string]Status{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 {
			return nil, fmt.Errorf("line %d: want <suite>/<name> STATUS, have %q", n, line)
		}
		if _, dup := out[f[0]]; dup {
			return nil, fmt.Errorf("line %d: %s listed twice", n, f[0])
		}
		out[f[0]] = Status(f[1])
	}
	return out, sc.Err()
}

// parseDeferred reads the exclusion file: "<suite>/<name>  reason" lines. A
// test the reference does not know, or an entry with no reason, is an error.
func parseDeferred(r io.Reader, reference map[string]Status) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, _ := strings.Cut(line, " ")
		if _, ok := reference[name]; !ok {
			return nil, fmt.Errorf("line %d: %s is not a test of the reference", n, name)
		}
		if reason = strings.TrimSpace(reason); reason == "" {
			return nil, fmt.Errorf("line %d: %s has no reason", n, name)
		}
		out[name] = reason
	}
	return out, sc.Err()
}

// targetSet is every test the reference passes, less the deferred ones.
func targetSet(reference map[string]Status, deferred map[string]string) []string {
	var out []string
	for name, s := range reference {
		if _, skip := deferred[name]; s == Pass && !skip {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// baselineDiff is how a run differs from the tracked baseline.
type baselineDiff struct {
	Better, Worse, Changed []string // "name OLD -> NEW"
}

func diffResults(old, new map[string]Status) baselineDiff {
	var d baselineDiff
	all := map[string]Status{}
	for n := range old {
		all[n] = ""
	}
	for n := range new {
		all[n] = ""
	}
	for _, name := range sortedKeys(all) {
		o, n := old[name], new[name]
		if o == n {
			continue
		}
		line := fmt.Sprintf("%s %s -> %s", name, orAbsent(o), orAbsent(n))
		switch {
		case o == "" || n == "":
			d.Changed = append(d.Changed, line)
		case statusRank[n] > statusRank[o]:
			d.Better = append(d.Better, line)
		case statusRank[n] < statusRank[o]:
			d.Worse = append(d.Worse, line)
		default:
			d.Changed = append(d.Changed, line)
		}
	}
	return d
}

func orAbsent(s Status) Status {
	if s == "" {
		return "(absent)"
	}
	return s
}

func (d baselineDiff) write(w io.Writer) {
	fmt.Fprintf(w, "against the tracked baseline: %d better, %d worse, %d otherwise changed\n",
		len(d.Better), len(d.Worse), len(d.Changed))
	for _, group := range []struct {
		title string
		lines []string
	}{{"better", d.Better}, {"worse", d.Worse}, {"changed", d.Changed}} {
		for _, l := range group.lines {
			fmt.Fprintf(w, "  %-7s %s\n", group.title, l)
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
