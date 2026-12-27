package main

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// neonPrototype is a line of testdata/neon/prototypes.txt: the header, the
// result, the name and the parameters of a function of gcc 13's headers, as
// "gcc -aux-info" lists them. A constant argument is "const".
type neonPrototype struct {
	header, result, name string
	params               []string
}

func neonPrototypes(t *testing.T) (list []neonPrototype) {
	t.Helper()
	data, err := os.ReadFile("testdata/neon/prototypes.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		header, rest, _ := strings.Cut(line, " ")
		result, rest, _ := strings.Cut(rest, " ")
		name, params, _ := strings.Cut(strings.TrimSuffix(rest, ")"), "(")
		p := neonPrototype{header: header, result: result, name: name}
		if params != "void" {
			p.params = strings.Split(params, ", ")
		}
		list = append(list, p)
	}
	return list
}

// text returns the name of the type in C.
func (s neonShape) text() string {
	if s.class == 0 {
		return "void"
	}
	if s.constant {
		return "const"
	}
	for _, e := range neonElems {
		if e.short != s.short() {
			continue
		}
		name := e.scalar
		if s.n > 0 {
			name = typeText(s.ctype())
		}
		switch s.ptr {
		case "cp":
			return "const " + name + "*"
		case "p":
			return name + "*"
		}
		return name
	}
	return "?"
}

func typeText(ct *CType) string { return vectorName(ct.Tag) }

// TestNeonPrototypes: the functions have the names and the types of gcc's, and
// there are no others but the conversions of the bits, vreinterpret, which
// gcc's list does not have.
func TestNeonPrototypes(t *testing.T) {
	funcs := theNeonFuncs()
	seen := make(map[string]bool)
	missing, count := 0, 0
	for _, p := range neonPrototypes(t) {
		f := funcs.neon[p.name]
		if p.header == "acle" {
			f = funcs.acle[p.name]
		}
		if f == nil {
			if missing++; missing < 40 {
				t.Errorf("%s: missing", p.name)
			}
			continue
		}
		seen[p.name] = true
		count++
		var params []string
		for _, s := range f.params {
			params = append(params, s.text())
		}
		if got := f.result.text(); got != p.result || !slices.Equal(params, p.params) {
			t.Errorf("%s: %s(%s), want %s(%s)", p.name, got, strings.Join(params, ", "), p.result, strings.Join(p.params, ", "))
		}
	}
	for name := range funcs.neon {
		if !seen[name] && !strings.HasPrefix(name, "vreinterpret") {
			t.Errorf("%s: gcc has no such function", name)
		}
	}
	t.Logf("%d functions, %d missing", count, missing)
}

// neonPrelude makes the operands: integers as in the tests of the operators,
// floating numbers of every kind. A scalar gets no signaling NaN, which
// gaston, that holds it as a double, makes a quiet one.
const neonPrelude = `
#include <arm_neon.h>
#include <arm_fp16.h>
#include <arm_bf16.h>
#include <arm_acle.h>
` + vectorPrelude + `
static void fillf(void *p, unsigned long n, unsigned size, unsigned mant) {
	unsigned long top = size * 8 - 1, exp = top - mant, bias = (1UL << (exp - 1)) - 1, all = (1UL << exp) - 1;
	for (unsigned long i = 0; i + size <= n; i += size) {
		unsigned long r = rnd(), v, sign = (r & 1) << top, frac = (r >> 8) & ((1UL << mant) - 1), e;
		switch (r >> 1 & 15) {
		case 0: v = 0; break;
		case 1: v = all << mant; break;
		case 2: v = all << mant | 1UL << (mant - 1) | (frac & 0x15); break;
		case 3: v = frac >> (r >> 59) % mant; break;
		case 4: v = (all << mant) - 1; break;
		case 5: v = frac | (r >> 40) % all << mant; break;
		case 6: v = all << mant | (frac & 7) | 1; break;
		case 7: case 8: v = bias << mant; break;
		case 9: v = (bias - 1 + (r >> 61)) << mant; break;
		default: e = bias - 3 + (r >> 60) * (mant < 11 ? 1 : 2); v = frac >> (r >> 40) % mant << (r >> 40) % mant | (e < all ? e : bias) << mant;
		}
		v |= sign;
		memcpy((char *)p + i, &v, size);
	}
}
static void quiet(void *p, unsigned size, unsigned mant) {
	unsigned long v = 0, top = size * 8 - 1, inf = ((1UL << (top - mant)) - 1) << mant;
	memcpy(&v, p, size);
	if ((v & ~(1UL << top)) > inf) v |= 1UL << (mant - 1);
	memcpy(p, &v, size);
}
`

// neonFill returns the statement that fills the object name.
func neonFill(s neonShape, name string) string {
	if s.class == 0 {
		return ""
	}
	size := s.bits / 8
	mant := map[string]int{"f16": 10, "bf16": 7, "f32": 23, "f64": 52}[s.short()]
	if mant == 0 {
		return fmt.Sprintf("fill(&%s, sizeof %s, %d);", name, name, min(size, 8))
	}
	text := fmt.Sprintf("fillf(&%s, sizeof %s, %d, %d);", name, name, size, mant)
	if s.n == 0 {
		text += fmt.Sprintf(" quiet(&%s, %d, %d);", name, size, mant)
	}
	return text
}

// neonCalls returns a function in C that calls f with every constant that it
// takes and several operands, and prints a hash of the results.
func neonCalls(f *neonFunc, rounds int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "static void test_%s(void) {\n\tfor (int round = 0; round < %d; round++) {\n", f.name, rounds)
	calls := []string{""}
	for i, p := range f.params {
		arg := fmt.Sprintf("a%d", i)
		switch {
		case p.constant:
			var more []string
			for _, c := range calls {
				for v := p.low; v <= p.high; v++ {
					if len(calls) > 1 && v%3 != 0 && v != p.high {
						continue
					}
					more = append(more, c+", "+fmt.Sprint(v))
				}
			}
			calls = more
			continue
		case p.ptr != "":
			elem := neonShape{class: p.class, bits: p.bits, count: 1}
			fmt.Fprintf(&b, "\t\t_Alignas(16) char buf[144]; %s\n\t\t%s *%s = (void *)(buf + (round & 7) * %d);\n",
				neonFill(neonShape{class: p.class, bits: p.bits, n: 1, count: 1}, "buf"), elem.text(), arg, p.bits/8)
		default:
			fmt.Fprintf(&b, "\t\t%s %s; %s\n", p.text(), arg, neonFill(p, arg))
		}
		for k := range calls {
			calls[k] += ", " + arg
		}
	}
	if f.result.class != 0 {
		fmt.Fprintf(&b, "\t\t%s r;\n", f.result.text())
	}
	quiet := ""
	if _, text, ok := strings.Cut(neonFill(f.result, "r"), "; "); ok && f.result.n == 0 {
		quiet = text + " "
	}
	if strings.HasPrefix(f.name, "vmulh_lane") {
		quiet = "if (r != r) r = 0; " // of two NaNs, one signaling, gcc may take the other one
	}
	for _, c := range calls {
		c = f.name + "(" + strings.TrimPrefix(c, ", ") + ")"
		if f.result.class != 0 {
			fmt.Fprintf(&b, "\t\tr = %s; %sadd(&r, sizeof r);\n", c, quiet)
		} else {
			fmt.Fprintf(&b, "\t\t%s; add(buf, sizeof buf);\n", c)
		}
	}
	fmt.Fprintf(&b, "\t}\n\tshow(\"%s\");\n}\n", f.name)
	return b.String()
}

// neonMarch is an architecture that has all of the instructions.
const (
	neonArch  = "armv8.6-a+sha3+sm4+fp16+fp16fml+crypto+rng"
	neonMarch = "-march=" + neonArch
)

// neonPragma is that for gaston, which the tests run inside.
const neonPragma = "#pragma GCC target (\"arch=" + neonArch + "\")\n"

// TestNeonIntrinsics calls every intrinsic, with every constant argument, and
// compares the results with those of gcc's.
func TestNeonIntrinsics(t *testing.T) {
	requireInterop(t)
	funcs := theNeonFuncs()
	var names []string
	for _, list := range []map[string]*neonFunc{funcs.neon, funcs.acle} {
		for name, f := range list {
			switch {
			case slices.Contains([]string{"frintts", "rng", "tme"}, f.row.feature): // TestNeonOtherInstructions
			case name == "vfma_n_f64", name == "vfms_n_f64": // rounded twice by gcc -O0, but not by -O2
			default:
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	const parts = 24
	for part := range parts {
		t.Run(fmt.Sprint(part), func(t *testing.T) {
			t.Parallel()
			var b, calls strings.Builder
			b.WriteString(neonPrelude)
			for i := part; i < len(names); i += parts {
				f := funcs.neon[names[i]]
				if f == nil {
					f = funcs.acle[names[i]]
				}
				b.WriteString(neonCalls(f, 100))
				fmt.Fprintf(&calls, "\ttest_%s();\n", names[i])
			}
			fmt.Fprintf(&b, "int main(void) {\n%s\treturn 0;\n}\n", calls.String())
			got := strings.Split(hostRun(t, abiGaston(), neonPragma+b.String()), "\n")
			for i, want := range strings.Split(hostRun(t, hostGcc(neonMarch), b.String()), "\n") {
				if i >= len(got) || got[i] != want {
					t.Errorf("%s: another result than with gcc", strings.Fields(want + " end")[0])
				}
			}
		})
	}
}

// TestNeonOtherInstructions: the intrinsics that need a processor which the
// tests cannot count on become the instructions that gcc makes of them.
func TestNeonOtherInstructions(t *testing.T) {
	requireInterop(t)
	// gcc has the builtins of tme only with the option, not with the pragma.
	const arch = "armv8.5-a+rng+tme"
	instruction := regexp.MustCompile(`\t(frint(?:32|64)[xz]|mrs|tstart|tcommit|tcancel|ttest)\t?([^\n]*)`)
	register := regexp.MustCompile(`\b([vdswx])\d+`)
	funcs := theNeonFuncs()
	count := 0
	for _, m := range []map[string]*neonFunc{funcs.neon, funcs.acle} {
		for _, name := range slices.Sorted(maps.Keys(m)) {
			f := m[name]
			if !slices.Contains([]string{"frintts", "rng", "tme"}, f.row.feature) {
				continue
			}
			count++
			var params, args []string
			for i, p := range f.params {
				switch {
				case p.constant:
					args = append(args, "77")
					continue
				case p.ptr != "":
					params = append(params, "uint64_t *a"+fmt.Sprint(i))
				default:
					params = append(params, p.text()+" a"+fmt.Sprint(i))
				}
				args = append(args, "a"+fmt.Sprint(i))
			}
			result, ret := "void", ""
			if f.result.class != 0 {
				result, ret = f.result.text(), "return "
			}
			src := fmt.Sprintf("#pragma GCC target (\"arch=%s\")\n#include <arm_neon.h>\n#include <arm_acle.h>\n%s f(%s) { %s%s(%s); }\n",
				arch, result, strings.Join(params, ", "), ret, name, strings.Join(args, ", "))
			dir := t.TempDir()
			file := filepath.Join(dir, "a.c")
			if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			var texts []string
			for i, cc := range []abiCC{hostGcc("-march=" + arch), abiGaston()} {
				obj := filepath.Join(dir, fmt.Sprint(i, ".o"))
				if err := cc.compile(file, obj); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				out, err := exec.Command("objdump", "-d", obj).Output()
				if err != nil {
					t.Fatal(err)
				}
				var list []string
				for _, m := range instruction.FindAllStringSubmatch(string(out), -1) {
					list = append(list, strings.TrimSpace(m[1]+" "+register.ReplaceAllString(m[2], "$1")))
				}
				texts = append(texts, strings.Join(list, "; "))
			}
			if texts[0] != texts[1] || texts[0] == "" {
				t.Errorf("%s: %q, gcc's %q", name, texts[1], texts[0])
			}
		}
	}
	if count < 20 {
		t.Errorf("only %d intrinsics", count)
	}
}
