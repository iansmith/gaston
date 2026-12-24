package main

import (
	"fmt"
	"math/rand"
	"slices"
	"sort"
	"strings"
	"testing"
)

// irOf compiles a source that needs no header to IR.
func irOf(t *testing.T, src string) *IRProgram {
	t.Helper()
	lex := newLexer(src, "test.c")
	yyParse(lex)
	if lex.errors > 0 {
		t.Fatal(lex.firstError)
	}
	if err := semCheck(lex.result, false); err != nil {
		t.Fatal(err)
	}
	return genIR(lex.result)
}

func irFunc(t *testing.T, irp *IRProgram, name string) *IRFunc {
	t.Helper()
	for _, fn := range irp.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("no function %s", name)
	return nil
}

// unsharedFrame is the size of fn's frame if nothing in it shares storage.
func unsharedFrame(fn *IRFunc) int {
	alone := *fn
	alone.ReturnsTwice = true
	return buildFrame(&alone).frameSize
}

const frameHelpers = `
typedef __int128 i128;
struct big { long v[5]; };
struct val { long tag, num; };
struct big bg(long x);
struct big addb(struct big x, struct big y);
long sumb(struct big b);
struct val mk(long tag, long num);
long weight(struct val v);
long total(const int *p, int n);
long fill(char *p, int n);
i128 sq(i128 x);
`

// frameSources are functions named f whose frames had a slot for every value
// that an expression in them computes, with the bound each must keep now.
func frameSources() map[string]struct {
	src   string
	bound int
} {
	var stmts, interp, structs, blocks, small strings.Builder

	// 2,000 statements that have nothing to do with each other.
	stmts.WriteString("long f(long a, long b) {\n\tlong x = 0;\n")
	for i := range 2000 {
		fmt.Fprintf(&stmts, "\tx += (a + %d) * (b - %d) + (x >> %d) - (a ^ b) * %d + (x %% %d ? a : b);\n", i, i+1, i%13, i+3, i+2)
	}
	stmts.WriteString("\treturn x;\n}\n")

	// The shape of QuickJS's interpreter: a switch of 300 cases in a loop,
	// each of which goes on through a table of labels, and in each case
	// values, struct values and a compound literal that end with it.
	interp.WriteString(frameHelpers + "long f(const unsigned char *pc, long acc) {\n\tstatic const void *const table[] = {")
	for i := range 300 {
		fmt.Fprintf(&interp, " &&op_%d,", i)
	}
	interp.WriteString(" };\n\tfor (;;) {\n\t\tswitch (*pc++) {\n")
	for i := range 300 {
		fmt.Fprintf(&interp, "\t\tcase %d: op_%d: {\n"+
			"\t\t\tacc = ((acc + %d) * (acc - %d) + (acc << %d) ^ weight(mk(acc, %d))) + weight(mk(acc & 255, acc >> 3)) * %d\n"+
			"\t\t\t    + total((int[]){ %d, (int)acc, %d }, 3) + sumb(addb(bg(acc), bg(%d))) %% 1009;\n"+
			"\t\t\tif (acc == %d) return acc;\n"+
			"\t\t\tif (acc & 1) goto *table[*pc++];\n"+
			"\t\t\tbreak;\n\t\t}\n", i, i, i, i+1, i%7, i, i+2, i+1, i, i+3, i+7)
	}
	interp.WriteString("\t\t}\n\t}\n}\n")

	// 500 statements with struct and 128-bit values.
	structs.WriteString(frameHelpers + "long f(long a, i128 w) {\n\tlong r = 0;\n")
	for i := range 500 {
		fmt.Fprintf(&structs, "\tr += sumb(addb(bg(a + %d), addb(bg(r), bg(%d)))) + bg(r ^ %d).v[%d] + (long)((sq(w + %d) * (w - r) + (w << %d)) >> 64);\n",
			i, i+1, i, i%5, i, i%60)
	}
	structs.WriteString("\treturn r;\n}\n")

	// 100 blocks one after the other, each with a buffer: as with gcc -O0,
	// they share. 100 with a variable smaller than 32 bytes: those do not.
	blocks.WriteString(frameHelpers + "long f(long a) {\n\tlong r = 0;\n")
	small.WriteString("long f(long a) {\n\tlong r = 0;\n")
	for i := range 100 {
		fmt.Fprintf(&blocks, "\t{ char buf[256]; r += fill(buf, %d) + buf[a & 255]; }\n", i)
		fmt.Fprintf(&small, "\t{ long v[3]; v[0] = v[1] = v[2] = r + %d; r += v[a %% 3] * a; }\n", i)
	}
	blocks.WriteString("\treturn r;\n}\n")
	small.WriteString("\treturn r;\n}\n")

	return map[string]struct {
		src   string
		bound int
	}{
		"statements":  {stmts.String(), 128},
		"interpreter": {interp.String(), 384},
		"structs":     {structs.String(), 512},
		"blocks":      {blocks.String(), 384},
		"small":       {small.String(), -2400}, // not less than this
	}
}

// TestFrameSizes: the frame of a function does not grow with the number of
// its statements. Each of these took a slot for every value of every
// expression: more than 100,000 bytes for the first two.
func TestFrameSizes(t *testing.T) {
	defer func(old bool) { frameCheck = old }(frameCheck)
	frameCheck = false // its second slots are not what is measured here
	for name, s := range frameSources() {
		fn := irFunc(t, irOf(t, s.src), "f")
		size, alone := buildFrame(fn).frameSize, unsharedFrame(fn)
		t.Logf("%s: %d bytes, %d without sharing", name, size, alone)
		switch {
		case s.bound < 0 && size < -s.bound:
			t.Errorf("%s: a frame of %d bytes: variables under 32 bytes share, which gcc -O0 does not do", name, size)
		case s.bound > 0 && size > s.bound:
			t.Errorf("%s: a frame of %d bytes, want at most %d", name, size, s.bound)
		case s.bound > 0 && alone < 10*s.bound:
			t.Errorf("%s: only %d bytes without sharing: the test shows nothing", name, alone)
		}
	}
}

// TestFrameBlocks: variables of 32 bytes or more share with those of blocks
// that are neither around their block nor inside it, as with gcc -O0, and
// with nothing else.
func TestFrameBlocks(t *testing.T) {
	fn := irFunc(t, irOf(t, frameHelpers+`long f(long a) {
	char top[64];
	long r = fill(top, 1);
	{
		char outer[64];
		{ char inner[64]; r += fill(inner, 2) + fill(outer, 3); }
		{ char next[64]; r += fill(next, 4) + sumb(bg(r)); }
		r += fill(outer, 5);
	}
	{ char later[64]; char pair[64]; r += fill(later, 6) + fill(pair, 7) + sumb(addb(bg(r), bg(a))); }
	for (int i = 0; i < 3; i++) { char loop[64]; r += fill(loop, i); }
	r += ({ char held[64]; fill(held, 8); }) + ({ char held2[64]; fill(held2, 9); });
	return r + top[0];
}`), "f")
	f := buildFrame(fn)
	at := func(name string) int {
		for _, loc := range fn.Locals {
			if loc.Name == name || strings.HasPrefix(loc.Name, name+".") {
				return f.offsets[loc.Name]
			}
		}
		t.Fatalf("no local %s", name)
		return 0
	}
	same := [][2]string{{"inner", "next"}, {"outer", "later"}, {"later", "loop"}}
	apart := [][2]string{{"top", "outer"}, {"outer", "inner"}, {"outer", "next"}, {"later", "pair"}, {"top", "loop"},
		{"held", "held2"}, {"held", "top"}, {"held", "outer"}, {"held", "loop"}} // a statement expression's last as long as the function's
	for _, p := range same {
		if at(p[0]) != at(p[1]) {
			t.Errorf("%s at %d and %s at %d do not share", p[0], at(p[0]), p[1], at(p[1]))
		}
	}
	for _, p := range apart {
		if a, b := at(p[0]), at(p[1]); a < b+64 && b < a+64 {
			t.Errorf("%s at %d and %s at %d overlap", p[0], a, p[1], b)
		}
	}
	// No temporary of the compiler is in the storage of a variable.
	for name, off := range f.offsets {
		if !strings.HasPrefix(name, "#") {
			continue
		}
		for _, loc := range fn.Locals {
			if v := f.offsets[loc.Name]; !strings.HasPrefix(loc.Name, "#") && off < v+loc.Size && v < off+8 {
				t.Errorf("%s at %d is inside %s at %d", name, off, loc.Name, v)
			}
		}
	}
}

// TestFrameReturnsTwice: a function that calls something which returns twice
// shares nothing.
func TestFrameReturnsTwice(t *testing.T) {
	body := `{
	long r = a + %s(buf);
	{ char one[64]; r += fill(one, 1) + sumb(addb(bg(r), bg(a))); }
	{ char two[64]; r += fill(two, 2) + sumb(addb(bg(a), bg(r))); }
	return r + (a * 3 + r) * (a - r);
}`
	decls := frameHelpers + `
int setjmp(void *); int _setjmp(void *); int __setjmp(void *); int sigsetjmp(void *); int __sigsetjmp(void *);
int savectx(void *); int vfork(void *); int getcontext(void *); int marked(void *) __attribute__((__returns_twice__));
int plain(void *); int setjmpx(void *); int ___setjmp(void *); int xsetjmp(void *);
`
	for _, name := range []string{"setjmp", "_setjmp", "__setjmp", "sigsetjmp", "__sigsetjmp", "savectx", "vfork", "getcontext", "marked",
		"plain", "setjmpx", "___setjmp", "xsetjmp"} {
		fn := irFunc(t, irOf(t, decls+"long f(long a, void *buf) "+fmt.Sprintf(body, name)), "f")
		twice := !strings.HasPrefix(name, "plain") && name != "setjmpx" && name != "___setjmp" && name != "xsetjmp"
		size, alone := buildFrame(fn).frameSize, unsharedFrame(fn)
		if fn.ReturnsTwice != twice || (size == alone) != twice {
			t.Errorf("%s: returns twice %v, frame of %d bytes, %d without sharing", name, fn.ReturnsTwice, size, alone)
		}
	}
}

// ── the lives of temporaries, on quads written out ──────────────────────────

// tq makes a quad from operands written as text: "tN" is a temporary, a
// number a constant, "" none.
func tq(op IROpCode, dst, src1, src2 string) Quad {
	addr := func(s string) IRAddr {
		switch {
		case s == "":
			return IRAddr{}
		case s[0] == 't':
			return IRAddr{Kind: AddrTemp, Name: "#" + s}
		case s[0] == 'v':
			return IRAddr{Kind: AddrLocal, Name: s}
		}
		var n int
		fmt.Sscan(s, &n)
		return IRAddr{Kind: AddrConst, IVal: n}
	}
	return Quad{Op: op, Dst: addr(dst), Src1: addr(src1), Src2: addr(src2)}
}

func tlabel(name string) Quad { return Quad{Op: IRLabel, Extra: name} }
func tjump(op IROpCode, cond, to string) Quad {
	q := tq(op, "", cond, "")
	q.Extra = to
	return q
}

// TestTempLives: where a temporary is needed, for each way control gets from
// its writing to its reading.
func TestTempLives(t *testing.T) {
	tests := []struct {
		name  string
		quads []Quad
		want  string // name:first-last of each temporary, in order of first mention
	}{
		{"straight", []Quad{
			tq(IRCopy, "t1", "5", ""),
			tq(IRAdd, "t2", "t1", "1"),
			tq(IRReturn, "", "t2", ""),
		}, "t1:0-1 t2:1-2"},
		{"read in a loop", []Quad{ // written before it: needed until the loop ends
			tq(IRCopy, "t1", "5", ""),
			tlabel("L0"),
			tq(IRAdd, "t2", "t1", "1"),
			tq(IRMul, "t3", "t2", "t2"),
			tjump(IRJumpT, "t3", "L0"),
			tq(IRReturn, "", "", ""),
		}, "t1:0-4 t2:2-3 t3:3-4"},
		{"around the back edge", []Quad{ // read at the top, written further down
			tq(IRCopy, "t1", "0", ""),
			tlabel("L0"),
			tq(IRAdd, "t3", "t1", "1"),
			tq(IRMul, "t1", "t3", "2"),
			tq(IRCopy, "t9", "7", ""),
			tjump(IRJumpT, "t9", "L0"),
			tq(IRReturn, "", "", ""),
		}, "t1:0-5 t3:2-3 t9:4-5"},
		{"both branches", []Quad{
			tjump(IRJumpF, "1", "L0"),
			tq(IRCopy, "t1", "1", ""),
			tjump(IRJump, "", "L1"),
			tlabel("L0"),
			tq(IRCopy, "t1", "2", ""),
			tlabel("L1"),
			tq(IRReturn, "", "t1", ""),
		}, "t1:1-6"},
		{"backward goto", []Quad{ // the label is before the writing, the reading after the jump
			tjump(IRJump, "", "user_start"),
			tlabel("user_use"),
			tq(IRReturn, "", "t1", ""),
			tlabel("user_start"),
			tq(IRCopy, "t1", "3", ""),
			tq(IRCopy, "t2", "4", ""),
			tjump(IRJumpT, "t2", "user_use"),
			tq(IRReturn, "", "", ""),
		}, "t1:1-6 t2:5-6"},
		{"computed goto", []Quad{ // to every label of the program, not to the compiler's
			tjump(IRJump, "", "user_start"),
			tlabel("user_use"),
			tq(IRReturn, "", "t1", ""),
			tlabel("L7"),
			tq(IRReturn, "", "t4", ""),
			tlabel("user_start"),
			tq(IRCopy, "t1", "3", ""),
			tq(IRCopy, "t4", "3", ""),
			tq(IRLabelAddr, "t2", "", ""),
			tq(IRIndirectJump, "", "t2", ""),
		}, "t1:1-9 t4:3-7 t2:8-9"},
		{"parameter read by the call", []Quad{
			tq(IRCopy, "t1", "1", ""),
			tq(IRParam, "", "t1", ""),
			tq(IRCopy, "t2", "2", ""),
			tlabel("L0"),
			tq(IRFParam, "", "t2", ""),
			tq(IRCopy, "t5", "2", ""),
			tq(IRCall, "t3", "", ""),
			tq(IRCall, "t4", "", ""),
			tq(IRReturn, "", "t3", ""),
		}, "t1:0-6 t2:2-6 t5:5-5 t3:6-8 t4:7-7"},
		{"address read by a store", []Quad{ // Dst is not written
			tq(IRCopy, "t1", "1", ""),
			tlabel("L0"),
			tq(IRFieldStore, "t1", "5", "0"),
			tq(IRStructCopy, "t1", "t1", "8"),
			tq(IRCopy, "t2", "1", ""),
			tjump(IRJumpT, "t2", "L0"),
			tq(IRReturn, "", "", ""),
		}, "t1:0-5 t2:4-5"},
		{"address taken", []Quad{ // shares nothing
			tq(IRCopy, "t1", "1", ""),
			tq(IRAddrOf, "t2", "t1", ""),
			tq(IRReturn, "", "t2", ""),
		}, "t2:1-2"},
		{"never written", []Quad{ // needed from the start
			tq(IRCopy, "t1", "1", ""),
			tlabel("L0"),
			tq(IRAdd, "t2", "t1", "t7"),
			tjump(IRJumpT, "t2", "L0"),
			tq(IRReturn, "", "", ""),
		}, "t1:0-3 t7:0-3 t2:2-3"},
		{"switch", []Quad{ // the value is compared in block after block
			tq(IRCopy, "t1", "1", ""),
			tq(IREq, "t2", "t1", "1"),
			tjump(IRJumpT, "t2", "L1"),
			tq(IREq, "t3", "t1", "2"),
			tjump(IRJumpT, "t3", "L2"),
			tjump(IRJump, "", "L3"),
			tlabel("L1"),
			tq(IRCopy, "t4", "1", ""),
			tlabel("L2"),
			tq(IRCopy, "t5", "1", ""),
			tlabel("L3"),
			tq(IRReturn, "", "", ""),
		}, "t1:0-3 t2:1-2 t3:3-4 t4:7-7 t5:9-9"},
	}
	for _, tt := range tests {
		var got []string
		for _, l := range tempLives(&IRFunc{Quads: tt.quads}) {
			got = append(got, fmt.Sprintf("%s:%d-%d", l.name[1:], l.from, l.to))
		}
		if s := strings.Join(got, " "); s != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, s, tt.want)
		}
	}
}

// TestQuadRefs: frameshare.go says of every opcode what it reads and writes,
// and of the ones whose Dst is an address or is read, that it is read.
func TestQuadRefs(t *testing.T) {
	q := tq(0, "t1", "t2", "t3")
	for op := IROpCode(0); op < irOpCount; op++ {
		q.Op = op
		if _, _, known := q.refs(); !known {
			t.Errorf("opcode %d is not in Quad.refs", op)
		}
	}
	for _, op := range []IROpCode{IRFieldStore, IRFFieldStore, IRStructCopy, IRAtomicStore, IRAtomicCAS} {
		q.Op = op
		if reads, write, _ := q.refs(); write.Kind != AddrNone || reads[2] != q.Dst {
			t.Errorf("opcode %d: Dst is written, not read", op)
		}
	}
	q.Op, q.TypeHint = IRCall, TypeStruct
	if _, write, _ := q.refs(); write.Kind != AddrNone {
		t.Errorf("a call with a struct result writes Dst")
	}
}

// ── the places ──────────────────────────────────────────────────────────────

// checkPlaces fails if two lives of a pool with a quad in common overlap, if
// the pools overlap, or if a life is not aligned or outside base..top.
func checkPlaces(t *testing.T, what string, lives []life, offsets map[string]int, base, top int) {
	t.Helper()
	type area struct{ low, high int }
	areas := map[int]area{}
	order := make([]int, len(lives))
	for i, l := range lives {
		order[i] = i
		at := offsets[l.name]
		if at < base || at+l.size > top || at%l.align != 0 {
			t.Fatalf("%s: %s at %d, size %d, alignment %d, in %d..%d", what, l.name, at, l.size, l.align, base, top)
		}
		a, ok := areas[l.pool]
		if !ok {
			a = area{at, at + l.size}
		}
		areas[l.pool] = area{min(a.low, at), max(a.high, at+l.size)}
	}
	for p, a := range areas {
		for q, b := range areas {
			if p != q && a.low < b.high && b.low < a.high {
				t.Fatalf("%s: pool %d is at %d..%d and pool %d at %d..%d", what, p, a.low, a.high, q, b.low, b.high)
			}
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return lives[order[a]].from < lives[order[b]].from })
	var active []int
	for _, i := range order {
		a := lives[i]
		at := offsets[a.name]
		active = slices.DeleteFunc(active, func(k int) bool { return lives[k].to < a.from })
		for _, k := range active {
			b := lives[k]
			if bt := offsets[b.name]; a.pool == b.pool && at < bt+b.size && bt < at+a.size {
				t.Fatalf("%s: %s (quads %d-%d) at %d+%d and %s (quads %d-%d) at %d+%d overlap",
					what, a.name, a.from, a.to, at, a.size, b.name, b.from, b.to, bt, b.size)
			}
		}
		active = append(active, i)
	}
}

// TestPlaceLives: random lives get places that do not overlap while both last.
func TestPlaceLives(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for round := range 300 {
		lives := make([]life, 1+rng.Intn(60))
		for i := range lives {
			from := rng.Intn(100)
			lives[i] = life{
				name: fmt.Sprint("x", i), from: from, to: from + rng.Intn(1+rng.Intn(40)),
				size: 8 * (1 + rng.Intn(1+rng.Intn(12))), align: 8 << rng.Intn(1+rng.Intn(3)), pool: rng.Intn(4) / 3,
			}
		}
		base := 8 * rng.Intn(20)
		offsets, top := placeLives(lives, base)
		checkPlaces(t, fmt.Sprint("round ", round), lives, offsets, base, top)
	}
	// Lives one after the other need the room of the largest.
	var chain []life
	for i := range 1000 {
		chain = append(chain, life{name: fmt.Sprint("c", i), from: 2 * i, to: 2*i + 1, size: 8 + 8*(i%4), align: 8})
	}
	if _, top := placeLives(chain, 16); top != 16+32 {
		t.Errorf("a chain of lives ends at %d, want %d", top, 16+32)
	}
}

// TestFramePlaces: in the frames of real functions, the lives that have a
// quad in common do not overlap, and none overlaps a variable with storage of
// its own or the areas of a variadic function.
func TestFramePlaces(t *testing.T) {
	sources := map[string]string{}
	for name, s := range frameSources() {
		sources[name] = s.src
	}
	shared := 0
	for name, src := range sources {
		for _, fn := range irOf(t, src).Funcs {
			f, lives := buildFrame(fn), sharedLives(fn)
			top := f.frameSize
			if fn.IsVariadic {
				top = f.vrSave
			}
			// Everything else is there for the whole function.
			sizes, sharing := map[string]int{}, map[string]bool{}
			for _, loc := range fn.Locals {
				sizes[loc.Name] = alignUp(loc.Size, 8)
			}
			for _, l := range lives {
				sharing[l.name] = true
			}
			all := lives
			for other := range f.offsets {
				if !sharing[other] {
					all = append(all, life{name: other, from: 0, to: len(fn.Quads), size: max(sizes[other], 8), align: 8, pool: npools})
				}
			}
			checkPlaces(t, name+": "+fn.Name, all, f.offsets, 16, top)
			shared += len(lives)
		}
	}
	if shared < 10000 {
		t.Errorf("only %d lives were checked", shared)
	}
}

// framePrograms are the programs of testdata/frame: what must hold of the
// storage that is shared, each compared with gcc's program.
var framePrograms = []struct {
	name  string
	check bool // also with frameCheck, which makes frames large
}{
	{"flow", true},     // a value read after a loop, a backward goto, a switch, ?:, && and ||
	{"computed", true}, // a table of labels, and a value that waits across an indirect jump
	{"structs", true},  // struct temporaries at once, after later calls, nested, of every class
	{"literals", true}, // the address of a compound literal kept to the end of its block
	{"twice", true},    // setjmp, sigsetjmp and vfork
	{"wide", true},     // 128-bit and complex values
	{"varargs", true},  // va_arg in loops
	{"vla", true},      // variable length arrays and alloca
	{"depth", false},   // how far apart the frames of an interpreter loop are
}

// TestFramePrograms runs them with musl: as compiled, and with every
// temporary checked against a copy that shares nothing whenever it is read.
func TestFramePrograms(t *testing.T) {
	requireInterop(t)
	requireProgRunner(t)
	defer func(old bool) { frameCheck = old }(frameCheck)
	for _, p := range framePrograms {
		t.Run(p.name, func(t *testing.T) {
			src := "testdata/frame/" + p.name + ".c"
			want := gccOutput(t, src)
			for _, check := range []bool{false, true} {
				if check && !p.check {
					continue
				}
				frameCheck = check
				obj := compileForMusl(t, src)
				frameCheck = false
				if got := runOutput(t, linkMusl(t, obj)); got != want {
					t.Errorf("%s, checked %v: %s", p.name, check, firstDifference(got, want))
				}
			}
		})
	}
}
