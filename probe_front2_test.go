package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

// probe_front2_test.go: what the second review of the front end asked for: more
// of the target's facts, and programs that show a neutral file which goes past them.

// With "turbo" the probe has a compare-and-swap of 16 bytes too, as x86-64 has with
// -mcx16.
func (f probeFeatures) atomics() (cas, lockFree int) {
	if f.turbo {
		return 31, 15
	}
	return 15, 15
}

// The attribute of the probe has no meaning, unless a case gives it one.
func (probeFront) attribute(string, string) (attrSites, string) { return 0, "" }

func (probeFront) libc() *muslsrc.Port { return probePort }

var probePort = &muslsrc.Port{Arch: "probe"}

// bankFront gives probe_bank a meaning at the places on.
type bankFront struct {
	probeFront
	on attrSites
}

func (f bankFront) attribute(_, args string) (attrSites, string) {
	if strings.HasPrefix(args, "9") {
		return f.on, "there is no bank 9"
	}
	return f.on, ""
}

// noLibc has no musl.
type noLibc struct{ probeFront }

func (noLibc) libc() *muslsrc.Port { return nil }

// fewAtomics has atomics up to 4 bytes.
type fewAtomics struct{ probeFeatures }

func (fewAtomics) atomics() (cas, lockFree int) { return 7, 7 }

type fewFront struct{ probeFront }

func (fewFront) features() targetFeatures { return fewAtomics{} }

// manyRegisters has 30 registers that a function preserves.
type manyRegisters struct{ probeAsm }
type manyOperands struct{ asmOperandRules }

func (a manyRegisters) operands() asmOperandRules { return manyOperands{a.probeAsm.operands()} }
func (manyOperands) preserved(reg int) bool       { return reg < 30 }

// function returns the function name of a program.
func function(irp *IRProgram, name string) (*IRFunc, error) {
	i := slices.IndexFunc(irp.Funcs, func(f *IRFunc) bool { return f.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("there is no function %s", name)
	}
	return irp.Funcs[i], nil
}

// swaps describes the atomic operations and the calls of a function.
func swaps(irp *IRProgram, name string) (string, error) {
	f, err := function(irp, name)
	if err != nil {
		return "", err
	}
	var out []string
	for _, q := range f.Quads {
		switch q.Op {
		case IRAtomicCAS:
			out = append(out, "swap")
		case IRCall:
			out = append(out, fmt.Sprintf("%s/%d", q.Extra, q.Src1.IVal))
		}
	}
	return strings.Join(slices.Compact(out), " "), nil
}

func expect(what, got, want string) error {
	if got != want {
		return fmt.Errorf("%s: %q, want %q", what, got, want)
	}
	return nil
}

// asChar runs f with a plain char that is signed, and with one that is not.
func asChar(f func(signed bool) error) error {
	for _, signed := range []bool{true, false} {
		if err := another(func(t *target) { t.facts.charSigned = signed }, func() error { return f(signed) }); err != nil {
			return fmt.Errorf("char is signed: %v: %w", signed, err)
		}
	}
	return nil
}

// charPrograms are right for one of the two only.
var charPrograms = []struct{ name, signed, unsigned string }{
	{"overflow", `_Static_assert(__builtin_add_overflow_p(100, 100, (char)0), "");`,
		`_Static_assert(!__builtin_add_overflow_p(100, 100, (char)0), "");`},
	{"enum", `enum e : char { A = -1 }; _Static_assert(A < 0, "");`, `enum e : char { A = 200 }; _Static_assert(A == 200, "");`},
	{"mode", `typedef char h __attribute__((mode(HI))); _Static_assert((h)-1 < 0, "");`,
		`typedef char h __attribute__((mode(HI))); _Static_assert((h)-1 > 0, "");`},
	{"bit-field", `struct s { char c : 3; }; constexpr struct s s = { -1 }; _Static_assert(s.c == -1, "");`,
		`struct s { char c : 3; }; constexpr struct s s = { 7 }; _Static_assert(s.c == 7, "");`},
}

const (
	charVector  = "typedef char v __attribute__((vector_size(8)));\nint main(void) { v a = { -1, 2 }; return a[0] + a[1] + 1; }\n"
	charComplex = "int main(void) { __complex__ char c = -1; __complex__ int i = c; return __real__ i + 2; }\n"

	// What stands behind the list is not the list's.
	behindList = `
#include <stdarg.h>
struct hold { long before; va_list l; long after, more; };
int copy(int n, ...) {
	va_list l;
	struct hold h;
	h.before = 1; h.after = 20; h.more = 300;
	va_start(l, n);
	va_copy(h.l, l);
	return va_arg(h.l, int) * 1000 + h.before + h.after + h.more;
}
int main(void) { return copy(0, 4); }
`

	swapSource = `
__int128 q; long l; int i;
int one(void) { return __sync_bool_compare_and_swap(&q, 1, 2); }
__int128 two(void) { return __sync_val_compare_and_swap_16(&q, 1, 2); }
__int128 three(void) { return __sync_nand_and_fetch(&q, 1); }
void four(void) { __sync_lock_release(&q); }
#pragma GCC push_options
#pragma GCC target("turbo")
int five(void) { return __sync_bool_compare_and_swap(&q, 1, 2); }
#pragma GCC pop_options
__attribute__((target("turbo"))) int six(void) { return __sync_bool_compare_and_swap(&q, 1, 2); }
__attribute__((target("no-turbo"))) int seven(void) { return __sync_bool_compare_and_swap(&q, 1, 2); }
long eight(void) { return __sync_val_compare_and_swap(&l, 1, 2); }
int nine(void) { return __sync_val_compare_and_swap(&i, 1, 2); }
_Static_assert(!__atomic_always_lock_free(16, 0) && __atomic_always_lock_free(4, 0), "");
`
	swap16    = "defined __GCC_HAVE_SYNC_COMPARE_AND_SWAP_16"
	lockMacro = "#if __GCC_ATOMIC_INT_LOCK_FREE != 2 || __GCC_ATOMIC_CHAR_LOCK_FREE != 2 || !defined __GCC_HAVE_SYNC_COMPARE_AND_SWAP_4 || "
	endMacro  = "\n#error macros\n#endif\nint x;\n"
)

// functionSwaps compares what the functions of swapSource are compiled to.
func (b *probeBench) functionSwaps(want map[string]string, args ...string) error {
	irp, err := b.compiles(swapSource, args...)
	if err != nil {
		return err
	}
	for name, ops := range want {
		got, err := swaps(irp, name)
		if err == nil {
			err = expect(name, got, ops)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// sysroot writes what is taken for an installed library.
func (b *probeBench) sysroot(name, marker string) string {
	dir := b.path(name)
	for file, text := range map[string]string{"lib/libc.a": "!<arch>\n", "include/stdio.h": "", muslsrc.SysrootMarker: marker} {
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	return dir
}

// musl runs f after what -musl does for a command.
func musl(f func(musl muslAdditions) error, args ...string) error {
	opts, err := parseArgs(append([]string{"--target=probe", "-musl", "x.c"}, args...))
	if err != nil {
		return err
	}
	add, err := opts.useSysroot()
	if err != nil {
		return err
	}
	return f(add)
}

// fails is nil if err is an error with the text want.
func fails(err error, want string) error {
	if err == nil || !strings.Contains(err.Error(), want) {
		return fmt.Errorf("%v, want %q", err, want)
	}
	return nil
}

var probeFront2Cases = []probeCase{
	{"plain char in constants", func(b *probeBench) error {
		return asChar(func(signed bool) error {
			for _, c := range charPrograms {
				right, wrong := c.signed, c.unsigned
				if !signed {
					right, wrong = wrong, right
				}
				if err := b.compile(right, "-std=c2x"); err != nil {
					return fmt.Errorf("%s: %w", c.name, err)
				}
				if b.compile(wrong, "-std=c2x") == nil {
					return fmt.Errorf("%s: %s is accepted", c.name, wrong)
				}
			}
			return nil
		})
	}},
	{"vector of plain char", func(b *probeBench) error {
		return asChar(func(signed bool) error {
			if signed {
				return b.runs(charVector, 2)
			}
			return b.runs(charVector, 258)
		})
	}},
	{"complex plain char", func(b *probeBench) error {
		return asChar(func(signed bool) error {
			if signed {
				return b.runs(charComplex, 1)
			}
			return b.runs(charComplex, 257)
		})
	}},
	{"quotient of complex plain char", func(b *probeBench) error {
		const src = "#define C(r, i) ((__complex__ char)((r) + (i) * 1i))\n__complex__ char q = C(9, 6) / C(-3, 1);\n"
		return asChar(func(signed bool) error {
			irp, err := b.compiles(src)
			if err != nil {
				return err
			}
			want := "[253 254]" // as gcc has it with -fsigned-char, and with -funsigned-char
			if !signed {
				want = "[0 0]"
			}
			return expect("the quotient", fmt.Sprint(irp.Globals[0].InitData), want)
		})
	}},
	{"what is behind a va_list", func(b *probeBench) error {
		return forms(func(string, int64) error { return b.runs(behindList, 4321) })
	}},
	{"frame record of an instrumented function", func(b *probeBench) error {
		return another(func(t *target) { t.front = otherRecord{frontForm{resultSize: 4}} }, func() error {
			irp, err := b.compiles("int f(void) { return 1; }\n", "-finstrument-functions")
			if err != nil {
				return err
			}
			var at []int
			for _, q := range irp.Funcs[0].Quads {
				if q.Op == IRFieldLoad {
					at = append(at, q.Src2.IVal)
				}
			}
			if !slices.Equal(at, []int{-8, -8}) {
				return fmt.Errorf("the hooks get the words at %v", at)
			}
			return nil
		})
	}},
	{"suffixes of the types that there are", func(b *probeBench) error {
		const of16, of16b = "double x = 1.0f16;", "double x = 1.0bf16;"
		return all(
			func() error { return b.refuses(of16, "invalid suffix \"f16\"") },
			func() error { return b.refuses(of16b, "invalid suffix \"bf16\"") },
			func() error {
				return another(otherFacts, func() error {
					return all(func() error { return b.compile(of16) }, func() error { return b.refuses(of16b, "invalid suffix \"bf16\"") })
				})
			})
	}},
	{"suffixes of the target", func(b *probeBench) error {
		const src = "_Static_assert(sizeof 1.5%[1]s == %[2]d && 0.1%[1]s != 0.1 && 1.5%[1]s == 1.5, \"\");\n"
		return all(
			func() error { return b.refuses("double x = 1.5q;", "the suffix \"q\"") },
			func() error { return b.refuses("double x = 1.5w;", "unsupported non-standard suffix") },
			func() error {
				return another(func(t *target) { t.facts.suffixes = map[string]TypeKind{"q": TypeQuad, "w": TypeFloat} }, func() error {
					return all(
						func() error { return b.compile(fmt.Sprintf(src, "q", 16)) },
						func() error { return b.compile(fmt.Sprintf(src, "Q", 16)) },
						func() error { return b.compile(fmt.Sprintf(src, "w", 4)) },
						func() error { return b.refuses("double x = 1.5qq;", "invalid suffix \"qq\"") },
						func() error { return b.refuses("double x = 1.5df;", "the suffix \"df\"") })
				})
			},
			func() error { return b.refuses("double x = 1.5q;", "the suffix \"q\"") })
	}},
	{"modes of vectors", func(b *probeBench) error {
		const src = "typedef float v __attribute__((mode(%s))); _Static_assert(sizeof(v) == %d, \"\");\n"
		return all(
			func() error { return b.compile(fmt.Sprintf(src, "V8SF", 32)) },
			func() error { return b.refuses(fmt.Sprintf(src, "V4SF", 16), "unable to emulate 'V4SF'") },
			func() error { return b.refuses(fmt.Sprintf(src, "V2SF", 8), "unable to emulate 'V2SF'") })
	}},
	{"macros of atomics", func(b *probeBench) error {
		const pragma = "#pragma GCC target(\"%s\")\n"
		return all(
			func() error { return b.compile(lockMacro + swap16 + endMacro) },
			func() error { return b.compile(lockMacro+"!"+swap16+endMacro, "-mturbo") },
			// As in gcc, they are the command's.
			func() error { return b.compile(fmt.Sprintf(pragma, "turbo") + lockMacro + swap16 + endMacro) },
			func() error {
				return b.compile(fmt.Sprintf(pragma, "no-turbo")+lockMacro+"!"+swap16+endMacro, "-mturbo")
			},
			func() error {
				return another(func(t *target) { t.front = fewFront{} }, func() error {
					return b.compile("#if __GCC_ATOMIC_LONG_LOCK_FREE != 1 || __GCC_ATOMIC_POINTER_LOCK_FREE != 1 || __GCC_ATOMIC_INT_LOCK_FREE != 2 || defined __GCC_HAVE_SYNC_COMPARE_AND_SWAP_8" + endMacro +
						"_Static_assert(!__atomic_always_lock_free(8, 0) && __atomic_always_lock_free(4, 0), \"\");\n")
				})
			})
	}},
	{"compare-and-swap of 16 bytes", func(b *probeBench) error {
		return all(
			func() error {
				return b.functionSwaps(map[string]string{
					"one": "__sync_bool_compare_and_swap_16/3", "two": "__sync_val_compare_and_swap_16/3",
					"three": "__sync_nand_and_fetch_16/2", "four": "__sync_lock_release_16/1",
					"five": "swap", "six": "swap", "seven": "__sync_bool_compare_and_swap_16/3", "eight": "swap", "nine": "swap",
				})
			},
			func() error {
				return b.functionSwaps(map[string]string{"one": "swap", "two": "swap", "three": "swap", "four": "swap", "five": "swap",
					"six": "swap", "seven": "__sync_bool_compare_and_swap_16/3", "eight": "swap"}, "-mturbo")
			},
			func() error {
				return another(func(t *target) { t.front = fewFront{} }, func() error {
					irp, err := b.compiles("long l; int i;\nlong f(void) { return __sync_fetch_and_add(&l, 1); }\nlong g(void) { return __sync_val_compare_and_swap(&i, 1, 2); }\n")
					if err != nil {
						return err
					}
					f, _ := swaps(irp, "f")
					g, _ := swaps(irp, "g")
					return expect("on 8 and 4 bytes", f+", "+g, "__sync_fetch_and_add_8/2, swap")
				})
			},
			func() error {
				return another(func(t *target) { t.front = fewFront{} }, func() error {
					return b.refuses("long l; long f(void) { return __atomic_load_n(&l, 5); }", "1, 2 and 4 bytes are done inline")
				})
			})
	}},
	{"attribute of the target", func(b *probeBench) error {
		const lost = "attribute 'probe_bank' is not supported here"
		with := func(on attrSites, f func() error) error {
			return another(func(t *target) { t.front = bankFront{on: on} }, f)
		}
		const functions = `
__attribute__((probe_bank(1))) int f(void);
int g(void) __attribute__((__probe_bank__(2, x)));
[[gnu::probe_bank(3)]] int h(void) { return 1; }
int f(void) { return g(); }
int f(void) __attribute__((probe_bank(1), noinline));
int k(void) __attribute__((copy(f)));
int k(void) { return 2; }
int n(void) { return 3; }
int m(void) { extern int g2(void) __attribute__((probe_bank(4))); return g2(); }
_Static_assert(__has_attribute(probe_bank), "");
`
		const types = `
struct a { int x; } __attribute__((probe_bank(1)));
struct __attribute__((probe_bank(2), packed)) b { char c; int x; };
union [[gnu::probe_bank(3)]] c { int x; };
struct d { int x; };
typedef struct { int x; } __attribute__((probe_bank(4, 5))) e;
struct a va; struct b vb; union c vc; struct d vd; e ve;
`
		return all(
			func() error {
				return with(attrOnFunc, func() error {
					irp, err := b.compiles(functions, "-std=gnu2x")
					if err != nil {
						return err
					}
					for name, want := range map[string]string{"f": "[{probe_bank 1}]", "g": "[{probe_bank 2, x}]", "h": "[{probe_bank 3}]",
						"k": "[{probe_bank 1}]", "n": "[]", "g2": "[{probe_bank 4}]"} {
						got := []ownAttr{}
						if s := irp.SymAttrs[name]; s != nil && s.Own != nil {
							got = s.Own
						}
						if err := expect(name, fmt.Sprint(got), want); err != nil {
							return err
						}
					}
					return nil
				})
			},
			func() error {
				return with(attrOnStruct, func() error {
					irp, err := b.compiles(types, "-std=gnu2x")
					if err != nil {
						return err
					}
					for i, want := range []string{"[{probe_bank 1}] 4", "[{probe_bank 2}] 5", "[{probe_bank 3}] 4", "[] 4", "[{probe_bank 4, 5}] 4"} {
						sd := irp.StructDefs[irp.Globals[i].StructTag]
						if sd == nil {
							return fmt.Errorf("%s has no type", irp.Globals[i].Name)
						}
						if err := expect(irp.Globals[i].Name, fmt.Sprintf("%v %d", sd.Own, sd.mustSize()), want); err != nil {
							return err
						}
					}
					return nil
				})
			},
			// Where it has no meaning, it is an error.
			func() error {
				return with(attrOnFunc|attrOnStruct, func() error {
					for _, src := range []string{
						"int x __attribute__((probe_bank(1)));", "[[gnu::probe_bank(1)]] int x;", "int x [[gnu::probe_bank(1)]];",
						"int f(int x __attribute__((probe_bank(1))));", "int f(int x [[gnu::probe_bank(1)]]);",
						"struct s { int x __attribute__((probe_bank(1))); };", "struct s { int x; __attribute__((probe_bank(1))) int y; };",
						"typedef int t __attribute__((probe_bank(1)));", "typedef struct { int x; } t __attribute__((probe_bank(1)));",
						"int (*p)(void) __attribute__((probe_bank(1)));", "int * __attribute__((probe_bank(1))) *p;",
						"int [[gnu::probe_bank(1)]] x;", "int * [[gnu::probe_bank(1)]] p;", "int a[2] [[gnu::probe_bank(1)]];",
						"int f(void) [[gnu::probe_bank(1)]];",
						"enum __attribute__((probe_bank(1))) e { A };", "enum e { A } __attribute__((probe_bank(1)));", "enum [[gnu::probe_bank(1)]] e { A };",
						"enum e { A __attribute__((probe_bank(1))) };", "enum e { A [[gnu::probe_bank(1)]] };",
						"struct [[gnu::probe_bank(1)]] s;", "__attribute__((probe_bank(1))) struct s { int x; };",
						"int f(void) { int x __attribute__((probe_bank(1))) = 1; return x; }",
						"int f(void) { l: __attribute__((probe_bank(1))); return 1; }", "int f(void) { [[gnu::probe_bank(1)]] return 1; }",
						"int f(void) { return sizeof(int __attribute__((probe_bank(1)))); }", "int f(void) { return (int __attribute__((probe_bank(1))))1; }",
					} {
						if err := b.refuses(src, lost, "-std=gnu2x"); err != nil {
							return err
						}
					}
					return nil
				})
			},
			func() error {
				return with(attrOnFunc, func() error { return b.refuses("struct s { int x; } __attribute__((probe_bank(1)));", lost) })
			},
			func() error {
				return with(attrOnStruct, func() error { return b.refuses("__attribute__((probe_bank(1))) int f(void);", lost) })
			},
			func() error {
				return with(attrOnFunc, func() error { return b.refuses("__attribute__((probe_bank(9))) int f(void);", "there is no bank 9") })
			},
			func() error {
				return with(attrOnFunc, func() error {
					return b.refuses("__attribute__((probe_bank)) int f(void);", "wrong number of arguments")
				})
			},
			func() error {
				return b.refuses("__attribute__((probe_bank(1))) int f(void);", "attribute 'probe_bank' is not supported, and")
			},
			func() error { return b.compile("_Static_assert(!__has_attribute(probe_bank), \"\");\n") })
	}},
	{"sysroot of the target", func(b *probeBench) error {
		b.Setenv(sysrootEnv, "")
		own, other, none := b.sysroot("own", "x\nmachine: probe\n"), b.sysroot("other", "x\nmachine: x86_64\n"), b.sysroot("none", "x\n")
		nothing := func(muslAdditions) error { return nil }
		return all(
			func() error {
				return musl(func(add muslAdditions) error { return expect("libc.a", add.libc, filepath.Join(own, "lib/libc.a")) }, "--sysroot", own)
			},
			func() error { return fails(musl(nothing, "--sysroot", other), "(of --sysroot), which is for x86_64") },
			func() error {
				return fails(musl(nothing, "--sysroot", none), "(of --sysroot), which is for a machine that it does not name")
			},
			func() error {
				b.Setenv(sysrootEnv, other)
				defer b.Setenv(sysrootEnv, "")
				return fails(musl(nothing), "(of $GASTON_SYSROOT), which is for x86_64")
			},
			func() error { return fails(musl(nothing), "-install build/musl-sysroot-probe'") },
			func() error {
				return another(func(t *target) { t.front = noLibc{} }, func() error {
					return fails(musl(nothing, "--sysroot", own), "gaston has no musl for the target probe")
				})
			})
	}},
	{"long double of -musl", func(b *probeBench) error {
		of := func(quad bool, digits int) error {
			return another(func(t *target) { t.facts.quad = quad }, func() error {
				return musl(func(muslAdditions) error {
					text, err := newPreprocessorStdInc(nil, nil, false).Preprocess(fmt.Sprintf("_Static_assert(__LDBL_MANT_DIG__ == %d, \"\");\n_Static_assert((0.1L == 0.1) == (__LDBL_MANT_DIG__ == 53), \"\");\n", digits), "x.c")
					if err == nil {
						_, err = probeIR(text, "x.c")
					}
					return err
				}, "-nostdlib")
			})
		}
		return all(func() error { return of(false, 53) }, func() error { return of(true, 113) })
	}},
	{"many registers that a function preserves", func(b *probeBench) error {
		return another(func(t *target) { t.asm = manyRegisters{} }, func() error {
			irp, err := b.compiles("void *buf[5];\nint f(void) { return __builtin_setjmp(buf); }\n")
			if err != nil {
				return err
			}
			for _, l := range irp.Funcs[0].Locals {
				if l.Name == setjmpRegs {
					return expect("bytes for them", fmt.Sprint(l.Size), "240")
				}
			}
			return fmt.Errorf("there is no room for them")
		})
	}},
}

// TestProbeFront2 runs the cases above. None waits for anything.
func TestProbeFront2(t *testing.T) {
	for _, c := range probeFront2Cases {
		t.Run(c.name, func(t *testing.T) {
			var err error
			var saved []func()
			keep(&saved, &cStd) // options change these, and withProbe leaves them
			keep(&saved, &instrument)
			withProbe(func() { err = c.run(&probeBench{t, t.TempDir()}) })
			for _, restore := range saved {
				restore()
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
}
