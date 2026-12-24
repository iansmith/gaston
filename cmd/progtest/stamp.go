package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// stampFile, in a run directory, says which sources the gaston and the musl
// of that run were built from: the digest of sourceStamp, then a line for
// people.
const stampFile = "built-from"

// sourceStamp is a digest of everything in the repository that gaston and the
// musl it builds are made of: the compiler's package with what it embeds, the
// packages under internal, cmd/muslbuild and the overlay of musl. Tests are
// left out. musl itself is not read: it is fetched at a fixed version and
// never edited.
func sourceStamp(root string) (string, error) {
	var files []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if name := e.Name(); !e.IsDir() && (name == "go.mod" || name == "go.sum" || isSource(name)) {
			files = append(files, name)
		}
	}
	for _, dir := range []string{"libc", "internal", "cmd/muslbuild", "third-party/musl/overlay"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() && (isSource(d.Name()) || !strings.HasSuffix(d.Name(), ".go")) {
				rel, err := filepath.Rel(root, path)
				if err != nil {
					return err
				}
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	slices.Sort(files)
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %d\n", f, len(data))
		h.Write(data)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// isSource reports whether a file is Go source that is not a test.
func isSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

// revision names the commit of the tree, for a message.
func revision(root string) string {
	out, err := exec.Command("git", "-C", root, "describe", "--always", "--dirty").Output()
	if err != nil {
		return "an unknown commit"
	}
	return "commit " + strings.TrimSpace(string(out))
}

// writeStamp records in a run directory what its gaston was built from.
func writeStamp(dir, stamp, revision string, now time.Time) error {
	text := fmt.Sprintf("%s\n%s, built %s\n", stamp, revision, now.UTC().Format("2006-01-02 15:04:05 UTC"))
	return os.WriteFile(filepath.Join(dir, stampFile), []byte(text), 0o644)
}

// reusable is nil if the gaston and the musl in the run directory last were
// built from the sources with this stamp. A compiler that is older than the
// tree would give results that are true of no commit.
func reusable(last, stamp string) error {
	data, err := os.ReadFile(filepath.Join(last, stampFile))
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("the last run that finished does not say what its gaston was built from")
	} else if err != nil {
		return err
	}
	digest, from, _ := strings.Cut(string(data), "\n")
	if digest != stamp {
		return fmt.Errorf("the gaston of the last run that finished is not the one of this tree: it is of %s, and the compiler's sources have changed since",
			strings.TrimSpace(from))
	}
	return nil
}
