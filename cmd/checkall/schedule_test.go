package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// simulate runs a plan with stages that take their minutes, and returns when
// each starts and how many jobs run at most.
func simulate(t *testing.T, stages []stage, total int) (starts map[string]int, minutes, most int) {
	t.Helper()
	started, done, ends := make([]bool, len(stages)), make([]bool, len(stages)), make([]int, len(stages))
	starts = map[string]int{}
	for i, s := range stages {
		started[i], done[i] = s.skipped, s.skipped
	}
	for now := 0; slices.Contains(done, false); now++ {
		for i := range stages {
			if started[i] && !done[i] && ends[i] <= now {
				done[i], minutes = true, now
			}
		}
		for i := startable(stages, started, done, total); i >= 0; i = startable(stages, started, done, total) {
			started[i], ends[i], starts[stages[i].name] = true, now+max(stages[i].minutes, 1), now
		}
		used := 0
		for i, s := range stages {
			if started[i] && !done[i] {
				used += s.weight()
			}
		}
		if most = max(most, used); now > 1000 {
			t.Fatal("the plan does not end")
		}
	}
	return starts, minutes, most
}

func TestSchedule(t *testing.T) {
	stages, err := plan(options{jobs: 4, total: 12, install: true, buildsys: true, hybridLD: true, randprog: "1-9"})
	if err != nil {
		t.Fatal(err)
	}
	at, minutes, most := simulate(t, stages, 12)
	if most != 12 {
		t.Errorf("%d jobs at most, want 12", most)
	}
	_, serial, _ := simulate(t, stages, 1)
	if minutes*2 > serial+1 {
		t.Errorf("%d minutes side by side, %d one after the other", minutes, serial)
	}
	// Those that write what the others read, and then the one that would be
	// left over.
	if at["generate"] >= at["vet"] || at["vet"] >= at["archive"] || at["archive"] >= at["buildsys"] {
		t.Errorf("the first stages: %v", at)
	}
	for _, s := range stages {
		if s.name != "generate" && s.name != "vet" && s.name != "archive" && at[s.name] < at["buildsys"] {
			t.Errorf("%s starts before the longest stage: %v", s.name, at)
		}
	}
	for _, two := range [][2]string{{"archive", "test"}, {"muslbuild", "constructs"}, {"libctest-hybrid-ld", "libctest-hybrid"}} {
		if at[two[0]] >= at[two[1]] {
			t.Errorf("%s does not wait for %s: %v", two[1], two[0], at)
		}
	}

	// One job in all is the order of the plan.
	at, _, _ = simulate(t, stages, 1)
	last := -1
	for _, s := range stages {
		if at[s.name] <= last {
			t.Errorf("-total 1: %s starts at %d, the one before it at %d", s.name, at[s.name], last)
		}
		last = at[s.name]
	}
	// Without the stage it waits for, a stage runs.
	if stages, err = plan(options{jobs: 4, total: 12, only: "constructs,libctest-hybrid"}); err != nil {
		t.Fatal(err)
	}
	if at, _, _ = simulate(t, stages, 12); at["constructs"] != 0 || at["libctest-hybrid"] != 0 {
		t.Errorf("-only: %v", at)
	}
	if err := checkOrder([]stage{{name: "a", after: []string{"b"}}, {name: "b"}}); err == nil {
		t.Error("no error for a stage that waits for a later one")
	}
}

func TestBuildsysShards(t *testing.T) {
	for total, want := range map[int]string{1: "-shards 1 ", 6: "-shards 1 ", 12: "-shards 4 "} {
		stages, err := plan(options{jobs: 4, total: total, buildsys: true})
		if err != nil {
			t.Fatal(err)
		}
		s := stages[len(stages)-1]
		if got := strings.Join(s.commands[0], " "); s.name != "buildsys" || !strings.Contains(got, want) {
			t.Errorf("-total %d: %s, want %s", total, got, want)
		}
	}
}

// A run side by side reports what one after the other does, in the same order.
func TestRunSideBySide(t *testing.T) {
	report := func(total int, bad string) (string, int) {
		root := gitRepo(t)
		var mu sync.Mutex
		running, most := 0, 0
		do := func(_ context.Context, dir string, argv []string, w io.Writer) error {
			mu.Lock()
			running++
			most = max(most, running)
			mu.Unlock()
			var n int
			fmt.Sscan(argv[1], &n)
			time.Sleep(time.Duration(n) * 10 * time.Millisecond)
			mu.Lock()
			running--
			mu.Unlock()
			if argv[0] == bad {
				fmt.Fprintf(w, "# %s\n", bad)
				return errors.New("exit status 1")
			}
			return nil
		}
		var stages []stage
		for i, name := range []string{"first", "a", "b", "c", "d"} {
			stages = append(stages, stage{name: name, commands: [][]string{{name, fmt.Sprint(9 - 2*i)}}, timeout: time.Minute,
				judge: judgeExit("fine"), jobs: 2, minutes: i, alone: i == 0, fatal: i == 0, skipped: name == "c"})
		}
		var out strings.Builder
		ok, err := run(context.Background(), &out, root, stages, total, do)
		if err != nil || ok != (bad == "") {
			t.Fatalf("run: ok=%v %v\n%s", ok, err, out.String())
		}
		text := strings.ReplaceAll(out.String(), root, "ROOT")
		return regexp.MustCompile(`\(\d+s\)`).ReplaceAllString(text, "(s)"), most
	}
	for _, bad := range []string{"", "b", "first"} {
		serial, one := report(1, bad)
		wide, many := report(4, bad)
		if serial != wide {
			t.Errorf("with %q failing, one after the other:\n%sside by side:\n%s", bad, serial, wide)
		}
		if one != 1 || many != 2 && bad != "first" {
			t.Errorf("with %q failing: %d and %d stages at a time", bad, one, many)
		}
	}
}

// An interrupt ends every stage that runs.
func TestRunInterrupted(t *testing.T) {
	root := gitRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	var stages []stage
	for _, name := range []string{"a", "b"} {
		stages = append(stages, stage{name: name, commands: [][]string{{"sh", "-c", "sleep 30 & sleep 30"}},
			timeout: time.Minute, judge: judgeExit("fine")})
	}
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	ok, err := run(ctx, io.Discard, root, stages, 2, execCommand)
	if ok || err == nil || err.Error() != "interrupted" {
		t.Errorf("ok=%v %v", ok, err)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("took %s: a process group was not killed", d)
	}
}
