package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func names(ps []pkg) string {
	var s []string
	for _, p := range ps {
		s = append(s, p.name)
	}
	return strings.Join(s, " ")
}

func TestStartOrder(t *testing.T) {
	if err := checkNeeds(packages); err != nil {
		t.Error(err)
	}
	for _, name := range slowest {
		if !slices.ContainsFunc(packages, func(p pkg) bool { return p.name == name }) {
			t.Errorf("slowest: %s is not a package", name)
		}
	}
	selected := []pkg{{name: "a"}, {name: "zlib"}, {name: "tar"}, {name: "b", needs: []string{"zlib"}}, {name: "openssl"}}
	var order []pkg
	for _, i := range startOrder(selected) {
		order = append(order, selected[i])
	}
	if got := names(order); got != "zlib openssl tar a b" {
		t.Errorf("started: %s", got)
	}
	// What a chain waits for comes first, the start of the longest at the head.
	selected = []pkg{{name: "a"}, {name: "zlib"}, {name: "m4"}, {name: "b", needs: []string{"zlib"}},
		{name: "gmp", needs: []string{"m4"}}, {name: "make", needs: []string{"m4", "gmp"}}, {name: "perl"}}
	order = nil
	for _, i := range startOrder(selected) {
		order = append(order, selected[i])
	}
	if got := names(order); got != "m4 gmp zlib perl make a b" {
		t.Errorf("started: %s", got)
	}
}

// However many shards there are, the packages are reported in their order, no
// more than that many are built at a time, and none before the one it needs.
func TestInShards(t *testing.T) {
	selected := []pkg{{name: "zlib"}, {name: "a", needs: []string{"zlib"}}, {name: "b"}, {name: "openssl"}, {name: "c", needs: []string{"zlib"}}, {name: "d"}}
	for _, n := range []int{1, 2, 3, 20} {
		var running, most atomic.Int32
		var zlib atomic.Bool
		var got []pkg
		inShards(selected, n, func(p pkg) string {
			now := running.Add(1)
			defer running.Add(-1)
			for old := most.Load(); now > old && !most.CompareAndSwap(old, now); old = most.Load() {
			}
			if p.needs != nil && !zlib.Load() {
				t.Errorf("%d shards: %s before zlib", n, p.name)
			}
			// The first in the list is the last to finish of those it starts with.
			time.Sleep(map[bool]time.Duration{true: 20, false: 5}[p.name == "zlib"] * time.Millisecond)
			if p.name == "zlib" {
				zlib.Store(true)
			}
			return p.name + "!"
		}, func(p pkg, r string) {
			if r != p.name+"!" {
				t.Errorf("%d shards: %s was given the result %s", n, p.name, r)
			}
			got = append(got, p)
		})
		if names(got) != names(selected) {
			t.Errorf("%d shards: reported %s", n, names(got))
		}
		if m := int(most.Load()); m > n || n > 1 && m < 2 {
			t.Errorf("%d shards: %d packages at a time", n, m)
		}
	}
}

// A chain of needs is built in its order, and does not keep a shard from what
// waits for nothing.
func TestInShardsChain(t *testing.T) {
	selected := []pkg{{name: "a"}, {name: "b", needs: []string{"a"}}, {name: "c", needs: []string{"b"}}, {name: "x"}, {name: "y"}}
	x := make(chan bool)
	var built [3]atomic.Bool
	inShards(selected, 2, func(p pkg) bool {
		switch i := strings.Index("abc", p.name); {
		case p.name == "x":
			<-x // ends after the chain and y
		case p.name == "y":
			close(x)
		case i > 0 && !built[i-1].Load():
			t.Errorf("%s was built too early", p.name)
		default:
			time.Sleep(5 * time.Millisecond)
			built[i].Store(true)
		}
		return true
	}, func(pkg, bool) {})
}

// Two real builds side by side do not see each other's files or output, and
// an interrupted run leaves no process.
func TestShardsBuild(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "f"), []byte("f\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	newConfig := func(ctx context.Context) *config {
		cfg := &config{ctx: ctx, root: t.TempDir(), dir: t.TempDir(), timeout: time.Minute, jobs: 1}
		if err := os.MkdirAll(filepath.Join(cfg.dir, "log"), 0o755); err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	script := `echo $1 >> f; sleep 0.1; test "$(cat f)" = "f
$1" && echo "PASS: $1"`
	var selected []pkg
	for _, name := range []string{"a", "b", "c", "d"} {
		selected = append(selected, pkg{name: name, steps: []step{{name: "test", argv: []string{"sh", "-c", script, "sh", name}}}})
	}
	var outputs []string
	for _, n := range []int{1, 4} {
		cfg := newConfig(context.Background())
		var all []result
		inShards(selected, n, func(p pkg) []result { return cfg.build(src, p) },
			func(_ pkg, rs []result) { all = append(all, rs...) })
		outputs = append(outputs, format(all, nil))
	}
	if outputs[0] != outputs[1] || strings.Count(outputs[0], pass) != 8 {
		t.Errorf("one after the other:\n%sside by side:\n%s", outputs[0], outputs[1])
	}

	ctx, cancel := context.WithCancel(context.Background())
	cfg := newConfig(ctx)
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	slow := pkg{name: "slow", steps: []step{{name: "test", argv: []string{"sh", "-c", "sleep 30 & sleep 30"}}}}
	cfg.build(src, slow)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("an interrupted build took %s", d)
	}
}
