package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// The verdicts of a row.
const (
	implemented = "implemented"
	ignored     = "ignored"
	rejected    = "rejected"
	wrong       = "wrong"
	undecided   = "?"
)

// row is one construct. counts and first are the survey's; the rest is
// written by hand.
type row struct {
	construct string
	counts    [corpora]int
	first     string
	meaning   string
	gaston    string
	verdict   string
}

// table is the tracked file: the text before its rows, and the rows.
type table struct {
	head []string
	rows []*row
}

const columns = 7

func cells(line string) []string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "|") || !strings.HasSuffix(line, "|") {
		return nil
	}
	parts := strings.Split(line[1:len(line)-1], "|")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func readTable(path string) (*table, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseTable(path, data)
}

func parseTable(path string, data []byte) (*table, error) {
	t := &table{}
	seen := map[string]bool{}
	for n, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		c := cells(line)
		if len(c) == 0 || !strings.HasPrefix(c[0], "`") {
			if len(t.rows) > 0 && strings.TrimSpace(line) != "" {
				return nil, fmt.Errorf("%s:%d: text after the table", path, n+1)
			}
			if len(t.rows) == 0 {
				t.head = append(t.head, line)
			}
			continue
		}
		if len(c) != columns {
			return nil, fmt.Errorf("%s:%d: %d columns, want %d", path, n+1, len(c), columns)
		}
		r := &row{construct: strings.Trim(c[0], "`"), first: c[3], meaning: c[4], gaston: c[5], verdict: c[6]}
		for i := 0; i < corpora; i++ {
			count, err := strconv.Atoi(c[1+i])
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %v", path, n+1, err)
			}
			r.counts[i] = count
		}
		switch r.verdict {
		case implemented, ignored, rejected, wrong, undecided:
		default:
			return nil, fmt.Errorf("%s:%d: verdict %q", path, n+1, r.verdict)
		}
		if seen[r.construct] {
			return nil, fmt.Errorf("%s:%d: second row for %s", path, n+1, r.construct)
		}
		seen[r.construct] = true
		t.rows = append(t.rows, r)
	}
	return t, nil
}

// fill sets the counted columns from the survey and adds a row for each
// construct that has none. It reports whether anything changed.
func (t *table) fill(stats map[string]*stat) (changed bool) {
	have := map[string]bool{}
	for _, r := range t.rows {
		have[r.construct] = true
		var counts [corpora]int
		first := ""
		if st := stats[r.construct]; st != nil {
			counts, first = st.files, fmt.Sprintf("%s:%d", st.first.file, st.first.line)
		}
		if counts != r.counts || first != r.first {
			changed = true
		}
		r.counts, r.first = counts, first
	}
	var missing []string
	for name := range stats {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	for _, name := range missing {
		st := stats[name]
		t.rows = append(t.rows, &row{construct: name, counts: st.files,
			first: fmt.Sprintf("%s:%d", st.first.file, st.first.line), verdict: undecided})
		changed = true
	}
	return changed
}

func (t *table) format() []byte {
	var b bytes.Buffer
	for _, line := range t.head {
		fmt.Fprintln(&b, line)
	}
	for _, r := range t.rows {
		fmt.Fprintf(&b, "| `%s` | %d | %d | %s | %s | %s | %s |\n",
			r.construct, r.counts[inMusl], r.counts[inLibcTest], r.first, r.meaning, r.gaston, r.verdict)
	}
	return b.Bytes()
}

// report prints what is wrong with the filled table and a summary, and returns
// the number of rows that fail the check.
func (t *table) report(w io.Writer, units int) (problems int) {
	byVerdict := map[string]int{}
	used := 0
	for _, r := range t.rows {
		inUse := r.counts != [corpora]int{}
		if inUse {
			used++
		}
		byVerdict[r.verdict]++
		var problem string
		switch {
		case r.verdict == undecided && inUse:
			problem = "is used and has no verdict"
		case r.verdict == undecided:
			problem = "has no verdict"
		case r.verdict == wrong:
			problem = "is wrong: " + r.gaston
		case r.verdict == rejected && inUse:
			problem = "is rejected, and used"
		case r.meaning == "" || r.gaston == "":
			problem = "has an empty column"
		default:
			continue
		}
		problems++
		where := ""
		if inUse {
			where = fmt.Sprintf(" (musl %d, libc-test %d, first %s)", r.counts[inMusl], r.counts[inLibcTest], r.first)
		}
		fmt.Fprintf(w, "%s %s%s\n", r.construct, problem, where)
	}
	fmt.Fprintf(w, "%d sources, %d constructs of which %d used: %d implemented, %d ignored, %d rejected, %d wrong, %d undecided\n",
		units, len(t.rows), used, byVerdict[implemented], byVerdict[ignored], byVerdict[rejected],
		byVerdict[wrong], byVerdict[undecided])
	return problems
}
