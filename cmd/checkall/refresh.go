package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The results that -refresh may copy are listed in this file: those of stages
// that ran to their end, each with the commit and the contents it had then, so
// that nothing half written, and nothing of a commit whose difference could
// change it, becomes a baseline.
const manifestPath = "build/checkall/results.json"

type entry struct{ From, To, Commit, Hash string }

func readManifest(root string) ([]entry, error) {
	data, err := os.ReadFile(filepath.Join(root, manifestPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m []entry
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", manifestPath, err)
	}
	return m, nil
}

func writeManifest(root string, m []entry) error {
	data, err := json.MarshalIndent(m, "", "\t")
	if err != nil {
		return err
	}
	path := filepath.Join(root, manifestPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// forget removes the entries of the given results.
func forget(root string, results []result) error {
	if len(results) == 0 {
		return nil
	}
	m, err := readManifest(root)
	if err != nil {
		return err
	}
	m = slices.DeleteFunc(m, func(e entry) bool {
		return slices.ContainsFunc(results, func(r result) bool { return r.to == e.To })
	})
	return writeManifest(root, m)
}

// remember adds the results that were written since start.
func remember(root, commit string, start interface{ Unix() int64 }, results []result) error {
	if len(results) == 0 {
		return nil
	}
	m, err := readManifest(root)
	if err != nil {
		return err
	}
	for _, r := range results {
		path := filepath.Join(root, r.from)
		info, err := os.Stat(path)
		// File times are coarser than the clock: allow a second.
		if errors.Is(err, fs.ErrNotExist) || err == nil && info.ModTime().Unix() < start.Unix()-1 {
			continue
		}
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		m = append(m, entry{r.from, r.to, commit, hash(data)})
	}
	return writeManifest(root, m)
}

func hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// refreshBaselines copies the listed results over their baselines.
func refreshBaselines(w io.Writer, root, commit string) error {
	m, err := readManifest(root)
	if err != nil {
		return err
	}
	if len(m) == 0 {
		return errors.New("there are no results to take: run the checks first")
	}
	for _, e := range m {
		var changed []string
		if e.Commit != commit {
			changed, err = changedInputs(root, e.Commit, commit, e.To)
			switch {
			case err != nil:
				fmt.Fprintf(w, "%s: left alone, its results are of commit %.10s: %v\n", e.To, e.Commit, err)
				continue
			case len(changed) > 0:
				more := ""
				if len(changed) > 1 {
					more = fmt.Sprintf(" and %d more", len(changed)-1)
				}
				fmt.Fprintf(w, "%s: left alone, %s%s changed between %.10s, the commit of its results, and %.10s\n",
					e.To, changed[0], more, e.Commit, commit)
				continue
			}
		}
		data, err := os.ReadFile(filepath.Join(root, e.From))
		switch {
		case errors.Is(err, fs.ErrNotExist) || err == nil && hash(data) != e.Hash:
			fmt.Fprintf(w, "%s: left alone, %s has changed since its run\n", e.To, e.From)
			continue
		case err != nil:
			return err
		}
		if e.Commit != commit {
			fmt.Fprintf(w, "%s: results of commit %.10s taken at %.10s, nothing they depend on differs\n", e.To, e.Commit, commit)
		}
		to := filepath.Join(root, e.To)
		old, err := os.ReadFile(to)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if string(old) == string(data) {
			fmt.Fprintf(w, "%s: unchanged\n", e.To)
			continue
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			return err
		}
		removed, added := lineDiff(string(old), string(data))
		fmt.Fprintf(w, "%s: %d lines out, %d in\n", e.To, len(removed), len(added))
		var lines []string
		for _, l := range removed {
			lines = append(lines, "- "+l)
		}
		for _, l := range added {
			lines = append(lines, "+ "+l)
		}
		for _, l := range clip(lines) {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	return nil
}

// lineDiff returns the lines that are more often in a than in b, and the
// reverse, each in its order.
func lineDiff(a, b string) (removed, added []string) {
	only := func(from, other string) []string {
		have := map[string]int{}
		for _, l := range strings.Split(other, "\n") {
			have[l]++
		}
		var out []string
		for _, l := range strings.Split(from, "\n") {
			if have[l] > 0 {
				have[l]--
			} else if l != "" {
				out = append(out, l)
			}
		}
		return out
	}
	return only(a, b), only(b, a)
}
