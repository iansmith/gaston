package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// digests builds the programs with gaston and returns a line for each object
// and binary, or for each failure. gaston makes the same ones on every host.
func (cfg *config) digests(programs []program) []byte {
	lines := make([][]string, len(programs))
	var wg sync.WaitGroup
	for i, p := range programs {
		wg.Go(func() {
			dir := filepath.Join(cfg.dir, p.name)
			b := cfg.build(p, filepath.Join(cfg.root, suiteDir, "src", p.dir), dir, true)
			for _, f := range b.failures {
				lines[i] = append(lines[i], p.name+" "+strings.ReplaceAll(f, cfg.dir, "DIR"))
			}
			for _, sub := range []string{"obj", "work"} {
				check(filepath.WalkDir(filepath.Join(dir, sub), func(path string, d fs.DirEntry, err error) error {
					if err != nil || !d.Type().IsRegular() {
						return err
					}
					data, err := os.ReadFile(path)
					rel, _ := filepath.Rel(dir, path)
					lines[i] = append(lines[i], fmt.Sprintf("%s %s %x", p.name, rel, sha256.Sum256(data)))
					return err
				}))
			}
		})
	}
	wg.Wait()
	all := slices.Concat(lines...)
	slices.Sort(all)
	var out bytes.Buffer
	for _, l := range all {
		fmt.Fprintln(&out, l)
	}
	fmt.Printf("%d programs, %d lines\n", len(programs), len(all))
	return out.Bytes()
}
