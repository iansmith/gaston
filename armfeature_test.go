package main

import (
	"fmt"
	"maps"
	"math/rand"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// armLacks are the macros of extensions that gaston has no intrinsics for.
var armLacks = []string{"__ARM_FEATURE_SVE", "__ARM_FEATURE_MEMORY_TAGGING", "__ARM_FEATURE_LS64"}

// The macros that depend on the architecture are gcc's for every -march=, for
// every -mcpu=, and for extensions put on and taken away in any order.
func TestTargetMacros(t *testing.T) {
	requireInterop(t)
	var options []string
	arches := strings.Fields(gccArches)
	arches = arches[:len(arches)-1]
	extensions := strings.Fields(gccExtensions)
	for _, a := range arches {
		options = append(options, "arch="+a)
	}
	for _, c := range strings.Fields(gccCPUs) {
		if c != "native" { // of which gcc knows the model
			options = append(options, "cpu="+c)
		}
	}
	for _, e := range extensions {
		if e != "fp" {
			options = append(options, "arch=armv8-a+"+e, "arch=armv8.6-a+sve2+sm4+sha3+aes+no"+e, "cpu=cortex-a76+"+e)
		}
	}
	r := rand.New(rand.NewSource(1))
	for range 1000 {
		o := "arch=" + arches[r.Intn(len(arches))]
		for range 1 + r.Intn(5) {
			e := extensions[r.Intn(len(extensions))]
			if r.Intn(3) == 0 && e != "fp" {
				e = "no" + e
			}
			o += "+" + e
		}
		options = append(options, o)
	}
	const parts = 8
	defer func(old armTarget) { commandTarget = old }(commandTarget)
	got := map[string]map[string]string{}
	for _, o := range options {
		kind, value, _ := strings.Cut(o, "=")
		new(settings).machineArch(kind, value)
		got[o] = armTable(commandTarget.macros())
	}
	t.Run("gcc", func(t *testing.T) {
		for part := range parts {
			t.Run(fmt.Sprint(part), func(t *testing.T) {
				t.Parallel()
				for i := part; i < len(options); i += parts {
					o := options[i]
					out, err := exec.Command("gcc", "-m"+o, "-dM", "-E", "-xc", "/dev/null").Output()
					if err != nil {
						t.Fatalf("%s: %v", o, err)
					}
					want := armTable(string(out))
					for _, m := range armMacros {
						if want[m.name] != got[o][m.name] {
							t.Errorf("-m%s: %s is %q, gcc's %q", o, m.name, got[o][m.name], want[m.name])
						}
					}
					for name, value := range want {
						_, listed := got[o][name]
						if strings.HasPrefix(name, "__ARM_FEATURE") && !listed && !armAlways[name] &&
							!slices.ContainsFunc(armLacks, func(l string) bool { return strings.HasPrefix(name, l) }) {
							t.Errorf("-m%s: no %s", o, name)
						}
						if listed && value != got[o][name] {
							t.Errorf("-m%s: %s is %q, gcc's %q", o, name, got[o][name], value)
						}
					}
				}
			})
		}
	})
}

type settings = options

// armAlways are the macros that all architectures have.
var armAlways = map[string]bool{"__ARM_FEATURE_CLZ": true, "__ARM_FEATURE_IDIV": true, "__ARM_FEATURE_UNALIGNED": true}

// armTable reads macro definitions, of the architecture and of the evaluation.
func armTable(text string) map[string]string {
	m := map[string]string{}
	for name, value := range macroTable(text) {
		if strings.HasPrefix(name, "__ARM_") || strings.HasPrefix(name, "__FLT_EVAL") {
			m[name] = value
		}
	}
	return m
}

// A function may use the intrinsics that gcc lets it use with the same
// architecture. gcc stops at the first that it refuses: those that gaston
// takes, of all that need an extension and some others, are in one file, and
// of those that it refuses there is a file for one of every kind.
// (Once there was one for each, with armv8-a: that takes long.)
func TestNeonFeatures(t *testing.T) {
	requireInterop(t)
	funcs := theNeonFuncs()
	var list []*neonFunc
	for _, m := range []map[string]*neonFunc{funcs.neon, funcs.acle} {
		for _, name := range slices.Sorted(maps.Keys(m)) {
			if f := m[name]; f.row.feature != "" || strings.Contains(name, "bf16") || len(name)%16 == 0 {
				list = append(list, f)
			}
		}
	}
	call := func(f *neonFunc) string {
		text := neonCalls(f, 1)
		if f.result.class == 0 && !strings.Contains(text, "char buf[") { // of transactions
			text = fmt.Sprintf("static void test_%s(void) { %s(%s); }\n", f.name, f.name, strings.Repeat("1", len(f.params)))
		}
		return text + fmt.Sprintf("void (*use_%s)(void) = test_%s;\n", f.name, f.name)
	}
	refused := regexp.MustCompile(`inlining failed in call to .always_inline. .(\w+).: target specific option mismatch`)
	// gcc returns the intrinsic that gcc refuses in the calls, or "".
	gcc := func(t *testing.T, arch, calls string) string {
		cmd := exec.Command("gcc", "-march="+arch, "-w", "-S", "-o", os.DevNull, "-xc", "-")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		cmd.Stdin = strings.NewReader(neonPrelude + calls)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return ""
		}
		m := refused.FindStringSubmatch(string(out))
		if strings.Contains(string(out), "unrecognizable insn") { // vfmlal_low_f16 without vectors
			return "itself"
		}
		if m == nil {
			t.Fatalf("-march=%s: %.500s", arch, out)
		}
		return m[1]
	}
	slots := make(chan bool, 8)
	for _, arch := range strings.Fields(`armv8-a armv8-a+nosimd armv8-a+aes armv8-a+bf16 armv8-a+crc armv8-a+dotprod
		armv8-a+fp16 armv8-a+fp16fml armv8-a+i8mm armv8-a+rdma armv8-a+rng armv8-a+sha2 armv8-a+sha3 armv8-a+sm4
		armv8-a+tme armv8.1-a armv8.2-a armv8.3-a armv8.3-a+fp16 armv8.3-a+nosimd armv8.3-a+nolse+nocrc+nordma
		armv8.4-a armv8.5-a armv8.5-a+nocrc armv8.6-a armv8.6-a+nosimd+fp16 armv9-a armv9.1-a+crypto`) {
		name, extensions, _ := strings.Cut(arch, "+")
		target := archTarget(name)
		if extensions != "" {
			target, _ = target.extended("+" + extensions)
		}
		var taken strings.Builder
		var not []*neonFunc
		kinds := map[string]bool{}
		for _, f := range list {
			if target.allows(f) {
				taken.WriteString(call(f))
			} else if f.row.feature == "tme" {
				// gcc leaves it to the assembler to refuse the instructions
			} else if kind := fmt.Sprint(f.row.feature, strings.Contains(f.name, "h_"), strings.Contains(f.name, "bf16"),
				strings.HasPrefix(f.name, "vreinterpret")); !kinds[kind] &&
				(name != "armv8-a" || arch == name || arch == "armv8-a+nosimd") {
				kinds[kind] = true
				not = append(not, f)
			}
		}
		t.Run(arch, func(t *testing.T) {
			t.Parallel()
			slots <- true
			defer func() { <-slots }()
			if f := gcc(t, arch, taken.String()); f != "" && f != "itself" {
				t.Errorf("gcc refuses %s", f)
			}
		})
		for _, f := range not {
			t.Run(arch+"/"+f.name, func(t *testing.T) {
				t.Parallel()
				slots <- true
				defer func() { <-slots }()
				if gcc(t, arch, call(f)) == "" {
					t.Errorf("gcc takes it without %s", f.row.feature)
				}
			})
		}
	}
}

// What gcc says of the attribute and the pragmas, gaston says, in its own
// spelling, and at the same lines; and the target of a function is that of
// its last declaration that has one, on top of the pragma in force.
func TestTargetDiagnostics(t *testing.T) {
	requireInterop(t)
	bin := driverBin(t)
	sources := []string{}
	for _, arg := range strings.Split(`"foo"|"+foo"|"arch=foo"|"cpu=foo"|"tune=foo"|"arch=armv8.2-a+foo"|"cpu=cortex-a53+nofoo"|",+crc"|"+crc,,+aes"|"crypto"|"simd+crypto"|""|3||
"+crypto,+crc"|"arch=armv8.2-a","tune=cortex-a53"|"arch=armv8.2-a,tune=cortex-a53"|"cpu=cortex-a76+crypto"|"+nosimd"|
"general-regs-only"|"strict-align"|"no-strict-align"|"cmodel=small"|"cmodel=foo"|"branch-protection=standard"|
"branch-protection=pac-ret+leaf"|"sign-return-address=all"|"outline-atomics"|"omit-leaf-frame-pointer"|"+crc" "+aes"|
"tune=cortex-a53+crc"|"arch=native"|"fix-cortex-a53-843419"|"tls-dialect=desc"|"+"|"+nofoo"|"+crc,"|" +crc"`, "|") {
		sources = append(sources, "__attribute__((target("+strings.TrimSpace(arg)+"))) int f(void) { return 0; }\n")
	}
	sources = append(sources,
		"__attribute__((target(\"+crc\"))) int v;\n",
		"int f(int x) { __attribute__((target(\"+crc\"))) int y = x; return y; }\n",
		"#pragma GCC target foo\n#pragma GCC target\n#pragma GCC target ()\n#pragma GCC target (3)\nint v;\n",
		"#pragma GCC target (\"\")\nint v;\n", "#pragma GCC target (\"foo\")\nint v;\n",
		"#pragma GCC target \"+crc\" \"+aes\"\n#pragma GCC target (\"+crc\", \"+aes\",)\n#pragma GCC target (\"+crc\"\nint v;\n",
		"#pragma GCC target (\"+crc\") x\nint v;\n",
		"#pragma GCC pop_options\n#pragma GCC push_options foo\n#pragma GCC pop_options foo\n#pragma GCC reset_options foo\nint v;\n",
		"int f(void) {\n#pragma GCC target (\"+aes\")\nreturn 0; }\n",
		"int f(void) {\n#pragma GCC push_options\n#pragma GCC reset_options\n#pragma GCC pop_options\nreturn 0; }\n",
	)
	aes := "#include <arm_neon.h>\n%s\nuint8x16_t f(uint8x16_t a) { return vaeseq_u8(a, a); }\n%s\n"
	for _, around := range [][2]string{
		{"", ""},
		{"#pragma GCC target (\"+aes\")", ""},
		{"", "#pragma GCC target (\"+aes\")"},
		{"#pragma GCC target (\"+aes\")\n#pragma GCC reset_options", ""},
		{"#pragma GCC push_options\n#pragma GCC target (\"+aes\")", "#pragma GCC pop_options"},
		{"#pragma GCC push_options\n#pragma GCC target (\"+aes\")\n#pragma GCC pop_options", ""},
		{"#pragma GCC target (\"+aes\")\n#pragma GCC push_options\n#pragma GCC target (\"arch=armv8.2-a\")", "#pragma GCC pop_options"},
		{"#pragma GCC target (\"+aes\")\n#pragma GCC push_options\n#pragma GCC target (\"+crc\")", "#pragma GCC pop_options"},
		{"__attribute__((target(\"+aes\")))", ""},
		{"__attribute__((target(\"+sha2\")))", ""},
		{"__attribute__((target(\"+crc\"))) __attribute__((target(\"+aes\")))", ""},
		{"__attribute__((target(\"+aes\"))) uint8x16_t f(uint8x16_t);", ""},
		{"uint8x16_t f(uint8x16_t) __attribute__((target(\"+aes\")));", ""},
		{"__attribute__((target(\"+aes\"))) uint8x16_t f(uint8x16_t); __attribute__((target(\"+crc\")))", ""},
		{"#pragma GCC target (\"+crc\")\n__attribute__((target(\"+aes\")))", ""},
		{"__attribute__((target(\"+aes\"))) int g(void), h(void);", ""},
		{"static inline uint8x16_t g(uint8x16_t a) { return vaesmcq_u8(a); }\n__attribute__((target(\"+aes\")))", ""},
	} {
		sources = append(sources, fmt.Sprintf(aes, around[0], around[1]))
	}
	line := regexp.MustCompile(`(?m)^a\.c:(\d+):(?:\d+:)? (warning: |error: |)(.*?)(?: \[(?:-W|before).*)?$`)
	check := func(t *testing.T, src string) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/a.c", []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		messages := func(name string, args ...string) (bool, string) {
			cmd := exec.Command(name, append(args, "-Wall", "-c", "a.c", "-o", "a.o")...)
			cmd.Dir, cmd.Env = dir, append(os.Environ(), "LC_ALL=C")
			out, err := cmd.CombinedOutput()
			var list []string
			for _, m := range line.FindAllStringSubmatch(string(out), -1) {
				text := m[1] + ": " + strings.TrimPrefix(m[2], "error: ") + m[3]
				if !strings.Contains(text, "empty string in attribute") && !strings.HasPrefix(m[3], "note: ") {
					list = append(list, text)
				}
			}
			slices.Sort(list)
			return err == nil, strings.Join(slices.Compact(list), "\n")
		}
		wantOK, want := messages("gcc")
		gotOK, got := messages(bin)
		if strings.Contains(src, "vaeseq_u8") {
			want, got = "", "" // gcc tells the place in its header
		}
		if gotOK != wantOK || got != want {
			t.Errorf("%s\ngaston: %v %s\ngcc: %v %s", src, gotOK, got, wantOK, want)
		}
	}
	for i, src := range sources {
		t.Run(fmt.Sprint(i), func(t *testing.T) { check(t, src) })
	}
}
