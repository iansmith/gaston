package main

import (
	"debug/elf"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// msstruct_test.go: the Microsoft layout of bit-fields, which ms_struct asks
// for on macOS (GAST-181), held against clang.
//
// Each case is a structure or a union. A file of all of them is compiled by
// gaston and by clang for macOS in ELF, and each writes into its data what it
// has of a case: the size, the alignment and where each member that is no
// bit-field is, and for each bit-field an object of the type with that field
// at all ones, so that its bits are where the compiler put them. The data of
// the two must be the same, byte for byte.

// msCase is a structure: what stands before its definition, its keyword and
// what stands between the keyword and the tag, its members, what stands after
// its closing brace, and what stands after it.
type msCase struct {
	pre, head  string
	members    []string // "type name", "type name : width" or "type : width"
	tail, post string
}

// msPrelude declares what the cases use.
const msPrelude = `enum e4 { E4A, E4B = 1000 };
enum __attribute__((packed)) e1 { E1A, E1B = 100 };
typedef int over __attribute__((aligned(8)));
typedef int under __attribute__((aligned(1)));
typedef long long under8 __attribute__((aligned(2)));
struct pt { char a; short b; };
#define A(n) __attribute__((aligned(n)))
#define P __attribute__((packed))
#define MS __attribute__((ms_struct))
`

// msOn and msOff put a case under #pragma ms_struct.
const msOn, msOff = "#pragma ms_struct on\n", "#pragma ms_struct off\n"

// msOnly is a structure under the pragma.
func msOnly(members ...string) msCase {
	return msCase{pre: msOn, head: "struct", members: members, post: msOff}
}

// msCases are written by hand: the rules one by one, and the structures of
// tinycc's 95_bitfields_ms.
var msCases = []msCase{
	// A bit-field goes into the unit of the one before only if their
	// types have the same size.
	msOnly("unsigned x : 12", "unsigned char y : 7", "unsigned z : 28", "unsigned a : 4", "unsigned b : 5"),
	msOnly("char a : 3", "unsigned char b : 4", "signed char c : 1", "_Bool d : 1"),
	msOnly("int a : 3", "unsigned b : 3", "enum e4 c : 4", "under d : 2", "over e : 2"),
	msOnly("short a : 3", "int b : 3", "short c : 3"),
	msOnly("long a : 3", "long long b : 60", "unsigned long c : 2"),
	msOnly("char a : 7", "char b : 2"),
	msOnly("enum e1 a : 3", "char b : 3", "enum e1 c : 6"),
	// What follows a unit begins after all of it.
	msOnly("int a : 3", "char b"),
	msOnly("long long a : 3", "char b", "long long c : 2", "short d"),
	msOnly("char c", "int a : 3", "char d"),
	msOnly("char c", "long long a : 3", "char d[3]", "int e : 1"),
	// A bit-field of no width ends the unit only after a bit-field, and
	// only then aligns what follows and the structure.
	msOnly("int : 0", "char c"),
	msOnly("char c", "int : 0", "char d"),
	msOnly("char c : 1", "int : 0", "char d"),
	msOnly("char c : 1", "char : 0", "char d : 1"),
	msOnly("int c : 1", "int : 0", "int d : 1"),
	msOnly("int c : 1", "long long : 0", "char d"),
	msOnly("int c : 1", "char : 0", "int d : 1"),
	msOnly("char c", "int : 0", "long long : 0", "char d : 2"),
	msOnly("int a : 3", "int : 2", "int b : 1", "int : 0", "int c : 5"),
	// An unnamed bit-field counts for the alignment of the structure.
	msOnly("char c", "long long : 3", "char d"),
	msOnly("char c", "int : 3"),
	// An alignment of the type that is not its size is not that of the unit.
	msOnly("char c", "over x : 3", "char d"),
	msOnly("char c", "under x : 3", "char d"),
	msOnly("char c[2]", "under x : 16", "char d"),
	// ... but a member that is no bit-field, of a type of the language, is
	// aligned to its size.
	msOnly("char c", "under x", "char d"),
	msOnly("char c", "under8 x[2]", "char d"),
	msOnly("char c", "under8 x", "struct pt p", "_Complex float f", "char *q"),
	// The member's own alignment, and #pragma pack.
	msOnly("char c", "A(16) int x : 3", "int y : 3", "char d"),
	msOnly("int x : 3", "A(16) int y : 3", "char d"),
	msOnly("char c", "A(2) char x : 3", "short y : 3", "A(8) int : 0", "char d"),
	{pre: msOn + "#pragma pack(push, 1)\n", head: "struct", members: []string{"char c", "int x : 3", "A(16) int y : 3", "char d", "short e : 9", "long long f : 33"}, post: "#pragma pack(pop)\n" + msOff},
	{pre: msOn + "#pragma pack(push, 2)\n", head: "struct", members: []string{"char c", "int x : 3", "int : 0", "char d : 1", "long long f : 33", "char g"}, post: "#pragma pack(pop)\n" + msOff},
	{pre: msOn + "#pragma pack(push, 4)\n", head: "struct", members: []string{"char c", "long long x : 3", "A(8) char d : 2", "char e"}, post: "#pragma pack(pop)\n" + msOff},
	// packed.
	{pre: msOn, head: "struct", members: []string{"char c", "int x : 3", "char d", "long long e : 3"}, tail: "P", post: msOff},
	msOnly("char c", "P int x : 3", "P char d", "int e : 30", "P long long f : 2"),
	{pre: msOn, head: "struct", members: []string{"char c", "int x : 3", "short d"}, tail: "A(16)", post: msOff},
	// Unions.
	{pre: msOn, head: "union", members: []string{"int a : 3", "char b : 2"}, post: msOff},
	{pre: msOn, head: "union", members: []string{"int a : 3"}, post: msOff},
	{pre: msOn, head: "union", members: []string{"char a : 3", "long long : 0"}, post: msOff},
	{pre: msOn, head: "union", members: []string{"char c", "A(8) int a : 3", "short s"}, post: msOff},
	{pre: msOn, head: "union", members: []string{"long long a : 40", "char c[9]"}, post: msOff},
	// Not nested: a structure inside is laid out by what is in force for it.
	msOnly("char c", "struct pt p", "int a : 3", "char d"),
	// The attribute instead of the pragma, before the tag and after the
	// body, and the pragma turned off again.
	{head: "struct MS", members: []string{"int a : 3", "char b"}},
	{head: "struct", members: []string{"int a : 3", "char b"}, tail: "MS"},
	{head: "union MS", members: []string{"int a : 3", "char b : 1"}},
	{pre: msOn + "#pragma ms_struct reset\n", head: "struct", members: []string{"int a : 3", "char b"}},
	{pre: msOn + "#pragma ms_struct off\n", head: "struct", members: []string{"int a : 3", "char b"}},
	// gcc_struct is no attribute of clang 18 or of Apple's clang 17.
	{pre: msOn, head: "struct __attribute__((gcc_struct))", members: []string{"int a : 3", "char b"}, post: msOff},
	// Without ms_struct, for comparison.
	{head: "struct", members: []string{"unsigned x : 12", "unsigned char y : 7", "unsigned z : 28", "unsigned a : 4", "unsigned b : 5"}},
}

// The structures of tinycc's tests/tests2/95_bitfields_ms.c, with and without
// #pragma pack(1) and the alignment of 16 there.
func init() {
	tests := [][]string{
		{"unsigned x : 12", "unsigned char y : 7", "unsigned z : 28", "unsigned a : 4", "unsigned b : 5"},
		{"int x : 12", "char y : 6", "long long z : 63", "%s char a : 4", "long long b : 2"},
		{"unsigned x : 5", "unsigned y : 5", "unsigned : 0", "unsigned z : 5", "char a : 5", "%s short b : 5"},
		{"int x : 3", "int : 2", "int y : 1", "int : 0", "int z : 5", "int a : 7", "unsigned int b : 7"},
		{"long long x : 45", "long long : 2", "long long y : 30", "unsigned long long z : 38", "char a", "short b"},
		{"int a", "signed char b", "int x : 12", "int y : 4", "int : 0", "int : 4", "int z : 3", "char d"},
		{"long d : 16", "long b : 16", "long x : 16", "long y : 1", "long z : 2", "long a : 11", "long e : 1", "long f : 1"},
	}
	for _, align := range []string{"", "A(16)"} {
		for _, pack := range []bool{false, true} {
			for i, members := range tests {
				c := msCase{head: "struct MS", members: make([]string, len(members))}
				for j, m := range members {
					c.members[j] = strings.TrimSpace(strings.ReplaceAll(m, "%s", align))
				}
				if i == 0 && align != "" {
					c.head = "struct MS " + align
				}
				if pack {
					c.pre, c.post = "#pragma pack(push, 1)\n", "#pragma pack(pop)\n"
				}
				msCases = append(msCases, c)
			}
		}
	}
}

// msTypes are the types of the random cases, with their sizes.
var msTypes = []struct {
	name string
	size int
}{
	{"char", 1}, {"signed char", 1}, {"unsigned char", 1}, {"_Bool", 1}, {"enum e1", 1},
	{"short", 2}, {"unsigned short", 2},
	{"int", 4}, {"unsigned", 4}, {"enum e4", 4}, {"over", 4}, {"under", 4},
	{"long", 8}, {"unsigned long long", 8},
}

// msOthers are the types of the random members that are no bit-fields.
var msOthers = []string{"char", "short", "int", "long long", "double", "float", "char %s[3]", "struct pt", "under", "under8", "_Complex float", "void *", "__int128", "long double"}

// randomMSCase makes a case of seed: mostly under ms_struct, mostly
// bit-fields, now and then with the other things that change a layout.
func randomMSCase(r *rand.Rand) msCase {
	c := msCase{head: "struct"}
	if r.Intn(6) == 0 {
		c.head = "union"
	}
	switch r.Intn(10) {
	case 0: // none
	case 1, 2, 3, 4:
		c.pre, c.post = msOn, msOff
	case 5, 6, 7:
		c.head += " MS"
	default:
		c.tail = "MS"
	}
	switch r.Intn(10) {
	case 0:
		c.tail += " P"
	case 1:
		c.tail += " A(16)"
	case 2, 3:
		c.pre += fmt.Sprintf("#pragma pack(push, %d)\n", 1<<r.Intn(4))
		c.post = "#pragma pack(pop)\n" + c.post
	}
	for i, n := 0, 1+r.Intn(8); i < n; i++ {
		attr := ""
		switch r.Intn(20) {
		case 0, 1:
			attr = fmt.Sprintf("A(%d) ", 1<<r.Intn(5))
		case 2:
			attr = "P "
		}
		name := fmt.Sprintf("m%d", i)
		if r.Intn(5) == 0 {
			t := msOthers[r.Intn(len(msOthers))]
			if strings.Contains(t, "%s") {
				c.members = append(c.members, attr+fmt.Sprintf(t, name))
			} else {
				c.members = append(c.members, attr+t+" "+name)
			}
			continue
		}
		t := msTypes[r.Intn(len(msTypes))]
		bits := t.size * 8
		if t.name == "_Bool" {
			bits = 1
		}
		width := r.Intn(bits + 1)
		if r.Intn(4) == 0 {
			width = r.Intn(3) // the small widths, and no width, more often
			if width > bits {
				width = bits
			}
		}
		if width == 0 || r.Intn(8) == 0 {
			c.members = append(c.members, fmt.Sprintf("%s%s : %d", attr, t.name, width))
		} else {
			c.members = append(c.members, fmt.Sprintf("%s%s %s : %d", attr, t.name, name, width))
		}
	}
	return c
}

// msMember reads a member of a case: its name, "" if it has none, and
// whether it is a bit-field and a _Bool.
func msMemberInfo(m string) (name string, bits, isBool bool) {
	decl, _, bits := strings.Cut(m, ":")
	words := strings.Fields(decl)
	name = strings.TrimLeft(words[len(words)-1], "*")
	switch name {
	case "char", "short", "int", "long", "unsigned", "_Bool", "e1", "e4", "over", "under", "under8":
		name = ""
	}
	name, _, _ = strings.Cut(name, "[")
	return name, bits, strings.Contains(decl, "_Bool")
}

// msSource is the file of the cases: each with its information, and each
// bit-field of it alone at all ones.
func msSource(cases []msCase) string {
	var b strings.Builder
	b.WriteString(msPrelude)
	for i, c := range cases {
		typ := fmt.Sprintf("%s s%d", strings.Fields(c.head)[0], i)
		fmt.Fprintf(&b, "%s%s s%d { %s; } %s;\n%s", c.pre, c.head, i, strings.Join(c.members, "; "), c.tail, c.post)
		fmt.Fprintf(&b, "long s%d_info[] = { sizeof(%s), _Alignof(%s)", i, typ, typ)
		for _, m := range c.members {
			if name, bits, _ := msMemberInfo(m); name != "" && !bits {
				fmt.Fprintf(&b, ", __builtin_offsetof(%s, %s)", typ, name)
			}
		}
		b.WriteString(" };\n")
		for _, m := range c.members {
			if name, bits, isBool := msMemberInfo(m); name != "" && bits {
				v := "-1"
				if isBool {
					v = "1"
				}
				fmt.Fprintf(&b, "%s s%d_%s = { .%s = %s };\n", typ, i, name, name, v)
			}
		}
	}
	return b.String()
}

// elfData reads the objects that an object file defines, with their bytes.
func elfData(t *testing.T, path string) map[string][]byte {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]byte)
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) != elf.STT_OBJECT || int(s.Section) >= len(f.Sections) || s.Section == elf.SHN_UNDEF {
			continue
		}
		sec := f.Sections[s.Section]
		data := make([]byte, s.Size)
		if sec.Type != elf.SHT_NOBITS {
			if _, err := sec.ReadAt(data, int64(s.Value)); err != nil {
				t.Fatalf("%s: %v", s.Name, err)
			}
		}
		out[s.Name] = data
	}
	return out
}

// requireClangMac skips unless clang compiles for macOS in ELF; with
// GASTON_REQUIRE_CLANG set it fails instead.
func requireClangMac(t *testing.T) {
	t.Helper()
	if err := exec.Command("clang", "--target="+macELFTarget, "-x", "c", "-c", "-o", os.DevNull, os.DevNull).Run(); err != nil {
		if os.Getenv("GASTON_REQUIRE_CLANG") != "" {
			t.Fatalf("GASTON_REQUIRE_CLANG is set, and this test needs a clang that has the target %s", macELFTarget)
		}
		t.Skipf("needs a clang that has the target %s", macELFTarget)
	}
}

// packedMSTest6 is tinycc's packed TEST 6: under #pragma pack(1) a zero-width
// field aligns the next unit inside the previous one.
func packedMSTest6(c msCase) bool {
	return strings.Contains(c.pre, "#pragma pack(push, 1)") &&
		strings.Join(c.members, "; ") == "int a; signed char b; int x : 12; int y : 4; int : 0; int : 4; int z : 3; char d"
}

// packedMSTest6Want is gaston's layout of that structure: one offset for the
// unit of z, which is the byte Apple cc stores.
var packedMSTest6Want = map[string]string{
	"info": "10000000000000000400000000000000000000000000000004000000000000000d00000000000000",
	"x":    "0000000000ff0f000000000000000000",
	"y":    "000000000000f0000000000000000000",
	"z":    "00000000000000000070000000000000",
}

// TestMacOSMSStructLayout: the cases written by hand and 400 made at random,
// as gaston and clang lay them out for macOS. Packed TEST 6 is held to
// gaston's own layout: clang 18 reports the overlapping offset that Apple
// clang uses for a constant initializer and not for a store.
func TestMacOSMSStructLayout(t *testing.T) {
	requireClangMac(t)
	cases := append([]msCase(nil), msCases...)
	r := rand.New(rand.NewSource(181))
	for range 400 {
		cases = append(cases, randomMSCase(r))
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "ms.c")
	if err := os.WriteFile(src, []byte(msSource(cases)), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("clang", "--target="+macELFTarget, "-w", "-c", "-o", filepath.Join(dir, "clang.o"), src).CombinedOutput(); err != nil {
		t.Fatalf("clang: %v\n%s", err, out)
	}
	if r := runIn(t, dir, driverBin(t), "--target=arm64-apple-macos-elf", "-w", "-c", "-o", "gaston.o", src); r.status != 0 {
		t.Fatalf("gaston: status %d\n%s", r.status, r.stderr)
	}
	want, got := elfData(t, filepath.Join(dir, "clang.o")), elfData(t, filepath.Join(dir, "gaston.o"))
	bad := 0
	for i, c := range cases {
		prefix := fmt.Sprintf("s%d_", i)
		var diffs []string
		if packedMSTest6(c) {
			// clang 18 reports the overlapping offset of z. gaston places
			// that unit at the previous unit's end, so offsetof of d is 13
			// and the initializer of z is the byte Apple cc stores.
			for _, name := range []string{prefix + "info", prefix + "x", prefix + "y", prefix + "z"} {
				if fmt.Sprintf("%x", got[name]) != packedMSTest6Want[strings.TrimPrefix(name, prefix)] {
					diffs = append(diffs, fmt.Sprintf("%s: gaston %x, want %s", name, got[name], packedMSTest6Want[strings.TrimPrefix(name, prefix)]))
				}
			}
		} else {
			for name, w := range want {
				if strings.HasPrefix(name, prefix) && fmt.Sprintf("%x", got[name]) != fmt.Sprintf("%x", w) {
					diffs = append(diffs, fmt.Sprintf("%s: gaston %x, clang %x", name, got[name], w))
				}
			}
		}
		if len(diffs) > 0 {
			if bad++; bad <= 20 {
				t.Errorf("%s%s s%d { %s; } %s;\n%s\t%s", c.pre, c.head, i, strings.Join(c.members, "; "), c.tail, c.post, strings.Join(diffs, "\n\t"))
			}
		}
	}
	if bad > 20 {
		t.Errorf("and %d more", bad-20)
	}
	if len(want) != len(got) {
		t.Errorf("clang has %d objects, gaston %d", len(want), len(got))
	}
}

// TestLinuxMSStructIgnored: gcc for AArch64 ignores ms_struct, and so does
// gaston for Linux: the pragma and the attribute change no layout, and the
// attribute is reported as gcc reports it.
func TestLinuxMSStructIgnored(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "ms.c")
	const text = `#pragma ms_struct on
struct s { unsigned x : 12; unsigned char y : 7; unsigned z : 28; unsigned a : 4; unsigned b : 5; };
struct t { int a : 3; char b; } __attribute__((ms_struct));
char s_size[sizeof(struct s)];
char t_size[sizeof(struct t)];
`
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runIn(t, dir, driverBin(t), "-c", "-o", "ms.o", src)
	if r.status != 0 {
		t.Fatalf("gaston: status %d\n%s", r.status, r.stderr)
	}
	if strings.Contains(r.stderr, "#pragma ms_struct") {
		t.Errorf("Linux warned of the pragma without -Wall:\n%s", r.stderr)
	}
	if !strings.Contains(r.stderr, "'ms_struct' attribute directive ignored") {
		t.Errorf("Linux did not ignore the attribute as gcc does:\n%s", r.stderr)
	}
	got := elfData(t, filepath.Join(dir, "ms.o"))
	if len(got["s_size"]) != 12 || len(got["t_size"]) != 4 {
		t.Errorf("Linux layout changed: s %d t %d, want 12 and 4", len(got["s_size"]), len(got["t_size"]))
	}
}

// TestMacOSMSStructOnMac: Apple's clang is the reference of the sizes,
// alignments, member offsets and constant initializers. The cases here are
// those of tinycc's 95_bitfields_ms and of a zero-width field under
// #pragma pack. Packed TEST 6 is compared on sizeof, _Alignof, the
// initializer of x, and the store dump of tinycc: Apple clang writes that
// store at the previous unit's end, gaston places the unit there, and
// offsetof of d and the initializer of z follow that placement rather than
// Apple's record layout.
func TestMacOSMSStructOnMac(t *testing.T) {
	needMac(t)
	const src = `#include <stdio.h>
#include <stddef.h>
#include <string.h>
#pragma ms_struct on
#pragma pack(push, 1)
struct t6 { int a; signed char b; int x : 12; int y : 4; int : 0; int : 4; int z : 3; char d; };
struct z1 { int x : 3; int : 0; char d; };
struct z2 { char c; int x : 3; int : 0; char d; };
struct z3 { int a; signed char b; int x : 12; int y : 4; int : 0; char d; };
#pragma pack(pop)
#pragma pack(push, 2)
struct z4 { char c; int x : 3; int : 0; char d; };
#pragma pack(pop)
struct t6u { int a; signed char b; int x : 12; int y : 4; int : 0; int : 4; int z : 3; char d; };
struct t6 t6x = { .x = -1 };
struct t6u uz = { .z = -1 };
#define P(T, m) printf("%s %zu %zu %zu\n", #T, sizeof(T), _Alignof(T), offsetof(T, m))
static void dump(const char *n, const void *s, int sz) {
	const unsigned char *p = s;
	printf("%s", n);
	for (int i = 0; i < sz; i++) printf("%02x", p[i]);
	printf("\n");
}
int main(void) {
	printf("struct t6 %zu %zu\n", sizeof(struct t6), _Alignof(struct t6));
	P(struct z1, d); P(struct z2, d); P(struct z3, d); P(struct z4, d); P(struct t6u, d);
	dump("t6x ", &t6x, sizeof t6x);
	dump("uz ", &uz, sizeof uz);
	{
		struct t6 s;
		memset(&s, 0, sizeof s);
		s.x = -1; s.y = -1; s.z = -1; s.a = -1; s.b = -1;
		dump("t6s ", &s, sizeof s);
	}
	return 0;
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ms.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	layout := clangOnMac(t, dir, "-Xclang", "-fdump-record-layouts", "-fsyntax-only", "ms.c")
	t.Logf("Apple record layouts:\n%s%s", layout.stdout, layout.stderr)
	clang := clangOnMac(t, dir, "-o", "clang", "ms.c")
	if clang.status != 0 {
		t.Fatalf("clang: status %d\n%s", clang.status, clang.stderr)
	}
	gaston := runIn(t, dir, driverBin(t), macTarget, "-o", "gaston", "ms.c")
	if gaston.status != 0 {
		t.Fatalf("gaston: status %d\n%s", gaston.status, gaston.stderr)
	}
	want := runIn(t, dir, "./clang")
	got := runIn(t, dir, "./gaston")
	if want.status != 0 || got.status != 0 || want.stdout != got.stdout {
		t.Fatalf("clang:\n%s\ngaston:\n%s", want.stdout, got.stdout)
	}
}

// TestMacOSMSStructReadsInit: gaston reads back a static and an automatic
// initializer of the packed overlap of tinycc's TEST 6, and a store of the
// same field. Apple clang writes the initializer at the layout and then
// loads another place, so it reads 0; that split is not copied.
func TestMacOSMSStructReadsInit(t *testing.T) {
	needMac(t)
	msStructReadsInit(t, macTarget)
}

// TestMacOSMSStructReadsInitELF is the same check on Linux, for the ELF
// test target.
func TestMacOSMSStructReadsInitELF(t *testing.T) {
	requireClangMac(t)
	if !runsNatively() {
		t.Skip("needs a linux/arm64 host, or one that emulates it")
	}
	msStructReadsInitELF(t)
}

func msStructReadsInit(t *testing.T, target string) {
	t.Helper()
	const src = `#include <stdio.h>
#include <string.h>
#pragma ms_struct on
#pragma pack(push, 1)
struct s { int a; signed char b; int x : 12; int y : 4; int : 0; int : 4; int z : 3; char d; };
#pragma pack(pop)
struct s g = { .z = -1 };
int main(void) {
	struct s a = { .z = -1 };
	struct s b;
	memset(&b, 0, sizeof b);
	b.z = -1;
	printf("%d %d %d\n", g.z, a.z, b.z);
	return g.z == -1 && a.z == -1 && b.z == -1 ? 0 : 1;
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ms.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	built := runIn(t, dir, driverBin(t), target, "-o", "gaston", "ms.c")
	if built.status != 0 {
		t.Fatalf("gaston: status %d\n%s", built.status, built.stderr)
	}
	got := runIn(t, dir, "./gaston")
	if got.status != 0 || got.stdout != "-1 -1 -1\n" {
		t.Fatalf("gaston reads %q status %d, want -1 -1 -1", got.stdout, got.status)
	}
}

func msStructReadsInitELF(t *testing.T) {
	t.Helper()
	const src = `#pragma ms_struct on
#pragma pack(push, 1)
struct s { int a; signed char b; int x : 12; int y : 4; int : 0; int : 4; int z : 3; char d; };
#pragma pack(pop)
struct s g = { .z = -1 };
void _start(void) {
	struct s a = { .z = -1 };
	struct s b;
	unsigned char *p = (unsigned char *)&b;
	for (int i = 0; i < (int)sizeof b; i++) p[i] = 0;
	b.z = -1;
	long ok = g.z == -1 && a.z == -1 && b.z == -1;
	register long x0 __asm__("x0") = ok ? 0 : 1;
	register long x8 __asm__("x8") = 93;
	__asm__ volatile("svc #0" :: "r"(x0), "r"(x8));
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ms.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := runIn(t, dir, driverBin(t), "--target=arm64-apple-macos-elf", "-w", "-c", "-o", "ms.o", "ms.c"); r.status != 0 {
		t.Fatalf("gaston: status %d\n%s", r.status, r.stderr)
	}
	if out, err := exec.Command("ld", "-o", filepath.Join(dir, "ms"), filepath.Join(dir, "ms.o")).CombinedOutput(); err != nil {
		t.Fatalf("ld: %v\n%s", err, out)
	}
	got := runIn(t, dir, "./ms")
	if got.status != 0 {
		t.Fatalf("gaston did not read its initializer of z: status %d\n%s", got.status, got.stderr)
	}
}
