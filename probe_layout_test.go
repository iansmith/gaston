package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Give each part of the frame a different size. An instruction encoder
// shouldn't be needed to check a caller's and a callee's view of it.
func TestProbeLayout(t *testing.T) {
	withProbe(func() {
		p := *probeTarget
		p.stack = stackLayout{record: 32, align: 32, slot: 16, vectorSave: 48, generalSave: 40}
		tgt = &p
		outer := &IRFunc{Name: "outer", Params: []string{"x"}, ParamType: []TypeKind{TypeInt}, IsVariadic: true,
			Locals: []IRLocal{{Name: "a", Size: 17, Align: 64, Inline: true}}}
		mid := &IRFunc{Name: "mid", Params: []string{"y", nestChain}, ParamType: []TypeKind{TypeInt, TypePtr}}
		inner := &IRFunc{Name: "inner", Params: []string{nestChain}, ParamType: []TypeKind{TypePtr}}
		outer.nest = &nestInfo{fn: outer}
		mid.nest = &nestInfo{fn: mid, parent: outer.nest}
		inner.nest = &nestInfo{fn: inner, parent: mid.nest, outer: map[string]*nestInfo{"done": outer.nest}}
		g := functionLayout{fn: inner, fr: buildFrame(inner), globalKind: map[string]TypeKind{"z": TypeChar}}
		f := g.frameOf(outer.nest)
		if f.entrySP != 48 || f.offsets["a"] != 64 || f.align != 64 || f.vrSave != 96 || f.grSave != 144 || f.frameSize != 192 {
			t.Errorf("outer frame: %+v", f)
		}
		var chain []int
		g.walkChain(outer.nest, func(off int) { chain = append(chain, off) })
		if !slices.Equal(chain, []int{32, 48}) || g.frameOf(outer.nest) != f {
			t.Errorf("static links %v or outer frame was rebuilt", chain)
		}
		for _, c := range []struct {
			a    IRAddr
			want location
		}{
			{IRAddr{Kind: AddrLocal, Name: "x"}, location{outer: outer.nest, offset: 32, kind: TypeInt}},
			{IRAddr{Kind: AddrLocal, Name: nestChain}, location{offset: 32, kind: TypePtr}},
			{IRAddr{Kind: AddrGlobal, Name: "z"}, location{kind: TypeChar}},
		} {
			if got := g.locate(c.a, TypeLong); got != c.want {
				t.Errorf("%s: got %+v, want %+v", c.a.Name, got, c.want)
			}
		}
		if !g.inlineAggregate(IRAddr{Kind: AddrLocal, Name: "a"}) || g.inlineAggregate(IRAddr{Kind: AddrGlobal, Name: "z"}) ||
			g.labelOf("user_done") != codeLabel("outer", "user_done") {
			t.Error("wrong enclosing aggregate or label")
		}
	})
}

type retryEmitter struct {
	attempts  []bool
	fail      bool
	finishErr error
}

func (g *retryEmitter) emitFunction(fn *IRFunc, label string, align int, far bool) (bool, error) {
	if label != funcLabel(fn.Name) || align != fn.Align {
		return false, errors.New("wrong label or alignment")
	}
	g.attempts = append(g.attempts, far)
	return !far || g.fail, nil
}
func (g *retryEmitter) finishSection() (*codeResult, error) { return &codeResult{}, g.finishErr }

func TestProbeSectionRetry(t *testing.T) {
	withProbe(func() {
		in := codeInput{funcs: []*IRFunc{{Name: "one", Align: 32, SectionName: "cold"}, {Name: "two", Align: 2, SectionName: "cold"}}}
		g := &retryEmitter{}
		res, err := in.generate(g)
		if err != nil || res.align != 32 || !slices.Equal(g.attempts, []bool{false, true, false, true}) {
			t.Fatalf("result %+v, attempts %v, error %v", res, g.attempts, err)
		}
		g = &retryEmitter{fail: true}
		if _, err := in.generate(g); err == nil || !strings.Contains(err.Error(), "function 'one': branch out of range") || len(g.attempts) != 2 {
			t.Errorf("failed retry: %v, %v", g.attempts, err)
		}
		g = &retryEmitter{finishErr: errors.New("bad fixup")}
		if _, err := in.generate(g); !errors.Is(err, g.finishErr) || !strings.Contains(err.Error(), `custom section "cold"`) {
			t.Errorf("finish: %v", err)
		}
	})
}

type sharedRoutines struct {
	probeLink
	table []linkRoutine
}

func (r sharedRoutines) routines(routineSet) []linkRoutine { return r.table }

func TestProbeEntrySelection(t *testing.T) {
	withProbe(func() {
		var got routineNeeds
		table := []linkRoutine{{name: muslEntry, flag: "flag", noMain: "skip", fallback: map[string]string{"exit": "skip"},
			start: func(n routineNeeds) (*codeResult, error) { got = n; return &codeResult{}, nil }}}
		p := *probeTarget
		p.link = sharedRoutines{table: table}
		tgt = &p
		needs := routineNeeds{noStart: true, threads: true}
		first := runtimeRoutines(routinesDefault, needs)[0]
		next := runtimeRoutines(routinesDefault, routineNeeds{flag: true})[0]
		if _, err := first.code(); err != nil || got != needs || first.flag != "" || first.fallback["main"] != "skip" || first.fallback["exit"] != "skip" {
			t.Fatalf("first entry %+v, needs %+v, error %v", first, got, err)
		}
		if next.flag != "flag" || next.fallback["main"] != "" || table[0].code != nil {
			t.Error("entry selection modified the target's routine table")
		}
	})
}

func TestProbeHeaderMarkers(t *testing.T) {
	withProbe(func() {
		if got := markerFile("<probeintrin.h>"); got != "<built-in>" {
			t.Errorf("target header: %q", got)
		}
		if got := markerFile("<ordinary.h>"); got != "<ordinary.h>" {
			t.Errorf("ordinary header: %q", got)
		}
	})
}
