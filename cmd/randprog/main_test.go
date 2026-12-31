package main

import (
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The fake compilers make shell scripts for programs. The "source" that the
// fake csmith writes is the seed, which decides what each of them does.
const (
	fakeCsmith = `#!/bin/sh
[ "$2" = 9 ] && { echo "out of memory"; exit 1; }
for last; do :; done
echo "$2" > "$last"
`
	fakeRef = `#!/bin/sh
s=$(cat p.c)
[ "$s" = 8 ] && { echo "p.c:1: warning: w"; echo "p.c:2: error: ref"; exit 1; }
body='echo checksum = 1'
[ "$s" = 2 ] && body='exec sleep 60'
printf '#!/bin/sh\n%s\n' "$body" > ref
chmod +x ref
`
	fakeGaston = `#!/bin/sh
if [ "$1" = -musl ]; then
	[ "$(cat p.o)" = 4 ] && { echo "linker: undefined symbols"; exit 1; }
	case "$(cat p.o)" in
	5) body='echo checksum = 1; exit 3';;
	6) body='echo checksum = 2';;
	7) body='exec sleep 60';;
	10) body='kill -SEGV $$';;
	*) body='echo checksum = 1';;
	esac
	printf '#!/bin/sh\n%s\n' "$body" > gaston
	chmod +x gaston
	exit 0
fi
[ "$(cat p.c)" = 3 ] && { echo "p.c:1: warning: w"; echo "p.c:2: no such thing"; exit 1; }
[ "$(cat p.c)" = 11 ] && [ "$GASTON_FRAMECHECK" = 1 ] && { echo "framecheck: shared"; exit 1; }
cp p.c p.o
`
)

func fakes(t *testing.T) *config {
	t.Helper()
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return &config{
		csmith: write("csmith", fakeCsmith), ref: write("cc", fakeRef), gaston: write("gaston", fakeGaston),
		// Only what is about a limit has a short one: a loaded host must not
		// turn another verdict into a timeout.
		link:    []string{"-musl", "-link", "-o", "gaston", "crt1.o", "p.o", "libmusl.a"},
		compile: time.Minute, refRun: time.Minute, ourRun: time.Minute,
	}
}

func TestClassification(t *testing.T) {
	cfg := fakes(t)
	for seed, want := range map[int]struct{ class, detail string }{
		1:  {same, ""},
		2:  {refTimeout, ""},
		3:  {compileFail, "p.c:2: no such thing"},
		4:  {linkFail, "linker: undefined symbols"},
		5:  {exitDiffers, "gaston: status 3, reference: status 0"},
		6:  {outDiffers, `gaston: "checksum = 2", reference: "checksum = 1"`},
		7:  {exitDiffers, "gaston: timeout, reference: status 0"},
		8:  {refFail, "p.c:2: error: ref"},
		9:  {genFail, "out of memory"},
		10: {exitDiffers, "gaston: signal segmentation fault, reference: status 0"},
		11: {same, ""},
	} {
		// The programs of seeds 2 and 7 never end.
		one := *cfg
		switch seed {
		case 2:
			one.refRun = time.Second
		case 7:
			one.ourRun = time.Second
		}
		v := one.check(t.TempDir(), seed)
		if v.class != want.class || v.detail != want.detail {
			t.Errorf("seed %d: %s %q, want %s %q", seed, v.class, v.detail, want.class, want.detail)
		}
	}
	cfg.framecheck = true
	if v := cfg.check(t.TempDir(), 11); v.class != compileFail {
		t.Errorf("-framecheck: %s %s", v.class, v.detail)
	}
}

func TestSeeds(t *testing.T) {
	cfg := fakes(t)
	// For seed 2, which never ends; seeds 1 and 3 have to finish within it.
	cfg.refRun = 10 * time.Second
	for _, keep := range []bool{false, true} {
		dir := t.TempDir()
		var out strings.Builder
		verdicts, err := cfg.seeds(&out, dir, 1, 3, 2, keep)
		if err != nil {
			t.Fatal(err)
		}
		counts, failed := count(verdicts)
		if got := summary(counts); got != "3 seeds: 1 SAME, 1 REF-TIMEOUT, 1 COMPILE-FAIL" || failed != 1 {
			t.Errorf("%s, %d failed", got, failed)
		}
		if got, want := string(results(verdicts)), "1 SAME\n2 REF-TIMEOUT\n3 COMPILE-FAIL\n"; got != want {
			t.Errorf("results %q, want %q", got, want)
		}
		if !strings.Contains(out.String(), "3 COMPILE-FAIL") || strings.Contains(out.String(), "SAME") {
			t.Errorf("printed %q", out.String())
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		var kept []string
		for _, e := range entries {
			kept = append(kept, e.Name())
		}
		if want := map[bool][]string{true: {"seed-3"}}[keep]; !slices.Equal(kept, want) {
			t.Errorf("keep %v: %v", keep, kept)
		}
	}
}

// With -diff a seed fails the run if it fails and did not in the file: one
// that the file has as a failure may fail in another way, and one that the
// file does not have passed.
func TestWorse(t *testing.T) {
	tracked := []byte("1  SAME\r\n2 REF-TIMEOUT\n3 COMPILE-FAIL\n4 OUTPUT\n5 SAEM\n")
	now := []verdict{{1, outDiffers, ""}, {2, same, ""}, {3, exitDiffers, ""}, {4, same, ""}, {5, linkFail, ""}, {6, refTimeout, ""}}
	var out strings.Builder
	if n := worse(&out, tracked, now); n != 2 || out.String() != "worse: 1: SAME -> OUTPUT\nworse: 5: SAME -> LINK-FAIL\n" {
		t.Errorf("%d worse: %q", n, out.String())
	}
}

func TestParseSeeds(t *testing.T) {
	if a, b, err := parseSeeds("3-7"); a != 3 || b != 7 || err != nil {
		t.Error(a, b, err)
	}
	if a, b, err := parseSeeds("5"); a != 5 || b != 5 || err != nil {
		t.Error(a, b, err)
	}
	for _, s := range []string{"", "7-3", "-1", "a-b", "1-", "0-" + strconv.Itoa(math.MaxInt)} {
		if _, _, err := parseSeeds(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

// Every profile is one csmith accepts: it rejects an option it does not have.
func TestProfiles(t *testing.T) {
	csmith, err := exec.LookPath("csmith")
	if err != nil {
		t.Skip("csmith is not installed")
	}
	for name, p := range profiles {
		dir := t.TempDir()
		args := append([]string{"--seed", "1"}, p.args...)
		if p.probs != "" {
			if err := os.WriteFile(filepath.Join(dir, "probs"), []byte(p.probs), 0o644); err != nil {
				t.Fatal(err)
			}
			args = append(args, "--probability-configuration", "probs")
		}
		if r := run(dir, time.Minute, nil, csmith, append(args, "-o", "p.c")...); r.failed() {
			t.Errorf("%s: %s", name, message(r))
		} else if info, err := os.Stat(filepath.Join(dir, "p.c")); err != nil || info.Size() == 0 {
			t.Errorf("%s: no program: %s", name, r.out)
		}
	}
}

func TestLastSeed(t *testing.T) {
	got, err := fakes(t).seeds(io.Discard, t.TempDir(), math.MaxInt, math.MaxInt, 1, false)
	if err != nil || len(got) != 1 || got[0].seed != math.MaxInt || got[0].class != same {
		t.Fatalf("last seed: %v, %v", got, err)
	}
}
