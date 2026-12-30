package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// docBlock is a fenced block of a Markdown page. A block that says "on=mac"
// after its language is for a Mac, and TestMacOSReadme runs it there.
type docBlock struct {
	line       int
	lang, file string
	on         string
	text       string
}

func docBlocks(t *testing.T, page string) []docBlock {
	t.Helper()
	data, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []docBlock
	var b *docBlock
	for i, l := range strings.SplitAfter(string(data), "\n") {
		switch info, fence := strings.CutPrefix(strings.TrimSpace(l), "```"); {
		case fence && b == nil:
			b = &docBlock{line: i + 1}
			for n, f := range strings.Fields(info) {
				if n == 0 {
					b.lang = f
				} else if name, ok := strings.CutPrefix(f, "file="); ok {
					b.file = name
				} else if where, ok := strings.CutPrefix(f, "on="); ok {
					b.on = where
				}
			}
		case fence:
			blocks = append(blocks, *b)
			b = nil
		case b != nil:
			b.text += l
		}
	}
	return blocks
}

// copyTree copies the files under from that keep accepts.
func copyTree(t *testing.T, to, from string, keep func(string) bool) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() || !keep(path) {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, path)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestReadme runs the commands of README.md, in order, in a copy of the
// repository, and compares what they print with the page's text blocks. Two
// commands are not run as written: fetch.sh only when it has nothing to
// download, and cmd/checkall only to list its stages.
func TestReadme(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "arm64" {
		t.Skip("the commands are for linux/arm64")
	}
	if testing.Short() {
		t.Skip("builds musl")
	}
	if _, err := os.Stat("musl/src"); err != nil {
		t.Skip("no musl sources (third-party/musl/fetch.sh)")
	}
	blocks := docBlocks(t, "README.md")

	// The sources are copies: Go does not embed or walk symbolic links. What
	// is only read is linked.
	root := t.TempDir()
	top, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(top, "go.mod", "go.sum", "cmd", "internal", "libc", "macos", "testdata/gccparams", "testdata/gccopts", "third-party/musl") {
		copyTree(t, root, name, func(path string) bool { return !strings.HasSuffix(path, "_test.go") })
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	link := func(name string) {
		if _, err := os.Stat(name); err != nil {
			return
		}
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(here, name), filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"musl", "libc-test", "build/dl"} {
		link(name)
	}
	write := func(name, text string, mode os.FileMode) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	// The reader's project has a configure script; this one does what matters
	// of one: it builds and runs a program with $CC.
	write("build/example/configure", `#!/bin/sh
set -e
printf '#include <stdio.h>\nint main(void) { return !stdout; }\n' > conftest.c
$CC conftest.c -o conftest
./conftest
rm conftest conftest.c
`, 0o755)
	blocks = slices.DeleteFunc(blocks, func(b docBlock) bool { return b.on != "" })
	for _, b := range blocks {
		if b.file != "" {
			write(b.file, b.text, 0o644)
		}
	}

	_, noDownload := os.Stat("build/dl/musl-1.2.5.tar.gz")
	var out string
	ran := 0
	for _, b := range blocks {
		switch b.lang {
		case "sh":
			var script []string
			for _, l := range strings.Split(b.text, "\n") {
				switch {
				case strings.Contains(l, "fetch.sh") && (noDownload != nil || !fileExists("libc-test")):
					t.Logf("README.md:%d: not run, it would download: %s", b.line, l)
					continue
				case strings.HasPrefix(l, "go run ./cmd/checkall"):
					l += " -list"
				}
				script = append(script, l)
			}
			cmd := exec.Command("sh", "-ec", strings.Join(script, "\n"))
			cmd.Dir = root
			cmd.Env = append(os.Environ(), sysrootEnv+"=", "GOFLAGS=-buildvcs=false", "MAKEFLAGS=", "MFLAGS=")
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("README.md:%d: %v\n%s\n%s%s", b.line, err, b.text, stdout.String(), stderr.String())
			}
			out = stdout.String()
			ran++
		case "text":
			// The last lines of what the block above printed.
			if !strings.HasSuffix(out, b.text) {
				t.Errorf("README.md:%d: the commands above printed\n%s\nnot\n%s", b.line, out, b.text)
			}
		case "c", "make":
			if b.file == "" {
				t.Errorf("README.md:%d: a %s block without file= is not tried", b.line, b.lang)
			}
		default:
			t.Errorf("README.md:%d: a %q block is not tried", b.line, b.lang)
		}
	}
	if ran < 6 {
		t.Errorf("only %d blocks of commands were run", ran)
	}
}

// TestMacOSReadme runs the commands that README.md has for a Mac, the blocks
// marked "on=mac", in order and in a directory of their own, with gaston on
// the PATH as the page writes it, and compares what they print with the
// page's text blocks. On Linux it checks only that the page has such blocks:
// the commands make programs for the Mac and run them.
func TestMacOSReadme(t *testing.T) {
	var blocks []docBlock
	for _, b := range docBlocks(t, "README.md") {
		if b.on == "mac" {
			blocks = append(blocks, b)
		} else if b.on != "" {
			t.Errorf("README.md:%d: a block on=%s is not tried", b.line, b.on)
		}
	}
	commands := 0
	for _, b := range blocks {
		switch {
		case b.lang == "sh":
			commands++
		case b.lang == "text":
		case b.file == "":
			t.Errorf("README.md:%d: a %s block without file= is not tried", b.line, b.lang)
		}
	}
	if commands == 0 {
		t.Fatal("README.md has no commands for a Mac (a block ```sh on=mac)")
	}
	needMac(t)

	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(driverBin(t), filepath.Join(bin, "gaston")); err != nil {
		t.Fatal(err)
	}
	for _, b := range blocks {
		if b.file != "" {
			if err := os.WriteFile(filepath.Join(dir, b.file), []byte(b.text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The page is about a gaston that was installed, with no variable that
	// names another target.
	env := slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, targetVariable+"=") || strings.HasPrefix(e, "PATH=")
	})
	env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out string
	for _, b := range blocks {
		switch b.lang {
		case "sh":
			cmd := exec.Command("sh", "-ec", b.text)
			cmd.Dir, cmd.Env = dir, env
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				t.Fatalf("README.md:%d: %v\n%s\n%s%s", b.line, err, b.text, stdout.String(), stderr.String())
			}
			out = stdout.String()
		case "text":
			if !strings.HasSuffix(out, b.text) {
				t.Errorf("README.md:%d: the commands above printed\n%s\nnot\n%s", b.line, out, b.text)
			}
		}
	}
}
