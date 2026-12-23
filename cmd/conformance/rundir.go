package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// Every run builds its gaston, archive and headers in a directory of its own,
// build/conformance/run.*, so that runs in one checkout do not disturb each
// other. "last" is a symbolic link to that of the last run that finished, which
// -no-build uses. A run holds a shared lock on the directory it uses; one that
// nobody holds and that is not the last is removed.

const lastRun = "last"

// lock takes a flock on a file, creating it if needed, and returns the open
// file, which holds the lock until it is closed.
func lock(path string, how int) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// exclusive runs f while no other run looks for, publishes or removes run
// directories under build.
func exclusive(build string, f func() error) error {
	l, err := lock(filepath.Join(build, "lock"), syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer l.Close()
	return f()
}

// runDir returns a new run directory, or with reuse that of the last run, and
// the file that keeps it from being removed.
func runDir(build string, reuse bool) (dir string, held *os.File, err error) {
	err = exclusive(build, func() (err error) {
		if reuse {
			dir, err = filepath.EvalSymlinks(filepath.Join(build, lastRun))
		} else {
			dir, err = os.MkdirTemp(build, "run.")
		}
		if err == nil {
			held, err = lock(filepath.Join(dir, "lock"), syscall.LOCK_SH)
		}
		return err
	})
	return dir, held, err
}

// publish makes dir the last run and removes the directories no longer in use.
func publish(build, dir string) error {
	return exclusive(build, func() error {
		tmp := filepath.Join(build, lastRun+".new")
		os.Remove(tmp) // left by a run that was killed
		if err := os.Symlink(filepath.Base(dir), tmp); err != nil {
			return err
		}
		if err := os.Rename(tmp, filepath.Join(build, lastRun)); err != nil {
			return err
		}
		dirs, err := filepath.Glob(filepath.Join(build, "run.*"))
		if err != nil {
			return err
		}
		for _, d := range dirs {
			if filepath.Base(d) == filepath.Base(dir) {
				continue
			}
			l, err := lock(filepath.Join(d, "lock"), syscall.LOCK_EX|syscall.LOCK_NB)
			if err != nil {
				continue // in use
			}
			err = os.RemoveAll(d)
			l.Close()
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// replaceFile writes a file that another run may be writing too: the last one
// wins, and nobody sees half of it.
func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if e := f.Chmod(0o644); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
