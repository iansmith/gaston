// Package rundir lets several runs of a harness share one checkout.
//
// Every run works in a directory of its own, <build>/run.*, so that runs do not
// disturb each other. "last" is a symbolic link to that of the last run that
// finished, which a -no-build run reuses. A run holds a shared lock on the
// directory it uses; one that nobody holds and that is not the last is removed.
package rundir

import (
	"os"
	"path/filepath"
	"syscall"
)

const lastRun = "last"

// The lock of Exclusive and the lock that holds a run directory are different
// files: a run that holds its directory may start a command that publishes into
// that directory under Exclusive, which must not wait for its parent.
const (
	exclusiveLock = "lock"
	heldLock      = "held"
)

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

// Exclusive runs f while no other run looks for, publishes or removes run
// directories under build.
func Exclusive(build string, f func() error) error {
	l, err := lock(filepath.Join(build, exclusiveLock), syscall.LOCK_EX)
	if err != nil {
		return err
	}
	defer l.Close()
	return f()
}

// New returns a new run directory, or with reuse that of the last run, and
// the file that keeps it from being removed.
func New(build string, reuse bool) (dir string, held *os.File, err error) {
	err = Exclusive(build, func() (err error) {
		if reuse {
			dir, err = filepath.EvalSymlinks(filepath.Join(build, lastRun))
		} else {
			dir, err = os.MkdirTemp(build, "run.")
		}
		if err == nil {
			held, err = lock(filepath.Join(dir, heldLock), syscall.LOCK_SH)
		}
		return err
	})
	return dir, held, err
}

// Publish makes dir the last run and removes the directories no longer in use.
func Publish(build, dir string) error {
	return Exclusive(build, func() error {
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
			l, err := lock(filepath.Join(d, heldLock), syscall.LOCK_EX|syscall.LOCK_NB)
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

// ReplaceFile writes a file that another run may be writing too: the last one
// wins, and nobody sees half of it.
func ReplaceFile(path string, data []byte) error {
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

// PublishEntry moves from/name, a file or a directory, to to/name, replacing
// what is there; if from has no such entry, to/name is removed, so that nothing
// stale passes for the work of the run. Call it inside Exclusive.
func PublishEntry(from, to, name string) error {
	dst := filepath.Join(to, name)
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	err := os.Rename(filepath.Join(from, name), dst)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
