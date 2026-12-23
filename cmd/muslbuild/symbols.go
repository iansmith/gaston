package main

import (
	"bufio"
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// The symbols of the archive are compared with those of the reference libc.a:
// each must be defined with the same binding, kind and, for objects, size.
// symbol-differences.txt lists the differences that are intended.

// symbolInfo describes the definitions of one symbol in a library. A symbol can
// have several: musl defines weak stand-ins in files other than the real one.
type symbolInfo struct {
	defs map[string]bool // "strong function", "weak object", ...
	size uint64          // of the strong object, else of the largest weak one
}

func (s *symbolInfo) String() string {
	var defs []string
	for d := range s.defs {
		defs = append(defs, d)
	}
	sort.Strings(defs)
	return strings.Join(defs, " and ")
}

type symbolTable map[string]*symbolInfo

func (t symbolTable) add(name, def string) *symbolInfo {
	s := t[name]
	if s == nil {
		s = &symbolInfo{defs: map[string]bool{}}
		t[name] = s
	}
	s.defs[def] = true
	return s
}

// referenceDefs translates the types that nm prints. It tells the sections of
// objects apart, which is not compared: gaston puts constant objects and
// objects initialized with zeros in .data, and tentative ones are COMMON.
var referenceDefs = map[string]string{
	"T": "strong function", "W": "weak function",
	"B": "strong object", "D": "strong object", "R": "strong object", "V": "weak object",
}

// readReference reads libc-symbols.txt and libc-object-sizes.txt.
func readReference(dir string) (symbolTable, error) {
	table := symbolTable{}
	err := eachLine(filepath.Join(dir, "libc-symbols.txt"), func(f []string) error {
		if len(f) != 2 || referenceDefs[f[1]] == "" {
			return fmt.Errorf("want <symbol> <nm type>")
		}
		table.add(f[0], referenceDefs[f[1]])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return table, eachLine(filepath.Join(dir, "libc-object-sizes.txt"), func(f []string) error {
		if len(f) != 2 || table[f[0]] == nil {
			return fmt.Errorf("want <symbol of libc-symbols.txt> <size>")
		}
		size, err := strconv.ParseUint(f[1], 10, 64)
		table[f[0]].size = max(table[f[0]].size, size)
		return err
	})
}

// readArchive collects the global and weak definitions of an ar archive.
func readArchive(name string) (symbolTable, map[string]int, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, nil, err
	}
	const magic, headerSize = "!<arch>\n", 60
	if !bytes.HasPrefix(data, []byte(magic)) {
		return nil, nil, fmt.Errorf("%s is not an archive", name)
	}
	table := symbolTable{}
	members := map[string]int{} // member name → how many members have it
	longNames := ""
	for off := len(magic); off+headerSize <= len(data); {
		field := strings.TrimRight(string(data[off:off+16]), " ")
		size, err := strconv.Atoi(strings.TrimSpace(string(data[off+48 : off+58])))
		off += headerSize
		if err != nil || size < 0 || off+size > len(data) {
			return nil, nil, fmt.Errorf("%s: bad member header at offset %d", name, off-headerSize)
		}
		if field == "//" {
			longNames = string(data[off : off+size])
		}
		if member := data[off : off+size]; bytes.HasPrefix(member, []byte(elf.ELFMAG)) {
			name := strings.TrimSuffix(field, "/")
			if at, ok := strings.CutPrefix(field, "/"); ok {
				n, err := strconv.Atoi(at)
				if err != nil || n < 0 || n >= len(longNames) {
					return nil, nil, fmt.Errorf("%s: bad member name %s", name, field)
				}
				name, _, _ = strings.Cut(longNames[n:], "/\n")
			}
			members[name]++
			if err := table.addObject(member); err != nil {
				return nil, nil, fmt.Errorf("%s: member at offset %d: %v", name, off, err)
			}
		}
		off += size + size&1
	}
	if len(table) == 0 {
		return nil, nil, fmt.Errorf("%s defines no symbols", name)
	}
	return table, members, nil
}

func (t symbolTable) addObject(data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	syms, err := f.Symbols()
	if err != nil {
		return err
	}
	for _, s := range syms {
		bind, typ := elf.ST_BIND(s.Info), elf.ST_TYPE(s.Info)
		if s.Section == elf.SHN_UNDEF || bind == elf.STB_LOCAL {
			continue
		}
		strength := "strong"
		if bind == elf.STB_WEAK {
			strength = "weak"
		}
		switch typ {
		case elf.STT_FUNC:
			t.add(s.Name, strength+" function")
		case elf.STT_OBJECT, elf.STT_COMMON:
			info := t.add(s.Name, strength+" object")
			info.size = max(info.size, s.Size)
		default:
			t.add(s.Name, strength+" "+typ.String())
		}
	}
	return nil
}

// difference is one symbol that is not the same in both libraries.
type difference struct {
	kind   string // missing, extra, definition or size
	symbol string
	detail string
}

func compareSymbols(ref, got symbolTable) []difference {
	var out []difference
	for name, r := range ref {
		g := got[name]
		switch {
		case g == nil:
			out = append(out, difference{"missing", name, r.String()})
		case g.String() != r.String():
			out = append(out, difference{"definition", name, fmt.Sprintf("%s, in the reference %s", g, r)})
		case g.size != r.size:
			out = append(out, difference{"size", name, fmt.Sprintf("%d bytes, in the reference %d", g.size, r.size)})
		}
	}
	for name, g := range got {
		if ref[name] == nil {
			out = append(out, difference{"extra", name, g.String()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].symbol < out[j].symbol })
	return out
}

// differenceRule is a line of symbol-differences.txt: symbols whose difference
// has a reason, the heading above the line.
type differenceRule struct {
	kind, pattern, reason string
	count                 int // differences it explains
}

func readRules(name string) ([]*differenceRule, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var rules []*differenceRule
	reason := ""
	for i, line := range strings.Split(string(data), "\n") {
		if heading, ok := strings.CutPrefix(line, "== "); ok {
			reason = heading
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 || reason == "" {
			return nil, fmt.Errorf("%s:%d: want <kind> <symbol>... below a \"== reason\"", name, i+1)
		}
		for _, pattern := range f[1:] {
			if _, err := path.Match(pattern, ""); err != nil {
				return nil, fmt.Errorf("%s:%d: %s: %v", name, i+1, pattern, err)
			}
			rules = append(rules, &differenceRule{kind: f[0], pattern: pattern, reason: reason})
		}
	}
	return rules, nil
}

// checkSymbols compares the archive with the reference and reports to w. It
// returns the number of findings: differences without a rule and rules that
// explain nothing.
func checkSymbols(w io.Writer, archive, refDir, ruleFile string) (int, error) {
	ref, err := readReference(refDir)
	if err != nil {
		return 0, err
	}
	got, members, err := readArchive(archive)
	if err != nil {
		return 0, err
	}
	rules, err := readRules(ruleFile)
	if err != nil {
		return 0, err
	}
	diffs := compareSymbols(ref, got)
	var findings []string
	for _, d := range diffs {
		explained := false
		for _, r := range rules {
			if ok, _ := path.Match(r.pattern, d.symbol); ok && r.kind == d.kind {
				r.count++
				explained = true
				break
			}
		}
		if !explained {
			findings = append(findings, fmt.Sprintf("%s %s: %s", d.kind, d.symbol, d.detail))
		}
	}
	// Members of one name cannot all be extracted, or told apart in a map.
	var repeated []string
	for name, n := range members {
		if n > 1 {
			repeated = append(repeated, fmt.Sprintf("%d members named %s", n, name))
		}
	}
	sort.Strings(repeated)
	findings = append(findings, repeated...)
	counts := map[string]int{}
	var reasons []string
	for _, r := range rules {
		if r.count == 0 {
			findings = append(findings, fmt.Sprintf("rule \"%s %s\" explains nothing", r.kind, r.pattern))
		}
		if _, seen := counts[r.reason]; !seen {
			reasons = append(reasons, r.reason)
		}
		counts[r.reason] += r.count
	}
	fmt.Fprintf(w, "symbols: %d of the reference's %d are the same, %d differ as intended, %d finding(s)\n",
		len(ref)-countIn(diffs, ref), len(ref), len(diffs)-(len(findings)-countUnused(rules)-len(repeated)), len(findings))
	for _, reason := range reasons {
		fmt.Fprintf(w, "  %4d  %s\n", counts[reason], reason)
	}
	for _, f := range findings {
		fmt.Fprintf(w, "  FINDING: %s\n", f)
	}
	return len(findings), nil
}

func countIn(diffs []difference, ref symbolTable) (n int) {
	for _, d := range diffs {
		if ref[d.symbol] != nil {
			n++
		}
	}
	return n
}

func countUnused(rules []*differenceRule) (n int) {
	for _, r := range rules {
		if r.count == 0 {
			n++
		}
	}
	return n
}

// eachLine calls f with the fields of every line of the file.
func eachLine(name string, f func(fields []string) error) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	sc := bufio.NewScanner(file)
	for n := 1; sc.Scan(); n++ {
		if err := f(strings.Fields(sc.Text())); err != nil {
			return fmt.Errorf("%s:%d: %v", name, n, err)
		}
	}
	return sc.Err()
}
