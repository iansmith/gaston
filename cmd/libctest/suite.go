package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The libc-test build, driven as third-party/musl/reference.sh drives it.

// layout names the directories of one run.
type layout struct {
	root string // absolute path of the repository
	work string // this run's own, build/libctest/<mode>/run.*
	musl string // this run's copy of muslbuild's outputs
	src  string // copy of libc-test at the pinned commit
	b    string // libc-test's build directory
	logs string
	ref  string // build/musl-ref, the gcc reference

	dynamic bool // the programs are the dynamic ones
}

func newLayout(root, work string) layout {
	return layout{
		root: root,
		work: work,
		musl: filepath.Join(work, "musl"),
		src:  filepath.Join(work, "libc-test"),
		b:    filepath.Join(work, "obj"),
		logs: filepath.Join(work, "logs"),
		ref:  filepath.Join(root, "build", "musl-ref"),
	}
}

// test is one entry of the result file.
type test struct {
	name        string // <suite>/<name>
	compileOnly bool   // api/ header checks
}

func (l layout) object(name string) string { return filepath.Join(l.b, name+".o") }
func (l layout) exe(name string) string {
	if l.dynamic {
		return filepath.Join(l.b, name+".exe")
	}
	return filepath.Join(l.b, name+"-static.exe")
}
func (l layout) name(obj string) string {
	rel, err := filepath.Rel(l.b, obj)
	if err != nil {
		return obj
	}
	return strings.TrimSuffix(filepath.ToSlash(rel), ".o")
}

// refLib is a file of the reference's installed library directory.
func (l layout) refLib(name string) string { return filepath.Join(l.ref, "sysroot", "lib", name) }

// prepare creates a clean copy of libc-test from its committed tree.
func (l layout) prepare() error {
	for _, d := range []string{l.src, l.b, l.logs, filepath.Join(l.work, "run")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	tar := filepath.Join(l.work, "libc-test.tar")
	defer os.Remove(tar)
	for _, c := range [][]string{
		{"git", "-C", filepath.Join(l.root, "libc-test"), "archive", "-o", tar, "HEAD"},
		{"tar", "-x", "-f", tar, "-C", l.src},
	} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v: %s (run third-party/musl/fetch.sh)", c[0], err, out)
		}
	}
	def, err := os.ReadFile(filepath.Join(l.src, "config.mak.def"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(l.src, "config.mak"), def, 0o644)
}

// maker runs libc-test's Makefile with this program as CC and AR.
type maker struct {
	l    layout
	self string
	cc   ccConfig
	jobs int
}

// environ is the environment for this program acting as CC or AR.
func (m *maker) environ() ([]string, error) {
	cfg, err := json.Marshal(m.cc)
	if err != nil {
		return nil, err
	}
	env := []string{ccEnv + "=" + string(cfg)}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if !slices.Contains([]string{ccEnv, "CC", "CFLAGS", "CPPFLAGS", "LDFLAGS", "LDLIBS", "CROSS_COMPILE",
			"MAKEFLAGS", "MFLAGS"}, k) {
			env = append(env, kv)
		}
	}
	return env, nil
}

func (m *maker) command(args ...string) (*exec.Cmd, error) {
	env, err := m.environ()
	if err != nil {
		return nil, err
	}
	base := []string{"-C", m.l.src, "B=" + m.l.b,
		"CC=" + m.self + " __cc", "AR=" + m.self + " __ar", "RANLIB=true"}
	kind := "bin-static.exe"
	if m.l.dynamic {
		kind = "bin.exe"
	}
	base = append(base,
		// math tests are dynamic-only upstream; build every suite static.
		"functional.BINS_TEMPL="+kind, "regression.BINS_TEMPL="+kind,
		"math.BINS_TEMPL="+kind, "musl.BINS_TEMPL="+kind,
		"api/main-static.OBJS=$(api.OBJS)")
	cmd := exec.Command("make", append(base, args...)...)
	cmd.Env = env
	return cmd, nil
}

func (m *maker) list(expr string) ([]string, error) {
	cmd, err := m.command("-s", `--eval=print-list: ; @printf "%s\n" `+expr, "print-list")
	if err != nil {
		return nil, err
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("make print-list: %w", err)
	}
	return strings.Fields(string(out)), nil
}

// tests lists what the reference lists: every static binary, api/main, and
// the other api/ objects as compile-only checks.
func (m *maker) tests() ([]test, error) {
	bins, err := m.list("$(filter %-static.exe,$(BINS))")
	if err != nil {
		return nil, err
	}
	apis, err := m.list("$(api.OBJS)")
	if err != nil {
		return nil, err
	}
	var out []test
	for _, b := range bins {
		out = append(out, test{name: m.l.name(strings.TrimSuffix(b, "-static.exe"))})
	}
	out = append(out, test{name: "api/main"})
	for _, o := range apis {
		if n := m.l.name(o); n != "api/main" {
			out = append(out, test{name: n, compileOnly: true})
		}
	}
	if len(bins) == 0 || len(apis) == 0 {
		return nil, errors.New("libc-test's Makefile lists no tests")
	}
	return out, nil
}

// make builds targets, keeping going past failures, and appends to the log.
func (m *maker) make(targets ...string) error {
	cmd, err := m.command(append([]string{"-k", "-j", strconv.Itoa(m.jobs)}, targets...)...)
	if err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(m.l.logs, "make.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	// Failures to build are results, not errors of the harness.
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		return fmt.Errorf("make: %w", err)
	}
	return nil
}

// build builds the helpers and then the given tests.
func (m *maker) build(tests []test) error {
	var targets []string
	apiMain := false
	for _, t := range tests {
		switch {
		case t.name == "api/main":
			apiMain = true
		case t.compileOnly:
			targets = append(targets, m.l.object(t.name))
		default:
			targets = append(targets, m.l.exe(t.name))
		}
	}
	if err := m.make(filepath.Join(m.l.b, "common", "libtest.a")); err != nil {
		return err
	}
	// The api/ checks test nothing under an empty options.h: its guards are
	// all false.
	options := filepath.Join(m.l.b, "common", "options.h")
	if err := m.make(options); err != nil {
		return err
	}
	if info, err := os.Stat(options); err != nil || info.Size() == 0 {
		return fmt.Errorf("the build of %s wrote nothing, see %s", options, filepath.Join(m.l.logs, "make.log"))
	}
	if len(targets) > 0 {
		if err := m.make(targets...); err != nil {
			return err
		}
	}
	if apiMain {
		return m.make(m.l.exe("api/main"))
	}
	return nil
}

// helpers lists the objects of common/libtest.a, built or not.
func (l layout) helpers() ([]string, error) {
	srcs, err := filepath.Glob(filepath.Join(l.src, "src", "common", "*.c"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range srcs {
		out = append(out, "common/"+strings.TrimSuffix(filepath.Base(s), ".c"))
	}
	return out, nil
}

// linkInputs reads the manifest the CC wrapper wrote for a program.
func (l layout) linkInputs(name string) ([]string, error) {
	data, err := os.ReadFile(l.exe(name) + linkSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return strings.Fields(string(data)), nil
}

// trimPaths makes messages independent of where the repository is.
func (l layout) trimPaths(s string) string {
	return strings.NewReplacer(l.b+"/", "", l.src+"/", "", l.root+"/", "").Replace(s)
}

// buildError is the first error of an object that was not built.
func (l layout) buildError(name string) string {
	out, err := os.ReadFile(l.object(name) + ".err")
	if err != nil {
		return "not built (no diagnostic)"
	}
	return l.trimPaths(firstError(out))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
