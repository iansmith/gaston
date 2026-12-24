package main

import (
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var helpParam = regexp.MustCompile(`(?m)^  --param=([A-Za-z0-9_-]+)=`)

// gcc13 skips the test where the host's gcc is not the one the list is from.
func gcc13(t *testing.T) {
	t.Helper()
	requireInterop(t)
	if out, err := exec.Command("gcc", "-dumpversion").Output(); err != nil || strings.TrimSpace(string(out)) != "13" {
		t.Skipf("gcc 13 is not the host's gcc (%s)", strings.TrimSpace(string(out)))
	}
}

func TestParamNames(t *testing.T) {
	gcc13(t)
	out, err := exec.Command("gcc", "--help=params").Output()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range helpParam.FindAllStringSubmatch(string(out), -1) {
		names = append(names, m[1])
	}
	if !slices.Equal(names, strings.Fields(gccParamNames)) {
		t.Errorf("testdata/gccparams/names.txt is not what gcc --help=params lists (%d and %d names)",
			len(strings.Fields(gccParamNames)), len(names))
	}
}

func TestDriverParam(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int main(void) { return 0; }\n"})

	// Every name, in both spellings.
	var args []string
	for i, name := range strings.Fields(gccParamNames) {
		if i%2 == 0 {
			args = append(args, "--param="+name+"=1")
		} else {
			args = append(args, "--param", name+"=1")
		}
	}
	if got := runIn(t, dir, bin, append(args, "-c", "a.c")...); got.status != 0 || got.stderr != "" {
		t.Errorf("status %d: %s", got.status, got.stderr)
	}

	plain := strings.NewReplacer("‘", "'", "’", "'")
	for _, tt := range []struct{ args, message string }{
		{"--param nosuch=1", "unrecognized command-line option '--param=nosuch=1'"},
		{"--param=nosuch=1", "unrecognized command-line option '--param=nosuch=1'"},
		{"--param=nosuch", "unrecognized command-line option '--param=nosuch'"},
		{"--param=ssp-buffer-size", "unrecognized command-line option '--param=ssp-buffer-size'"},
		{"--param=ssp-buffer-size=", "missing argument to '--param=ssp-buffer-size='"},
		{"--param=", "unrecognized command-line option '--param='"},
	} {
		args := append(strings.Fields(tt.args), "-c", "a.c")
		if got := runIn(t, dir, bin, args...); got.status == 0 || !strings.Contains(got.stderr, tt.message) {
			t.Errorf("%s: status %d, %q, want %q", tt.args, got.status, got.stderr, tt.message)
		}
		t.Run("gcc "+tt.args, func(t *testing.T) {
			gcc13(t)
			if got := runIn(t, dir, "gcc", args...); got.status == 0 || !strings.Contains(plain.Replace(got.stderr), tt.message) {
				t.Errorf("status %d, %q, want %q", got.status, got.stderr, tt.message)
			}
		})
	}
	if got := runIn(t, dir, bin, "-c", "a.c", "--param"); got.status == 0 || !strings.Contains(got.stderr, "missing argument to '--param'") {
		t.Errorf("--param at the end: status %d, %q", got.status, got.stderr)
	}
}
