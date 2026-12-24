package muslsrc

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// The layout of a sysroot, which cmd/muslbuild -install writes and gaston -musl
// reads: musl as its "make install" lays it out, and the compiler's own headers
// apart, as GCC keeps them.
const (
	SysrootInclude         = "include"
	SysrootCompilerInclude = "lib/gaston/include"
	SysrootLib             = "lib"

	// SysrootMarker is a file at the top of an installed sysroot: Install
	// replaces only a directory that has it.
	SysrootMarker = "gaston-sysroot"
)

// emptyArchives are the libraries whose functions musl has in libc.a; its
// "make install" writes them empty so that -lm and the like work.
var emptyArchives = []string{"libm.a", "libpthread.a", "librt.a", "libdl.a", "libutil.a", "libcrypt.a", "libresolv.a", "libxnet.a"}

// Install writes a sysroot to dir from the sources and the objects of a build:
// libc is the archive and crt the start-up objects. dir is replaced as a whole.
func Install(dir, muslDir, overlayDir, libc string, crt []string) error {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		if _, err := os.Stat(filepath.Join(dir, SysrootMarker)); err != nil {
			return fmt.Errorf("muslsrc: %s is not empty and is not a sysroot (no %s): not replacing it", dir, SysrootMarker)
		}
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dir), filepath.Base(dir)+".new.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	if err := install(stage, muslDir, overlayDir, libc, crt); err != nil {
		return err
	}
	old := stage + ".old"
	if err := os.Rename(dir, old); err != nil && !os.IsNotExist(err) {
		return err
	}
	defer os.RemoveAll(old)
	return os.Rename(stage, dir)
}

func install(root, muslDir, overlayDir, libc string, crt []string) error {
	include := filepath.Join(root, SysrootInclude)
	// The directories are in the order of the search: the first to have a
	// file gives it. Of those that hold the architecture's files only bits/
	// is part of the installed library.
	dirs := libraryIncludeDirs(muslDir, overlayDir)
	for i, from := range dirs {
		to := include
		if i < len(dirs)-1 {
			from, to = filepath.Join(from, "bits"), filepath.Join(include, "bits")
		}
		if err := copyHeaders(to, from); err != nil {
			return err
		}
	}
	if err := copyHeaders(filepath.Join(root, SysrootCompilerInclude), CompilerIncludeDir(overlayDir)); err != nil {
		return err
	}
	lib := filepath.Join(root, SysrootLib)
	for _, from := range crt {
		if err := copyNew(filepath.Join(lib, filepath.Base(from)), from); err != nil {
			return err
		}
	}
	if err := copyNew(filepath.Join(lib, "libc.a"), libc); err != nil {
		return err
	}
	for _, name := range emptyArchives {
		if err := os.WriteFile(filepath.Join(lib, name), []byte("!<arch>\n"), 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(root, SysrootMarker), []byte("musl installed by gaston's cmd/muslbuild\n"), 0o644)
}

// copyHeaders copies the .h files under from, which may not exist, to to,
// leaving those that are there already.
func copyHeaders(to, from string) error {
	if _, err := os.Stat(from); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".h") {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		return copyNew(filepath.Join(to, rel), path)
	})
}

// copyNew copies from to to, unless to exists.
func copyNew(to, from string) error {
	if _, err := os.Stat(to); err == nil {
		return nil
	}
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o644)
}
